#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Self-contained API for the cockpit (demo/index.html).
Stdlib only (http.server + sqlite3 + urllib). Stores team engines, dyno runs,
an editable structured rules engine (condition -> recommendation), and optional
LLM features (run debrief, rule-text assistant, technical chat) via Anthropic.
The production stand uses Postgres/TimescaleDB; this public demo uses SQLite to
stay dependency-free on the shared VPS.
"""
import json, os, re, sqlite3, sys, threading, datetime, time, secrets, urllib.request, urllib.error
from contextlib import contextmanager
try:
    import yaml
except Exception:
    yaml = None
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
DB = os.environ.get("ROTAX_DB", os.path.join(HERE, "rotax.db"))
ADDR = ("127.0.0.1", int(os.environ.get("ROTAX_API_PORT", "8770")))
LOCK = threading.RLock()  # reentrant: assess() may run inside a handler's lock
# Class keys sent by the cockpit (must match CANON_PROFILES in index.html), plus the
# legacy generic types "Rotax" / "KZ" / "OK" for engines saved before class-specific types.
ENGINE_TYPES = {"Rotax", "KZ", "OK",
                "kz2", "kz1", "ok", "ok_junior", "ok_n",
                "senior_max", "junior_max", "micro_max", "dd2"}
CONFIG_PATH = os.environ.get("ROTAX_CONFIG", os.path.join(HERE, "config.yaml"))
tester_lock = {"token": None, "expires": 0.0, "user": None}
# Latest live stand state pushed by the active tester, so observers can watch what
# the tester is doing (in the browser-sim demo the sims are per-browser; on the real
# stand this is inherent via the shared MQTT telemetry stream).
live_feed = {"tel": None, "ts": 0.0, "by": None}

METRICS = {"peak_pwr", "peak_rpm", "peak_trq", "max_temp", "power", "torque", "thermal", "overall"}
OPS = {"lt": lambda a, b: a < b, "lte": lambda a, b: a <= b, "gt": lambda a, b: a > b,
       "gte": lambda a, b: a >= b, "eq": lambda a, b: a == b}
SEVERITIES = {"ok", "info", "warn", "crit"}
# Assistant scope — the chat only answers technical questions in these areas.
ASSISTANT_SCOPE = (
    "(1) karts and kart engines (Rotax, KZ, OK and similar classes): mechanics, electrics, "
    "electronics, tuning, jetting, gearing, diagnostics, maintenance, fuels and lubricants; "
    "(2) kart operation and racing: chassis setup, tyres, track and weather effects, race "
    "preparation, class and homologation regulations; "
    "(3) this dynamometer stand and its dashboard: hardware, firmware, software, control modes, "
    "telemetry, calibration and run analysis; "
    "(4) the engineering fundamentals behind the above: internal-combustion engines, "
    "thermodynamics, sensors and measurement, uncertainty, statistics, units and conversions; "
    "(5) workshop and test-bench safety")


def load_full_config():
    if yaml is None:
        return {}
    try:
        with open(CONFIG_PATH) as f:
            return yaml.safe_load(f) or {}
    except Exception:
        return {}


def load_config():
    c = load_full_config()
    a = c.get("auth", {}) if isinstance(c, dict) else {}
    t = a.get("tester", {}) or {}
    o = a.get("observer", {}) or {}
    return {
        # Fallback creds when config.yaml is absent — placeholders only; real
        # passwords come from config.yaml (gitignored). Never ship a real password here.
        "tester": {"user": str(t.get("user", "admin")), "pass": str(t.get("pass", "CHANGE-ME"))},
        "observer": {"user": str(o.get("user", "viewer")), "pass": str(o.get("pass", "CHANGE-ME"))},
        "whitelist": [str(x).strip() for x in (a.get("whitelist") or [])],
        "ttl": int(a.get("tester_ttl_sec", 60)),
    }


def client_ip(handler):
    ip = handler.headers.get("X-Real-IP")
    if not ip:
        xff = handler.headers.get("X-Forwarded-For", "")
        ip = xff.split(",")[0].strip() if xff else ""
    if not ip:
        ip = handler.client_address[0]
    return (ip or "").strip()


@contextmanager
def db():
    # This used to return a bare connection: the sqlite3 context manager commits on exit
    # but does NOT close, so descriptors piled up under load. Now: commit on success,
    # rollback on error and a guaranteed close().
    c = sqlite3.connect(DB)
    c.row_factory = sqlite3.Row
    c.execute("PRAGMA foreign_keys=ON")
    try:
        yield c
        c.commit()
    except BaseException:
        c.rollback()
        raise
    finally:
        c.close()


DEFAULT_RULES = [
    # name, metric, op, threshold, severity, rank, recommendation (rec_* codes are
    # localized client-side; edited/new rules use free text shown as-is)
    ("Peak low", "peak_rpm", "lt", 1600, "warn", 2, "rec_lean_gear"),
    ("Peak high", "peak_rpm", "gt", 2500, "warn", 2, "rec_sprocket"),
    ("Overheat", "thermal", "lt", 50, "crit", 1, "rec_cooling"),
    ("Strong power", "power", "gte", 85, "ok", 5, "rec_baseline"),
    ("Weak power", "power", "lt", 55, "warn", 3, "rec_check_all"),
    ("Low-end torque", "torque", "lt", 50, "info", 4, "rec_lowend"),
]

# Segment (per-phase) rules for the canonical test — deterministic templated
# recommendations from a fixed multi-regime program (metrics only exist on a
# canonical run, so these never fire on a manual/sweep run). Seeded idempotently
# by name so existing databases pick them up.
SEGMENT_RULES = [
    ("Segment low-end weak", "seg_low_trq", "lt", 80, "warn", 3, "rec_lowend"),
    ("Segment top-end weak", "seg_top_pwr", "lt", 85, "warn", 3, "rec_topend"),
    ("Segment overheat under load", "seg_heat", "gt", 150, "crit", 1, "rec_cooling"),
]


def init_db():
    os.makedirs(os.path.dirname(DB), exist_ok=True)
    with db() as c:
        c.execute("""CREATE TABLE IF NOT EXISTS engines(
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            serial TEXT NOT NULL, type TEXT NOT NULL, created_at TEXT NOT NULL)""")
        c.execute("""CREATE TABLE IF NOT EXISTS runs(
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            engine_id INTEGER NOT NULL, ts TEXT NOT NULL,
            peak_pwr REAL, peak_rpm INTEGER, peak_trq REAL, max_temp REAL,
            score INTEGER, assessment TEXT, chart TEXT,
            prediction TEXT, debrief TEXT,
            FOREIGN KEY(engine_id) REFERENCES engines(id) ON DELETE CASCADE)""")
        c.execute("""CREATE TABLE IF NOT EXISTS rules(
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT NOT NULL, metric TEXT NOT NULL, op TEXT NOT NULL,
            threshold REAL NOT NULL, severity TEXT NOT NULL DEFAULT 'info',
            rank INTEGER NOT NULL DEFAULT 5, recommendation TEXT NOT NULL,
            active INTEGER NOT NULL DEFAULT 1, updated_at TEXT NOT NULL)""")
        # migrate older runs table (add prediction/debrief if missing)
        cols = {r["name"] for r in c.execute("PRAGMA table_info(runs)")}
        for col in ("prediction", "debrief", "marks", "chat", "canon"):
            if col not in cols:
                c.execute(f"ALTER TABLE runs ADD COLUMN {col} TEXT")
        # Soft-delete: deleted runs go to a recycle bin (deleted=1) instead of being
        # dropped, so they can be restored or purged from the trash view.
        if "deleted" not in cols:
            c.execute("ALTER TABLE runs ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0")
        # seed default rules once
        if c.execute("SELECT COUNT(*) n FROM rules").fetchone()["n"] == 0:
            now = _now()
            for (nm, mt, op, th, sv, rk, rec) in DEFAULT_RULES:
                c.execute("""INSERT INTO rules(name,metric,op,threshold,severity,rank,recommendation,active,updated_at)
                    VALUES(?,?,?,?,?,?,?,1,?)""", (nm, mt, op, th, sv, rk, rec, now))
        # seed segment rules idempotently (by name) so existing DBs get them too
        now = _now()
        for (nm, mt, op, th, sv, rk, rec) in SEGMENT_RULES:
            if not c.execute("SELECT 1 FROM rules WHERE name=?", (nm,)).fetchone():
                c.execute("""INSERT INTO rules(name,metric,op,threshold,severity,rank,recommendation,active,updated_at)
                    VALUES(?,?,?,?,?,?,?,1,?)""", (nm, mt, op, th, sv, rk, rec, now))
        c.commit()


def _now():
    return datetime.datetime.utcnow().replace(microsecond=0).isoformat() + "Z"


def clamp(v, lo=0, hi=100):
    return max(lo, min(hi, v))


# Stand shaft -> crankshaft: n_cr = n_shaft * GEAR, M_cr = M_shaft / (GEAR * ETA).
GEAR = 5.0
ETA = 0.94
# Factory class targets (crankshaft), per engine type — the yardstick a run is scored against.
# Must match the canon 03_software/intelligence/reference/engine_reference.json
# (crankshaft figures), not hand-estimated numbers.
FACTORY = {
    "Rotax": {"pwr": 22.0, "trq": 21.0},
    "KZ":    {"pwr": 40.0, "trq": 31.0},
    "OK":    {"pwr": 22.0, "trq": 19.0},
}


def seg_features(canon, fact_pwr, fact_trq):
    """Per-phase (segment) features from a canonical-test run, so rules can target a
    specific regime, not just the peak. segMetrics values are already crank-side
    (fixed η), so they compare directly to the class figures. Returns {} for a
    non-canonical run (no segment rule then fires — its metric is simply absent)."""
    out = {}
    sm = (canon or {}).get("segMetrics")
    if not isinstance(sm, list):      # tolerate malformed canon (null / number / string): no seg rules fire
        sm = []
    segs = {s.get("ph"): s for s in sm if isinstance(s, dict)}
    def g(ph, k):
        s = segs.get(ph)
        v = s.get(k) if s else None
        return v if isinstance(v, (int, float)) else None
    if g("rpm1", "avTrq") is not None and fact_trq:
        out["seg_low_trq"] = clamp(round(g("rpm1", "avTrq") / fact_trq * 100))
    if g("sweep", "pkPwr") is not None and fact_pwr:
        out["seg_top_pwr"] = clamp(round(g("sweep", "pkPwr") / fact_pwr * 100))
    if g("sustain", "maxTemp") is not None:
        out["seg_heat"] = g("sustain", "maxTemp")
    return out


def run_features(pp, pr, pt, mt, etype=None, canon=None):
    """Score the run against the FACTORY target of its class, on crankshaft values.

    The old version divided by fixed constants (45 kW / 230 N·m) that the stand always
    exceeded, so every run saturated at 100/100 and the score carried no information.
    """
    f = FACTORY.get(etype or "", FACTORY["Rotax"])
    crank_pwr = (pp or 0) / ETA                 # kW at the crank
    crank_trq = (pt or 0) / (GEAR * ETA)        # N·m at the crank
    crank_rpm = int((pr or 0) * GEAR)
    power = clamp(round(crank_pwr / f["pwr"] * 100))   # 100 = meets the factory figure
    torque = clamp(round(crank_trq / f["trq"] * 100))
    # 100 at <=90 °C, 0 at 160 °C. A missing/zero temperature (lost thermocouple) is NOT
    # "perfectly cold": treat it as unknown (neutral 50) rather than inflating the score.
    thermal = 50 if (mt or 0) <= 0 else clamp(round(100 - (mt - 90) / 70.0 * 100))
    overall = clamp(round(0.5 * power + 0.3 * torque + 0.2 * thermal))
    out = {"peak_pwr": pp or 0, "peak_rpm": pr or 0, "peak_trq": pt or 0, "max_temp": mt or 0,
           "power": power, "torque": torque, "thermal": thermal, "overall": overall,
           "crank_pwr": round(crank_pwr, 1), "crank_trq": round(crank_trq, 1),
           "crank_rpm": crank_rpm, "class": etype or "Rotax",
           "fact_pwr": f["pwr"], "fact_trq": f["trq"]}
    out.update(seg_features(canon, f["pwr"], f["trq"]))   # seg_* keys only for canonical runs
    return out


def assess(c, pp, pr, pt, mt, etype=None, canon=None):
    """DB-driven structured rules engine: evaluate each active rule's condition
    against the run features; matching rules contribute their recommendation."""
    f = run_features(pp, pr, pt, mt, etype, canon)
    recs = []
    for r in c.execute("SELECT * FROM rules WHERE active=1").fetchall():
        val = f.get(r["metric"])
        fn = OPS.get(r["op"])
        if val is None or fn is None:
            continue
        if fn(val, r["threshold"]):
            recs.append({"id": r["id"], "name": r["name"], "severity": r["severity"],
                         "rank": r["rank"], "text": r["recommendation"]})
    if not recs:
        recs.append({"id": 0, "name": "Healthy", "severity": "ok", "rank": 9, "text": "rec_healthy"})
    recs.sort(key=lambda x: (x["rank"], x["id"]))
    return {"power": f["power"], "torque": f["torque"], "thermal": f["thermal"],
            "overall": f["overall"], "recs": recs,
            "crank_pwr": f["crank_pwr"], "crank_trq": f["crank_trq"], "crank_rpm": f["crank_rpm"],
            "class": f["class"], "fact_pwr": f["fact_pwr"], "fact_trq": f["fact_trq"]}


# ---------------------------------------------------------------------------
# LLM (Anthropic) — stdlib only; graceful fallback when no key/network
# ---------------------------------------------------------------------------
# Last known LLM state, so /api/health can tell the UI the truth instead of the UI
# advertising a model whose every call is silently failing. ok=None means "untested".
LLM_STATE = {"ok": None, "reason": ""}


def llm_call(system, messages, max_tokens=800):
    full = load_full_config()
    cfg = full.get("llm", {}) if isinstance(full, dict) else {}
    key = cfg.get("api_key")
    model = str(cfg.get("model") or "claude-haiku-4-5")
    if not key:
        LLM_STATE.update(ok=False, reason="no API key configured")
        return None
    payload = {"model": model, "max_tokens": max_tokens, "system": system, "messages": messages}
    req = urllib.request.Request(
        "https://api.anthropic.com/v1/messages",
        data=json.dumps(payload).encode("utf-8"),
        headers={"content-type": "application/json", "x-api-key": str(key),
                 "anthropic-version": "2023-06-01"})
    try:
        with urllib.request.urlopen(req, timeout=40) as resp:
            d = json.loads(resp.read().decode("utf-8"))
        txt = "".join(p.get("text", "") for p in d.get("content", [])
                      if p.get("type") == "text").strip() or None
        LLM_STATE.update(ok=bool(txt), reason="" if txt else "empty response")
        return txt
    except urllib.error.HTTPError as e:
        try:
            msg = json.loads(e.read().decode("utf-8"))["error"]["message"]
        except Exception:
            msg = "HTTP %s" % e.code
        LLM_STATE.update(ok=False, reason=msg[:180])
        sys.stderr.write("llm_call failed: %s\n" % msg[:180])
        return None
    except Exception as e:
        LLM_STATE.update(ok=False, reason=str(e)[:180])
        sys.stderr.write("llm_call failed: %s\n" % str(e)[:180])
        return None


def gen_debrief(engine_label, peak, a, lang="en"):
    """Short plain-language run debrief (English). Deterministic fallback.

    `lang` is accepted for API compatibility and ignored: the cockpit is English-only."""
    p = peak
    tmp = round(float(p.get('temp', 0) or 0), 1)
    # Report CRANKSHAFT figures against the factory class target — that is what a mechanic
    # tunes against. Shaft numbers alone say nothing ("237 N·m" on a 125cc is meaningless).
    cp, ct, cr = a.get('crank_pwr', 0), a.get('crank_trq', 0), a.get('crank_rpm', 0)
    fp, ft, cls = a.get('fact_pwr', 0), a.get('fact_trq', 0), a.get('class', '—')
    dp = round(cp - fp, 1)
    system = ("You are an engineering analyst for a kart-engine dynamometer. From one run's numbers, "
              "write a concise (3-5 sentence) technical assessment in a strictly IMPERSONAL, formal "
              "register. Requirements: professional engineering tone; do NOT address the reader (no "
              "'you'); use impersonal phrasing ('a check of ... is required', 'it is recommended to ...', "
              "'the likely cause is ...'), NOT imperatives like 'check ...'. Use ONLY the numbers "
              "provided; be concrete. No preamble, no colloquialisms. Answer in English.")
    user = (f"Engine: {engine_label} (class {cls}). Crankshaft peak power {cp} kW and peak torque "
            f"{ct} N·m at {cr} crank rpm. Factory target for this class: {fp} kW / {ft} N·m "
            f"(so the engine is at {a['power']}% of factory power, {a['torque']}% of factory torque). "
            f"Max retarder temp {tmp} °C. Condition {a['overall']}/100. Write the debrief.")
    txt = llm_call(system, [{"role": "user", "content": user}], 400)
    if txt:
        return txt
    # Deterministic operator-facing summary when the AI debrief is off.
    verdict = ("at the factory figure" if abs(dp) < 0.8
               else (f"{abs(dp)} kW above factory" if dp > 0 else f"{abs(dp)} kW below factory"))
    return (f"Crankshaft: {cp} kW / {ct} N·m at {cr} rpm — {verdict} "
            f"({fp} kW / {ft} N·m for class {cls}); that is {a['power']}% of factory power and "
            f"{a['torque']}% of factory torque. Max retarder temp {tmp} °C. "
            f"Condition {a['overall']}/100 (power {a['power']}, torque {a['torque']}, "
            f"thermal {a['thermal']}).")


def eng_row(r):
    return {"id": r["id"], "serial": r["serial"], "type": r["type"], "created_at": r["created_at"]}


def rule_row(r):
    return {"id": r["id"], "name": r["name"], "metric": r["metric"], "op": r["op"],
            "threshold": r["threshold"], "severity": r["severity"], "rank": r["rank"],
            "recommendation": r["recommendation"], "active": bool(r["active"]),
            "updated_at": r["updated_at"]}


class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def _send(self, code, obj):
        body = json.dumps(obj).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _body(self):
        n = int(self.headers.get("Content-Length", "0") or 0)
        if n <= 0 or n > 2_000_000:
            return {}
        try:
            return json.loads(self.rfile.read(n).decode("utf-8"))
        except Exception:
            return {}

    # ---- GET ----
    def _send_page(self):
        # Serve the cockpit page itself, so `python3 rotax_api.py` is enough to run it
        # locally (behind a reverse proxy the proxy usually serves the static file).
        try:
            with open(os.path.join(HERE, "index.html"), "rb") as fh:
                body = fh.read()
        except OSError:
            return self._send(404, {"error": "index.html not found"})
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        p = self.path.split("?", 1)[0]
        if p in ("/", "/index.html"):
            return self._send_page()
        if p in ("/api/health", "/api/"):
            llm = load_full_config().get("llm", {}) or {}
            # Report the model only when the AI is actually usable — the panel must not
            # advertise "Claude Haiku 4.5" while every debrief is really the fallback
            # (e.g. the key is valid but over its usage limit).
            # usable == True only after a CONFIRMED call (the startup probe or a real
            # debrief). ok is None (not yet checked) -> do NOT advertise it as working,
            # otherwise a broken/expired key would show ai:true for the whole probe window.
            usable = bool(llm.get("api_key")) and LLM_STATE["ok"] is True
            # Public endpoint: do not hand the raw upstream Anthropic text (limits/dates)
            # to anonymous callers — only a coarse status. Details stay in the service log.
            if usable:
                reason = ""
            elif not llm.get("api_key"):
                reason = "not configured"
            else:
                reason = "temporarily unavailable"
            return self._send(200, {"ok": True, "ai": usable, "ai_reason": reason,
                                    "model": str(llm.get("model") or "claude-haiku-4-5")})
        if p == "/api/stand":
            # Read-only: is a tester currently holding the stand? Observers poll this
            # so a waiting second user is told when the stand frees up. Never acquires.
            now = time.time()
            with LOCK:
                busy = bool(tester_lock["token"] and tester_lock["expires"] > now)
                by = tester_lock["user"] if busy else None
            return self._send(200, {"busy": busy, "by": by})
        if p == "/api/stand/live":
            # Observers read the tester's latest live stand state here.
            now = time.time()
            with LOCK:
                tel = live_feed["tel"]; ts = live_feed["ts"]; by = live_feed["by"]
                busy = bool(tester_lock["token"] and tester_lock["expires"] > now)
            return self._send(200, {"tel": tel, "age": (now - ts) if ts else None,
                                    "by": by, "busy": busy})
        if p == "/api/engines":
            with LOCK, db() as c:
                rows = c.execute("SELECT * FROM engines ORDER BY id DESC").fetchall()
            return self._send(200, [eng_row(r) for r in rows])
        if p == "/api/rules":
            with LOCK, db() as c:
                rows = c.execute("SELECT * FROM rules ORDER BY rank,id").fetchall()
            return self._send(200, [rule_row(r) for r in rows])
        m = re.fullmatch(r"/api/engines/(\d+)/trash", p)
        if m:
            eid = int(m.group(1))
            with LOCK, db() as c:
                rows = c.execute("""SELECT id,ts,peak_pwr,peak_rpm,peak_trq,max_temp,score
                    FROM runs WHERE engine_id=? AND COALESCE(deleted,0)=1 ORDER BY id DESC""", (eid,)).fetchall()
            runs = [{"id": r["id"], "ts": r["ts"], "peak_pwr": r["peak_pwr"], "peak_rpm": r["peak_rpm"],
                     "peak_trq": r["peak_trq"], "max_temp": r["max_temp"], "score": r["score"]} for r in rows]
            return self._send(200, {"runs": runs})
        m = re.fullmatch(r"/api/engines/(\d+)/runs", p)
        if m:
            eid = int(m.group(1))
            with LOCK, db() as c:
                eng = c.execute("SELECT * FROM engines WHERE id=?", (eid,)).fetchone()
                if not eng:
                    return self._send(404, {"error": "engine not found"})
                rows = c.execute("""SELECT id,ts,peak_pwr,peak_rpm,peak_trq,max_temp,score,assessment,prediction,debrief,canon
                    FROM runs WHERE engine_id=? AND COALESCE(deleted,0)=0 ORDER BY id DESC""", (eid,)).fetchall()

            def _canon_meta(raw):
                try:
                    cn = json.loads(raw or "null")
                except (TypeError, ValueError):
                    cn = None
                if isinstance(cn, dict):
                    return (True, cn.get("cls"), cn.get("tpl"))
                return (False, None, None)

            runs = []
            for r in rows:
                is_canon, cls, tpl = _canon_meta(r["canon"])
                runs.append({"id": r["id"], "ts": r["ts"], "peak_pwr": r["peak_pwr"], "peak_rpm": r["peak_rpm"],
                             "peak_trq": r["peak_trq"], "max_temp": r["max_temp"], "score": r["score"],
                             "assessment": json.loads(r["assessment"] or "{}"),
                             "prediction": json.loads(r["prediction"] or "null"),
                             "debrief": r["debrief"] or "", "is_canon": is_canon, "cls": cls, "tpl": tpl})
            return self._send(200, {"engine": eng_row(eng), "runs": runs})
        m = re.fullmatch(r"/api/runs/(\d+)", p)
        if m:
            with LOCK, db() as c:
                r = c.execute("SELECT * FROM runs WHERE id=?", (int(m.group(1)),)).fetchone()
                # Return the run's engine so the PDF/analytics take the label and scale
                # from the run itself, not from the engine currently selected in the UI.
                eng = c.execute("SELECT serial, type FROM engines WHERE id=?",
                                (r["engine_id"],)).fetchone() if r else None
            if not r:
                return self._send(404, {"error": "run not found"})
            return self._send(200, {"id": r["id"], "ts": r["ts"], "peak_pwr": r["peak_pwr"],
                                    "peak_rpm": r["peak_rpm"], "peak_trq": r["peak_trq"], "max_temp": r["max_temp"],
                                    "score": r["score"], "assessment": json.loads(r["assessment"] or "{}"),
                                    "prediction": json.loads(r["prediction"] or "null"),
                                    "debrief": r["debrief"] or "", "chart": json.loads(r["chart"] or "[]"),
                                    "marks": json.loads(r["marks"] or "[]"),
                                    "chat": json.loads(r["chat"] or "[]"),
                                    "canon": json.loads(r["canon"] or "null"),
                                    "engine": ({"serial": eng["serial"], "type": eng["type"]} if eng else None)})
        return self._send(404, {"error": "not found"})

    # ---- POST ----
    def _tester_ok(self, b=None):
        """True only for the active single tester: token (from the X-Rotax-Token header or
        the JSON body) must match the live lock and not be expired. Read-only GETs never
        call this; every endpoint that mutates persistent data does."""
        tok = self.headers.get("X-Rotax-Token") or (b or {}).get("token")
        with LOCK:
            return bool(tok and tester_lock["token"] == tok and tester_lock["expires"] > time.time())

    def do_POST(self):
        p = self.path.split("?", 1)[0]
        b = self._body()
        if p == "/api/login":
            return self._login(b)
        if p == "/api/session/ping":
            tok = b.get("token"); now = time.time(); ok = False
            with LOCK:
                if tok and tester_lock["token"] == tok:
                    tester_lock["expires"] = now + load_config()["ttl"]; ok = True
            return self._send(200, {"ok": ok})
        if p == "/api/stand/live":
            # Only the active tester (matching lock token) may publish live state.
            tok = b.get("token"); now = time.time(); ok = False
            with LOCK:
                if tok and tester_lock["token"] == tok:
                    live_feed.update(tel=b.get("tel"), ts=now, by=tester_lock["user"])
                    ok = True
            return self._send(200, {"ok": ok})
        if p == "/api/logout":
            tok = b.get("token")
            with LOCK:
                if tok and tester_lock["token"] == tok:
                    tester_lock.update(token=None, expires=0.0, user=None)
            return self._send(200, {"ok": True})
        # Everything below writes persistent data (add engine/run, soft-delete/restore/purge,
        # rules, run chat) — require the active tester. Read-only GETs stay open for observers.
        mutating = (p in ("/api/engines", "/api/rules", "/api/runs/delete", "/api/runs/restore",
                          "/api/runs/purge") or re.fullmatch(r"/api/(engines/\d+/runs|runs/\d+/chat)", p) is not None)
        if mutating and not self._tester_ok(b):
            return self._send(403, {"error": "tester role required"})
        if p == "/api/engines":
            return self._add_engine(b)
        if p == "/api/rules":
            return self._add_rule(b)
        if p == "/api/runs/delete":     # soft-delete -> recycle bin
            raw_ids = b.get("ids")
            ids = ([int(x) for x in raw_ids if isinstance(x, int) or (isinstance(x, str) and x.isdigit())][:500]
                   if isinstance(raw_ids, list) else [])
            if ids:
                q = ",".join("?" * len(ids))
                with LOCK, db() as c:
                    c.execute(f"UPDATE runs SET deleted=1 WHERE id IN ({q})", ids); c.commit()
            return self._send(200, {"ok": True, "deleted": len(ids)})
        if p == "/api/runs/restore":    # bring back from the recycle bin
            raw_ids = b.get("ids")
            ids = ([int(x) for x in raw_ids if isinstance(x, int) or (isinstance(x, str) and x.isdigit())][:500]
                   if isinstance(raw_ids, list) else [])
            if ids:
                q = ",".join("?" * len(ids))
                with LOCK, db() as c:
                    c.execute(f"UPDATE runs SET deleted=0 WHERE id IN ({q})", ids); c.commit()
            return self._send(200, {"ok": True, "restored": len(ids)})
        if p == "/api/runs/purge":      # permanently drop (only items already in trash)
            raw_ids = b.get("ids")
            ids = ([int(x) for x in raw_ids if isinstance(x, int) or (isinstance(x, str) and x.isdigit())][:500]
                   if isinstance(raw_ids, list) else [])
            if ids:
                q = ",".join("?" * len(ids))
                with LOCK, db() as c:
                    c.execute(f"DELETE FROM runs WHERE id IN ({q}) AND COALESCE(deleted,0)=1", ids); c.commit()
            return self._send(200, {"ok": True, "purged": len(ids)})
        if p == "/api/rules/assist":
            return self._rule_assist(b)
        if p == "/api/assistant/chat":
            return self._chat(b)
        if p == "/api/translate":
            return self._translate(b)
        m = re.fullmatch(r"/api/runs/(\d+)/chat", p)
        if m:
            return self._save_run_chat(int(m.group(1)), b)
        m = re.fullmatch(r"/api/engines/(\d+)/runs", p)
        if m:
            return self._add_run(int(m.group(1)), b)
        return self._send(404, {"error": "not found"})

    # ---- PUT ----
    def do_PUT(self):
        p = self.path.split("?", 1)[0]
        b = self._body()
        if not self._tester_ok(b):
            return self._send(403, {"error": "tester role required"})
        m = re.fullmatch(r"/api/rules/(\d+)", p)
        if m:
            return self._update_rule(int(m.group(1)), b)
        return self._send(404, {"error": "not found"})

    # ---- DELETE ----
    def do_DELETE(self):
        p = self.path.split("?", 1)[0]
        if not self._tester_ok():   # token from the X-Rotax-Token header
            return self._send(403, {"error": "tester role required"})
        m = re.fullmatch(r"/api/engines/(\d+)", p)
        if m:
            with LOCK, db() as c:
                c.execute("DELETE FROM engines WHERE id=?", (int(m.group(1)),)); c.commit()
            return self._send(200, {"ok": True})
        m = re.fullmatch(r"/api/runs/(\d+)", p)
        if m:
            with LOCK, db() as c:
                c.execute("DELETE FROM runs WHERE id=?", (int(m.group(1)),)); c.commit()
            return self._send(200, {"ok": True})
        m = re.fullmatch(r"/api/rules/(\d+)", p)
        if m:
            with LOCK, db() as c:
                c.execute("DELETE FROM rules WHERE id=?", (int(m.group(1)),)); c.commit()
            return self._send(200, {"ok": True})
        return self._send(404, {"error": "not found"})

    # ---- handlers ----
    def _login(self, b):
        cfg = load_config(); ip = client_ip(self); now = time.time()
        role = b.get("role"); user = str(b.get("user", "")); pw = str(b.get("pass", ""))
        auto = False
        if not role and ip in cfg["whitelist"]:
            role = "tester"; user = cfg["tester"]["user"]; auto = True
        elif role in ("tester", "observer"):
            exp = cfg[role]
            if user != exp["user"] or pw != exp["pass"]:
                return self._send(401, {"ok": False, "error": "bad_credentials", "ip": ip})
        else:
            return self._send(200, {"ok": False, "auto": False, "ip": ip})
        if role == "observer":
            return self._send(200, {"ok": True, "role": "observer", "user": user,
                                    "token": secrets.token_hex(8), "ip": ip})
        with LOCK:
            if tester_lock["token"] and tester_lock["expires"] > now:
                # A whitelisted second device drops to observer automatically (the
                # rule: only one tester; the rest watch). A manual tester login gets
                # 409 so the operator sees why and can choose observer or wait.
                if auto:
                    return self._send(200, {"ok": True, "role": "observer", "user": user,
                                            "token": secrets.token_hex(8), "auto": True,
                                            "by": tester_lock["user"], "ip": ip})
                return self._send(409, {"ok": False, "error": "tester_busy", "by": tester_lock["user"], "ip": ip})
            tok = secrets.token_hex(16); tester_lock.update(token=tok, expires=now + cfg["ttl"], user=user)
        return self._send(200, {"ok": True, "role": "tester", "user": user, "token": tok, "auto": auto, "ip": ip})

    def _add_engine(self, b):
        serial = str(b.get("serial", "")).strip()[:64]
        etype = str(b.get("type", "")).strip()
        if not serial:
            return self._send(400, {"error": "serial required"})
        if etype not in ENGINE_TYPES:
            return self._send(400, {"error": "unknown engine class"})
        now = _now()
        with LOCK, db() as c:
            cur = c.execute("INSERT INTO engines(serial,type,created_at) VALUES(?,?,?)", (serial, etype, now))
            c.commit()
            r = c.execute("SELECT * FROM engines WHERE id=?", (cur.lastrowid,)).fetchone()
        return self._send(201, eng_row(r))

    def _add_run(self, eid, b):
        chart = b.get("chart") or []
        if not isinstance(chart, list):
            chart = []
        chart = chart[:2000]
        peak = b.get("peak") or {}
        if not isinstance(peak, dict):
            return self._send(400, {"error": "invalid peak (want object)"})
        try:
            # int(float(...)) tolerates "1500.0"; invalid input -> 400, not a 500 stack trace.
            # int(float("inf")) raises OverflowError (an ArithmeticError, not ValueError), and
            # json.loads accepts Infinity/NaN by default — reject non-finite before int()/storage.
            pwf = float(peak.get("pwr") or 0); rpf = float(peak.get("rpm") or 0)
            ptf = float(peak.get("trq") or 0); mtf = float(peak.get("temp") or 0)
            if not all(-1e12 < v < 1e12 for v in (pwf, rpf, ptf, mtf)):  # also excludes NaN (all comparisons false)
                return self._send(400, {"error": "invalid peak fields (non-finite)"})
            pp = pwf; pr = int(rpf); pt = ptf; mt = mtf
        except (TypeError, ValueError):
            return self._send(400, {"error": "invalid peak fields"})
        prediction = b.get("prediction")
        marks = b.get("marks") or []
        if not isinstance(marks, list):
            marks = []
        marks = marks[:200]  # cap, like chart — do not store an arbitrarily large array
        canon = b.get("canon")  # {cls,label,segs,segMetrics} for a canonical-test run; else None
        if not isinstance(canon, dict):
            canon = None
        else:
            # cap the arrays (like chart[:2000]/marks[:200]) so a client can't bloat the DB;
            # the canonical test has ~13 phases, 64 is generous headroom.
            for k in ("segMetrics", "segs"):
                v = canon.get(k)
                canon[k] = v[:64] if isinstance(v, list) else []
            cls = canon.get("cls"); canon["cls"] = cls if isinstance(cls, str) else None
            lbl = canon.get("label"); canon["label"] = (lbl if isinstance(lbl, str) else "")[:64]
        with LOCK, db() as c:
            eng = c.execute("SELECT * FROM engines WHERE id=?", (eid,)).fetchone()
            if not eng:
                return self._send(404, {"error": "engine not found"})
            a = assess(c, pp, pr, pt, mt, eng["type"], canon)
            eng_label = f"{eng['type']} {eng['serial']}"
        # LLM debrief OUTSIDE the lock (can be slow).
        debrief = gen_debrief(eng_label, peak, a, b.get("lang", "en"))
        now = _now()
        with LOCK, db() as c:
            try:
                cur = c.execute("""INSERT INTO runs(engine_id,ts,peak_pwr,peak_rpm,peak_trq,max_temp,
                    score,assessment,chart,prediction,debrief,marks,canon) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)""",
                    (eid, now, pp, pr, pt, mt, a["overall"], json.dumps(a), json.dumps(chart),
                     json.dumps(prediction), debrief, json.dumps(marks), json.dumps(canon)))
                c.commit(); rid = cur.lastrowid
            except sqlite3.IntegrityError:
                # Engine deleted (ON DELETE CASCADE) during the LLM debrief outside the lock.
                return self._send(409, {"error": "engine was deleted during the run"})
        # debrief_ai — whether THIS debrief came from the model (not the deterministic fallback):
        # the front end updates its badge from it, otherwise the badge sticks at its page-load state.
        return self._send(201, {"id": rid, "ts": now, "score": a["overall"], "assessment": a,
                                "prediction": prediction, "debrief": debrief,
                                "debrief_ai": LLM_STATE["ok"] is True})

    def _valid_rule(self, b):
        name = str(b.get("name", "")).strip()[:80]
        metric = str(b.get("metric", "")).strip()
        op = str(b.get("op", "")).strip()
        rec = str(b.get("recommendation", "")).strip()[:600]
        sev = str(b.get("severity", "info")).strip()
        if not name or metric not in METRICS or op not in OPS or not rec:
            return None, "name, metric, op and recommendation are required"
        if sev not in SEVERITIES:
            sev = "info"
        try:
            thr = float(b.get("threshold"))
            # rank: guard int() (otherwise "high"/a list killed the connection), and `is None`
            # instead of `or 5` so that a valid rank=0 does not turn into 5.
            rv = b.get("rank")
            rank = 5 if rv is None else int(rv)
        except (TypeError, ValueError):
            return None, "threshold and rank must be numbers"
        active = 1 if b.get("active", True) else 0
        return {"name": name, "metric": metric, "op": op, "threshold": thr, "severity": sev,
                "rank": rank, "recommendation": rec, "active": active}, None

    def _add_rule(self, b):
        v, err = self._valid_rule(b)
        if err:
            return self._send(400, {"error": err})
        now = _now()
        with LOCK, db() as c:
            cur = c.execute("""INSERT INTO rules(name,metric,op,threshold,severity,rank,recommendation,active,updated_at)
                VALUES(?,?,?,?,?,?,?,?,?)""", (v["name"], v["metric"], v["op"], v["threshold"],
                v["severity"], v["rank"], v["recommendation"], v["active"], now))
            c.commit()
            r = c.execute("SELECT * FROM rules WHERE id=?", (cur.lastrowid,)).fetchone()
        return self._send(201, rule_row(r))

    def _update_rule(self, rid, b):
        v, err = self._valid_rule(b)
        if err:
            return self._send(400, {"error": err})
        now = _now()
        with LOCK, db() as c:
            if not c.execute("SELECT 1 FROM rules WHERE id=?", (rid,)).fetchone():
                return self._send(404, {"error": "rule not found"})
            c.execute("""UPDATE rules SET name=?,metric=?,op=?,threshold=?,severity=?,rank=?,
                recommendation=?,active=?,updated_at=? WHERE id=?""",
                (v["name"], v["metric"], v["op"], v["threshold"], v["severity"], v["rank"],
                 v["recommendation"], v["active"], now, rid))
            c.commit()
            r = c.execute("SELECT * FROM rules WHERE id=?", (rid,)).fetchone()
        return self._send(200, rule_row(r))

    def _rule_assist(self, b):
        draft = str(b.get("draft", "")).strip()[:1500]
        instruction = str(b.get("instruction", "")).strip()[:400]
        if not draft and not instruction:
            return self._send(400, {"error": "draft or instruction required"})
        system = ("You help a race mechanic phrase a dynamometer recommendation rule's TEXT. "
                  "Return ONLY the improved recommendation text: one or two clear, actionable "
                  "sentences a mechanic can follow (jetting, gearing, ignition, cooling, checks). "
                  "No preamble, no quotes, no lists. Answer in English.")
        user = f"Current draft: {draft or '(empty)'}"
        if instruction:
            user += f"\nMechanic's instruction: {instruction}"
        txt = llm_call(system, [{"role": "user", "content": user}], 300)
        if txt is None:
            return self._send(200, {"ok": False, "error": "ai_unavailable"})
        return self._send(200, {"ok": True, "text": txt})

    def _save_run_chat(self, rid, b):
        """Attach a finished assistant conversation to a run: it is shown in the
        "Analytics & AI" modal below the debrief. Appends — a run can collect several chats."""
        msgs = b.get("messages") or []
        if not isinstance(msgs, list):
            return self._send(400, {"error": "invalid messages (want array)"})
        clean = []
        for m in msgs[-60:]:
            if not isinstance(m, dict):
                continue
            content = str(m.get("content", "")).strip()[:2000]
            if content:
                clean.append({"role": "assistant" if m.get("role") == "assistant" else "user",
                              "content": content})
        if not clean:
            return self._send(400, {"error": "empty chat"})
        with LOCK, db() as c:
            row = c.execute("SELECT chat FROM runs WHERE id=?", (rid,)).fetchone()
            if not row:
                return self._send(404, {"error": "run not found"})
            prev = json.loads(row["chat"] or "[]")
            merged = (prev + clean)[-120:]
            c.execute("UPDATE runs SET chat=? WHERE id=?", (json.dumps(merged), rid))
        return self._send(200, {"ok": True, "saved": len(clean), "total": len(merged)})

    def _translate(self, b):
        # On-demand translation of a stored artifact (e.g. a run debrief written in
        # another language) into English. Read-only: nothing is persisted, the stored text is unchanged.
        text = str(b.get("text", "")).strip()[:4000]
        if not text:
            return self._send(400, {"ok": False, "error": "no text"})
        system = ("Translate the user's text into English. Keep all numbers, units and "
                  "technical terms exact; preserve the impersonal, formal engineering register. "
                  "Output ONLY the translation, with no preamble or quotation marks.")
        txt = llm_call(system, [{"role": "user", "content": text}], 500)
        if txt:
            return self._send(200, {"ok": True, "text": txt})
        return self._send(200, {"ok": False, "text": text})

    def _chat(self, b):
        msg = str(b.get("message", "")).strip()[:2000]
        if not msg:
            return self._send(400, {"error": "message required"})
        history = b.get("history") or []
        if not isinstance(history, list):
            history = []
        messages = []
        for h in history[-8:]:
            if not isinstance(h, dict):
                continue
            role = "assistant" if h.get("role") == "assistant" else "user"
            content = str(h.get("content", ""))[:2000]
            if content:
                messages.append({"role": role, "content": content})
        messages.append({"role": "user", "content": msg})
        system = (
            "You are a technical assistant for a kart-engine dynamometer team. You ONLY answer "
            f"questions about {ASSISTANT_SCOPE}. If a question is outside this scope, do NOT answer "
            f"it — instead reply exactly: 'OUT_OF_SCOPE'. Otherwise answer concisely and practically. "
            "Never invent numbers. For regulations, homologation limits or exact tolerances, give the "
            "general principle and say the figure must be checked against the current official document "
            "for the class — do not state a specific limit as fact unless you are certain. "
            "Answer in English.")
        txt = llm_call(system, messages, 700)
        if txt is None:
            return self._send(200, {"ok": False, "error": "ai_unavailable"})
        if txt.strip().upper().startswith("OUT_OF_SCOPE"):
            oos = (f"I only answer technical questions about {ASSISTANT_SCOPE}. "
                   "Please rephrase your question within that scope.")
            return self._send(200, {"ok": True, "out_of_scope": True, "reply": oos})
        return self._send(200, {"ok": True, "reply": txt})


def probe_llm():
    """One tiny call at startup so /api/health knows whether the AI really works —
    a configured key is not the same as a usable one (it can be over its usage limit)."""
    llm_call("Reply with OK.", [{"role": "user", "content": "OK"}], 4)
    sys.stderr.write("llm probe: ok=%s reason=%s\n" % (LLM_STATE["ok"], LLM_STATE["reason"]))


if __name__ == "__main__":
    init_db()
    threading.Thread(target=probe_llm, daemon=True).start()
    ThreadingHTTPServer(ADDR, H).serve_forever()

# ADR-0011 — Cockpit and backend (option A): hostd is the DAQ, the cockpit is the product UI

Status: **revised 2026-07-26 (option A)** — the original "Decision" below (Go dashboard
= canon, standalone server = showcase) was built on a false premise and is CANCELLED by the section "Revision
2026-07-26" at the bottom. Read that first. Related to ADR-0007 (server dashboard application), ADR-0013 (Go owns
analytics; superseded ADR-0008), ADR-0009 (LLM debrief, deferred), ADR-G8 (pivot to
engine-dyno).

## Context
Historically **two** dashboards emerged, and they diverged:

- **Repo dashboard** — `03_software/dashboard/index.html`, works via `hostd`
  (Go) → Postgres/Timescale, API v1 + WebSocket, RBAC (viewer/operator/engineer/
  admin), migrations, tests, engine-dyno screens (2nd channel cockpit, "crankshaft vs
  factory targets", "engine health", "tuning session"). In git, under CI.
- **Standalone server demo** — a separate web server (`index.html` +
  `rotax_api.py`, Python stdlib + SQLite, Anthropic key in
  `config.yaml`). **Outside git.** Stronger in UX and "selling" features: info modal,
  rules editor, AI debrief/chat, setting risks, large visualization. But: no
  production-grade RBAC model, a separate stack (Python/SQLite instead of Go/Postgres),
  rules and figures diverged from the repo (ADR-0008 violated).

Keeping both as "canon" means duplicated rules/analytics, double maintenance and
the risk that demo figures (not reviewed) are passed off as product figures.

## Decision
1. **The product canon is the repo dashboard (Go `hostd` + Postgres + API v1 + RBAC).**
   Only it goes through review, tests, migrations and deployment behind the shared reverse proxy.
   All new product features go here.
2. **The standalone server demo remains a separate showcase outside git** (sales/presentation), NOT a source
   of truth. Its role is a quick public UX showcase without production infrastructure.
   Simulated demo figures are not carried into the product without calibration/review.
3. **The single source of rules and references is in the repo, owned by Go** (ADR-0013):
   `internal/analytics/*.json` (rules) + `intelligence/reference/engine_reference.json`
   (references). The demo is a separate simulation showcase: its rules/figures are
   illustrative and are NOT required to match the canon (see "Ratification").
4. **Good demo ideas are ported INTO the repo dashboard** (not the other way round), on top of
   the `hostd` API + RBAC.

## Consolidation plan
Port from demo → repo dashboard, in increments (each a vertical slice + tests):

1. **Info modal/onboarding** — static engine-dyno content (mechanics: retarder reaction arm
   on the stand shaft, RWT420 as a removable 2nd channel; no hub terminology).
   Pure frontend, no backend.
2. **AI run debrief** — ADR-0009 and the `intelligence` debrief already exist; surface it in
   the repo dashboard UI via `hostd` (key server-side, not in the browser/not in git).
3. **Rules editor** — already canonicalized in `session_rules.json` (ADR-0008);
   provide a UI editor on top of `hostd`, writing to the canon, not to a separate DB.
4. **Visualization** — setpoint change risks + abbreviations under the chart; dashed
   factory reference on the crankshaft chart (carry over from the engine-dyno screens).
5. **Condition score 0–100** — compute at the crankshaft against the class factory target
   (`engine_reference.json`), not from arbitrary constants (the demo gave 100/100).

Order: 1 → 4 → 5 → 3 → 2 (frontend, cheap items first; AI/rules last,
since they touch the backend and keys).

## Consequences
- One codebase under review/tests/CI; the demo does not block production.
- The demo can be frozen or continued as a showcase — but it stops being
  a "second canon"; the rules/figures divergence is closed by ADR-0008.
- An owner decision is required: (a) freeze the demo after porting key features, or
  (b) keep the demo as a read-only showcase pulling data from the repo canon.

## Appendix — state as of 2026-07-24 (working decision for the cycle)

Reconciliation of the repo dashboard (`dashboard/index.html`) against the demo, so that the divergence is
**intentional and documented**, not accidental drift:

- **Already in the repo canon** (backend + screens): reduction to the crankshaft, "engine
  health", baseline comparison, deterministic recommendations (`hostd` API +
  `intelligence`), reference to the class factory target. The single source of rules/references is
  in the repo (ADR-0008). The dashboard is now under a CI syntax gate (`ci.yml` job `dashboard`).
- **Remains demo-only (porting = roadmap work, not debt):** display of the 0–100 score,
  the setpoint change "risks" table with markers on the chart, the PDF report — deterministic,
  ported in increments on top of the `hostd` API without secrets.
- **AI debrief + chat (plan item 2) — owner decision (#6 secrets).** Working default
  for this cycle: **AI remains a demo showcase feature**, canon = deterministic analytics.
  Moving AI into the canon requires a live Anthropic key in the repo deployment + an approach to
  secret management (env/Vault/cloud) and rotation of the experimental key — this is
  the owner's infrastructure choice, not a coding task. Until then AI is not moved into the repo canon.

Result: the "debt of two undefined canons" is closed — the direction and per-feature decisions
are fixed. The remaining deterministic port is ordinary roadmap work; the AI port
is unblocked by the owner's decision on secrets.

## Revision 2026-07-26 (OPTION A — CANCELS the "Decision" and "Ratification" above)

The previous decision was based on the false premise that `03_software/dashboard/index.html`
(Go hostd) is the product and `03_software/demo/index.html` is a showcase mock-up. **This
is wrong.** The owner confirmed the real architecture ("option A"):

- **`hostd` (Go) is a source-agnostic DAQ/control backend.** It "doesn't care what is connected"
  — the Nano emulator or the live stand (SIL / serial / MQTT). Telemetry ingestion, setpoints,
  run storage (Postgres), API v1 + WS, RBAC, host supervisor.
- **`03_software/demo/index.html` is the PRODUCT cockpit** (UI), not a showcase. It
  **does not change** between the emulator and hardware — that was the goal. The folder name `demo/`
  is historical and misleading.
- **`rotax_api.py` (Python) is the cockpit backend:** run storage (SQLite) + AI
  (LLM debrief, chat, help with rules). Running AI in production through Python is fine.
- **`03_software/dashboard/index.html` (Go hostd, no AI)** is an earlier/minimal
  UI; compared with it, the cockpit is the main one. Its fate (merge into the cockpit or keep as
  a thin hostd UI) is an open roadmap question, not debt.

What this changes compared with the decision above:
- The `demo/` cockpit **stays in the repo** as the product (it had been deleted by mistake earlier;
  the deletion was reverted). It is deployed to a separate server (static files + `rotax_api.py`); secrets
  (Anthropic key, passwords) live only in `config.yaml` on the server and are not stored in git.
- "The demo is a showcase and does not pose as the product" from the ratification is **withdrawn**: the cockpit
  is the product, and its source independence (the same UI on the Nano/stand via hostd) is
  a feature, not a caveat.
- ADR-0013 (Go owns analytics) remains in force for **hostd-side** analytics;
  the cockpit's product analytics/AI live in `rotax_api.py` (Python) — a separate layer,
  not the removed `intelligence/` duplicate.

The cockpit info modal has been brought in line with engine-dyno terminology (obsolete hub-dyno fallbacks
removed; the glossary is the single source).

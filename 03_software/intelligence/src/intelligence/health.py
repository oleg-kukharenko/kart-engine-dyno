# SPDX-License-Identifier: Apache-2.0
"""health.py — reference implementation (engine-dyno wear analytics).

Reference/starter code for the intelligence layer. Repo canon stays the dev-assistant's.

Two comparison axes (never mix):
  1) reality vs CLASS REFERENCE (engine_reference.json) — "how far from the class ideal".
  2) reality vs the engine's OWN baseline (fresh after rebuild) — wear/degradation.

Curves are lists of (n, torque_nm, power_kw). For wear, compare crank curves (or self-consistent
axle curves if the chain is unchanged). Pure stdlib, runnable.
"""

from __future__ import annotations

from bisect import bisect_left


def _interp(xs, ys, x):
    if x <= xs[0]:
        return ys[0]
    if x >= xs[-1]:
        return ys[-1]
    i = bisect_left(xs, x)
    x0, x1, y0, y1 = xs[i - 1], xs[i], ys[i - 1], ys[i]
    return y0 + (y1 - y0) * (x - x0) / (x1 - x0)


def _peak_power(curve):
    n_at, p_max = None, -1.0
    for n, _, p in curve:
        if p > p_max:
            p_max, n_at = p, n
    return p_max, n_at


def _resample(curve, grid):
    ns = [c[0] for c in curve]
    ts = [c[1] for c in curve]
    ps = [c[2] for c in curve]
    return [(g, _interp(ns, ts, g), _interp(ns, ps, g)) for g in grid]


def compare_to_baseline(current, baseline, band=None):
    """Wear vs the engine's own baseline. Returns metrics + flags.

    current, baseline: list of (n, torque_nm, power_kw).
    """
    cur_pk, cur_n = _peak_power(current)
    base_pk, base_n = _peak_power(baseline)
    drop_pct = 100.0 * (base_pk - cur_pk) / base_pk if base_pk else 0.0
    peak_shift = cur_n - base_n

    grid = [n for n, _, _ in baseline]
    cur_r = _resample(current, grid)
    # region deltas (low / mid / top thirds of the rpm span)
    k = len(grid)
    thirds = {
        "low": slice(0, k // 3),
        "mid": slice(k // 3, 2 * k // 3),
        "top": slice(2 * k // 3, k),
    }
    region_torque_drop = {}
    for name, sl in thirds.items():
        b = [baseline[j][1] for j in range(k)][sl]
        c = [cur_r[j][1] for j in range(k)][sl]
        if b and sum(b):
            region_torque_drop[name] = 100.0 * (sum(b) - sum(c)) / sum(b)

    flags = []
    if drop_pct >= 3:
        flags.append(f"peak_power_drop_{drop_pct:.1f}pct")
    if region_torque_drop.get("top", 0) >= 5:
        flags.append("top_end_loss (rings/bearings/reeds)")
    if region_torque_drop.get("low", 0) >= 5 or region_torque_drop.get("mid", 0) >= 5:
        flags.append("low_mid_loss (crank seals / air leak?)")
    if abs(peak_shift) >= 800:
        flags.append(f"peak_rpm_shift_{peak_shift:+.0f} (ports/valve/pipe)")

    return {
        "peak_power_kw": round(cur_pk, 2),
        "baseline_peak_kw": round(base_pk, 2),
        "peak_power_drop_pct": round(drop_pct, 2),
        "peak_rpm_shift": round(peak_shift),
        "region_torque_drop_pct": {k2: round(v, 1) for k2, v in region_torque_drop.items()},
        "flags": flags,
    }


def compare_to_reference(crank_curve, reference_engine):
    """Axis 1: reality (crank) vs class reference. reference_engine: entry from engine_reference.json."""
    cur_pk, cur_n = _peak_power(crank_curve)
    ref_kw = reference_engine.get("power_kw")
    ref_n = reference_engine.get("power_rpm")
    out = {"class": reference_engine.get("name"), "peak_power_kw": round(cur_pk, 2)}
    if ref_kw:
        out["pct_of_class_target"] = round(100.0 * cur_pk / ref_kw, 1)
        out["class_target_kw"] = ref_kw
    if ref_n and cur_n is not None:
        out["peak_rpm_vs_class"] = round(cur_n - ref_n)
    return out


def hours_trend(history):
    """history: list of (engine_hours, peak_power_kw) -> simple slope kW/hour + verdict."""
    if len(history) < 2:
        return {"trend_kw_per_hour": None, "verdict": "insufficient data"}
    h = sorted(history)
    (h0, p0), (h1, p1) = h[0], h[-1]
    slope = (p1 - p0) / (h1 - h0) if h1 != h0 else 0.0
    total_drop = 100.0 * (p0 - p1) / p0 if p0 else 0.0
    verdict = "stable"
    if slope < -0.02 or total_drop > 8:
        verdict = "approaching rebuild"
    if slope < -0.1:
        verdict = "sharp drop — inspect now"
    return {
        "trend_kw_per_hour": round(slope, 4),
        "total_drop_pct": round(total_drop, 1),
        "verdict": verdict,
    }


if __name__ == "__main__":
    import plant_model as pm

    ref = pm.load_reference()
    eng = pm.EngineModel(ref["rotax_125_senior_max_evo"])
    baseline = eng.curve(step=500)
    # synthetic worn engine: -4% torque overall, extra -6% on the top third
    worn = []
    ns = [c[0] for c in baseline]
    for n, t, _ in baseline:
        f = 0.96 - (0.06 if n >= ns[0] + 2 * (ns[-1] - ns[0]) / 3 else 0.0)
        tt = t * f
        worn.append((n, tt, tt * (6.2832 * n / 60) / 1000))
    print("vs baseline:", compare_to_baseline(worn, baseline))
    print("vs class   :", compare_to_reference(worn, ref["rotax_125_senior_max_evo"]))
    print("hours trend:", hours_trend([(0, 22.0), (10, 21.5), (25, 20.6)]))

# SPDX-License-Identifier: Apache-2.0
"""Phase 1 engine-dyno intelligence: plant model, transmission eta-map, wear health."""

from intelligence import health as hp
from intelligence import plant_model as pm
from intelligence import transmission as tx


def test_reference_loads_by_id():
    ref = pm.load_reference()
    assert "rotax_125_senior_max_evo" in ref
    assert ref["rotax_125_senior_max_evo"]["power_kw"] == 22.0


def test_engine_curve_peak_matches_class():
    ref = pm.load_reference()
    eng = pm.EngineModel(ref["rotax_125_senior_max_evo"])
    peak = max(p for _, _, p in eng.curve())
    assert 18.0 < peak < 26.0


def test_reduction_engine_to_shaft():
    red = pm.Reduction(i=5.0, eta=0.95)
    n_s, M_s = red.engine_to_shaft(11500, 18.0)
    assert abs(n_s - 2300.0) < 1.0  # rpm dropped by i
    assert M_s > 18.0  # torque up by i*eta
    for kwargs in ({"i": 0.0}, {"i": -5.0}, {"i": 5.0, "eta": 0.0}):
        try:
            pm.Reduction(**kwargs)
        except ValueError:
            pass
        else:
            raise AssertionError(f"Reduction accepted invalid params {kwargs}")


def test_eta_map_axle_to_crank_and_determinism():
    i, eta_true = 5.0, 0.94
    samples = [(n, 20.0, n / i, 20.0 * i * eta_true) for n in range(6000, 12001, 500)]
    m = tx.EtaMap.from_dual_channel(samples, ratio_i=i)
    n_eng, M_eng, _ = m.axle_to_crank(11500 / i, 20.0 * i * eta_true)
    assert abs(n_eng - 11500) < 50
    assert abs(M_eng - 20.0) < 1.0
    assert tx.EtaMap.from_dual_channel(samples, ratio_i=i).to_dict() == m.to_dict()


def test_eta_map_uses_torque_axis_at_same_rpm():
    samples = [
        (10000.0, 10.0, 2000.0, 40.0),  # eta clips to 0.80
        (10000.0, 20.0, 2000.0, 99.0),  # eta clips to 0.99
    ]
    m = tx.EtaMap.from_dual_channel(samples, ratio_i=5.0)
    assert abs(m.eta(2000.0, 40.0) - 0.80) < 1e-9
    assert abs(m.eta(2000.0, 99.0) - 0.99) < 1e-9
    _, torque, _ = m.axle_to_crank(2000.0, 99.0)
    assert abs(torque - 20.0) < 0.1


def test_health_detects_wear_deterministically():
    ref = pm.load_reference()
    eng = pm.EngineModel(ref["rotax_125_senior_max_evo"])
    baseline = eng.curve(step=500)
    worn = [(n, t * 0.94, t * 0.94 * (6.2832 * n / 60) / 1000) for n, t, _ in baseline]
    res = hp.compare_to_baseline(worn, baseline)
    assert 4.0 < res["peak_power_drop_pct"] < 8.0
    assert hp.compare_to_baseline(worn, baseline) == res  # deterministic
    ref_res = hp.compare_to_reference(worn, ref["rotax_125_senior_max_evo"])
    assert ref_res["class"] == "Rotax 125 Senior MAX EVO"
    trend = hp.hours_trend([(0, 22.0), (10, 21.5), (25, 20.6)])
    assert trend["trend_kw_per_hour"] < 0

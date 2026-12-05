# SPDX-License-Identifier: Apache-2.0
"""transmission.py — reference implementation (engine-dyno).

Reference/starter code for the intelligence layer. Repo canon stays the dev-assistant's.
Builds the transmission-loss map eta(n,M) from synchronous dual-channel logs (engine side
and stand/axle side), then corrects axle measurements back to the crank.

Two-phase use:
  1) With the removable torque sensor: log (n_eng, M_eng, n_axle, M_axle) synchronously,
     build eta(n,M).  eta = P_axle / P_eng.
  2) Sensor removed: measure axle only, correct to crank via the stored eta map + ratio i.

Pure stdlib, dependency-free, runnable.
"""

from __future__ import annotations

import math


def _p_kw(n, M):
    return M * (2 * math.pi * n / 60.0) / 1000.0


class EtaMap:
    """eta as a function of stand-shaft (axle) rpm and torque, on a coarse grid.

    Stored as a list of (n_axle, M_axle, eta) points; queried by nearest-with-interpolation
    over rpm (the dominant dependency). Good enough as a correction (see Etalonnye doc).
    """

    def __init__(self, points, ratio_i):
        # points: list of (n_axle, M_axle, eta)
        self.i = float(ratio_i)
        if self.i <= 0.0:
            raise ValueError("ratio_i must be positive")
        if not points:
            raise ValueError("eta map requires at least one point")
        # Keep both axes: eta changes with load as well as shaft speed.
        self._pts = sorted(points, key=lambda p: p[0])
        self._n_span = max(p[0] for p in self._pts) - min(p[0] for p in self._pts)
        self._m_span = max(p[1] for p in self._pts) - min(p[1] for p in self._pts)

    @classmethod
    def from_dual_channel(cls, samples, ratio_i, clip=(0.80, 0.99)):
        """samples: iterable of dict/tuple with n_eng, M_eng, n_axle, M_axle (synchronous).

        Accepts tuples (n_eng, M_eng, n_axle, M_axle) or dicts with those keys.
        """
        pts = []
        for s in samples:
            if isinstance(s, dict):
                n_e, M_e, n_a, M_a = s["n_eng"], s["M_eng"], s["n_axle"], s["M_axle"]
            else:
                n_e, M_e, n_a, M_a = s
            p_e = _p_kw(n_e, M_e)
            if p_e <= 1e-6:
                continue
            eta = _p_kw(n_a, M_a) / p_e
            eta = max(clip[0], min(clip[1], eta))
            pts.append((n_a, M_a, eta))
        if not pts:
            raise ValueError("no valid dual-channel samples")
        return cls(pts, ratio_i)

    def eta(self, n_axle, M_axle=None):
        if M_axle is None:
            M_axle = 0.0
        n_scale = self._n_span or 1.0
        m_scale = self._m_span or 1.0
        weighted, weights = 0.0, 0.0
        for n, m, e in self._pts:
            dn = (float(n_axle) - n) / n_scale
            dm = (float(M_axle) - m) / m_scale
            d2 = dn * dn + dm * dm
            if d2 <= 1e-12:
                return e
            w = 1.0 / d2
            weighted += e * w
            weights += w
        return weighted / weights

    def axle_to_crank(self, n_axle, M_axle):
        """Return (n_eng, M_eng, P_eng_kw) corrected to the crankshaft."""
        eta = self.eta(n_axle, M_axle)
        n_eng = n_axle * self.i
        M_eng = M_axle / (self.i * eta)
        return n_eng, M_eng, _p_kw(n_eng, M_eng)

    def to_dict(self):
        return {
            "ratio_i": self.i,
            "points": [{"n_axle": n, "M_axle": M, "eta": e} for n, M, e in self._pts],
        }


def crank_curve_from_axle_run(axle_samples, eta_map: EtaMap):
    """axle_samples: iterable of (n_axle, M_axle) -> list of (n_eng, M_eng, P_eng_kw)."""
    out = []
    for n_a, M_a in axle_samples:
        out.append(eta_map.axle_to_crank(n_a, M_a))
    return out


if __name__ == "__main__":
    # self-check on synthetic dual-channel data (i=5, true eta=0.94)
    i, eta_true = 5.0, 0.94
    samples = []
    for n_e in range(6000, 12001, 500):
        M_e = 20.0
        n_a = n_e / i
        M_a = M_e * i * eta_true
        samples.append((n_e, M_e, n_a, M_a))
    m = EtaMap.from_dual_channel(samples, ratio_i=i)
    n_eng, M_eng, P = m.axle_to_crank(11500 / i, 20.0 * i * eta_true)
    print(
        f"recovered crank: {n_eng:.0f} rpm, {M_eng:.2f} Nm, {P:.1f} kW "
        f"(expected ~11500 rpm, 20 Nm)"
    )

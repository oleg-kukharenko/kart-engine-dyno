# SPDX-License-Identifier: Apache-2.0
"""plant_model.py — reference implementation (engine-dyno).

Reference/starter code for the intelligence layer. Repo canon stays the dev-assistant's.
Builds an engine crank curve from engine_reference.json and models the reduction chain
(engine side <-> stand-shaft/axle side). Pure stdlib, dependency-free, runnable.

Coordinate of truth:
    n_shaft = n_eng / i
    M_shaft = M_eng * i * eta
    P = M * omega,  omega = 2*pi*n/60
"""

from __future__ import annotations

import json
import math
import os
from bisect import bisect_left


def _resolve_reference_path() -> str:
    env = os.environ.get("ROTAX_ENGINE_REFERENCE")
    if env:
        return env
    # SINGLE canonical copy: 03_software/intelligence/reference/engine_reference.json.
    # The Go analytics side keeps a go:embed mirror kept byte-identical by
    # TestEmbeddedEngineReferenceMatchCanonical; nothing else duplicates this file.
    here = os.path.dirname(os.path.abspath(__file__))  # .../src/intelligence
    return os.path.normpath(os.path.join(here, "..", "..", "reference", "engine_reference.json"))


REFERENCE_PATH = _resolve_reference_path()


def _interp(xs, ys, x):
    """Linear interpolation with flat ends. xs must be ascending."""
    if x <= xs[0]:
        return ys[0]
    if x >= xs[-1]:
        return ys[-1]
    i = bisect_left(xs, x)
    x0, x1, y0, y1 = xs[i - 1], xs[i], ys[i - 1], ys[i]
    return y0 + (y1 - y0) * (x - x0) / (x1 - x0)


def load_reference(path: str = REFERENCE_PATH) -> dict:
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    return {e["id"]: e for e in data["engines"]}


class EngineModel:
    """Crank-side model of one engine class, built from reference curve_anchors."""

    def __init__(self, engine: dict):
        self.id = engine["id"]
        self.name = engine.get("name", self.id)
        self.rpm_limit = engine.get("rpm_limit")
        emu = engine.get("emulator") or {}
        anchors = emu.get("curve_anchors")
        if not anchors:
            # fall back to a single peak-torque point
            t = engine.get("torque_nm") or emu.get("tmax_nm") or 0.0
            n = engine.get("torque_rpm") or 9000
            anchors = [[max(1000, n - 3000), t * 0.8], [n, t], [n + 3000, t * 0.85]]
        anchors = sorted(anchors)
        self._ns = [a[0] for a in anchors]
        self._ts = [a[1] for a in anchors]

    def torque(self, n: float) -> float:
        """Crank torque [Nm] at engine rpm n."""
        return _interp(self._ns, self._ts, n)

    def power_kw(self, n: float) -> float:
        """Crank power [kW] at engine rpm n."""
        return self.torque(n) * (2 * math.pi * n / 60.0) / 1000.0

    def curve(self, n_from=None, n_to=None, step=500):
        n_from = n_from or self._ns[0]
        n_to = n_to or (self.rpm_limit or self._ns[-1])
        out = []
        n = n_from
        while n <= n_to + 1e-6:
            out.append((n, self.torque(n), self.power_kw(n)))
            n += step
        return out


class Reduction:
    """Reduction chain engine <-> stand shaft."""

    def __init__(self, i: float, eta: float = 0.95):
        self.i = float(i)
        self.eta = float(eta)
        if self.i <= 0.0:
            raise ValueError("reduction ratio i must be positive")
        if self.eta <= 0.0:
            raise ValueError("reduction efficiency eta must be positive")

    def engine_to_shaft(self, n_eng, M_eng):
        return n_eng / self.i, M_eng * self.i * self.eta

    def shaft_to_engine(self, n_shaft, M_shaft):
        return n_shaft * self.i, M_shaft / (self.i * self.eta)


def shaft_curve_from_engine(engine: EngineModel, red: Reduction, step=500):
    """Return list of (n_shaft, M_shaft, P_kw) as the stand would see it."""
    out = []
    for n_eng, M_eng, _ in engine.curve(step=step):
        n_s, M_s = red.engine_to_shaft(n_eng, M_eng)
        P = M_s * (2 * math.pi * n_s / 60.0) / 1000.0
        out.append((n_s, M_s, P))
    return out


if __name__ == "__main__":
    ref = load_reference()
    eng = EngineModel(ref["rotax_125_senior_max_evo"])
    red = Reduction(i=5.0, eta=0.95)
    print(f"{eng.name}: peak power {max(p for _,_,p in eng.curve()):.1f} kW")
    n_s, M_s = red.engine_to_shaft(11500, eng.torque(11500))
    print(
        f"@engine 11500 rpm -> shaft {n_s:.0f} rpm, {M_s:.1f} Nm, "
        f"load cell {M_s/0.3/9.81:.0f} kgf ({M_s/0.3/981*100:.0f}% of 100kg)"
    )

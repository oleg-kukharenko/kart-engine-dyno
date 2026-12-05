// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"fmt"
	"math"
	"sort"
)

// EngineHealthMetrics mirrors intelligence.health.compare_to_baseline — wear of the
// current crank curve versus the engine's OWN baseline (fresh-after-rebuild
// "health passport"). Kept in Go/Python parity (same thresholds/flags).
type EngineHealthMetrics struct {
	PeakPowerKW      float64            `json:"peak_power_kw"`
	BaselinePeakKW   float64            `json:"baseline_peak_kw"`
	PeakPowerDropPct float64            `json:"peak_power_drop_pct"`
	PeakRPMShift     float64            `json:"peak_rpm_shift"`
	RegionTorqueDrop map[string]float64 `json:"region_torque_drop_pct"`
	Flags            []string           `json:"flags"`
	Status           string             `json:"status"` // healthy | watch | worn (dashboard verdict)
}

func healthPeakPower(curve [][3]float64) (pMax, nAt float64) {
	pMax = -1
	for _, c := range curve {
		if c[2] > pMax {
			pMax, nAt = c[2], c[0]
		}
	}
	return pMax, nAt
}

// healthInterp mirrors intelligence.health._interp (linear, clamped at ends,
// bisect_left lookup).
func healthInterp(xs, ys []float64, x float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	if x <= xs[0] {
		return ys[0]
	}
	if x >= xs[len(xs)-1] {
		return ys[len(ys)-1]
	}
	i := sort.SearchFloat64s(xs, x) // == bisect_left
	x0, x1, y0, y1 := xs[i-1], xs[i], ys[i-1], ys[i]
	if x1 == x0 {
		return y0
	}
	return y0 + (y1-y0)*(x-x0)/(x1-x0)
}

func roundTo(x float64, dp int) float64 {
	p := math.Pow(10, float64(dp))
	return math.Round(x*p) / p
}

// EngineHealth compares a current crank curve [[n, torque_nm, power_kw], ...] to a
// baseline crank curve and returns wear metrics + flags, mirroring health.py.
func EngineHealth(current, baseline [][3]float64) EngineHealthMetrics {
	curPk, curN := healthPeakPower(current)
	basePk, baseN := healthPeakPower(baseline)
	dropPct := 0.0
	if basePk != 0 {
		dropPct = 100.0 * (basePk - curPk) / basePk
	}
	peakShift := curN - baseN

	curNs := make([]float64, len(current))
	curTs := make([]float64, len(current))
	for i, c := range current {
		curNs[i], curTs[i] = c[0], c[1]
	}

	k := len(baseline)
	regions := []struct {
		name   string
		lo, hi int
	}{
		{"low", 0, k / 3},
		{"mid", k / 3, 2 * k / 3},
		{"top", 2 * k / 3, k},
	}
	regionDrop := map[string]float64{}
	for _, rg := range regions {
		var sumB, sumC float64
		for j := rg.lo; j < rg.hi; j++ {
			sumB += baseline[j][1]
			sumC += healthInterp(curNs, curTs, baseline[j][0])
		}
		if sumB != 0 {
			regionDrop[rg.name] = 100.0 * (sumB - sumC) / sumB
		}
	}

	flags := []string{}
	if dropPct >= 3 {
		flags = append(flags, fmt.Sprintf("peak_power_drop_%.1fpct", dropPct))
	}
	if regionDrop["top"] >= 5 {
		flags = append(flags, "top_end_loss (rings/bearings/reeds)")
	}
	if regionDrop["low"] >= 5 || regionDrop["mid"] >= 5 {
		flags = append(flags, "low_mid_loss (crank seals / air leak?)")
	}
	if math.Abs(peakShift) >= 800 {
		flags = append(flags, fmt.Sprintf("peak_rpm_shift_%+.0f (ports/valve/pipe)", peakShift))
	}

	// Dashboard verdict derived from the mirrored metrics (not part of health.py).
	status := "healthy"
	if dropPct >= 8 || len(flags) >= 2 {
		status = "worn"
	} else if len(flags) >= 1 {
		status = "watch"
	}

	rounded := make(map[string]float64, len(regionDrop))
	for kk, vv := range regionDrop {
		rounded[kk] = roundTo(vv, 1)
	}
	return EngineHealthMetrics{
		PeakPowerKW:      roundTo(curPk, 2),
		BaselinePeakKW:   roundTo(basePk, 2),
		PeakPowerDropPct: roundTo(dropPct, 2),
		PeakRPMShift:     math.Round(peakShift),
		RegionTorqueDrop: rounded,
		Flags:            flags,
		Status:           status,
	}
}

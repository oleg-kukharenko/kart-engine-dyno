// SPDX-License-Identifier: Apache-2.0

package analytics

import "testing"

func TestEngineHealthUniformWear(t *testing.T) {
	// baseline [[n, torque_nm, power_kw]]; current = baseline with a uniform 10% loss.
	baseline := [][3]float64{{6000, 20, 10}, {9000, 25, 20}, {12000, 20, 24}}
	current := [][3]float64{{6000, 18, 9}, {9000, 22.5, 18}, {12000, 18, 21.6}}

	m := EngineHealth(current, baseline)

	if m.BaselinePeakKW != 24 || m.PeakPowerKW != 21.6 {
		t.Fatalf("peaks: base=%v cur=%v", m.BaselinePeakKW, m.PeakPowerKW)
	}
	if m.PeakPowerDropPct != 10 {
		t.Fatalf("drop pct = %v, want 10", m.PeakPowerDropPct)
	}
	if m.PeakRPMShift != 0 {
		t.Fatalf("peak rpm shift = %v, want 0", m.PeakRPMShift)
	}
	for _, r := range []string{"low", "mid", "top"} {
		if got := m.RegionTorqueDrop[r]; got != 10 {
			t.Fatalf("region %s drop = %v, want 10", r, got)
		}
	}
	if len(m.Flags) != 3 { // peak_power_drop + top_end_loss + low_mid_loss
		t.Fatalf("flags = %v, want 3", m.Flags)
	}
	if m.Status != "worn" {
		t.Fatalf("status = %q, want worn", m.Status)
	}
}

func TestEngineHealthHealthy(t *testing.T) {
	baseline := [][3]float64{{6000, 20, 10}, {9000, 25, 20}, {12000, 20, 24}}
	// current within ~1% of baseline -> no flags, healthy.
	current := [][3]float64{{6000, 19.9, 9.95}, {9000, 24.9, 19.9}, {12000, 19.9, 23.9}}
	m := EngineHealth(current, baseline)
	if m.Status != "healthy" || len(m.Flags) != 0 {
		t.Fatalf("expected healthy/no flags, got status=%q flags=%v drop=%v", m.Status, m.Flags, m.PeakPowerDropPct)
	}
}

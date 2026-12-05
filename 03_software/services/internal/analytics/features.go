// SPDX-License-Identifier: Apache-2.0

package analytics

import "github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"

// runFeatures holds deterministic run-level features keyed by name. Go owns the
// live analytics outright (ADR-0013): this is the single implementation feeding
// the recommendation rule set.
type runFeatures struct {
	values map[string]float64
}

func emptyFeatures() runFeatures {
	return runFeatures{values: map[string]float64{
		"sample_count":      0,
		"max_power_w":       0,
		"rpm_at_max_power":  0,
		"max_torque_nm":     0,
		"rpm_at_max_torque": 0,
		"max_temp_c":        0,
		"temp_drift_c":      0,
		"rpm_min":           0,
		"rpm_max":           0,
	}}
}

// extractRunFeatures computes run-level features from telemetry samples. Peaks
// are chosen by the (value, rpm) tuple keeping the first maximum, matching the
// Python max(key=...) semantics so both runtimes agree on rpm-at-peak ties.
func extractRunFeatures(samples []store.TelemetrySample) runFeatures {
	if len(samples) == 0 {
		return emptyFeatures()
	}

	byPower := samples[0]
	byTorque := samples[0]
	maxTemp := samples[0].TempC
	minTemp := samples[0].TempC
	maxRPM := samples[0].RPM
	minRPM := samples[0].RPM

	for _, s := range samples {
		if greaterTuple(s.PowerW, s.RPM, byPower.PowerW, byPower.RPM) {
			byPower = s
		}
		if greaterTuple(s.TorqueNm, s.RPM, byTorque.TorqueNm, byTorque.RPM) {
			byTorque = s
		}
		if s.TempC > maxTemp {
			maxTemp = s.TempC
		}
		if s.TempC < minTemp {
			minTemp = s.TempC
		}
		if s.RPM > maxRPM {
			maxRPM = s.RPM
		}
		if s.RPM < minRPM {
			minRPM = s.RPM
		}
	}

	return runFeatures{values: map[string]float64{
		"sample_count":      float64(len(samples)),
		"max_power_w":       byPower.PowerW,
		"rpm_at_max_power":  byPower.RPM,
		"max_torque_nm":     byTorque.TorqueNm,
		"rpm_at_max_torque": byTorque.RPM,
		"max_temp_c":        maxTemp,
		"temp_drift_c":      maxTemp - minTemp,
		"rpm_min":           minRPM,
		"rpm_max":           maxRPM,
	}}
}

// greaterTuple reports whether (a1,a2) > (b1,b2) lexicographically. Strict
// comparison keeps the first maximal sample, matching Python's max().
func greaterTuple(a1, a2, b1, b2 float64) bool {
	if a1 != b1 {
		return a1 > b1
	}
	return a2 > b2
}

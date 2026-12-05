// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	_ "embed"
	"math"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

// sessionRulesData is the canonical session (cross-run) rule set. Go owns the
// analytics rules outright (ADR-0013); this embedded JSON is the single source.
//
//go:embed session_rules.json
var sessionRulesData []byte

var sessionRules = mustLoadRules(sessionRulesData)

// SessionRulesVersion is the version of the active embedded session rule set.
var SessionRulesVersion = sessionRules.Version

// SessionRecommendations evaluates cross-run repeatability and ambient-condition
// rules over the runs of one session plus its recorded condition. Rules come from
// the shared canonical JSON, so Go and Python agree.
func SessionRecommendations(runs []store.Run, condition store.Condition) []Recommendation {
	return evaluateRules(sessionFeatures(runs, condition), sessionRules)
}

// sessionFeatures aggregates per-run summaries and the session's ambient
// conditions into features, including the population standard deviation and the
// SAE J1349 correction. Go owns this analytics outright (ADR-0013).
func sessionFeatures(runs []store.Run, condition store.Condition) runFeatures {
	hasConditions := 0.0
	correction := 0.0
	if condition.PressureHPA > 0 && condition.HumidityPct > 0 {
		hasConditions = 1
		correction = saeJ1349Correction(condition.AirTempC, condition.PressureHPA, condition.HumidityPct)
	}

	values := map[string]float64{
		"run_count":         0,
		"power_mean_w":      0,
		"power_cv_pct":      0,
		"power_spread_w":    0,
		"torque_mean_nm":    0,
		"torque_cv_pct":     0,
		"max_temp_c":        0,
		"has_conditions":    hasConditions,
		"air_temp_c":        condition.AirTempC,
		"humidity_pct":      condition.HumidityPct,
		"pressure_hpa":      condition.PressureHPA,
		"correction_factor": correction,
	}

	if len(runs) == 0 {
		return runFeatures{values: values}
	}

	powers := make([]float64, len(runs))
	torques := make([]float64, len(runs))
	temps := make([]float64, len(runs))
	for i, run := range runs {
		powers[i] = run.Summary.MaxPowerW
		torques[i] = run.Summary.MaxTorqueNm
		temps[i] = run.Summary.MaxTempC
	}

	powerMean := meanOf(powers)
	torqueMean := meanOf(torques)
	values["run_count"] = float64(len(runs))
	values["power_mean_w"] = powerMean
	values["power_cv_pct"] = cvPercent(powers, powerMean)
	values["power_spread_w"] = maxOf(powers) - minOf(powers)
	values["torque_mean_nm"] = torqueMean
	values["torque_cv_pct"] = cvPercent(torques, torqueMean)
	values["max_temp_c"] = maxOf(temps)
	return runFeatures{values: values}
}

// saeJ1349Correction is the SAE J1349 atmospheric power correction factor.
// Reference: 99 kPa dry air pressure and 25 C (298 K). Humidity is removed via
// the Tetens saturation-vapour-pressure approximation. Returns 0 when barometric
// pressure is unknown (SAE J1349 correction).
func saeJ1349Correction(airTempC, pressureHpa, humidityPct float64) float64 {
	if pressureHpa <= 0 || airTempC <= -237.3 {
		return 0
	}
	saturation := 6.1078 * math.Pow(10, 7.5*airTempC/(airTempC+237.3))
	vapour := humidityPct / 100.0 * saturation
	dryKpa := (pressureHpa - vapour) / 10.0
	if dryKpa <= 0 {
		return 0
	}
	return 1.18*(99.0/dryKpa*math.Sqrt((airTempC+273.0)/298.0)) - 0.18
}

func meanOf(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// cvPercent is the coefficient of variation in percent, using the population
// standard deviation. Returns 0 for fewer than 2 samples or non-positive mean.
func cvPercent(values []float64, mean float64) float64 {
	if len(values) < 2 || mean <= 0.0 {
		return 0.0
	}
	sumSq := 0.0
	for _, v := range values {
		diff := v - mean
		sumSq += diff * diff
	}
	variance := sumSq / float64(len(values))
	return math.Sqrt(variance) / mean * 100.0
}

func maxOf(values []float64) float64 {
	m := values[0]
	for _, v := range values {
		if v > m {
			m = v
		}
	}
	return m
}

func minOf(values []float64) float64 {
	m := values[0]
	for _, v := range values {
		if v < m {
			m = v
		}
	}
	return m
}

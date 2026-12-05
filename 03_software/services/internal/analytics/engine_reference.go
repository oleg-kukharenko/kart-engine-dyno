// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	_ "embed"
	"encoding/json"
	"math"
	"sort"
)

// engineReferenceData is a byte-identical synced copy of the canonical engine
// reference set (intelligence/reference/engine_reference.json) — the factory
// (class) targets. Drift is caught by TestEmbeddedEngineReferenceMatchCanonical.
//
//go:embed engine_reference.json
var engineReferenceData []byte

// EngineReference is one class factory target (engine-dyno pivot, ADR-G8).
type EngineReference struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	PowerKW       float64   `json:"power_kw"`
	PowerRPM      float64   `json:"power_rpm"`
	TorqueNm      float64   `json:"torque_nm"`
	TorqueRPM     float64   `json:"torque_rpm"`
	RPMLimit      int       `json:"rpm_limit"`
	PeakPowerBand []float64 `json:"peak_power_band_rpm"`
	Emulator      struct {
		CurveAnchors [][2]float64 `json:"curve_anchors"` // [[rpm, torque_nm], ...]
		TmaxNm       float64      `json:"tmax_nm"`
	} `json:"emulator"`
}

type engineReferenceFile struct {
	Meta struct {
		Version string `json:"version"`
	} `json:"meta"`
	Engines []EngineReference `json:"engines"`
}

var engineReferenceIndex, EngineReferenceVersion = mustLoadEngineReferences(engineReferenceData)

func mustLoadEngineReferences(data []byte) (map[string]EngineReference, string) {
	var f engineReferenceFile
	if err := json.Unmarshal(data, &f); err != nil {
		panic("analytics: invalid engine_reference.json: " + err.Error())
	}
	m := make(map[string]EngineReference, len(f.Engines))
	for _, e := range f.Engines {
		m[e.ID] = e
	}
	return m, f.Meta.Version
}

// EngineReferenceByID returns the factory (class) target for a reference_id.
func EngineReferenceByID(id string) (EngineReference, bool) {
	e, ok := engineReferenceIndex[id]
	return e, ok
}

// EngineReferenceCatalog lists the factory targets (by name) — for the dashboard
// dropdown that assigns a class target to an engine.
func EngineReferenceCatalog() []EngineReference {
	out := make([]EngineReference, 0, len(engineReferenceIndex))
	for _, e := range engineReferenceIndex {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CrankCurve turns the factory anchors into crank-side points
// [rpm, torque_nm, power_kw]; power = M·ω, ω = rpm·2π/60.
func (e EngineReference) CrankCurve() [][3]float64 {
	pts := make([][3]float64, 0, len(e.Emulator.CurveAnchors))
	for _, a := range e.Emulator.CurveAnchors {
		n, m := a[0], a[1]
		powerKW := m * n * math.Pi / 30.0 / 1000.0
		pts = append(pts, [3]float64{n, m, powerKW})
	}
	return pts
}

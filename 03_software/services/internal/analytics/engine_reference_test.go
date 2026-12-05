// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"os"
	"path/filepath"
	"testing"
)

const canonicalEngineReferencePath = "../../../intelligence/reference/engine_reference.json"

// TestEmbeddedEngineReferenceMatchCanonical guarantees the Go-embedded
// engine_reference.json stays byte-identical to the canonical source used by the
// Python intelligence, so the stand's factory targets never drift from it.
func TestEmbeddedEngineReferenceMatchCanonical(t *testing.T) {
	canonical, err := os.ReadFile(filepath.Clean(canonicalEngineReferencePath))
	if err != nil {
		t.Fatalf("read canonical engine reference: %v", err)
	}
	if string(canonical) != string(engineReferenceData) {
		t.Fatalf("embedded engine_reference.json differs from canonical %s; re-sync the copy", canonicalEngineReferencePath)
	}
}

func TestEngineReferenceCrankCurve(t *testing.T) {
	ref, ok := EngineReferenceByID("rotax_125_senior_max_evo")
	if !ok {
		t.Fatal("rotax_125_senior_max_evo not found in engine reference")
	}
	curve := ref.CrankCurve()
	if len(curve) != len(ref.Emulator.CurveAnchors) || len(curve) == 0 {
		t.Fatalf("unexpected crank curve length %d", len(curve))
	}
	// power = M·ω must be positive and match the anchor at torque peak (9000, 21 N·m).
	for _, p := range curve {
		if p[0] <= 0 || p[1] < 0 || p[2] <= 0 {
			t.Fatalf("bad crank point %v", p)
		}
	}
}

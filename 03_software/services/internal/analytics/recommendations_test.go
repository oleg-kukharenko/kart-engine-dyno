// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"strings"
	"testing"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

func TestRecommendationsAreDeterministic(t *testing.T) {
	run := store.Run{
		Summary: store.RunSummary{
			MaxPowerW:     6500,
			MaxTorqueNm:   40.5,
			RPMAtMaxPower: 7200,
			MaxTempC:      92,
		},
	}
	samples := []store.TelemetrySample{{RPM: 7000, PowerW: 6500, TorqueNm: 40.5, TempC: 92}}
	first := Recommendations(run, samples)
	second := Recommendations(run, samples)
	if len(first) != len(second) {
		t.Fatalf("recommendation count changed: %d vs %d", len(first), len(second))
	}
	if first[0].Code != "temperature_high" || second[0].Code != first[0].Code {
		t.Fatalf("unexpected recommendations: %+v / %+v", first, second)
	}
	if !strings.Contains(first[0].Explanation, "92.0") {
		t.Fatalf("temperature explanation missing value: %+v", first[0])
	}
}

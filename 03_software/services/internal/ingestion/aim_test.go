// SPDX-License-Identifier: Apache-2.0

package ingestion

import (
	"strings"
	"testing"
	"time"
)

const aimRaceStudioSample = `"Format","AiM CSV File"
"Vehicle","Rotax KZ"
"Racer","Test Driver"
"Session","Dyno pull"
"Date","2026/07/01"
"Time","12:00:00"
"Sample Rate","50"
"Duration","0.06"

"Time","Engine RPM","GPS Speed","Water Temp","Exhaust Temp"
"s","rpm","km/h","C","C"
0.00,1200,0,45,120
0.02,3500,0,46,180
0.04,8000,0,52,240
`

func TestParseAiMCSVRaceStudio(t *testing.T) {
	start := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	samples, err := ParseAiMCSV(strings.NewReader(aimRaceStudioSample), 7, start)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(samples) != 3 {
		t.Fatalf("samples = %d, want 3", len(samples))
	}
	if samples[0].RunID != 7 {
		t.Fatalf("run_id = %d, want 7", samples[0].RunID)
	}
	if samples[0].RPM != 1200 || samples[2].RPM != 8000 {
		t.Fatalf("rpm first/last = %v/%v, want 1200/8000", samples[0].RPM, samples[2].RPM)
	}
	// Water Temp is the first temperature channel and must win over Exhaust Temp.
	if samples[0].TempC != 45 || samples[2].TempC != 52 {
		t.Fatalf("temp first/last = %v/%v, want 45/52", samples[0].TempC, samples[2].TempC)
	}
	// Torque/power are not logged by AiM/MyChron.
	if samples[1].TorqueNm != 0 || samples[1].PowerW != 0 {
		t.Fatalf("torque/power should be zero, got %v/%v", samples[1].TorqueNm, samples[1].PowerW)
	}
	// Time column is relative seconds from the session start.
	if got := samples[1].TS.Sub(start); got != 20*time.Millisecond {
		t.Fatalf("sample[1] offset = %v, want 20ms", got)
	}
}

func TestParseAiMCSVMyChronMinimal(t *testing.T) {
	// MyChron-style export with only Time + RPM and no units row.
	data := "Time,RPM\n0,900\n0.5,4200\n1.0,9100\n"
	samples, err := ParseAiMCSV(strings.NewReader(data), 3, time.Time{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(samples) != 3 {
		t.Fatalf("samples = %d, want 3", len(samples))
	}
	if samples[2].RPM != 9100 {
		t.Fatalf("last rpm = %v, want 9100", samples[2].RPM)
	}
	if samples[1].TempC != 0 {
		t.Fatalf("temp should be zero without a temp channel, got %v", samples[1].TempC)
	}
}

func TestParseAiMCSVErrors(t *testing.T) {
	cases := map[string]string{
		"no header":  "\"Format\",\"AiM CSV File\"\n\"Sample Rate\",\"50\"\n",
		"no rpm":     "Time,Water Temp\ns,C\n0,45\n",
		"no samples": "Time,RPM\ns,rpm\n",
	}
	for name, data := range cases {
		if _, err := ParseAiMCSV(strings.NewReader(data), 1, time.Time{}); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

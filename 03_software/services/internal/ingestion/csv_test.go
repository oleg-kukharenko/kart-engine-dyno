// SPDX-License-Identifier: Apache-2.0

package ingestion

import (
	"strings"
	"testing"
	"time"
)

func TestParseTelemetryCSV(t *testing.T) {
	start := time.Date(2026, 6, 28, 0, 0, 0, 0, time.UTC)
	samples, err := ParseTelemetryCSV(strings.NewReader(`ts,rpm,torque_Nm,power_W,temp_C,throttle_act,mode,torque_engine_Nm,rpm_engine
2026-06-28T00:00:00Z,1000,10.5,1100,30,500,2,21.4,11750
2026-06-28T00:00:00.020Z,1200,11.5,1400,31,520,2,21.6,11800
`), 7, start)
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(samples) != 2 {
		t.Fatalf("samples = %d, want 2", len(samples))
	}
	if samples[0].RunID != 7 || samples[0].RPM != 1000 || samples[0].TorqueNm != 10.5 || samples[0].ThrottleAct != 500 {
		t.Fatalf("unexpected first sample: %+v", samples[0])
	}
	if samples[0].EngineTorqueNm != 21.4 || samples[0].EngineRPM != 11750 {
		t.Fatalf("engine channel not parsed: %+v", samples[0])
	}
}

func TestParseTelemetryCSVReportsBadRows(t *testing.T) {
	_, err := ParseTelemetryCSV(strings.NewReader(`rpm,torque_Nm,power_W,temp_C
bad,10,1000,30
`), 1, time.Now())
	if err == nil || !strings.Contains(err.Error(), "row 2 column rpm") {
		t.Fatalf("err = %v, want row/column context", err)
	}
}

func TestParseTelemetryCSVRejectsNonFiniteNumbers(t *testing.T) {
	_, err := ParseTelemetryCSV(strings.NewReader(`rpm,torque_Nm,power_W,temp_C
NaN,10,1000,30
`), 1, time.Now())
	if err == nil || !strings.Contains(err.Error(), "non-finite") {
		t.Fatalf("err = %v, want non-finite rejection", err)
	}
}

// SPDX-License-Identifier: Apache-2.0

package protocol

import (
	"errors"
	"testing"
)

func TestEncodeCommand(t *testing.T) {
	got, err := EncodeCommand(Command{Mode: ModeRPMHold, SP: 6500, Brake: 300, Run: RunIgnition, Seq: 42, HasSeq: true})
	if err != nil {
		t.Fatalf("EncodeCommand returned error: %v", err)
	}
	if got != "C,1,6500,300,1,42\n" {
		t.Fatalf("EncodeCommand = %q, want %q", got, "C,1,6500,300,1,42\n")
	}
}

func TestDecodeCommand(t *testing.T) {
	got, err := DecodeCommand("C,2,650,300,2\n")
	if err != nil {
		t.Fatalf("DecodeCommand returned error: %v", err)
	}
	want := Command{Mode: ModeThrottleDirect, SP: 650, Brake: 300, Run: RunStart}
	if got != want {
		t.Fatalf("DecodeCommand = %+v, want %+v", got, want)
	}
}

func TestDecodeCommandWithSeq(t *testing.T) {
	got, err := DecodeCommand("C,1,7200,120,1,99")
	if err != nil {
		t.Fatalf("DecodeCommand returned error: %v", err)
	}
	want := Command{Mode: ModeRPMHold, SP: 7200, Brake: 120, Run: RunIgnition, Seq: 99, HasSeq: true}
	if got != want {
		t.Fatalf("DecodeCommand = %+v, want %+v", got, want)
	}
}

func TestDecodeCommandRejectsInvalidFrames(t *testing.T) {
	tests := []string{
		"",
		"D,1,650,300,1",
		"C,3,650,300,1",
		"C,2,1001,300,1",
		"C,1,16001,300,1",
		"C,2,650,-1,1",
		"C,2,650,300,3",
		"C,2,650,300",
		"C,2,650,,1",
		"C,2,650,300,1,not-seq",
	}

	for _, line := range tests {
		_, err := DecodeCommand(line)
		if !errors.Is(err, ErrInvalidCommand) {
			t.Fatalf("DecodeCommand(%q) error = %v, want ErrInvalidCommand", line, err)
		}
	}
}

func TestDecodeTelemetry(t *testing.T) {
	got, err := DecodeTelemetry("D,2000,505,10576,300,650,1\n")
	if err != nil {
		t.Fatalf("DecodeTelemetry returned error: %v", err)
	}
	if got.RPM != 2000 || got.TorqueNm != 50.5 || got.PowerW != 10576 || got.TempC != 30 ||
		got.ThrottleAct != 650 || got.Mode != ModeRPMHold {
		t.Fatalf("DecodeTelemetry = %+v", got)
	}
}

func TestDecodeTelemetryLegacyFrame(t *testing.T) {
	got, err := DecodeTelemetry("D,2000,50.5,10576.2,30\n")
	if err != nil {
		t.Fatalf("DecodeTelemetry returned error: %v", err)
	}
	if got.RPM != 2000 || got.TorqueNm != 50.5 || got.PowerW != 10576.2 || got.TempC != 30 {
		t.Fatalf("DecodeTelemetry legacy = %+v", got)
	}
}

func TestEncodeTelemetryRoundTrip(t *testing.T) {
	line := EncodeTelemetry(Telemetry{RPM: 1500, TorqueNm: 12.3, PowerW: 1924.226, TempC: 48.5, ThrottleAct: 520, Mode: ModeThrottleDirect, Seq: 7, HasSeq: true})
	got, err := DecodeTelemetry(line)
	if err != nil {
		t.Fatalf("DecodeTelemetry(%q) returned error: %v", line, err)
	}
	if got.RPM != 1500 || got.TorqueNm != 12.3 || got.PowerW != 1924 || got.TempC != 48.5 ||
		got.ThrottleAct != 520 || got.Mode != ModeThrottleDirect || got.Seq != 7 || !got.HasSeq {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestDecodeTelemetryRejectsInvalidFrames(t *testing.T) {
	tests := []string{
		"",
		"C,1500,0,0,25,0,0",
		"D,1500,0,0",
		"D,1500,not-a-number,0,250,0,0",
		"D,1500,,0,250,0,0",
		"D,1500,0,0,250,1001,0",
		"D,1500,0,0,250,0,3",
		"D,1500,0,0,250,0,0,not-seq",
		"D,17000,0,0,250,0,0",     // rpm 17000 > 16000
		"D,-1,0,0,250,0,0",        // rpm negative
		"D,1500,5000,0,250,0,0",   // torque 500 N·m > 400
		"D,1500,0,130000,250,0,0", // power 130000 W > 120000
		"D,1500,0,0,11000,0,0",    // temp 1100 °C > 1000
	}

	for _, line := range tests {
		_, err := DecodeTelemetry(line)
		if !errors.Is(err, ErrInvalidTelemetry) {
			t.Fatalf("DecodeTelemetry(%q) error = %v, want ErrInvalidTelemetry", line, err)
		}
	}
}

func TestTelemetry22EngineRoundTrip(t *testing.T) {
	in := Telemetry{
		RPM: 2350, TorqueNm: 205, PowerW: 41200, TempC: 148,
		ThrottleAct: 640, Mode: ModeRPMHold,
		EngineTorqueNm: 21.4, EngineRPM: 11750, HasEngine: true,
		Seq: 7, HasSeq: true,
	}
	line := EncodeTelemetry(in)
	// 2.2 frame: engine fields before seq
	if line != "D,2350,2050,41200,1480,640,1,214,11750,7\n" {
		t.Fatalf("encode 2.2 mismatch: %q", line)
	}
	out, err := DecodeTelemetry(line)
	if err != nil {
		t.Fatalf("decode 2.2: %v", err)
	}
	if !out.HasEngine || out.EngineRPM != 11750 || out.EngineTorqueNm != 21.4 {
		t.Fatalf("engine fields not decoded: %+v", out)
	}
	if !out.HasSeq || out.Seq != 7 {
		t.Fatalf("seq not decoded: %+v", out)
	}
}

func TestTelemetry22NoSeq(t *testing.T) {
	out, err := DecodeTelemetry("D,2350,2050,41200,1480,640,1,214,11750")
	if err != nil {
		t.Fatalf("decode 2.2 no-seq: %v", err)
	}
	if !out.HasEngine || out.HasSeq || out.EngineRPM != 11750 {
		t.Fatalf("unexpected: %+v", out)
	}
}

func TestTelemetry21StaysAxleOnly(t *testing.T) {
	// 2.1 + seq (8 fields) must decode with no engine channel
	out, err := DecodeTelemetry("D,2350,2050,41200,1480,640,1,7")
	if err != nil {
		t.Fatalf("decode 2.1: %v", err)
	}
	if out.HasEngine {
		t.Fatalf("2.1 frame must not set engine channel: %+v", out)
	}
	if !out.HasSeq || out.Seq != 7 {
		t.Fatalf("2.1 seq lost: %+v", out)
	}
	// axle-only telemetry (no engine) must encode back to 2.1
	if EncodeTelemetry(Telemetry{RPM: 2350, TorqueNm: 205, PowerW: 41200, TempC: 148, ThrottleAct: 640, Mode: ModeRPMHold, Seq: 7, HasSeq: true}) != "D,2350,2050,41200,1480,640,1,7\n" {
		t.Fatal("axle-only must encode as 2.1")
	}
}

func TestTelemetry22Validation(t *testing.T) {
	for _, bad := range []string{
		"D,2350,2050,41200,1480,640,1,1500,11750", // torque_engine 150 N·m > 100
		"D,2350,2050,41200,1480,640,1,214,25000",  // rpm_engine 25000 > 20000
		"D,2350,2050,41200,1480,640,1,-5,11750",   // negative torque_engine
	} {
		if _, err := DecodeTelemetry(bad); err == nil {
			t.Fatalf("expected rejection for %q", bad)
		}
	}
}

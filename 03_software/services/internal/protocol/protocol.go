// SPDX-License-Identifier: Apache-2.0

// Package protocol provides codec for DAQ telemetry and command lines.
package protocol

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

var (
	ErrEmptyLine        = errors.New("empty protocol line")
	ErrInvalidFrame     = errors.New("invalid protocol frame")
	ErrInvalidCommand   = errors.New("invalid command")
	ErrInvalidTelemetry = errors.New("invalid telemetry")
)

// Command is a host -> DAQ command.
type Command struct {
	Mode   Mode
	SP     int
	Brake  int
	Run    RunState
	Seq    uint64
	HasSeq bool
}

// Telemetry is a DAQ -> host telemetry sample.
type Telemetry struct {
	RPM         float64
	TorqueNm    float64
	PowerW      float64
	TempC       float64
	ThrottleAct int
	Mode        Mode
	// Contract 2.2 engine-side channel (removable inline torque sensor). Present
	// only when HasEngine is set; absent frames stay on the 2.1 axle-only format.
	EngineTorqueNm float64 // crank torque, N·m
	EngineRPM      float64 // crank rpm
	HasEngine      bool
	Seq            uint64
	HasSeq         bool
}

type Mode int

const (
	ModeOff Mode = iota
	ModeRPMHold
	ModeThrottleDirect
)

type RunState int

const (
	RunStop RunState = iota
	RunIgnition
	RunStart
)

// EncodeCommand formats a command as "C,<mode>,<sp>,<brake>,<run>[,<seq>]\n".
func EncodeCommand(cmd Command) (string, error) {
	if err := validateMode(cmd.Mode); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	if err := validateRun(cmd.Run); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	if cmd.SP < 0 {
		return "", fmt.Errorf("%w: sp out of range: %d", ErrInvalidCommand, cmd.SP)
	}
	if cmd.Mode == ModeRPMHold && cmd.SP > 16000 {
		return "", fmt.Errorf("%w: rpm sp out of range: %d", ErrInvalidCommand, cmd.SP)
	}
	if (cmd.Mode == ModeOff || cmd.Mode == ModeThrottleDirect) && cmd.SP > 1000 {
		return "", fmt.Errorf("%w: throttle sp out of range: %d", ErrInvalidCommand, cmd.SP)
	}
	if cmd.Brake < 0 || cmd.Brake > 1000 {
		return "", fmt.Errorf("%w: brake out of range: %d", ErrInvalidCommand, cmd.Brake)
	}

	line := fmt.Sprintf("C,%d,%d,%d,%d", cmd.Mode, cmd.SP, cmd.Brake, cmd.Run)
	if cmd.HasSeq {
		line += fmt.Sprintf(",%d", cmd.Seq)
	}
	return line + "\n", nil
}

// MustEncodeCommand formats a command and panics if values are invalid.
func MustEncodeCommand(cmd Command) string {
	line, err := EncodeCommand(cmd)
	if err != nil {
		panic(err)
	}
	return line
}

// DecodeCommand parses "C,<mode>,<sp>,<brake>,<run>[,<seq>]".
func DecodeCommand(line string) (Command, error) {
	fields, err := splitFrameAny(line, "C", 5, 6)
	if err != nil {
		return Command{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}

	modeRaw, err := parseIntRange(fields[1], 0, 2, "mode")
	if err != nil {
		return Command{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	mode := Mode(modeRaw)
	spMax := 1000
	if mode == ModeRPMHold {
		spMax = 16000
	}
	sp, err := parseIntRange(fields[2], 0, spMax, "sp")
	if err != nil {
		return Command{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	brake, err := parseIntRange(fields[3], 0, 1000, "brake")
	if err != nil {
		return Command{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	runRaw, err := parseIntRange(fields[4], 0, 2, "run")
	if err != nil {
		return Command{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	cmd := Command{Mode: mode, SP: sp, Brake: brake, Run: RunState(runRaw)}
	if len(fields) == 6 {
		seq, err := parseUint(fields[5], "seq")
		if err != nil {
			return Command{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
		}
		cmd.Seq = seq
		cmd.HasSeq = true
	}

	return cmd, nil
}

// EncodeTelemetry formats telemetry (contract 2.1/2.2):
// "D,<rpm>,<torque_x10>,<power_W>,<temp_x10>,<throttle_act>,<mode>[,<torque_engine_x10>,<rpm_engine>][,<seq>]\n".
// The engine-side (2.2) fields are emitted only when HasEngine is set.
func EncodeTelemetry(t Telemetry) string {
	line := fmt.Sprintf("D,%d,%d,%d,%d,%d,%d",
		int(t.RPM+0.5),
		int(t.TorqueNm*10+roundSign(t.TorqueNm)),
		int(t.PowerW+0.5),
		int(t.TempC*10+roundSign(t.TempC)),
		t.ThrottleAct,
		t.Mode,
	)
	if t.HasEngine {
		line += fmt.Sprintf(",%d,%d",
			int(t.EngineTorqueNm*10+roundSign(t.EngineTorqueNm)),
			int(t.EngineRPM+0.5),
		)
	}
	if t.HasSeq {
		line += fmt.Sprintf(",%d", t.Seq)
	}
	return line + "\n"
}

// DecodeTelemetry parses "D,<rpm>,<torque_x10>,<power_W>,<temp_x10>,<throttle_act>,<mode>[,<seq>]".
// Legacy "D,<rpm>,<torque_Nm>,<power_W>,<temp_C>" frames are accepted during migration.
// Validate checks telemetry against the contract ranges (telemetry.md). Both the
// line-protocol decoder and the JSON ingestion path call it, so a corrupt or
// out-of-range frame is rejected the same way regardless of transport — otherwise
// absurd values leak into the PID-facing readouts, run summaries and η/wear
// analytics. Engine-channel bounds apply only when the 2nd channel is present.
func (t Telemetry) Validate() error {
	if t.RPM < 0 || t.RPM > 16000 {
		return fmt.Errorf("%w: rpm out of range: %g", ErrInvalidTelemetry, t.RPM)
	}
	if t.TorqueNm < -50 || t.TorqueNm > 400 {
		return fmt.Errorf("%w: torque out of range: %g", ErrInvalidTelemetry, t.TorqueNm)
	}
	if t.PowerW < 0 || t.PowerW > 120000 {
		return fmt.Errorf("%w: power out of range: %g", ErrInvalidTelemetry, t.PowerW)
	}
	if t.TempC < -40 || t.TempC > 1000 {
		return fmt.Errorf("%w: temp out of range: %g", ErrInvalidTelemetry, t.TempC)
	}
	if t.ThrottleAct < 0 || t.ThrottleAct > 1000 {
		return fmt.Errorf("%w: throttle_act out of range: %d", ErrInvalidTelemetry, t.ThrottleAct)
	}
	if t.HasEngine {
		if t.EngineTorqueNm < 0 || t.EngineTorqueNm > 100 {
			return fmt.Errorf("%w: torque_engine out of range: %g", ErrInvalidTelemetry, t.EngineTorqueNm)
		}
		if t.EngineRPM < 0 || t.EngineRPM > 20000 {
			return fmt.Errorf("%w: rpm_engine out of range: %g", ErrInvalidTelemetry, t.EngineRPM)
		}
	}
	return nil
}

func DecodeTelemetry(line string) (Telemetry, error) {
	fields, err := splitFrameAny(line, "D", 5, 7, 8, 9, 10)
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}

	rpm, err := parseFloat(fields[1], "rpm")
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}
	legacy := len(fields) == 5
	torque, err := parseScaled10(fields[2], legacy, "torque")
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}
	power, err := parseFloat(fields[3], "power_W")
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}
	temp, err := parseScaled10(fields[4], legacy, "temp")
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}
	telemetry := Telemetry{RPM: rpm, TorqueNm: torque, PowerW: power, TempC: temp}
	if legacy {
		if err := telemetry.Validate(); err != nil {
			return Telemetry{}, err
		}
		return telemetry, nil
	}
	throttleAct, err := parseIntRange(fields[5], 0, 1000, "throttle_act")
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}
	modeRaw, err := parseIntRange(fields[6], 0, 2, "mode")
	if err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
	}
	telemetry.ThrottleAct = throttleAct
	telemetry.Mode = Mode(modeRaw)

	// Contract 2.2 engine-side channel: fields[7]=torque_engine×10, fields[8]=rpm_engine.
	// Present when the frame has 9 (no seq) or 10 (with seq) fields.
	if len(fields) >= 9 {
		engTorque, err := parseScaled10(fields[7], false, "torque_engine")
		if err != nil {
			return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
		}
		engRPM, err := parseFloat(fields[8], "rpm_engine")
		if err != nil {
			return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
		}
		telemetry.EngineTorqueNm = engTorque
		telemetry.EngineRPM = engRPM
		telemetry.HasEngine = true
	}

	// seq is the trailing field on 2.1+seq (8) or 2.2+seq (10) frames.
	if len(fields) == 8 || len(fields) == 10 {
		seq, err := parseUint(fields[len(fields)-1], "seq")
		if err != nil {
			return Telemetry{}, fmt.Errorf("%w: %v", ErrInvalidTelemetry, err)
		}
		telemetry.Seq = seq
		telemetry.HasSeq = true
	}

	if err := telemetry.Validate(); err != nil {
		return Telemetry{}, err
	}
	return telemetry, nil
}

func splitFrameAny(line, prefix string, wantFields ...int) ([]string, error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return nil, ErrEmptyLine
	}

	fields := strings.Split(trimmed, ",")
	if !containsInt(wantFields, len(fields)) {
		return nil, fmt.Errorf("%w: got %d fields, want %v", ErrInvalidFrame, len(fields), wantFields)
	}
	if fields[0] != prefix {
		return nil, fmt.Errorf("%w: got prefix %q, want %q", ErrInvalidFrame, fields[0], prefix)
	}
	for i, field := range fields[1:] {
		if strings.TrimSpace(field) == "" {
			return nil, fmt.Errorf("%w: empty field %d", ErrInvalidFrame, i+1)
		}
	}
	return fields, nil
}

func containsInt(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func validateMode(mode Mode) error {
	if mode < ModeOff || mode > ModeThrottleDirect {
		return fmt.Errorf("mode out of range: %d", mode)
	}
	return nil
}

func validateRun(run RunState) error {
	if run < RunStop || run > RunStart {
		return fmt.Errorf("run out of range: %d", run)
	}
	return nil
}

func parseIntRange(raw string, minVal, maxVal int, name string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if value < minVal || value > maxVal {
		return 0, fmt.Errorf("%s out of range: %d", name, value)
	}
	return value, nil
}

func parseFloat(raw, name string) (float64, error) {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("%s: non-finite value %q", name, raw)
	}
	return value, nil
}

func parseScaled10(raw string, legacy bool, name string) (float64, error) {
	if legacy || strings.Contains(raw, ".") {
		return parseFloat(raw, name)
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return float64(value) / 10, nil
}

func parseUint(raw, name string) (uint64, error) {
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return value, nil
}

func roundSign(value float64) float64 {
	if value < 0 {
		return -0.5
	}
	return 0.5
}

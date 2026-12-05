// SPDX-License-Identifier: Apache-2.0

package control

import (
	"errors"
	"math"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
)

const (
	CommandMin     = 0
	CommandMax     = 1000
	MaxProtocolRPM = 16000
)

var ErrUnknownMode = errors.New("unknown control mode")

type Mode string

const (
	ModeOff            Mode = "off"
	ModeRPMHold        Mode = "rpm-hold"
	ModeThrottleDirect Mode = "throttle-direct"
	ModeSweep          Mode = "sweep"
	ModeLoadStep       Mode = "load-step"

	// Legacy profile names accepted by older UI/API layers.
	ModeManual   Mode = "manual"
	ModeHoldRPM  Mode = "hold-rpm"
	ModeInertial Mode = "inertial"
)

type Sample struct {
	RPM      float64
	TorqueNm float64
	TempC    float64
}

type Setpoint struct {
	Mode  Mode
	Run   bool
	EStop bool

	Offline          bool
	HeartbeatExpired bool

	Throttle int
	Brake    int

	TargetRPM float64

	SweepStartRPM      float64
	SweepEndRPM        float64
	SweepRateRPMPerSec float64

	MaxRPM       float64
	MaxTempC     float64
	TempBrakeMax int
}

type Command struct {
	Mode  protocol.Mode
	SP    int
	Brake int
	Run   protocol.RunState

	ActiveTargetRPM float64
	PowerW          float64

	Cutback          bool
	RPMLimit         bool
	Faulted          bool // latched hard-limit fault; clears only on operator stop
	FaultReason      string
	EStopped         bool
	Offline          bool
	HeartbeatExpired bool
}

func (cmd Command) ProtocolCommand(seq uint64) protocol.Command {
	return protocol.Command{
		Mode:   cmd.Mode,
		SP:     cmd.SP,
		Brake:  cmd.Brake,
		Run:    cmd.Run,
		Seq:    seq,
		HasSeq: true,
	}
}

type Controller struct {
	sweepRPM  float64
	sweepInit bool
	// Latched hard-limit fault (review #4): once an over-speed limit trips, the
	// controller stays safe-off until the operator commands stop, so the fault
	// can't auto-release when the reading falls back into range.
	faulted     bool
	faultReason string
}

func NewController() *Controller {
	return &Controller{}
}

func (c *Controller) Reset() {
	c.sweepRPM = 0
	c.sweepInit = false
}

func (c *Controller) Step(dt time.Duration, sample Sample, setpoint Setpoint) (Command, error) {
	if setpoint.EStop || setpoint.Offline || setpoint.HeartbeatExpired || !setpoint.Run {
		c.Reset()
		// A commanded stop / e-stop / offline is a safe state and the explicit
		// acknowledgement that clears a latched hard-limit fault.
		c.faulted = false
		c.faultReason = ""
		cmd := safeOff(sample)
		cmd.EStopped = setpoint.EStop
		cmd.Offline = setpoint.Offline
		cmd.HeartbeatExpired = setpoint.HeartbeatExpired
		return cmd, nil
	}

	// Latched fault: stay safe-off until the operator stops (handled above), even
	// if rpm/temp have fallen back into range — the emergency must not auto-release.
	if c.faulted {
		cmd := safeOff(sample)
		cmd.RPMLimit = true
		cmd.Faulted = true
		cmd.FaultReason = c.faultReason
		return cmd, nil
	}

	cmd := Command{
		Mode:   protocol.ModeOff,
		Run:    protocol.RunStop,
		PowerW: MechanicalPower(sample.TorqueNm, sample.RPM),
	}

	switch setpoint.Mode {
	case "", ModeOff:
		c.Reset()
	case ModeManual, ModeThrottleDirect:
		c.Reset()
		cmd.Mode = protocol.ModeThrottleDirect
		cmd.SP = clampInt(setpoint.Throttle, CommandMin, CommandMax)
		cmd.Brake = clampInt(setpoint.Brake, CommandMin, CommandMax)
		cmd.Run = protocol.RunIgnition
	case ModeHoldRPM, ModeRPMHold:
		c.Reset()
		target := clampRPM(setpoint.TargetRPM)
		cmd.Mode = protocol.ModeRPMHold
		cmd.SP = target
		cmd.Brake = clampInt(setpoint.Brake, CommandMin, CommandMax)
		cmd.Run = protocol.RunIgnition
		cmd.ActiveTargetRPM = float64(target)
	case ModeSweep:
		target := c.nextSweepTarget(dt, sample, setpoint)
		cmd.Mode = protocol.ModeRPMHold
		cmd.SP = clampRPM(target)
		cmd.Brake = clampInt(setpoint.Brake, CommandMin, CommandMax)
		cmd.Run = protocol.RunIgnition
		cmd.ActiveTargetRPM = float64(cmd.SP)
	case ModeInertial:
		c.Reset()
		cmd.Mode = protocol.ModeThrottleDirect
		cmd.SP = clampInt(setpoint.Throttle, CommandMin, CommandMax)
		cmd.Brake = 0
		cmd.Run = protocol.RunIgnition
	default:
		return Command{}, ErrUnknownMode
	}

	applyLimits(&cmd, sample, setpoint)
	// An over-speed hard limit latches the fault so subsequent steps stay
	// safe-off until the operator resets by commanding stop.
	if cmd.RPMLimit {
		c.faulted = true
		c.faultReason = "rpm-limit"
	}
	cmd.Faulted = c.faulted
	cmd.FaultReason = c.faultReason
	return cmd, nil
}

func safeOff(sample Sample) Command {
	return Command{
		Mode:   protocol.ModeOff,
		SP:     0,
		Brake:  0,
		Run:    protocol.RunStop,
		PowerW: MechanicalPower(sample.TorqueNm, sample.RPM),
	}
}

func (c *Controller) nextSweepTarget(dt time.Duration, sample Sample, setpoint Setpoint) float64 {
	start := setpoint.SweepStartRPM
	if start <= 0 {
		start = sample.RPM
	}
	end := setpoint.SweepEndRPM
	if end <= 0 {
		end = start
	}
	rate := math.Abs(setpoint.SweepRateRPMPerSec)
	if rate <= 0 {
		rate = 100
	}

	if !c.sweepInit {
		c.sweepRPM = start
		c.sweepInit = true
	}

	direction := 1.0
	if end < start {
		direction = -1
	}
	c.sweepRPM += direction * rate * dt.Seconds()
	if direction > 0 && c.sweepRPM > end {
		c.sweepRPM = end
	}
	if direction < 0 && c.sweepRPM < end {
		c.sweepRPM = end
	}
	return c.sweepRPM
}

func applyLimits(cmd *Command, sample Sample, setpoint Setpoint) {
	if setpoint.MaxRPM > 0 && sample.RPM >= setpoint.MaxRPM {
		cmd.Mode = protocol.ModeOff
		cmd.SP = 0
		cmd.Brake = 0
		cmd.Run = protocol.RunStop
		cmd.ActiveTargetRPM = 0
		cmd.RPMLimit = true
		return
	}

	if setpoint.MaxTempC > 0 && sample.TempC >= setpoint.MaxTempC {
		brakeMax := setpoint.TempBrakeMax
		if brakeMax <= 0 {
			brakeMax = 250
		}
		cmd.Brake = clampInt(cmd.Brake, CommandMin, brakeMax)
		if cmd.Mode == protocol.ModeThrottleDirect {
			cmd.SP = clampInt(cmd.SP, CommandMin, 300)
		}
		cmd.Cutback = true
	}
}

func clampRPM(value float64) int {
	return clampInt(int(math.Round(value)), CommandMin, MaxProtocolRPM)
}

func clampInt(value, minVal, maxVal int) int {
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}

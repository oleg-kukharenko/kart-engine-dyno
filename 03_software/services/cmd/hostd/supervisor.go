// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/api"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/control"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
)

// supervisor is an OPTIONAL host-side safety overlay wired between the API
// command sink and the transport. It re-uses the tested control.Controller so
// that:
//
//   - every operator setpoint is clamped/validated against the configured hard
//     limits before it reaches the device, and
//   - the live telemetry stream is watched, so an over-speed / over-temperature
//     that develops BETWEEN operator setpoints still trips a latched safe-off —
//     the controller stays latched until the operator commands stop.
//
// The RP2040 firmware remains the AUTHORITATIVE real-time safety layer (watchdog,
// e-stop, its own limits). This host limiter is a coarser second net and only
// ever makes a command safer (clamp or safe-off) — it never widens a limit.
//
// It is opt-in: with no ROTAX_SUPERVISOR_MAX_RPM / ROTAX_SUPERVISOR_MAX_TEMP_C
// set, newSupervisorFromEnv returns nil and hostd wires the bare transport sink
// exactly as before (zero behaviour change). Enable it only after validating the
// limits on the HIL.
type supervisor struct {
	ctrl   *control.Controller
	sink   api.CommandSink
	limits control.Setpoint // only Max*/TempBrakeMax are read from here

	mu       sync.Mutex
	last     control.Setpoint // last operator intent (echoed onto telemetry ticks)
	sample   control.Sample   // latest telemetry
	lastTick time.Time
}

// newSupervisorFromEnv builds the host-side supervisor when at least one hard
// limit is configured, otherwise returns nil (supervisor disabled — the command
// path is the bare transport sink). sink is the real transport command sink the
// supervisor forwards to.
func newSupervisorFromEnv(sink api.CommandSink) *supervisor {
	maxRPM := envFloat("ROTAX_SUPERVISOR_MAX_RPM", 0)
	maxTemp := envFloat("ROTAX_SUPERVISOR_MAX_TEMP_C", 0)
	if maxRPM <= 0 && maxTemp <= 0 {
		return nil
	}
	brakeMax := int(envFloat("ROTAX_SUPERVISOR_TEMP_BRAKE_MAX", 250))
	log.Printf("hostd: host-side safety supervisor ENABLED (max_rpm=%.0f max_temp_c=%.0f temp_brake_max=%d); the firmware remains the authoritative safety layer",
		maxRPM, maxTemp, brakeMax)
	return &supervisor{
		ctrl: control.NewController(),
		sink: sink,
		limits: control.Setpoint{
			MaxRPM:       maxRPM,
			MaxTempC:     maxTemp,
			TempBrakeMax: brakeMax,
		},
	}
}

// setCommand is the api.CommandSink hostd installs when the supervisor is active.
// It reverse-maps the wire command into an operator intent, runs it through the
// controller (applying limits + honouring any latched fault), and forwards the
// resulting safe command to the transport.
func (s *supervisor) setCommand(ctx context.Context, cmd protocol.Command) error {
	s.mu.Lock()
	sp := setpointFromCommand(cmd, s.limits)
	s.last = sp
	out, err := s.ctrl.Step(s.tickLocked(), s.sample, sp)
	s.mu.Unlock()
	if err != nil {
		// Unreachable for the wire modes we reverse-map, but if the controller
		// ever rejects an intent, forward the operator command unchanged rather
		// than silently dropping it — the firmware limits still apply.
		log.Printf("hostd: supervisor Step rejected setpoint (%v); forwarding operator command unchanged", err)
		return s.sink(ctx, cmd)
	}
	return s.sink(ctx, protoCommand(out))
}

// onTelemetry is the api telemetry observer. On every frame it re-runs the
// controller against the last operator intent; if a hard limit trips (or a fault
// is latched), it autonomously pushes the safe command to the transport.
func (s *supervisor) onTelemetry(t protocol.Telemetry) {
	s.mu.Lock()
	s.sample = control.Sample{RPM: t.RPM, TorqueNm: t.TorqueNm, TempC: t.TempC}
	out, err := s.ctrl.Step(s.tickLocked(), s.sample, s.last)
	// Only intervene on an actual limit/fault, so a healthy stream never spams
	// the wire with duplicate setpoints (the operator sink + heartbeat own the
	// nominal command).
	intervene := err == nil && (out.RPMLimit || out.Cutback || out.Faulted)
	cmd := protoCommand(out)
	s.mu.Unlock()
	if intervene {
		if err := s.sink(context.Background(), cmd); err != nil {
			log.Printf("hostd: supervisor safe-off write failed: %v", err)
		}
	}
}

// tickLocked returns the elapsed time since the previous controller step. Must
// be called with s.mu held. Only the sweep ramp uses dt; limits/latch do not.
func (s *supervisor) tickLocked() time.Duration {
	now := time.Now()
	dt := 50 * time.Millisecond
	if !s.lastTick.IsZero() {
		dt = now.Sub(s.lastTick)
	}
	s.lastTick = now
	return dt
}

// setpointFromCommand reverse-maps a wire command into a control.Setpoint,
// carrying the configured hard limits so the controller can enforce them.
func setpointFromCommand(cmd protocol.Command, limits control.Setpoint) control.Setpoint {
	sp := limits // copy the Max*/TempBrakeMax fields
	sp.Run = cmd.Run != protocol.RunStop
	switch cmd.Mode {
	case protocol.ModeRPMHold:
		sp.Mode = control.ModeRPMHold
		sp.TargetRPM = float64(cmd.SP)
		sp.Brake = cmd.Brake
	case protocol.ModeThrottleDirect:
		sp.Mode = control.ModeThrottleDirect
		sp.Throttle = cmd.SP
		sp.Brake = cmd.Brake
	default: // ModeOff / unknown → commanded stop
		sp.Mode = control.ModeOff
		sp.Run = false
	}
	return sp
}

// protoCommand maps a controller command back onto the 5-field wire form. It
// deliberately omits the optional sequence number so the on-wire framing is
// byte-for-byte what hostd sent before the supervisor existed.
func protoCommand(out control.Command) protocol.Command {
	return protocol.Command{
		Mode:  out.Mode,
		SP:    out.SP,
		Brake: out.Brake,
		Run:   out.Run,
	}
}

func envFloat(key string, fallback float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
		log.Printf("hostd: ignoring invalid %s=%q (want a number)", key, v)
	}
	return fallback
}

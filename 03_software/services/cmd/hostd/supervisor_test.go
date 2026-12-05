// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"sync"
	"testing"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/control"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
)

// captureSink records every command forwarded to the transport.
type captureSink struct {
	mu   sync.Mutex
	cmds []protocol.Command
}

func (c *captureSink) set(_ context.Context, cmd protocol.Command) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cmds = append(c.cmds, cmd)
	return nil
}

func (c *captureSink) last() (protocol.Command, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cmds) == 0 {
		return protocol.Command{}, false
	}
	return c.cmds[len(c.cmds)-1], true
}

func (c *captureSink) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.cmds)
}

func newTestSupervisor(sink *captureSink, maxRPM, maxTemp float64) *supervisor {
	return &supervisor{
		ctrl: control.NewController(),
		sink: sink.set,
		limits: control.Setpoint{
			MaxRPM:       maxRPM,
			MaxTempC:     maxTemp,
			TempBrakeMax: 200,
		},
	}
}

// A normal throttle command with in-range telemetry passes through unchanged and
// the wire framing stays 5-field (no injected sequence number).
func TestSupervisorForwardsNormalCommand(t *testing.T) {
	sink := &captureSink{}
	sup := newTestSupervisor(sink, 5000, 250)

	err := sup.setCommand(context.Background(), protocol.Command{
		Mode: protocol.ModeThrottleDirect, SP: 600, Brake: 40, Run: protocol.RunIgnition,
	})
	if err != nil {
		t.Fatalf("setCommand: %v", err)
	}
	got, ok := sink.last()
	if !ok {
		t.Fatal("no command forwarded")
	}
	if got.Mode != protocol.ModeThrottleDirect || got.SP != 600 || got.Brake != 40 || got.Run != protocol.RunIgnition {
		t.Fatalf("forwarded = %+v, want throttle-direct sp=600 brake=40 run", got)
	}
	if got.HasSeq {
		t.Fatalf("forwarded command carries a sequence number %+v; wire framing must stay 5-field", got)
	}
	// Healthy telemetry must NOT trigger any autonomous intervention.
	before := sink.count()
	sup.onTelemetry(protocol.Telemetry{RPM: 3000, TorqueNm: 20, TempC: 90})
	if sink.count() != before {
		t.Fatalf("healthy telemetry forwarded %d extra command(s); want none", sink.count()-before)
	}
}

// An over-speed that develops on the telemetry stream (between setpoints) must
// autonomously trip a latched safe-off, stay latched while rpm falls back into
// range, and clear only on an operator stop.
func TestSupervisorLatchesOverspeedFromTelemetry(t *testing.T) {
	sink := &captureSink{}
	sup := newTestSupervisor(sink, 5000, 250)

	// Operator commands a run; telemetry then overshoots the host rpm limit.
	if err := sup.setCommand(context.Background(), protocol.Command{
		Mode: protocol.ModeThrottleDirect, SP: 800, Brake: 0, Run: protocol.RunIgnition,
	}); err != nil {
		t.Fatalf("setCommand: %v", err)
	}
	sup.onTelemetry(protocol.Telemetry{RPM: 5200, TorqueNm: 30, TempC: 100})
	got, ok := sink.last()
	if !ok || got.Mode != protocol.ModeOff || got.Run != protocol.RunStop || got.SP != 0 {
		t.Fatalf("after overspeed forwarded = %+v ok=%v, want autonomous OFF/STOP", got, ok)
	}

	// RPM back in range but still latched: a fresh operator run must be refused
	// (safe-off) until an explicit stop.
	if err := sup.setCommand(context.Background(), protocol.Command{
		Mode: protocol.ModeThrottleDirect, SP: 800, Brake: 0, Run: protocol.RunIgnition,
	}); err != nil {
		t.Fatalf("setCommand while latched: %v", err)
	}
	got, _ = sink.last()
	if got.Mode != protocol.ModeOff || got.Run != protocol.RunStop {
		t.Fatalf("run while latched forwarded = %+v, want still safe-off", got)
	}

	// Operator stop clears the latch.
	if err := sup.setCommand(context.Background(), protocol.Command{
		Mode: protocol.ModeThrottleDirect, Run: protocol.RunStop,
	}); err != nil {
		t.Fatalf("stop: %v", err)
	}
	// The stand spins down; a fresh in-range telemetry frame updates the sample
	// so a re-run isn't immediately re-tripped by the stale over-speed reading.
	sup.onTelemetry(protocol.Telemetry{RPM: 900, TorqueNm: 8, TempC: 95})
	if err := sup.setCommand(context.Background(), protocol.Command{
		Mode: protocol.ModeThrottleDirect, SP: 500, Brake: 0, Run: protocol.RunIgnition,
	}); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	got, _ = sink.last()
	if got.Mode != protocol.ModeThrottleDirect || got.SP != 500 || got.Run != protocol.RunIgnition {
		t.Fatalf("re-run after stop forwarded = %+v, want throttle-direct sp=500 run", got)
	}
}

// newSupervisorFromEnv returns nil (no supervisor in the path) unless a hard
// limit is configured — guaranteeing zero behaviour change by default.
func TestSupervisorDisabledByDefault(t *testing.T) {
	t.Setenv("ROTAX_SUPERVISOR_MAX_RPM", "")
	t.Setenv("ROTAX_SUPERVISOR_MAX_TEMP_C", "")
	if sup := newSupervisorFromEnv((&captureSink{}).set); sup != nil {
		t.Fatalf("supervisor should be nil with no limits configured, got %+v", sup)
	}
	t.Setenv("ROTAX_SUPERVISOR_MAX_RPM", "6000")
	if sup := newSupervisorFromEnv((&captureSink{}).set); sup == nil {
		t.Fatal("supervisor should be enabled once a limit is configured")
	}
}

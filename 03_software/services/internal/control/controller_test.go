// SPDX-License-Identifier: Apache-2.0

package control

import (
	"errors"
	"testing"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
)

func TestThrottleDirectPublishesProtocolSetpoints(t *testing.T) {
	ctrl := NewController()
	cmd, err := ctrl.Step(100*time.Millisecond, Sample{}, Setpoint{
		Mode:     ModeThrottleDirect,
		Run:      true,
		Throttle: 520,
		Brake:    180,
	})
	if err != nil {
		t.Fatalf("Step returned error: %v", err)
	}
	if cmd.Mode != protocol.ModeThrottleDirect || cmd.SP != 520 || cmd.Brake != 180 || cmd.Run != protocol.RunIgnition {
		t.Fatalf("command = %+v, want THROTTLE_DIRECT sp=520 brake=180 run=IGNITION", cmd)
	}
}

func TestLegacyManualMapsToThrottleDirect(t *testing.T) {
	ctrl := NewController()
	cmd, err := ctrl.Step(100*time.Millisecond, Sample{}, Setpoint{
		Mode:     ModeManual,
		Run:      true,
		Throttle: 640,
		Brake:    90,
	})
	if err != nil {
		t.Fatalf("Step returned error: %v", err)
	}
	if cmd.Mode != protocol.ModeThrottleDirect || cmd.SP != 640 || cmd.Brake != 90 {
		t.Fatalf("command = %+v, want legacy manual mapped to throttle direct", cmd)
	}
}

func TestRPMHoldPublishesTargetWithoutHostPID(t *testing.T) {
	ctrl := NewController()
	cmd, err := ctrl.Step(100*time.Millisecond, Sample{RPM: 3800}, Setpoint{
		Mode:      ModeRPMHold,
		Run:       true,
		Throttle:  700,
		Brake:     120,
		TargetRPM: 3000,
	})
	if err != nil {
		t.Fatalf("Step returned error: %v", err)
	}
	if cmd.Mode != protocol.ModeRPMHold || cmd.SP != 3000 || cmd.ActiveTargetRPM != 3000 {
		t.Fatalf("command = %+v, want RPM_HOLD target 3000", cmd)
	}
	if cmd.Brake != 120 {
		t.Fatalf("brake = %d, want unchanged supervisor brake limit 120", cmd.Brake)
	}
}

func TestSweepPublishesAdvancingRPMHoldSetpoint(t *testing.T) {
	ctrl := NewController()
	setpoint := Setpoint{
		Mode:               ModeSweep,
		Run:                true,
		Brake:              230,
		SweepStartRPM:      1000,
		SweepEndRPM:        1200,
		SweepRateRPMPerSec: 100,
	}
	first, err := ctrl.Step(time.Second, Sample{RPM: 900}, setpoint)
	if err != nil {
		t.Fatalf("first Step returned error: %v", err)
	}
	second, err := ctrl.Step(5*time.Second, Sample{RPM: 1100}, setpoint)
	if err != nil {
		t.Fatalf("second Step returned error: %v", err)
	}
	if first.Mode != protocol.ModeRPMHold || first.SP != 1100 || first.Brake != 230 {
		t.Fatalf("first command = %+v, want RPM_HOLD sp=1100 brake=230", first)
	}
	if second.Mode != protocol.ModeRPMHold || second.SP != 1200 {
		t.Fatalf("second command = %+v, want clamp to RPM_HOLD sp=1200", second)
	}
}

func TestInertialModeUsesThrottleDirectAndZeroBrake(t *testing.T) {
	ctrl := NewController()
	cmd, err := ctrl.Step(100*time.Millisecond, Sample{}, Setpoint{
		Mode:     ModeInertial,
		Run:      true,
		Throttle: 850,
		Brake:    600,
	})
	if err != nil {
		t.Fatalf("Step returned error: %v", err)
	}
	if cmd.Mode != protocol.ModeThrottleDirect || cmd.SP != 850 || cmd.Brake != 0 {
		t.Fatalf("command = %+v, want THROTTLE_DIRECT sp=850 brake=0", cmd)
	}
}

func TestFailsafeCommandsGoOff(t *testing.T) {
	ctrl := NewController()
	cases := []struct {
		name     string
		setpoint Setpoint
		check    func(Command) bool
	}{
		{
			name:     "estop",
			setpoint: Setpoint{Mode: ModeThrottleDirect, Run: true, EStop: true, Throttle: 900, Brake: 900},
			check:    func(cmd Command) bool { return cmd.EStopped },
		},
		{
			name:     "offline",
			setpoint: Setpoint{Mode: ModeRPMHold, Run: true, Offline: true, TargetRPM: 6500, Brake: 300},
			check:    func(cmd Command) bool { return cmd.Offline },
		},
		{
			name:     "heartbeat",
			setpoint: Setpoint{Mode: ModeRPMHold, Run: true, HeartbeatExpired: true, TargetRPM: 6500, Brake: 300},
			check:    func(cmd Command) bool { return cmd.HeartbeatExpired },
		},
		{
			name:     "run false",
			setpoint: Setpoint{Mode: ModeThrottleDirect, Run: false, Throttle: 500, Brake: 100},
			check:    func(Command) bool { return true },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd, err := ctrl.Step(100*time.Millisecond, Sample{RPM: 2000}, tc.setpoint)
			if err != nil {
				t.Fatalf("Step returned error: %v", err)
			}
			if cmd.Mode != protocol.ModeOff || cmd.SP != 0 || cmd.Brake != 0 || cmd.Run != protocol.RunStop || !tc.check(cmd) {
				t.Fatalf("failsafe command = %+v, want OFF/STOP with expected flag", cmd)
			}
		})
	}
}

func TestLimitsApplyAtSupervisorLevel(t *testing.T) {
	ctrl := NewController()
	overRPM, err := ctrl.Step(100*time.Millisecond, Sample{RPM: 5200}, Setpoint{
		Mode:     ModeThrottleDirect,
		Run:      true,
		Throttle: 700,
		Brake:    50,
		MaxRPM:   5000,
	})
	if err != nil {
		t.Fatalf("RPM limit Step returned error: %v", err)
	}
	if overRPM.Mode != protocol.ModeOff || overRPM.SP != 0 || overRPM.Brake != 0 || overRPM.Run != protocol.RunStop || !overRPM.RPMLimit {
		t.Fatalf("RPM limit command = %+v, want OFF/STOP", overRPM)
	}

	// The RPM limit latches — clear it with an operator stop before testing the
	// (independent) temperature cutback on the same controller.
	if _, err := ctrl.Step(100*time.Millisecond, Sample{RPM: 0}, Setpoint{Run: false}); err != nil {
		t.Fatalf("stop Step returned error: %v", err)
	}

	hot, err := ctrl.Step(100*time.Millisecond, Sample{TempC: 260}, Setpoint{
		Mode:         ModeThrottleDirect,
		Run:          true,
		Throttle:     700,
		Brake:        800,
		MaxTempC:     250,
		TempBrakeMax: 200,
	})
	if err != nil {
		t.Fatalf("cutback Step returned error: %v", err)
	}
	if hot.SP > 300 || hot.Brake > 200 || !hot.Cutback {
		t.Fatalf("cutback command = %+v, want sp<=300 brake<=200 with flag", hot)
	}
}

func TestProtocolCommandAddsSequence(t *testing.T) {
	cmd := Command{
		Mode:  protocol.ModeRPMHold,
		SP:    7200,
		Brake: 240,
		Run:   protocol.RunIgnition,
	}
	got := cmd.ProtocolCommand(42)
	want := protocol.Command{Mode: protocol.ModeRPMHold, SP: 7200, Brake: 240, Run: protocol.RunIgnition, Seq: 42, HasSeq: true}
	if got != want {
		t.Fatalf("ProtocolCommand = %+v, want %+v", got, want)
	}
	line, err := protocol.EncodeCommand(got)
	if err != nil {
		t.Fatalf("EncodeCommand returned error: %v", err)
	}
	if line != "C,1,7200,240,1,42\n" {
		t.Fatalf("encoded command = %q, want protocol 2.1 line", line)
	}
}

func TestPowerIsStillComputedFromTelemetry(t *testing.T) {
	ctrl := NewController()
	cmd, err := ctrl.Step(100*time.Millisecond, Sample{RPM: 6000, TorqueNm: 20}, Setpoint{
		Mode:     ModeThrottleDirect,
		Run:      true,
		Throttle: 500,
	})
	if err != nil {
		t.Fatalf("Step returned error: %v", err)
	}
	if cmd.PowerW <= 0 {
		t.Fatalf("PowerW = %v, want positive mechanical power estimate", cmd.PowerW)
	}
}

func TestUnknownMode(t *testing.T) {
	ctrl := NewController()
	_, err := ctrl.Step(100*time.Millisecond, Sample{}, Setpoint{Mode: "bad", Run: true})
	if !errors.Is(err, ErrUnknownMode) {
		t.Fatalf("error = %v, want ErrUnknownMode", err)
	}
}

// A tripped over-speed hard limit must LATCH: subsequent steps stay safe-off even
// when rpm falls back under the limit, until the operator commands stop (Run=false).
func TestOverspeedFaultLatchesUntilStop(t *testing.T) {
	ctrl := NewController()
	run := func(rpm float64, running bool) Command {
		cmd, err := ctrl.Step(100*time.Millisecond, Sample{RPM: rpm}, Setpoint{
			Mode: ModeThrottleDirect, Run: running, Throttle: 700, Brake: 50, MaxRPM: 5000,
		})
		if err != nil {
			t.Fatalf("Step: %v", err)
		}
		return cmd
	}

	// Trip the limit.
	if c := run(5200, true); !c.RPMLimit || !c.Faulted || c.Run != protocol.RunStop {
		t.Fatalf("over-limit step = %+v, want tripped+latched safe-off", c)
	}
	// RPM back in range, still commanding run -> must STAY latched safe-off.
	if c := run(1000, true); !c.Faulted || c.Run != protocol.RunStop || c.SP != 0 {
		t.Fatalf("in-range step after trip = %+v, want still latched safe-off", c)
	}
	// Operator stop clears the latch.
	run(0, false)
	// Re-run at a safe rpm -> normal command resumes, no fault.
	if c := run(1000, true); c.Faulted || c.Mode != protocol.ModeThrottleDirect || c.Run != protocol.RunIgnition {
		t.Fatalf("re-run after stop = %+v, want normal throttle-direct, no fault", c)
	}
}

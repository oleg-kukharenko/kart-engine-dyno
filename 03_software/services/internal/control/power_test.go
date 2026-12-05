// SPDX-License-Identifier: Apache-2.0

package control

import (
	"errors"
	"math"
	"testing"
	"time"
)

func almostEqual(got, want float64) bool {
	return math.Abs(got-want) < 1e-9
}

func TestAngularVelocity(t *testing.T) {
	got := AngularVelocity(6000)
	want := 200 * math.Pi
	if !almostEqual(got, want) {
		t.Fatalf("AngularVelocity(6000) = %.12f, want %.12f", got, want)
	}
}

func TestMechanicalPower(t *testing.T) {
	got := MechanicalPower(20, 3000)
	want := 20 * 100 * math.Pi
	if !almostEqual(got, want) {
		t.Fatalf("MechanicalPower(20, 3000) = %.12f, want %.12f", got, want)
	}
}

func TestAngularAcceleration(t *testing.T) {
	got, err := AngularAcceleration(3000, 3600, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("AngularAcceleration returned error: %v", err)
	}
	want := (AngularVelocity(3600) - AngularVelocity(3000)) / 0.2
	if !almostEqual(got, want) {
		t.Fatalf("AngularAcceleration = %.12f, want %.12f", got, want)
	}
}

func TestInertialTorque(t *testing.T) {
	got, err := InertialTorque(0.08, 3000, 3600, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("InertialTorque returned error: %v", err)
	}
	want := 0.08 * (AngularVelocity(3600) - AngularVelocity(3000)) / 0.2
	if !almostEqual(got, want) {
		t.Fatalf("InertialTorque = %.12f, want %.12f", got, want)
	}
}

func TestSweepTorque(t *testing.T) {
	got, err := SweepTorque(0.08, 3000, 3600, 200*time.Millisecond, 12.5)
	if err != nil {
		t.Fatalf("SweepTorque returned error: %v", err)
	}
	want := 0.08*(AngularVelocity(3600)-AngularVelocity(3000))/0.2 + 12.5
	if !almostEqual(got, want) {
		t.Fatalf("SweepTorque = %.12f, want %.12f", got, want)
	}
}

func TestRejectsInvalidInputs(t *testing.T) {
	if _, err := AngularAcceleration(3000, 3600, 0); !errors.Is(err, ErrNonPositiveDT) {
		t.Fatalf("AngularAcceleration error = %v, want ErrNonPositiveDT", err)
	}
	if _, err := InertialTorque(-0.1, 3000, 3600, time.Second); !errors.Is(err, ErrNegativeInertia) {
		t.Fatalf("InertialTorque error = %v, want ErrNegativeInertia", err)
	}
}

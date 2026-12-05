// SPDX-License-Identifier: Apache-2.0

package control

import (
	"errors"
	"math"
	"time"
)

var (
	ErrNegativeInertia = errors.New("moment of inertia must be non-negative")
	ErrNonPositiveDT   = errors.New("sample interval must be positive")
)

// AngularVelocity converts crank speed from rpm to rad/s.
func AngularVelocity(rpm float64) float64 {
	return rpm * 2 * math.Pi / 60
}

// MechanicalPower returns shaft power in watts for torque in N*m and speed in rpm.
func MechanicalPower(torqueNm, rpm float64) float64 {
	return torqueNm * AngularVelocity(rpm)
}

// AngularAcceleration estimates angular acceleration in rad/s^2 between two rpm samples.
func AngularAcceleration(previousRPM, currentRPM float64, dt time.Duration) (float64, error) {
	if dt <= 0 {
		return 0, ErrNonPositiveDT
	}
	return (AngularVelocity(currentRPM) - AngularVelocity(previousRPM)) / dt.Seconds(), nil
}

// InertialTorque returns torque needed to accelerate inertia by the observed rpm delta.
func InertialTorque(momentOfInertiaKgM2, previousRPM, currentRPM float64, dt time.Duration) (float64, error) {
	if momentOfInertiaKgM2 < 0 {
		return 0, ErrNegativeInertia
	}
	alpha, err := AngularAcceleration(previousRPM, currentRPM, dt)
	if err != nil {
		return 0, err
	}
	return momentOfInertiaKgM2 * alpha, nil
}

// SweepTorque estimates engine torque during a sweep: M = I*alpha + M_brake.
func SweepTorque(momentOfInertiaKgM2, previousRPM, currentRPM float64, dt time.Duration, brakeTorqueNm float64) (float64, error) {
	inertialTorque, err := InertialTorque(momentOfInertiaKgM2, previousRPM, currentRPM, dt)
	if err != nil {
		return 0, err
	}
	return inertialTorque + brakeTorqueNm, nil
}

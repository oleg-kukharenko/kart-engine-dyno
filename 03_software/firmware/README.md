# firmware — Pico W firmware (C/C++)

A single binary for **the stand and the emulator** (the only difference is the calibration constants in the config).
Implements: HX711 reading (bit-bang GP6/GP8), MAX31855 (bit-bang SPI GP7/GP10/GP12), rpm capture (60-2, GP3),
throttle/brake PWM (GP0/GP2), digital run/ign (GP5), speed PID, torque/power calculation, MQTT client.

Build: Pico SDK + CMake. Pins — `include/pinmap.h` (HW/SW contract). Bit-bang clock ≤ ~1 MHz.

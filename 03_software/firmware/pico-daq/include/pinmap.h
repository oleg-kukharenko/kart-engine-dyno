// SPDX-License-Identifier: Apache-2.0
// pinmap.h — HW/SW contract (see 02_electronics/Stand_sw_hw.md). Same pins on the dyno and the emulator.
#pragma once
// Command outputs
#define PIN_THROTTLE 0   // GP0  PWM -> throttle
#define PIN_BRAKE    2   // GP2  PWM -> load (retarder current)
#define PIN_RUN_IGN  5   // GP5  digital -> ignition/start
// Clocks/CS (outputs)
#define PIN_HX_SCK   6   // GP6  HX711 PD_SCK
#define PIN_SPI_SCK  7   // GP7  MAX31855 SCK (bit-bang)
#define PIN_MAX_CS  10   // GP10 MAX31855 CS
// Data/sensor inputs
#define PIN_RPM      3   // GP3  60-2 (capture, divider/Hall conditioning external)
#define PIN_HX_DT    8   // GP8  HX711 DOUT
#define PIN_MISO    12   // GP12 MAX31855 SO
// 2nd measurement channel (engine-dyno) per schematic rev.5:
//   engine torque -> UART1: RX=GP9 (data, from sensor/Nano), TX=GP4 (configuration);
//     on the real dyno via MAX3232, in HIL Nano D11->divider->GP9, GP4->Nano D9.
//   engine rpm    -> GP1: frequency input (PIO period capture, like 60-2). HIL: Nano D12.
#define PIN_ENG_UART_TX 4  // GP4  UART1 TX -> sensor configuration (Pico -> Nano D9)
#define PIN_ENG_UART_RX 9  // GP9  UART1 RX <- engine torque (Nano D11 -> divider)
#define PIN_ENGINE_RPM  1  // GP1  input: engine rpm (frequency, PIO)
// Emergency stop: auxiliary contact of the E-STOP button on GP15 (active low,
// internal pull-up: not pressed = HIGH, pressed/grounded = LOW). The primary
// E-STOP is hardware: it cuts retarder power and ignition independently of the Pico;
// this input lets the firmware know it was pressed. Not wired on the emulator
// (the pull-up holds "not pressed").
#define PIN_ESTOP   15   // GP15 input, E-STOP (active-low, pull-up)

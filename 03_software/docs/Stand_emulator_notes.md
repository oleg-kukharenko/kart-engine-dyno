# Dyno stand emulator

Document updated 2026-06-25 against the full project package.

Source of truth for soldering and programming:

- `HW_SW_emulator/Stand_HIL_schematic.md`
- `../../02_electronics/Emulator_schematic_EN.png` / `.svg`
- `HW_SW_emulator/Stand_real_schematic.md`
- `../../02_electronics/Stand_schematic_EN.png` / `.svg`
- `firmware/pico-daq/include/pinmap.h`

Do not use the old pinout of the early SIL/HIL variant.

## Verified Pico + Nano HIL pinout

Pico -> Nano commands:

| Function | Pico W | Circuit | Nano |
|---|---:|---|---:|
| throttle | GP0 | PWM -> RC `4.7 kOhm + 10 uF` -> ADC | A0 |
| brake | GP2 | PWM -> RC `4.7 kOhm + 10 uF` -> ADC | A1 |
| run/ign | GP5 | direct, Nano input | D8 |
| HX711 SCK | GP6 | direct, Nano input | D6 |
| MAX31855 SCK | GP7 | direct, Nano input | D5 |
| MAX31855 CS | GP10 | direct, Nano input | D2 |

Nano -> Pico sensors:

| Function | Nano | Circuit | Pico W |
|---|---:|---|---:|
| RPM 60-2 | D10 | divider `2.2 kOhm / 3.9 kOhm` to 3.3 V | GP3 |
| HX711 DOUT | D4 | divider `2.2 kOhm / 3.9 kOhm` to 3.3 V | GP8 |
| MAX31855 SO | D3 | divider `2.2 kOhm / 3.9 kOhm` to 3.3 V | GP12 |

Critical: `A0`, `A1`, `D8`, `D6`, `D5`, `D2` on the Nano must always be inputs. The only Nano outputs are `D10`, `D4`, `D3`.

## Real stand

The real stand uses the same Pico functions: `GP0`, `GP2`, `GP3`, `GP5`, `GP6`, `GP7`, `GP8`, `GP10`, `GP12`.
HX711 and MAX31855 are powered from 3.3 V and connect directly to the Pico; the 60-2 Hall sensor goes to `GP3` via a `4.7 kOhm` pull-up to 3V3 and an RC `1 kOhm / 1 nF`.

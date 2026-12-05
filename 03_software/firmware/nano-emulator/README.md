# nano-emulator

Stand emulator (ATmega Nano, Arduino C++). The Nano works as a plant/HIL emulator for the real Pico W firmware.

## Source of truth

- `../../docs/HW_SW_emulator/Stand_HIL_schematic.md`
- `../../../02_electronics/Emulator_schematic_EN.png/.svg`

## Verified HIL pinout

Pico -> Nano commands:

| Function | Pico | Circuit | Nano |
|---|---:|---|---:|
| throttle | GP0 | PWM -> 4.7k + 10 uF -> ADC | A0 |
| brake | GP2 | PWM -> 4.7k + 10 uF -> ADC | A1 |
| run/ign | GP5 | direct, Nano input | D8 |
| HX711 SCK | GP6 | direct, Nano input | D6 |
| MAX31855 SCK | GP7 | direct, Nano input | D5 |
| MAX31855 CS | GP10 | direct, Nano input | D2 |

Nano -> Pico sensors:

| Function | Nano | Circuit | Pico |
|---|---:|---|---:|
| RPM 60-2 | D10 | divider 5 V -> 3.3 V | GP3 |
| HX711 DOUT | D4 | divider 5 V -> 3.3 V | GP8 |
| MAX31855 SO | D3 | divider 5 V -> 3.3 V | GP12 |

Critical: `D8`, `D6`, `D5`, `D2`, `A0`, `A1` on the Nano are always inputs. If the Nano drives an output on a direct line from the Pico, the Pico can be damaged.

```bash
arduino-cli compile --fqbn arduino:avr:nano firmware/nano-emulator/nano_dyno_emulator
arduino-cli upload  --fqbn arduino:avr:nano -p <PORT> firmware/nano-emulator/nano_dyno_emulator
```

By default the sketch reads HIL commands from `A0/A1/D8` (`HIL_INPUTS=1`). For the old pure Serial-SIL without a connected Pico, build with `-DHIL_INPUTS=0` so that `C,<throttle>,<brake>,<run>` commands are not overwritten by the Nano inputs.

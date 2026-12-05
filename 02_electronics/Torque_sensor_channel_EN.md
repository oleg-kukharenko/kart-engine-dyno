# Torque-sensor 2nd measurement channel on the same Pico (EN)

> **Sensor selected: TorqSense RWT420** (SAW, non-contact, digital RS232/CANbus/USB, ≥16,000 rpm, FSD ~50 Nm, ~$2–4k).
> Recommended integration — **variant B (digital)**: torque via RS232 → MAX3232 → Pico UART RX (LEFT row), speed via pulse output to a frequency pin (left row) → **no wrapping, no ADC**. The section below (GP26 ADC ±10 V) remains as a **fallback** for the analog RWT410. Spec — `01_mechanics/Mechanics_and_calculation_EN.md` §2.5a.


> Draft translation — RU (`Torque_sensor_channel_EN.md`) is canon.

Adding engine **torque** and **rpm** measurement (high-rpm side) without a second controller — on the same
Pico W. Needed for absolute crank figures and the transmission-loss map η(n,M). Pin map / harness of the
production stand — `Stand_real_schematic.md`; contract — `contracts/telemetry.md`.

## 1. Principle
One Pico serves both channels synchronously (one timestamp per sample) — the condition for a correct η(n,M)
map. No second controller needed: the RP2040 has free pins and all three ADC inputs.

## 2. Free Pico resources
- Used: GP0,2,3,5,6,7,8,10,12,15.
- Free: **GP1, GP9, GP13** (digital) and **ADC inputs GP26/GP27/GP28** (currently unused).
- Key: on the RP2040 the ADC is only on **GP26/GP27/GP28**.

## 3. Layout (optimum: analog torque + frequency rpm)
| Sensor signal | Pico pin | How | Harness |
|---|---|---|---|
| engine torque (analog ±10 / 0–10 V) | **GP26 (ADC0)** | ADC | divider + level shift → 0…3.3 V + OA buffer + clamp diodes to 3.3 V |
| engine rpm (pulse/frequency output) | **GP1** | input capture (like 60-2) | pull-up + RC debounce; if the sensor has a frequency output |
| spare | GP27/GP28 (ADC1/2), GP9/GP13 | — | for a 2nd analog/digital if needed |

**Why rpm by frequency, not analog:** a frequency input is more accurate than DAC→divider→ADC and does not
waste resolution. If the sensor has **only** an analog rpm output — use GP27 (ADC1), but that is coarser.

**Why torque via a harness:** the sensor output is ±10 / 0–10 V, while the **Pico ADC tolerates only
0…3.3 V**. So: scale/shift ±10 V → 0…3.3 V (unipolar), OA buffer (low output impedance into the ADC), clamp
diodes to 3.3 V (input protection). Same logic as the throttle/brake input harness.

## 4. Firmware (same loop)
- Add to the main loop `adc_read(GP26)` → `torque_engine`; frequency capture on GP1 → `rpm_engine`.
- Both fields into the telemetry frame (contract 2.2, below), synchronous with the shaft `rpm/torque`.
- ⚠️ Loop load grows: tie to the bit-bang tech debt (PIO/DMA/HW-SPI) so the 2nd channel does not break the
  control-loop period.

## 5. Accuracy and caveats
- Pico ADC — 12-bit, ~500 kS/s, noisy → average. Enough for the **η map** (it is a correction, not shaft
  metrology). Absolute crank metrology is provided by the **sensor itself** (its class 0.1–0.2 % FS), not the
  Pico ADC.
- Sensor is **removable**: after building η(n,M) the channel is not needed for routine runs; telemetry fields
  become optional (contract 2.2 backward-compatible — with no sensor the fields are empty/0).

## 6. Contract impact (2.1 → 2.2)
- Add `torque_engine`, `rpm_engine` (backward-compatible; absence = empty/0).
- Update `contracts/telemetry.md`, codec tests, WebSocket schema, `/api/v1`. Separate ADR.

## 7. Emulator (HIL/SIL)
- Extend the Nano emulator / `plant_model.py` with the engine side (rpm/torque before the reduction) and the
  ratio `i`, so dual-channel telemetry is testable without hardware.


## Final 2nd-channel pinout (RWT420, digital)
- **Engine torque → UART1: RX = GP9** (required), **TX = GP4** (opt., sensor config), + **GND**.
- **Engine rpm → GP1** (pulse/frequency input) — **wired earlier**, unchanged.
- **GP26/ADC unused** (only a fallback for the analog RWT410 ±10 V).

### Production stand (real RWT420)
Sensor outputs **RS232 (±≈12 V)** → **MAX3232** (RS232↔3.3 V) → **UART1 RX GP9**. TX GP4 → MAX3232 → sensor (opt.).
MAX3232 mandatory (RS232 cannot go directly into the Pico).

### Emulator (HIL, Nano instead of sensor) — MAX3232 NOT needed
The Nano drives **UART at logic level** from its TX → **GP9 RX**. Since the Nano is 5 V and the Pico tolerates 3.3 V,
put a **5V→3.3V divider** on the Nano TX → GP9 line (like rpm/hx_dt/miso). No RS232 shifter here.
Engine rpm — Nano pulse → divider → GP1.

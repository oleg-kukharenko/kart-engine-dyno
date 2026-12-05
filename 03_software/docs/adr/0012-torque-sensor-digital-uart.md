# ADR-0012 — 2nd channel torque sensor: TorqSense RWT420, digital over UART1 (GP9)

Status: accepted (as-built, 2026-07-13). **Supersedes item 1 of ADR-0010** (engine
torque via GP26 ADC). Related to ADR-0010 (contract 2.2), ADR-G8 (engine-dyno).

## Context
ADR-0010 §1 assumed engine torque via the **analog input GP26 (ADC0)** with
±10/0–10 V conditioning. During hardware selection the owner decided in favour of a
**digital** sensor: `02_electronics/Torque_sensor_channel_EN.md` (option B).
Earlier (ADR-0010) the TorqSense **RWT420** was fixed (SAW, non-contact, ≥16 000 rpm,
FSD ~50 N·m) with an RS232 digital output and a pulse RPM output. The Pico ADC
(12 bit, noisy) as the main path is metrologically weaker than a digital sensor.

## Decision (as-built)
1. **Engine torque — digital over the Pico's `UART1`**: **RX = GP9** (TX = GP4,
   optional). Frame `T,<N·m×10>\n`, 38400 baud. GP26/ADC is **not used**
   as the main path.
2. **Engine RPM — by frequency on `GP1`** (PIO period capture), 1 pulse/rev.
3. **Torque line conditioning:**
   - production stand: sensor RS232 → **MAX3232** → 3.3 V → UART1 RX (GP9);
   - HIL emulator: Nano TX (D11) → **5 V → 3.3 V divider** → GP9 (no MAX3232 needed).
4. **Fallback** for the analog RWT410 (±10 V) is kept as an option: → buffer/clamp →
   **GP26 ADC0**. This is a backup path, not the main one.
5. Telemetry contract **2.2 does not change** (ADR-0010 §2): the `torque_engine`/
   `rpm_engine` fields are the same regardless of whether the analog input or UART fills them.

## Implementation (in firmware/emulator)
- Pico `main.c`: `uart_init(uart1, 38400)`, `engine_uart_poll()` parses `T,...` →
  `torque_engine_nm` (strtol + clamp 0…100 N·m); engine RPM — PIO on
  `PIN_ENGINE_RPM` (GP1). GP26/ADC is not used for torque.
- Nano emulator: TX-only software UART for torque on D11 (SoftwareSerial occupies PCINT2),
  engine RPM on D12; level calibration for the 5 V→3.3 V divider.

## Consequences
- ADR-0010 §1 (GP26 ADC as the main path) is **obsolete** — the source of truth for the torque pin
  is now here and in `Torque_sensor_channel_EN.md`. Contract 2.2 and all
  downstream analytics (η, crankshaft, wear) are unaffected — they work with fields,
  not with the physical input.
- Crankshaft metrology is provided by the RWT420 accuracy class (0.1–0.2 % FS), not by the Pico ADC.
- The RWT420 is **removable** (this ADR does not change that): installed for η map calibration/acceptance,
  removed for routine runs; routine torque comes from the retarder reaction arm
  on the stand shaft (see `Engine_dyno_concept_EN.md` §2, §3.4).

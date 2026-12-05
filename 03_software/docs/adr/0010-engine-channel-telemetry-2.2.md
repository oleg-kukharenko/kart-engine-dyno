# ADR-0010 — 2nd measurement channel (engine side) and telemetry contract 2.2

Status: accepted (2026-07-06). Related to ADR-G8 (pivot hub-dyno → engine-dyno).

> ⚠️ **Item 1 (engine torque via GP26 ADC) is SUPERSEDED by ADR-0012.** As-built: engine
> torque is digital over UART1 (RX=GP9), sensor TorqSense RWT420; GP26/ADC is only the
> fallback path for the analog RWT410. Contract 2.2 (items 2–4) remains in force unchanged.

## Context
The pivot to an engine stand requires **absolute crankshaft figures** and a **loss map η(n,M)**
(stand shaft → crankshaft). For this a removable inline torque sensor is installed on the high-speed side of the engine;
its torque and RPM must be delivered to the host by the same path as the
stand-shaft data, **synchronously** (one timestamp per sample — a condition for a correct η map).
Hardware details — `02_electronics/Torque_sensor_channel_EN.md`; format specification —
`contracts/Telemetry_contract_2.2.md`.

## Decision
1. **One Pico serves both channels** (no second controller needed): the RP2040 has
   free pins and ADC. Engine torque → **GP26 (ADC0)** (via ±10/0–10 V →
   0…3.3 V conditioning + op-amp buffer + clamp), engine RPM → **GP1** (input capture, by frequency).
2. **Telemetry contract 2.1 → 2.2, backward compatible.** DAQ→host frame:
   `D,<rpm>,<torque×10>,<power>,<temp×10>,<throttle_act>,<mode>,<torque_engine×10>,<rpm_engine>[,<seq>]`.
   The 2nd channel fields come **before** the optional `<seq>`. The `C,...` command does not change
   (the 2nd channel is measurement only).
3. **The receiver reads both formats** (2.1 and 2.2); no sensor → fields are `0`
   (the frame stays valid). Downstream builds η / crankshaft comparison only when
   `rpm_engine > 0`; otherwise it works on stand-shaft data, as before.
4. **Validation at the boundary** protocol/gateway: `rpm_engine` 0…20000; `torque_engine`
   0…100 N·m (×10 → 0…1000). Out of range — frame rejected + log.

## Implementation (done in this increment)
- Go `internal/protocol`: fields `EngineTorqueNm/EngineRPM/HasEngine`; `DecodeTelemetry`
  accepts 9/10-field frames + validation; `EncodeTelemetry` emits 2.2 when `HasEngine`;
  round-trip 2.2 tests, 2.1 reading, range validation.
- Firmware `pico_daq_core`: `pico_sample_t.torque_engine_nm/rpm_engine`;
  `pico_format_telemetry` emits 2.2 (0 without a sensor); host test for 2.2.
- WebSocket JSON: `torque_engine_Nm`, `rpm_engine` (`omitempty` — only with a sensor).

## Remaining (next steps of Phase 1)
- Firmware HAL: `adc_read(GP26)` → `torque_engine`, frequency capture GP1 → `rpm_engine`
  (synchronous with the stand-shaft data). ⚠️ tie in with the bit-bang tech debt (loop load).
- Emulator (`nano-emulator`/`plant_model.py`): engine side + ratio `i`.
- Analytics: `transmission.py` (η(n,M), stand shaft → crankshaft), `health.py` (wear).
- DB: fields/entities `engine`, `engine_baseline`, `transmission_map`, extend `calibrations`.

## Consequences
- Compatibility: old 2.1 firmware keeps working (the host reads 2.1); the transition is
  by reflashing the Pico with 2.2. The `/api/v1`/WS JSON schema is extended additively (omitempty).
- Accuracy: the Pico ADC (12 bit, noisy) is sufficient for an η **correction**; crankshaft metrology
  is provided by the sensor's own accuracy class (0.1–0.2 % FS), not by the ADC.

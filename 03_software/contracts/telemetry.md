# Telemetry and command protocol

The source of truth for rev. 2.1 is `../docs/HW_SW_emulator/`, especially
`Software_technical_spec.md`, `Stand_HIL_schematic.md`, ADR-0004 and ADR-0005.

The contract is shared by the standalone Nano, the Pico W in HIL and the production Pico W. The transport
underneath changes: USB-CDC serial for the standalone Nano, MQTT for the Pico W.

## host → DAQ

`C,<mode>,<sp>,<brake>,<run>[,<seq>]`

| Field | Format | Units | Range | Meaning |
|---|---|---:|---:|---|
| `mode` | enum | — | `0/1/2` | `0=OFF`, `1=RPM_HOLD`, `2=THROTTLE_DIRECT` |
| `sp` | int | rpm or ‰ | per mode | speed target for `RPM_HOLD`, throttle `0..1000` for `THROTTLE_DIRECT` |
| `brake` | int | ‰ | `0..1000` | load setpoint / retarder coil current |
| `run` | enum | — | `0/1/2` | `0=STOP`, `1=IGNITION`, `2=START` |
| `seq` | uint | — | optional | monotonic message number for MQTT/serial deduplication |

Commands are published on change and as a heartbeat at about 10 Hz. The fast speed PID
lives in the Pico; the host does not close the fast loop.

## DAQ → host

`D,<rpm>,<torque>,<power>,<temp>,<throttle_act>,<mode>[,<seq>]`

| Field | Format | Units | Range | Source |
|---|---|---:|---:|---|
| `rpm` | int | rpm | `0..16000` | 60-2 trigger wheel + Hall / HIL pulses |
| `torque` | int x10 | N*m | `-500..4000` | load cell → HX711 |
| `power` | int | W | `0..120000` | Pico: `P = M * omega` |
| `temp` | int x10 | deg C | `-400..10000` | type K thermocouple → MAX31855 |
| `throttle_act` | int | ‰ | `0..1000` | actual output of the Pico PID |
| `mode` | enum | — | `0/1/2` | active mode |
| `seq` | uint | — | optional | monotonic message number for MQTT/serial deduplication |

Telemetry is published at 50 Hz.

The hostd decoder rejects the **whole** frame if any primary-channel field is outside
the ranges in the table above: `rpm` `0..16000`, `torque` `-50..400` N·m (`-500..4000` ×10),
`power` `0..120000` W, `temp` `-40..1000` °C (`-400..10000` ×10), `throttle_act`
`0..1000`, `mode` `0..2`. This mirrors the rejection of the 2nd channel (below).

For compatibility during the transition, the Go codec accepts the old form `D,<rpm>,<torque_Nm>,<power_W>,<temp_C>`, but new encoders/tests use contract 2.1. In contract 2.1, `torque` and `temp` are sent as `int x10`.

### Contract 2.2 (engine-dyno, 2nd channel) — backward compatible

`D,<rpm>,<torque×10>,<power>,<temp×10>,<throttle_act>,<mode>,<torque_engine×10>,<rpm_engine>[,<seq>]`

| Field | Format | Units | Range | Source |
|---|---|---:|---:|---|
| `torque_engine` | int x10 | N*m | `0..1000` | in-line engine torque sensor (removable), crankshaft |
| `rpm_engine` | int | rpm | `0..20000` | frequency output of the engine speed sensor (GP1) |

The 2nd-channel fields are inserted **before** `seq`. The 2.2 codec reads both 2.1 (6 fields + seq)
and 2.2 (8 fields + seq); no sensor → the fields are `0`. The hostd decoder rejects the **whole**
frame when `torque_engine` is outside `0..1000` (×10) or `rpm_engine` is outside `0..20000`, so
the firmware **clamps** both 2nd-channel fields to these ranges on emission — a bad reading from the
removable sensor must not take down the primary stand-shaft channel. Synchronism (one timestamp with
the shaft values) is a precondition for a correct loss map η(n,M). Full specification —
`Telemetry_contract_2.2.md`; rationale — `docs/adr/0010-engine-channel-telemetry-2.2.md`.
WebSocket JSON: `torque_engine_Nm`, `rpm_engine` added (omitempty).

## MQTT

- `stand/<id>/telemetry` — QoS 0.
- `stand/<id>/cmd` — QoS 0 for continuous setpoints, QoS 1 for critical transitions.
- `stand/<id>/status` — retained LWT `online/offline`.
- `stand/<id>/config` — retained calibrations and limits.

The payload is a `C`/`D` string; an MQTT message is discrete, `\n` is not required.
On USB serial, `\n` and the CRC remain.

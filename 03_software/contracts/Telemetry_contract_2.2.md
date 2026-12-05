# Telemetry contract 2.2 (engine-dyno, 2nd channel)

> Extension of contract 2.1 → 2.2. **Backward compatible.** Changed via `contracts/` + codec tests + an ADR
> (per the project ADRs (`docs/adr/`)).

## 1. What is added
Two fields of the 2nd measuring channel (in-line engine torque sensor, high-speed side):
- `torque_engine` — torque at the crankshaft, N·m ×10 (fixed-point, like the primary `torque`);
- `rpm_engine` — crankshaft speed, rpm (integer).

The sensor is **removable**: when it is absent the fields are sent as `0` (or empty) — the receiver must accept this.

## 2. Telemetry frame DAQ→host

**2.1 (current):**
```
D,<rpm>,<torque×10>,<power>,<temp×10>,<throttle_act>,<mode>[,<seq>]
```
**2.2 (new):**
```
D,<rpm>,<torque×10>,<power>,<temp×10>,<throttle_act>,<mode>,<torque_engine×10>,<rpm_engine>[,<seq>]
```
- The 2nd-channel fields are inserted **before** the optional `<seq>`.
- The codec version is determined by the field count: 6 (+seq) = 2.1; 8 (+seq) = 2.2. The 2.2 codec reads both formats
  (missing 2nd-channel fields → 0).
- Units: `torque_engine` — N·m×10; `rpm_engine` — rpm. Each side is at **its own** speed (engine vs
  stand shaft); do not mix them up.

## 3. Command host→DAQ
Unchanged: `C,<mode>,<sp>,<brake>,<run>[,<seq>]`. The 2nd channel is measurement only; it is not controlled by commands.

## 4. MQTT / WebSocket / API
- MQTT topics — unchanged (`stand/<id>/{telemetry,cmd,status,config}`).
- WebSocket: add `torque_engine`, `rpm_engine` to the telemetry JSON (numbers; absent → 0/null).
- `/api/v1`: any change to the JSON schema — schema version + tests (per the project ADRs (`docs/adr/`)).

## 5. Validation at the protocol/gateway boundary
- Ranges: `rpm_engine` 0…20000; `torque_engine` 0…1000 (N·m×10 → 0…100 N·m); out of range — reject/log.
- Synchronism: `torque_engine`/`rpm_engine` come from the same sample as the shaft values (one timestamp). This is a
  precondition for a correct loss map η(n,M).

## 6. Compatibility and migration
- Firmware without the sensor sends 2.1 (or 2.2 with zeros in the 2nd channel); a 2.2 host accepts both.
- Dashboard/intelligence: the 2nd-channel fields are optional; when absent, they do not build η/crankshaft comparison and
  work on the stand-shaft data (as before).

## 7. DoD (per `Software_requirements_EN.md` §1)
- The codec encodes/decodes 2.2; 2.1 frames are read; tests are green; fields are validated at the boundary; the ADR is filed.

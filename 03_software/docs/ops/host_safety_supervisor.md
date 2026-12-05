# Host-side supervisor and the safety trust boundary

## Who is responsible for what (trust boundary)

The stand has two layers of protection, and they are not equal:

| Layer | Where | Role | Authority |
|---|---|---|---|
| **RP2040 firmware** | Pico, real time | watchdog, e-stop, speed limits, brake polarity, thermal cutoff, fail-safe to OFF on heartbeat loss | **Authoritative.** This is the only layer trusted with real-time safety. |
| **Host-side supervisor** | `hostd` (Go), package `control` | a coarse second safety net: clamps operator commands and drops the stand to safe-off on a limit breach | **Auxiliary.** Works over the network/USB, with latency; it can only make a command safer, never widen a limit. |
| Dashboard / analytics | browser, Python | visualisation, recommendations, LLM debrief | Not in the safety loop at all. |

Key rule: **a failure or hang of `hostd` must not lead to an unsafe state** — that is the firmware's job (the watchdog fails to OFF if the host stops sending heartbeats). The supervisor is belt-and-suspenders, not a replacement for the firmware protection.

## What the supervisor does

Implemented in [supervisor.go](../../services/cmd/hostd/supervisor.go), it reuses the tested state machine [control.Controller](../../services/internal/control/controller.go). It is inserted between the API command sink and the transport (serial/MQTT/SIL) **and** subscribed to the telemetry stream:

- **Command path.** Every operator setpoint goes through `Controller.Step` → it is clamped to the allowed ranges and checked against the limits before it goes to the device.
- **Telemetry path.** On every telemetry frame the supervisor re-runs the controller against the latest operator intent. If speed/temperature breached a hard limit **between** setpoints, it autonomously sends safe-off and **latches** the fault: the stand stays in OFF until the operator sends an explicit stop. A breach cannot "self-unlatch" when the reading returns to normal.

The on-the-wire frame format does not change (5 fields, no sequence) — it is byte-for-byte what `hostd` sent before.

## Enabling (opt-in, off by default)

**By default the supervisor is not in the chain at all** — `hostd` behaves exactly as before. It is enabled only if at least one hard limit is set:

```bash
export ROTAX_SUPERVISOR_MAX_RPM=13500       # rpm, host-side cutoff (below the firmware one)
export ROTAX_SUPERVISOR_MAX_TEMP_C=240      # °C, thermal cutback threshold
export ROTAX_SUPERVISOR_TEMP_BRAKE_MAX=200  # (opt.) max brake during cutback, ‰; default 250
```

Without `MAX_RPM`/`MAX_TEMP_C`, `newSupervisorFromEnv` returns `nil` and `hostd` attaches the bare transport sink.

> **Important:** enable host limits only after checking them on HIL. The values must be **stricter** than the firmware ones (the host is coarser and slower), so that the firmware remains the first line. This is an additional barrier, not the only one.

## Check (SIL, no hardware)

```bash
export ROTAX_SUPERVISOR_MAX_RPM=4000 ROTAX_ALLOW_INMEMORY=true ROTAX_AUTH_DISABLED=true
go run ./services/cmd/hostd &
# spin the SIL above the limit with a throttle_direct setpoint and confirm in the log
# that the supervisor reported ENABLED and the speed does not exceed 4000 — the stand goes to OFF.
```

Unit tests of the path: [supervisor_test.go](../../services/cmd/hostd/supervisor_test.go) — pass-through in normal conditions, autonomous latched safe-off on overload from telemetry, latch reset on operator stop, off by default.

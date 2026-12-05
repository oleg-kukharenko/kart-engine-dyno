# ADR-XXXX. RPM control — in the Pico (host is the setpoint supervisor)

> Assign the actual number in `docs/adr/` (the next one in sequence).

**Status:** Accepted — 2026-06-23.
**Scope:** software, control loop and command protocol; software spec rev. 2.1, sections 3, 4, 6, 7.

## Context

In spec rev. 2.0 the outer RPM loop (PID) lived in the host (the `control` module), and the command carried
`throttle` (the PID output). With transport over WiFi/MQTT via a broker this would mean closing a fast
loop over the network: sensitivity to latency and jitter, head-of-line blocking on packet loss,
dependence of control on the link and the broker. This is undesirable for holding engine RPM.

## Decision

**The fast RPM loop (PID) moves into the Pico.** The host sets the setpoint, the Pico maintains it.

- **Pico:** local RPM PID (RPM setpoint → throttle → throttle actuator). The loop is closed on the
  controller and **does not depend on WiFi/broker**. The inner actuator positioning loop
  (H-bridge + DC motor + potentiometer) is there too.
- **Host:** supervisor — generates setpoints (target RPM, load profile, run), test scenarios
  (hold/sweep/steps); it does not run the fast loop.
- **Command protocol changed:** the `throttle` field → `{mode, sp}`, where `mode` ∈ {OFF, RPM_HOLD,
  THROTTLE_DIRECT}, `sp` is the RPM setpoint (RPM_HOLD) or throttle (THROTTLE_DIRECT, open-loop mode
  for warm-up/start/diagnostics). Telemetry is extended with `throttle_act` (actual throttle position)
  and an echo of `mode`.

## Consequences

- + The loop is independent of WiFi/MQTT/broker; local determinism and failsafe; the link is
  tolerant of latency, which removes transport risks from control.
- + Consistent with the stand's schematic (PID in the Pico).
- − Control logic lives in C on the Pico (harder to change than in Go); requires careful PID tuning
  and anti-windup on the controller.
- − The host loses the role of fast controller (remains a supervisor) — less "on the fly" flexibility, but
  a clear separation of responsibilities.
- Changes the protocol (field `throttle` → `mode`/`sp`, +`throttle_act`) and sections 3, 4, 6, 7 of spec rev. 2.1.

## Related

- ADR-0004 (MQTT transport).
- Software spec rev. 2.1, sections 3, 4.1, 4.2, 6, 7.1.

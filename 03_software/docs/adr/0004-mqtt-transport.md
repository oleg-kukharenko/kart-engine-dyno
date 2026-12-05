# ADR-XXXX. Device ↔ host transport: MQTT

> Assign the actual number in `docs/adr/` (the next one in sequence).

**Status:** Accepted — 2026-06-23.
**Scope:** software, Pico W ↔ host transport layer; software spec rev. 2.1, sections 4, 7, 10.

## Context

Telemetry must be sent stand → PC over WiFi and commands sent back. Requirements: fan-out to several
consumers (hostd for writing to TimescaleDB, Grafana, the dashboard), detection of link loss, simplicity on
the Pico side, ready-made libraries. In spec rev. 2.0 the transport was "plain TCP" — no pub/sub and no built-in
offline detection.

The fixed architecture contains the rule "the internal event bus is Postgres LISTEN/NOTIFY or
in-process, no NATS". This rule applies to the **internal** interface between services (Go ↔ Python), not to
the transport of the physical device.

## Decision

The **Pico W ↔ host transport is MQTT**; the broker is **Mosquitto**, deployed locally on the host box
(Pico ↔ box is a single WiFi hop, then loopback).

- Topics: `stand/<id>/telemetry` (QoS 0, 50 Hz), `stand/<id>/cmd` (QoS 0 continuous + QoS 1
  critical discrete), `stand/<id>/status` (LWT, retained), `stand/<id>/config` (retained).
- **Payload — the existing `C`/`D` contract** (fields unchanged); framing is simplified:
  an MQTT message is discrete, `\n` is not needed, CRC is dropped (TCP under MQTT ensures integrity),
  `seq` remains. On USB-serial (Nano standalone) CRC is kept.
- The internal Go ↔ Python interface **stays on Postgres** (unchanged). The browser dashboard goes through
  an MQTT → WebSocket bridge in `hostd` (the browser does not use MQTT directly).
- Nano (standalone) ↔ host — USB-serial with the same payload; Nano ↔ Pico (HIL) — physical signals.

## Consequences

- + Pub/sub fan-out without the stand knowing about consumers; **LWT** gives instant offline detection and
  entry into failsafe before the watchdog; ready-made libraries (Pico lwIP, Go paho, Python paho); retained config
  and status are immediately available to a reconnecting consumer.
- − An external component is added to deployment/containers — the Mosquitto broker (in CI/CD and compose).
- The rule "no NATS / internal bus on Postgres" is **not violated** — MQTT here is the device transport,
  a different layer; the internal service bus is unchanged.
- The indifference principle is preserved: the transport is swappable (MQTT for Pico, USB-serial for Nano),
  the contract content is the same.

## Related

- ADR-0005 (RPM control in the Pico) (moving control into the Pico is a consequence, among other things, of the requirement
  that the loop must not depend on the broker/WiFi).
- Software spec rev. 2.1, sections 4.3, 7.1, 10.

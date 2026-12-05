# Software technical specification for the kart dyno stand

**Project:** kart dyno stand · **Revision:** 2.1 · **Date:** 2026-06-23
**Status:** for implementation · **Software nodes:** Nano (emulator) · Pico W (real DAQ) · Server (host) · PC (cockpit)
**Changes in 2.1:** device↔host transport is MQTT (ADR); RPM control moved into the Pico, the host is a setpoint supervisor (ADR).

---

## 1. Purpose and principles

The stand records torque and power curves of kart engines (Rotax 125 MAX, KZ shifter, OK).
The software controls the stand (commands) and collects telemetry (data), stores it and analyses it offline.

**The main principle is source indifference.** For all software above the pin level it makes no difference
whether it is facing a software emulator (Nano) or the real stand is deployed. This is ensured by
two abstraction boundaries:

1. **Protocol contract** at the host ↔ DAQ boundary — a single set of command and
   data fields, identical for the emulator and the real stand; the transport underneath can be swapped.
2. **HAL** (hardware abstraction layer) in the Pico firmware — sensor and actuator drivers behind a
   single interface, so the control logic does not know whether it is real hardware or Nano signals.

Consequence: switching "emulator ⟷ real stand" changes only (a) what is physically connected to the
Pico pins and (b) the calibration constants (config). The source code of the host, cockpit, analytics and the
Pico firmware logic **do not change**.

**Architectural constraints (fixed; changes only via ADR):** monorepo, modular monolith
(not microservices); polyglot C/C++ (controllers) + Go (host) + Python (analytics) + HTML/JS (cockpit);
the internal Go ↔ Python boundary is a shared Postgres 16 + TimescaleDB + pgvector; the internal event bus is
Postgres LISTEN/NOTIFY or in-process. **Device ↔ host transport is MQTT** (this is a different layer;
the "no NATS" rule does not apply to it; see ADR-0004 (MQTT transport)). No custom boards, MicroPython,
multi-DBMS, live telemetry from a moving kart, or autonomous changes of production rules by an LLM.

---

## 2. Terms

- **DAQ** (data acquisition) — the node that talks to the host over the protocol contract. On the real stand and in HIL this is the Pico W; in the early standalone mode it is the Nano.
- **HIL** (hardware-in-the-loop) — the emulator bench: the real Pico firmware runs against the Nano, which emulates the sensor signals and the stand response.
- **Command** — control host → DAQ: RPM / throttle setpoint, load, run.
- **Data** (telemetry) — measurements DAQ → host: rpm, torque, power, temp, throttle_act.
- **Plant model** — the "engine + absorber" model in the Nano: command inputs → sensor signal outputs.
- **HAL** — the sensor/actuator driver layer in the Pico behind a single interface.
- **MQTT** — broker-based pub/sub transport; the broker is Mosquitto, running locally on the host box.
- **LWT** (last will and testament) — a message published by the broker when a client drops (offline detection).

---

## 3. System loop: commands and data

**RPM control is local in the Pico. The host sets the setpoint; the Pico holds it.**

```
Cockpit (PC) → host: supervisor (target rpm, load profile, run)
   → MQTT  stand/<id>/cmd  → Pico: RPM PID (LOCAL) → throttle
        → actuators → [ real stand | Nano emulator ] → sensors → Pico
   → MQTT  stand/<id>/telemetry  → host: ingestion → TimescaleDB → cockpit / analytics
```

- **Down (commands):** the cockpit sets the target rpm and profile → the host `control` module (supervisor)
  publishes the setpoint; the Pico runs an **internal RPM PID** and holds the target itself. `brake` sets the
  load; `run` is the engine state.
- **Up (data):** the Pico measures rpm/torque/temperature, computes power, reports the actual
  throttle position and publishes `D,...` 50 times/s. The host writes to TimescaleDB and serves the cockpit and analytics.

Split of the control loops:
- **Fast RPM loop (PID) — in the Pico.** Input: rpm setpoint + measured rpm; output:
  throttle to the throttle actuator. **Independent of WiFi/broker.**
- **Host — supervisor:** setpoints, load profiles, test scenarios (hold / sweep / steps),
  the run state machine. The host does not run the fast loop.

---

## 4. Protocol contract (common to the emulator and the real stand)

### 4.1. Commands host → DAQ: `C,<mode>,<sp>,<brake>,<run>` @ on change + heartbeat ~10 Hz

| Field | Format | Unit | Range | Meaning |
|---|---|---|---|---|
| mode | enum | — | 0/1/2 | 0 = OFF; 1 = RPM_HOLD (sp = target rpm, closed-loop PID in the Pico); 2 = THROTTLE_DIRECT (sp = throttle, open loop) |
| sp | integer | rpm or ‰ | per mode | setpoint: rpm (mode 1) or throttle 0…1000 (mode 2) |
| brake | integer ×10 | % | 0…1000 | load setpoint = retarder coil current (PWM) |
| run | enum | — | 0/1/2 | 0 = STOP (ignition off); 1 = IGNITION (on); 2 = START (starter pulse) |

THROTTLE_DIRECT mode is needed for warm-up, safe start and diagnostics (open-loop throttle).

### 4.2. Data DAQ → host: `D,<rpm>,<torque>,<power>,<temp>,<throttle_act>,<mode>` @ 50 Hz

| Field | Format | Unit | Range | Source |
|---|---|---|---|---|
| rpm | integer | rpm | 0…16000 | 60-2 trigger wheel + Hall sensor (edge capture) |
| torque | integer ×10 | N·m | −500…+4000 (×10) | load cell → HX711; M = F·L, L = 0.300 m |
| power | integer | W | 0…120000 | computed by the Pico: P = M · ω, ω = 2π·rpm/60 |
| temp | integer ×10 | °C | −400…10000 (×10) | type K thermocouple → MAX31855 |
| throttle_act | integer | ‰ | 0…1000 | actual throttle position (Pico PID output) |
| mode | enum | — | 0/1/2 | active mode (echo for the cockpit/log) |

### 4.3. MQTT transport, topics, QoS, framing

- **Broker:** Mosquitto locally on the host box — Pico↔box is one WiFi hop, then loopback.
- **Topics:**
  - `stand/<id>/telemetry` — **QoS 0**, 50 Hz (fresh snapshot; a loss self-heals with the next frame).
  - `stand/<id>/cmd` — setpoints: **QoS 0** for continuous ones (sp, brake) + publish on change and heartbeat ~10 Hz; **QoS 1** for discrete critical ones (run = START/STOP, mode change). The Pico is idempotent to duplicates.
  - `stand/<id>/status` — **LWT, retained:** online/offline. When the Pico drops, the broker itself publishes offline → the host immediately goes to failsafe and raises an alarm (without waiting for the watchdog).
  - `stand/<id>/config` — **retained:** calibrations, limits (a reconnecting consumer immediately gets the current values).
- **Payload is the same `C`/`D` contract** (fields 4.1/4.2). An MQTT message is discrete: no `\n` needed;
  CRC is dropped (TCP under MQTT keeps integrity), `seq` remains. On USB-serial the CRC is kept.
- **Nano (standalone) ↔ host:** USB-CDC serial, same payload (CRC + `\n`).
- **Nano ↔ Pico (HIL):** physical sensor/actuator signals, not MQTT.
- **Dashboard:** the browser does not use MQTT directly — `hostd` bridges MQTT → WebSocket.
- **Watchdog/failsafe:** no cmd heartbeat for > 100 ms OR LWT offline → DAQ goes to the safe state
  (mode = OFF, throttle = 0, brake = 0, run = STOP). The hardware E-STOP acts independently of the software.

---

## 5. Nano software — stand emulator (C/C++, Arduino)

Purpose: reproduce the stand in software so that the Pico (and/or the host) cannot tell it from the real one.

**Mode A — plant emulator (HIL, primary):**

- Reads commands from the Pico pins: throttle/setpoint (via actuator PWM → RC → ADC), brake (PWM → RC → ADC), run (digital). In HIL the Pico gives the Nano the result of its PID (throttle position); the Nano models the response.
- Runs the "engine + absorber" model: dω/dt = (M_engine(throttle, ω, run) − M_brake(brake, ω) − losses) / J; temperature is integrated from load and rpm.
- Emulates the sensor signals **byte-exactly per the protocols of the real chips**, so that the stock Pico drivers work unchanged:
  - rpm — a 60-2 pulse trigger wheel on a digital output (Timer1), frequency ∝ ω;
  - torque — the **HX711** protocol (2 wires: response to the clock, output of a 24-bit word);
  - temperature — **MAX31855** as an **SPI slave** (output of a 32-bit word).

**Mode B — standalone DAQ emulator (early host development):**

- Speaks the `C`/`D` contract directly to the host over USB-CDC, generating telemetry from the same plant model; it handles the rpm setpoint itself (mini-PID), repeating the Pico behaviour.
- Lets the host/cockpit be brought to readiness before the Pico firmware.

**Requirements:** deterministic protocol emulation with the SPI/HX711 clock driven by the Pico;
A/B switching by a build/configuration parameter; model and calibration in the config, not in code.

---

## 6. Pico W software — real DAQ + controller (C/C++, Pico SDK)

**HAL (the key to indifference):** sensors and actuators are behind a single interface
(`rpm_read()`, `torque_read()`, `temp_read()`, `throttle_set()`, `brake_set()`, `run_set()`).
The driver implementation is the same for the real stand and HIL — the same protocols are on the wire.

**Control (key in 2.1):**

- **RPM PID — local in the Pico.** Input: rpm setpoint (mode RPM_HOLD) + measured rpm; output: throttle. The loop is closed on the Pico itself and **does not depend on WiFi/broker**.
- Inner positioning loop of the throttle actuator by throttle (real stand: H-bridge + DC motor + feedback potentiometer; HIL: handed to the Nano).
- Mode THROTTLE_DIRECT — open-loop throttle (warm-up/start/diagnostics).
- Retarder coil current by brake (PWM → opto → MOSFET).
- Ignition/starter control by run.

**Data acquisition (up):**

- rpm — continuous edge capture (PIO/timer) → rpm;
- torque — HX711 read (up to 80 samples/s) → N·m via calibration (M = F·L);
- temperature — MAX31855 read (SPI), °C;
- power — P = M·ω; throttle_act — current throttle position;
- publish `D,...` 50 times/s to `stand/<id>/telemetry`.

**Communication and safety:** MQTT client (lwIP) — subscribes to `cmd`/`config`, publishes `telemetry`/`status` (LWT);
watchdog failsafe (see 4.3); hardware E-STOP handling; opto-isolation of logic and power sections.
**Torque bandwidth limit:** HX711 ≤ 80 samples/s — sufficient for torque/rpm curves on standard sweeps.

---

## 7. Server software — host runtime and backend

### 7.1. `hostd` (Go, single binary; modules gateway, control, api, ingestion, store, domain, protocol)

- **gateway/protocol:** MQTT client (paho) to the local Mosquitto + USB-serial for Nano standalone; parsing/building of the `C`/`D` contract; MQTT ↔ WebSocket bridge for the cockpit. **The source is transparent:** one code path serves Nano standalone, Pico in HIL and Pico on the real stand.
- **control (supervisor):** setpoint generation — target rpm, brake load profiles, test scenarios (hold/sweep/steps), the run state machine. **The host does NOT run the fast RPM loop** — it is in the Pico.
- **ingestion → store:** telemetry written to Postgres 16 + TimescaleDB (hypertable, 50 Hz); migrations via golang-migrate.
- **api:** REST (config, test start/stop, profiles) + WebSocket (live telemetry to the cockpit); serves the cockpit static files.
- **domain:** calibrations, units, engine profiles, limits.

### 7.2. Analytics (Python, intelligence) — offline, human-in-the-loop

- `features`, `models` (scikit-learn/LightGBM), rules engine, LLM assistant (RAG, outside the production path). The boundary with Go is only through Postgres (TimescaleDB + pgvector). No deep learning; the LLM does not change production rules autonomously.

### 7.3. Storage and observability

- Postgres 16 + TimescaleDB + pgvector; Grafana (can subscribe to the same MQTT topic or read the DB); containerisation of **Mosquitto** + hostd + intelligence + Postgres + Grafana; local CI/CD.

---

## 8. PC software — operator cockpit (HTML/JS, served by `api`)

- **Commands (down):** target rpm, brake load profile, run (stop/ignition/start), mode selection (RPM_HOLD / THROTTLE_DIRECT), launching scenarios (hold/sweep/steps), E-STOP button (duplicates the hardware one).
- **Data (up):** live plots of rpm/torque/power/temp/throttle_act (WebSocket, 50 Hz), torque/power vs rpm curves, online/offline indicator (from status/LWT), limits and alarms.
- **Indifference:** the cockpit works only with the host API and does not know whether it is the emulator or the real stand.

---

## 9. Deployment modes and switching

| Mode | DAQ (contract) | Transport | What is below the DAQ | Purpose |
|---|---|---|---|---|
| Standalone emulator | Nano | USB-serial | plant model in the Nano | early host/cockpit development |
| HIL | Pico | MQTT (WiFi) | Nano emulates sensors/actuators | firmware + loop verification "as on the stand" |
| Real stand | Pico | MQTT (WiFi) | real sensors/actuators | real tests and calibration |

**Indifference criterion:** moving from HIL → real stand requires only rewiring the Pico pins
and changing the calibration profile (config). Changes to the host/cockpit/analytics source code — zero;
changes to the Pico firmware logic — zero. Standalone → Pico is transparent to the host (one contract).

---

## 10. Safety and fault tolerance

- Hardware E-STOP in the power circuit — independent of the software; cuts coil/ignition power.
- **MQTT LWT:** Pico drop → the broker publishes offline → the host immediately goes to failsafe + alarm.
- Watchdog on both ends (4.3); safe state: mode OFF, throttle 0, brake 0, run STOP.
- **The RPM loop is local** — on loss of WiFi/broker the Pico keeps holding rpm until the cmd watchdog trips, then resets safely.
- Opto-isolation of logic and power sections; separate power ground (real stand).
- Limit monitoring (rpm, torque, temperature, current) in the Pico and the host → automatic throttle/load cutback and alarm.
- Critical transitions (run, mode change, E-STOP) — QoS 1 (acknowledged delivery).

---

## 11. Non-functional requirements

- **Telemetry rate:** 50 Hz, period jitter ≤ 2 ms on the DAQ side.
- **The RPM loop is local in the Pico:** independent of WiFi/broker; network jitter does not affect control.
- **Host → Pico setpoint:** not latency-sensitive (the operator/scenario changes the target slowly).
- **Integrity:** `seq` on every message; on serial additionally a CRC; duplicates are rejected.
- **Pico determinism:** PID and acquisition run in a fixed loop; no dynamic allocation in the production path.
- **Logging:** telemetry is written without loss at 50 Hz; command and alarm logs as a separate stream.
- **No live telemetry from a moving kart** (stand only).

---

## 12. Development discipline

- Monorepo, modular monolith; a single `contracts/` (source of truth for the protocol, shared by the Nano and the Pico).
- Trunk-based model, Conventional Commits, PR review.
- Local CI/CD: lint → build → test → migrate-check → containers (including Mosquitto).
- Significant decisions — ADRs in `docs/adr/` (incl. ADR-0004 (MQTT transport), ADR-0005 (RPM control in the Pico)).
- Implementation order: emulator (Nano) → host (Go) → cockpit → control loop (now
  in the Pico) → move to the real Pico W → AI/ML blocks (Python). Do not skip stages without a green local CI/CD.

---

## 13. Acceptance criteria (DoD)

- **Contract:** one `contracts/`; `C`/`D` messages with `seq`; codec and watchdog autotests green.
- **Transport:** MQTT (Mosquitto locally); telemetry QoS 0, critical commands QoS 1; status — LWT+retained; config — retained. Mosquitto in the local CI/CD and containers.
- **Nano:** plant model is stable; HX711/MAX31855/trigger-wheel emulation passes through the stock Pico drivers without changes; modes A/B are switched by config.
- **Pico:** HAL; **the RPM PID holds the setpoint locally**; on loss of WiFi/broker the loop keeps working, on loss of the cmd heartbeat — failsafe; LWT publishes offline; the firmware for HIL and the real stand is identical (the only difference is the config calibration).
- **Host:** the supervisor sends setpoints, bridges MQTT ↔ WebSocket, writes telemetry to TimescaleDB at 50 Hz without loss; **contains no fast RPM loop**; the gateway is transparent to the source.
- **Cockpit:** sets commands and shows data (incl. throttle_act and online/offline); no "emulator/real" branching.
- **Indifference (acceptance test):** the same host binary and the same Pico firmware
  run the scenario both on HIL and on the real stand; the only difference is rewiring and calibration.

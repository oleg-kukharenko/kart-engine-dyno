# Upper application layer on the VPS

This document describes the functional dyno dashboard on top of the virtual/HIL/production stand. It is a guide for implementing the upper-level UI, API, database and analytics.

## Goal

Build a working VPS application through which you can:

- see the live state of the stand and devices;
- start, record and finish runs;
- store the history of sessions, karts, engines, setups and conditions;
- compare power/torque curves;
- export data;
- import logs from an external data logger;
- get analytical conclusions and recommendations;
- administer access and settings without shell access.

The physical HIL does not block this layer: development happens on SIL/mock, then is verified on HIL and the production stand.

## Scope

In scope:

- `hostd` HTTP API and WebSocket;
- static dashboard in `dashboard/`;
- Postgres/TimescaleDB schema and store;
- Grafana as an engineering add-on;
- Python: reference physics (`intelligence/`) + cockpit AI/storage (`rotax_api.py`);
- VPS deploy via Docker Compose and a reverse proxy.

Out of scope:

- a separate SPA/frontend service without a new ADR;
- direct browser access to Postgres/MQTT;
- safety control through the UI alone;
- live telemetry from a moving kart.

## User roles

`viewer`:

- views the live dashboard, history and run comparison;
- downloads exports.

`operator`:

- controls run recording;
- sends permitted commands to the stand;
- marks events and adds notes.

`engineer`:

- edits test profiles;
- maintains calibrations;
- configures stand limits and metadata.

`admin`:

- manages users, roles and system settings;
- views the audit log.

## Core entities

- `stands`: stands and their configuration.
- `devices`: Pico/Nano/MQTT/client status.
- `sessions`: a working day or a series of tests.
- `runs`: an individual run.
- `telemetry_samples`: rpm, torque, power, temp, throttle_act, brake, mode, timestamps.
- `test_profiles`: sweep, hold-rpm, step load, manual.
- `calibrations`: load cell, rpm, temp, brake/current, throttle.
- `karts`, `engines`, `drivers`: link a run to equipment and a person.
- `conditions`: air temperature, pressure, humidity, track/indoor.
- `run_events`: operator marks, faults, E-stop, warnings.
- `attachments`: CSV/PDF/images/log files.
- `logger_imports`: AiM/Mychron/CSV import.
- `recommendations`: results from rules/models/assistant.
- `audit_log`: who changed what.

## Main screens

### 1. Live Cockpit

- live rpm/torque/power/temp/throttle/brake/mode;
- chart of the last few seconds;
- WebSocket/API/MQTT/Pico/Nano status;
- run recording buttons;
- E-stop UI command with an explicit state;
- display of the active profile and limits.

DoD:

- works on SIL without hardware;
- when the WS drops, shows offline and reconnects;
- an active run writes samples;
- dangerous commands require confirmation or are unavailable without the role.

### 2. Run Journal

- list of sessions and runs;
- filters by date, engine, kart, driver, mode, tags;
- quick actions: open, compare, export, delete/archive;
- display of key metrics: max power, max torque, rpm at max power, temp max, duration.

DoD:

- the list is built from Postgres;
- filters work server-side;
- CSV export is available for every run.

### 3. Run Detail

- power/torque vs rpm curve;
- per-channel time charts;
- events table;
- operator notes;
- setup metadata;
- links to exports/imports/recommendations.

DoD:

- a run opens at a stable URL;
- charts are built from the API without manual files;
- changes to notes and tags are written to the database.

### 4. Compare

- select 2-6 runs;
- overlay of power/torque curves;
- normalization by rpm bins;
- delta view relative to a baseline;
- export of the comparison.

DoD:

- comparison works on recorded SIL runs;
- the API returns prepared points;
- the UI keeps the selected set in the URL.

### 5. Sessions / Setup

- session card;
- driver, kart, engine, jets, gear ratio, tyres, conditions;
- list of runs within the session;
- linking imports/logger data.

DoD:

- a session can be created and runs linked to it;
- required fields are validated in the API.

### 6. Calibration

- load cell tare/span;
- rpm input check;
- temp sensor check;
- brake/current/throttle calibration;
- calibration history and the active version.

DoD:

- calibration is versioned;
- the active calibration is visible in run metadata;
- dangerous changes are available only to `engineer/admin`.

### 7. Devices / MQTT

- status of Mosquitto, Pico, Nano/HIL, hostd;
- last seen, firmware version, contract version;
- LWT/offline/faults;
- heartbeat and latency.

DoD:

- device state arrives via the host API;
- offline is visible in the UI and written to events.

### 8. Imports

- upload of CSV/AiM/Mychron files;
- data quality check;
- linking to a session/run;
- processing status.

DoD:

- the file is stored as an attachment;
- the parser writes a result or a clear error;
- Python tests cover the samples.

### 9. Analytics

- session summary;
- best run / consistency / drift;
- rules engine recommendations;
- LLM debrief only as an explanation, without autonomous changes to the rules.

DoD:

- recommendations are read from Postgres;
- the rules/model version is visible in the UI;
- every suggestion has an explanation and a link to the source data.

### 10. Admin

- users/roles;
- app settings;
- retention/export;
- audit log;
- backup status.

DoD:

- the admin screen is unavailable without authorization;
- changes are written to the audit log.

## API surface

All new upper-layer endpoints live under `/api/v1`.

Minimum groups:

- `GET /api/v1/health`
- `GET /api/v1/status`
- `GET /api/v1/runs`
- `POST /api/v1/runs`
- `GET /api/v1/runs/{id}`
- `POST /api/v1/runs/{id}/finish`
- `GET /api/v1/runs/{id}/samples`
- `GET /api/v1/runs/{id}/export.csv`
- `GET /api/v1/runs/compare?ids=...`
- `GET/POST /api/v1/sessions`
- `GET/POST /api/v1/calibrations`
- `GET/POST /api/v1/test-profiles`
- `GET/POST /api/v1/imports`
- `GET /api/v1/recommendations`
- `GET /api/v1/audit-log`

The legacy endpoints `/runs/*`, `/telemetry`, `/setpoint`, `/ws` may be kept for now, but the new UI should gradually move to `/api/v1`.

## VPS deploy

Default local ports:

- Postgres: `15432`;
- Grafana: `13000`;
- hostd: `18080`.

External exposure:

- HTTPS via a reverse proxy;
- auth before requests reach `hostd`;
- a separate compose project name `rotax-kz-ok`;
- separate volumes;
- no exposure of Postgres/MQTT/Grafana to the internet.

Smoke check after deploy:

```bash
curl -fsS http://127.0.0.1:18080/healthz
curl -fsS http://127.0.0.1:18080/api/v1/health
docker compose -f deploy/docker-compose.yml ps
docker compose -f deploy/docker-compose.yml logs --tail=100 hostd
```

## Implementation stages

1. Contracts and API v1 skeleton.
2. Persistent TimescaleDB store.
3. Sessions/runs metadata.
4. Live cockpit v2.
5. Run journal + run detail.
6. Compare curves.
7. Calibration + device status.
8. Auth + roles + audit log.
9. Imports.
10. Analytics/recommendations.
11. VPS hardening: reverse proxy, backup, monitoring.

Each stage is closed only after `make -C deploy test`, `make -C deploy lint`, `make -C deploy compose-config` and a manual smoke test via SIL/mock.

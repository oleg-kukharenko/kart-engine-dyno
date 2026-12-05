# ADR-0007: The server application stays part of the Go host

Date: 2026-06-23

## Status

Accepted.

## Context

The project needs a full-featured upper layer on the server: operator dashboard, run log, curve comparison, export, analytics, settings, device status and administration. The following are already fixed:

- `hostd` as a modular Go monolith for realtime/API/WebSocket;
- Postgres/TimescaleDB as the shared store;
- Python intelligence as a separate offline runtime;
- a ban on splitting into microservices without necessity;
- the need not to interfere with other services on the same server.

## Decision

The server application is developed inside the current `hostd`:

- Go `services/internal/api` serves the HTTP API, WebSocket and the static dashboard;
- the browser talks only to `hostd`, with no direct access to Postgres/MQTT/devices;
- the dashboard stays vanilla HTML/CSS/JS in the first stage, without a frontend build pipeline;
- Postgres/TimescaleDB is the source of truth for runs, metadata, events and analytics;
- Python intelligence reads/writes via Postgres, with no direct calls from the UI;
- publication on the server goes through a reverse proxy and HTTPS;
- the default local ROTAX ports do not occupy the server's common ports: DB `15432`, Grafana `13000`, hostd `18080`.

## Consequences

Pros:

- a single `hostd` binary is easier to deploy and update;
- fewer points of failure and less infrastructure on the server;
- API, WebSocket and UI are versioned together;
- easier to verify the whole workflow in SIL/HIL without a physical stand.

Cons:

- the dashboard must stay disciplined in size and complexity;
- if a heavy frontend appears, a separate ADR will be needed for moving to a bundler or SPA;
- authorization and roles must be implemented carefully because the API and UI live side by side.

## Constraints

- Do not introduce a separate frontend/backend service without a new ADR.
- Do not expose Postgres, MQTT and Grafana directly to the internet.
- Do not occupy the standard ports `5432`, `3000`, `8080` without an explicit decision for the server.
- Do not publish the dashboard without authorization.
- UI safety commands do not replace the hardware E-stop.

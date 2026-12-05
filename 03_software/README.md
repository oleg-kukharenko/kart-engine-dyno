# 03_software — the stand's software

Dyno stand + AI/ML analytics. Rules and architecture are ADRs in `docs/adr/`; status is in `../STATUS.md`.
Languages follow the task: **firmware — C/C++**, **services — Go**, **analytics — Python**, **cockpit/server application — HTML/JS**.

This directory is the project's current working software root. Run the commands below from here:

```bash
cd 03_software
```

```
firmware/     C/C++  — pico-daq (Pico W) · nano-emulator (Arduino)
services/     Go     — host runtime hostd (modular monolith)
intelligence/ Python — features, models, rules, assistant
dashboard/    HTML/JS — cockpit (served by services/api)
db/           SQL    — schema + golang-migrate migrations (Postgres 16 + TimescaleDB + pgvector)
contracts/    shared telemetry/command protocol (Nano and Pico W)
deploy/       docker-compose, Makefile (local CI/CD), Grafana
docs/         ADRs + design documents
```

## Quick start

Minimal environment check:

```bash
go version
python3 --version
docker compose version
arduino-cli version
migrate -version
golangci-lint version
ruff --version
black --version
clang-format --version
```

Verified on the development machine:

| Tool | Status |
|---|---|
| Go | installed: `go1.26.3 linux/amd64`; `services/go.mod` requires Go ≥ 1.24 |
| Python | installed: `Python 3.12.3` |
| Docker Compose | installed: `2.40.3` |
| arduino-cli | installed: `1.5.1` |
| Arduino AVR core | installed: `arduino:avr 1.8.8` |
| Pico SDK | installed: `~/.local/share/pico-sdk` (variable `PICO_SDK_PATH`) |
| ARM GCC | installed: `arm-none-eabi-gcc 13.2.1` |
| OpenOCD | installed: `0.12.0` |
| gdb-multiarch | installed: `15.1` |
| golang-migrate (`migrate`) | installed in `~/go/bin` |
| golangci-lint | installed in `~/go/bin`, version `2.6.2` |
| ruff | installed in `intelligence/.venv`, version `0.15.18` |
| black | installed, project venv version `26.5.1` |
| clang-format | installed: `18.1.3` |

The full local CI/CD from `deploy/Makefile` has been verified green.

## Top application layer on the server

The target dashboard is described in `docs/VPS_dashboard_application.md`.

Architecture decision: `docs/adr/0007-vps-dashboard-application.md`.

Key rules:

- the application stays part of Go `hostd`: HTTP API, WebSocket and static dashboard;
- the browser works only through `hostd`, with no direct access to Postgres/MQTT;
- on the server, publishing goes through a reverse proxy + HTTPS + auth;
- ROTAX must not interfere with neighbouring projects on the server.

Default local ROTAX ports:

| Service | Port |
|---|---:|
| Postgres/TimescaleDB | `15432` |
| Grafana | `13000` |
| hostd/dashboard | `18080` |

Running the dashboard locally without hardware:

```bash
cd services
HTTP_ADDR=:18080 go run ./cmd/hostd
```

Open: `http://127.0.0.1:18080`.

## Main commands

Check the Docker Compose configuration:

```bash
docker compose -f deploy/docker-compose.yml config
```

Start Postgres and Grafana:

```bash
docker compose -f deploy/docker-compose.yml up -d db grafana
```

Run the Go checks:

```bash
cd services
go test ./...
go build ./...
```

Install the Python package for development after creating a virtualenv:

```bash
python3 -m venv intelligence/.venv
. intelligence/.venv/bin/activate
python -m pip install -e intelligence
```

Check the Makefile targets after installing all the tools:

```bash
make -C deploy lint build test migrate-check containers
```

Minimum set before finishing any top-layer task:

```bash
make -C deploy test
make -C deploy lint
make -C deploy compose-config
```

Build the firmware separately:

```bash
make -C deploy build-nano
make -C deploy build-pico
```

The Pico build uses `PICO_SDK_PATH` (default `~/.local/share/pico-sdk`) and `PICO_BOARD=pico_w`. The resulting firmware file appears at `firmware/pico-daq/build/pico_daq.uf2`.

## Current state of the structure

The actual software skeleton already exists:

- `services/` — Go module `github.com/oleg-kukharenko/kart-engine-dyno/services`, so far the `hostd` skeleton and internal packages.
- `firmware/nano-emulator/` — Arduino emulator of the stand.
- `firmware/pico-daq/` — Pico SDK skeleton.
- `dashboard/` — HTML mock-up of the cockpit.
- `db/` — SQL schema and the first migration.
- `contracts/` — basic command and telemetry protocol.
- `deploy/` — Docker Compose and Makefile.
- `docs/adr/` — recorded ADRs.

There is no second active implementation of `services/`, `firmware/`, `dashboard/`, `db/`, `contracts/` or `deploy/` at the repository root; the working code lives here.

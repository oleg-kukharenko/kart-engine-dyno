# Deployment guide

How to deploy the kart engine dynamometer software stack on a server, and
how to flash the stand controllers. All software commands are run from the
`03_software/` directory unless noted otherwise.

The stack is four services plus a one-shot migration job, orchestrated with Docker Compose:

| Service        | Image                          | Purpose                                   | Default host port |
|----------------|--------------------------------|-------------------------------------------|-------------------|
| `db`           | `timescale/timescaledb-ha:pg16`| PostgreSQL + TimescaleDB (runs, telemetry)| `127.0.0.1:15432` |
| `mqtt`         | `eclipse-mosquitto:2.0`        | Telemetry/command broker (Wi-Fi stands)   | `127.0.0.1:11883` |
| `grafana`      | `grafana/grafana:11.1.0`       | Ops dashboards                            | `127.0.0.1:13000` |
| `hostd`        | built locally (Go)             | Ingestion, control, REST API v1 + WS, RBAC, analytics| `127.0.0.1:18080` |

`hostd` serves both the API and the web `dashboard/`. A one-shot `migrate` service
applies the schema automatically before `hostd` starts (Section 4).

---

## 0. Tester's laptop — single node in the box/garage (recommended for field use)

The whole stack runs on the technician's laptop, on `localhost`, with **no
external infrastructure** — no server, no internet after setup. The Pico W joins
a Wi-Fi hotspot on the laptop and talks to the local MQTT broker directly.

**One-time setup** (needs internet once, to pull the images and build):

```bash
cd 03_software
cp deploy/.env.example deploy/.env    # then edit deploy/.env (Section 2)
./deploy/mqtt_passwd.sh               # broker password file from deploy/.env
make -C deploy containers             # build the hostd image
```

**Bring the stack up** — one command:

```bash
docker compose -f deploy/docker-compose.yml up -d
```

That starts the database, broker, migrations (applied automatically) and the
services. Compose is **fail-fast**: if a required secret is missing from
`deploy/.env` it refuses to start with a clear message instead of coming up
half-configured. Open the dashboard at `http://127.0.0.1:18080/` and sign in with
a `ROTAX_AUTH_USERS` account.

**Wi-Fi link to the stand (Pico W ↔ laptop):**

1. Turn on a Wi-Fi hotspot on the laptop (any OS; give it an SSID + WPA2 password).
2. Flash the Pico W with the Wi-Fi/MQTT firmware pointed at that hotspot's SSID,
   the laptop's hotspot IP as the MQTT host, and the broker credentials
   (`ROTAX_MQTT_USER` / `ROTAX_MQTT_PASS` from `deploy/.env`). See Section 8 and
   `firmware/pico-daq/build_mqtt.sh`.
3. Power the Pico W: it joins the hotspot and publishes `stand/<id>/telemetry` to
   the laptop's broker; `hostd` ingests it and the dashboard goes live.

Everything runs offline on the laptop — suitable for a box or garage with no
network. Shut down with `docker compose -f deploy/docker-compose.yml down`
(the database volume persists between sessions).

The sections below cover a server / multi-stand deployment and the details behind
each step.

---

## 1. Prerequisites

On a fresh Linux server (Ubuntu 22.04+ or similar):

```bash
# Docker Engine + Compose plugin
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker "$USER"      # re-login afterwards

# For running database migrations (Go toolchain + golang-migrate)
sudo apt-get install -y golang git
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.17.1
export PATH="$PATH:$(go env GOPATH)/bin"
```

Unpack the project archive and enter it:

```bash
unzip ROTAX_KZ_OK_engine-dyno_*.zip && cd ROTAX_KZ_OK/03_software
```

---

## 2. Configuration — `deploy/.env`

Create `deploy/.env`. It holds all secrets and is never committed. Minimum:

```ini
# Database
POSTGRES_PASSWORD=<strong-password>
POSTGRES_USER=postgres
POSTGRES_DB=postgres
DATABASE_URL=postgres://postgres:<strong-password>@db:5432/postgres?sslmode=disable
INTELLIGENCE_DATABASE_URL=postgres://postgres:<strong-password>@db:5432/postgres?sslmode=disable

# MQTT broker (only needed for Wi-Fi stands; USB-serial stands can skip it)
ROTAX_MQTT_USER=rotax
ROTAX_MQTT_PASS=<strong-password>

# Grafana
GRAFANA_ADMIN_PASSWORD=<strong-password>

# hostd authentication (RBAC). user:password:role, comma-separated.
# Roles: viewer < operator < engineer < admin. Generate bcrypt hashes (see below).
ROTAX_AUTH_USERS=admin:<bcrypt-hash>:admin,tech:<bcrypt-hash>:operator
ROTAX_AUTH_REALM=ROTAX_KZ_OK

# Optional plain-language run debrief (product analytics feature). Leave empty to disable.
ROTAX_LLM_MODEL=claude-haiku-4-5
ANTHROPIC_API_KEY=
```

Generate bcrypt password hashes (do not store plaintext passwords):

```bash
cd services && go run ./cmd/hostd hash-password    # reads the password from stdin
```

Put the printed `$2a$...` hash into `ROTAX_AUTH_USERS`. To require hashed
passwords and refuse plaintext, also set `ROTAX_AUTH_REQUIRE_HASHED=true`.

---

## 3. Bring up infrastructure

```bash
docker compose -f deploy/docker-compose.yml config      # validate
docker compose -f deploy/docker-compose.yml up -d db mqtt grafana
```

Postgres → `127.0.0.1:15432`, Mosquitto → `127.0.0.1:11883`, Grafana →
`http://127.0.0.1:13000`. Override a busy port with `POSTGRES_PORT` /
`MQTT_PORT` / `GRAFANA_PORT`.

---

## 4. Database migrations

Migrations are applied **automatically**: the compose stack has a one-shot
`migrate` service that runs `db/migrations/*.up.sql` in order before `hostd`
starts (`hostd` waits for it to finish). It is idempotent — a re-`up` is a no-op.
So `docker compose up` brings the schema up on its own; there is no manual step.

To run them by hand anyway (e.g. against an external database, or in CI) the
migrations are reversible (`migrate ... down`):

```bash
migrate -path db/migrations \
        -database "postgres://postgres:<strong-password>@127.0.0.1:15432/postgres?sslmode=disable" \
        up
```

---

## 5. Build and run the services

```bash
make -C deploy containers            # builds karting-dyno/hostd:dev
docker compose -f deploy/docker-compose.yml up -d hostd
```

`hostd` now serves the API and dashboard on `127.0.0.1:18080` (override with
`HOSTD_PORT`). With `ROTAX_SIL=1` in `deploy/.env` it runs the built-in simulator
instead of waiting for a stand. Inside the containers `DATABASE_URL` points at the `db` service
and `ROTAX_MQTT_URL` defaults to `tcp://mqtt:1883`.

Connect a stand to `hostd` one of two ways:

- **USB-serial** (single stand on the host): set `ROTAX_SERIAL_PORT=/dev/ttyACM0`
  (and pass the device into the container), no broker needed.
- **Wi-Fi / MQTT** (one or more stands): set `ROTAX_MQTT_URL`, `ROTAX_MQTT_USER`,
  `ROTAX_MQTT_PASS`; each stand publishes `stand/<id>/telemetry` and subscribes
  `stand/<id>/cmd`.

For bench work without a real engine, use the HIL emulator (Section 8).

---

## 6. Production hardening (public dashboard)

Do **not** expose `hostd` directly. Terminate TLS on a reverse proxy (Apache /
Nginx / Caddy) on the same host and forward to `hostd` over loopback. Two auth options:

- **Built-in Basic Auth + RBAC** — `ROTAX_AUTH_USERS` as above.
- **Forward-auth** — proxy authenticates and sets `X-Forwarded-User` /
  `X-Forwarded-Roles`; enable with `ROTAX_TRUST_FORWARD_AUTH=true`. Only requests
  from a trusted proxy IP are believed — set `ROTAX_TRUSTED_PROXIES` (defaults to
  loopback) and, to bind trust to the proxy specifically, a shared secret
  `ROTAX_FORWARD_AUTH_TOKEN` sent as `X-Forwarded-Auth-Token`.

Reverse-proxy notes: `03_software/docs/ops/auth_reverse_proxy.md`.
Database backup/restore checklist: `03_software/docs/ops/postgres_backup_restore.md`.

---

## 7. Verify

```bash
bash deploy/smoke.sh                 # end-to-end smoke check
curl -fsS http://127.0.0.1:18080/healthz
```

Open the dashboard at the proxied URL (or `http://127.0.0.1:18080/` behind the
proxy) and sign in with a `ROTAX_AUTH_USERS` account.

---

## 8. Firmware

**Pico DAQ node (RP2040, C / Pico SDK)** — `03_software/firmware/pico-daq/`:

```bash
export PICO_SDK_PATH=/path/to/pico-sdk
cmake -S firmware/pico-daq -B firmware/pico-daq/build -DPICO_DAQ_NO_MQTT=1   # USB-serial build
cmake --build firmware/pico-daq/build -j
```

Flash: enter BOOTSEL (hold the button while plugging USB, or briefly open the
serial port at 1200 baud) and copy `build/pico_daq.uf2` onto the `RPI-RP2` drive.
For the Wi-Fi/MQTT build, drop `-DPICO_DAQ_NO_MQTT=1` and provide
`include/wifi_config.h` (generated from a `.env` by `firmware/pico-daq/build_mqtt.sh`).

**Nano HIL emulator (bench testing without an engine)** —
`03_software/firmware/nano-emulator/`: build and flash with `arduino-cli`
(`arduino:avr` core). It drives the Pico's sensor pins so the whole
stand→host→dashboard chain can be exercised on the desk.

---

## 9. Day-2

- **Backups:** `03_software/docs/ops/postgres_backup_restore.md`.
- **Ops dashboards:** Grafana at the `grafana` port, provisioned from
  `deploy/grafana/`.
- **Calibration:** once the physical stand is built, follow
  `03_software/docs/HW_SW_emulator/Stand_calibration.md` to measure the real
  constants (load-cell gain, PID, inertia, torque-sensor η map) and store them.

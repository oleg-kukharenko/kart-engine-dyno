# VPS hardening checklist

ROTAX must run as an isolated deployment and must not interfere with other projects on the same VPS.

## Isolation

- Compose project name: `rotax-kz-ok`.
- Default external ports:
  - `HOSTD_PORT=18080`
  - `POSTGRES_PORT=15432`
  - `MQTT_PORT=11883`
  - `GRAFANA_PORT=13000`
- Volumes are scoped by compose project: `rotax-kz-ok_dbdata`, `rotax-kz-ok_mqttdata`.
- Do not bind ROTAX directly to 80/443. Use the shared reverse proxy and route by hostname/path.

## Required env on VPS

```bash
export POSTGRES_PASSWORD='CHANGE_ME_DB'
export ROTAX_AUTH_USERS='admin:CHANGE_ME_ADMIN:admin,engineer:CHANGE_ME_ENG:engineer,operator:CHANGE_ME_OP:operator,viewer:CHANGE_ME_VIEW:viewer'
export ROTAX_AUTH_REALM='ROTAX_KZ_OK'
export ROTAX_MQTT_USER='rotax'
export ROTAX_MQTT_PASS='CHANGE_ME_MQTT'
export HOSTD_PORT=18080
export POSTGRES_PORT=15432
export MQTT_PORT=11883
export GRAFANA_PORT=13000
```

Keep secrets outside git, preferably in a systemd environment file, compose `.env` with restricted permissions, or the VPS secret manager.

## Healthchecks and restart

Compose healthchecks are enabled for:

- `db`: `pg_isready`
- `mqtt`: broker `$SYS` subscription
- `hostd`: `/hostd healthcheck`
- `intelligence`: Python import smoke

Services use `restart: unless-stopped`. Logs use the Docker `json-file` driver with `10m × 5` rotation.

## Deploy smoke

From `03_software`:

```bash
docker compose -f deploy/docker-compose.yml config >/dev/null
docker compose -f deploy/docker-compose.yml up -d mqtt db hostd
docker compose -f deploy/docker-compose.yml ps
ROTAX_BASE_URL=http://127.0.0.1:${HOSTD_PORT:-18080} \
  ROTAX_SMOKE_USER=admin \
  ROTAX_SMOKE_PASS=CHANGE_ME_ADMIN \
  make -C deploy deploy-smoke
docker compose -f deploy/docker-compose.yml logs --tail=80 hostd db mqtt
```

Against the real reverse proxy, use the public HTTPS URL or mounted path:

```bash
ROTAX_BASE_URL=https://rotax.example.com \
  ROTAX_SMOKE_USER=admin \
  ROTAX_SMOKE_PASS=CHANGE_ME_ADMIN \
  make -C deploy deploy-smoke
```

The smoke checks public health, mandatory dashboard auth, authenticated dashboard load, API status, admin audit-log access and WebSocket upgrade. For local development without auth only, set `ROTAX_SMOKE_REQUIRE_AUTH=0`.

## Backup and retention

Use `docs/ops/postgres_backup_restore.md`.

Minimum policy:

- Keep the last 7 daily DB backups.
- Take a manual backup before migrations, firmware/HIL changes, and real dyno sessions.
- Keep at least one recent copy outside the VPS.
- Verify restore on a separate volume after large migrations.

## Incident checks

```bash
docker compose -f deploy/docker-compose.yml ps
docker compose -f deploy/docker-compose.yml logs --tail=200 hostd
docker compose -f deploy/docker-compose.yml logs --tail=200 db
docker system df
docker volume ls | grep rotax-kz-ok
```

Never prune Docker volumes globally on a shared VPS. Remove only named ROTAX resources after a backup and explicit confirmation.

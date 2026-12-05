# deploy

Local CI/CD (`Makefile`) and orchestration (`docker-compose.yml`). hostd (Go) is containerised; Postgres, Mosquitto and Grafana run from images. Firmware is built with the toolchain. (The Python package `intelligence` is offline reference physics, not a service; ADR-0013.)
# Local deployment

Run the commands from `03_software`.

## Compose check

```bash
docker compose -f deploy/docker-compose.yml config
```

## Building the containers

```bash
make -C deploy containers
```

The following local images are built:

- `karting-dyno/hostd:dev`

## Starting the infrastructure

```bash
docker compose -f deploy/docker-compose.yml up -d mqtt db grafana
```

Postgres listens on `localhost:15432`, Mosquitto on `localhost:11883`, Grafana on `http://localhost:13000`.

If the local ports are taken:

```bash
POSTGRES_PORT=15432 MQTT_PORT=11883 GRAFANA_PORT=13000 docker compose -f deploy/docker-compose.yml up -d mqtt db grafana
```

## Starting the services

```bash
docker compose -f deploy/docker-compose.yml up hostd
```

`hostd` publishes port `8080`. The `DATABASE_URL` variable inside the containers points to the `db` service.
The `ROTAX_MQTT_URL` variable inside the containers points to `tcp://mqtt:1883` by default.

If port `8080` is taken:

```bash
HOSTD_PORT=18080 docker compose -f deploy/docker-compose.yml up hostd
```

## Backup/restore Postgres

Operations checklist: `docs/ops/postgres_backup_restore.md`. It uses only compose project `rotax-kz-ok`, volume `rotax-kz-ok_dbdata` and port `15432`, so that ROTAX does not interfere with other services on the same machine.

## VPS hardening

Publishing the dashboard: `docs/ops/auth_reverse_proxy.md`.

Operations checklist for a server: `docs/ops/vps_hardening.md`.

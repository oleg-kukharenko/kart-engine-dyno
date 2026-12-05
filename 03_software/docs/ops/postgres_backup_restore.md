# Postgres backup/restore for ROTAX

ROTAX uses a separate compose project `rotax-kz-ok`, a separate volume `rotax-kz-ok_dbdata` and Postgres port `15432` by default. Do not use the system `5432` and do not touch other projects' volumes on the server.

## Backup

Run the commands from `03_software`.

```bash
mkdir -p backups/postgres
backup="backups/postgres/rotax_$(date -u +%Y%m%dT%H%M%SZ).dump"
docker compose -f deploy/docker-compose.yml exec -T db \
  pg_dump -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-postgres}" \
  --format=custom --compress=9 --no-owner --no-privileges > "$backup"
sha256sum "$backup" > "$backup.sha256"
ls -lh "$backup" "$backup.sha256"
```

Quick archive check:

```bash
pg_restore --list "$backup" >/dev/null
sha256sum -c "$backup.sha256"
```

## Restore onto a clean volume

> ⚠️ Step 3 **irreversibly deletes** the DB volume. First choose and check the dump
> file (step 0) and make an emergency copy (step 2) — only then delete the
> volume. Never run `docker volume rm` without making sure the required
> dump exists and is valid.

0. **Before any destructive action**, choose the dump and check it.

```bash
restore="backups/postgres/rotax_YYYYMMDDTHHMMSSZ.dump"   # give the real file
test -s "$restore" || { echo "no dump file: $restore"; exit 1; }
pg_restore --list "$restore" >/dev/null || { echo "corrupt/unusable dump: $restore"; exit 1; }
[ -f "$restore.sha256" ] && { sha256sum -c "$restore.sha256" || { echo "checksum mismatch"; exit 1; }; }
echo "OK: $restore is usable for restore"
```

1. Stop the services that write to the DB.

```bash
docker compose -f deploy/docker-compose.yml stop hostd grafana
```

2. Make an emergency copy of the current DB before restoring.

```bash
mkdir -p backups/postgres
pre_restore="backups/postgres/rotax_pre_restore_$(date -u +%Y%m%dT%H%M%SZ).dump"
docker compose -f deploy/docker-compose.yml exec -T db \
  pg_dump -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-postgres}" \
  --format=custom --compress=9 --no-owner --no-privileges > "$pre_restore"
```

3. Recreate only the ROTAX DB volume (with explicit confirmation).

```bash
docker compose -f deploy/docker-compose.yml down
read -r -p "Delete volume rotax-kz-ok_dbdata IRREVERSIBLY? type YES: " ok
[ "$ok" = "YES" ] || { echo "cancelled"; exit 1; }
docker volume rm rotax-kz-ok_dbdata
docker compose -f deploy/docker-compose.yml up -d db
docker compose -f deploy/docker-compose.yml exec -T db \
  pg_isready -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-postgres}"
```

4. Restore the checked dump (`$restore` from step 0).

```bash
cat "$restore" | docker compose -f deploy/docker-compose.yml exec -T db \
  pg_restore -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-postgres}" \
  --clean --if-exists --no-owner --no-privileges
```

5. Check the base tables and bring the services up.

```bash
docker compose -f deploy/docker-compose.yml exec -T db \
  psql -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-postgres}" \
  -c "SELECT count(*) AS runs FROM runs; SELECT count(*) AS samples FROM telemetry_samples;"
docker compose -f deploy/docker-compose.yml up -d mqtt db grafana hostd
```

## Retention

- Keep the last 7 daily backups locally.
- Make a separate manual backup before mechanical/circuit tests and before migrations.
- On a server deployment, keep a copy off the server: S3/rsync/backup NAS. At least one fresh copy must be off the stand's disk.
- Test the restore on a separate volume after major migrations.

## Smoke test after restore

```bash
curl -fsS http://localhost:${HOSTD_PORT:-18080}/api/v1/health
curl -fsS http://localhost:${HOSTD_PORT:-18080}/api/v1/runs?limit=1
docker compose -f deploy/docker-compose.yml logs --tail=50 hostd db
```

The restore is considered successful if `hostd` starts without falling back to the in-memory store, `/api/v1/runs` reads data and `telemetry_samples` is accessible.

## Attachments and backup size

Attachments (reports, photos, logs via `POST /api/v1/attachments`) are stored **in the DB,
in a BYTEA column**, and are read into memory in full on upload/download. Consequences:

- Every attachment ends up in every `pg_dump`/backup — many large files quickly
  bloat the dumps and the restore time.
- The per-file limit is `ROTAX_MAX_ATTACHMENT_MB` (default **16 MiB**). Set it
  as needed; do not inflate it.

Recommendations: keep attachments small (compressed logs, downscaled photos). For
heavy artefacts (video, raw dumps) use external object storage and
put only a link into the stand. Moving attachments to external storage/a file
system with streaming is for the future (BYTEA is a deliberate choice for now, for
single-node simplicity).

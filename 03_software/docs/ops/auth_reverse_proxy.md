# Auth and reverse proxy for ROTAX_KZ_OK

ROTAX is published as a separate compose project `rotax-kz-ok` and must not take other projects' ports/volumes. By default `hostd` listens on external port `18080`, Postgres on `15432`, MQTT on `11883`, Grafana on `13000`.

## Enabling the built-in Basic Auth

`hostd` **refuses to start without authentication** — so that the stand is never
left open by accident. Set one of:

- `ROTAX_AUTH_USERS` — built-in Basic Auth + RBAC (the usual production path, below);
- `ROTAX_TRUST_FORWARD_AUTH=true` — trust forward-auth headers from the proxy
  (see the forward-auth section and `ROTAX_TRUSTED_PROXIES`);
- `ROTAX_AUTH_DISABLED=true` — **explicitly** disable auth (local development only;
  the API becomes open, a WARNING is logged).

Without any of them, startup aborts with a message saying what to set. On a server, enable:

```bash
export ROTAX_AUTH_USERS='admin:CHANGE_ME_ADMIN:admin,engineer:CHANGE_ME_ENG:engineer,operator:CHANGE_ME_OP:operator,viewer:CHANGE_ME_VIEW:viewer'
export ROTAX_AUTH_REALM='ROTAX_KZ_OK'
docker compose -f deploy/docker-compose.yml up -d hostd
```

User format: `login:password:role`. Roles are hierarchical:

- `viewer` — read the dashboard/API.
- `operator` — stand commands and start/stop run.
- `engineer` — metadata, devices, calibrations.
- `admin` — everything plus `/api/v1/audit-log`.

Check:

```bash
curl -i http://127.0.0.1:${HOSTD_PORT:-18080}/
curl -fsS -u viewer:CHANGE_ME_VIEW http://127.0.0.1:${HOSTD_PORT:-18080}/api/v1/status
curl -i -u viewer:CHANGE_ME_VIEW -X POST http://127.0.0.1:${HOSTD_PORT:-18080}/setpoint \
  -H 'Content-Type: application/json' -d '{"mode":"throttle_direct","sp":500,"brake":0,"run":true}'
curl -fsS -u admin:CHANGE_ME_ADMIN http://127.0.0.1:${HOSTD_PORT:-18080}/api/v1/audit-log
```

Expected: the first request without auth gets `401`, viewer reads status, viewer gets `403` on the command, admin reads the audit log.

## Reverse proxy

Recommended layout on a server: an external HTTPS proxy on the shared 80/443, ROTAX `hostd` stays on `127.0.0.1:18080` or the docker network. Do not expose ROTAX on 80/443 directly.

Example nginx location:

```nginx
server {
    server_name rotax.example.com;

    location / {
        proxy_pass http://127.0.0.1:18080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
```

For external forward-auth, trusting the headers may be enabled only if the proxy strips incoming `X-Forwarded-User`/`X-Forwarded-Roles` from the client:

```bash
export ROTAX_TRUST_FORWARD_AUTH=true
```

The proxy must pass:

```nginx
proxy_set_header X-Forwarded-User $remote_user;
proxy_set_header X-Forwarded-Roles admin;
```

If there is no separate trusted forward-auth, keep `ROTAX_TRUST_FORWARD_AUTH=false` and use the built-in Basic Auth.

## Smoke test after deploy

```bash
docker compose -f deploy/docker-compose.yml config >/dev/null
docker compose -f deploy/docker-compose.yml ps
curl -fsS -u admin:CHANGE_ME_ADMIN http://127.0.0.1:${HOSTD_PORT:-18080}/api/v1/health
curl -fsS -u admin:CHANGE_ME_ADMIN http://127.0.0.1:${HOSTD_PORT:-18080}/api/v1/status
docker compose -f deploy/docker-compose.yml logs --tail=80 hostd
```

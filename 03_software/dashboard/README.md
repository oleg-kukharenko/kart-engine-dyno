# dashboard

The cockpit `dashboard/index.html` is served by the Go service `hostd`.

Current state: cockpit v2 for SIL/server. The first screen has live telemetry, the active run, a device/status strip, controls per contract 2.1 (`mode`, `sp`, `brake`, `run`, `throttle_act`), recent runs and recent audit events.

Smoke:

```bash
cd services
HTTP_ADDR=:18080 go run ./cmd/hostd
curl -fsS http://127.0.0.1:18080/healthz
```

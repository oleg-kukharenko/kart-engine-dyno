# Cockpit WebSocket

`hostd` serves the cockpit, the HTTP API and the WebSocket on a single HTTP port. The new top-layer HTTP API is described in `api_v1.md`.

## Routes

- `GET /healthz` — liveness check, response `ok`.
- `GET /ws` — legacy WebSocket telemetry stream.
- `GET /api/v1/ws` — target WebSocket live/status/event channel.
- `POST /telemetry` — legacy DAQ telemetry intake.
- `POST /setpoint` — legacy setpoint intake from the cockpit.
- `/api/v1/*` — target HTTP API.
- `GET /` — static cockpit `dashboard/index.html`.

## Messages hostd -> dashboard

### `telemetry`

```json
{
  "type": "telemetry",
  "schema": "2.2",
  "rpm": 1500,
  "torque_Nm": 12.5,
  "power_W": 1963.5,
  "temp_C": 42,
  "throttle_act": 480,
  "mode": "RPM_HOLD",
  "torque_engine_Nm": 21.4,
  "rpm_engine": 11750,
  "received_at": "2026-06-22T15:49:41.000000000Z"
}
```

The 2nd-channel fields (`torque_engine_Nm`, `rpm_engine`) are `omitempty`: present on
2.2 telemetry frames (in-line engine torque sensor), omitted on 2.1. See
`contracts/telemetry.md`.

### `status`

```json
{
  "type": "status",
  "hostd": "online",
  "mqtt": "online",
  "daq": "online",
  "recording": true,
  "active_run_id": 12,
  "received_at": "2026-06-22T15:49:41.000000000Z"
}
```

### `fault`

```json
{
  "type": "fault",
  "severity": "warning",
  "code": "daq_offline",
  "message": "DAQ heartbeat timeout",
  "received_at": "2026-06-22T15:49:41.000000000Z"
}
```

### `run_event`

```json
{
  "type": "run_event",
  "run_id": 12,
  "event": "recording_started",
  "message": "Run recording started",
  "received_at": "2026-06-22T15:49:41.000000000Z"
}
```

## Legacy HTTP: dashboard -> hostd

`POST /setpoint` temporarily stays compatible with the old SIL UI:

```json
{
  "throttle": 500,
  "brake": 200,
  "run": true
}
```

The target top-layer command contract must match `telemetry.md`: `mode`, `sp`, `brake`, `run`.

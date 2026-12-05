# Top-layer HTTP API v1

API v1 is the stable contract between the dashboard and `hostd`. Legacy endpoints (`/telemetry`, `/setpoint`, `/runs/*`, `/ws`) may remain for compatibility, but the new dashboard should gradually move to `/api/v1/*`.

All responses are JSON unless stated otherwise. Time is UTC `RFC3339Nano`. Errors:

```json
{
  "error": "human readable error",
  "code": "optional_machine_code"
}
```

## Auth/RBAC

On a server, the dashboard and API are protected by Basic Auth in `hostd` or by trusted forward-auth behind a reverse proxy. Only `GET /healthz` and `GET /api/v1/health` remain public.

Roles:

- `viewer` — read.
- `operator` — stand commands, start/stop run.
- `engineer` — metadata, devices, calibrations, imports, attachments.
- `admin` — everything plus the audit log.

Dangerous/mutating actions require a role of at least `operator` or `engineer`; `GET /api/v1/audit-log` requires `admin`.

## Health/status

`GET /api/v1/health`

```json
{
  "status": "ok",
  "time": "2026-06-23T18:00:00Z"
}
```

`GET /api/v1/status`

```json
{
  "hostd": "online",
  "recording": false,
  "active_run_id": null,
  "mqtt": "unknown",
  "daq": "sil",
  "contract": "2.2"
}
```

## Sessions

`GET /api/v1/sessions`

`POST /api/v1/sessions`

```json
{
  "title": "Dyno day 2026-06-23",
  "kart_id": 1,
  "engine_id": 1,
  "driver_id": 1,
  "condition_id": 1,
  "notes": "baseline"
}
```

## Reference catalogs

`GET /api/v1/karts`

`POST /api/v1/karts`

```json
{
  "name": "Kart 12",
  "chassis": "Tony Kart",
  "notes": "baseline chassis"
}
```

`GET /api/v1/karts/{id}`

`PUT /api/v1/karts/{id}`

`GET /api/v1/engines`

`POST /api/v1/engines`

```json
{
  "name": "Rotax OK",
  "model": "FR125",
  "serial_no": "R-001",
  "notes": "fresh top end",
  "engine_class": "Rotax",
  "reference_id": "rotax_125_senior_max_evo",
  "rpm_limit": 14000
}
```

The engine-dyno fields (`engine_class`, `reference_id`, `rpm_limit`) are optional; `PUT`
overwrites them via `NULLIF($,'')` (an empty string does not overwrite the existing value).

`GET /api/v1/engines/{id}`

`PUT /api/v1/engines/{id}`

`GET /api/v1/engine-references` — catalogue of factory class targets from
`engine_reference.json`: `[{ "id", "name", "power_kw", "power_rpm", "torque_nm",
"torque_rpm", "rpm_limit" }]`.

`GET /api/v1/engines/{id}/targets` — factory target + the engine's recorded baseline:
`{ "engine_id", "engine_class", "reference_id", "rpm_limit", "reference": { "name",
"peak_kw", "peak_nm", "curve": [[rpm,nm,kw]] }, "baseline": { "version", "peak_kw",
"peak_nm", "curve" } }`. `rpm_limit` comes from the engine column, otherwise (0) from the reference.
`reference`/`baseline` are omitted when absent. Role: viewer.

`POST /api/v1/engines/{id}/health` — read-only wear calculation (Go parity with
`intelligence.health`): body `{ "curve": [[rpm,nm,kw]] }` (≥2 points), response —
wear metrics vs the active baseline, or `{ "status": "no_baseline" }` (200) if
no baseline is recorded. Role: **viewer** (does not mutate metadata).

`GET /api/v1/drivers`

`POST /api/v1/drivers`

```json
{
  "name": "Driver name",
  "notes": "test driver"
}
```

`GET /api/v1/drivers/{id}`

`PUT /api/v1/drivers/{id}`

`GET /api/v1/conditions`

`POST /api/v1/conditions`

```json
{
  "name": "Morning dry",
  "air_temp_C": 22.5,
  "humidity_pct": 61,
  "pressure_hPa": 1012,
  "notes": "garage open"
}
```

`GET /api/v1/conditions/{id}`

`PUT /api/v1/conditions/{id}`

## Runs

`GET /api/v1/runs`

Query:

- `session_id`
- `from`
- `to`
- `mode`
- `tag`
- `limit`
- `offset`

Returns a newest-first array of runs. `limit` and `offset` paginate the filtered result; `X-Total-Count` contains the total number of matched runs before pagination.

`POST /api/v1/runs`

Starts a run or creates a planned run depending on `start_now`.

```json
{
  "session_id": 1,
  "mode": "manual",
  "profile_id": null,
  "notes": "warmup",
  "tags": ["baseline", "hot-day"],
  "start_now": true
}
```

`GET /api/v1/runs/{id}`

Returns metadata, summary and links.

Response includes `summary` metrics derived from recorded samples:

```json
{
  "id": 1,
  "mode": "sweep",
  "calibrations": [
    {
      "kind": "load_cell",
      "version": "2026-06-23-a",
      "active": true,
      "params": {
        "offset": 0,
        "scale": 1.0
      }
    }
  ],
  "samples": 1280,
  "summary": {
    "max_power_W": 2638.9,
    "max_torque_Nm": 14.0,
    "rpm_at_max_power": 1800,
    "max_temp_C": 45.0
  }
}
```

## Imports

`POST /api/v1/imports/csv?run_id={id}`

Imports external logger CSV samples into an existing run. Body can be `text/csv` or multipart form field `file`.

Optional `format` query param selects the parser: default is the native ROTAX CSV with the columns below; `aim`, `mychron` or `racestudio` parse AiM RaceStudio / MyChron exports. Those files carry a quoted metadata block, a channel-name row (first column `Time`), an optional units row, then data whose first column is relative time in seconds. RPM is required and temperature is mapped when present; torque and power stay zero because those devices do not log them.

Required CSV columns (native format):

- `rpm`
- `torque_Nm`
- `power_W`
- `temp_C`

Optional columns:

- `ts` (`RFC3339Nano`, `RFC3339`, or `YYYY-MM-DD HH:MM:SS`)
- `run_id`
- `brake`
- `throttle_act`
- `mode`

Response:

```json
{
  "status": "ok",
  "run_id": 1,
  "samples": 1280
}
```

Import writes `import.csv` to the audit log.

## Recommendations

`GET /api/v1/runs/{id}/recommendations`

Returns deterministic rule-based recommendations for a run. The first slice uses recorded samples and run summary metrics; it is stable for the same input and is suitable for UI display before the ML layer is added. This GET is read-only; offline intelligence jobs own persistence in the `recommendations` table with `rules_version`.

```json
{
  "run_id": 1,
  "recommendations": [
    {
      "code": "temperature_high",
      "severity": "critical",
      "rank": 20,
      "rules_version": "rules-2026-06-28.1",
      "generated_at": "2026-06-28T12:00:00Z",
      "title": "Retarder temperature is high",
      "explanation": "Maximum temperature reached 92.0 C; reduce load or improve cooling before another pull."
    }
  ]
}
```

`calibrations` is a snapshot of active calibration records at run start. Later calibration changes do not rewrite old runs.

`GET /api/v1/sessions/{id}/recommendations`

Returns deterministic cross-run repeatability recommendations for a session. It aggregates the per-run summaries of every run in the session (peak power/torque spread, coefficient of variation) and evaluates the shared session rule set. It also folds in the session's ambient conditions (air temperature, humidity, barometric pressure) and computes an SAE J1349 atmospheric power-correction factor so peak power can be compared across sessions. Like the run-level rules, it is stable for the same input and carries a `rules_version`. The rule set is the single canonical `session_rules.json`, evaluated identically by Go (live) and Python (offline); see `docs/adr/0008-single-source-recommendation-rules.md`.

```json
{
  "session_id": 1,
  "recommendations": [
    {
      "code": "poor_repeatability",
      "severity": "warning",
      "rank": 20,
      "rules_version": "session-rules-2026-06-30.1",
      "title": "Poor power repeatability",
      "explanation": "Peak power varies 7.7% across 2 runs; check warm-up, jetting and conditions before trusting a baseline."
    }
  ]
}
```

`PUT /api/v1/runs/{id}`

Updates metadata. `tags` is a full replacement list. Tags are normalized by `hostd`: lowercase ASCII, whitespace converted to `-`, duplicates removed, each tag limited to 32 characters.

```json
{
  "session_id": 1,
  "mode": "sweep",
  "notes": "main jet +1",
  "tags": ["baseline", "jet-a"]
}
```

`POST /api/v1/runs/{id}/finish`

Stops an active run and freezes summary metrics.

`GET /api/v1/runs/{id}/samples`

Query:

- `format=json`
- `downsample=1000`
- `x=time|rpm`

Returns telemetry samples sorted by time by default, or by rpm when `x=rpm`.

```json
[
  {
    "run_id": 1,
    "ts": "2026-06-23T18:00:00Z",
    "rpm": 1800,
    "torque_Nm": 14.0,
    "power_W": 2638.9,
    "temp_C": 45,
    "brake": 0,
    "throttle_act": 0,
    "mode": "manual"
  }
]
```

`GET /api/v1/runs/{id}/export.csv`

CSV export.

`GET /api/v1/runs/{id}/export.parquet`

Parquet export with the same telemetry sample columns as CSV: `run_id`, `ts`, `rpm`, `torque_Nm`, `power_W`, `temp_C`, `brake`, `throttle_act`, `mode`.

`GET /api/v1/runs/compare?ids=1,2,3&baseline_id=1&bin_rpm=250`

Returns RPM-binned curves for 2-6 runs and power/torque deltas relative to the baseline run. `baseline_id` is optional and defaults to the first id. `bin_rpm` defaults to 250 and must be at least 50.

```json
{
  "baseline_id": 1,
  "bin_rpm": 250,
  "runs": [
    {
      "run": {
        "id": 1,
        "mode": "sweep",
        "samples": 1280
      },
      "points": [
        {
          "rpm": 6250,
          "torque_Nm": 18.2,
          "power_W": 11910,
          "temp_C": 520,
          "samples": 6,
          "delta_torque_Nm": 0,
          "delta_power_W": 0
        }
      ]
    }
  ]
}
```

## Device status

`GET /api/v1/devices`

```json
[
  {
    "id": "pico-main",
    "kind": "pico",
    "status": "online",
    "last_seen": "2026-06-23T18:00:00Z",
    "firmware": "0.1.0",
    "contract": "2.2",
    "latency_ms": 12
  }
]
```

`POST /api/v1/devices`

Upserts device status from host/HIL probes. Posting `status: "offline"` records a `device.offline` audit event so the dashboard event feed can show device loss.

```json
{
  "id": "pico-main",
  "kind": "pico",
  "status": "online",
  "firmware": "0.2.0",
  "contract": "2.2",
  "latency_ms": 12
}
```

## Calibration

`GET /api/v1/calibrations`

`POST /api/v1/calibrations`

Calibration constants follow `docs/HW_SW_emulator/Stand_calibration.md`. They are data/configuration,
not a firmware fork. Active calibration records are snapshotted into each run at start.

Recommended `params` keys:

- `k_hx` — HX711 slope in counts/N.
- `zero_cnt` — torque channel tare zero in raw counts.
- `lever_m` — measured torque lever arm in meters.
- `teeth` — effective RPM trigger teeth, `58` for the 60-2 wheel.
- `temp_offset` — MAX31855/K-thermocouple offset in C.
- `inertia_kg_m2` — flywheel/rotor inertia for inertial mode.
- `reference` — optional traceability object for weights, tachometer, thermometry certificates.

```json
{
  "kind": "load_cell",
  "version": "2026-06-28-stand-cal-a",
  "active": true,
  "params": {
    "k_hx": 1234.5,
    "zero_cnt": 81722,
    "lever_m": 0.2998,
    "teeth": 58,
    "temp_offset": -1.5,
    "inertia_kg_m2": 0.95,
    "reference": {
      "weights": "M1 cert 123",
      "tachometer": "strobe cert 456"
    }
  },
  "notes": "Full stand calibration protocol archived"
}
```

## Attachments

`GET /api/v1/attachments?entity_type=run&entity_id=1`

Lists uploaded protocol scans, photos and log files for a run/session/calibration. File bytes are not included in the list response.

`POST /api/v1/attachments`

Multipart form upload. Required fields:

- `entity_type` — `run`, `session`, `calibration` or another traceable entity name.
- `entity_id` — entity identifier as string.
- `file` — PDF/photo/log/CSV/TXT file, up to 32 MiB.

Optional fields:

- `notes`

Response:

```json
{
  "id": 1,
  "entity_type": "run",
  "entity_id": "1",
  "filename": "protocol.pdf",
  "content_type": "application/pdf",
  "size_bytes": 24576,
  "uploaded_at": "2026-06-28T12:00:00Z",
  "actor": "engineer",
  "notes": "signed calibration protocol"
}
```

`GET /api/v1/attachments/{id}`

Downloads the original file with `Content-Disposition: attachment`. Upload writes `attachment.upload` to the audit log.

## Audit

`GET /api/v1/audit-log`

Returns newest-first audit events. Requires `admin` when auth is enabled.

```json
[
  {
    "id": 3,
    "ts": "2026-06-23T18:00:00Z",
    "actor": "hostd",
    "action": "command.setpoint",
    "entity_type": "command",
    "entity_id": "setpoint",
    "payload": {
      "throttle": 500,
      "brake": 200,
      "run": true
    }
  }
]
```

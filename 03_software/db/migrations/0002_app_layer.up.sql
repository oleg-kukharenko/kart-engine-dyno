-- SPDX-License-Identifier: Apache-2.0
CREATE TABLE IF NOT EXISTS stands (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    location text,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS karts (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    chassis text,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS engines (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    model text,
    serial_no text,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS drivers (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS title text,
    ADD COLUMN IF NOT EXISTS kart_id bigint REFERENCES karts(id),
    ADD COLUMN IF NOT EXISTS engine_id bigint REFERENCES engines(id),
    ADD COLUMN IF NOT EXISTS driver_id bigint REFERENCES drivers(id),
    ADD COLUMN IF NOT EXISTS ended_at timestamptz;

ALTER TABLE runs
    ADD COLUMN IF NOT EXISTS stand_id bigint REFERENCES stands(id),
    ADD COLUMN IF NOT EXISTS notes text,
    ADD COLUMN IF NOT EXISTS ended_at timestamptz,
    ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'recording',
    ADD COLUMN IF NOT EXISTS max_power_w real,
    ADD COLUMN IF NOT EXISTS max_torque_nm real,
    ADD COLUMN IF NOT EXISTS rpm_at_max_power real,
    ADD COLUMN IF NOT EXISTS max_temp_c real;

ALTER TABLE telemetry_samples
    ADD COLUMN IF NOT EXISTS throttle_act real,
    ADD COLUMN IF NOT EXISTS mode text;

CREATE TABLE IF NOT EXISTS run_events (
    id bigserial PRIMARY KEY,
    run_id bigint REFERENCES runs(id) ON DELETE CASCADE,
    ts timestamptz NOT NULL DEFAULT now(),
    severity text NOT NULL DEFAULT 'info',
    code text NOT NULL,
    message text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS run_events_run_ts_idx ON run_events(run_id, ts DESC);

CREATE TABLE IF NOT EXISTS devices (
    id text PRIMARY KEY,
    stand_id bigint REFERENCES stands(id),
    kind text NOT NULL,
    status text NOT NULL DEFAULT 'unknown',
    firmware text,
    contract text,
    last_seen timestamptz,
    latency_ms integer,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS devices_stand_kind_idx ON devices(stand_id, kind);

CREATE TABLE IF NOT EXISTS calibrations (
    id bigserial PRIMARY KEY,
    stand_id bigint REFERENCES stands(id),
    kind text NOT NULL,
    version text NOT NULL,
    active boolean NOT NULL DEFAULT false,
    params jsonb NOT NULL DEFAULT '{}'::jsonb,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (stand_id, kind, version)
);

CREATE INDEX IF NOT EXISTS calibrations_active_idx ON calibrations(stand_id, kind, active);

CREATE TABLE IF NOT EXISTS audit_log (
    id bigserial PRIMARY KEY,
    ts timestamptz NOT NULL DEFAULT now(),
    actor text,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id text,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS audit_log_ts_idx ON audit_log(ts DESC);
CREATE INDEX IF NOT EXISTS audit_log_entity_idx ON audit_log(entity_type, entity_id);

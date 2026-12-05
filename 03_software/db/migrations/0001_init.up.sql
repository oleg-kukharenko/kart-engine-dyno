-- SPDX-License-Identifier: Apache-2.0
CREATE EXTENSION IF NOT EXISTS timescaledb;
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS sessions (
    id bigserial PRIMARY KEY, started_at timestamptz NOT NULL DEFAULT now(),
    kart_class text, notes text);

CREATE TABLE IF NOT EXISTS runs (
    id bigserial PRIMARY KEY, session_id bigint REFERENCES sessions(id),
    mode text NOT NULL, started_at timestamptz NOT NULL DEFAULT now());

CREATE TABLE IF NOT EXISTS telemetry_samples (
    run_id bigint NOT NULL REFERENCES runs(id), ts timestamptz NOT NULL,
    rpm real, torque_nm real, power_w real, temp_c real, brake real, throttle real);
SELECT create_hypertable('telemetry_samples','ts', if_not_exists => TRUE);

-- SPDX-License-Identifier: Apache-2.0
CREATE TABLE IF NOT EXISTS conditions (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    air_temp_c real,
    humidity_pct real,
    pressure_hpa real,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS condition_id bigint REFERENCES conditions(id);

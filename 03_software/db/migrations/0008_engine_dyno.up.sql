-- SPDX-License-Identifier: Apache-2.0
-- Engine-dyno pivot (ADR-G8 / ADR-0010, Phase 1): engine metadata, baseline
-- "health passport" curves, and the transmission loss map eta(n,M).
-- The torque-sensor scale/zero and the reduction ratio i reuse the flexible
-- calibrations.params jsonb (no schema change needed there).

ALTER TABLE engines
    ADD COLUMN IF NOT EXISTS engine_class text,   -- Rotax | KZ | OK
    ADD COLUMN IF NOT EXISTS reference_id text,   -- id in engine_reference.json (class target)
    ADD COLUMN IF NOT EXISTS hours numeric,       -- motohours
    ADD COLUMN IF NOT EXISTS rpm_limit integer;

-- Baseline captured after build/rebuild: the engine's own reference for wear.
CREATE TABLE IF NOT EXISTS engine_baseline (
    id bigserial PRIMARY KEY,
    engine_id bigint NOT NULL REFERENCES engines(id) ON DELETE CASCADE,
    version text NOT NULL,
    hours_at numeric,                              -- motohours at baseline capture
    curve jsonb NOT NULL DEFAULT '[]'::jsonb,      -- [[n, torque_nm, power_kw], ...]
    active boolean NOT NULL DEFAULT true,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (engine_id, version)
);
CREATE INDEX IF NOT EXISTS engine_baseline_active_idx ON engine_baseline(engine_id, active);

-- Transmission loss map eta(n,M) + reduction ratio i, built with the removable
-- inline torque sensor; used to correct axle -> crank once the sensor is removed.
CREATE TABLE IF NOT EXISTS transmission_map (
    id bigserial PRIMARY KEY,
    stand_id bigint REFERENCES stands(id),
    engine_id bigint REFERENCES engines(id) ON DELETE CASCADE,
    version text NOT NULL,
    ratio_i numeric NOT NULL,                      -- reduction ratio (engine->shaft)
    eta_points jsonb NOT NULL DEFAULT '[]'::jsonb, -- [[n_axle, M_axle, eta], ...]
    active boolean NOT NULL DEFAULT true,
    notes text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (stand_id, engine_id, version)
);
CREATE INDEX IF NOT EXISTS transmission_map_active_idx ON transmission_map(engine_id, active);

-- Per-run wear analytics (health.py output), attached to the run.
ALTER TABLE runs
    ADD COLUMN IF NOT EXISTS engine_health jsonb;

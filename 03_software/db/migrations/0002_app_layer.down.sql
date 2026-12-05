-- SPDX-License-Identifier: Apache-2.0
DROP INDEX IF EXISTS audit_log_entity_idx;
DROP INDEX IF EXISTS audit_log_ts_idx;
DROP TABLE IF EXISTS audit_log;

DROP INDEX IF EXISTS calibrations_active_idx;
DROP TABLE IF EXISTS calibrations;

DROP INDEX IF EXISTS devices_stand_kind_idx;
DROP TABLE IF EXISTS devices;

DROP INDEX IF EXISTS run_events_run_ts_idx;
DROP TABLE IF EXISTS run_events;

ALTER TABLE telemetry_samples
    DROP COLUMN IF EXISTS mode,
    DROP COLUMN IF EXISTS throttle_act;

ALTER TABLE runs
    DROP COLUMN IF EXISTS max_temp_c,
    DROP COLUMN IF EXISTS rpm_at_max_power,
    DROP COLUMN IF EXISTS max_torque_nm,
    DROP COLUMN IF EXISTS max_power_w,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS ended_at,
    DROP COLUMN IF EXISTS notes,
    DROP COLUMN IF EXISTS stand_id;

ALTER TABLE sessions
    DROP COLUMN IF EXISTS ended_at,
    DROP COLUMN IF EXISTS driver_id,
    DROP COLUMN IF EXISTS engine_id,
    DROP COLUMN IF EXISTS kart_id,
    DROP COLUMN IF EXISTS title;

DROP TABLE IF EXISTS drivers;
DROP TABLE IF EXISTS engines;
DROP TABLE IF EXISTS karts;
DROP TABLE IF EXISTS stands;

-- SPDX-License-Identifier: Apache-2.0
-- Reverse 0008_engine_dyno.

ALTER TABLE runs DROP COLUMN IF EXISTS engine_health;

DROP TABLE IF EXISTS transmission_map;
DROP TABLE IF EXISTS engine_baseline;

ALTER TABLE engines
    DROP COLUMN IF EXISTS rpm_limit,
    DROP COLUMN IF EXISTS hours,
    DROP COLUMN IF EXISTS reference_id,
    DROP COLUMN IF EXISTS engine_class;

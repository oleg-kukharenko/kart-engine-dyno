-- SPDX-License-Identifier: Apache-2.0
ALTER TABLE telemetry_samples
    DROP COLUMN IF EXISTS rpm_engine,
    DROP COLUMN IF EXISTS torque_engine_nm;

-- SPDX-License-Identifier: Apache-2.0
ALTER TABLE telemetry_samples
    ADD COLUMN IF NOT EXISTS torque_engine_nm real,
    ADD COLUMN IF NOT EXISTS rpm_engine real;

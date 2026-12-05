-- SPDX-License-Identifier: Apache-2.0
ALTER TABLE runs
    ADD COLUMN IF NOT EXISTS calibration_snapshot jsonb NOT NULL DEFAULT '[]'::jsonb;

-- SPDX-License-Identifier: Apache-2.0
ALTER TABLE runs
    DROP COLUMN IF EXISTS calibration_snapshot;

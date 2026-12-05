-- SPDX-License-Identifier: Apache-2.0
ALTER TABLE sessions
    DROP COLUMN IF EXISTS condition_id;

DROP TABLE IF EXISTS conditions;

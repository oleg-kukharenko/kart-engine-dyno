-- SPDX-License-Identifier: Apache-2.0
CREATE TABLE IF NOT EXISTS recommendations (
    id bigserial PRIMARY KEY,
    run_id bigint NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    code text NOT NULL,
    severity text NOT NULL,
    title text NOT NULL,
    explanation text NOT NULL,
    rank integer NOT NULL DEFAULT 100,
    rules_version text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    generated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_id, code, rules_version)
);

CREATE INDEX IF NOT EXISTS recommendations_run_rank_idx
    ON recommendations(run_id, rank, code);

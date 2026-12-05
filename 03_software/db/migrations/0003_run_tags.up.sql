-- SPDX-License-Identifier: Apache-2.0
CREATE TABLE IF NOT EXISTS run_tags (
    run_id bigint NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    tag text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, tag)
);

CREATE INDEX IF NOT EXISTS run_tags_tag_idx ON run_tags(tag);

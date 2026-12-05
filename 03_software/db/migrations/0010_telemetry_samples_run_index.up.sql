-- SPDX-License-Identifier: Apache-2.0
-- Per-run sample access (chart downsampling, CSV/Parquet export, run compare)
-- filters telemetry_samples by run_id and orders by ts. The hypertable is
-- partitioned on ts only, so a run_id filter otherwise scans every chunk.
-- Add a composite (run_id, ts) index; on a TimescaleDB hypertable CREATE INDEX
-- propagates to existing and future chunks.
CREATE INDEX IF NOT EXISTS telemetry_samples_run_ts_idx
    ON telemetry_samples (run_id, ts ASC);

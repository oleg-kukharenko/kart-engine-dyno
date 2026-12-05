-- SPDX-License-Identifier: Apache-2.0
CREATE EXTENSION IF NOT EXISTS timescaledb;
CREATE EXTENSION IF NOT EXISTS vector;
-- Tables are owned by db/migrations (golang-migrate):
-- 0001_init: sessions, runs, telemetry_samples hypertable.
-- 0002_app_layer: stands, devices, calibrations, run_events,
--                 audit_log and run/session metadata for VPS dashboard.
-- 0003_run_tags: normalized tags for run journal filtering.
-- 0004_conditions: conditions catalog and session condition_id.
-- 0005_run_calibration_snapshot: active calibration snapshot stored on each run.
-- 0006_recommendations: versioned deterministic recommendations per run.
-- 0009_engine_telemetry_channel: persisted contract 2.2 engine-side telemetry.
-- 0010_telemetry_samples_run_index: (run_id, ts) index for per-run sample scans.

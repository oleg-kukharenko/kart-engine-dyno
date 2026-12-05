# SPDX-License-Identifier: Apache-2.0
"""Offline engine-dyno reference physics: plant model, transmission, health.

Go owns the live analytics (features, recommendation rules, engine health) — see
ADR-0013. This package is developer-facing reference tooling, not a deployed
service; Go mirrors these models rather than the reverse.
"""

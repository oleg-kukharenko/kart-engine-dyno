# ADR-0008. Single source of recommendation rules for Go and Python

- Status: **superseded** by [ADR-0013](0013-go-owns-analytics-retire-python-shadow.md) (the Python layer turned out to be non-functional; Go is the sole owner of analytics)
- Date: 2026-06-29
- Context: the server application (`hostd`) and analytics (`intelligence`).

## Context

Deterministic run recommendations existed in two independent
implementations:

- Go `services/internal/analytics/recommendations.go` — thresholds and texts were
  hard-coded and served the live endpoint `GET /api/v1/runs/{id}/recommendations`,
  i.e. this is what the dashboard showed.
- Python `intelligence/rules/engine.py` + `rules/default_rules.json` — a versioned
  JSON engine with feature extraction and a Postgres bridge for offline evaluation.

Both implementations wrote to the same `recommendations` table keyed by
`(run_id, code, rules_version)` and had already diverged in text (Python
appended "at N rpm" to `torque_peak`, Go did not). This contradicts the requirement
of a single deterministic source of rules.

Calling Python directly from Go during a request is forbidden (project ADRs: the interface is only
via Postgres), so the live endpoint must compute recommendations itself.

## Decision

Rules are defined **once, as data** in the file
`intelligence/src/intelligence/rules/default_rules.json` (Python owns the rules
layer per ADR-0001). Both runtimes read the same definition:

1. Go embeds a byte-identical synchronized copy via `//go:embed rules.json`.
   The test `TestEmbeddedRulesMatchCanonical` fails if the copy diverges from the canon,
   so drift cannot go unnoticed. This is the same "canon + synchronized copy + CI check" technique
   as for the RU/EN branches.
2. Feature extraction in Go (`features.go`) mirrors
   `intelligence.features.run.extract_run_features` (including peak selection by the tuple
   `(value, rpm)` keeping the first maximum).
3. Shared fixtures `contracts/recommendation_fixtures.json` are run through both
   engines (Go `parity_test.go`, Python `test_rules_parity.py`) with the same
   expectations, locking in cross-language parity, including the rendered explanation
   text.

Cross-run rules (repeatability, binding to conditions) remain with the
Python offline layer: the live endpoint does not compute them for a single run, but reads
persisted results from Postgres.

## Consequences

- A new rule is added only to the canonical JSON; adding a third copy
  of the logic is not allowed.
- Go and Python are guaranteed to give the same result for the same input.
- The rules version (`rules_version`) remains a key in Postgres and the
  human-in-the-loop point when production rules change.
- Cost: slight duplication of the evaluator code in two languages. This is intentional: both
  runtimes must work without runtime calls to each other, and parity is maintained
  by tests.

# ADR-0013. Go owns analytics; the non-functional Python shadow is retired from the project

- Status: accepted
- Date: 2026-07-26
- Context: `hostd` (Go, live analytics) and `intelligence` (Python).
- Supersedes the premise of [ADR-0008](0008-single-source-recommendation-rules.md) (Python
  as the "offline owner" of rules) and defers [ADR-0009](0009-llm-session-debrief.md).

> **Clarification (option A, [[ADR-0011]]).** The "analytics" meant here is the
> deterministic **hostd** layer (`internal/analytics`) and the dead Python duplicate
> `intelligence/`. This does NOT affect the product AI of the **cockpit** (`demo/rotax_api.py`):
> its LLM debrief/chat/rules are a separate live Python layer, and it stays. Only
> the non-working `intelligence/` package was removed, not the cockpit backend.

## Context (what the architecture analysis of 2026-07-26 revealed)

ADR-0008 assumed "two live rule implementations in parity". In fact:

- **Go is the only live engine.** `GET /api/v1/runs/{id}/recommendations`,
  `/sessions/{id}/recommendations`, `POST /engines/{id}/health` compute everything
  live (`internal/analytics`) and serve the dashboard. The live endpoint does not read
  the `recommendations` table (GET without side effects).
- **The Python analytics never ran in production at all.** The `intelligence` container
  had CMD `python -c "import intelligence; print(__doc__)"` (prints the docstring and
  exits). Nobody called `rules/engine.py`, `rules/postgres.py`, `features/`, `assistant/debrief.py`.
  Parity tests kept the Python aligned with Go, but the code was dead.

Result: the "single source" in practice meant maintaining **two** implementations of tunable
rules (Go live + Python shadow) through a manual JSON copy + parity tests — a pure
maintenance tax with no benefit, plus `rules/postgres.py` reached into the hostd schema with raw SQL
(coupling through a shared DB without a contract version/owner).

## Decision

1. **Go owns all deterministic analytics** (features, rule-based
   recommendations, engine health) — we lock in what already works and serves
   the dashboard. `internal/analytics/*.json` is the only source of rules.
2. **The dead Python duplicate is retired:** removed `rules/` (engine.py, postgres.py,
   JSON copies), `features/`, `assistant/debrief.py` and their tests; removed the Go parity test
   `session_parity_test.go` (nothing left to compare against). The `intelligence` package
   is kept as the **offline reference physics** of the engine-dyno: `plant_model.py`,
   `transmission.py`, `health.py` (test `test_engine_dyno.py`) — these are Python-only
   models that Go merely mirrors, not tunable business rules.
3. **Coupling through the shared DB (problem #2) is eliminated automatically** — the
   only process (`rules/postgres.py`) that reached into the hostd schema was removed. When/if
   a Python component needs run data again, the interface is the **hostd API (HTTP),
   not the DB** (see the item on the debrief).
4. **The no-op `intelligence` service is removed from docker-compose.** The reference physics is an
   offline developer tool, not a deployable service.

## LLM debrief (ADR-0009) — deferred, intent preserved

The current `debrief.py` was built on top of the Python rules engine being removed, so it
was removed along with it. The feature stays on the roadmap; when actually wired in, it must be
built as a **thin client to hostd**: fetch run summaries + recommendations already computed by Go
over HTTP → LLM narrative (this is exactly the API boundary from item 3, without
recomputation in Python).

Preserved design (so that nothing is lost):

- Default model: `claude-haiku-4-5` (cheap tier; override `ROTAX_LLM_MODEL`).
- Key: `ANTHROPIC_API_KEY` from the environment or a gitignored `.env`; without the key the feature
  is simply unavailable, the deterministic layer is unaffected. Handle
  `stop_reason == "refusal"`.
- Input — a canonically serialized snapshot of deterministic features +
  recommendations (a stable prompt for the same input).
- SYSTEM_PROMPT (verbatim, for reuse):

  > You are a race-engineering assistant for a karting dyno stand. You explain
  > deterministic analysis results to an operator in plain, factual language. Use
  > only the numbers provided; never invent or estimate values. Do not override the
  > rule-based recommendations — summarize them and add practical, conservative next
  > steps a human can choose to follow. Keep the debrief under 150 words.

## Consequences

- Duplication of tunable rules and coupling through the DB are eliminated; a single
  implementation (Go) is maintained.
- There is no temporary regression — only non-working code was removed.
- The debrief implementation will have to be rewritten as a hostd API client (intent and
  prompt are preserved above). The old code is available in git history before this commit.

# ADR-0009. LLM session debrief outside the deterministic decision path

- Status: **deferred** — see [ADR-0013](0013-go-owns-analytics-retire-python-shadow.md) (the `debrief.py` implementation was retired together with the Python duplicate; to be redone as a thin hostd API client, the prompt is preserved in 0013)
- Date: 2026-07-02
- Context: the `intelligence` analytics layer.

## Context

TODO P1.6 envisages an LLM/RAG debrief. Per the project ADRs (`docs/adr/`) and §6, the LLM must not
change production rules autonomously and is not part of the deterministic decision path;
data ingestion is offline, decisions are approved by a human (human-in-the-loop).

## Decision

The module `intelligence/assistant/debrief.py` turns an **already computed
deterministic result** (session features + rule-based recommendations from
the single rules engine, see [ADR-0008](0008-single-source-recommendation-rules.md))
into a short text debrief for the operator.

Boundaries:

1. **Summary only, no decisions.** The assistant receives deterministic
   features and recommendations as input and restates them. It does not change `session_rules.json`,
   and does not create or override recommendations.
2. **Does not invent numbers.** The system prompt requires using only the supplied
   values; the user content is a canonically serialized (`sort_keys`) snapshot
   of the analysis, so the request is deterministic for the same input.
3. **Offline and optional.** The module lives in the Python runtime; it is not wired into the `hostd` live path
   and is not called from Go (the interface remains Postgres, there are no runtime
   Go↔Python calls). Without the `ANTHROPIC_API_KEY` key the debrief is simply unavailable, and
   the deterministic layer works as before.
4. **Key from the environment only.** Read via `anthropic.Anthropic()` from env
   (for local experiments — from a gitignored `.env`); the key never enters git,
   the production key is set via the server's ops environment.
5. **Model is configurable.** Defaults to the cheapest tier
   (`claude-haiku-4-5`); overridden by `ROTAX_LLM_MODEL` (e.g.
   `claude-opus-4-8`).

## Consequences

- The first LLM integration appears, but production rules remain fully
  deterministic; any change to them still goes through a PR with a rules version bump
  and human approval.
- Tests are hermetic: `build_debrief_messages` is checked for determinism, and
  `generate_debrief` — with an injected stub client (no network and no key).
- The `anthropic` dependency is added to `intelligence`; it matches the
  fixed stack (project ADRs: "LLM API + RAG").

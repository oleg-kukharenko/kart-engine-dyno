# intelligence (Python)

Offline **reference physics** for the engine-dyno: stand model, transmission and wear. This is
a developer tool (not a service): it holds the canonical physical models
that the Go runtime mirrors.

Live analytics (features, recommendation rules, engine-health) is owned entirely by Go
(`services/internal/analytics`) — see [ADR-0013](../docs/adr/0013-go-owns-analytics-retire-python-shadow.md).
A tunable rules engine + Postgres bridge + LLM debrief used to be duplicated here; all
of that has been retired (dead code, never ran in production). The duplicate coupling through the shared DB has been removed too.

## Modules

- `intelligence.plant_model` — reference stand model (engine-dyno).
- `intelligence.transmission` — transmission efficiency η(n, M).
- `intelligence.health` — wear estimate from the curve relative to the baseline.

Stdlib only, no external dependencies. Tests — `tests/test_engine_dyno.py`.

```bash
python -m venv .venv && .venv/bin/pip install -e '.[dev]'
.venv/bin/pytest -q
```

## LLM debrief (deferred)

The feature from ADR-0009 stays on the roadmap, but its implementation has to be rebuilt as
a **thin client to hostd** (fetch run data + Go recommendations over HTTP → LLM),
not as a recalculation in Python. The saved prompt and design are in ADR-0013.

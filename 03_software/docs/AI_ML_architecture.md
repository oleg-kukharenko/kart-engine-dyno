# Technical specification, architecture and recommendations: the team's AI/ML system

*Karting Rotax → KZ/OK · single implementation document: specifics, requirements, acceptance criteria*

June 2026

---

## 1. Purpose and scope

A single source of truth for implementing the team's AI/ML decision-support system: what the system does, how it is built, which solutions apply and by which criteria it is accepted. Combining the framework and the specification removes discrepancies between intent and implementation. The system is decision support and knowledge accumulation, not real-time control.

## 2. Terms and abbreviations

- **Telemetry** — Channel data from the kart logger (RPM, GPS, EGT, temperatures, etc.).
- **Lap / segment** — Units for splitting a session by start/finish and track geometry.
- **Jetting** — Carburettor tuning for air density (the main legal engine lever).
- **Fast-on-offload** — "Real-time" in the pits: micro-batch processing on offload, not a live stream from the lap.
- **Offline-first** — The full cycle works locally without connectivity; sync later.
- **Rule-smith** — The role of the LLM assistant: proposing rule refinements from outcome logs (with a human gate).
- **ADR / DoD** — Architecture Decision Record / Definition of Done.

## 3. Problem specifics

The architecture is determined not by "how it is done in big ML projects" but by five features of this particular problem. Each has a direct architectural consequence.

| Problem specific | Consequence for the architecture |
|---|---|
| Regulations: no live driver aid | Offline analysis between sessions, fast-on-offload, no stream from the lap |
| Data: small, high-value time series | Right-size: simple models, one Postgres, no big-data infrastructure |
| Small team, one implementer | Modular monolith, minimum moving parts, sequential blocks |
| Environment: often no connectivity at the track | Offline-first local node (laptop/NUC) + deferred sync |
| Goal: decision support, not control | Human in the loop; recommendations, not an autopilot |

Conclusion: this is not a universal big-data ML platform but an intentionally right-sized decision-support system.

## 4. Architecture

Data flows from the logger through ingestion into a single Postgres (three roles), then into the intelligence layer (predictive ML, rules engine, LLM assistant) and on to the pit dashboard/recommendations. Outcomes return into the rule-improvement cycle under human control.

```
Kart + logger  --offload-->  Ingestion  -->  Postgres 16
                                             |- TimescaleDB  (telemetry samples)
                                             |- Relational   (sessions, setups, outcomes)
                                             |- pgvector     (knowledge base)
                                                    |
                                                    v
                         +-------------- Intelligence --------------+
                         | Predictive ML | Rules engine | LLM asst. |
                         +------------------------------------------+
                                                    |
                                                    v
                         Pit dashboard, debrief, ranked recommendations
                                                    |
                         outcomes --> refine rules (human-in-loop) --+
```

| Layer | Technology |
|---|---|
| Ingestion | Python watcher + AiM/Mychron parser (CSV/MXL) |
| Event bus | Postgres LISTEN/NOTIFY or in-process |
| Storage | Postgres 16 + TimescaleDB + pgvector |
| Processing | SQL + continuous aggregates + Python (polars/pandas) |
| ML | scikit-learn / LightGBM, isolation forest |
| Rules | Versioned rules engine (config in the monorepo) |
| Assistant | LLM API (Anthropic/OpenAI) + RAG over pgvector |
| Dashboards / deployment | Grafana · monorepo · Docker Compose · Alembic · CI/CD |
| Runtime | Local node in the pits (laptop/NUC) + sync to a central server |

## 5. Applicable solutions (and deliberately excluded ones)

The balance is set by fit to the problem. The table records both the chosen solutions and the scope boundary: what is not implemented and why.

| Solution | Status | Why for this problem |
|---|---|---|
| Postgres + TimescaleDB + pgvector | Adopted | One store for time series, relational data and search; volume is small |
| Modular monolith | Adopted | Modularity without distributed pain for a small team |
| Simple models (boosting/regression) | Adopted | Little data → more accurate, more explainable, cheaper; the engineer's trust is needed |
| Deterministic rules engine | Adopted | Auditability and predictability in a regulated domain |
| LLM outside the production path + human-in-loop | Adopted | Decision safety; the LLM proposes, a human approves |
| Offline-first local node | Adopted | No connectivity at the track + the regulatory boundary |
| Python monorepo + CI/CD | Adopted | Centre of gravity is ML/LLM; one ecosystem, minimum languages |
| Microservices | Not adopted | Operational overhead not justified by team/data scale |
| NATS / JetStream | Not adopted | There is no distributed fan-out here; superfluous infrastructure |
| Deep learning | Not adopted | Little data; simple models work better |
| Multi-DBMS stack | Not adopted | One Postgres covers all three roles |
| Live telemetry / driver aid | Not adopted | Illegal — disqualification; analysis only between sessions |
| Autonomous changes of production rules | Not adopted | A human gate is required; rules are versioned through PRs |

## 6. Functional requirements

- **FR-1 — Ingestion:** Parse AiM/Mychron exports (CSV/MXL), normalise into canonical channels, detect laps/segments from GPS and start/finish, trigger on the offload event.
- **FR-2 — Storage:** Write samples into Timescale hypertables; relational entities (sessions, laps, segments, setups, jetting, weather, engines, drivers, recommendations, outcomes); embeddings in pgvector.
- **FR-3 — Processing:** Compute per-lap/segment metrics and deltas (to a reference/to self), theoretical best lap, braking points via continuous aggregates + Python.
- **FR-4 — Predictive:** Provide a jetting recommendation from air density; models of tyre degradation, lap time/consistency; anomaly detection on EGT/temperatures.
- **FR-5 — Rules engine:** Deterministically execute versioned rules over session data and model outputs; produce ranked recommendations; store rules as versioned config.
- **FR-6 — LLM assistant:** Generate a human-readable debrief (RAG over pgvector); propose rule refinements (rule-smith) from outcome logs — with human review before promotion.
- **FR-7 — Closed loop:** Log every recommendation and its outcome (segment delta in the next session); rule changes go through a PR/version bump with human approval.
- **FR-8 — Outputs:** Pit dashboard (Grafana), session debrief, ranked recommendations for the next outing.
- **FR-9 — Offline cycle:** The full ingest→analysis→recommendation cycle works locally at the track without connectivity; sync to the central server when a network is available.

## 7. Non-functional requirements

- **NFR-1 — Performance:** Ingestion and processing of a session within seconds after offload, so that recommendations are ready for the next outing.
- **NFR-2 — Data reliability:** Idempotent ingestion; quality gates reject corrupt/incomplete sessions with a clear error.
- **NFR-3 — Offline-first:** The local node works fully offline; deferred sync with conflict resolution (append/last-write).
- **NFR-4 — Auditability:** Every recommendation is traceable to the rule/model version and the input data; rule changes are versioned.
- **NFR-5 — Regulations:** No live telemetry or driver aid; only permitted channels; analysis strictly between sessions.
- **NFR-6 — Maintainability:** Modular monolith, one Postgres, simple models — operable by a small team.
- **NFR-7 — Data security:** Backups; IDR data is the property of the FIA (where applicable); basic access control.

## 8. Data model

| Entity | Role |
|---|---|
| sessions, laps, segments | Relational: structure of the session; segments are linked to the time series. |
| telemetry_samples | Timescale hypertable: channel samples (compression, rollups). |
| setups, jetting, weather | Relational: configuration and conditions of each session. |
| recommendations, outcomes | Relational: what was recommended and what came of it (closed loop). |
| rules (versioned) | Versioned rules config + change history. |
| knowledge_embeddings | pgvector: embeddings of debriefs/setup sheets for precedent search. |

## 9. Interfaces and integrations

- **Logger ingestion contract:** AiM RaceStudio formats (CSV/MXL), Mychron export. Mandatory channels: time, GPS lat/long, speed, RPM, EGT, coolant temperature; optional throttle/brake. Handling of 10–50 Hz sample rates.
- **Internal API:** Read models for the dashboard and recommendations; writing outcomes.
- **LLM API:** Anthropic/OpenAI for the debrief and rule-smith; outside the deterministic decision path.

## 10. Architecture decisions (what and why)

- **ADR-1. Offline-first, ingestion on offload (not live telemetry)** — A live channel from a moving kart is driver aid and grounds for disqualification; plus there is often no connectivity at tracks.
- **ADR-2. Storage on Postgres only** — Small volume; one engine covers time series, relational data and semantic search without a second system.
- **ADR-3. Modular monolith instead of microservices** — A small team and data do not justify the operational overhead of microservices.
- **ADR-4. No NATS; LISTEN/NOTIFY or in-process** — NATS solves distributed fan-out, which does not exist here.
- **ADR-5. Simple interpretable models** — Little data; simple models are more accurate, more explainable and cheaper. Features matter more than architecture.
- **ADR-6. Rules engine + human-in-loop; LLM outside the production path** — A regulated domain requires auditability; an LLM that changes decisions autonomously is unacceptable.
- **ADR-7. Python-centric, monorepo + CI/CD** — Minimising language spread; the data/LLM ecosystem is in Python.

## 11. Acceptance criteria

- **AC-1:** An offloaded session appears in storage with correctly detected laps/segments within the target window; a corrupt session is rejected with a logged reason.
- **AC-2:** The jetting model produces a recommendation from air density; validated on ≥2 sessions by EGT landing in the target window.
- **AC-3:** The rules engine produces ranked recommendations deterministically: same input → same output; the rule version is recorded.
- **AC-4:** The debrief is generated from real session data without invented metrics (spot-checked by a human).
- **AC-5:** Every recommendation has a logged outcome; a rule change requires a human-approved PR with a version bump.
- **AC-6:** The full cycle is demonstrated at a track without connectivity; sync reconciles data when the network is restored.
- **AC-7:** The pit dashboard updates with new session data within the fast-on-offload window.

## 12. Stages and deliverables

| Stage | Deliverable | Definition of Done |
|---|---|---|
| Block 1 | Ingestion + Postgres + basic dashboard | A clean session lands in storage, laps are detected, the dashboard shows it, the quality gate is active. |
| Block 2 | Metrics/deltas + jetting model + rules v1 | A jetting recommendation and ranked rule recommendations are produced per session. |
| Block 3 | Predictive + knowledge base (pgvector) + LLM debrief | Tyre/anomaly models, precedent search and the debrief report work. |
| Block 4 | Closed rule-smith loop + agentic synthesis | Outcome logging and a rule-refinement workflow with a human gate. |

## 13. Implementation recommendations

**Sequence.** Crawl-walk-run by blocks: first Blocks 1–2 until value is proven, then 3–4 (predictive, knowledge base, LLM debrief, closed loop).

**Data discipline (GIGO).** Everything rests on consistent collection: uniform channels and conditions in the pits, quality gates at ingestion. Without this any model will hit dirty input.

**Roles.** The engineer owns the implementation: models, data platform, pipeline. The architect is responsible for the architecture and the regulatory/domain context. The LLM/agentic layer is the most time-consuming; resources for it should be planned in advance.

## 14. Risks

- Data quality (GIGO): everything rests on consistent collection — ingestion gates matter more than any model.
- Regulatory boundary: offline analysis between sessions only.
- Bus factor: with a single implementer, finish Blocks 1–2 first; the LLM layer (Blocks 3–4) requires extra resources/time.

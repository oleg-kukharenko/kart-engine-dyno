# Engine-dyno reference (data + docs)

Canonical reference **data** and human-readable class docs. The **code** lives in
`src/intelligence/` (the single implementation; ADR-0013) — this directory holds data
and docs only.

- `engine_reference.json` — canonical factory class figures (single source; read by
  `src/intelligence/plant_model.py`, Go `internal/analytics/engine_reference.go` and the demo).
- `Reference_engines_Rotax_KZ_OK.md` / `_EN.md` — human-readable engine/class summary.

Reference models (runnable from `intelligence/`): `plant_model` — crank curve from
`engine_reference.json` + reduction chain; `transmission` — shaft→crank reduction with
a fixed η=0.95 (see `../../01_mechanics/Losses_and_reduction_rationale_EN.md`); `health` —
wear vs own baseline and % of the class ideal.

Two comparison axes (never mix): (1) reality vs class reference = "how far from ideal";
(2) reality vs own baseline = wear. Real shaft runs must be atmosphere-corrected
(SAE J1349) and shaft→crank corrected (η, i) before comparison with the reference
(which is crankshaft).

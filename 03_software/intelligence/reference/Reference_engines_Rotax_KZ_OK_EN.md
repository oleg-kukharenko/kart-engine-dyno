# Reference engine characteristics (Rotax / KZ / OK) — EN

> Draft translation — RU (`Reference_engines_Rotax_KZ_OK.md`) is canon. Machine-readable data —
> `engine_reference.json` (single source, language-neutral, NOT duplicated per language).

Single source of factory (optimal) figures by class. Used **both by the emulator** (so the model produces
class-realistic telemetry) **and by the stand in production** (to compare real curves with the class target).

> All figures are **at the crankshaft** (manufacturer/homologation test). The stand measures the **axle** →
> before comparison correct axle→crank with a fixed **η=0.95** (a rough class reference, see
> `01_mechanics/Losses_and_reduction_rationale_EN.md`) and to standard atmosphere (SAE J1349).
> The class-target comparison is a **secondary** reference; primary is relative comparison of an engine
> against itself over time and against others on the **canonical test**.
> **Power/rpm** are sourced (high confidence). **Torque for KZ/OK is an estimate** (verify) — manufacturers
> publish it less often; refine by datasheet/measurement.

## 1. Table (crankshaft)

| Class | Power | at rpm | Torque | at rpm | rpm limit | Gearbox | Confidence |
|---|---|---|---|---|---|---|---|
| **Rotax 125 Senior MAX EVO** | 22 kW / 30 hp | 11,500 | 21 Nm | 9,000 | 14,000 | none (TaG) | high |
| **Rotax 125 Junior MAX EVO** | 17 kW / 23 hp | 8,500 | 19 Nm | 8,500 | 14,000 | none (TaG) | high |
| **Rotax 125 Micro MAX EVO** | 7 kW / 9.5 hp | 7,000 | 10.9 Nm | 6,000 | 12,000 | none (TaG) | high |
| Rotax 125 Mini MAX EVO | — verify | — | — | — | — | none (TaG) | verify |
| Rotax 125 MAX DD2 EVO | 22 kW / 30 hp | 11,500 | ~21 Nm | 9,000 | 13,500 | 2-speed | medium |
| **KZ2** | 39 kW / 52 hp | ~12,000 | ~30 Nm* | ~9,500 | 14,000 | 6-speed | power high / torque estimate |
| **KZ / KZ1** | ~40 kW / 54 hp | ~12,000 | ~31 Nm* | ~9,500 | 14,000 | 6-speed | medium / estimate |
| **OK** | 22 kW / 30 hp | ~14,000 | ~19 Nm* | ~11,500 | 16,000 | none | power medium / estimate |
| **OK-Junior** | 19.5 kW / 26–27 hp | 13,000 | ~17 Nm* | ~11,000 | 14,000 | none | power high / estimate |
| OK-N | ~26 kW / 35 hp | ~14,000 | ~18 Nm* | ~11,500 | 15,000 | none | estimate |

`*` torque is an estimate, verify. Project primary engine — **Rotax 125 Senior** (ADR-G8).

Sources: BRP-Rotax datasheets 2021 (ISO 15550/4106); CIK-FIA; Wikipedia (KZ2, OK-Junior, Original Kart).

## 2. Key caveat: crank vs axle

The stand measures **at the stand shaft after the reduction chain** — not the crank. Power is conserved minus
losses (`η`); torque and rpm transform by the ratio `i`:
`P_eng = P_axle / η`, `n_eng = n_axle · i`, `M_eng = M_axle / (i · η)`.
So only the **crank-corrected** (and atmosphere-corrected) real curve may be compared to the reference.

## 3. Where/how "reference vs reality" is compared (main point for software)

Distinguish **two comparison axes** — never mix them:

**Axis 1 — reality vs CLASS REFERENCE (this file).** Answers "how far from the class ideal" (potential,
tuning quality). Target source — `engine_reference.json` by engine class.

**Axis 2 — reality vs the engine's OWN baseline.** Answers "wear/degradation of this specific engine". Target
source — `engine_baseline` (curves of this engine after rebuild), **not** this file.

The emulator additionally uses the reference as the **"healthy engine"** for simulation (axis 0).

### 3.1 In the emulator (HIL/SIL)
- `firmware/nano-emulator` and `intelligence/plant_model.py` build the engine curve from
  `engine_reference.json` (the `emulator` block: `tmax_nm`, `curve_anchors`) → the emulator emits
  class-realistic telemetry on the **engine** side; the ratio `i` and chain losses give the **axle** side.
- Lets the "reality vs reference" comparison be developed/tested **without hardware**.

### 3.2 In production (stand → comparison)
1. Stand measures the axle (`rpm`, `torque` → `power`).
2. Atmospheric correction of the real run (SAE J1349) — already in the software (Go/Python parity).
3. **axle→crank** correction with a fixed η=0.95, ratio `i` (tooth count).
4. Overlay the corrected curve on the **class reference** from `engine_reference.json` → **% of the factory
   target**, deviation at the power peak, along the torque band, at the peak rpm.
5. Separately — overlay on the **engine baseline** → degradation/wear (`intelligence/health.py`).

### 3.3 Where in the repo (reference consumption map)
| Layer | File/place | How it uses the reference |
|---|---|---|
| Data (single source) | `03_software/intelligence/reference/engine_reference.json` | canonical class figures |
| Features | `intelligence/features/` | tie a run to the engine class (`engine.class`) |
| Crank correction | `intelligence/transmission.py` | axle→crank via `η`, before comparison |
| Compare/health | `intelligence/health.py` | axis 1 (vs class reference) and axis 2 (vs baseline), % and flags |
| Emulator | `firmware/nano-emulator`, `intelligence/plant_model.py` | realistic class curve (`emulator` fields) |
| Dashboard | `dashboard/` | "crank vs factory target" screen (overlay) + "health" (vs baseline) |
| DB | `db/`: `engine` (class), `engine_baseline`, `transmission_map` | class→reference lookup; baseline; η |
| Contracts | `contracts/` | units (kW/Nm/rpm) consistent with the reference |

### 3.4 Units and comparison conditions
- Power — kW (hp for reference), torque — Nm, rpm — rpm. Real runs are atmosphere-corrected (SAE J1349) and
  crank-corrected (η, i) before comparison. Otherwise the comparison is invalid.

## 4. Maintaining the reference
- Edits only in `engine_reference.json` (single source), with a `meta.version` bump and, on a significant
  change, an ADR (as for rules data).
- To refine/complete: Rotax Mini MAX (no figures); KZ/OK torque (currently estimates — replace with
  datasheet/measurement).
- Do not keep a copy of the reference in RU/EN or in the demo stack — one file, referenced from the layers
  (see the RU/EN dedup debt).

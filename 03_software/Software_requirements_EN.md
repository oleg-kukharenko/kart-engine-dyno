# Software refinement requirements — engine-dyno (EN)

> Draft translation — RU (`Software_requirements_EN.md`) is canon.

Detail of Part 4 of the analytics. All changes follow the project ADR discipline (ADR to change decisions,
contract via `contracts/`+tests, features not duplicated in RU/EN or the demo). Format: **what → where → DoD**.

## 0. Prerequisites (tech debt — before extension)
- **RU/EN dedup:** single code + i18n for docs/dashboard only. **DoD:** one copy of firmware/services/
  intelligence; RU/EN only for documentation/dashboard; CI checks for de-sync.
- **Unified CI:** lint+test+build+migrate on PR. **DoD:** green pipeline required for merge.
- **Dashboard canon:** ~~decide repo (Go/Postgres) vs demo (rules/AI)~~ **RESOLVED — variant A** (ADR-0011): the `demo/` cockpit is the product UI, `hostd` (Go) is the source-agnostic DAQ/control backend. **DoD:** ADR
  with the choice and consolidation plan.

## 1. Telemetry contract 2.1 → 2.2
- **What:** add `torque_engine`, `rpm_engine` (2nd channel, backward-compatible).
- **Where:** `contracts/telemetry.md`, `services/internal/protocol` (codec+tests), `contracts/websocket.md`,
  `/api/v1`. New ADR.
- **DoD:** codec encodes/decodes 2.2; old 2.1 frames read; tests green; fields validated at the
  `protocol`/`gateway` boundary (ranges).

## 2. Firmware `firmware/pico-daq/`
- **What:** read engine torque (ADC GP26) + engine rpm (frequency GP1); add to the frame synchronously with
  the shaft.
- **Where:** `main.c` (HAL: ADC, input capture), `pico_daq_core.*` (protocol fields).
- **DoD:** on HIL/emulator the telemetry contains `torque_engine`/`rpm_engine`, synchronous with the shaft;
  loop period does not degrade (see §7).

## 3. Intelligence `intelligence/`
- **`transmission.py`:** axle→crank reduction with a **fixed η=0.95** (`P_eng=P_axle/η`,
  `M_eng=M_axle/(i·η)`, `n_eng=n_axle·i`); no η(n,M) map and no inline RWT420 sensor are built — see
  `01_mechanics/Losses_and_reduction_rationale_EN.md`. **DoD:** the reduction is deterministic, covered by pytest.
- **`health.py`:** wear — baseline vs current, % peak-power drop, trend by engine-hours, anomaly flags
  (torque drop / top-end / low-end / temperature / ragged curve / peak-rpm shift). **DoD:** on baseline+run it
  yields stable degradation metrics and flags; determinism in tests.
- **Class reference targets** — **`engine_reference.json`** (single source, place in
  `intelligence/reference/`; human-readable — `Reference_engines_Rotax_KZ_OK.md`). Used in three places:
  emulator (realistic class curve), axle→crank correction before comparison, "reality vs class reference"
  comparison. **DoD:** comparison of the crank curve vs the class target (% of reference) available to
  analytics; wear computed **separately** from the reference — vs the engine's own baseline.

## 4. Dashboard `dashboard/` (after §0 canon)
- **What:** screens — "crank curves vs factory targets", "engine health" (baseline/trend/flags), "tuning
  session" (jetting/AFR/conditions).
- **DoD:** the operator sees the current curve overlaid on the baseline and on the class target; degradation
  trend by engine-hours; all without a third code copy.

## 5. DB `db/migrations/`
- **What:** `engine` (class/s-n/hours), `engine_baseline` (reference curves), `transmission_map` (fixed η
  + `i`, `method=fixed`), wear fields in run metrics; extend `calibrations` for the torque channel and ratio `i`.
- **DoD:** golang-migrate up/down clean; data written/read; baseline tied to the engine and `i`.

## 6. Calibration `docs/HW_SW_emulator/Stand_calibration.md`
- **What:** procedures — torque-channel calibration (beam); fix `i` (tooth count); reduction to crank uses a
  fixed η=0.95 (no η(n,M) map — see `Losses_and_reduction_rationale_EN.md`). The real core constants
  (K_hx, zero, lever, temp_offset, PID) on the stand (debt #7).
- **DoD:** the procedure is reproducible; constants in the DB; end-to-end verification with a known
  weight/rpm.

## 7. Firmware tech debt (clear before the 2nd-channel load on hardware)
- **What:** bit-bang HX711/MAX31855 holds the loop ~11 ms/tick → PIO/DMA/hardware SPI, move slow reads off the
  hot path; consider period-based RPM at low rpm.
- **DoD:** loop period stable with two channels; safety tests (latch/brake-hold/TC-fault) green.

## 8. Emulator
- **What:** `nano-emulator`/`plant_model.py` — add the engine side and the ratio `i` (dual-channel telemetry
  without hardware).
- **DoD:** SIL/HIL emit synchronous `rpm/torque` (shaft) and `rpm_engine/torque_engine` (engine).

## Priority
§0 (cleanup) → §1 (contract) → §2/§8 (2nd channel in firmware+emulator) → §3 (η + wear analytics)
→ §4/§5 (dashboard+DB) → §7 (remove the loop bottleneck) → §6 (calibration on hardware).

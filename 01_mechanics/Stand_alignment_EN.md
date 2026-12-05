# Engine-dyno stand alignment procedure (EN)

> Draft translation — RU (`Stand_alignment_EN.md`) is canon.

Geometric setup of the engine dyno: station level, engine↔stand-shaft alignment via the chain, torque-sensor
node alignment, trunnion freedom, arm/link geometry. **Alignment is geometry** (setting the nodes); it
precedes **calibration** (signal→physical, `Stand_calibration.md`). Torque is reduced to the crank with a
fixed η=0.95 — see `Losses_and_reduction_rationale_EN.md`. Layout — `Engine_dyno_concept_EN.md`.

Order is mandatory: **geometry (this doc) → signal calibration → η map**. Torque/power curves are valid only
on a correctly aligned stand.

## 1. Equipment
| Tool | Purpose | Requirement |
|---|---|---|
| Level (bubble/electronic) | station level, shaft, arm horizontality / link verticality | ≤0.1 mm/m |
| Dial indicator on stand | coupling/shaft run-out, alignment | 0.01 mm |
| Chain alignment tool (straightedge/laser) | sprocket coplanarity/parallelism | — |
| Feeler gauges | clearances, sprocket coplanarity | — |
| String/laser level | shaft parallelism engine↔stand | — |
| Torque wrench | engine feet, bearings, sprockets | per fastener |
| Vernier/tape | centre distance, lever arm (verify) | ≤0.2 mm over 300 mm |

## 2. Preparation
1. Station on a rigid base, unloaded, fasteners finger-tight.
2. Module B assembled per drawings; UCP208/UCP210 finger-tight.
3. Measurement core on the station; motor unit (carriage) mounted on the station with vibration isolation;
   engine finger-tight on the adapter carriage.
4. Reduction chain and sprockets ready; torque sensor and bellows couplings in place (finger-tight).
5. Cooling off (must not push on the swinging retarder housing during the zero check).

## 3. Alignment sequence

### 3.1 Station level
- Level the station **in two directions** (along and across the axis). Achieve ≤0.1 mm/m with shims/feet.
  Bolt the station to the base. This is the reference for all alignment.
- **Station ~1000–1100 mm carries the measurement core** (stand-shaft axis is the fixed reference); the
  engine is on a separate height-adjustable motor carriage. Working axis is above the plate on the pedestals.

### 3.2 Stand shaft (module B)
- Shaft horizontal (level on journals/shaft). Torque UCP208 evenly; shaft turns freely without axial bind.
- **Reaction lever — VERTICALLY down** (flat in the shaft-axis plane), **load-cell link — HORIZONTAL**
  (bubble level on the link): the cell is loaded along its axis, no rod-end skew. Arm L = 300 ±0.2 is the
  VERTICAL from the shaft axis to the lever pin axis (the horizontal line of action through the ball
  centres of both rod ends); set by welding the flat in place (KED-005 rev.6). Assembled check —
  datum transfer to the bottom shaft generatrix: **L = A + d/2**, d — actual shaft ⌀ (micrometer, ~40.0),
  A — vertical from the bottom generatrix to the pin axis (height gauge/depth rule, nominal **280.0**).
  **The geometry is robust — errors are second order only**: link tilt θ from horizontal — cos θ
  (1° → 0.015 %, a level is enough); horizontal pin misplacement has no first-order effect on the arm.
  The previous tight plumb tolerance is eliminated.
- Check **free swing of the retarder housing** on the UCP210 trunnions: the housing swings easily by hand,
  no binding (bearing friction bypasses the load cell). Arm-to-stator adapter bolts tight, the arm does
  not move when the housing is rocked by hand. Route the **retarder coil supply cable** as a slack
  flexible loop along the swing axis (through the trunnion zone): a stiff lead across the swing is a
  parasitic spring → zero hysteresis. Check: cable connected, rock the housing — the zero returns.
  Recheck the zero periodically — see §3.8.

### 3.3 Crank axis = stand-shaft axis (engine adjustment)
- Stand shaft — **fixed base**; the **engine** is adjusted. Coarse — class adapter; fine — **Tr30 hex screw
  jack** raise/lower the engine so the **crank axis coincides with the stand-shaft axis** (by indicator on
  shafts/coupling). After matching — **clamp the carriage with the clamp collar** (split boss+bolt, +safety)
  — do NOT hold it on the screw. Check: no play/nodding at the crank output (load path is rigid).
- Verify the adjustment did not spoil shaft parallelism / sprocket coplanarity (§3.6).

### 3.4 Engine shaft and shaft parallelism
- Engine on the carriage: its output shaft **horizontal** and **parallel** to the stand shaft (string/laser
  along both, or indicator on generatrices). Parallelism is critical for the chain (skew = chain/sprocket
  wear and a parasitic load).
- Centre distance engine↔stand shaft — per the chain/sprockets (tension set by the tensioner).

### 3.5 Torque-sensor node (high-rpm side)
- Chain: **engine output → bellows coupling → torque sensor → bellows coupling → sprocket z1.**
- **Concentricity** of all elements: run-out by indicator on shafts/couplings ≤ the sensor's tolerance
  (usually hundredths mm). Bellows couplings absorb small misalignment, but set **coarse alignment
  mechanically** (skew kills the sensor and the balance at 16,000 rpm).
- **Balance** the rotating assembly for the actual engine rpm (G2.5 for the high-rpm part). Containment guard
  after alignment.

### 3.6 Chain alignment (sprockets z1 ↔ z2)
Two mandatory checks:
1. **Shaft parallelism** (§3.4) — z1 and z2 axes parallel.
2. **Sprocket coplanarity** — z1 and z2 **in one plane** (tooth faces on one line). Check with a
   straightedge/laser chain-alignment tool on the sprocket faces; axial sprocket offset ≤ 0.3–0.5 mm. An
   axial sprocket shift = chain runs skewed → fast wear and derailment.
- Adjust the axial position of the sprockets (shims/fit) to coplanarity.

### 3.7 Chain tension (roller on the slack branch, AFTER clamping the carriage)
- Tension is set by a **tensioner roller on the slack (unloaded) branch**, **not** by changing centre
  distance — otherwise alignment/height drifts. The roller bracket is on the **station** (z2 side), not on
  the carriage.
- Order: crank axis matched and **carriage clamped** (§3.3) first, then set mid-branch sag to **~1–2 % of
  centre distance** with the tensioner screw; check over the whole revolution (no tight spots — sprocket
  eccentricity). Preload screw-adjustable (repeatability) or spring-loaded automatic.
- Excess tension → UCP208 wear + chain losses (corrupts the η map); too little → whip/derailment. Chain guard
  after tensioning.

### 3.8 Zero and freedom check (before calibration)
- Turn the shaft **by hand / at low rpm**: no run-out, knocking, chain skew, guard rubbing.
- **Torque zero** (HX711 tare) stable: with throttle off / retarder de-energised the counts do not drift
  (checks trunnion freedom and no lever preload). Small zero scatter → geometry OK.
- **Fan acceptance check:** turn the fan on → **torque zero must not shift**. Flow hits the radiator on the
  motor carriage (not the retarder/lever) → no direct effect on the load cell; this check catches an indirect
  effect (carriage micro-play / reflected flow). If the zero drifts — check carriage vibration isolation and
  that the nozzle does not miss the radiator.

### 3.9 Torque-channel calibration with reference weights (R=500 beam)

The cell axis is horizontal while weights pull vertically — so we calibrate with **torque**, via a
calibration beam (B16): flat 40×8×1100, symmetric, ⌀10 notches at **R = 500.0** from the shaft axis,
bolted 2× M10 under the lever adapter plate through spacers. The counts→N·m coefficient absorbs the
working arm L, cell sensitivity and channel gain at once — the working-arm systematics drops out of
the budget.

Procedure: (1) stand in working state — link connected, jam nuts tight, retarder cable connected as a
loop, engine off; free swing per §3.8. (2) Mount the beam, set **horizontal by level** (tilt gives only
cos φ: 1° → 0.015 %). (3) Verify R in place by datum transfer: horizontal from the shaft generatrix to
the notch axis **A_c = 480.0** (R = A_c + d/2), ±0.2 (0.04 %). (4) Tare with the beam on (symmetric —
self-balanced). (5) Steps with class **M1** weights (A31): 5 → 10 → 20 → 30 (→ 40) kg = 24.5 / 49.0 /
98.0 / 147.0 (/ 196.1) N·m; **local g: the `local_gravity` parameter** (set the local value for your site; see the calibration protocol §5.2) — using 9.81 instead of the local value injects a 0.05–0.3 % systematic error, depending on latitude and altitude!
(6) Load AND unload (hysteresis); then move the weights to the opposite side of the beam — second
polarity (cell in compression). (7) Linear regression counts→N·m; acceptance: residuals ≤0.1 % of the
working range, hysteresis ≤0.05 % FS; store coefficient and date in the software config. (8) Recal
after every reassembly/move; then monthly or every ~20 engine-hours — quick check with one 20 kg weight
(98.0 N·m, the Rotax point).

Calibration uncertainty: M1 weights 0.05 % ⊕ R ±0.2 (0.04 %) ⊕ level ⊕ g = **~0.07 %**. Channel budget
with torque calibration: **±0.12 N·m (0.12 %) @100 N·m**, ±0.14 (0.10 %) @145, ±0.17 (0.08 %) @200.

## 4. Tolerances (guides; refine per sensor/chain datasheet)
| Parameter | Tolerance |
|---|---|
| Station level | ≤0.1 mm/m |
| Shaft parallelism engine↔stand | ≤0.1–0.2 mm over length |
| Sprocket coplanarity (axial offset) | ≤0.3–0.5 mm |
| Torque-node coupling/shaft run-out (indicator) | ≤ sensor datasheet (hundredths mm) |
| Chain sag | ~1–2 % of centre distance |
| Lever verticality | ≤0.1 mm/m |
| High-rpm assembly balance | G2.5 |

## 5. Link to calibration
1. **Alignment (this doc)** — geometry set, zero stable.
2. **Signal calibration** (`Stand_calibration.md`) — K_hx, zero, lever, rpm, temperature; fix the ratio `i`
   (tooth count).

Torque is reduced to the crank with a fixed η=0.95 (a rough class reference); no η(n,M) loss map and no
inline RWT420 sensor are built — see `Losses_and_reduction_rationale_EN.md`.

Breaking the order (calibrating on an un-aligned stand) yields false curves — chain skew and trunnion binding
add a parasitic moment.

## 6. Periodicity / re-alignment
Repeat:
- after **re-mounting the engine** or changing the **class adapter** (KZ/OK);
- when changing **sprockets / ratio `i`** (re-do coplanarity + tension);
- after **removing/installing the torque sensor** (coupling concentricity + balance);
- after disassembling shaft/trunnion nodes;
- periodically — zero and chain-tension check (before a run series).

## 7. Safety
- All alignment/tension checks — **without engine drive** (by hand/low rpm).
- Guards (chain + high-rpm containment) fitted **after** alignment and **before** start-up.
- Verify the hardware E-STOP before the first start; retarder-rotor and radiator cooling on.
- Do not stand in the plane of the flywheel and chain during turning.

## 8. Alignment checklist
1. [ ] Station level (two directions), bolted down.
2. [ ] Stand shaft horizontal, free; lever vertical; load cell on the force axis.
3. [ ] Trunnions free (retarder housing swings easily); flow does not push the lever.
4. [ ] Crank axis matched to stand-shaft axis (screw jack) → **carriage clamped**; no nodding.
5. [ ] Engine shaft horizontal and parallel to the stand shaft; centre distance for the chain.
6. [ ] Torque-sensor node concentric (indicator ≤ tol), bellows couplings, assembly balanced.
7. [ ] Sprockets coplanar (axial ≤0.3–0.5 mm) and parallel.
8. [ ] Chain tension via roller on the slack branch (~1–2 %) over the whole revolution; bracket on station;
   guard fitted.
9. [ ] Turn without run-out/knock/skew; torque zero stable (incl. fan on).
10. [ ] Containment guard fitted; E-STOP verified.
11. [ ] Ready for signal calibration → then the η map.

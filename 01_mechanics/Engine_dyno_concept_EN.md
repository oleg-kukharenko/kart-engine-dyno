# Engine_dyno_concept_EN.md — Engine-dyno mechanical concept

> Draft translation — RU (`Engine_dyno_concept_EN.md`) is canon.

Transition hub-dyno → engine-dyno. The measurement core (module B) is fully preserved; around it we build a
rigid rig for the engine on an adjustable unit and a reduction chain. Full rationale — in the analytics doc.

## 1. Removed (kart-specific)
- Module A: kart trolley, frame tie-bars, split clamp on the ⌀50 axle.
- Coupling chain: CV-shaft (2 CV joints), pilot register, CV-joint input flange.
- Height adjustment 900–1300 mm: telescopic legs, Tr30 screw jacks, outriggers, tie-bars. Height is no
  longer variable.

## 2. Preserved (module B — unchanged)
`shaft ⌀40 → flywheel ⌀450×30 → 60-2 trigger wheel → UCP208×2 → [UCP210×2 — Telma AF30-35 — UCP210×2]
→ retarder reaction lever DOWN (pin directly below the axis) → HORIZONTAL link:
rod end (DIN 648-12) — load cell S 100 kg — rod end → hanger bracket on the rail`.
`M = F·L + I·α` (F — axial force on the cell, tension/compression; L = 300 ±0.2 — vertical shaft axis →
pin axis), `P = M·ω`, `I ≈ 0.95`. Same electronics, calibration, software. Node — final layout rev.6
(2026-07-13, see §2.3 and KED-005 rev.6).
All electronics, calibration and software unchanged.

## 2a. Module C (fan) — on the station via vibration mounts (Variant A)
Radiator is on the motor unit (adjustable carriage). The fan sits **on the station** but decoupled:
- **Flow hits the radiator / carburettor intake — on the MOTOR carriage, not the retarder/lever.** The
  reactive thrust of the jet and the incoming flow close onto fan→station and onto the carriage; the
  measurement path (**retarder housing → lever → load cell**) is physically separate — **there is no direct
  "flow → load cell" path**. Aiming the nozzle at the radiator is enough; no special lever shield required.
- **Vibration mounts** (silent-blocks/dampers) between the ⌀600 fan and the station — the main condition
  (cut engine-fan vibration out of the strain path). Mandatory.
- **Small nozzle adjustment ±50…100 mm** (short screw/slides on height and reach). Remove masts/large
  lift/gas struts. Fan YWF-A4S-600S and the ⌀600→rectangular confuser — unchanged.
- **Acceptance check:** turning the fan on **must not shift the torque zero** (checked during alignment).
  It catches only an indirect effect (carriage micro-play under flow, reflected flow).
- Update **drawing and STEP** of module C.

## 3. Added

### 3.1 Station (carries the measurement core) + separate motor unit
- **Station** — rigid base ~1000–1100 mm, **carries the whole measurement core**: shaft ⌀40 on UCP208 +
  flywheel + 60-2 wheel + retarder AF30-35 on UCP210 trunnions + lever + load cell + torque-sensor node +
  sprocket z2/chain. The stand-shaft axis on the station is the **fixed reference**.
- **Motor unit** — a **separate height-adjustable carriage** on the station, carries **only the engine,
  carburettor and radiator** (+ its cooling nearby). Height adjustment brings the crank axis onto the
  stand-shaft axis. There is **no** common "engine+core" plate.
- **Alignment:** the stand shaft is fixed (reference) → raise/lower the motor carriage per class until the
  crank axis coincides with the stand-shaft axis (screw jack + indicator; see §3.2 and the alignment doc).
- **The chain reactive moment closes through the station** (both engine and stand shaft stand on it) → the
  station must be **stiff between the motor-unit seat and the shaft bearings** (ribs/bracing), otherwise the
  chain alignment drifts.
- **Vibration isolation of the motor carriage** from the station (dampers under the engine) — engine
  vibration must not reach the strain path. Bonus: the load cell / strain path is on the station, **not on
  the engine** → vibration does not enter the sensor directly.
- The station is stable (low CoG, wide base) — no outriggers/tie-bars.

### 3.2 Height-adjustable motor unit (on the station; carries only engine+carb+radiator)
Stand shaft — **fixed reference axis**; the **engine** is adjusted to bring the crank axis onto the
stand-shaft axis (crank-axis height above the plate differs for Rotax/KZ/OK).

**Mounting chain (bottom-up):**
`station → [vibration mounts] → unit subframe → carriage on vertical guides → [clamp collar] →
Tr30 screw jack (height) → swappable class foot-adapter → engine's stock feet → engine.`

- **Station → subframe: vibration mounts** (silent-blocks) — engine vibration does not enter the strain
  path. Mount stiffness — for **engine weight + cut-off of the working frequency** (high rpm, 200–270 Hz at
  redline — cut by a relatively stiff mount without losing stability under moment).
- **Carriage on 2 vertical guides** — travels in height. Raised/lowered by a **Tr30 hex screw jack**. **The
  jack holds only the weight during setup, NOT the working load.**
- **Clamp collar on the guides** (split boss + clamp bolt, + safety bolt) — after setting the height the
  carriage is **rigidly clamped**. The engine must not be held "on the screw". Clamp-type chosen for the
  balance of stiffness and ease of height change.
- **Swappable class foot-adapter** on the carriage (Rotax now; KZ/OK — their adapters): sets the coarse axis
  height and the holes for the stock feet. Engine — via stock feet to the adapter.
- **Coarse+fine:** adapter (coarse) + screw jack (fine, by indicator) → **clamp** (rigid). Guides move
  strictly vertically, without drifting shaft parallelism / sprocket coplanarity. Travel range — per class
  axis spread (~30–80 mm, TBD).
- **Short reactive-moment load path:** engine pulls back → carriage → clamp → guides → station. Path short
  and stiff (solid clamp), so the softness of the vibration mounts does not cause "nodding".
- Own carburettor, exhaust (tuned pipe), ignition, fuel, radiator cooling. Throttle actuator (GP0) on the
  butterfly.
- Chain centre distance barely changes with vertical adjustment; the tensioner takes up the difference (§3.3).

**Engine install order:** vibration mounts+subframe → carriage on guides → adapter → engine on stock feet
(finger-tight) → jack: align crank axis to stand-shaft axis (indicator) → **clamp the carriage** →
final-torque the feet → check no play/nodding at the crank output → chain → tension via roller → guard.

### 3.3 Reduction chain with swappable sprockets (mandatory)
- Purpose — **rpm reducer**: engine 11,000–16,000 → stand shaft ≤3,000 rpm. Reason — flywheel ⌀450 cannot
  take high rpm (energy ×25, stress near yield).
- `n_shaft = n_eng / i`, `M_shaft = M_eng · i · η`; ratio `i = z2/z1 ≈ 4–5` (per class).
- **Swappable sprockets** (as on the kart) — pick the operating point and keep the stand shaft in the safe
  range for each class.
- Node: sprocket z1 on the engine shaft (after the torque sensor, see §3.4) → 1/2″ chain → sprocket z2 on
  the stand-shaft input; **tensioner**; chain guard.
- **Chain tension — via a roller on the slack (unloaded) branch** (not by changing centre distance!). Moving
  the engine horizontally for tension is **not allowed** — it would drift alignment/height. Therefore:
  - a **tensioner roller** (idler sprocket on a bearing) presses the **slack branch**; centre distance z1↔z2
    and alignment are **untouched**; the roller takes up slack on height adjustment and chain wear;
  - the **roller bracket is on the station** (z2 side), NOT on the moving carriage → tension is independent
    of the carriage height;
  - preload — **screw-adjustable** (set → lock, for repeatability; option — spring-loaded automatic);
  - **moderate tension**: mid-branch sag ~1–2 % of centre distance. Excess → UCP208 wear + chain losses
    (corrupts the η map); too little → whip/derailment.
- Driving/slack branch direction — per rotation sense (fix on the node drawing).
- ⚠️ `i` per class so that `n_shaft ≤ 3,000` — see `Mechanics_and_calculation_EN.md` (recommended i=5.0).

### 3.4 Inline torque-sensor node (OPTION: η map / arbitration)
- Between the engine output and sprocket z1: coupling → **rotary torque sensor ≥16,000 rpm** → coupling →
  sprocket. Non-contact (e.g. TorqSense ORT 230/240, 50 Nm).
- Sensor stand, bellows couplings for misalignment, assembly balancing **G2.5**, containment guard.
- Sensor is **removable**: fitted for the η calibration, removed for routine runs.
- Gives absolute crank torque/rpm for a **one-off η check** (arbitration/acceptance); routine η is a fixed
  0.95 — no η(n,M) map is built (see `Losses_and_reduction_rationale_EN.md`).

## 4. Safety (revised for high input rpm)
- High-rpm part (engine→sensor→z1) — **containment guard** mandatory.
- Flywheel/retarder stay in their safe range (≤3,000) — the reduction guarantees it.
- Balance the rotating assembly for the actual rpm of each side.
- Hardware E-STOP (cuts ignition and retarder current) — as before.
- Retarder-rotor and engine-radiator cooling; thermal control (MAX31855) with auto load cutback.

## 5. Impact on CAD / drawings
- **Remove from active mechanics:** module A, CV-shaft node, height adjustment. Keep in history/ADR.
- **Design:** the **station** ~1000–1100 mm with the core seat (stiffness between motor unit and shaft
  bearings; vibration isolation of the motor carriage) + the **height-adjustable motor unit** (only
  engine+carb+radiator: guides + Tr30 hex jack + clamp + class foot-adapter), reduction-chain node
  (sprockets/tensioner/guard), torque-sensor stand and couplings, high-rpm containment guard.
- **Rework module C (fan):** on the station via **vibration mounts** + small nozzle travel ±50…100 mm;
  nozzle into the radiator (flow onto the motor carriage, not the lever); fan and confuser unchanged.
  **Update drawing and STEP of module C.**
- **Reissue:** layout views (engine stand on the station instead of the three-module trolley).
- Module B (shaft, flywheel, wheel, retarder, lever, load cell) and its drawings — **unchanged**.

## 6. Decision status (fixed 2026-07-06)
- ✅ Class: **Rotax 125** primary (KZ/OK adaptability) → `i≈4.5–5`.
- ✅ **Measurement core on the station** (fixed reference axis); **separate height-adjustable motor unit**
  (carries only engine+carb+radiator; class adapter + screw jack).
- ✅ **Torque sensor fitted now** (coupling+stand+guard node + 2nd channel GP26/GP1).
- ✅ **hub-dyno removed** (module A/CV-shaft/pilot/height adjust → history).
- ✅ **Station/plate height 1000–1100 mm** — leading dimension (working axis above, on the pedestals).
- ❓ Remaining: dashboard canon (software).

---

# Reduction ratio i, nodes and shaft torque sensor
> Calculations and working dimensions (merged from the separate work-up; kept in the descriptive part).

## 1. Reduction ratio `i` (Rotax 125)

Constraint: **stand shaft ≤ 3,000 rpm** (flywheel ⌀450). Rotax: power peak ~11,500, redline ~14,000.

`n_shaft = n_eng / i`. For the shaft to stay ≤3,000 at redline 14,000 → **i ≥ 4.67**.

| i | shaft @14000 | shaft @11500 (peak) | shaft @9000 (torque) |
|---|---|---|---|
| 4.5 | 3111 ⚠️ | 2556 | 2000 |
| **5.0 (rec.)** | **2800 ✓** | **2300** | 1800 |
| 5.5 | 2545 | 2091 | 1636 |

**Recommended i = 5.0**: shaft 2800 at redline (margin to 3000), 2300 rpm at power peak.

**Swappable sprockets** (chain pitch 1/2″ = 12.7 mm; PCD = p/sin(180/z)):
| z1 (eng.) | z2 (stand) | i | shaft @14000 | z2 ⌀PCD |
|---|---|---|---|---|
| 12 | 60 | 5.00 | 2800 | ⌀243 |
| 11 | 55 | 5.00 | 2800 | ⌀222 |
| 12 | 54 | 4.50 | 3111 | ⌀218 |
| 11 | 60 | 5.45 | 2567 | ⌀243 |
Adjustment range **i = 4.5…5.5** by changing z2 (54…60) at z1=12. z1 ⌀PCD (12T) ≈ ⌀49.

**Core load** at i=5.0: shaft torque `M = Te·i·η ≈ 21·5·0.95 = 100 Nm` → force on the 300 mm lever
`= 333 N ≈ 34 kgf` → **~34 % of scale

**Torque-channel error budget** (scale 100 kgf × 0.300 m = 294 N·m; tare before each run, dead-weight
calibration class M1): cell C3 combined ≤0.02 % FS ≈ ±0.06 N·m; residual zero drift after tare ~±0.03 N·m;
trunnion+rod-end friction hysteresis ~±0.07 N·m (working vibration shakes it out); HX711 electronics
~0.02 % of reading; arm L ±0.2/300 = 0.067 % (systematic); calibration ~0.07 %; link geometry (horizontal by
bubble level): cos θ only, 1° → 0.015 % — negligible. RSS total: **±0.14 N·m
(0.14 %) at 100 N·m** (Rotax point), ±0.18 (0.12 %) at 145 (KZ), ±0.22 (0.11 %) at 200 N·m. **With
TORQUE calibration via the R=500 beam (alignment §3.9)** the working-arm systematics folds into the
coefficient — improving to **±0.12 N·m (0.12 %) @100**, ±0.14 (0.10 %) @145, ±0.17 (0.08 %) @200;
local g (the `local_gravity` parameter, set for your site) is mandatory. In power at
the Rotax peak (24 kW / ~33 hp): **±0.05 hp**; practical stand claim — **±0.25 % of reading** (commercial
engine-dyno class is 0.25–0.5 %). Run-to-run **repeatability** (what matters for wear trends) is better
still, ~0.1 %: systematics of L and calibration do not change between runs; a 1 % peak-power drop is
resolved with ~10× margin. The small forces (34 % of scale) are not a problem — a C3 cell on a 100 kg
scale resolves grams; the practical accuracy limit is **taring discipline and trunnion friction**
(free-swing check — alignment §3.2). Route the **retarder coil supply cable** as a flexible loop along
the swing axis (through the trunnion zone) — a stiff lead across the swing is a parasitic spring on the
stator and a zero-hysteresis source.** of the 100 kg load cell. Good range, with margin for KZ (higher torque).

For **KZ** (torque ~30 Nm, redline ~14,000): i≈4.5–5 keeps the shaft ≤3000, load cell ~43–48 % — within range.

---

## 2. Nodes and working dimensions

### 2.1 Station (carries the measurement core)
- Welded: **2 side rails** (~60×80 tube) at Y=±280 mm, top at **1050 mm**; end cross-members; 4 legs to
  floor; lower frame. Central **opening** between the rails — the flywheel and the retarder bottom hang in it
  (flywheel ⌀450 → axis bottom ~915 mm, below the rail top).
- **Stiffness between the motor-unit seat and the shaft bearings** — ribs/braces (chain reactive moment).
- Casters with lock + adjustable feet. No outriggers/tie-bars.

### 2.2 Stand shaft (reference axis) and bearings
- Shaft ⌀40 (C45 steel), journals under UCP208 induction-hardened, length ~900. As in module B (unchanged).
- **UCP208 ×2** (⌀40) — pedestals on the rails raise the axis to the **working height** (Zc ≈ 1140 mm at the
  P208 head height above the rail). Flywheel ⌀450×30, 60-2 wheel ⌀100 — as in module B.
- **Sprocket z2** (60T, ⌀PCD≈243) on the stand shaft on the chain side, keyed.

### 2.3 Retarder (AF30-35 outline) — as in module B
- Housing **⌀340**, rotor **⌀290** on the shaft. **UCP210 ×2** (trunnions ⌀50) — the housing swings about the
  shaft axis.
- **Torque-measurement node (rev.6, 2026-07-13, KED-005 rev.6 — owner's layout).** The lever hangs
  **vertically down** from the stock BOTTOM stator mounting points (adapter plate 120×140×12, stock M12
  bolts; holes per the actual AF30-35). The ⌀12 pin sits **directly below the shaft axis**, on the
  vertical through it. The measuring link is **horizontal**: rod end DIN 648-12 → **S-type load cell
  100 kg** → rod end → hanger bracket on the station rail (stiff, gusseted).
  - **arm L = 300 ±0.2 mm — the vertical from the shaft axis to the pin axis** (the horizontal line of
    action through the ball centres of both rod ends). `M = F·L`;
  - **geometry is robust — errors are second order only**: link tilt from horizontal gives cos θ
    (1° → 0.015 %, a bubble level is enough); horizontal misplacement of the pin has no first-order
    effect on the arm. The tight plumb tolerance δ ≤ 0.5 mm of the previous layout (0.7 %/° sensitivity
    from the rod end sitting 122 mm above the axis) is eliminated;
  - the link is double-ended (rod ends both sides, M12 jam nuts) — the cell works **in tension and
    compression**, no lift-off or chatter under single-cylinder pulsation (a pure pressing contact
    "lever pushes on the cell" was rejected for exactly that: one polarity, lift-off at tare/starts,
    needs a load button and preload);
  - **how the arm is set and measured** (datum transfer to the bottom shaft generatrix): adapter bolted
    to the stator → the flat set by measuring **A = 280.0 downward from the bottom shaft generatrix**
    (L = A + d/2, d — actual shaft ⌀ by micrometer) → tack → check → weld out; fork hole ⌀12H9 machined
    after welding, in assembly. Assembled check — the same measurement;
  - **the retarder coil cable affects the torque in ANY measuring layout** (its parasitic stiffness adds
    to the stator reaction upstream of the cell) — routing as a flexible loop along the swing axis
    remains mandatory here too;
  - pin ⌀12 with nut. **Verify on the actual AF30-35:** trunnion sleeves (B4) must flange to the STATOR
    (its central body), not to the end faces — the end discs on AF units are rotating rotors;
  - **dead-weight calibration** stays the final check: `M_cal = m·g·0.300` with the weight applied so the
    force goes through the link line.

### 2.4 Motor unit (height-adjustable) — carries only engine+carb+radiator
Mounting chain bottom-up:
`station → vibration mounts → subframe → carriage on guides → clamp collar → Tr30 screw jack → foot-adapter →
stock feet → engine.`
- **Vibration mounts** (4 silent-blocks) between the unit subframe and the station — for engine weight +
  200–270 Hz cut-off; vibration not into the strain path.
- **2 vertical guides** (⌀~40) + carriage plate (~240×340×34). **Tr30 hex screw jack** — height travel
  (**range ~30–80 mm**, refine per Rotax/KZ/OK); the jack holds only the weight during setup.
- **Clamp collar on the guides** (split boss ⌀~68 + clamp bolt M-… + safety) — after setting the height clamp
  rigidly (do not hold on the screw). Short reactive-moment path: carriage→clamp→guides→station.
- **Swappable foot-adapter** of the class (~230×240×26) on the carriage: seat holes under the Rotax stock
  feet (in the model 4 holes ±80 mm as a guide — **modeller to refine to the actual Rotax**). Engine — via
  stock feet.
- Rotax engine (overall ~210×200×250, crank axis at Zc). Carburettor/exhaust/ignition/fuel — own; throttle
  actuator (GP0) on the butterfly. Mass for mount selection: ~12 kg bare / ~23 kg power pack.

### 2.5 Torque-sensor node (high-rpm side)
- Chain: **crank → bellows (membrane) coupling → torque sensor → bellows coupling → z1**.
- **Sensor (selected): TorqSense RWT420** (Sensor Technology, SAW). Non-contact, brushless; **digital output
  RS232 / CANbus / USB** (torque) + pulse speed output; 300 % overload; up to 30,000 rpm. **FSD ~50 Nm**
  (covers Rotax ~21 and KZ ~30 Nm). **Stand** on the carriage, concentricity by indicator, **balance G2.5**,
  **containment guard**. Removable (for η calibration).
- **Integration (variant B — digital to the Pico LEFT pins, no wrapping):** torque via **UART1: RX=GP9**
  (TX=GP4 opt., for sensor config) + GND; engine rpm is **already on GP1** (pulse input, wired earlier). GP26/ADC
  unused. Fallback (analog RWT410): ±10 V → GP26 ADC0 (wire around the board).
- **MAX3232 — PRODUCTION stand ONLY** (the real sensor outputs RS232 ±12 V → MAX3232 → 3.3 V UART GP9). In the
  emulator (HIL) MAX3232 is NOT needed: the Nano drives UART at logic level, use a **5V→3.3V divider** on the
  Nano TX → GP9 line (like rpm/hx_dt/miso).
- **z1** (12T, ⌀PCD≈49) on the sensor/engine output, keyed.

### 2.5a Spec — torque sensor
| Item | Name | Model / parameters | Qty | Price guide | Source |
|---|---|---|---|---|---|
| — | Rotary torque sensor | **TorqSense RWT420**, SAW, non-contact, FSD ~50 Nm, digital RS232/CANbus/USB, ≥16,000 rpm (specify), 300 % overload, TorqView software | 1 | **~$2,000 base (Saelig, 2012) → budget ~$2,500–4,000** for FSD/calibration/couplings | Sensor Technology / Saelig, quote-only |
| — | Bellows (membrane) couplings | to engine shaft and z1, misalignment compensation | 2 | local | — |
| — | RS232↔3.3V level shifter | **MAX3232 — PRODUCTION only** (sensor RS232 → UART1 RX GP9). Not needed in the emulator (5V→3.3V divider on the Nano→Pico UART line) | 1 | ~$3–8 | — |

> 2nd-channel pinout: torque → UART1 (RX=GP9, TX=GP4 opt.) + GND; engine rpm → GP1 (pulse, wired earlier); GP26/ADC unused.
>
> Sensor price is quote-only: the exact figure comes from the Sensor Technology distributor for a specific
> FSD, speed, calibration and couplings. Confirm the FSD↔max-rpm combo (RWT series up to 30,000 rpm on low FSD).

### 2.6 Reduction chain + tensioner
- Chain 1/2″, centre distance z1↔z2 per layout (~230–300 mm), **chain guard**.
- **Tensioner — a roller (idler sprocket on a bearing) on the slack branch**, bracket on the **station**
  (z2 side), preload **screw-adjustable** (option — spring-loaded). **Centre distance unchanged** —
  alignment/height not disturbed; the roller takes up slack on height adjustment and wear.
- Moderate tension: mid-branch sag **~1–2 %** of centre distance (excess → UCP208 wear + losses, corrupts the
  η map; too little → derailment). Fitted AFTER clamping the carriage, BEFORE the guard.

### 2.7 Fan (module C) on the station via vibration mounts
- Axial **⌀600 YWF-A4S-600S** + confuser ⌀600→rect ~250×420 (unchanged). Bracket on the station via
  **vibration mounts** (silent-blocks). Nozzle aimed at the radiator on the carriage. Small nozzle adjustment
  **±50…100 mm** (short screw/slides). Acceptance: the **torque zero does not shift** on switch-on.

---

## 3. Electronics — 2nd channel (production schematic)
`02_electronics/Stand_schematic_EN.png/.svg` extended with the **torque-sensor** block:
- **engine torque** (±10 V) → divider+shift ±10V→0…3.3V → OA buffer → clamp diodes → **GP26 (ADC0)**;
- **engine rpm** (frequency) → pull-up+RC → **GP1** (input capture).
Removable; telemetry contract **2.1→2.2** (`torque_engine`, `rpm_engine`, backward-compatible). Details and
emulator — `Torque_sensor_channel_EN.md`, `Emulator_schematic` (rev.4).

---

## 4. Next
- Modeller: refine `Engine_dyno_assembly.step` (fits, fasteners, real UCP/sensor/engine models).
- Confirm with the owner: height-adjustment range (per actual Rotax/KZ/OK axes); chain centre distance for
  the available space; the specific torque sensor's power/outputs (±10 V / frequency or digital).
- Software: contract 2.2 + 2nd channel in firmware/emulator + η/wear (see `Software_requirements_EN.md`).

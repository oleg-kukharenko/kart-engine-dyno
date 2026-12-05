# Engineering work-up of the engine-dyno (ratio i, nodes, dimensions) — EN

> Draft translation — RU (`Mechanics_and_calculation_EN.md`) is canon.

Working-level work-up for **single-piece production** (own lathe), no ISO/GOST drawing release. These are
guides for "what to turn/weld/buy + key dimensions and fits". 3D — `Engine_dyno_assembly.step` (assembly
blank with real overall dimensions and the retarder AF30-35 outline, for the modeller to refine). Electronics
schematic with the 2nd channel — `02_electronics/Stand_schematic_EN.png/.svg`. Layout/logic — `Engine_dyno_concept_EN.md`.

---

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
`= 333 N ≈ 34 kgf` → **~34 % of scale** of the 100 kg load cell. Good range, with margin for KZ (higher torque).

For **KZ** (torque ~30 Nm, redline ~14,000): i≈4.5–5 keeps the shaft ≤3000, load cell ~43–48 % — within range.

### 1a. All classes (from `03_software/intelligence/reference/engine_reference.json`)

`i_min = redline / 3000`. Recommended `i` — the smallest from the sprocket set that keeps
the shaft ≤ 3000 with ~2–3 % margin. **`i = 5.0` is enough only for redline ≤ 14,000.**

| Class | Redline | i_min | Rec. `i` | Sprockets z1/z2 | Shaft @redline | Shaft @peak |
|---|---|---|---|---|---|---|
| Rotax Senior/Junior MAX EVO | 14,000 | 4.67 | **5.00** | 12/60 | 2800 ✓ | 2300 |
| Rotax DD2 MAX EVO | 13,500 | 4.50 | 5.00 | 12/60 | 2700 ✓ | 2300 |
| Rotax Micro MAX EVO | 12,000 | 4.00 | 5.00 | 12/60 | 2400 ✓ | 1400 |
| KZ1 / KZ2 | 14,000 | 4.67 | 5.00 | 12/60 | 2800 ✓ | 2400 |
| OK-Junior | 14,000 | 4.67 | 5.00 | 12/60 | 2800 ✓ | 2600 |
| **OK-N** | 15,000 | 5.00 | **5.33** | 12/64 | 2814 ✓ | 2627 |
| **OK** | 16,000 | 5.33 | **5.45** | 11/60 | 2936 ✓ | 2569 |

⚠️ **OK (16,000)** and **OK-N (15,000)** at `i = 5.0` give a shaft of **3200 / 3000** rpm —
over the ⌀450 flywheel limit. They need a larger z2 sprocket (`i ≥ 5.33`).
Rotax Mini MAX EVO — redline not set in the reference (`rpm_limit: null`), to be confirmed.

Load cell vs `i` (crank torque ~21 Nm, η = 0.94, 0.3 m lever): `i = 5.0` → 34 % of scale;
`i = 5.45` → 37 %; `i = 6.0` → 40 %. Across the class-selection range the 100 kg cell
works in a comfortable 34–48 %.

Sprocket register: a base set of **z1 = 11 and 12**, **z2 = 60 and 64** covers all classes
(i from 5.00 to 5.82); centre distance and tension via the idler roller, not by swapping z.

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
  shaft axis. Lever **300 mm** down from the housing → rod end (DIN 648-12) → **load cell S 100 kg** on a
  station bracket. Node unchanged (kept from module B).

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
- Chain: **crank → bellows coupling → torque sensor (⌀~70, L~90) → bellows coupling → z1**.
- Sensor ≥16,000 rpm, non-contact, ~50 Nm (TorqSense ORT 230/240 or equivalent). **Stand** on the carriage,
  concentricity by indicator, **balance G2.5**, **containment guard**. Removable (for η calibration).
- **z1** (12T, ⌀PCD≈49) on the sensor/engine output, keyed.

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

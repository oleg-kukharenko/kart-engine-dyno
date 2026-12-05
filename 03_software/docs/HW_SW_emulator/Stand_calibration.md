# Dyno stand calibration procedure (kart engine dyno)

Complete procedure for calibrating the stand's measurement channels, documenting the results and configuring the software.
Stand: direct torque measurement (load cell on the reaction arm), rpm from a 60-2 trigger wheel, temperature by thermocouple.
HW/SW contract and pins — `Stand_real_schematic.md`; calibration constants live in the config, not in code.

---

## 1. Purpose and principle

Calibration brings the channel readings to physical quantities with a specified accuracy and enters the
**calibration constants** into the software. Channels calibrated/verified:

| Channel | What it measures | What we determine | Where it is stored |
|---|---|---|---|
| **Torque** (load cell → HX711) | force on the reaction arm → torque | `K_hx` [counts/N], zero `zero` | config / DB `calibrations` |
| **Reaction arm length L** | geometry | `lever_m` (≈0.300 m) | config |
| **RPM** (60-2 trigger wheel + Hall sensor) | frequency → rpm | `teeth` = 58 (verification) | config |
| **Temperature** (type K thermocouple → MAX31855) | retarder temperature | offset `temp_offset` | config |
| Flywheel **inertia** (for inertia mode) | I·dω/dt | `I` [kg·m²] (≈0.95) | config |
| **Throttle / brake** (PWM outputs) | commands | range/linearity (verification) | — |

Torque is computed directly: **M = F · L**, where F is the force from the load cell and L is the reaction arm length. Power **P = M·ω**
(a derived quantity: if torque and rpm are correct, power is correct).

---

## 2. Equipment (reference standards and fixtures)

| Item | Purpose | Requirement |
|---|---|---|
| **Reference weights**, set 0–70 kg (steps of 5/10/20 kg) | torque calibration (force on the reaction arm) | class **M1** or better, with verification/certificate |
| Hanger/shackle to attach the load to the load-cell point | applying force along the line of action | frictionless, exactly along the loading axis |
| **Tape measure/caliper/CMM** | measuring arm length L | error ≤ 0.2 mm over 300 mm |
| **Reference tachometer** (optical/strobe) | rpm verification | ±0.1 % |
| **Thermocouple calibrator** OR ice bath (0 °C) + boiling water | temperature verification | reference thermometer ±0.2 °C |
| Multimeter | checking the 3.3 V supply, currents | — |
| **Spirit level** | levelling the stand (reaction arm vertical) | bubble/electronic |
| Torque wrench, feeler gauges | tightening, sensor gap ~1 mm | — |
| Laptop with the dashboard / access to the Pico config | entering constants, monitoring telemetry | — |

Traceability: weights and the temperature reference must have a valid verification; record values and certificates in
the report (section 12).

---

## 3. Preparation and conditions

1. **Level the stand** with a spirit level so that the **reaction arm is vertical** and the load-cell force acts along its axis.
2. **Free swing of the retarder housing** on the trunnions (UCP210): the housing swings freely, without sticking;
   bearing friction bypasses the load cell — check by hand that it moves easily.
3. **Switch the airflow off** (radiator fan and rotor blower): the flow must not push on the swinging
   housing — otherwise there is a false force on the reaction arm.
4. **Electronics warm-up** ~15 min (HX711 zero drift decreases after warm-up).
5. Check the 3.3 V sensor supply with a multimeter; star grounding (analog ground separate).
6. Ground the power path of the reaction arm to the carriage (as in operation).
7. Room temperature stable; no vibration on the stand while points are being taken.

---

## 4. Safety

- Torque calibration is done **without rotation** (engine off, retarder de-energised).
- Guards on rotating parts during rpm verification; chain guard in place.
- E-STOP within the operator's reach; during brake verification, rotor airflow and thermal monitoring are on.
- Hang the weights carefully, without jerks; keep the area under the load clear.

---

## 5. Torque calibration (strain path) — the main one

Goal: obtain `K_hx` [counts/N] and the zero `zero`. Force is applied **with known weights at the load-cell point**
(radius L from the shaft axis), in the same direction as the reaction force of the brake in operation.

### 5.1 Zero (tare)
1. Remove all weights; the housing hangs freely.
2. Record the mean HX711 counts over ~10 s (average, e.g. 100 samples) → this is **`zero`**.
3. Repeat 3 times — the spread of the zero characterises noise/drift (should be small).

### 5.2 Weight calibration (span)
1. Hang weights **in ascending order**: 0 → ~20 % → 40 % → 60 % → 80 % → ~100 % of the range
   (working range 130–200 N·m = force 433–667 N ≈ 44–68 kg on a 0.3 m arm; points up to ~70 kg).
2. At each step, after stabilisation, record the mean counts `counts(i)` and the mass `m(i)`.
3. Force: **F(i) = m(i) · g**, where g is the calibration parameter **`local_gravity`** [m/s²] (set the local value
   for your site). It is stored in the strain-channel calibration record (`calibrations.params`) together with `K_hx`, `zero`
   and `lever_m`. Do not substitute the standard 9.81: at different sites g differs from it by 0.05–0.3 %.
   Example calculation from latitude φ and height h above sea level (normal gravity formula + height correction):
   `g ≈ 9.780327 · (1 + 0.0053024·sin²φ − 0.0000058·sin²2φ) − 3.086·10⁻⁶ · h`.
   For φ = 45°, h = 0 m: g ≈ 9.8062 m/s²; for φ = 45°, h = 500 m: g ≈ 9.8047 m/s²
   (9.81 would give +0.05 % here). If a gravity map or reference for the site is available, take the value from there.
4. Then **in descending order** with the same steps — to assess **hysteresis**.
5. Repeat the series **3 times** (repeatability).

### 5.3 Computing the constants
- Linear fit of `counts` vs `F`: `counts = K_hx · F + zero`.
  - **`K_hx`** = slope [counts/N]; **`zero`** = intercept (cross-check with 5.1).
- Quality control:
  - **linearity**: maximum deviation of the points from the line ≤ **0.3 %** of the range (R² ≥ 0.9995);
  - **hysteresis** (up/down difference at one point) ≤ **0.2 %**;
  - **repeatability** of the three series ≤ **0.1 %**.
- If linearity/hysteresis is out of tolerance — check for trunnion sticking, misalignment of the load hanger,
  reaction arm mounting, housing clearance.

### 5.4 Checking arm length L
- Measure the distance from the **shaft axis** to the **axis of the load-cell hole** on the reaction arm: **L = 300 ± 0.2 mm**.
- Enter the actual `lever_m` (e.g. 0.2998). L enters torque linearly — measure it accurately.

### 5.5 Range check
- Working torque 130–200 N·m = 45–68 % of the 100 kg sensor scale — fine (margin at both top and bottom).

---

## 6. RPM channel verification (60-2 trigger wheel + Hall sensor)

RPM is computed exactly from frequency. Physically: 58 teeth/revolution (60-2), mean frequency
`f_mean = 58 · rev/s`, hence **n = f_mean · 60 / 58**. But the firmware measures the **edge-to-edge period**
(instantaneous, not mean frequency): a normal tooth = **1/60** of a revolution, so in the code the divisor =
**60 positions** (`RPM_TEETH_TOTAL`), not the 58 teeth present — otherwise a systematic error of
+60/58 = +3.4 %. The gap (2 missing teeth) gives a 3× period and is discarded because it exceeds
1.6× the previous valid one. Both formulas give the same n; there is no "scale" to calibrate — just **verify**:

1. The physical tooth count of the wheel = 58 (+ a gap of 2). The firmware divides the period by 60 positions.
2. Spin the shaft at several steady speeds; compare **n(stand)** with the **reference tachometer**
   (optical/strobe on a mark on the shaft). Deviation ≤ **0.1 %**.
3. Check **gap** detection (revolution sync): the decoder reliably finds the 60-2 "gap".
4. Check debouncing (RC low-pass filter): no false pulses at idle/under interference.

---

## 7. Temperature calibration (type K thermocouple + MAX31855)

1. **Two reference points:**
   - **0 °C** — junction in an ice bath (melting ice with water);
   - **~100 °C** — boiling water (account for site altitude: the boiling point drops by roughly 1 °C per 300 m, e.g. at ~500 m ≈ **98.3 °C**) **or**
     a dry-block/liquid calibrator with a reference thermometer.
2. Record the channel reading at each point and compare with the reference.
3. If there is a systematic offset — enter **`temp_offset`** (or a 2-point correction
   scale+offset).
4. Note that the type K thermocouple has its own tolerance (±2.2 °C / 0.75 %), the MAX31855 cold junction ±2 °C.
   This is sufficient for **retarder thermal protection**; for precise measurements use a calibrator.

---

## 8. Determining flywheel inertia I (option — for inertia mode)

> Not part of the baseline approach (decision 2026-07-28): the main test is the **canonical test** (controlled
> regimes, the brake holds the load), where the stand's inertia is constant and cancels out in relative comparisons;
> an exact `I` is not required. The section is kept in case inertia mode is needed separately.
> See `01_mechanics/Losses_and_reduction_rationale_EN.md`.

Needed for the "inertia sweep" mode (brake off, **P = I·ω·α**).

- Calculated: flywheel ⌀450×30 steel + rotor → **I ≈ 0.95 kg·m²** (starting value of `I`).
- **Verification by applying a known torque:** apply a **known**
  braking torque `M_set` (from the calibrated load cell) to the freely rotating shaft and measure the deceleration `α = dω/dt`.
  Then **I = M_set / α** (accounting for the friction torque measured by a separate no-load coast-down).
- Cross-check: in steady state `P = M·ω` (load cell) and in inertia mode `P = I·ω·α` must agree within
  **±2–3 %** — this is an end-to-end check of I and the strain path.

---

## 9. Verification of the control channels (throttle, brake)

- **Throttle (GP0):** check that the 0–100 % command corresponds to the full actuator travel (mechanical end stops), linearity.
- **Brake (GP2):** check retarder coil current vs command (via a shunt/current sensor), absence of
  "sticking", operation of the automatic cutback on overheating.
- This is not a metrological calibration of a measurement but a check of the actuator paths.

---

## 10. End-to-end verification (after entering the constants)

1. Hang a **check weight** (not from the calibration set) → torque on the dashboard = `m·g·L` within ±1 %.
2. Spin up to a known speed (by strobe) → rpm on the dashboard matches.
3. Heat the thermocouple / immerse it in a reference point → temperature on the dashboard matches.
4. Check that **power** = `M·ω` is recomputed correctly (check point).
5. Set the torque "zero" before every run (tare) — compensates for drift/trunnion friction.

---

## 11. Accuracy and error sources

| Channel | Expected accuracy | Main error sources |
|---|---|---|
| Torque (steady state) | ~±1 % | weight accuracy (use M1), arm length L, **trunnion friction** (re-tare), **airflow on the housing**, HX711 noise (average), zero drift (warm-up) |
| RPM | ~0.1 % | tooth count, false pulses (debouncing) |
| Power (steady state) | ~±1 % | product of torque and rpm |
| Power (sweep/inertia) | ~±2–3 % | accuracy of I, measurement of α |
| Temperature | ±2–3 °C | type K thermocouple tolerance + cold junction (sufficient for thermal protection) |

Critical for torque: trunnions free (friction bypasses the load cell), airflow **does not push** on the housing, regular
"zero" checks, accurate arm length, averaging, warm-up.

---

## 12. Reporting the results (calibration report)

Create a **report** (one per calibration), store it in the DB and in the project archive. Template:

```
DYNO STAND CALIBRATION REPORT
Date: __________   Operator: __________   Stand (S/N): __________
Conditions: room t° ___°C, humidity ___%
Standards (verified): weights class ___ (cert. No.___), temperature reference (cert. No.___), tachometer (cert. No.___)

TORQUE:
 zero = ______ counts (mean of 3)
 Points (F, counts): 0/__, 196/__, 392/__, 588/__, 686 N/__
 K_hx = ______ counts/N   R² = ______   hysteresis = ___%   repeatability = ___%
 Arm L = ______ mm
RPM: teeth=58; verified at n=____, ____, ____ rpm, deviation ___%
TEMPERATURE: 0°C → ____ ; ref.2 ____°C → ____ ; temp_offset = ____
INERTIA: I = ______ kg·m² (method: ________)
Conclusion: pass/fail. Signatures: ____________
```

- All numeric results are entered into the DB, table **`calibrations`** (`k_hx`, `zero_cnt`, `lever_m`,
  `teeth`, + when extended `temp_offset`, `inertia`), with the date — see `03_software/db/schema.sql`.
- Attach a scan/copy of the report to the run (link to `runs`).

---

## 13. Software configuration (entering the constants)

Constants are **config, not code**. Procedure:

1. Enter the values into the Pico configuration (or into a `calibrations` record in the DB, from which the service passes them to the Pico):
   - `K_hx` [counts/N], `zero` [counts], `lever_m` = 0.300 m, `teeth` = 58, `temp_offset`, `I` = 0.95.
2. Apply (firmware restart / update of the active calibration via the dashboard).
3. Telemetry is then computed as follows:
   - `F = (counts − zero) / K_hx`; `torque_Nm = F · lever_m`;
   - `rpm = f · 60 / teeth`; `ω = rpm·2π/60`; `power_kW = torque_Nm · ω / 1000`;
   - `temp_C = raw·0.25 + temp_offset`.
4. **Before every run** — tare the torque zero (the "zero" button on the dashboard): removes drift and
   trunnion friction at that moment.
5. Check the `stand/<id>/telemetry` telemetry (section 10): values are correct and in the right units.

> The same `K_hx`, `lever_m`, `teeth` apply both to the real stand and to the emulator (there they are model
> values). The software and protocol do not change — only the constants do.

---

## 14. Recalibration interval and triggers

Recalibrate:
- after **disassembly/reassembly** of the strain assembly, replacement of the sensor, reaction arm or trunnions;
- on **zero drift** or a check-weight discrepancy > 1 %;
- **periodically** (e.g. once per season) and when operating conditions change;
- temperature — when the thermocouple/amplifier is replaced;
- inertia — when the flywheel/rotor is changed.

Zero tare — **before every run** (this is not a full calibration, just zeroing).

---

## 15. Calibration checklist

1. [ ] Levelled, reaction arm vertical, trunnions free, airflow off, 15 min warm-up.
2. [ ] Torque: zero → weights up/down ×3 → K_hx, zero, linearity/hysteresis/repeatability within tolerance.
3. [ ] Arm length L measured and entered.
4. [ ] RPM: teeth=58, strobe verification ≤0.1 %.
5. [ ] Temperature: 0 °C and a reference point, temp_offset.
6. [ ] Inertia I (if inertia mode is needed).
7. [ ] Throttle/brake — actuator path verification.
8. [ ] Constants entered into the software, telemetry checked end-to-end with a weight.
9. [ ] Report completed, entered into the DB and archive.

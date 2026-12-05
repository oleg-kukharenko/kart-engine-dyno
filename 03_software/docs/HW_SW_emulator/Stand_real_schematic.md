# Stand_real_schematic.md — dyno stand: electrical circuit and interface circuitry

Description of the stand's electrical circuit (`02_electronics/Stand_schematic_EN.png/.svg`). Real HX711 and MAX31855
sensors, the rpm sensor, and the actuators (throttle, retarder, ignition) with their interface circuitry.

> **Main principle.** The **same Pico pins with the same functions** are used as in the emulator
> (`02_electronics/Emulator_schematic_EN` / `Stand_HIL_schematic.md`). Therefore **the Pico firmware and the whole upper level
> (Wi-Fi/MQTT, processing, rpm PID, telemetry, dashboard) are identical** in production and in emulation.
> To the Pico the real stand and the emulator are **indistinguishable**. ONLY the pin interface circuitry
> differs: instead of the Nano there are real sensors and actuators. Develop and verify on the emulator →
> deploy without code changes.

---

## 1. What is the same, what differs

| Level | Emulator (Nano) | Production stand | Same? |
|---|---|---|---|
| Pico pins and their functions | GP0/2/3/5/6/7/8/10/12 | the same | **yes** |
| Pico firmware (HX711/MAX/rpm reading, PWM outputs, PID) | — | the same | **yes (code)** |
| Wi-Fi/MQTT, topics, telemetry, dashboard | — | the same | **yes** |
| Calibration **constants** (K_hx, zero, rpm scale, temperature) | model values | from the real hardware (calibration) | values differ, same code |
| Pin interface circuitry | Nano (5 V) + dividers/RC | real sensors/actuators | **no (that is the whole difference)** |

An important consequence for voltage levels: in the emulator the dividers were there because the Nano is 5 V.
In production the data sensors are **3.3 V** (see below), so their lines go to the Pico **directly, without dividers**.

---

## 2. Pin map — the same functions as in `Stand_HIL_schematic.md`

| Signal | Pico | Pico dir. | Connected to | Level | Interface circuitry |
|---|---|---|---|---|---|
| throttle | GP0 | OUTPUT PWM | throttle actuator driver | 3.3 V | LPF R 4.7k/C 10µF + op-amp buffer |
| brake | GP2 | OUTPUT PWM | retarder current driver | 3.3 V | opto gate driver → MOSFET |
| rpm | GP3 | INPUT capture | Hall sensor (60-2 trigger wheel) | 3.3 V | pull-up to 3V3 + RC debounce |
| run/ign | GP5 | OUTPUT digital | ignition relay | 3.3 V | opto → switch → relay |
| hx_sek (SCK) | GP6 | OUTPUT digital | HX711 PD_SCK | 3.3 V | **direct** |
| spi_sek (SCK) | GP7 | OUTPUT digital | MAX31855 SCK | 3.3 V | **direct** |
| max_cs (CS) | GP10 | OUTPUT digital | MAX31855 CS | 3.3 V | **direct** |
| hx_dt (DOUT) | GP8 | INPUT digital | HX711 DOUT | 3.3 V | **direct (no divider needed)** |
| miso (SO) | GP12 | INPUT digital | MAX31855 SO | 3.3 V | **direct (no divider needed)** |
| GND | GND | — | common ground (star) | 0 V | — |

HX711 and MAX31855 are read with a **software bit-bang protocol**, clock ≤ ~1 MHz (the RP2040 hardware SPI
does not map onto these pins — see `Stand_HIL_schematic.md` §4). The read code is the same as in emulation.

---

## 3. Inputs (sensors) — interface circuitry

### 3.1 Torque: S-type 100 kg load cell → HX711 (GP6 clock, GP8 data)
- S-type 100 kg load cell, 4 wires: **E+ (excitation+), E−, A+ (signal+), A−** → to the HX711.
- Power the HX711 from **3.3 V** (Pico 3V3, clean analog branch), common analog GND. Decoupling 0.1 µF.
- **DOUT (3.3 V) → GP8 directly; PD_SCK ← GP6 directly.** NO divider needed (3.3 V source).
- Calibration: use a weight of known mass to determine `K_hx` [counts/N] and the zero; enter them into the
  Pico config (the same parameter as in `Stand_HIL_schematic.md`; same code, real value).
- Option: for a larger signal, power the HX711 from 5 V — then DOUT is 5 V and a divider is needed on GP8
  (as in the emulator). Default — 3.3 V, direct.

### 3.2 Retarder temperature: type K thermocouple → MAX31855 (GP7 clock, GP10 CS, GP12 data)
- MAX31855 — **3.3 V only** (3.0–3.6 V). Type K thermocouple → T+/T−. Decoupling 0.1 µF. Cold junction is on-chip.
- **SCK ← GP7, CS ← GP10, SO → GP12 — all direct** (3.3 V part, no dividers needed).
- Run the thermocouple as a shielded/twisted pair from the retarder housing; place the chip near the Pico,
  not at the hot assembly.

### 3.3 rpm: 60-2 trigger wheel + Hall sensor (GP3)

**Input-node topology (important — all elements are connected in series in a single chain):**

```
3V3 ──[ Rpu 4.7k ]──┬───[ Rs 1k ]──┬─── GP3
                    │               │
              Hall OUT (o.c.)     C 1n
                                    │
                                   GND
```

- **60-2 trigger wheel** on the stand shaft + **Hall sensor**. OUT is open collector (NPN): it does not
  output a voltage itself, it only pulls to ground when a tooth passes.
- **`Rpu` 4.7k — pull-up to 3V3.** Node A (Hall OUT) sits at 3.3 V; on a tooth the Hall sensor pulls it to 0.
  This way the line level is set by 3.3 V (not by the sensor supply), which is safe for the Pico.
- **Debounce = RC low-pass filter:** the series **`Rs` 1k** + **`C` 1 nF to ground** (node B → GP3) form a
  first-order LPF. Purpose — suppress short spark/EM interference (ignition, power stage).
  - time constant `τ = Rs·C = 1kOhm·1nF = 1 µs`; cutoff `fc = 1/(2π·Rs·C) ≈ 159 kHz`.
  - the useful 60-2 signal at maximum rpm: `f = 58·rpm/60 ≈ 2.7 kHz` (≪ fc) — passes undistorted;
  - glitches shorter than ~1 µs are suppressed. Values may be raised to `C 4.7–10 nF` for more filtering
    (cutoff 16–34 kHz, still ≫ 3 kHz) if pickup is strong.

**Sensor specification (module on the schematic):**
- type: **gear-tooth Hall sensor** for the 60-2 wheel (metal teeth);
- output: **NPN, open collector** (mandatory — for the pull-up to 3.3 V);
- supply: **5–24 V** (per datasheet, separate from the 3.3 V logic);
- operating frequency: **up to ~15 kHz** (margin over the working ~3 kHz), air gap to the tooth ~1 mm;
- example: **Honeywell 1GT101DC** or equivalent.
- If the sensor has a **push-pull 5 V output** (not o.c.) — instead of the pull-up fit a 5→3.3 V divider or
  a 74LVC1G buffer; the open-collector variant is preferred.

Unlike the emulator (where there was a divider on the digital rpm line from the 5 V Nano), here it is
**Hall + pull-up + debounce**. To the Pico the signal is the same: 60-2 pulses, 0…3.3 V, on the same GP3 — the code does not change.

---

## 4. Outputs (actuators) — interface circuitry

### 4.1 Throttle: GP0 (PWM) → throttle actuator
- GP0 PWM → **LPF R 4.7k / C 10µF** (τ≈47 ms) → DC 0–3.3 V → **op-amp buffer** (rail-to-rail;
  scaled to 0–5/0–10 V for the driver input if needed) → linear throttle actuator driver.
- If the actuator accepts PWM/servo directly — feed PWM from GP0 without the LPF (the pin function is the same — PWM output).

### 4.2 Load: GP2 (PWM) → retarder coil current
- GP2 PWM → **opto-isolated gate driver** → **N-channel power MOSFET** (low-side switch) →
  retarder coils on a **separate 12–24 V PSU**.
- **A flyback diode across the coil is mandatory** (inductive load). Optional **shunt `Rsh`** for current
  feedback (into the Pico ADC or into the driver). Keep the power ground separate; join it with the logic
  ground at a single point.
- Galvanic isolation of the PWM is mandatory (power-stage noise must not reach the Pico / load-cell path).

### 4.3 Ignition/run: GP5 (digital) → relay
- GP5 → **opto + switch** → relay coil (flyback diode) → relay contacts in the ignition circuit (kill/enable).
- Isolation from the ignition system is mandatory (it is noisy).

---

## 5. Power and ground

- **USB 5 V → Pico**; **Pico 3V3 out → sensors** (HX711, MAX31855) — clean branch.
- **5/12 V** — Hall sensor supply (per datasheet).
- **12–24 V high-current, SEPARATE PSU** — retarder coils (via the MOSFET). Not from the logic supply.
- **Star ground:** the analog ground of the load-cell path (load cell/HX711) on its own trace, the retarder
  power ground separately, joined at **a single point** (minimize interference in the strain signal).
- Isolation: opto on the retarder PWM and on the ignition; flyback diodes on the retarder coil and relay.

---

## 6. Safety

- **Hardware E-STOP** — cuts retarder power and the ignition circuit **independently of the Pico** (not via software).
- Flyback diodes on all inductances (retarder coils, relay).
- Opto-isolation of the power stage/ignition from the logic and the load-cell path.
- Guards over rotating parts (shaft, chain drive, flywheel, retarder). The retarder gets hot — thermal monitoring
  (MAX31855) with automatic load release in software + hardware E-stop.

---

## 7. Interface-circuitry BOM (excluding sensors/actuators)

| Item | Purpose | Value/type | Qty |
|---|---|---|---|
| R1,R2 | throttle/brake LPF (if PWM→analog) | 4.7 kOhm | 2 |
| C1,C2 | throttle/brake LPF | 10 µF | 2 |
| Op-amp | throttle buffer | rail-to-rail (e.g. MCP6002) | 1 |
| Rpu | Hall pull-up | 4.7 kOhm to 3V3 | 1 |
| Rs,C | Hall debounce | 1 kOhm + 1 nF | 1 set |
| Opto gate driver | retarder PWM isolation | e.g. TLP250/equivalent | 1 |
| MOSFET | retarder coil switch | N-ch., rated for retarder current/voltage | 1 |
| Flyback diode (retarder) | coil back-EMF suppression | fast, rated for current | 1 |
| Rsh | current sensing (opt.) | shunt rated for current | 1 |
| Opto + relay | ignition | opto + relay + switch | 1 set |
| Flyback diode (relay) | relay suppression | 1N4148/1N4007 | 1 |
| Decoupling | HX711, MAX31855 | 0.1 µF | 2+ |
| E-STOP | emergency cut-off | mushroom button + contacts | 1 |

---

## 8. Link to the upper level (identical to emulation)

The Pico reads the real sensors with the same functions as the emulated ones, computes torque/power/rpm/temperature,
holds rpm with the PID (drives `brake`), and publishes telemetry to the dashboard over MQTT — **the topic scheme
and format from `Stand_HIL_schematic.md` §7 are unchanged**:
- `stand/<id>/telemetry`: `{rpm, torque_Nm, power_kW, temp_C, throttle_pct, brake_pct, state}`
- `stand/<id>/cmd`: `{throttle_pct, target_rpm|brake_pct, run, mode}`

The only thing tuned to the real hardware is the **calibration constants** (load-cell K_hx and zero,
rpm scale = 58 teeth, temperature correction): this is config, not code. The dashboard and protocol do not change.

## 9. Checklist for moving from the emulator to the stand

1. Do **not change** the Pico firmware (the same as on the emulator).
2. Remove the Nano and its interface circuitry (dividers/RC for the Nano).
3. Connect the sensors: HX711 (3.3 V, direct), MAX31855 (3.3 V, direct), Hall (pull-up + debounce).
4. Connect the actuators: throttle (LPF + buffer → actuator), retarder (opto → MOSFET → coils + flyback), ignition relay.
5. Separate power supplies + star ground + E-stop.
6. Calibrate: load cell with a weight (K_hx, zero), check rpm against the 60-2 wheel, temperature via the MAX31855.
7. Start MQTT — the dashboard receives the same telemetry as on the emulator, but from the real stand.

# Kart Engine Dynamometer — User Manual

**Applies to:** Rotax 125 MAX, KZ, OK karting engines
**Revision:** 2026-07 (engine-dyno, ADR-G8)
**Language:** English (authoritative source for the engineering hand-off)

This manual covers the whole stand: mechanics, electrics, electronics, software,
deployment & start-up, and calibration (taring). It is written for the engineers
who assemble, commission, and operate the dynamometer. Where a value depends on
your specific kart or a purchased part, it is called out explicitly.

---

## 1. System Overview

The ROTAX_KZ_OK dynamometer is an **engine dyno** — a motor test bench (pivot
ADR-G8 from the earlier hub-dyno). The engine is mounted on a plate and drives the
measurement core through a **reduction chain** (i = 5.0 for redlines up to 14,000 rpm, 5.33–5.45 for OK-N/OK; swappable sprockets, §2.2):
`engine → chain → shaft → flywheel → 60‑2 trigger wheel → eddy-current retarder →
load cell`. The retarder body swings free and its reaction torque is read by a load
cell on a lever arm; a flywheel adds inertia; shaft RPM comes from a 60‑2 wheel.

**Measurement principle.** The stand measures the **shaft** side, then corrects to
the **crank**: `n_crank = n_shaft·i`, `M_crank = M_shaft·i·η` with a **fixed η = 0.95**
(a nominal ~5 % loss), used only as a rough reference against the factory class figure —
see `01_mechanics/Losses_and_reduction_rationale_EN.md`.
- `P = M·ω` (shaft torque × angular speed).
- The primary diagnostic is a **repeatable canonical test** — a fixed multi-minute,
  multi-regime program run identically on every engine — comparing an engine against
  itself over time and against the team's other engines. The stand's inertia and losses
  are constant and cancel in relative comparison, so absolute accuracy is not required.

**Second measurement channel (contract 2.2, optional).** The DAQ is wired for an
**engine-side channel** — engine torque (from an inline crank-side sensor over UART)
and engine RPM — kept as an **option** for one-off arbitration/acceptance. Routine crank
power/torque (vs the class reference and the engine's own baseline) is derived from the
shaft channel with the fixed η above; the inline sensor is not required.

**Main assemblies (§2):**
- **Station — measurement core:** shaft, flywheel, 60-2 trigger wheel, retarder on
  trunnions, reaction lever + load cell, chain sprocket z2 and tensioner, DAQ. Its shaft
  axis is the fixed reference.
- **Motor unit:** height-adjustable carriage on the station, carries only the engine,
  carburettor and radiator; class foot-adapter + screw jack + clamp.
- **Cooling (module C):** ⌀600 axial fan + confuser on the station, on vibration mounts,
  aimed at the engine radiator; separate blower for the retarder rotor.

**Control & data philosophy (end-to-end principle):** the *same* firmware,
backend, and dashboard run on the real stand and on the hardware-in-the-loop
(HIL) emulator. Only the wiring and the calibration constants change. The fast
RPM control loop runs entirely **on the Pico**, independent of WiFi/MQTT.

---

## 2. Mechanics

The stand is an **engine dyno**: the engine is taken off the kart, mounted on a
height-adjustable motor unit and drives the stand shaft through a reduction chain.
The measurement core (shaft, flywheel, 60-2 wheel, retarder on trunnions, reaction
lever, load cell) sits on a rigid station; its shaft axis is the fixed reference.
Sources: `01_mechanics/Engine_dyno_concept_EN.md`, `01_mechanics/BOM_and_fabrication_EN.md`,
`01_mechanics/Mechanics_and_calculation_EN.md`.

### 2.1 Layout and kinematic chain (X = stand-shaft axis)
```
Engine (stock feet) → class foot-adapter → carriage on 2 vertical guides
  → crank output → sprocket z1 → 1/2" chain (08B-1) → sprocket z2 on the stand shaft
Stand shaft ⌀40 → flywheel ⌀450×30 → 60-2 trigger wheel ⌀100 → UCP208 ×2
  → [UCP210 trunnion ×2 — RETARDER Telma AF30-35 — UCP210 trunnion ×2]
  → reaction lever DOWN, pin directly below the shaft axis, L = 300 ±0.2 mm
  → HORIZONTAL link: rod end DIN 648-12 → S-type load cell 100 kg → rod end
  → hanger bracket on the station rail
```
`M_shaft = F·L` (+ `I·α` in the inertial mode, `I ≈ 0.95 kg·m²`), `P = M·ω`;
crank side: `n_crank = n_shaft·i`, `M_crank = M_shaft/(i·η)`, `η = 0.95` fixed.

**Station** (weldment, rails 60×80 at Y = ±280 mm, top at 1050 mm, casters with
locks + adjustable feet) carries the whole measurement core and the chain
tensioner. The flywheel and the bottom of the retarder hang in the opening between
the rails; the shaft axis is at ≈1140 mm. The station is stiff between the motor-unit
seat and the shaft bearings, because the chain reaction closes through it. No
outriggers or tie-downs are needed.

### 2.2 Reduction ratio per class
The stand shaft must stay **≤ 3,000 rpm** (flywheel ⌀450). `i ≥ redline / 3000`;
the ratio is set by swapping sprockets (1/2" pitch).

| Class | Redline, rpm | i | z1/z2 | Shaft at redline, rpm |
|---|---|---|---|---|
| Rotax Senior/Junior MAX EVO | 14,000 | 5.00 | 12/60 | 2,800 |
| Rotax DD2 MAX EVO | 13,500 | 5.00 | 12/60 | 2,700 |
| Rotax Micro MAX EVO | 12,000 | 5.00 | 12/60 | 2,400 |
| KZ1 / KZ2 | 14,000 | 5.00 | 12/60 | 2,800 |
| OK-Junior | 14,000 | 5.00 | 12/60 | 2,800 |
| OK-N | 15,000 | 5.33 | 12/64 | 2,814 |
| OK | 16,000 | 5.45 | 11/60 | 2,936 |

⚠️ **i = 5.0 is enough only up to a 14,000 rpm redline.** OK-N and OK on 12/60 would
spin the shaft to 3,000 / 3,200 rpm — fit the larger ratio first. Rotax Mini MAX EVO:
redline not set in the reference data, confirm before running.

**Load-cell working point.** Rotax: ~21 N·m at the crank → `21·5·0.95 ≈ 100 N·m` on the
shaft → 333 N ≈ 34 kgf on the 300 mm lever ≈ 34 % of the 100 kg scale. Across the
classes the cell works at about **34–48 %** of scale. Design error budget of the torque
channel after calibration: ≈ ±0.14 N·m at 100 N·m (±0.12 N·m with torque calibration
through the R = 500 beam); run-to-run repeatability ≈ 0.1 %.

### 2.3 Key components
| Component | Spec | BOM |
|---|---|---|
| Retarder (absorber) | **Telma AF30-35** axial; ~89 kW, 350 N·m, ~58 kg; housing ⌀340 swings on trunnions | A1 |
| Shaft bearings | UCP208 (⌀40) ×2 | A3 |
| Trunnion bearings | UCP210 (⌀50) ×2 on trunnion sleeves ⌀56/⌀44 around the ⌀40 shaft | A4, B4 |
| Load cell | S-type **100 kg**, OIML C3, tension + compression, M12 (e.g. PT 40M0100T000XXX) → HX711 | A5, A6 |
| Rod ends | DIN 648-12 (M12) ×2, both ends of the link | A7 |
| Stand shaft | ⌀40, C45 steel, L ≈ 900; ⌀40k6 journals; keyways for flywheel, wheel, z2, rotor | B1 |
| Flywheel | ⌀450×30, ⌀40H7 + key, balanced G6.3, `I ≈ 0.95 kg·m²` | B2 |
| Trigger wheel | 60-2, ⌀100; Hall sensor 1GT101DC, gap ~1 mm | A11, A9 |
| Reaction lever | welded, hangs DOWN from the stator's bottom mounting points; pin below the axis; L = 300 ±0.2 (KED-005 rev.6) | B3 |
| Load-cell bracket | hanger plate on the rail inner face + gussets; link horizontal at the pin height | B11 |
| Chain and sprockets | 08B-1 chain; z1 = 12T (11T for OK); z2 = 60T (64T for OK-N) | A12–A15 |
| Chain tensioner | idler sprocket on the slack branch, bracket on the station, screw-adjusted | A16, B12 |
| Motor unit | vibration mounts → subframe → carriage on ⌀40 guides with split clamps → Tr30 jack → class foot-adapter | A19, A21, A22, B6–B9 |
| Throttle actuator | linear, 50–100 mm stroke, 12 V, on the butterfly (GP0) | A23 |
| E-STOP | 22 mm mushroom, NC; breaks ignition and retarder current | A24 |
| Cooling | axial fan ⌀600 YWF-A4S-600S on vibration mounts; retarder-rotor blower | A18, A20, A25 |

Purchased-part budget (base build): ~$1.5–3k. Telma is quote-only through a distributor.

### 2.4 Motor unit: height alignment and engine installation
The stand shaft is the fixed reference; the **engine** is moved so that its crank axis
meets the shaft axis (crank height above the feet differs for Rotax / KZ / OK).

`station → vibration mounts → subframe → carriage on 2 vertical guides → split clamp
collars → Tr30 screw jack → class foot-adapter → stock engine feet → engine`

- The **adapter** gives the coarse height, the **screw jack** the fine height (by dial
  indicator), then the carriage is **clamped** on the guides. The jack holds only the
  weight during setup, **never the working load**.
- Vibration mounts keep engine vibration (200–270 Hz at redline) out of the strain path;
  the reaction path engine → carriage → clamp → guides → station stays short and stiff.

**Install order:**
1. Fit the class foot-adapter; set the engine on its stock feet, bolts finger-tight.
2. With the jack, bring the crank axis onto the stand-shaft axis (dial indicator).
3. **Clamp the carriage**; torque the feet; check there is no play or nodding at the crank output.
4. Fit z1 for the class (§2.2), the chain, then tension with the idler (§2.5).
5. Fit **all guards** (chain, flywheel, high-rpm zone) before any start.

### 2.5 Chain and tension
- Tension **only with the idler on the slack branch**; never by moving the engine
  (that would lose the alignment). The idler bracket is on the station, so tension does
  not depend on the carriage height.
- Moderate tension: mid-branch sag ~1–2 % of the centre distance. Too tight wears UCP208
  and adds chain loss; too slack lets the chain whip or jump.
- After a ratio change, re-check sprocket coplanarity and tension.

### 2.6 Cooling (module C)
- The ⌀600 fan stands on the station on **vibration mounts**, with a ⌀600 → rectangular
  confuser and ±50…100 mm nozzle adjustment. The flow goes to the **engine radiator /
  carburettor intake on the motor carriage**, not onto the retarder or the lever, so
  there is no direct flow → load-cell path.
- **Acceptance:** switching the fan on must not shift the torque zero (checked during
  alignment).
- The retarder rotor has its own blower; MAX31855 temperature control cuts the load back
  automatically above the limit.

### 2.7 Option: inline torque sensor (η check / arbitration)
Not part of the base build. Between the crank output and z1: bellows coupling →
rotary torque sensor (e.g. TorqSense RWT420, ~50 N·m, ≥16,000 rpm) → bellows coupling →
z1, on its own stand, balanced to G2.5, under a containment guard. It is fitted only for a
one-off η check or arbitration; routine runs use the fixed η = 0.95. The 2nd channel
(pins, firmware, telemetry contract 2.2) is already wired. See
`01_mechanics/Losses_and_reduction_rationale_EN.md` and BOM section "A-option".

### 2.8 Optional development branch: on-kart (hub) input
The earlier hub-dyno layout (stand driven from the kart's rear axle through a split
clamp and a CV shaft, height-adjustable trolley tied to the kart frame) is **not part
of the current design, BOM or CAD**. It is kept as an optional development branch: an
"on-kart" input that would drive the **same** measurement core (retarder, lever, load
cell, Pico, software) without taking the engine off the kart, for quick relative checks.
Status: proposal, see `03_software/docs/adr/0014-dual-input-bench-and-on-kart.md`
(draft). Nothing in this manual's procedures applies to it until it is designed.

### 2.9 CAD / drawings (relative to the repo root)
- Concept and calculations: `01_mechanics/Engine_dyno_concept_EN.md`,
  `01_mechanics/Mechanics_and_calculation_EN.md`,
  `01_mechanics/Losses_and_reduction_rationale_EN.md`.
- Bill of materials and fabrication: `01_mechanics/BOM_and_fabrication_EN.md`.
- Alignment and torque-channel calibration: `01_mechanics/Stand_alignment_EN.md`.
- Part drawings (shaft, flywheel, reaction arm): `01_mechanics/drawings/`.
- 3D STEP assembly and renders: `04_cad_3d/Engine_dyno_assembly.step`, `04_cad_3d/*.png`.

> **Open items before fabrication:** fit the foot-adapter to the actual engine feet
> (B9); chain centre distance (guard B15); sensor-stand height (B10, option only);
> update the shaft drawing KED-001 (L 480 → ~900, z2 seat); on the actual AF30-35
> check that the trunnion sleeves flange to the **stator** body, not to the rotating end
> discs; Rotax Mini MAX EVO redline.

---

## 3. Electrics & Electronics

The DAQ/control node is a **Raspberry Pi Pico W (RP2040, 3.3 V)**. It reads
torque, temperature and RPM, runs the RPM PID, and drives throttle/brake/ignition.

### 3.1 Pico pin map (authoritative — `include/pinmap.h`)
```c
// Command outputs
#define PIN_THROTTLE 0   // GP0  PWM  -> throttle
#define PIN_BRAKE    2   // GP2  PWM  -> retarder load (coil current)
#define PIN_RUN_IGN  5   // GP5  digital -> ignition/start
// Clocks / chip-select
#define PIN_HX_SCK   6   // GP6  HX711 PD_SCK
#define PIN_SPI_SCK  7   // GP7  MAX31855 SCK
#define PIN_MAX_CS  10   // GP10 MAX31855 CS
// Sensor inputs
#define PIN_RPM      3   // GP3  shaft 60-2 (PIO period capture)
#define PIN_HX_DT    8   // GP8  HX711 DOUT
#define PIN_MISO    12   // GP12 MAX31855 SO
// 2nd measurement channel (engine-dyno, contract 2.2)
#define PIN_ENG_UART_RX 9 // GP9  UART1 RX <- engine torque (via MAX3232 on the stand)
#define PIN_ENG_UART_TX 4 // GP4  UART1 TX -> torque-sensor config
#define PIN_ENGINE_RPM  1 // GP1  engine RPM input (PIO period capture)
```
Shaft and engine RPM (GP3, GP1) are read by **PIO period capture** (not edge
counting) — immune to the counting/glitch errors of a software counter. HX711 and
MAX31855 are read by **software bit-bang** (RP2040 hardware SPI does not map to
these pins). Engine torque arrives over **UART1** (on the stand via a MAX3232).

### 3.2 Sensors
- **Torque — load cell → HX711** (GP6 SCK, GP8 DOUT). 24-bit, gain 128, channel
  A, 3.3 V, 0.1 µF decoupling. `torque_Nm = (counts − zero)/K_hx × 0.3`.
- **Temperature — K-type → MAX31855** (GP7 SCK, GP10 CS, GP12 SO). Read-only SPI,
  3.3 V, on-chip cold junction. Firmware triggers load-dump / E-STOP over limit.
- **RPM — Hall + 60‑2 wheel** (GP3). Hall powered 5–24 V, open-collector.
  Conditioning: 4.7 kΩ pull-up to 3.3 V, series 1 kΩ + 1 nF to GND (τ≈1 µs,
  fc≈159 kHz) to kill ignition EMI. Signal ≈2.7 kHz at peak rpm — well inside band.

### 3.3 Actuators
- **Throttle (GP0 PWM):** ≥1 kHz; optional 4.7 kΩ + 10 µF LPF (τ≈47 ms) → 0–3.3 V
  analog, buffered by a rail-to-rail op-amp (e.g. MCP6002) if the actuator needs it.
- **Brake / retarder (GP2 PWM):** opto gate driver (e.g. TLP250) → N-channel
  MOSFET (low-side) → retarder coil on a **separate 12–24 V PSU**. **Flyback diode
  mandatory** on the coil. Pico RPM PID modulates duty to hold target rpm.
- **Ignition (GP5 digital):** opto + relay in the kill/enable circuit; relay coil
  flyback diode (1N4007).

### 3.4 Power & grounding
| Rail | V | Feeds |
|---|---|---|
| Logic | 3.3 V (USB→LDO) | Pico, HX711, MAX31855 |
| Hall | 5–24 V (own PSU) | RPM sensor only |
| Retarder | 12–24 V (own PSU) | MOSFET/coil (isolated) |

**Star ground:** the analog (load-cell) ground and the power (retarder) ground
run as separate tracks and meet at a **single star point** — this keeps
high-current transients out of the HX711 signal.

### 3.5 Emergency stop
A **hardware E-STOP** (mushroom, NC) cuts the retarder PSU and the ignition relay
power **directly** — it does not depend on the Pico firmware.

### 3.6 Control loop
```
Setpoint(RPM) → Σ ← measured RPM (60-2)
              → PID (in Pico) → GP2 PWM → opto → MOSFET → retarder
              → plant (engine+flywheel+retarder) → RPM/torque/temp
```
Modes: `OFF (0)`, `RPM_HOLD (1)` (Pico PID holds `sp`), `THROTTLE_DIRECT (2)`
(host sets throttle 0–1000‰). WiFi/MQTT latency never affects the fast loop.

### 3.7 HIL emulator (Pico + Arduino Nano)
For bench testing without the mechanical stand, an **Arduino Nano (5 V)** emulates
the plant. **The Pico is not 5 V tolerant:** Nano *outputs* to the Pico (rpm D10,
hx data D4, max data D3) **must** go through 2.2 k/3.9 k dividers; Nano lines that
*receive* from the Pico must stay inputs. See
`02_electronics/Emulator_schematic_EN.svg` and `03_software/docs/HW_SW_emulator/`.

### 3.8 Schematics (relative to the repo root)
`02_electronics/Stand_schematic_EN.svg` (stand), `02_electronics/Emulator_schematic_EN.svg`
(HIL emulator), `02_electronics/Torque_sensor_channel_EN.md`; detailed notes in
`03_software/docs/HW_SW_emulator/` (`Stand_real_schematic.md`,
`Stand_HIL_schematic.md`).

---

## 4. Software

Layered system, one shared PostgreSQL database:
- **Firmware (C, `firmware/pico-daq/`)** — sensor I/O, RPM PID, USB or WiFi/MQTT.
- **Backend (Go, `services/hostd`)** — modular monolith: ingestion, REST/WebSocket
  API, command relay, storage, static dashboard.
- **Intelligence (Python, `intelligence/`)** — features, deterministic rules,
  ML, optional LLM debrief. Offline-first.
- **Dashboard (`dashboard/`)** — vanilla HTML/JS served by `hostd`.
- **Store:** PostgreSQL 16 + TimescaleDB + pgvector. **Broker:** Mosquitto MQTT.

### 4.1 Telemetry & command protocol (Contract 2.2)
- **Command (host→DAQ):** `C,<mode>,<sp>,<brake>,<run>[,<seq>]`
  - `mode` 0/1/2; `sp` = rpm target or throttle‰; `brake` 0–1000‰; `run` 0=stop/
    1=ignition/2=start.
- **Telemetry (DAQ→host):** `D,<rpm>,<torque×10>,<power>,<temp×10>,<throttle_act>,<mode>,<torque_engine×10>,<rpm_engine>[,<seq>]`
  - torque and temp are ×10 fixed-point (14.5 N·m→145; 45.3 °C→453).
  - The last two fields are the **2nd channel** (engine torque ×10, engine RPM),
    added in 2.2 (ADR-0010). Backward compatible — the parser accepts 2.1 frames
    (without the engine fields) too.
- **MQTT topics:** `stand/<id>/{telemetry,cmd,status,config}`; `status` is a
  retained LWT (`online`/`offline`); `config` carries calibration constants.
  Default `<id>` = `rotax-kz-ok`.

### 4.2 Transport modes
| Mode | Set | Use |
|---|---|---|
| MQTT | `ROTAX_MQTT_URL=tcp://mqtt:1883` | Pico W over WiFi |
| Serial | `ROTAX_SERIAL_PORT=/dev/ttyUSB0` | Nano over USB (takes priority) |
| SIL | `ROTAX_SIL=1` | in-process mock, no hardware |

### 4.3 Building the Pico firmware
```bash
cd 03_software/firmware/pico-daq
# USB-only (safe default):
cmake -S . -B build -DPICO_BOARD=pico_w -DPICO_SDK_PATH=$HOME/.local/share/pico-sdk
cmake --build build            # -> build/pico_daq.uf2
# WiFi + MQTT variant:
./build_mqtt.sh                # -> build/mqtt/pico_daq.uf2
```
Flash: hold **BOOTSEL**, plug USB, copy the `.uf2` to the `RPI-RP2` drive.

---

## 5. WiFi Provisioning (SoftAP setup) — no reflash on site

The WiFi firmware supports **on-site provisioning**: an engineer enters the
network credentials from a phone/laptop; the Pico saves them to flash and joins
the network. No rebuild, no credentials in the firmware image.

**Credential precedence on boot:** flash (portal) → build-time `.env` → SoftAP.

**Build for provisioning-primary** (a fresh Pico goes straight to the portal):
```bash
cd 03_software/firmware/pico-daq
rm -f .env          # or leave WIFI_SSID empty in .env
./build_mqtt.sh     # builds a portal-first firmware; flash build/mqtt/pico_daq.uf2
```
(You may still bake defaults into `.env`; flash-portal creds always override them.)

**On-site procedure:**
1. Power the Pico. With no valid credentials it starts an access point
   **`ROTAX-setup`** (WPA2, password `rotax-setup`).
2. Join `ROTAX-setup` from a phone/laptop and open **http://192.168.4.1**.
3. Enter **WiFi SSID**, **password**, and optionally the **MQTT broker IP**; submit.
4. The Pico writes the credentials to flash, reboots, and joins your network in
   station mode.
5. If a saved network later fails to connect ~8 times (wrong password, SSID
   gone), the Pico automatically re-opens `ROTAX-setup` so you can re-enter them.

USB log markers: `provision_start` / `provision_ready` / `provision_saved` /
`creds_flash,<ssid>` / `wifi_up`.

---

## 6. Deployment & Stand Start-up (host stack)

All commands from `03_software/`. The stack runs under Docker
Compose (project `rotax-kz-ok`, non-standard ports so it can share a VPS).

### 6.1 Configure
Create `deploy/.env` (or export). Key variables:
```bash
POSTGRES_PASSWORD=CHANGE_ME
POSTGRES_PORT=15432
MQTT_PORT=11883            MQTT_STAND_ID=rotax-kz-ok
HOSTD_PORT=18080           HOSTD_HTTP_ADDR=:8080
GRAFANA_PORT=13000         GRAFANA_ADMIN_PASSWORD=CHANGE_ME
# Auth (empty disables it for local dev):
ROTAX_AUTH_USERS=admin:CHANGE_ME:admin,engineer:CHANGE_ME:engineer,operator:CHANGE_ME:operator,viewer:CHANGE_ME:viewer
ROTAX_AUTH_REALM=ROTAX_KZ_OK
# Transport — pick ONE:
ROTAX_MQTT_URL=tcp://mqtt:1883     # Pico W over WiFi
#ROTAX_SERIAL_PORT=/dev/ttyUSB0    # Nano over USB
#ROTAX_SIL=1                       # mock, no hardware
# Optional LLM debrief:
ANTHROPIC_API_KEY=                 ROTAX_LLM_MODEL=claude-haiku-4-5
```

### 6.2 Bring up
```bash
make -C deploy containers                                   # build hostd + intelligence images
docker compose -f deploy/docker-compose.yml up -d mqtt db grafana
migrate -path db/migrations -database "$DATABASE_URL" up    # DB schema
docker compose -f deploy/docker-compose.yml up -d hostd intelligence
```

### 6.3 Verify
```bash
docker compose -f deploy/docker-compose.yml ps              # all "healthy"
curl -fsS http://127.0.0.1:18080/api/v1/health             # {"status":"ok",...}
curl -fsS http://127.0.0.1:18080/api/v1/status             # hostd/mqtt/daq state
# open http://127.0.0.1:18080
```

### 6.4 Roles
`viewer` (read) · `operator` (start/stop, commands) · `engineer` (metadata,
calibrations, config) · `admin` (all + audit log). Put a TLS reverse proxy in
front on a VPS; only set `ROTAX_TRUST_FORWARD_AUTH=true` if the proxy strips
client `X-Forwarded-*`. See `docs/ops/auth_reverse_proxy.md`,
`docs/ops/vps_hardening.md`, `docs/ops/postgres_backup_restore.md`.

---

## 7. Calibration (Taring the Stand)

Full protocol: `03_software/docs/HW_SW_emulator/Stand_calibration.md`.
Calibration maps raw counts to physical units and stores constants in the
`calibrations` table; do it once per assembly and after any sensor/mechanical
change. **Taring before each run is *not* a full calibration** — it only rezeros
the load cell for current drift and bearing friction.

### 7.1 Reference equipment
Certified weights 0–70 kg (class M1), low-friction hanger, caliper/CMM
(≤0.2 mm over 300 mm), optical/strobe tacho (±0.1 %), ice bath + boiling water (or
dry-block), multimeter, level.

### 7.2 Preparation
Level the stand (lever vertical, force along the cell axis); confirm the retarder
body swings freely on its trunnions (bearing friction must **not** bypass the
cell); **turn off fan/airflow** during torque calibration; warm the electronics
~15 min; check the 3.3 V rail and star ground; ground the lever path.

### 7.3 Torque (K_hx, zero)
1. **Zero/tare:** no load, average ≥100 samples over ~10 s = `zero_cnt`; repeat
   ×3 (drift ≤10 counts/min).
2. **Span:** apply 0→70 kg in ~10 kg steps (working band 44–68 kg on the 0.3 m
   lever); at each stable point record mass and average counts; `F = m·g`.
3. **Hysteresis/repeatability:** repeat downward and over 3 series.
4. Fit `counts = K_hx·F + zero_cnt`. **Accept:** residual ≤0.3 % FS, R²≥0.9995,
   hysteresis ≤0.2 %, repeatability ≤0.1 %.

### 7.4 Lever arm
Measure shaft-center → cell-hole = `lever_m` ≈ 0.300 m ±0.2 mm. Torque scales
linearly with it (0.5 mm ≈ 0.17 % error).

### 7.5 RPM (verify only)
`rpm = f·60/teeth`, `teeth = 58`. Confirm 58+2 teeth; compare to a strobe at
~1000/3000/6000 rpm; accept ≤0.1 %. Check the RC filter suppresses false pulses.

### 7.6 Temperature (temp_offset)
Ice bath (0 °C, raw≈0) and boiling water (altitude-corrected, raw≈400 at
0.25 °C/count). Compute `temp_offset`; realistic accuracy ±2–3 °C — sufficient for
retarder protection.

### 7.7 Inertia (optional, inertial mode)
`I = M_ref/(α + α_friction)`; cross-check steady `P=M·ω` vs inertial `P=I·ω·α`
within ±2–3 %. Nominal `inertia_kg_m2 = 0.95`.

### 7.8 Store & verify
`POST /api/v1/calibrations` with `k_hx`, `zero_cnt`, `lever_m`, `teeth`,
`temp_offset`, `inertia_kg_m2` (+ reference certs). The active calibration is
snapshotted into each run at start. End-to-end check: hang ~30 kg → dashboard
torque = `m·g·lever_m` within ±1 % (≈88.3 N·m).

**Recalibrate** after any sensor/lever/trunnion replacement, disassembly, drift or
check-weight error >1 %, or seasonal maintenance.

---

## 8. Operation

1. **Tare** the load cell.
2. Create a **session** (engine, driver, conditions).
3. **Record** a run: warm up (THROTTLE_DIRECT), then RPM_HOLD for steady points or
   a sweep; watch retarder temperature.
4. **Stop/finish** → metrics freeze; the rules engine produces ranked
   recommendations; optional LLM debrief.
5. **Export/compare** power & torque curves.

Duty cycle: the AF30‑35 requires **short pulls with cooling pauses** — do not hold
full load continuously. The Pico dumps load automatically over the temperature
limit; the hardware E-STOP is the last line of defence.

---

## 9. Safety Summary
- Hardware E-STOP independent of the Pico; verify it before every session.
- Never start the engine without all guards fitted (chain, flywheel, high-rpm zone) and the motor carriage clamped.
- Check the ratio for the class before the first run (§2.2): the stand shaft must stay ≤ 3,000 rpm.
- Flyback diodes on the retarder coil and ignition relay are mandatory.
- Pico is 3.3 V — never feed it 5 V (HIL dividers).
- Keep hands clear of the chain, sprockets, flywheel and trigger wheel while running; stay out of the plane of rotation.

---

## 10. Troubleshooting (quick)
| Symptom | Check |
|---|---|
| No telemetry (MQTT) | `mosquitto_sub -t 'stand/rotax-kz-ok/telemetry' -C1`; `hostd` logs |
| No telemetry (serial) | `ls /dev/ttyUSB*`; `ROTAX_SERIAL_PORT` |
| Pico won't join WiFi | USB log; after ~8 fails it opens `ROTAX-setup` — re-enter creds |
| DB won't start | `docker compose ... logs db`; `pg_isready`; `DATABASE_URL` |
| Torque wrong | re-tare; verify `K_hx`, `lever_m`; trunnion friction; airflow off |
| RPM jitter | 60‑2 sync; Hall gap ~1 mm; RC filter on GP3 |
| Retarder too hot | shorter pulls; verify thermocouple + load-dump limit |

---

## 11. File Inventory (hand-off pointers, relative to the repo root)
- **Mechanics:** `01_mechanics/` (+ `drawings/`), `04_cad_3d/`
- **Electronics:** `02_electronics/`
- **Software:** `03_software/` — `firmware/`, `services/`, `intelligence/`,
  `dashboard/`, `demo/` (cockpit), `db/migrations/`, `deploy/`
- **Contracts:** `03_software/contracts/{telemetry,api_v1,websocket}.md`
- **Ops:** `03_software/docs/ops/`
- **Calibration:** `03_software/docs/HW_SW_emulator/Stand_calibration.md`
- **Decisions:** `03_software/docs/adr/` (0001–0014)

*End of manual.*

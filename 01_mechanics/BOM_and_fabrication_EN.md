# Engine-dyno specification: purchase BOM and fabrication

> Draft translation — RU (`BOM_and_fabrication_EN.md`) is canon.

Section A — purchased items (manufacturer part numbers, links, price guides). Section B — fabricated
assemblies/parts (dimensions from `Engine_dyno_assembly.step`) + drawings register (`drawings/`).
Single-piece production, own lathe shop — dimensioned sketches/tables instead of ISO/GOST release.

---

## A. Purchased items

> **Base hardware budget (no η option): ~$1.5–3k.** With the RWT420 option: ~$4–7k.

| # | Item | Manufacturer / Part Number | Qty | ≈Price | Link / source |
|---|---|---|---|---|---|
| A1 | Eddy-current retarder (absorber) | **Telma AF30-35** (axial, ~89 kW, 350 Nm, 58 kg) | 1 | €700–1200 | https://www.telma.com — via distributor, quote-only |
| A3 | Shaft bearings UCP208 | pillow block, ⌀40 shaft (SKF/FYH/equiv **UCP208**) | 2 | $10–15 ea | industrial supplier / AliExpress |
| A4 | Trunnion bearings UCP210 | pillow block, ⌀50 (**UCP210**) for housing sleeves | 2 | $12–18 ea | industrial supplier / AliExpress |
| A5 | S-type load cell 100 kg | **PT Limited 40M0100T000XXX**; analogs: **CAS SBA-100**, Zemic H3-C3-100kg-3B. Requirements: **100 kg capacity** (not 1 tf!), OIML C3, 2/3 mV/V, tension+compression, IP65+, M12 thread for DIN 648-12 rod ends | 1 | $15–60 | https://www.ptglobal.com / CAS dealer |
| A6 | Load-cell ADC | **HX711** (Avia Semiconductor) 24-bit module | 1 | $2–5 | SparkFun/AliExpress module |
| A7 | Rod ends | **DIN 648-12** (M12), 2 pcs on the load cell | 2 | $5–10 ea | industrial supplier |
| A8 | Thermocouple K + amp | **MAX31855K** (Analog Devices/Maxim) + K probe | 1 | $10–20 | https://www.analog.com/en/products/max31855.html |
| A9 | Geartooth Hall sensor (60-2, shaft) | **Honeywell 1GT101DC** or equiv NPN o.c., 5–24 V | 1 | $40–60 | https://sps.honeywell.com |
| A11 | 60-2 trigger wheel | steel ⌀100 (off-the-shelf) | 1 | €30–50 | industrial supplier |
| A12 | Roller chain 1/2″ | **08B-1** (or #40), length per centre distance | ~2 m | $10–20 | industrial supplier |
| A13 | Sprocket z1 = 12T | 08B-1, hub to sensor/engine shaft, keyed | 1 | $10–20 | industrial supplier |
| A14 | Sprocket z2 = 60T | 08B-1, PCD≈⌀243, hub ⌀40 H7 + key | 1 | $25–50 | industrial supplier |
| A15 | Swappable sprockets (option) | z2 = 54…60T (range i=4.5…5.5) | as needed | $25–50 ea | industrial supplier |
| A16 | Tensioner roller | 08B idler sprocket on bearing (or flanged roller) | 1 | $8–15 | industrial supplier |
| A18 | Axial fan ⌀600 | **Weiguang YWF-A4S-600S**, 220 V, external rotor | 1 | $80–200 | https://www.weiguang.com |
| A19 | Motor-unit vibration mounts | silent-block mounts M8/M10 (25–30 kg unit), 40×30 | 4 | $3–8 ea | industrial supplier |
| A20 | Fan vibration mounts | rubber-metal mounts M8 | 4 | $2–5 ea | industrial supplier |
| A21 | Screw jack Tr30 hex | trapezoidal **Tr30×6**, bronze nut, hex drive | 1 | $20–40 | industrial supplier |
| A22 | Guide shafts ⌀40 | h6 shaft (steel, chromed) L≈760 + shaft collars | 2 | $20–40 ea | industrial supplier |
| A23 | Throttle linear actuator | 50–100 mm stroke, 12 V | 1 | $30–60 | AliExpress/industrial |
| A24 | E-STOP switch | 22 mm mushroom, NC | 1 | $5–10 | industrial supplier |
| A25 | Retarder-rotor blower | axial blower with duct onto the retarder | 1 | $40–100 | industrial supplier |
| A26 | Brake controller | PWM current driver: opto gate driver + MOSFET + flyback | 1 | $30–50 | assembled (see Stand_schematic) |
| A27 | Raspberry Pi Pico W | stand MCU | 1 | $7 | https://www.raspberrypi.com/products/raspberry-pi-pico/ |
| A28 | Casters ⌀125 with lock | swivel, for the station | 4 | $12 ea | industrial supplier |
| A29 | Profile tube | 60×80×3 (rails), 60×60×3 (legs/cross), 40×40×3 | ~25 m | $4–6/m | steel stock |
| A30 | Fasteners | M6–M12, keys, washers, cable, terminals | set | $50 | — |

### A-option: η-calibration / arbitration kit (fitted temporarily; NOT part of the base build)
The base build measures torque on the retarder reaction channel and reduces to the crankshaft with a
computed **η=0.95** (as every production stand does). The kit below is needed only to build the actual
η(n,M) map, for acceptance and arbitration; the 2nd channel (pins, firmware, contract 2.2) is already
routed — the sensor plugs in with no rework.

| № | Item | Manufacturer / Part Number | Qty | ≈Price | Link / source |
|---|---|---|---|---|---|
| A2 | Rotary torque sensor (2nd channel) | **Sensor Technology TorqSense RWT420**, FSD ~50 Nm, digital RS232/CAN/USB + pulse speed, 300 % overload | 1 | ~$2,000 base → budget $2.5–4k | https://www.sensors.co.uk — quote-only (specify FSD/rpm) |
| A17 | Bellows couplings | engine shaft ↔ RWT420 ↔ z1 (per sensor fits) | 2 | $30–80 ea | R+W / KTR / equiv |
| A10 | RS232↔3.3V shifter | **MAX3232** (TI/ADI) module — PRODUCTION stand only | 1 | $3–8 | https://www.ti.com/product/MAX3232 |

> Quote-only: **A1 (Telma)** and **A2 (RWT420, option)** — priced by the distributor for the exact spec. Links point
> to manufacturers; A3–A30 allow equivalents by fit/parameters.

---

## B. Fabricated assemblies and parts

Dimensions from the 3D model (blank; final fits by the modeller/turner). Drawing status — register below.

| # | Part / assembly | Key dimensions (CAD) | Material | Drawing |
|---|---|---|---|---|
| B1 | **Stand shaft** | ⌀40, L≈900; ⌀40k6 journals for UCP208; keyways (flywheel, wheel, z2, rotor); A4 centres | C45 | KED-001 **(update L: 480→~900, add z2 seat)** |
| B2 | **Flywheel ⌀450** | ⌀450×30, bore ⌀40H7 + 12N9 keyway, wheel recess, balance G6.3 | C45 / S235JR | KED-002 ✅ valid |
| B3 | **Reaction lever down (horizontal link)** | welded: adapter plate 120×140×12 (holes per the actual BOTTOM AF30-35 stator points, stock M12 bolts) + flat 50×12 vertical + fork (ears 8, gap 24, ⌀12H9 in assembly); **pin directly below the shaft axis; arm L = 300±0.2 = vertical shaft axis → pin axis; flat set in place (A=280.0 down from the bottom generatrix, L=A+d/2); geometry errors 2nd order; finally — dead-weight calibration** | C45 / S235JR | KED-005 **rev.6** ✅ |
| B4 | **Trunnion sleeves** | ⌀56 OD × ⌀44 ID (around ⌀40 shaft with clearance), L=80, ⌀50k6 seat in UCP210, flange to housing face | C45 | dimension table (new) |
| B5 | **Station (weldment)** | rails 60×80 L=1000 at Y=±280, top 1050; cross 60×80; legs 60×60; bearing plates 90×560×20 (shaft ×2) and 70×560×20 (retarder ×2 at x=575/855); tensioner plate 80×560×20 | tube/plate S235 | sketch = STEP assembly views |
| B6 | **Motor-unit console** | 320×620×60 on the station end (x=−280…40) | tube/plate | part of station |
| B7 | **Motor subframe** | plate 300×360×40 on 4 vibration mounts | plate S235 | dimension table |
| B8 | **Carriage** | plate 240×340×34 + 2 split clamp bosses ⌀68 (M10 bolt) on ⌀40 guides | C45 / plate | dimension table (new) |
| B9 | **Rotax foot adapter** | plate 230×240×26; 4 holes ±80 mm (guide — **fit to actual Rotax feet**) | plate S235/Al | dimension table (new) |
| B10 | **Torque-sensor stand** | 70×90, height per CAD (carriage console → RWT420 base), seat per sensor body | plate | fit on assembly |
| B11 | **Load-cell hanger bracket** | hanger plate 240×80×10 on the rail inner face (down to pin Z) + shelf + 2 ears 8 mm (gap 24) + stiffening gussets; pin ⌀12 with nut; link horizontal at the lever-pin Z | plate S235 | per 3D (loadcell_bracket_hanger) |
| B12 | **Tensioner bracket** | post 40×60 from station plate, roller axle ⌀16, screw-adjust slot | plate | fit on assembly |
| B13 | **Fan confuser** | round ⌀600 → rect ~280×340, L≈130, outlet 50 mm from radiator | sheet 1–1.5 mm | flat pattern by tinsmith |
| B14 | **Radiator bracket** | console 160×170×20 from carriage + clamp 120×16×60 | plate | fit on assembly |
| B15 | **Guards** | chain (z1–z2–roller), high-rpm zone (couplings+sensor), flywheel | sheet 1.5–2 mm | fit after assembly |

### Drawings register (`01_mechanics/drawings/`)
| File | Contents | Status |
|---|---|---|
| `Part_drawings.pdf` | KED-001…005 in one file (rev.1) | valid sheets 001/002/005; statuses above |
| `Drawing_shaft.png` | KED-001 shaft | **update**: L 480→~900, z2 seat |
| `Drawing_flywheel.png` | KED-002 flywheel | ✅ valid |
| `Drawing_lever.png` | KED-005 **rev.6** — lever down + horizontal link, 300 mm vertical from axis | ✅ updated 2026-07-13 (sheet 005 in `Part_drawings.pdf` rev.1 — superseded) |

> New parts B4, B7–B9 are defined by CAD dimensions; working sketches by the modeller from
> `Engine_dyno_assembly.step` (part names match this table). Open dimensions: actual Rotax feet (B9), chain
> centre distance (guard B15), sensor-stand height (B10 — per RWT420 seat).

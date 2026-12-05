# kart-engine-dyno

An engine dynamometer for Rotax, KZ and OK class kart engines, built to compare
the engines of a fleet with each other and to track wear and tuning over time.

**Status: Software complete and verified on a hardware-in-the-loop bench; mechanics designed, not yet built.**

Write-ups: [project page and build log on Hackaday.io](https://hackaday.io/project/207576-kart-engine-dyno) · [software deep-dive on dev.to](https://dev.to/olegkukharenko/one-firmware-binary-for-the-emulator-and-the-real-machine-hil-pio-and-deterministic-scoring-for-a-20b6)

![3D assembly of the stand: engine on an adjustable carriage, chain drive to the stand shaft, flywheel, eddy-current retarder on trunnions, cooling fan](docs/images/3d_assembly.jpg)

## The key decision: relative measurement

The stand answers "which engine is best right now, and how has each one changed",
not "how many kilowatts does this engine make". Every run goes through the same stand
and the same fixed test program, so stand inertia and drivetrain losses enter every
run equally and cancel when two runs are compared. That is why the base design has
no in-line torque sensor and no coast-down loss map: torque is taken from the
retarder's reaction arm and referred to the crankshaft with a fixed efficiency
η = 0.95. A second measuring channel stays wired as an option.

## What is in the box

| Part | What it is | Where |
| --- | --- | --- |
| Mechanics (designed) | Eddy-current truck retarder (Telma AF30-35) on trunnions, 300 mm reaction arm on a 100 kg S-type load cell, chain reduction 5.0 to 5.45 depending on the engine's redline, flywheel, 60-2 trigger wheel | [`01_mechanics/`](01_mechanics/), [`04_cad_3d/`](04_cad_3d/) |
| Electronics | 24-bit load-cell amplifier, thermocouple converter, Hall sensor on a 60-2 wheel, isolated retarder current driver, hardware emergency stop | [`02_electronics/`](02_electronics/) |
| Firmware | RP2040 (Raspberry Pi Pico W), C on the Pico SDK, three PIO programs, 50 Hz telemetry, on-board speed PID, command watchdog, overspeed and overtemperature trips | [`03_software/firmware/pico-daq/`](03_software/firmware/pico-daq/) |
| HIL emulator | Arduino Nano that emulates every sensor and the engine; the same firmware binary runs on it and on the real stand | [`03_software/firmware/nano-emulator/`](03_software/firmware/nano-emulator/) |
| Host runtime | Go service `hostd`: serial, MQTT or built-in simulator input; setpoints in four load modes; REST API and WebSocket; four access roles; audit log; PostgreSQL + TimescaleDB | [`03_software/services/`](03_software/services/) |
| Cockpit | Web cockpit with live curves, a fixed test program (three templates), engine fleet, run history, a 0–100 run score from editable deterministic rules, and an optional LLM that retells the result | [`03_software/demo/`](03_software/demo/) |
| Reference physics | Python plant model and fixed-η reduction used to cross-check the Go analytics | [`03_software/intelligence/`](03_software/intelligence/) |

![System architecture: real stand or HIL emulator, RP2040 firmware, USB serial or MQTT, Go host runtime, PostgreSQL + TimescaleDB, web cockpit](docs/images/architecture.jpg)

## Quick start without hardware

Each option below runs without a stand, a Pico or a Nano.

### Option 1: the cockpit alone (one Python process)

Needs Python 3 (tested with 3.12) and PyYAML (`pip install pyyaml` or the
`python3-yaml` package) to read `config.yaml`.

```bash
cd 03_software/demo
cp config.example.yaml config.yaml   # replace both CHANGE-ME passwords
python3 rotax_api.py                 # cockpit and API on 127.0.0.1:8770
```

Open `http://127.0.0.1:8770/` and sign in as the tester from `config.yaml`. With no
stand connected, the cockpit simulates the stand in the browser. The AI summary stays
off until you put an Anthropic API key into `config.yaml`; everything else works
without it.

### Option 2: the full stack with the built-in simulator (Docker Compose)

Needs Docker with the Compose plugin.

```bash
cd 03_software
cp deploy/.env.example deploy/.env   # replace every change-me value
echo "ROTAX_SIL=1" >> deploy/.env    # use the built-in simulator instead of a stand
./deploy/mqtt_passwd.sh              # creates the broker password file from deploy/.env
docker compose -f deploy/docker-compose.yml up -d --build
```

Open `http://127.0.0.1:18080/` and sign in with a user from `ROTAX_AUTH_USERS` in
`deploy/.env`. A smoke test of the running stack:

```bash
ROTAX_SMOKE_USER=admin ROTAX_SMOKE_PASS=<your admin password> ./deploy/smoke.sh
```

Stop with `docker compose -f deploy/docker-compose.yml down`. To connect a real stand
or the HIL emulator instead, see [DEPLOYMENT.md](DEPLOYMENT.md) and
[USER_MANUAL.md](USER_MANUAL.md).

### Tests

Run from the repository root:

```bash
(cd 03_software/services && go test ./...)               # Go host runtime
(cd 03_software/intelligence && python3 -m pytest -q)    # reference physics (needs pytest)
make -C 03_software/deploy test-pico-core                # firmware core, host build
```

Building the firmware needs the Pico SDK and an ARM GCC toolchain:
`03_software/firmware/pico-daq/build.sh` (USB serial) or `build_mqtt.sh` (Wi-Fi/MQTT).
Wi-Fi credentials are never built into the image: on site the controller opens its
own access point with a setup page.

## Hardware

- Concept and calculations: [`01_mechanics/Engine_dyno_concept_EN.md`](01_mechanics/Engine_dyno_concept_EN.md), [`01_mechanics/Mechanics_and_calculation_EN.md`](01_mechanics/Mechanics_and_calculation_EN.md)
- Why a fixed efficiency is enough: [`01_mechanics/Losses_and_reduction_rationale_EN.md`](01_mechanics/Losses_and_reduction_rationale_EN.md)
- Bill of materials and fabrication: [`01_mechanics/BOM_and_fabrication_EN.md`](01_mechanics/BOM_and_fabrication_EN.md)
- Part drawings (shaft, flywheel, reaction arm): [`01_mechanics/drawings/`](01_mechanics/drawings/)
- STEP assembly and renders: [`04_cad_3d/Engine_dyno_assembly.step`](04_cad_3d/Engine_dyno_assembly.step)
- Schematics: [`02_electronics/Stand_schematic_EN.svg`](02_electronics/Stand_schematic_EN.svg) (stand), [`02_electronics/Emulator_schematic_EN.svg`](02_electronics/Emulator_schematic_EN.svg) (HIL emulator)

![Stand electronics: load cell and HX711, thermocouple and MAX31855, 60-2 wheel and Hall sensor, Pico W, throttle, retarder and ignition drivers](docs/images/schematic.jpg)

## Calibration

The torque channel is calibrated with certified weights in steps up and down, then
the lever arm, speed (against a strobe tachometer) and temperature (two reference
points) are checked. The local acceleration of gravity is a calibration parameter,
`local_gravity`, not 9.81: set the local value for your site.

- Alignment and torque-channel calibration: [`01_mechanics/Stand_alignment_EN.md`](01_mechanics/Stand_alignment_EN.md)
- Full calibration protocol with acceptance limits: [`03_software/docs/HW_SW_emulator/Stand_calibration.md`](03_software/docs/HW_SW_emulator/Stand_calibration.md) (a summary is in [USER_MANUAL.md](USER_MANUAL.md), section 7)

## Safety

Read [SAFETY.md](SAFETY.md) before building or running anything. The design has not
been fabricated or tested with an engine.

## Repository layout

| Folder | Contents |
| --- | --- |
| `01_mechanics/` | Concept, calculations, BOM, alignment procedure, part drawings |
| `02_electronics/` | Stand and HIL emulator schematics, second torque channel |
| `03_software/firmware/` | RP2040 firmware (`pico-daq`) and Arduino Nano HIL emulator |
| `03_software/services/` | Go host runtime `hostd` |
| `03_software/demo/` | Web cockpit (`index.html`) and its Python API (`rotax_api.py`); the folder name is historical |
| `03_software/dashboard/` | Minimal engineering console served by `hostd` |
| `03_software/intelligence/` | Python reference physics |
| `03_software/db/migrations/` | PostgreSQL / TimescaleDB migrations |
| `03_software/deploy/` | Docker Compose stack, Makefile, smoke and integration scripts |
| `03_software/contracts/` | Telemetry, API and WebSocket contracts |
| `03_software/docs/` | Architecture decision records, HW/SW notes, calibration, operations |
| `04_cad_3d/` | STEP assembly and renders |
| `docs/images/` | Images used in this README |

All documentation is in English. Engineering documents keep the `_EN` suffix in
their file names for historical reasons.

## Licenses

- Code, firmware, server and scripts: [Apache-2.0](LICENSES/Apache-2.0.txt)
- Schematics, CAD (STEP), drawings and BOM: [CERN-OHL-P-2.0](LICENSES/CERN-OHL-P-2.0.txt)
- Documentation and images: [CC BY 4.0](LICENSES/CC-BY-4.0.txt)

See [LICENSE](LICENSE) for which license covers which folder, and
[THIRD_PARTY.md](THIRD_PARTY.md) for dependencies.

Rotax is a trademark of BRP-Rotax GmbH & Co KG. Telma is a trademark of its owner.
This project is not affiliated with either; the names state compatibility and a
purchased part of the bill of materials.

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md).
Questions and ideas go to GitHub Discussions. To report a vulnerability, see
[SECURITY.md](SECURITY.md).

Parts of the code and documentation were written with an AI coding assistant and reviewed by the author.

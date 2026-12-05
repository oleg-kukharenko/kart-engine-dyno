# Contributing

Thanks for your interest. Bug reports, questions, design reviews and pull requests
are welcome. Everyone taking part is expected to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Where to talk

- **Bugs and concrete proposals:** GitHub Issues. Say what you did, what you expected
  and what happened; attach logs or telemetry from the simulator or the HIL bench.
- **Questions, ideas, build reports:** GitHub Discussions.
- **Security problems:** not in public issues; see [SECURITY.md](SECURITY.md).

## Build and test

Toolchain versions used for the current release: Go 1.24 or newer, Python 3.12,
Docker with the Compose plugin, Pico SDK with `arm-none-eabi-gcc`, `arduino-cli`
with the `arduino:avr` core.

From the repository root:

```bash
# Go host runtime
(cd 03_software/services && go vet ./... && go test ./...)

# Python reference physics
(cd 03_software/intelligence && python3 -m pytest -q)

# Firmware core, built and tested on the host (no SDK needed)
make -C 03_software/deploy test-pico-core

# Firmware for the Pico W (needs the Pico SDK)
03_software/firmware/pico-daq/build.sh            # USB serial variant
03_software/firmware/pico-daq/build_mqtt.sh       # Wi-Fi/MQTT variant

# HIL emulator for the Arduino Nano
arduino-cli compile --fqbn arduino:avr:nano 03_software/firmware/nano-emulator/nano_dyno_emulator

# Compose file check
docker compose -f 03_software/deploy/docker-compose.yml config >/dev/null
```

CI runs the same checks on every pull request (`.github/workflows/ci.yml`).

To try a change end to end without hardware, use the quick start in
[README.md](README.md). If you have a Pico W and an Arduino Nano, the HIL bench in
`02_electronics/Emulator_schematic_EN.svg` runs the real firmware against emulated
sensors.

## Style

- **Go:** `gofmt`, `go vet`; keep packages under `internal/`; tests next to the code.
- **Python:** `ruff` and `black` with a line length of 100.
- **C (firmware):** C11; hardware-independent logic goes into `pico_daq_core.c` so it
  can be tested on the host; SDK and PIO code stay in `main.c` and `*.pio`.
- **Files:** English file names, no transliteration. New source files start with an
  `SPDX-License-Identifier` line (see [LICENSE](LICENSE)).
- **Telemetry contract:** changes must stay backward compatible; update
  `03_software/contracts/` and the codec tests together.
- **Database:** every migration has an `up` and a `down` file; CI checks that
  `up → down → up` works.
- **Architecture decisions:** a change of direction gets a short record in
  `03_software/docs/adr/`.

## Safety-related changes

Changes to the emergency stop, the firmware protections, the watchdog or the host
safety supervisor need a test that shows the protection still trips, and a note in
the pull request describing how it was checked. See [SAFETY.md](SAFETY.md).

## Licensing of contributions

By submitting a contribution you agree that it is licensed under the license of the
folder it goes into: Apache-2.0 for code, CERN-OHL-P-2.0 for hardware design files,
CC BY 4.0 for documentation and images (see [LICENSE](LICENSE)). Do not submit code
under GPL or other copyleft licenses, and do not add manufacturers' datasheets or
logos; link to the manufacturer's page instead.

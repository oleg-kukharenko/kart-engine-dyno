# Changelog

All notable changes to this project are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [0.1.0] - 2026-12-05

First public release.

### Status

Software complete and verified on a hardware-in-the-loop bench; mechanics designed,
not yet built.

### Included

- Mechanical design: concept and calculations, bill of materials, alignment and
  calibration procedure, part drawings, STEP assembly.
- Electronics: schematics of the stand and of the HIL emulator.
- RP2040 firmware (USB serial and Wi-Fi/MQTT variants) with PIO sensor reading,
  on-board speed control and failsafes; Arduino Nano HIL emulator.
- Go host runtime `hostd` with PostgreSQL/TimescaleDB, MQTT, REST API and WebSocket,
  role-based access and an audit log; Docker Compose stack and CI.
- Web cockpit with the fixed test program, run history, fleet comparison and
  deterministic run scoring; optional LLM summary of a run.
- Python reference physics.

### Changed for the public release

- The local acceleration of gravity is now a calibration parameter, `local_gravity`.
- `ROTAX_SIL=1` starts the built-in simulator even when the Compose file sets an MQTT
  broker, so the full stack runs without hardware.
- `deploy/mqtt_passwd.sh` creates the broker password file from `deploy/.env`.
- The cockpit API serves `index.html` itself and keeps its database and
  configuration next to the script by default.
- Go module path: `github.com/oleg-kukharenko/kart-engine-dyno/services`.

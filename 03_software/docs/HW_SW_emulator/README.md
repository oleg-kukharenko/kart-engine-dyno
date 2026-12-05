# HW/SW emulator

Imported package of the spec and HIL schematics for Pico W + Nano.

Source: the HW/SW emulator package, imported into this tree.

Main files:

- `Software_technical_spec.md` — software spec rev. 2.1.
- `Stand_HIL_schematic.md` — HIL wiring (Pico ↔ Nano); drawing: `../../../02_electronics/Emulator_schematic_EN.svg`.
- `Stand_real_schematic.md` — full wiring of the production stand; drawing: `../../../02_electronics/Stand_schematic_EN.svg`.
- `Stand_calibration.md` / `.pdf` — calibration procedure for the production stand.
- `../adr/0004-mqtt-transport.md` — MQTT as the Pico W ↔ host transport.
- `../adr/0005-rpm-control-in-pico.md` — fast RPM PID in the Pico.

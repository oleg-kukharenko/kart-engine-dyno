# Project status

Engine dynamometer for kart engines (Rotax 125, adaptable to KZ / OK). This
document summarises what is complete, what remains, and the open decisions.

## Done

**Software (verified).**
- **Firmware (RP2040 / Pico):** data acquisition + actuator control. All sensors
  read via PIO (60-2 rpm and engine rpm by period capture; HX711 torque and
  MAX31855 temperature by non-blocking PIO), keeping the control loop on its
  ~20 ms budget. Safety: watchdog, over-speed/over-temperature limits with
  hysteresis and a fault latch, thermocouple-fault handling, E-STOP input.
- **Telemetry contract 2.2:** two synchronised channels (shaft + inline engine
  torque sensor), backward compatible; codec tested.
- **Host runtime (`hostd`, Go):** telemetry ingestion, control setpoints
  (manual / hold-rpm / hold-torque / sweep), storage, REST API v1 + WebSocket,
  role-based access control, database migrations (reversible).
- **Analytics:** deterministic scoring, recommendations and engine-health are
  computed by `hostd` (Go); the cockpit's Python backend (`rotax_api.py`) adds the
  AI run-debrief and the scoped technical chat. The Python `intelligence/` package
  holds the reference physics (fixed-η shaft→crank reduction, wear models) the Go side mirrors.
- **Cockpit (product UI):** browser dashboard (`demo/index.html`) + `rotax_api.py`.
  **Source-agnostic** — identical whether fed by the Nano emulator or the live stand
  via `hostd`; the cockpit does not change. Live telemetry, run recording, analytics + AI.
  Core workflow = the **canonical test**: a fixed multi-regime program (Full ~5.5 min /
  Short ~2 min / Sweep ~1 min templates) run identically per class, so runs compare
  directly — an engine vs itself over time and vs the team's others (⚖ compare, ranked
  by template). Per-phase metrics feed rule-based templated recommendations (little AI).
  Reduction to crank uses a fixed η=0.95; the class score is a rough reference.
  **All mutating API endpoints require the tester token** (production hardening).
  Runs as a standalone cockpit server; see `03_software/demo/README.md`.
- **HIL emulator (Arduino Nano):** emulates the sensors so the full
  stand → host → dashboard chain runs on the bench without an engine. The
  firmware was verified end-to-end on the Pico + Nano rig.
- **CI:** builds and tests the Go host runtime (against PostgreSQL, with a
  migrate up/down reversibility gate), the Python analytics, the firmware host
  unit tests, the Docker Compose config, and the dashboard scripts.

## Remaining (needs the physical stand)

- **Mechanics / fabrication:** build the frame, adjustable engine carriage,
  reduction chain with tensioner, torque-measurement node (reaction lever + load
  cell) and cooling fan, per `01_mechanics/` drawings and BOM.
- **Hardware calibration:** measure the real constants on the assembled stand —
  load-cell gain and zero, PID gains, and the ratio `i` — and store them in the
  calibration table. Reduction to the crank uses a fixed η=0.95 (see
  `01_mechanics/Losses_and_reduction_rationale_EN.md`).
- **Baseline runs:** record reference pulls for real engines to drive the
  wear-assessment analytics.

## Open decisions

- **Cockpit ↔ hostd stack (variant A)** — the product cockpit (`demo/`) pairs with
  the source-agnostic `hostd` backend. Whether the minimal Go-served `dashboard/` is
  retired or kept as a thin hostd UI is an open roadmap question; see
  `03_software/docs/adr/0011-dashboard-canon.md`.
- **Secrets management for production** — how live secrets (database, broker,
  analytics API key) are stored and rotated in the production deployment.

## Key references

- Operation and engineering: `USER_MANUAL.md`
- Deployment: `DEPLOYMENT.md`
- Architecture decisions: `03_software/docs/adr/`
- Telemetry contract: `03_software/contracts/Telemetry_contract_2.2.md`
- Calibration protocol: `03_software/docs/HW_SW_emulator/Stand_calibration.md`

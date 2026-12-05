# Third-party components

No third-party source code is copied into this repository. The components below are
fetched at build or run time. All libraries that are compiled into the project's own
binaries use permissive licenses compatible with Apache-2.0. No GPL code is included.

## Go host runtime (`03_software/services`, linked into `hostd`)

| Module | Version | License |
| --- | --- | --- |
| github.com/jackc/pgx/v5 | v5.5.5 | MIT |
| github.com/jackc/pgpassfile | v1.0.0 | MIT |
| github.com/jackc/pgservicefile | v0.0.0-20240606120523 | MIT |
| github.com/jackc/puddle/v2 | v2.2.2 | MIT |
| github.com/parquet-go/parquet-go | v0.30.1 | Apache-2.0 |
| github.com/parquet-go/bitpack | v1.0.0 | Apache-2.0 |
| github.com/parquet-go/jsonlite | v1.0.0 | MIT |
| github.com/andybalholm/brotli | v1.1.1 | MIT |
| github.com/klauspost/compress | v1.17.9 | BSD-3-Clause |
| github.com/pierrec/lz4/v4 | v4.1.21 | BSD-3-Clause |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause |
| github.com/twpayne/go-geom | v1.6.1 | BSD-2-Clause |
| golang.org/x/crypto | v0.17.0 | BSD-3-Clause |
| golang.org/x/sync | v0.17.0 | BSD-3-Clause |
| golang.org/x/sys | v0.38.0 | BSD-3-Clause |
| golang.org/x/text | v0.29.0 | BSD-3-Clause |
| google.golang.org/protobuf | v1.34.2 | BSD-3-Clause |

The full module list with checksums is in `03_software/services/go.sum`. Test-only
modules (testify, go-cmp and similar) are MIT or BSD.

## Firmware (`03_software/firmware`)

| Component | License | Notes |
| --- | --- | --- |
| Raspberry Pi Pico SDK | BSD-3-Clause | Not included; set `PICO_SDK_PATH`. |
| lwIP (via the Pico SDK) | BSD-3-Clause | Wi-Fi/MQTT variant only. |
| cyw43-driver (via the Pico SDK) | Raspberry Pi's cyw43-driver license | Wi-Fi/MQTT variant only. Its license allows use with Raspberry Pi RP2040 boards; read it before you redistribute a Wi-Fi firmware binary. |
| Arduino AVR core | LGPL-2.1 | Used by `arduino-cli` to build the Nano emulator; not included. This repository does not ship Nano binaries. |

## Cockpit (`03_software/demo/index.html`, loaded from a CDN at run time)

| Library | Version | License |
| --- | --- | --- |
| jsPDF | 2.5.1 | MIT |
| Eclipse Paho JavaScript MQTT client | 1.0.1 | EPL-2.0 or EDL-1.0 (dual) |

The cockpit API (`rotax_api.py`) uses the Python standard library and, optionally,
PyYAML (MIT) to read `config.yaml`.

## Python reference physics (`03_software/intelligence`)

No runtime dependencies. Development tools: pytest (MIT), ruff (MIT), black (MIT).

## Container images (Docker Compose, pulled at run time)

These run as separate, unmodified services; they are not linked into this project.

| Image | License |
| --- | --- |
| `eclipse-mosquitto:2.0` | EPL-2.0 or EDL-1.0 (dual) |
| `timescale/timescaledb-ha:pg16` | PostgreSQL License; TimescaleDB components under Apache-2.0 and the Timescale License (TSL) |
| `grafana/grafana:11.1.0` | AGPL-3.0 |
| `migrate/migrate:v4.17.1` | MIT |
| `golang:1.24-bookworm` (build stage) | BSD-3-Clause (Go), Debian packages under their own licenses |
| `gcr.io/distroless/static-debian12` (runtime base) | Apache-2.0 and Debian package licenses |
| `python:3.12-slim` | PSF-2.0, Debian package licenses |

Grafana is used as an unmodified separate service through its normal interfaces. If
you modify Grafana itself, the AGPL-3.0 applies to your changes.

## External services

- Anthropic API (optional): the cockpit can send a run summary to an LLM when you
  provide your own API key. Its terms of service apply to that use.

## Trademarks and manufacturer documents

Rotax (BRP-Rotax GmbH & Co KG) and Telma are trademarks of their owners. No
manufacturer logos or datasheets are included; the documentation links to the
manufacturers' pages.

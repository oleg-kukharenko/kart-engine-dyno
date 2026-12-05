#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Build the USB-serial (HIL) variant of the pico-daq firmware.
# No Wi-Fi or MQTT credentials are used here. For the Wi-Fi/MQTT variant run
# ./build_mqtt.sh (credentials come from a gitignored .env or are entered on site
# through the SoftAP provisioning page).
# Usage: ./build.sh [PICO_SDK_PATH]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUILD_DIR="${SCRIPT_DIR}/build"
PICO_SDK_PATH="${1:-${PICO_SDK_PATH:-$HOME/.local/share/pico-sdk}}"
PICO_BOARD="${PICO_BOARD:-pico_w}"

if [ ! -d "$PICO_SDK_PATH" ]; then
    echo "Error: PICO_SDK_PATH not found: $PICO_SDK_PATH" >&2
    echo "Usage: $0 [PICO_SDK_PATH]" >&2
    exit 1
fi

cmake -S "$SCRIPT_DIR" -B "$BUILD_DIR" -G Ninja \
    -DPICO_BOARD="$PICO_BOARD" \
    -DPICO_SDK_PATH="$PICO_SDK_PATH" \
    -DPICO_DAQ_NO_MQTT=1
cmake --build "$BUILD_DIR"
echo "Build complete: $BUILD_DIR/pico_daq.uf2"

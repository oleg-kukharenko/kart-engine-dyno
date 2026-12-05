#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Local integration test: start hostd, vps_receiver and simulate telemetry flow
# Usage: ./test_integration.sh

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVICES_DIR="${SCRIPT_DIR}/../services"

# Ports
HOSTD_PORT=8080
VPS_PORT=8081

# Cleanup on exit
cleanup() {
    echo "Cleaning up..."
    jobs -p | xargs -r kill 2>/dev/null || true
}
trap cleanup EXIT

# Build services
echo "Building services..."
cd "$SERVICES_DIR"
go build -o /tmp/hostd ./cmd/hostd
go build -o /tmp/vps_receiver ./cmd/vps_receiver

# Start hostd (local receiver)
echo "Starting hostd on :$HOSTD_PORT..."
HTTP_ADDR=":$HOSTD_PORT" /tmp/hostd &
HOSTD_PID=$!
sleep 1

# Start vps_receiver (VPS receiver)
echo "Starting vps_receiver on :$VPS_PORT..."
VPS_ADDR=":$VPS_PORT" /tmp/vps_receiver &
VPS_PID=$!
sleep 1

# Test healthz
echo "Testing /healthz..."
curl -sf http://localhost:$HOSTD_PORT/healthz | grep -q "ok" && echo "✓ hostd healthz ok"
curl -sf http://localhost:$VPS_PORT/healthz | grep -q "ok" && echo "✓ vps_receiver healthz ok"

# Simulate telemetry POST
echo "Simulating telemetry POST to hostd..."
TELEMETRY="H,10,1500\nD,1500,0.0,0,25\n"
curl -X POST -d "$TELEMETRY" -s http://localhost:$HOSTD_PORT/telemetry -w "Status: %{http_code}\n"

echo "Simulating telemetry POST to vps_receiver..."
curl -X POST -d "$TELEMETRY" -s http://localhost:$VPS_PORT/telemetry -w "Status: %{http_code}\n"

# Wait for background jobs to finish (or timeout)
wait $HOSTD_PID $VPS_PID 2>/dev/null || true

echo "Integration test completed!"

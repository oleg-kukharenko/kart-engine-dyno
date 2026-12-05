#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Create deploy/mosquitto/passwd from ROTAX_MQTT_USER / ROTAX_MQTT_PASS in deploy/.env.
# The broker runs with allow_anonymous false, so this file must exist before
# `docker compose up`. deploy/mosquitto/ is gitignored: never commit it.
# Usage (from 03_software/): ./deploy/mqtt_passwd.sh
set -euo pipefail
cd "$(dirname "$0")"
if [ ! -f .env ]; then
  echo "deploy/.env not found: cp deploy/.env.example deploy/.env and edit it first." >&2
  exit 1
fi
set -a; . ./.env; set +a
: "${ROTAX_MQTT_USER:=rotax}"
: "${ROTAX_MQTT_PASS:?set ROTAX_MQTT_PASS in deploy/.env}"
mkdir -p mosquitto
docker run --rm -e U="$ROTAX_MQTT_USER" -e P="$ROTAX_MQTT_PASS" \
  -v "$PWD/mosquitto:/m" eclipse-mosquitto:2.0 \
  sh -c 'rm -rf /m/passwd && mosquitto_passwd -b -c /m/passwd "$U" "$P" && chown mosquitto:mosquitto /m/passwd && chmod 600 /m/passwd'
echo "deploy/mosquitto/passwd created for user '$ROTAX_MQTT_USER'."

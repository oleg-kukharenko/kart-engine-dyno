# MQTT broker authentication (activation runbook)

**Why:** when the broker is network-exposed (`MQTT_BIND=0.0.0.0` in `deploy/.env`,
for a real Pico W over WiFi) it must **not** run with `allow_anonymous true` —
anyone on the LAN could inject fake telemetry or commands. This runbook switches
the broker to username/password auth. The firmware (`MQTT_USER`/`MQTT_PASS`),
`hostd` (`ROTAX_MQTT_USER`/`ROTAX_MQTT_PASS`) and the Go MQTT client already
support it; anonymous stays the default until you activate here.

> ⚠️ Order matters. Enabling auth on the broker **before** the Pico has
> credentials will drop the live Pico link. Do the reflash (steps 2–3) first,
> then flip the broker (steps 4–6).

## 1. Generate the password file

```bash
cd 03_software
mkdir -p deploy/mosquitto
docker run --rm -v "$PWD/deploy/mosquitto:/m" eclipse-mosquitto:2.0 \
  mosquitto_passwd -b -c /m/passwd rotax 'CHOOSE_A_STRONG_PASSWORD'
chmod 600 deploy/mosquitto/passwd
```
(`deploy/mosquitto/` is gitignored — never commit the passwd file.)

## 2. Put the credentials in the two `.env` files (never in git)

`deploy/.env` (host side):
```bash
ROTAX_MQTT_USER=rotax
ROTAX_MQTT_PASS=CHOOSE_A_STRONG_PASSWORD
```
`firmware/pico-daq/.env` (Pico build side):
```bash
MQTT_USER=rotax
MQTT_PASS=CHOOSE_A_STRONG_PASSWORD
```

## 3. Rebuild and reflash the Pico W

```bash
cd firmware/pico-daq && ./build_mqtt.sh
# hold BOOTSEL, plug USB, copy build/mqtt/pico_daq.uf2 to RPI-RP2
```
The Pico now sends the username/password in its MQTT CONNECT. (Empty
`MQTT_USER` = anonymous, unchanged.)

## 4. Switch the broker to auth

Edit `deploy/mosquitto.conf`:
```conf
allow_anonymous false
password_file /mosquitto/config/passwd
```

## 5. Mount the passwd file into the broker

In `deploy/docker-compose.yml`, under the `mqtt` service `volumes:` add:
```yaml
      - ./mosquitto/passwd:/mosquitto/config/passwd:ro
```

## 6. Restart the broker and host

```bash
docker compose -f deploy/docker-compose.yml up -d --force-recreate mqtt hostd
```

## 7. Verify

```bash
# anonymous must now be refused:
docker run --rm --network host eclipse-mosquitto:2.0 \
  mosquitto_sub -h 127.0.0.1 -p 11883 -t 'stand/#' -C 1 -W 3 ; echo "exit=$?"   # non-zero = good
# with credentials it works:
docker run --rm --network host eclipse-mosquitto:2.0 \
  mosquitto_sub -h 127.0.0.1 -p 11883 -u rotax -P 'CHOOSE_A_STRONG_PASSWORD' -t 'stand/#' -C 1 -W 5
# hostd + Pico telemetry back online:
curl -fsS http://127.0.0.1:${HOSTD_PORT:-18080}/api/v1/status
```

## Rollback

Set `allow_anonymous true`, remove the `password_file` line, restart `mqtt`.
The Pico keeps working (it just also sends unused credentials).

## Alternative: no exposure at all

If the Pico does not need this broker over the network, revert
`MQTT_BIND=127.0.0.1:` in `deploy/.env` and keep the broker loopback-only — then
auth is optional. Auth is required only because the broker is bound to `0.0.0.0`.

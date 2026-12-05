# SPDX-License-Identifier: Apache-2.0
PICO_SDK_PATH ?= $(HOME)/.local/share/pico-sdk
PICO_BUILD_DIR ?= ../firmware/pico-daq/build
PICO_BOARD ?= pico_w
MQTT_PORT ?= 1883
MQTT_STAND_ID ?= rotax-kz-ok
NANO_FQBN ?= arduino:avr:nano
NANO_SKETCH ?= ../firmware/nano-emulator/nano_dyno_emulator
PYTHON ?= ../intelligence/.venv/bin/python
MIGRATE ?= migrate
export PATH := $(HOME)/go/bin:$(HOME)/.local/bin:$(PATH)

.PHONY: lint build build-nano build-pico test test-pico-core migrate-check containers compose-config deploy-smoke backup-check

lint:
	cd ../services && golangci-lint run ./...
	cd ../intelligence && .venv/bin/ruff check . && .venv/bin/black --check .

build: build-nano build-pico
	cd ../services && go build ./...
	cd ../intelligence && $(PYTHON) -m pip install -e .

build-nano:
	arduino-cli compile --fqbn $(NANO_FQBN) $(NANO_SKETCH)

build-pico:
	# USB-only firmware. For the WiFi+MQTT variant use firmware/pico-daq/build_mqtt.sh
	# (credentials come from a gitignored .env, never from -D defines or make args).
	cmake -S ../firmware/pico-daq -B "$(PICO_BUILD_DIR)" -G Ninja -DPICO_BOARD="$(PICO_BOARD)" -DPICO_SDK_PATH="$(PICO_SDK_PATH)"
	cmake --build "$(PICO_BUILD_DIR)"

test:
	$(MAKE) test-pico-core
	cd ../services && go test ./...
	cd ../intelligence && .venv/bin/pytest -q

test-pico-core:
	test_bin=$$(mktemp /tmp/pico_daq_core_test.XXXXXX); \
	gcc -std=c11 -Wall -Wextra -Werror -I../firmware/pico-daq/include \
		../firmware/pico-daq/src/pico_daq_core.c \
		../firmware/pico-daq/tests/test_pico_daq_core.c \
		-lm -o $$test_bin; \
	$$test_bin; \
	rm -f $$test_bin

migrate-check:
	@test "$${ALLOW_DESTRUCTIVE:-}" = "1" || { echo "migrate-check runs 'down -all' and WIPES the target DB; re-run with ALLOW_DESTRUCTIVE=1 against a disposable DB only."; exit 1; }
	$(MIGRATE) -path ../db/migrations -database "$${DATABASE_URL:-postgres://postgres:dev@localhost:15432/postgres?sslmode=disable}" up
	$(MIGRATE) -path ../db/migrations -database "$${DATABASE_URL:-postgres://postgres:dev@localhost:15432/postgres?sslmode=disable}" down -all

compose-config:
	docker compose -f docker-compose.yml config >/dev/null

containers: compose-config
	docker compose -f docker-compose.yml build hostd

deploy-smoke: compose-config
	./smoke.sh
	docker compose -f docker-compose.yml ps

backup-check:
	test -n "$${BACKUP_FILE}" || (echo "Set BACKUP_FILE=backups/postgres/rotax_...dump" && exit 1)
	pg_restore --list "$${BACKUP_FILE}" >/dev/null
	sha256sum -c "$${BACKUP_FILE}.sha256"

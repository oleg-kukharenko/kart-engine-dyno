// SPDX-License-Identifier: Apache-2.0
#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef enum {
    PICO_MODE_OFF = 0,
    PICO_MODE_RPM_HOLD = 1,
    PICO_MODE_THROTTLE_DIRECT = 2,
} pico_mode_t;

typedef enum {
    PICO_RUN_STOP = 0,
    PICO_RUN_IGNITION = 1,
    PICO_RUN_START = 2,
} pico_run_t;

typedef struct {
    pico_mode_t mode;
    int sp;
    int brake;
    pico_run_t run;
    uint64_t seq;
    bool has_seq;
} pico_command_t;

typedef struct {
    float rpm;
    float torque_nm;
    float temp_c;
    bool estop;
    bool temp_fault; // thermocouple/ADC fault — treated as over-temperature (fail-safe)
    // Contract 2.2 engine-side channel (removable inline torque sensor, high-rpm
    // side). Zero when no sensor is fitted; the frame stays valid (2.2 with zeros).
    float torque_engine_nm; // crank torque, N·m
    float rpm_engine;       // crank rpm
} pico_sample_t;

typedef struct {
    pico_mode_t mode;
    int throttle;
    int brake;
    pico_run_t run;
    float power_w;
    bool failsafe;
    bool watchdog_expired;
    uint64_t seq;
    bool has_seq;
} pico_output_t;

typedef struct {
    float kp;
    float ki;
    float kd;
    int min_throttle;
    int max_throttle;
    uint32_t command_watchdog_ms;
    float max_rpm;
    float max_temp_c;
    float temp_hysteresis_c; // clear the latched over-temp only below max_temp_c - this
    float rpm_hysteresis;    // clear the latched over-rpm only below max_rpm - this
} pico_config_t;

typedef struct {
    pico_config_t config;
    pico_command_t command;
    bool have_command;
    uint32_t last_command_ms;
    float integral;
    float previous_error;
    bool have_previous_error;
    int throttle;
    int last_brake;     // last applied brake, held on non-thermal failsafe
    bool fault_latched; // latched over-temp/over-rpm/estop fault (needs safe + STOP to clear)
    pico_output_t output;
} pico_core_t;

pico_config_t pico_default_config(void);
void pico_core_init(pico_core_t *core, pico_config_t config);
void pico_core_accept_command(pico_core_t *core, pico_command_t command, uint32_t now_ms);
pico_output_t pico_core_step(pico_core_t *core, pico_sample_t sample, uint32_t now_ms, float dt_s);

int pico_parse_command(const char *line, pico_command_t *out);
int pico_format_telemetry(char *buf, size_t buf_size, pico_sample_t sample, pico_output_t output);

float pico_power_w(float torque_nm, float rpm);
int pico_clamp_int(int value, int min_value, int max_value);

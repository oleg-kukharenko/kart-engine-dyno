// SPDX-License-Identifier: Apache-2.0
#include "pico_daq_core.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum {
    COMMAND_MIN = 0,
    COMMAND_MAX = 1000,
    RPM_MAX_PROTOCOL = 16000,
};

pico_config_t pico_default_config(void) {
    pico_config_t config = {
        .kp = 0.18f,
        .ki = 0.045f,
        .kd = 0.0f,
        .min_throttle = 0,
        .max_throttle = 1000,
        .command_watchdog_ms = 100,
        .max_rpm = 16000.0f,
        .max_temp_c = 320.0f,
        .temp_hysteresis_c = 15.0f,
        .rpm_hysteresis = 500.0f,
    };
    return config;
}

void pico_core_init(pico_core_t *core, pico_config_t config) {
    memset(core, 0, sizeof(*core));
    core->config = config;
    core->command.mode = PICO_MODE_OFF;
    core->command.run = PICO_RUN_STOP;
    core->output.mode = PICO_MODE_OFF;
    core->output.run = PICO_RUN_STOP;
}

void pico_core_accept_command(pico_core_t *core, pico_command_t command, uint32_t now_ms) {
    core->command = command;
    core->have_command = true;
    core->last_command_ms = now_ms;
    if (command.mode != PICO_MODE_RPM_HOLD) {
        core->integral = 0.0f;
        core->previous_error = 0.0f;
        core->have_previous_error = false;
    }
}

pico_output_t pico_core_step(pico_core_t *core, pico_sample_t sample, uint32_t now_ms, float dt_s) {
    pico_output_t output = {
        .mode = PICO_MODE_OFF,
        .throttle = 0,
        .brake = 0,
        .run = PICO_RUN_STOP,
        .power_w = pico_power_w(sample.torque_nm, sample.rpm),
    };

    bool watchdog = !core->have_command ||
                    (now_ms - core->last_command_ms) > core->config.command_watchdog_ms;

    bool overtemp = core->config.max_temp_c > 0.0f && sample.temp_c >= core->config.max_temp_c;
    bool overspeed = core->config.max_rpm > 0.0f && sample.rpm >= core->config.max_rpm;
    // A thermocouple/ADC fault is treated as over-temperature: a broken sensor
    // must fail safe, not silently disable thermal protection.
    bool trip = sample.estop || overspeed || overtemp || sample.temp_fault;

    // Latch the over-limit fault so it does not chatter at the threshold. Clear
    // only once the readings are safely back within limits (hysteresis) AND the
    // operator has commanded a stop — preventing an auto-restart into the fault.
    if (trip) {
        core->fault_latched = true;
    }
    if (core->fault_latched) {
        bool temp_ok = core->config.max_temp_c <= 0.0f ||
                       sample.temp_c < core->config.max_temp_c - core->config.temp_hysteresis_c;
        bool rpm_ok = core->config.max_rpm <= 0.0f ||
                      sample.rpm < core->config.max_rpm - core->config.rpm_hysteresis;
        if (!sample.estop && !sample.temp_fault && temp_ok && rpm_ok &&
            core->command.run == PICO_RUN_STOP) {
            core->fault_latched = false;
        }
    }
    bool hard_limit = trip || core->fault_latched;

    if (watchdog || hard_limit || core->command.mode == PICO_MODE_OFF || core->command.run == PICO_RUN_STOP) {
        core->throttle = 0;
        core->integral = 0.0f;
        core->previous_error = 0.0f;
        core->have_previous_error = false;
        // Cut throttle (0) and ignition (run=STOP). For the brake: hold the last
        // applied load so a sudden load-dump can't let RPM flare during the
        // ignition-cut latency — EXCEPT on a thermal fault, where we dump the
        // retarder load so it stops heating.
        bool thermal = overtemp || sample.temp_fault ||
                       (core->fault_latched && core->config.max_temp_c > 0.0f &&
                        sample.temp_c >= core->config.max_temp_c - core->config.temp_hysteresis_c);
        output.brake = thermal ? 0 : pico_clamp_int(core->last_brake, COMMAND_MIN, COMMAND_MAX);
        output.failsafe = watchdog || hard_limit;
        output.watchdog_expired = watchdog;
        output.seq = core->command.seq;
        output.has_seq = core->command.has_seq;
        core->last_brake = output.brake;
        core->output = output;
        return output;
    }

    output.mode = core->command.mode;
    output.brake = pico_clamp_int(core->command.brake, COMMAND_MIN, COMMAND_MAX);
    output.run = core->command.run;
    output.seq = core->command.seq;
    output.has_seq = core->command.has_seq;

    switch (core->command.mode) {
    case PICO_MODE_THROTTLE_DIRECT:
        core->throttle = pico_clamp_int(core->command.sp, core->config.min_throttle, core->config.max_throttle);
        break;
    case PICO_MODE_RPM_HOLD: {
        float target = (float)pico_clamp_int(core->command.sp, 0, RPM_MAX_PROTOCOL);
        float error = target - sample.rpm;
        float derivative = 0.0f;
        if (dt_s > 0.0f) {
            core->integral += error * dt_s;
            if (core->have_previous_error) {
                derivative = (error - core->previous_error) / dt_s;
            }
        }
        core->previous_error = error;
        core->have_previous_error = true;

        float throttle = core->config.kp * error + core->config.ki * core->integral + core->config.kd * derivative;
        int clamped = pico_clamp_int((int)lroundf(throttle), core->config.min_throttle, core->config.max_throttle);
        if (clamped == core->config.min_throttle || clamped == core->config.max_throttle) {
            core->integral -= error * dt_s;
        }
        core->throttle = clamped;
        break;
    }
    default:
        core->throttle = 0;
        output.mode = PICO_MODE_OFF;
        output.run = PICO_RUN_STOP;
        output.brake = 0;
        output.failsafe = true;
        break;
    }

    output.throttle = pico_clamp_int(core->throttle, COMMAND_MIN, COMMAND_MAX);
    core->last_brake = output.brake; // remember for the failsafe brake-hold
    core->output = output;
    return output;
}

int pico_parse_command(const char *line, pico_command_t *out) {
    if (line == NULL || out == NULL || line[0] != 'C') {
        return -1;
    }

    char buf[96];
    size_t len = strcspn(line, "\r\n");
    if (len >= sizeof(buf)) {
        return -1;
    }
    memcpy(buf, line, len);
    buf[len] = '\0';

    char *field = strtok(buf, ",");
    int values[4] = {0};
    for (int i = 0; i < 4; i++) {
        field = strtok(NULL, ",");
        if (field == NULL) {
            return -1;
        }
        char *end = NULL;
        long value = strtol(field, &end, 10);
        if (*end != '\0') {
            return -1;
        }
        values[i] = (int)value;
    }

    pico_command_t cmd = {
        .mode = (pico_mode_t)values[0],
        .sp = values[1],
        .brake = values[2],
        .run = (pico_run_t)values[3],
    };
    if (cmd.mode < PICO_MODE_OFF || cmd.mode > PICO_MODE_THROTTLE_DIRECT) {
        return -1;
    }
    if (cmd.run < PICO_RUN_STOP || cmd.run > PICO_RUN_START) {
        return -1;
    }
    if (cmd.sp < 0 || cmd.brake < 0 || cmd.brake > COMMAND_MAX) {
        return -1;
    }
    if (cmd.mode == PICO_MODE_RPM_HOLD && cmd.sp > RPM_MAX_PROTOCOL) {
        return -1;
    }
    if (cmd.mode != PICO_MODE_RPM_HOLD && cmd.sp > COMMAND_MAX) {
        return -1;
    }

    field = strtok(NULL, ",");
    if (field != NULL) {
        char *end = NULL;
        unsigned long long seq = strtoull(field, &end, 10);
        if (*end != '\0') {
            return -1;
        }
        cmd.seq = (uint64_t)seq;
        cmd.has_seq = true;
        if (strtok(NULL, ",") != NULL) {
            return -1;
        }
    }

    *out = cmd;
    return 0;
}

int pico_format_telemetry(char *buf, size_t buf_size, pico_sample_t sample, pico_output_t output) {
    // Clamp the primary channel to the contract ranges (telemetry.md): hostd
    // DecodeTelemetry now rejects the WHOLE frame when they are exceeded, so a sensor
    // glitch (e.g. torque >400 N·m) must not drop the entire frame.
    int rpm = pico_clamp_int((int)lroundf(sample.rpm), 0, RPM_MAX_PROTOCOL);
    int torque_x10 = pico_clamp_int((int)lroundf(sample.torque_nm * 10.0f), -500, 4000);
    int power = pico_clamp_int((int)lroundf(output.power_w), 0, 120000);
    int temp_x10 = pico_clamp_int((int)lroundf(sample.temp_c * 10.0f), -400, 10000);
    int mode = (int)output.mode;
    // Contract 2.2 engine-side channel (0 when no inline torque sensor is fitted).
    // Clamp to the contract range [0..100] N·m (×10): hostd DecodeTelemetry
    // rejects the WHOLE frame when torque_engine is outside [0,100], so one bad reading
    // of the 2nd channel must not drop the primary axle channel.
    int torque_eng_x10 = pico_clamp_int((int)lroundf(sample.torque_engine_nm * 10.0f), 0, 1000);
    int rpm_eng = pico_clamp_int((int)lroundf(sample.rpm_engine), 0, 20000);

    if (output.has_seq) {
        return snprintf(buf, buf_size, "D,%d,%d,%d,%d,%d,%d,%d,%d,%llu",
                        rpm, torque_x10, power, temp_x10, output.throttle, mode,
                        torque_eng_x10, rpm_eng, (unsigned long long)output.seq);
    }
    return snprintf(buf, buf_size, "D,%d,%d,%d,%d,%d,%d,%d,%d",
                    rpm, torque_x10, power, temp_x10, output.throttle, mode,
                    torque_eng_x10, rpm_eng);
}

float pico_power_w(float torque_nm, float rpm) {
    const float pi = 3.14159265358979323846f;
    return torque_nm * (2.0f * pi * rpm / 60.0f);
}

int pico_clamp_int(int value, int min_value, int max_value) {
    if (value < min_value) {
        return min_value;
    }
    if (value > max_value) {
        return max_value;
    }
    return value;
}

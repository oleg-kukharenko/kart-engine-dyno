// SPDX-License-Identifier: Apache-2.0
#include "pico_daq_core.h"

#include <math.h>
#include <stdio.h>
#include <string.h>

static int failures;

static void expect_true(int cond, const char *msg) {
    if (!cond) {
        fprintf(stderr, "FAIL: %s\n", msg);
        failures++;
    }
}

static void test_parse_command_21(void) {
    pico_command_t cmd;
    expect_true(pico_parse_command("C,1,7200,240,1,42", &cmd) == 0, "parse valid command");
    expect_true(cmd.mode == PICO_MODE_RPM_HOLD, "mode rpm hold");
    expect_true(cmd.sp == 7200, "sp");
    expect_true(cmd.brake == 240, "brake");
    expect_true(cmd.run == PICO_RUN_IGNITION, "run");
    expect_true(cmd.has_seq && cmd.seq == 42, "seq");
    expect_true(pico_parse_command("C,1,20000,0,1", &cmd) != 0, "reject rpm out of range");
}

static void test_throttle_direct(void) {
    pico_core_t core;
    pico_core_init(&core, pico_default_config());
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT,
        .sp = 550,
        .brake = 120,
        .run = PICO_RUN_IGNITION,
    }, 10);
    pico_output_t out = pico_core_step(&core, (pico_sample_t){.rpm = 1000, .temp_c = 80}, 20, 0.02f);
    expect_true(out.mode == PICO_MODE_THROTTLE_DIRECT, "direct mode");
    expect_true(out.throttle == 550, "direct throttle");
    expect_true(out.brake == 120, "direct brake");
    expect_true(out.run == PICO_RUN_IGNITION, "direct run");
}

static void test_rpm_hold_local_pid(void) {
    pico_core_t core;
    pico_core_init(&core, pico_default_config());
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_RPM_HOLD,
        .sp = 4000,
        .brake = 200,
        .run = PICO_RUN_IGNITION,
    }, 0);
    pico_output_t low = pico_core_step(&core, (pico_sample_t){.rpm = 2500, .temp_c = 80}, 20, 0.02f);
    pico_output_t high = pico_core_step(&core, (pico_sample_t){.rpm = 4500, .temp_c = 80}, 40, 0.02f);
    expect_true(low.mode == PICO_MODE_RPM_HOLD, "rpm hold mode");
    expect_true(low.throttle > high.throttle, "pid reduces throttle above target");
    expect_true(low.brake == 200 && high.brake == 200, "brake setpoint is not pid output");
}

static void test_watchdog_and_limits_go_safe(void) {
    pico_core_t core;
    pico_config_t cfg = pico_default_config();
    cfg.command_watchdog_ms = 100;
    cfg.max_rpm = 6000;
    cfg.max_temp_c = 250;
    pico_core_init(&core, cfg);
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT,
        .sp = 800,
        .brake = 300,
        .run = PICO_RUN_IGNITION,
    }, 0);

    pico_output_t stale = pico_core_step(&core, (pico_sample_t){.rpm = 3000, .temp_c = 90}, 150, 0.02f);
    expect_true(stale.mode == PICO_MODE_OFF && stale.throttle == 0 && stale.brake == 0, "watchdog off");
    expect_true(stale.failsafe && stale.watchdog_expired, "watchdog flags");

    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT,
        .sp = 800,
        .brake = 300,
        .run = PICO_RUN_IGNITION,
    }, 200);
    pico_output_t hot = pico_core_step(&core, (pico_sample_t){.rpm = 3000, .temp_c = 260}, 220, 0.02f);
    expect_true(hot.mode == PICO_MODE_OFF && hot.failsafe, "temp limit off");

    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT,
        .sp = 800,
        .brake = 300,
        .run = PICO_RUN_IGNITION,
    }, 300);
    pico_output_t estop = pico_core_step(&core, (pico_sample_t){.rpm = 3000, .temp_c = 90, .estop = true}, 320, 0.02f);
    expect_true(estop.mode == PICO_MODE_OFF && estop.failsafe, "estop off");
}

static void test_safety_latch_and_brake_hold(void) {
    pico_core_t core;
    pico_config_t cfg = pico_default_config();
    cfg.command_watchdog_ms = 100;
    cfg.max_rpm = 6000;
    cfg.max_temp_c = 250;
    cfg.temp_hysteresis_c = 15;
    pico_core_init(&core, cfg);

    // Normal run establishes the applied brake.
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT, .sp = 800, .brake = 300, .run = PICO_RUN_IGNITION}, 0);
    pico_output_t ok = pico_core_step(&core, (pico_sample_t){.rpm = 3000, .temp_c = 90}, 10, 0.02f);
    expect_true(!ok.failsafe && ok.brake == 300, "normal brake applied");

    // Broken thermocouple must fail safe (over-temp) and dump the load.
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT, .sp = 800, .brake = 300, .run = PICO_RUN_IGNITION}, 20);
    pico_output_t tcf = pico_core_step(&core,
        (pico_sample_t){.rpm = 3000, .temp_c = 90, .temp_fault = true}, 30, 0.02f);
    expect_true(tcf.failsafe && tcf.mode == PICO_MODE_OFF && tcf.brake == 0, "tc fault trips + dumps load");

    // Sensor recovers but IGNITION is still commanded -> latch keeps it safe.
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT, .sp = 800, .brake = 300, .run = PICO_RUN_IGNITION}, 40);
    pico_output_t held = pico_core_step(&core, (pico_sample_t){.rpm = 3000, .temp_c = 90}, 50, 0.02f);
    expect_true(held.failsafe, "fault latched until acknowledged");

    // Operator commands STOP with safe readings -> latch clears; run resumes.
    pico_core_accept_command(&core, (pico_command_t){.mode = PICO_MODE_OFF, .run = PICO_RUN_STOP}, 60);
    (void)pico_core_step(&core, (pico_sample_t){.rpm = 1000, .temp_c = 90}, 70, 0.02f);
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT, .sp = 500, .brake = 400, .run = PICO_RUN_IGNITION}, 80);
    pico_output_t back = pico_core_step(&core, (pico_sample_t){.rpm = 2000, .temp_c = 90}, 90, 0.02f);
    expect_true(!back.failsafe && back.throttle == 500 && back.brake == 400, "recovers after stop+safe");

    // Over-speed (non-thermal) failsafe HOLDS the last applied brake — no load dump.
    pico_core_accept_command(&core, (pico_command_t){
        .mode = PICO_MODE_THROTTLE_DIRECT, .sp = 800, .brake = 400, .run = PICO_RUN_IGNITION}, 100);
    pico_output_t over = pico_core_step(&core, (pico_sample_t){.rpm = 7000, .temp_c = 90}, 110, 0.02f);
    expect_true(over.failsafe && over.throttle == 0 && over.brake == 400, "overspeed holds brake, no load dump");
}

static void test_format_telemetry_21(void) {
    char buf[96];
    pico_sample_t sample = {.rpm = 3600.4f, .torque_nm = 12.34f, .temp_c = 95.6f};
    pico_output_t out = {
        .mode = PICO_MODE_RPM_HOLD,
        .throttle = 640,
        .power_w = pico_power_w(sample.torque_nm, sample.rpm),
        .seq = 7,
        .has_seq = true,
    };
    int n = pico_format_telemetry(buf, sizeof(buf), sample, out);
    expect_true(n > 0 && n < (int)sizeof(buf), "format length");
    expect_true(strcmp(buf, "D,3600,123,4653,956,640,1,0,0,7") == 0, "format protocol 2.2 (no engine sensor)");
}

static void test_format_telemetry_22_engine(void) {
    char buf[96];
    pico_sample_t sample = {.rpm = 2350.0f, .torque_nm = 20.5f, .temp_c = 148.0f,
                            .torque_engine_nm = 21.4f, .rpm_engine = 11750.0f};
    pico_output_t out = {
        .mode = PICO_MODE_RPM_HOLD, .throttle = 640,
        .power_w = pico_power_w(sample.torque_nm, sample.rpm), .seq = 7, .has_seq = true,
    };
    int n = pico_format_telemetry(buf, sizeof(buf), sample, out);
    expect_true(n > 0 && n < (int)sizeof(buf), "format 2.2 length");
    expect_true(strcmp(buf, "D,2350,205,5045,1480,640,1,214,11750,7") == 0, "format 2.2 with engine channel");
}

static void test_format_telemetry_engine_clamp(void) {
    // Out-of-range engine torque (noise pickup/corrupt frame) must be clamped to
    // the contract [0..100] N·m rather than drop the whole frame in hostd DecodeTelemetry.
    char buf[96];
    pico_sample_t hi = {.rpm = 2350.0f, .torque_nm = 20.5f, .temp_c = 148.0f,
                        .torque_engine_nm = 500.0f, .rpm_engine = 11750.0f};
    pico_output_t out = {.mode = PICO_MODE_RPM_HOLD, .throttle = 640,
                         .power_w = pico_power_w(hi.torque_nm, hi.rpm), .seq = 7, .has_seq = true};
    pico_format_telemetry(buf, sizeof(buf), hi, out);
    expect_true(strcmp(buf, "D,2350,205,5045,1480,640,1,1000,11750,7") == 0, "engine torque clamped high");

    pico_sample_t lo = hi;
    lo.torque_engine_nm = -30.0f; // overrun/engine-braking glitch
    pico_format_telemetry(buf, sizeof(buf), lo, out);
    expect_true(strcmp(buf, "D,2350,205,5045,1480,640,1,0,11750,7") == 0, "engine torque clamped low");
}

static void test_format_telemetry_primary_clamp(void) {
    // An out-of-range primary channel must be clamped to the contract ranges
    // (telemetry.md) rather than exceed them, otherwise hostd DecodeTelemetry drops the frame.
    char buf[96];
    pico_sample_t p = {.rpm = 20000.0f, .torque_nm = 500.0f, .temp_c = 1200.0f};
    pico_output_t out = {.mode = PICO_MODE_RPM_HOLD, .throttle = 640,
                         .power_w = 200000.0f, .seq = 7, .has_seq = true};
    pico_format_telemetry(buf, sizeof(buf), p, out);
    expect_true(strcmp(buf, "D,16000,4000,120000,10000,640,1,0,0,7") == 0, "primary channel clamped");
}

int main(void) {
    test_parse_command_21();
    test_throttle_direct();
    test_rpm_hold_local_pid();
    test_watchdog_and_limits_go_safe();
    test_safety_latch_and_brake_hold();
    test_format_telemetry_21();
    test_format_telemetry_22_engine();
    test_format_telemetry_engine_clamp();
    test_format_telemetry_primary_clamp();
    return failures == 0 ? 0 : 1;
}

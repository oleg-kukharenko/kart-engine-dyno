// SPDX-License-Identifier: Apache-2.0
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "hardware/gpio.h"
#include "hardware/pwm.h"
#include "hardware/pio.h"
#include "hardware/uart.h"
#include "hardware/clocks.h"
#include "hardware/sync.h"
#include "pico/stdlib.h"

#include "pico_daq_core.h"
#include "pinmap.h"
#include "rpm_period.pio.h"
#include "max31855.pio.h"
#include "hx711.pio.h"

#ifdef PICO_DAQ_MQTT
#include "wifi_config.h"

#include "lwip/apps/mqtt.h"
#include "lwip/ip_addr.h"
#include "lwip/timeouts.h"
#include "pico/cyw43_arch.h"
#include "wifi_provision.h"

#ifndef WIFI_COUNTRY_A
#define WIFI_COUNTRY_A 'X'
#define WIFI_COUNTRY_B 'X'
#endif
// Build-time credential fallbacks. Flash (SoftAP portal) creds override these;
// an empty SSID here with no flash creds sends the node into SoftAP setup.
#ifndef WIFI_SSID
#define WIFI_SSID ""
#endif
#ifndef WIFI_PASS
#define WIFI_PASS ""
#endif
#ifndef MQTT_HOST
#define MQTT_HOST ""
#endif
// Optional MQTT broker auth. Empty (sizeof==1) -> anonymous (NULL fields).
#ifndef MQTT_USER
#define MQTT_USER ""
#endif
#ifndef MQTT_PASS
#define MQTT_PASS ""
#endif
#endif

enum {
    CONTROL_PERIOD_MS = 20,
    TELEMETRY_PERIOD_MS = 20,
    RPM_TEETH_PRESENT = 58,   // teeth physically present on the 60-2 ring (2 missing)
    // PERIOD capture (edge→edge) measures one tooth pitch = 1/60 rev, so the divisor
    // = number of POSITIONS (60), not teeth present (58). The (old) counting method divided
    // by 58 because it counted edges per rev; the period method needs 60 (else +60/58 = +3.4%).
    RPM_TEETH_TOTAL = 60,
    RPM_GAP_RATIO_X100 = 200,  // period >2.0× the previous valid one = 60-2 missing-tooth gap,
                               // not a real slowdown (the shaft cannot lose that much in one pitch)
    RPM_MAX_VALID = 30000,    // rpm above this is a glitch (impossibly short period), discard
    RPM_ZERO_TIMEOUT_MS = 300, // no new period for longer than this: signal lost, rpm = 0
    // 2nd channel: engine rpm is a simple pickup, 1 pulse/rev (matches the
    // Nano emulator: D12 = engine_rpm/60). To be verified on the real sensor.
    ENGINE_RPM_PULSES_PER_REV = 1,
    ENGINE_UART_BAUD = 38400,   // 2nd channel: engine torque UART1 (GP9 RX / GP4 TX); == Nano TX

    ENGINE_TRQ_TIMEOUT_MS = 500, // no "T," frame for longer than this: engine torque = 0
    TEMP_FAULT_STREAK = 5, // MAX fault bit must persist for N consecutive reads (else it is a transient)
    PWM_WRAP = 999,
    CONFIG_PAYLOAD_SIZE = 160,
#ifdef PICO_DAQ_MQTT
    MQTT_RETRY_MS = 5000,
    MQTT_TOPIC_SIZE = 96,
#endif
};

// RPM input uses hardware period capture on PIO (not edge counting): immune to
// edge doubling and window jitter. One SM per channel (axle GP3, engine GP1).
static PIO rpm_pio = pio0;
static uint rpm_pio_offset;
static float rpm_pio_clk_hz;
static uint rpm_sm_axle;
static uint rpm_sm_engine;
static float rpm_axle_hold;      // last valid value (held between reads)
static float rpm_engine_hold;
static uint32_t rpm_axle_seen_ms;
static uint32_t rpm_engine_seen_ms;
static float rpm_axle_last_period_s; // previous valid axle period, for 60-2 gap detection
static uint8_t rpm_axle_gap_skips;   // how many consecutive "long" periods were discarded as a gap
// MAX31855 thermocouple: non-blocking read by a dedicated SM on pio1 (see max31855.pio).
static PIO temp_pio = pio1;
static uint temp_sm;
static uint temp_pio_offset;
static uint32_t max31855_last_raw;   // last raw word (held between reads)
static bool max31855_have_raw;       // whether at least one valid read has arrived
// HX711 (torque): non-blocking read by a dedicated SM on pio1 (see hx711.pio).
static uint hx_sm;
static uint hx_pio_offset;
static int32_t hx711_last_raw;       // last raw value (sign-extended)
static bool hx711_have_raw;
// Both new sensors (MAX31855 + HX711) are on pio1 via temp_pio (rpm is on pio0).
// 2nd channel: engine torque over UART1 (RX=GP9). Frame "T,<N·m*10>\n".
static char eng_rx_buf[16];
static uint8_t eng_rx_len;
static float engine_torque_hold;
static uint32_t engine_torque_seen_ms;
static pico_core_t core;
static pico_sample_t last_sample;
static pico_output_t last_output;
static bool temp_fault_flag; // set by temp_read() on a MAX31855 fault

#ifdef PICO_DAQ_MQTT
static mqtt_client_t *mqtt_client;
static ip_addr_t mqtt_server;
static bool mqtt_network_ready;
static bool mqtt_connected;
static uint32_t mqtt_next_retry_ms;
static bool wifi_hw_ready;
static bool wifi_link_up;
static uint32_t wifi_next_retry_ms;
static bool wifi_scan_started;
static bool wifi_scan_done;
static uint32_t wifi_scan_at_ms;
static char wifi_ssid[33];  // effective creds: flash portal overrides build-time
static char wifi_pass[64];
static char wifi_host[40];
static int wifi_fail_count;
static char mqtt_topic_telemetry[MQTT_TOPIC_SIZE];
static char mqtt_topic_cmd[MQTT_TOPIC_SIZE];
static char mqtt_topic_status[MQTT_TOPIC_SIZE];
static char mqtt_topic_config[MQTT_TOPIC_SIZE];
static char mqtt_incoming_topic[MQTT_TOPIC_SIZE];
static char mqtt_incoming_payload[CONFIG_PAYLOAD_SIZE];
static size_t mqtt_incoming_len;
#endif

static uint32_t now_ms(void); // defined below; needed in rpm_pio_read

static void rpm_pio_init(void) {
    rpm_pio_clk_hz = (float)clock_get_hz(clk_sys); // PIO at the system clock (clkdiv=1)
    rpm_pio_offset = pio_add_program(rpm_pio, &rpm_period_program);
    rpm_sm_axle = pio_claim_unused_sm(rpm_pio, true);
    rpm_period_program_init(rpm_pio, rpm_sm_axle, rpm_pio_offset, PIN_RPM);
    rpm_sm_engine = pio_claim_unused_sm(rpm_pio, true);
    rpm_period_program_init(rpm_pio, rpm_sm_engine, rpm_pio_offset, PIN_ENGINE_RPM);
}

// Reads the fresh period from the PIO RX FIFO -> rpm. Holds the last valid value
// between reads; zeroes it on timeout (signal lost -> SM stuck in wait, FIFO empty).
// last_period_s/gap_skips != NULL: 60-2 channel with a gap (axle), the long gap period
// is discarded. For the engine (1 pulse/rev, no gap) NULL is passed: gap logic off.
static float rpm_pio_read(uint sm, float pulses_per_rev, float *hold, uint32_t *seen_ms,
                          float *last_period_s, uint8_t *gap_skips) {
    bool got = false;
    uint32_t raw = 0;
    int guard = 8; // FIFO is 4 deep; do not hang if the signal "rings" with short periods
    while (!pio_sm_is_rx_fifo_empty(rpm_pio, sm) && guard-- > 0) {
        raw = pio_sm_get(rpm_pio, sm); // take the most recent period
        got = true;
    }
    if (got) {
        uint32_t iters = 0xFFFFFFFFu - raw;           // iteration count over the full period
        if (iters > 0) {
            float period_s = (2.0f * (float)iters) / rpm_pio_clk_hz; // 2 cycles/iteration
            float rpm = (1.0f / period_s) / pulses_per_rev * 60.0f;
            if (rpm <= RPM_MAX_VALID) {               // glitch -> impossible period, discard
                // The 60-2 missing teeth give a period ~3× normal (rpm ~1/3), which is
                // not a real slowdown. Tolerate up to 2 such periods in a row (a single
                // gap + an occasional FIFO alias do not emit false rpm/3); THREE long
                // ones in a row = a real slowdown, so accept it so the hold does not stick.
                bool is_gap = last_period_s != NULL && *last_period_s > 0.0f
                              && period_s * 100.0f > (float)RPM_GAP_RATIO_X100 * *last_period_s
                              && *gap_skips < 2;
                if (is_gap) {
                    (*gap_skips)++;                   // keep the previous hold, but the signal is alive
                } else {
                    *hold = rpm;
                    if (last_period_s != NULL) { *last_period_s = period_s; *gap_skips = 0; }
                }
                *seen_ms = now_ms();                  // valid edge (incl. gap): the shaft is turning
            }
        }
    }
    // The timeout is tied to the time of the last VALID period, not to an empty FIFO:
    // with ringing/EMI the pickup can keep filling the FIFO with glitch periods (got==true,
    // but rpm>RPM_MAX_VALID -> seen_ms is not updated). Otherwise hold would stick at
    // the last valid rpm while the shaft is actually stopped.
    if (now_ms() - *seen_ms > RPM_ZERO_TIMEOUT_MS) {
        *hold = 0.0f;                                 // signal lost or continuous glitching
        // Reset the gap history: otherwise, after signal loss and a restart at a DIFFERENT
        // speed, the first valid period would be compared with a stale (fast) one and
        // wrongly discarded as a 60-2 gap.
        if (last_period_s != NULL) { *last_period_s = 0.0f; *gap_skips = 0; }
    }
    return *hold;
}

static void pwm_init_pin(uint pin) {
    gpio_set_function(pin, GPIO_FUNC_PWM);
    uint slice = pwm_gpio_to_slice_num(pin);
    pwm_config config = pwm_get_default_config();
    pwm_config_set_wrap(&config, PWM_WRAP);
    pwm_config_set_clkdiv(&config, 125.0f);
    pwm_init(slice, &config, true);
    pwm_set_gpio_level(pin, 0);
}

static void throttle_set(int permille) {
    pwm_set_gpio_level(PIN_THROTTLE, pico_clamp_int(permille, 0, 1000));
}

static void brake_set(int permille) {
    pwm_set_gpio_level(PIN_BRAKE, pico_clamp_int(permille, 0, 1000));
}

static void run_set(pico_run_t run) {
    gpio_put(PIN_RUN_IGN, run == PICO_RUN_STOP ? 0 : 1);
}

// Axle 60-2: the wheel gives 58 pulses/rev (2 missing teeth simply produce no pulse),
// every tooth period is the same, so phase sync to the gap is not needed for rpm.
// PIO measures the period in hardware; seconds is no longer used.
static float rpm_read_and_reset(float seconds) {
    (void)seconds;
    return rpm_pio_read(rpm_sm_axle, (float)RPM_TEETH_TOTAL, &rpm_axle_hold, &rpm_axle_seen_ms,
                        &rpm_axle_last_period_s, &rpm_axle_gap_skips);
}

// 2nd channel: engine rpm via PIO period capture on GP1 (1 pulse/rev).
static float engine_rpm_read_and_reset(float seconds) {
    (void)seconds;
    return rpm_pio_read(rpm_sm_engine, (float)ENGINE_RPM_PULSES_PER_REV,
                        &rpm_engine_hold, &rpm_engine_seen_ms, NULL, NULL);
}

// 2nd channel: engine torque arrives over UART1 (RX=GP9) as "T,<N·m*10>\n" frames.
// On the real dyno it comes from the sensor itself (via MAX3232), in HIL from the Nano emulator (D11).
static void engine_uart_poll(void) {
    int guard = 64; // do not spin in the loop if the line "rings" with continuous framing errors
    while (uart_is_readable(uart1) && guard-- > 0) {
        char c = (char)uart_getc(uart1);
        if (c == '\n' || c == '\r') {
            eng_rx_buf[eng_rx_len] = 0;
            if (eng_rx_len >= 3 && eng_rx_buf[0] == 'T' && eng_rx_buf[1] == ',') {
                // strtol (not atoi) saturates to LONG_MIN/MAX on overflow instead of
                // UB on "T,9999999999". Clamp to the contract range [0..100] N·m (×10)
                // so noise pickup/a corrupt frame does not drive the model and power to garbage.
                long raw = strtol(&eng_rx_buf[2], NULL, 10);
                if (raw < 0) raw = 0;
                if (raw > 1000) raw = 1000;
                engine_torque_hold = (float)raw / 10.0f;
                engine_torque_seen_ms = now_ms();
            }
            eng_rx_len = 0;
        } else if (eng_rx_len < sizeof(eng_rx_buf) - 1) {
            eng_rx_buf[eng_rx_len++] = c;
        } else {
            eng_rx_len = 0; // overflow protection
        }
    }
}

// No sensor/data for longer than the timeout -> 0 N·m (the 2.2 frame stays valid).
static float engine_torque_read(void) {
    if (now_ms() - engine_torque_seen_ms > ENGINE_TRQ_TIMEOUT_MS) {
        engine_torque_hold = 0.0f;
    }
    return engine_torque_hold;
}

// Non-blocking HX711 read: PIO reads frames autonomously; here we drain the RX FIFO and
// take the most recent 24-bit word, sign-extending bit23. true: a new value arrived
// (*raw updated); false: no new frame (use the last one).
static bool hx711_read_raw(int32_t *raw) {
    bool fresh = false;
    while (!pio_sm_is_rx_fifo_empty(temp_pio, hx_sm)) {
        uint32_t v = pio_sm_get(temp_pio, hx_sm) & 0xFFFFFFu;
        if (v & 0x800000u) {
            v |= 0xFF000000u;   // sign-extend bit23 (as in the former bit-bang)
        }
        hx711_last_raw = (int32_t)v;
        hx711_have_raw = true;
        fresh = true;
    }
    if (raw != NULL && hx711_have_raw) {
        *raw = hx711_last_raw;
    }
    return fresh;
}

// Non-blocking MAX31855 read: PIO reads frames autonomously; here we only drain the RX
// FIFO and take the MOST RECENT word. Returns true if a new reading arrived (then
// *raw is updated); false if the FIFO is empty (no new frame). The *raw format is identical
// to the former bit-bang, so the parsing/fault logic in temp_read() is unchanged.
static bool max31855_read_raw(uint32_t *raw) {
    bool fresh = false;
    while (!pio_sm_is_rx_fifo_empty(temp_pio, temp_sm)) {
        max31855_last_raw = pio_sm_get(temp_pio, temp_sm);
        max31855_have_raw = true;
        fresh = true;
    }
    if (raw != NULL && max31855_have_raw) {
        *raw = max31855_last_raw;
    }
    return fresh;
}

static float torque_read(void) {
    int32_t raw = 0;
    hx711_read_raw(&raw);   // nothing fresh -> raw = last valid value (held by the function)
#ifndef TORQUE_RAW_ZERO
#define TORQUE_RAW_ZERO 0
#endif
#ifndef TORQUE_RAW_PER_NM
#define TORQUE_RAW_PER_NM 1000.0f
#endif
    return ((float)(raw - TORQUE_RAW_ZERO)) / TORQUE_RAW_PER_NM;
}

static float temp_read(void) {
    static uint8_t fault_score = 0;
    uint32_t raw = 0;
    // No fresh word from PIO: hold the previous temperature and do NOT touch the fault
    // integrator (otherwise the same reading would be counted repeatedly and break the latch).
    if (!max31855_read_raw(&raw)) {
        return last_sample.temp_c;
    }
    if (raw & 0x00010000u) {
        // Fault bit set (open circuit / short). ASYMMETRIC integrator: fault +2,
        // valid read −1, latch at 2×STREAK. A persistent open circuit latches within STREAK
        // reads (2·STREAK/2), as before; an INTERMITTENT fault (bad contact,
        // fault at least as often as ok, even 1:1) drifts upward and DOES reach the trigger
        // (a symmetric ±1 at 1:1 sat at zero and never fired). An isolated
        // transient (rare fault among ok reads) decays and does not latch.
        if (fault_score < 2 * TEMP_FAULT_STREAK) fault_score += 2;
        if (fault_score >= 2 * TEMP_FAULT_STREAK) { fault_score = 2 * TEMP_FAULT_STREAK; temp_fault_flag = true; }
        return last_sample.temp_c;
    }
    // Valid word: decay by −1 rather than a hard reset. The latch is cleared only when
    // the counter has fully drained to 0 (sustained valid reads are needed to clear it).
    if (fault_score > 0) fault_score--;
    if (fault_score == 0) temp_fault_flag = false;
    int16_t temp14 = (int16_t)((raw >> 18) & 0x3FFF);
    if (temp14 & 0x2000) {
        temp14 |= (int16_t)0xC000;
    }
    return (float)temp14 * 0.25f;
}

static bool estop_read(void) {
#ifdef PIN_ESTOP
    return gpio_get(PIN_ESTOP) == 0;
#else
    return false;
#endif
}

static void hal_init(void) {
    pwm_init_pin(PIN_THROTTLE);
    pwm_init_pin(PIN_BRAKE);

    gpio_init(PIN_RUN_IGN);
    gpio_set_dir(PIN_RUN_IGN, GPIO_OUT);
    gpio_put(PIN_RUN_IGN, 0);

    // RPM (axle 60-2 GP3 + engine GP1) uses hardware period capture on PIO
    // (see rpm_pio_init / rpm_period.pio). Pins are configured by PIO init, not GPIO IRQ.
    rpm_pio_init();

    // 2nd channel: engine torque on UART1 (RX=GP9 <- Nano D11 via divider; TX=GP4 -> Nano D9).
    uart_init(uart1, ENGINE_UART_BAUD);
    gpio_set_function(PIN_ENG_UART_TX, GPIO_FUNC_UART);
    gpio_set_function(PIN_ENG_UART_RX, GPIO_FUNC_UART);

    // MAX31855 (SCK GP7 / CS GP10 / SO GP12) and HX711 (SCK GP6 / DOUT GP8) are
    // non-blocking SMs on pio1. PIO owns the pins; no manual GPIO init is needed.
    temp_pio_offset = pio_add_program(temp_pio, &max31855_program);
    temp_sm = pio_claim_unused_sm(temp_pio, true);
    max31855_program_init(temp_pio, temp_sm, temp_pio_offset,
                          PIN_SPI_SCK, PIN_MAX_CS, PIN_MISO);

    hx_pio_offset = pio_add_program(temp_pio, &hx711_program);
    hx_sm = pio_claim_unused_sm(temp_pio, true);
    hx711_program_init(temp_pio, hx_sm, hx_pio_offset, PIN_HX_SCK, PIN_HX_DT);

#ifdef PIN_ESTOP
    // E-STOP sense: active-low with pull-up (not pressed = HIGH). Floating on the
    // HIL emulator therefore reads "not pressed".
    gpio_init(PIN_ESTOP);
    gpio_set_dir(PIN_ESTOP, GPIO_IN);
    gpio_pull_up(PIN_ESTOP);
#endif
}

static uint32_t now_ms(void) {
    return to_ms_since_boot(get_absolute_time());
}

static bool apply_config_pair(const char *key, const char *value) {
    char *end = NULL;
    float fvalue = strtof(value, &end);
    if (end == value) {
        return false;
    }

    if (strcmp(key, "kp") == 0) {
        core.config.kp = fvalue;
        return true;
    }
    if (strcmp(key, "ki") == 0) {
        core.config.ki = fvalue;
        return true;
    }
    if (strcmp(key, "kd") == 0) {
        core.config.kd = fvalue;
        return true;
    }
    if (strcmp(key, "max_rpm") == 0) {
        core.config.max_rpm = fvalue;
        return true;
    }
    if (strcmp(key, "max_temp_c") == 0) {
        core.config.max_temp_c = fvalue;
        return true;
    }
    if (strcmp(key, "min_throttle") == 0) {
        core.config.min_throttle = pico_clamp_int((int)fvalue, 0, 1000);
        return true;
    }
    if (strcmp(key, "max_throttle") == 0) {
        core.config.max_throttle = pico_clamp_int((int)fvalue, 0, 1000);
        return true;
    }
    if (strcmp(key, "watchdog_ms") == 0) {
        core.config.command_watchdog_ms = (uint32_t)pico_clamp_int((int)fvalue, 20, 5000);
        return true;
    }
    return false;
}

static void apply_config_line(const char *line) {
    char buf[CONFIG_PAYLOAD_SIZE];
    size_t len = strcspn(line, "\r\n");
    if (len >= sizeof(buf)) {
        return;
    }
    memcpy(buf, line, len);
    buf[len] = '\0';

    char *pair = strtok(buf, ",;");
    while (pair != NULL) {
        char *eq = strchr(pair, '=');
        if (eq != NULL) {
            *eq = '\0';
            apply_config_pair(pair, eq + 1);
        }
        pair = strtok(NULL, ",;");
    }
}

static void poll_serial_command(void) {
    static char line[96];
    static size_t len;

    int ch;
    while ((ch = getchar_timeout_us(0)) != PICO_ERROR_TIMEOUT) {
        if (ch == '\n' || ch == '\r') {
            if (len > 0) {
                line[len] = '\0';
                pico_command_t command;
                if (pico_parse_command(line, &command) == 0) {
                    pico_core_accept_command(&core, command, now_ms());
                } else {
                    apply_config_line(line);
                }
                len = 0;
            }
            continue;
        }
        if (len + 1 < sizeof(line)) {
            line[len++] = (char)ch;
        } else {
            len = 0;
        }
    }
}

#ifdef PICO_DAQ_MQTT
static void mqtt_request_done(void *arg, err_t err) {
    (void)arg;
    (void)err;
}

static void mqtt_publish_status(const char *status, bool retain) {
    if (mqtt_connected && mqtt_client != NULL) {
        mqtt_publish(mqtt_client, mqtt_topic_status, status, (u16_t)strlen(status), 1, retain ? 1 : 0,
                     mqtt_request_done, NULL);
    }
}

static void mqtt_incoming_publish(void *arg, const char *topic, u32_t total_len) {
    (void)arg;
    (void)total_len;
    strncpy(mqtt_incoming_topic, topic, sizeof(mqtt_incoming_topic) - 1);
    mqtt_incoming_topic[sizeof(mqtt_incoming_topic) - 1] = '\0';
    mqtt_incoming_len = 0;
}

static void mqtt_incoming_data(void *arg, const u8_t *data, u16_t len, u8_t flags) {
    (void)arg;
    size_t room = sizeof(mqtt_incoming_payload) - 1 - mqtt_incoming_len;
    size_t copy_len = len < room ? len : room;
    memcpy(mqtt_incoming_payload + mqtt_incoming_len, data, copy_len);
    mqtt_incoming_len += copy_len;

    if ((flags & MQTT_DATA_FLAG_LAST) == 0) {
        return;
    }

    mqtt_incoming_payload[mqtt_incoming_len] = '\0';
    if (strcmp(mqtt_incoming_topic, mqtt_topic_cmd) == 0) {
        pico_command_t command;
        if (pico_parse_command(mqtt_incoming_payload, &command) == 0) {
            pico_core_accept_command(&core, command, now_ms());
        }
    } else if (strcmp(mqtt_incoming_topic, mqtt_topic_config) == 0) {
        apply_config_line(mqtt_incoming_payload);
    }
    mqtt_incoming_len = 0;
}

static void mqtt_connection_changed(mqtt_client_t *client, void *arg, mqtt_connection_status_t status) {
    (void)arg;
    printf("I,mqtt_cb,%d\n", (int)status);
    mqtt_connected = status == MQTT_CONNECT_ACCEPTED;
    if (!mqtt_connected) {
        mqtt_next_retry_ms = now_ms() + MQTT_RETRY_MS;
        return;
    }

    mqtt_publish_status("online", true);
    mqtt_subscribe(client, mqtt_topic_cmd, 0, mqtt_request_done, NULL);
    mqtt_subscribe(client, mqtt_topic_config, 1, mqtt_request_done, NULL);
}

static void mqtt_try_connect(void) {
    if (!mqtt_network_ready || mqtt_connected || mqtt_client == NULL || now_ms() < mqtt_next_retry_ms) {
        return;
    }

    // static: lwip keeps a pointer to this client_info and dereferences it after
    // the TCP connect completes, so it must outlive this function.
    static struct mqtt_connect_client_info_t info = {
        .client_id = "pico-" MQTT_STAND_ID,
        .client_user = (sizeof(MQTT_USER) > 1) ? MQTT_USER : NULL,
        .client_pass = (sizeof(MQTT_PASS) > 1) ? MQTT_PASS : NULL,
        .keep_alive = 30,
        .will_topic = mqtt_topic_status,
        .will_msg = "offline",
        .will_msg_len = 0,
        .will_qos = 1,
        .will_retain = 1,
    };
    mqtt_next_retry_ms = now_ms() + MQTT_RETRY_MS;
    err_t cerr = mqtt_client_connect(mqtt_client, &mqtt_server, MQTT_BROKER_PORT, mqtt_connection_changed, NULL, &info);
    printf("I,mqtt_connect,%d\n", (int)cerr);
}

static void mqtt_transport_init(void) {
    snprintf(mqtt_topic_telemetry, sizeof(mqtt_topic_telemetry), "stand/%s/telemetry", MQTT_STAND_ID);
    snprintf(mqtt_topic_cmd, sizeof(mqtt_topic_cmd), "stand/%s/cmd", MQTT_STAND_ID);
    snprintf(mqtt_topic_status, sizeof(mqtt_topic_status), "stand/%s/status", MQTT_STAND_ID);
    snprintf(mqtt_topic_config, sizeof(mqtt_topic_config), "stand/%s/config", MQTT_STAND_ID);

    // Bring up the WiFi chip first: needed for both STA and SoftAP setup.
    if (cyw43_arch_init_with_country(CYW43_COUNTRY(WIFI_COUNTRY_A, WIFI_COUNTRY_B, 0)) != 0) {
        printf("E,wifi_init\n");
        return;
    }

    // Credentials: flash (SoftAP portal) override the build-time defaults.
    wifi_creds_t fc;
    if (wifi_creds_load(&fc)) {
        snprintf(wifi_ssid, sizeof(wifi_ssid), "%s", fc.ssid);
        snprintf(wifi_pass, sizeof(wifi_pass), "%s", fc.pass);
        snprintf(wifi_host, sizeof(wifi_host), "%s", fc.host[0] ? fc.host : MQTT_HOST);
        printf("I,creds_flash,%s\n", wifi_ssid);
    } else {
        snprintf(wifi_ssid, sizeof(wifi_ssid), "%s", WIFI_SSID);
        snprintf(wifi_pass, sizeof(wifi_pass), "%s", WIFI_PASS);
        snprintf(wifi_host, sizeof(wifi_host), "%s", MQTT_HOST);
    }

    // No SSID anywhere -> SoftAP provisioning portal (does not return).
    if (wifi_ssid[0] == '\0') {
        wifi_provision_run();
    }

    if (!ipaddr_aton(wifi_host, &mqtt_server)) {
        printf("E,mqtt_host_ip_required,%s\n", wifi_host);
        return;
    }
    cyw43_arch_enable_sta_mode();

    mqtt_client = mqtt_client_new();
    if (mqtt_client == NULL) {
        printf("E,mqtt_client\n");
        return;
    }
    mqtt_set_inpub_callback(mqtt_client, mqtt_incoming_publish, mqtt_incoming_data, NULL);
    wifi_hw_ready = true;
    wifi_scan_at_ms = now_ms() + 8000; // delay scan so the USB host is reading
}

// wifi_scan_cb prints every visible AP so we can see whether the target SSID is
// even in range and on which channel/auth mode.
static int wifi_scan_cb(void *env, const cyw43_ev_scan_result_t *result) {
    (void)env;
    if (result) {
        printf("SCAN,%.*s,ch=%d,rssi=%d,auth=%d\n", (int)result->ssid_len, result->ssid,
               result->channel, result->rssi, result->auth_mode);
    }
    return 0;
}

// wifi_ensure_link first runs a one-shot scan (observable over USB), then
// connects to WiFi with retry. Channels 12/13 need the country code set in
// mqtt_transport_init; the default worldwide domain hides them.
static void wifi_ensure_link(void) {
    if (!wifi_hw_ready || wifi_link_up) {
        return;
    }
    if (!wifi_scan_done) {
        if (now_ms() < wifi_scan_at_ms) {
            return;
        }
        if (cyw43_wifi_scan_active(&cyw43_state)) {
            return;
        }
        if (!wifi_scan_started) {
            wifi_scan_started = true;
            printf("I,wifi_scan_start\n");
            cyw43_wifi_scan_options_t opts = {0};
            if (cyw43_wifi_scan(&cyw43_state, &opts, NULL, wifi_scan_cb) != 0) {
                wifi_scan_done = true;
            }
            return;
        }
        wifi_scan_done = true;
        printf("I,wifi_scan_done\n");
        return;
    }
    if (now_ms() < wifi_next_retry_ms) {
        return;
    }
    wifi_next_retry_ms = now_ms() + MQTT_RETRY_MS;
    printf("I,wifi_connecting,%s\n", wifi_ssid);
    if (cyw43_arch_wifi_connect_timeout_ms(wifi_ssid, wifi_pass, CYW43_AUTH_WPA2_MIXED_PSK, 15000) == 0) {
        wifi_link_up = true;
        mqtt_network_ready = true;
        wifi_fail_count = 0;
        printf("I,wifi_up\n");
        mqtt_try_connect();
    } else {
        printf("E,wifi_connect,%d\n", wifi_fail_count);
        // Persistent failure (wrong password / SSID gone) -> SoftAP portal so
        // the operator can re-enter credentials without a reflash.
        if (++wifi_fail_count >= 8) {
            printf("I,wifi_giveup_provision\n");
            wifi_provision_run();
        }
    }
}

static void mqtt_poll(void) {
    if (!wifi_hw_ready) {
        return;
    }
    cyw43_arch_poll();
    sys_check_timeouts();
    wifi_ensure_link();
    if (mqtt_network_ready) {
        if (mqtt_client != NULL && !mqtt_client_is_connected(mqtt_client)) {
            mqtt_connected = false;
        }
        mqtt_try_connect();
    }
}

static void mqtt_publish_telemetry(const char *payload) {
    if (mqtt_connected && mqtt_client != NULL) {
        mqtt_publish(mqtt_client, mqtt_topic_telemetry, payload, (u16_t)strlen(payload), 0, 0,
                     mqtt_request_done, NULL);
    }
}
#else
static void mqtt_transport_init(void) {}
static void mqtt_poll(void) {}
static void mqtt_publish_telemetry(const char *payload) {
    (void)payload;
}
#endif

int main(void) {
    stdio_init_all();
    hal_init();
    pico_core_init(&core, pico_default_config());
    mqtt_transport_init();

    absolute_time_t next_control = make_timeout_time_ms(CONTROL_PERIOD_MS);
    absolute_time_t next_telemetry = make_timeout_time_ms(TELEMETRY_PERIOD_MS);
    absolute_time_t last_control_time = get_absolute_time();

    for (;;) {
        poll_serial_command();
        engine_uart_poll(); // 2nd channel: receive engine torque over UART1
        mqtt_poll();

        absolute_time_t now_time = get_absolute_time();
        if (absolute_time_diff_us(now_time, next_control) <= 0) {
            float dt_s = absolute_time_diff_us(last_control_time, now_time) / 1000000.0f;
            last_control_time = now_time;

            last_sample.rpm = rpm_read_and_reset(dt_s);
            last_sample.torque_nm = torque_read();
            // 2nd channel (engine-dyno): engine torque and rpm, synchronous with the axle
            // (one timestamp), a prerequisite for a correct loss map η(n,M).
            last_sample.torque_engine_nm = engine_torque_read();
            last_sample.rpm_engine = engine_rpm_read_and_reset(dt_s);
            last_sample.temp_c = temp_read();
            last_sample.temp_fault = temp_fault_flag;
            last_sample.estop = estop_read();

            last_output = pico_core_step(&core, last_sample, now_ms(), dt_s);
            throttle_set(last_output.throttle);
            brake_set(last_output.brake);
            run_set(last_output.run);

            next_control = make_timeout_time_ms(CONTROL_PERIOD_MS);
        }

        if (absolute_time_diff_us(get_absolute_time(), next_telemetry) <= 0) {
            char payload[96];
            pico_format_telemetry(payload, sizeof(payload), last_sample, last_output);
            printf("%s\n", payload);
            mqtt_publish_telemetry(payload);
            next_telemetry = make_timeout_time_ms(TELEMETRY_PERIOD_MS);
        }

        tight_loop_contents();
    }
}

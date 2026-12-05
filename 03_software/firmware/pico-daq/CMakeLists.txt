# SPDX-License-Identifier: Apache-2.0
cmake_minimum_required(VERSION 3.13)

if(NOT DEFINED PICO_SDK_PATH AND DEFINED ENV{PICO_SDK_PATH})
    set(PICO_SDK_PATH $ENV{PICO_SDK_PATH})
endif()

if(NOT DEFINED PICO_SDK_PATH)
    message(FATAL_ERROR "Set PICO_SDK_PATH to the Raspberry Pi Pico SDK path")
endif()

include(${PICO_SDK_PATH}/external/pico_sdk_import.cmake)

project(pico_daq C CXX ASM)

pico_sdk_init()

add_executable(pico_daq
    src/main.c
    src/pico_daq_core.c
)
pico_enable_stdio_usb(pico_daq 1)
pico_enable_stdio_uart(pico_daq 0)

# PIO: hardware period capture of frequency signals (60-2 axle, engine rpm).
pico_generate_pio_header(pico_daq ${CMAKE_CURRENT_LIST_DIR}/src/rpm_period.pio)
pico_generate_pio_header(pico_daq ${CMAKE_CURRENT_LIST_DIR}/src/max31855.pio)
pico_generate_pio_header(pico_daq ${CMAKE_CURRENT_LIST_DIR}/src/hx711.pio)

target_include_directories(pico_daq PRIVATE include)
target_link_libraries(pico_daq pico_stdlib hardware_pwm hardware_pio hardware_uart)

# Optional WiFi/MQTT build. Provide include/wifi_config.h (gitignored) defining
# WIFI_SSID / WIFI_PASS / MQTT_HOST / MQTT_STAND_ID (string literals) and
# MQTT_PORT (int); build_mqtt.sh generates it from .env. Credentials are never
# passed as -D defines (a '#' in a password is truncated as a comment in the
# generated makefile) and never committed.
# USB-serial (HIL) build without touching the gitignored creds file: pass
# -DPICO_DAQ_NO_MQTT=1 to force the non-WiFi variant even if wifi_config.h exists
# (the WiFi build also needs the cyw43 SDK submodule, absent in a minimal SDK).
if(EXISTS "${CMAKE_CURRENT_LIST_DIR}/include/wifi_config.h" AND NOT PICO_DAQ_NO_MQTT)
    target_compile_definitions(pico_daq PRIVATE PICO_DAQ_MQTT=1)
    # SoftAP provisioning portal (flash creds + DHCP + HTTP) is WiFi-only.
    target_sources(pico_daq PRIVATE src/wifi_provision.c)
    target_link_libraries(pico_daq pico_cyw43_arch_lwip_poll pico_lwip_mqtt hardware_flash)
endif()
pico_add_extra_outputs(pico_daq)

# Optional WiFi/MQTT build: create .env (WIFI_SSID/WIFI_PASS/MQTT_HOST/MQTT_PORT/
# MQTT_STAND_ID) and run ./build_mqtt.sh — it generates include/wifi_config.h and
# configures with -DPICO_BOARD=pico_w.

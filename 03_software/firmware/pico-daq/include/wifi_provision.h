// SPDX-License-Identifier: Apache-2.0
// WiFi provisioning for the Pico W DAQ node.
//
// On boot the node tries WiFi credentials in this order:
//   1) credentials saved in flash (via the SoftAP portal), else
//   2) build-time credentials from wifi_config.h (WIFI_SSID/WIFI_PASS/MQTT_HOST), else
//   3) SoftAP provisioning mode.
// If a STA connection keeps failing it also drops into SoftAP provisioning.
//
// In SoftAP mode the node hosts an access point "ROTAX-setup" with a minimal
// DHCP server and an HTTP config page (http://192.168.4.1). The operator enters
// the WiFi SSID / password (and optionally the MQTT broker IP); the node writes
// them to flash and reboots into STA mode. No firmware rebuild needed.
#ifndef WIFI_PROVISION_H
#define WIFI_PROVISION_H

#include <stdbool.h>

typedef struct {
    char ssid[33];
    char pass[64];
    char host[40]; // MQTT broker IP (numeric); empty = keep build-time default
} wifi_creds_t;

// Load saved credentials from flash. Returns true and fills *out if a valid
// record is present; false if flash holds no valid credentials.
bool wifi_creds_load(wifi_creds_t *out);

// Persist credentials to flash (erase + program the reserved sector).
void wifi_creds_save(const wifi_creds_t *in);

// Run SoftAP provisioning: bring up the "ROTAX-setup" AP + DHCP + HTTP portal
// and block, servicing the network, until the operator submits credentials.
// The credentials are written to flash; the function then reboots the device
// and does not return. cyw43_arch must already be initialised.
void wifi_provision_run(void);

#endif // WIFI_PROVISION_H

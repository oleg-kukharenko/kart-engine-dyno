// SPDX-License-Identifier: Apache-2.0
// SoftAP WiFi provisioning for the Pico W DAQ node. See wifi_provision.h.
//
// Self-contained: flash-backed credential store + a minimal DHCP server + a
// raw-lwIP HTTP config portal. No extra lwIP apps (httpd/dhcp client) needed.
//
// Safety notes (RP2040 / cyw43 lwIP poll mode):
//  - The flash write is deferred until AFTER cyw43 is deinitialised, so no
//    background SPI/DMA/IRQ runs from XIP while flash is erased/programmed.
//  - HTTP requests are accumulated across TCP segments (a phone's POST body
//    often arrives in a second segment) before parsing.
#include "wifi_provision.h"

#include <string.h>
#include <stdio.h>
#include <stdlib.h>

#include "pico/stdlib.h"
#include "pico/cyw43_arch.h"
#include "hardware/flash.h"
#include "hardware/sync.h"
#include "hardware/watchdog.h"

#include "lwip/tcp.h"
#include "lwip/udp.h"
#include "lwip/ip_addr.h"
#include "lwip/timeouts.h"
#include "lwip/netif.h"

// ---------------------------------------------------------------------------
// Flash credential store
// ---------------------------------------------------------------------------
// Reserve the last 4 KB sector of flash for credentials. XIP maps flash at
// XIP_BASE; writes go through the FLASH_* helpers (see caller for the cyw43
// quiescing that makes this safe).
#define CREDS_FLASH_OFFSET (PICO_FLASH_SIZE_BYTES - FLASH_SECTOR_SIZE)
#define CREDS_MAGIC 0x52585731u // "RXW1"

typedef struct {
    uint32_t magic;
    uint32_t crc;    // crc32 over the fields below
    char ssid[33];
    char pass[64];
    char host[40];
} creds_blob_t;

static uint32_t crc32(const void *data, size_t len) {
    const uint8_t *p = (const uint8_t *)data;
    uint32_t crc = 0xFFFFFFFFu;
    for (size_t i = 0; i < len; i++) {
        crc ^= p[i];
        for (int b = 0; b < 8; b++) {
            crc = (crc >> 1) ^ (0xEDB88320u & (uint32_t)(-(int32_t)(crc & 1)));
        }
    }
    return ~crc;
}

static uint32_t creds_crc(const creds_blob_t *b) {
    // CRC covers ssid+pass+host (everything after magic+crc). The three char
    // arrays are contiguous with no interior padding, so this is stable.
    return crc32(&b->ssid, sizeof(b->ssid) + sizeof(b->pass) + sizeof(b->host));
}

bool wifi_creds_load(wifi_creds_t *out) {
    const creds_blob_t *b = (const creds_blob_t *)(XIP_BASE + CREDS_FLASH_OFFSET);
    if (b->magic != CREDS_MAGIC || b->crc != creds_crc(b)) {
        return false;
    }
    if (b->ssid[0] == '\0') {
        return false;
    }
    snprintf(out->ssid, sizeof(out->ssid), "%s", b->ssid);
    snprintf(out->pass, sizeof(out->pass), "%s", b->pass);
    snprintf(out->host, sizeof(out->host), "%s", b->host);
    return true;
}

void wifi_creds_save(const wifi_creds_t *in) {
    static uint8_t page[FLASH_PAGE_SIZE]; // static: keep off the stack
    memset(page, 0xFF, sizeof(page));
    creds_blob_t *b = (creds_blob_t *)page;
    b->magic = CREDS_MAGIC;
    memset(b->ssid, 0, sizeof(b->ssid));
    memset(b->pass, 0, sizeof(b->pass));
    memset(b->host, 0, sizeof(b->host));
    snprintf(b->ssid, sizeof(b->ssid), "%s", in->ssid);
    snprintf(b->pass, sizeof(b->pass), "%s", in->pass);
    snprintf(b->host, sizeof(b->host), "%s", in->host);
    b->crc = creds_crc(b);

    // Caller must have quiesced cyw43 (deinit) first. Interrupts off is still
    // required so no IRQ handler executes from XIP mid-erase.
    uint32_t ints = save_and_disable_interrupts();
    flash_range_erase(CREDS_FLASH_OFFSET, FLASH_SECTOR_SIZE);
    flash_range_program(CREDS_FLASH_OFFSET, page, FLASH_PAGE_SIZE);
    restore_interrupts(ints);
}

// ---------------------------------------------------------------------------
// AP network constants
// ---------------------------------------------------------------------------
#define AP_IP_A 192
#define AP_IP_B 168
#define AP_IP_C 4
#define AP_IP_D 1
#define CLIENT_IP_D 16 // single lease at 192.168.4.16

static struct netif *ap_netif(void) {
    return &cyw43_state.netif[CYW43_ITF_AP];
}

// ---------------------------------------------------------------------------
// Minimal DHCP server (hands out one address so the client can reach us)
// ---------------------------------------------------------------------------
static struct udp_pcb *dhcp_pcb;

// Find DHCP option `want`; returns its first byte or 0. Bounds-checked.
static uint8_t dhcp_opt_u8(const uint8_t *opts, uint16_t len, uint8_t want) {
    uint16_t i = 0;
    while (i + 1 < len) {
        uint8_t code = opts[i];
        if (code == 255) break;             // END
        if (code == 0) { i++; continue; }   // PAD
        uint8_t l = opts[i + 1];
        if ((uint32_t)i + 2 + l > len) break; // truncated option
        if (code == want && l >= 1) return opts[i + 2];
        i += 2 + l;
    }
    return 0;
}

static void dhcp_recv(void *arg, struct udp_pcb *pcb, struct pbuf *p,
                      const ip_addr_t *addr, u16_t port) {
    (void)arg; (void)addr; (void)port;
    if (!p) return;
    if (p->tot_len < 240) { pbuf_free(p); return; } // BOOTP(236)+cookie(4)

    static uint8_t in[548];
    uint16_t n = pbuf_copy_partial(p, in, sizeof(in), 0);
    pbuf_free(p);
    if (n < 240) return;

    uint8_t msg = dhcp_opt_u8(in + 240, n - 240, 53);
    uint8_t reply_type;
    if (msg == 1) reply_type = 2;        // DISCOVER -> OFFER
    else if (msg == 3) reply_type = 5;   // REQUEST  -> ACK
    else return;

    static uint8_t out[300];
    memset(out, 0, sizeof(out));
    out[0] = 2;               // BOOTREPLY
    out[1] = in[1];           // htype
    out[2] = in[2];           // hlen
    memcpy(out + 4, in + 4, 4);   // xid
    out[10] = in[10]; out[11] = in[11]; // flags (echo broadcast bit)
    out[16] = AP_IP_A; out[17] = AP_IP_B; out[18] = AP_IP_C; out[19] = CLIENT_IP_D; // yiaddr
    out[20] = AP_IP_A; out[21] = AP_IP_B; out[22] = AP_IP_C; out[23] = AP_IP_D;     // siaddr
    memcpy(out + 28, in + 28, 16); // chaddr
    out[236] = 99; out[237] = 130; out[238] = 83; out[239] = 99; // magic cookie

    uint16_t o = 240;
    out[o++] = 53; out[o++] = 1; out[o++] = reply_type;
    out[o++] = 54; out[o++] = 4; out[o++] = AP_IP_A; out[o++] = AP_IP_B;
        out[o++] = AP_IP_C; out[o++] = AP_IP_D;                       // server id
    out[o++] = 51; out[o++] = 4; out[o++] = 0; out[o++] = 0;
        out[o++] = 0x0E; out[o++] = 0x10;                            // lease 1h
    out[o++] = 1;  out[o++] = 4; out[o++] = 255; out[o++] = 255;
        out[o++] = 255; out[o++] = 0;                               // subnet mask
    out[o++] = 3;  out[o++] = 4; out[o++] = AP_IP_A; out[o++] = AP_IP_B;
        out[o++] = AP_IP_C; out[o++] = AP_IP_D;                     // router
    out[o++] = 6;  out[o++] = 4; out[o++] = AP_IP_A; out[o++] = AP_IP_B;
        out[o++] = AP_IP_C; out[o++] = AP_IP_D;                     // DNS = us
    out[o++] = 255;                                                 // END

    struct pbuf *rp = pbuf_alloc(PBUF_TRANSPORT, o, PBUF_RAM);
    if (!rp) return;
    memcpy(rp->payload, out, o);
    ip_addr_t bcast;
    IP4_ADDR(&bcast, 255, 255, 255, 255);
    // Force egress on the AP interface; a plain udp_sendto may not route the
    // limited broadcast before the client has an address.
    udp_sendto_if(pcb, rp, &bcast, 68, ap_netif());
    pbuf_free(rp);
}

static void dhcp_server_start(void) {
    dhcp_pcb = udp_new();
    if (!dhcp_pcb) { printf("E,provision_dhcp_pcb\n"); return; }
    if (udp_bind(dhcp_pcb, IP_ANY_TYPE, 67) != ERR_OK) {
        printf("E,provision_dhcp_bind\n");
        return;
    }
    udp_recv(dhcp_pcb, dhcp_recv, NULL);
}

// ---------------------------------------------------------------------------
// HTTP config portal (raw lwIP TCP on :80)
// ---------------------------------------------------------------------------
static volatile bool g_saved = false;
static wifi_creds_t g_pending; // staged creds; written to flash after teardown

// Per-connection accumulation state (POST body may span TCP segments).
typedef struct {
    char buf[2048];
    uint16_t len;
    bool used;
} http_conn_t;
static http_conn_t http_pool[3];

static http_conn_t *conn_alloc(void) {
    for (unsigned i = 0; i < sizeof(http_pool) / sizeof(http_pool[0]); i++) {
        if (!http_pool[i].used) {
            http_pool[i].used = true;
            http_pool[i].len = 0;
            return &http_pool[i];
        }
    }
    return NULL;
}
static void conn_free(http_conn_t *c) { if (c) { c->used = false; c->len = 0; } }

static const char PAGE_FORM[] =
    "HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\n"
    "Connection: close\r\n\r\n"
    "<!doctype html><html><head><meta charset=utf-8>"
    "<meta name=viewport content='width=device-width,initial-scale=1'>"
    "<title>ROTAX stand setup</title><style>"
    "body{font-family:system-ui,sans-serif;background:#0f1420;color:#e8edf5;margin:0;padding:24px}"
    ".c{max-width:420px;margin:0 auto}h1{font-size:20px;color:#39c2b8}"
    "label{display:block;margin:14px 0 4px;font-size:13px;color:#9fb0c8}"
    "input{width:100%;box-sizing:border-box;padding:11px;border-radius:8px;border:1px solid #2a3550;"
    "background:#121a2b;color:#e8edf5;font-size:15px}"
    "button{width:100%;margin-top:20px;padding:13px;border:0;border-radius:8px;background:#39c2b8;"
    "color:#04121a;font-weight:700;font-size:15px}small{color:#7f90a8}"
    "</style></head><body><div class=c>"
    "<h1>ROTAX dynamometer &mdash; WiFi setup</h1>"
    "<form method=POST action=/save>"
    "<label>WiFi network (SSID)</label><input name=ssid maxlength=32 required autofocus>"
    "<label>WiFi password</label><input name=pass type=password maxlength=63>"
    "<label>Host / MQTT broker IP <small>(optional)</small></label>"
    "<input name=host maxlength=39 placeholder='e.g. 192.168.1.50'>"
    "<button type=submit>Save &amp; connect</button></form>"
    "<p><small>The stand will save these, reboot and join your network.</small></p>"
    "</div></body></html>";

static const char PAGE_DONE[] =
    "HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\n"
    "Connection: close\r\n\r\n"
    "<!doctype html><meta charset=utf-8><body style='font-family:system-ui;background:#0f1420;"
    "color:#e8edf5;padding:32px'><h2 style='color:#39c2b8'>Saved.</h2>"
    "<p>The stand is rebooting and will connect to your WiFi network.</p></body>";

static int hexval(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

// URL-decode a form value; invalid %XX escapes are copied literally.
static void url_decode(const char *src, char *dst, size_t dstsz) {
    size_t o = 0;
    for (size_t i = 0; src[i] && o + 1 < dstsz; i++) {
        char ch = src[i];
        if (ch == '+') {
            dst[o++] = ' ';
        } else if (ch == '%' && hexval(src[i + 1]) >= 0 && hexval(src[i + 2]) >= 0) {
            dst[o++] = (char)((hexval(src[i + 1]) << 4) | hexval(src[i + 2]));
            i += 2;
        } else {
            dst[o++] = ch;
        }
    }
    dst[o] = '\0';
}

static void form_field(const char *body, const char *key, char *out, size_t outsz) {
    out[0] = '\0';
    size_t klen = strlen(key);
    const char *p = body;
    while (p && *p) {
        if (strncmp(p, key, klen) == 0 && p[klen] == '=') {
            const char *v = p + klen + 1;
            const char *end = strchr(v, '&');
            char raw[128];
            size_t vlen = end ? (size_t)(end - v) : strlen(v);
            if (vlen >= sizeof(raw)) vlen = sizeof(raw) - 1;
            memcpy(raw, v, vlen);
            raw[vlen] = '\0';
            url_decode(raw, out, outsz);
            return;
        }
        p = strchr(p, '&');
        if (p) p++;
    }
}

static err_t http_sent_close(void *arg, struct tcp_pcb *pcb, u16_t len) {
    (void)len;
    conn_free((http_conn_t *)arg);
    tcp_arg(pcb, NULL);
    tcp_close(pcb);
    return ERR_OK;
}

static void http_err(void *arg, err_t err) {
    (void)err;
    conn_free((http_conn_t *)arg); // pcb already freed by lwIP
}

// Send a static page then close. On write failure, abort (frees the pcb).
static void http_reply(struct tcp_pcb *pcb, http_conn_t *c, const char *msg, size_t len) {
    if (tcp_write(pcb, msg, len, TCP_WRITE_FLAG_COPY) != ERR_OK) {
        conn_free(c);
        tcp_arg(pcb, NULL);
        tcp_abort(pcb);
        return;
    }
    tcp_sent(pcb, http_sent_close);
    tcp_output(pcb);
}

static err_t http_recv(void *arg, struct tcp_pcb *pcb, struct pbuf *p, err_t err) {
    http_conn_t *c = (http_conn_t *)arg;
    if (!p) { conn_free(c); tcp_arg(pcb, NULL); tcp_close(pcb); return ERR_OK; }
    if (err != ERR_OK || !c) { pbuf_free(p); if (c) conn_free(c); tcp_abort(pcb); return ERR_ABRT; }

    // Accumulate (bounded); over-long requests get truncated but still parse.
    uint16_t room = (uint16_t)(sizeof(c->buf) - 1 - c->len);
    uint16_t got = pbuf_copy_partial(p, c->buf + c->len, room, 0);
    c->len += got;
    c->buf[c->len] = '\0';
    tcp_recved(pcb, p->tot_len);
    bool overflow = (p->tot_len > room);
    pbuf_free(p);

    bool is_post = (strncmp(c->buf, "POST /save", 10) == 0);
    if (!is_post) {
        // Any GET (incl. captive-portal probes) -> the config form.
        http_reply(pcb, c, PAGE_FORM, sizeof(PAGE_FORM) - 1);
        return ERR_OK;
    }

    // POST: wait until the whole body has arrived.
    const char *hdr_end = strstr(c->buf, "\r\n\r\n");
    if (!hdr_end && !overflow) return ERR_OK; // headers incomplete, keep reading
    const char *body = hdr_end ? hdr_end + 4 : "";

    int content_len = -1;
    const char *cl = strstr(c->buf, "Content-Length:");
    if (!cl) cl = strstr(c->buf, "content-length:");
    if (cl) content_len = atoi(cl + 15);
    int have_body = (int)(c->len - (uint16_t)(body - c->buf));
    if (hdr_end && content_len >= 0 && have_body < content_len && !overflow) {
        return ERR_OK; // body not fully received yet
    }

    wifi_creds_t nc;
    memset(&nc, 0, sizeof(nc));
    form_field(body, "ssid", nc.ssid, sizeof(nc.ssid));
    form_field(body, "pass", nc.pass, sizeof(nc.pass));
    form_field(body, "host", nc.host, sizeof(nc.host));

    if (nc.ssid[0]) {
        g_pending = nc;
        printf("I,provision_saved,%s\n", nc.ssid);
        http_reply(pcb, c, PAGE_DONE, sizeof(PAGE_DONE) - 1);
        g_saved = true; // triggers teardown+flash+reboot in wifi_provision_run
    } else {
        http_reply(pcb, c, PAGE_FORM, sizeof(PAGE_FORM) - 1); // retry
    }
    return ERR_OK;
}

static err_t http_accept(void *arg, struct tcp_pcb *pcb, err_t err) {
    (void)arg;
    if (err != ERR_OK || !pcb) return ERR_VAL;
    http_conn_t *c = conn_alloc();
    if (!c) { tcp_abort(pcb); return ERR_ABRT; } // pool exhausted
    tcp_arg(pcb, c);
    tcp_recv(pcb, http_recv);
    tcp_err(pcb, http_err);
    return ERR_OK;
}

static void http_server_start(void) {
    struct tcp_pcb *pcb = tcp_new();
    if (!pcb) { printf("E,provision_http_pcb\n"); return; }
    if (tcp_bind(pcb, IP_ANY_TYPE, 80) != ERR_OK) {
        printf("E,provision_http_bind\n");
        tcp_close(pcb);
        return;
    }
    struct tcp_pcb *lpcb = tcp_listen_with_backlog(pcb, 3);
    if (!lpcb) { printf("E,provision_http_listen\n"); return; }
    tcp_accept(lpcb, http_accept);
}

static void pump_net(int ms) {
    for (int i = 0; i < ms; i += 5) {
        cyw43_arch_poll();
        sys_check_timeouts();
        sleep_ms(5);
    }
}

// ---------------------------------------------------------------------------
// Public entry point
// ---------------------------------------------------------------------------
void wifi_provision_run(void) {
    printf("I,provision_start,ap=ROTAX-setup\n");
    // Drop any STA state before bringing the AP up (the give-up path enters
    // here with STA active and an MQTT client allocated).
    cyw43_arch_disable_sta_mode();
    cyw43_arch_enable_ap_mode("ROTAX-setup", "rotax-setup",
                              CYW43_AUTH_WPA2_AES_PSK);

    ip4_addr_t ip, mask, gw;
    IP4_ADDR(&ip, AP_IP_A, AP_IP_B, AP_IP_C, AP_IP_D);
    IP4_ADDR(&mask, 255, 255, 255, 0);
    IP4_ADDR(&gw, AP_IP_A, AP_IP_B, AP_IP_C, AP_IP_D);
    netif_set_addr(ap_netif(), &ip, &mask, &gw);

    dhcp_server_start();
    http_server_start();
    printf("I,provision_ready,http://192.168.4.1\n");

    while (!g_saved) {
        cyw43_arch_poll();
        sys_check_timeouts();
        sleep_ms(5);
    }

    // Flush the "Saved" HTTP response (pump the stack, don't blind-sleep),
    // then quiesce cyw43 so the flash write can't race its SPI/DMA/IRQ.
    printf("I,provision_reboot\n");
    pump_net(700);
    cyw43_arch_deinit();
    wifi_creds_save(&g_pending);
    watchdog_reboot(0, 0, 0);
    while (true) tight_loop_contents();
}

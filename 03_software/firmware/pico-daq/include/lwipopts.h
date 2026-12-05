// SPDX-License-Identifier: Apache-2.0
#pragma once

#define NO_SYS 1
#define LWIP_SOCKET 0
#define LWIP_NETCONN 0
#define LWIP_NETIF_STATUS_CALLBACK 1
#define LWIP_NETIF_LINK_CALLBACK 1
#define LWIP_DHCP 1
#define LWIP_DNS 1
#define LWIP_IPV4 1
#define LWIP_IPV6 0

#define MEM_ALIGNMENT 4
#define MEM_SIZE (16 * 1024)
#define MEMP_NUM_TCP_PCB 8
#define MEMP_NUM_TCP_SEG 32
// App-level timers (MQTT keepalive) draw from this pool too; the lwip default
// only sizes it for TCP/DHCP/DNS/ARP, so bump it or MQTT connect panics with
// "pool MEMP_SYS_TIMEOUT is empty".
#define MEMP_NUM_SYS_TIMEOUT 10
#define PBUF_POOL_SIZE 24

#define TCP_MSS 1460
#define TCP_SND_BUF (4 * TCP_MSS)
#define TCP_WND (4 * TCP_MSS)

#define MQTT_OUTPUT_RINGBUF_SIZE 512

// SPDX-License-Identifier: Apache-2.0

package mqtt

import (
	"bufio"
	"bytes"
	"testing"
)

func TestEncodeRemLenRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 127, 128, 16383, 16384, 2097151} {
		enc := encodeRemLen(n)
		got, err := readRemLen(bufio.NewReader(bytes.NewReader(enc)))
		if err != nil {
			t.Fatalf("readRemLen(%d): %v", n, err)
		}
		if got != n {
			t.Fatalf("remaining length roundtrip: got %d, want %d", got, n)
		}
	}
}

func TestParsePublishQoS0(t *testing.T) {
	// header for PUBLISH QoS0; payload = [topicLen][topic][message]
	topic := "stand/rotax-kz-ok/telemetry"
	msg := "D,1500,12.5,1963,42"
	var p []byte
	p = appendString(p, topic)
	p = append(p, msg...)
	gotTopic, gotMsg, ok := parsePublish(pktPUBLISH<<4, p)
	if !ok || gotTopic != topic || string(gotMsg) != msg {
		t.Fatalf("parsePublish QoS0 = (%q,%q,%v), want (%q,%q,true)", gotTopic, gotMsg, ok, topic, msg)
	}
}

func TestParsePublishQoS1SkipsPacketID(t *testing.T) {
	topic := "stand/x/cmd"
	msg := "C,2,500,0,1"
	var p []byte
	p = appendString(p, topic)
	p = append(p, 0x00, 0x2a) // packet id (QoS1)
	p = append(p, msg...)
	header := byte(pktPUBLISH<<4 | 0x02) // QoS1
	gotTopic, gotMsg, ok := parsePublish(header, p)
	if !ok || gotTopic != topic || string(gotMsg) != msg {
		t.Fatalf("parsePublish QoS1 = (%q,%q,%v), want (%q,%q,true)", gotTopic, gotMsg, ok, topic, msg)
	}
}

func TestParsePublishTruncated(t *testing.T) {
	if _, _, ok := parsePublish(pktPUBLISH<<4, []byte{0x00}); ok {
		t.Fatal("parsePublish accepted a truncated packet")
	}
	if _, _, ok := parsePublish(pktPUBLISH<<4, []byte{0x00, 0x05, 'a'}); ok {
		t.Fatal("parsePublish accepted a topic shorter than its declared length")
	}
}

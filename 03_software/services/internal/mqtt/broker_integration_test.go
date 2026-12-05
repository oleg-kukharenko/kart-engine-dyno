// SPDX-License-Identifier: Apache-2.0

package mqtt

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestClientAgainstBroker exercises the full client against a real MQTT broker.
// It is opt-in: set ROTAX_MQTT_TEST_ADDR=host:port (e.g. 127.0.0.1:11883) to run
// it; otherwise it is skipped so unit CI without a broker stays green.
func TestClientAgainstBroker(t *testing.T) {
	addr := os.Getenv("ROTAX_MQTT_TEST_ADDR")
	if addr == "" {
		t.Skip("set ROTAX_MQTT_TEST_ADDR to run the live broker integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	sub, err := Dial(ctx, addr, Options{ClientID: "rotax-test-sub"})
	if err != nil {
		t.Fatalf("dial sub: %v", err)
	}
	defer func() { _ = sub.Close() }()

	const topic = "stand/rotax-test/telemetry"
	if err := sub.Subscribe(topic, 0); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	got := make(chan string, 1)
	go func() {
		_ = sub.Run(ctx, func(tp string, payload []byte) {
			if tp == topic {
				select {
				case got <- string(payload):
				default:
				}
			}
		})
	}()
	time.Sleep(400 * time.Millisecond) // let the SUBSCRIBE register at the broker

	pub, err := Dial(ctx, addr, Options{ClientID: "rotax-test-pub"})
	if err != nil {
		t.Fatalf("dial pub: %v", err)
	}
	defer func() { _ = pub.Close() }()

	const want = "D,4200,15.0,6600,55"
	if err := pub.Publish(topic, []byte(want)); err != nil {
		t.Fatalf("publish: %v", err)
	}
	select {
	case msg := <-got:
		if msg != want {
			t.Fatalf("received %q, want %q", msg, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not receive the published message within 5s")
	}
}

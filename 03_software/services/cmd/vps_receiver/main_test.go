// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVpsTelemetry(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(telemetryHandler))
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/telemetry", "text/plain", strings.NewReader("D,1500,0.0,0,25\n"))
	if err != nil {
		t.Fatalf("post failed: %v", err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 got %d", resp.StatusCode)
	}
}

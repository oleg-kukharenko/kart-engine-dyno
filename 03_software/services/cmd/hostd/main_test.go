// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/api"
)

func TestTelemetryHandler(t *testing.T) {
	ts := httptest.NewServer(api.NewServer("", nil))
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/telemetry", "text/plain", strings.NewReader("D,1500,0.0,0,25\n"))
	if err != nil {
		t.Fatalf("post failed: %v", err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 got %d", resp.StatusCode)
	}
}

func TestHealthz(t *testing.T) {
	ts := httptest.NewServer(api.NewServer("", nil))
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 got %d", resp.StatusCode)
	}
}

func TestAuthConfigAllowsColonInPassword(t *testing.T) {
	t.Setenv("ROTAX_AUTH_USERS", "strflow:pa:ss:word:admin")
	cfg := authConfigFromEnv()
	u, ok := cfg.Users["strflow"]
	if !ok {
		t.Fatalf("user strflow not parsed: %+v", cfg.Users)
	}
	if u.Password != "pa:ss:word" {
		t.Fatalf("password = %q, want pa:ss:word", u.Password)
	}
}

func TestIsTruthy(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", " yes ", "on"} {
		if !isTruthy(v) {
			t.Errorf("isTruthy(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"", "0", "off", "false", "no", "sil"} {
		if isTruthy(v) {
			t.Errorf("isTruthy(%q) = true, want false", v)
		}
	}
}

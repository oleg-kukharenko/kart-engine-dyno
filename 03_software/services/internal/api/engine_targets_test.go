// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

func TestEngineTargetsEndpoint(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore), WithAuthConfig(testAuthConfig()))

	eng, err := runStore.CreateEngine(context.Background(), store.Engine{
		Name:        "bench unit",
		EngineClass: "Rotax",
		ReferenceID: "rotax_125_senior_max_evo",
	})
	if err != nil {
		t.Fatalf("create engine: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/engines/"+strconv.FormatInt(eng.ID, 10)+"/targets", nil)
	req.SetBasicAuth("viewer", "viewer-pass")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		ReferenceID string `json:"reference_id"`
		RPMLimit    int    `json:"rpm_limit"`
		Reference   *struct {
			Name   string       `json:"name"`
			PeakKW float64      `json:"peak_kw"`
			Curve  [][3]float64 `json:"curve"`
		} `json:"reference"`
		Baseline *json.RawMessage `json:"baseline"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if resp.ReferenceID != "rotax_125_senior_max_evo" {
		t.Fatalf("reference_id = %q", resp.ReferenceID)
	}
	// The engine row has no rpm_limit column set; it must fall back to the assigned
	// factory reference limit (14000) so the redline/readout is not blank.
	if resp.RPMLimit != 14000 {
		t.Fatalf("rpm_limit = %d, want 14000 (from reference fallback)", resp.RPMLimit)
	}
	if resp.Reference == nil || len(resp.Reference.Curve) == 0 || resp.Reference.PeakKW < 20 {
		t.Fatalf("factory reference curve missing/invalid: %+v", resp.Reference)
	}
	if resp.Baseline != nil {
		t.Fatal("memory store has no baseline; expected null")
	}
}

// A viewer may run the read-only wear computation; POST /engines/{id}/health must
// not be gated at RoleEngineer by the metadata-mutation rule.
func TestEngineHealthViewerAllowed(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore), WithAuthConfig(testAuthConfig()))

	eng, err := runStore.CreateEngine(context.Background(), store.Engine{Name: "bench unit"})
	if err != nil {
		t.Fatalf("create engine: %v", err)
	}

	body := strings.NewReader(`{"curve":[[6000,20,12],[8000,22,18]]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/engines/"+strconv.FormatInt(eng.ID, 10)+"/health", body)
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth("viewer", "viewer-pass")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	// Memory store has no baseline -> 200 with no_baseline, NOT 403.
	if rec.Code == http.StatusForbidden {
		t.Fatalf("viewer forbidden from read-only wear computation: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestEngineReferencesCatalogEndpoint(t *testing.T) {
	server := NewServer("", nil, WithRunStore(store.NewMemoryStore()), WithAuthConfig(testAuthConfig()))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/engine-references", nil)
	req.SetBasicAuth("viewer", "viewer-pass")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var catalog []struct {
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		PowerKW float64 `json:"power_kw"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(catalog) < 5 {
		t.Fatalf("expected the factory catalog, got %d entries", len(catalog))
	}
	found := false
	for _, c := range catalog {
		if c.ID == "rotax_125_senior_max_evo" && c.PowerKW >= 20 {
			found = true
		}
	}
	if !found {
		t.Fatal("rotax_125_senior_max_evo missing from catalog")
	}
}

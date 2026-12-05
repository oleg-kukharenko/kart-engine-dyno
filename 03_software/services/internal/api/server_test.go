// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/analytics"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

func TestHealthz(t *testing.T) {
	server := NewServer("", nil)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if strings.TrimSpace(rec.Body.String()) != "ok" {
		t.Fatalf("body = %q, want ok", rec.Body.String())
	}
}

func TestAPIV1Health(t *testing.T) {
	server := NewServer("", nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["status"] != "ok" {
		t.Fatalf("status field = %q, want ok", payload["status"])
	}
	if payload["time"] == "" {
		t.Fatal("time field is empty")
	}
}

func TestAuthProtectsDashboardAndDangerousActions(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer(t.TempDir(), nil, WithRunStore(runStore), WithAuthConfig(testAuthConfig()))

	dashboardReq := httptest.NewRequest(http.MethodGet, "/", nil)
	dashboardRec := httptest.NewRecorder()
	server.ServeHTTP(dashboardRec, dashboardReq)
	if dashboardRec.Code != http.StatusUnauthorized {
		t.Fatalf("dashboard status = %d, want %d", dashboardRec.Code, http.StatusUnauthorized)
	}

	viewerReq := httptest.NewRequest(http.MethodPost, "/setpoint", strings.NewReader(`{"mode":"throttle_direct","sp":500,"brake":100,"run":true}`))
	viewerReq.SetBasicAuth("viewer", "viewer-pass")
	viewerRec := httptest.NewRecorder()
	server.ServeHTTP(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusForbidden {
		t.Fatalf("viewer setpoint status = %d, want %d: %s", viewerRec.Code, http.StatusForbidden, viewerRec.Body.String())
	}

	operatorReq := httptest.NewRequest(http.MethodPost, "/setpoint", strings.NewReader(`{"mode":"throttle_direct","sp":500,"brake":100,"run":true}`))
	operatorReq.SetBasicAuth("operator", "operator-pass")
	operatorRec := httptest.NewRecorder()
	server.ServeHTTP(operatorRec, operatorReq)
	if operatorRec.Code != http.StatusOK {
		t.Fatalf("operator setpoint status = %d, want %d: %s", operatorRec.Code, http.StatusOK, operatorRec.Body.String())
	}
}

func TestAuthAuditLogRequiresAdminAndRecordsActor(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore), WithAuthConfig(testAuthConfig()))

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/calibrations", strings.NewReader(`{
		"kind":"load_cell",
		"version":"auth-test",
		"active":true,
		"params":{"scale":1.0}
	}`))
	createReq.SetBasicAuth("engineer", "engineer-pass")
	createRec := httptest.NewRecorder()
	server.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create calibration status = %d, want %d: %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	viewerReq := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	viewerReq.SetBasicAuth("viewer", "viewer-pass")
	viewerRec := httptest.NewRecorder()
	server.ServeHTTP(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusForbidden {
		t.Fatalf("viewer audit status = %d, want %d", viewerRec.Code, http.StatusForbidden)
	}

	adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	adminReq.SetBasicAuth("admin", "admin-pass")
	adminRec := httptest.NewRecorder()
	server.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin audit status = %d, want %d: %s", adminRec.Code, http.StatusOK, adminRec.Body.String())
	}
	if !strings.Contains(adminRec.Body.String(), `"actor":"engineer"`) {
		t.Fatalf("audit response missing actor: %s", adminRec.Body.String())
	}
	if !strings.Contains(adminRec.Body.String(), `"action":"calibration.create"`) {
		t.Fatalf("audit response missing calibration event: %s", adminRec.Body.String())
	}
}

func TestAPIV1StatusReportsActiveRun(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual","start_now":true}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	statusRec := httptest.NewRecorder()
	server.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", statusRec.Code, http.StatusOK, statusRec.Body.String())
	}
	if !strings.Contains(statusRec.Body.String(), `"recording":true`) {
		t.Fatalf("status does not report recording: %s", statusRec.Body.String())
	}
	if !strings.Contains(statusRec.Body.String(), `"active_run_id":1`) {
		t.Fatalf("status does not report active run: %s", statusRec.Body.String())
	}
}

func TestAPIV1RunDetailAndUpdate(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual","notes":"old","tags":["Baseline"," hot day ","baseline"],"start_now":true}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1", nil)
	detailRec := httptest.NewRecorder()
	server.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want %d: %s", detailRec.Code, http.StatusOK, detailRec.Body.String())
	}
	if !strings.Contains(detailRec.Body.String(), `"notes":"old"`) {
		t.Fatalf("detail does not contain run: %s", detailRec.Body.String())
	}
	if !strings.Contains(detailRec.Body.String(), `"tags":["baseline","hot-day"]`) {
		t.Fatalf("detail does not contain normalized tags: %s", detailRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/runs/1", strings.NewReader(`{"mode":"sweep","notes":"new","tags":["race-setup"," Jet A "]}`))
	updateRec := httptest.NewRecorder()
	server.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d: %s", updateRec.Code, http.StatusOK, updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"mode":"sweep"`) || !strings.Contains(updateRec.Body.String(), `"notes":"new"`) {
		t.Fatalf("update response does not contain updated run: %s", updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"tags":["race-setup","jet-a"]`) {
		t.Fatalf("update response does not contain updated tags: %s", updateRec.Body.String())
	}
}

func TestAPIV1RunsFilterByTag(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	firstReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual","notes":"baseline","tags":["baseline"]}`))
	firstRec := httptest.NewRecorder()
	server.ServeHTTP(firstRec, firstReq)
	if firstRec.Code != http.StatusCreated {
		t.Fatalf("first start status = %d, want %d: %s", firstRec.Code, http.StatusCreated, firstRec.Body.String())
	}

	secondReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual","notes":"race","tags":["race"]}`))
	secondRec := httptest.NewRecorder()
	server.ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusCreated {
		t.Fatalf("second start status = %d, want %d: %s", secondRec.Code, http.StatusCreated, secondRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs?tag=baseline", nil)
	listRec := httptest.NewRecorder()
	server.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d: %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"notes":"baseline"`) {
		t.Fatalf("filtered list does not include baseline run: %s", listRec.Body.String())
	}
	if strings.Contains(listRec.Body.String(), `"notes":"race"`) {
		t.Fatalf("filtered list includes wrong tag: %s", listRec.Body.String())
	}
}

func TestAPIV1RunsFilterAndPaginateJournal(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	for _, body := range []string{
		`{"mode":"manual","notes":"first","tags":["baseline"]}`,
		`{"mode":"manual","notes":"second","tags":["baseline"]}`,
		`{"mode":"sweep","notes":"third","tags":["race"]}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(body))
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("start status = %d, want %d: %s", rec.Code, http.StatusCreated, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs?tag=baseline&mode=manual&limit=1&offset=1", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if rec.Header().Get("X-Total-Count") != "2" {
		t.Fatalf("X-Total-Count = %q, want 2", rec.Header().Get("X-Total-Count"))
	}
	if !strings.Contains(rec.Body.String(), `"notes":"first"`) {
		t.Fatalf("paginated list does not contain expected run: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"notes":"second"`) || strings.Contains(rec.Body.String(), `"notes":"third"`) {
		t.Fatalf("paginated list contains unexpected run: %s", rec.Body.String())
	}

	// Explicit ?limit=0 returns no rows but still reports the true total, so a
	// client can fetch just the count. (A request that OMITS limit gets the
	// default page, not an empty one.)
	zeroReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs?limit=0", nil)
	zeroRec := httptest.NewRecorder()
	server.ServeHTTP(zeroRec, zeroReq)
	if zeroRec.Code != http.StatusOK {
		t.Fatalf("limit=0 status = %d, want 200", zeroRec.Code)
	}
	if zeroRec.Header().Get("X-Total-Count") != "3" {
		t.Fatalf("limit=0 X-Total-Count = %q, want 3", zeroRec.Header().Get("X-Total-Count"))
	}
	if strings.TrimSpace(zeroRec.Body.String()) != "[]" {
		t.Fatalf("limit=0 body = %q, want empty array", zeroRec.Body.String())
	}
}

func TestAPIV1SessionsCreateAndList(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", strings.NewReader(`{"title":"Dyno day","notes":"baseline"}`))
	createRec := httptest.NewRecorder()
	server.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil)
	listRec := httptest.NewRecorder()
	server.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d: %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"title":"Dyno day"`) {
		t.Fatalf("created session is missing from list: %s", listRec.Body.String())
	}
}

func TestAPIV1SessionDetailAndUpdate(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", strings.NewReader(`{"title":"Before","notes":"old"}`))
	createRec := httptest.NewRecorder()
	server.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/1", nil)
	detailRec := httptest.NewRecorder()
	server.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want %d: %s", detailRec.Code, http.StatusOK, detailRec.Body.String())
	}
	if !strings.Contains(detailRec.Body.String(), `"title":"Before"`) {
		t.Fatalf("detail does not contain session: %s", detailRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/sessions/1", strings.NewReader(`{"title":"After","notes":"new"}`))
	updateRec := httptest.NewRecorder()
	server.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d: %s", updateRec.Code, http.StatusOK, updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"title":"After"`) || !strings.Contains(updateRec.Body.String(), `"notes":"new"`) {
		t.Fatalf("update response does not contain updated session: %s", updateRec.Body.String())
	}
}

func TestAPIV1ReferenceCatalogsAndSessionLinks(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	requests := []struct {
		path string
		body string
		want string
	}{
		{"/api/v1/karts", `{"name":"Kart 12","chassis":"Tony Kart"}`, `"chassis":"Tony Kart"`},
		{"/api/v1/engines", `{"name":"Rotax OK","model":"FR125","serial_no":"R-001"}`, `"serial_no":"R-001"`},
		{"/api/v1/drivers", `{"name":"Test Driver"}`, `"name":"Test Driver"`},
		{"/api/v1/conditions", `{"name":"Morning","air_temp_C":22.5,"humidity_pct":61}`, `"air_temp_C":22.5`},
	}
	for _, tc := range requests {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s create status = %d, want %d: %s", tc.path, rec.Code, http.StatusCreated, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s create response does not contain %s: %s", tc.path, tc.want, rec.Body.String())
		}
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/karts/1", strings.NewReader(`{"name":"Kart 12 Evo","chassis":"Tony Kart 401"}`))
	updateRec := httptest.NewRecorder()
	server.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("kart update status = %d, want %d: %s", updateRec.Code, http.StatusOK, updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"name":"Kart 12 Evo"`) {
		t.Fatalf("kart update response does not contain updated name: %s", updateRec.Body.String())
	}

	sessionReq := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", strings.NewReader(`{
		"title":"Linked session",
		"kart_id":1,
		"engine_id":1,
		"driver_id":1,
		"condition_id":1
	}`))
	sessionRec := httptest.NewRecorder()
	server.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != http.StatusCreated {
		t.Fatalf("session create status = %d, want %d: %s", sessionRec.Code, http.StatusCreated, sessionRec.Body.String())
	}
	for _, want := range []string{`"kart_id":1`, `"engine_id":1`, `"driver_id":1`, `"condition_id":1`} {
		if !strings.Contains(sessionRec.Body.String(), want) {
			t.Fatalf("session response does not contain %s: %s", want, sessionRec.Body.String())
		}
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/conditions", nil)
	listRec := httptest.NewRecorder()
	server.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("conditions list status = %d, want %d: %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"name":"Morning"`) {
		t.Fatalf("conditions list missing created condition: %s", listRec.Body.String())
	}
}

func TestAPIV1DevicesFallbackAndUpsert(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	listRec := httptest.NewRecorder()
	server.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("fallback devices status = %d, want %d: %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"id":"pico-main"`) || !strings.Contains(listRec.Body.String(), `"id":"hostd"`) {
		t.Fatalf("fallback devices missing expected entries: %s", listRec.Body.String())
	}

	upsertReq := httptest.NewRequest(http.MethodPost, "/api/v1/devices", strings.NewReader(`{
		"id":"pico-main",
		"kind":"pico",
		"status":"online",
		"firmware":"0.2.0",
		"contract":"2.2",
		"latency_ms":12
	}`))
	upsertRec := httptest.NewRecorder()
	server.ServeHTTP(upsertRec, upsertReq)
	if upsertRec.Code != http.StatusOK {
		t.Fatalf("upsert device status = %d, want %d: %s", upsertRec.Code, http.StatusOK, upsertRec.Body.String())
	}
	if !strings.Contains(upsertRec.Body.String(), `"status":"online"`) || !strings.Contains(upsertRec.Body.String(), `"firmware":"0.2.0"`) {
		t.Fatalf("upsert device response missing fields: %s", upsertRec.Body.String())
	}
}

func TestAPIV1CalibrationsCreateAndActiveReplacement(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	for _, body := range []string{
		`{"kind":"load_cell","version":"bench-a","active":true,"params":{"offset":0,"scale":1},"notes":"first"}`,
		`{"kind":"load_cell","version":"bench-b","active":true,"params":{"offset":2,"scale":1.1},"notes":"second"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/calibrations", strings.NewReader(body))
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create calibration status = %d, want %d: %s", rec.Code, http.StatusCreated, rec.Body.String())
		}
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/calibrations", nil)
	listRec := httptest.NewRecorder()
	server.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list calibrations status = %d, want %d: %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"version":"bench-b"`) || !strings.Contains(listRec.Body.String(), `"active":true`) {
		t.Fatalf("active calibration missing: %s", listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"version":"bench-a"`) || !strings.Contains(listRec.Body.String(), `"active":false`) {
		t.Fatalf("old calibration was not deactivated: %s", listRec.Body.String())
	}
}

func TestAPIV1RunSnapshotsActiveCalibrations(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/calibrations", strings.NewReader(`{
		"kind":"load_cell",
		"version":"bench-a",
		"active":true,
		"params":{"offset":7,"scale":1.25}
	}`))
	createRec := httptest.NewRecorder()
	server.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create calibration status = %d, want %d: %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"sweep","start_now":true}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start run status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}
	if !strings.Contains(startRec.Body.String(), `"calibrations"`) || !strings.Contains(startRec.Body.String(), `"version":"bench-a"`) {
		t.Fatalf("run response missing calibration snapshot: %s", startRec.Body.String())
	}

	replaceReq := httptest.NewRequest(http.MethodPost, "/api/v1/calibrations", strings.NewReader(`{
		"kind":"load_cell",
		"version":"bench-b",
		"active":true,
		"params":{"offset":9,"scale":1.30}
	}`))
	replaceRec := httptest.NewRecorder()
	server.ServeHTTP(replaceRec, replaceReq)
	if replaceRec.Code != http.StatusCreated {
		t.Fatalf("replace calibration status = %d, want %d: %s", replaceRec.Code, http.StatusCreated, replaceRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1", nil)
	detailRec := httptest.NewRecorder()
	server.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("run detail status = %d, want %d: %s", detailRec.Code, http.StatusOK, detailRec.Body.String())
	}
	if !strings.Contains(detailRec.Body.String(), `"version":"bench-a"`) || strings.Contains(detailRec.Body.String(), `"version":"bench-b"`) {
		t.Fatalf("run detail did not preserve calibration snapshot: %s", detailRec.Body.String())
	}
}

func TestAPIV1DeviceOfflineCreatesAuditEvent(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	upsertReq := httptest.NewRequest(http.MethodPost, "/api/v1/devices", strings.NewReader(`{
		"id":"pico-main",
		"kind":"pico",
		"status":"offline",
		"firmware":"0.2.0",
		"contract":"2.2"
	}`))
	upsertRec := httptest.NewRecorder()
	server.ServeHTTP(upsertRec, upsertReq)
	if upsertRec.Code != http.StatusOK {
		t.Fatalf("upsert offline device status = %d, want %d: %s", upsertRec.Code, http.StatusOK, upsertRec.Body.String())
	}

	auditReq := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	auditRec := httptest.NewRecorder()
	server.ServeHTTP(auditRec, auditReq)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit status = %d, want %d: %s", auditRec.Code, http.StatusOK, auditRec.Body.String())
	}
	if !strings.Contains(auditRec.Body.String(), `"action":"device.offline"`) {
		t.Fatalf("offline audit event missing: %s", auditRec.Body.String())
	}
}

func TestAPIV1AttachmentsUploadListDownloadAndAudit(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore), WithAuthConfig(testAuthConfig()))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual","notes":"attachment target"}`))
	startReq.SetBasicAuth("operator", "operator-pass")
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	mustWriteField(t, writer, "entity_type", "run")
	mustWriteField(t, writer, "entity_id", "1")
	mustWriteField(t, writer, "notes", "signed protocol")
	file, err := writer.CreateFormFile("file", "protocol.txt")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := file.Write([]byte("calibration ok")); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	uploadReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", &body)
	uploadReq.Header.Set("Content-Type", writer.FormDataContentType())
	uploadReq.SetBasicAuth("engineer", "engineer-pass")
	uploadRec := httptest.NewRecorder()
	server.ServeHTTP(uploadRec, uploadReq)
	if uploadRec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, want %d: %s", uploadRec.Code, http.StatusCreated, uploadRec.Body.String())
	}
	for _, want := range []string{`"entity_type":"run"`, `"entity_id":"1"`, `"filename":"protocol.txt"`, `"actor":"engineer"`} {
		if !strings.Contains(uploadRec.Body.String(), want) {
			t.Fatalf("upload response missing %s: %s", want, uploadRec.Body.String())
		}
	}
	if strings.Contains(uploadRec.Body.String(), "calibration ok") {
		t.Fatalf("upload response leaked file data: %s", uploadRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments?entity_type=run&entity_id=1", nil)
	listReq.SetBasicAuth("viewer", "viewer-pass")
	listRec := httptest.NewRecorder()
	server.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d: %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"filename":"protocol.txt"`) {
		t.Fatalf("list response missing attachment: %s", listRec.Body.String())
	}

	downloadReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/1", nil)
	downloadReq.SetBasicAuth("viewer", "viewer-pass")
	downloadRec := httptest.NewRecorder()
	server.ServeHTTP(downloadRec, downloadReq)
	if downloadRec.Code != http.StatusOK {
		t.Fatalf("download status = %d, want %d: %s", downloadRec.Code, http.StatusOK, downloadRec.Body.String())
	}
	if downloadRec.Body.String() != "calibration ok" {
		t.Fatalf("download body = %q, want calibration ok", downloadRec.Body.String())
	}

	auditReq := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	auditReq.SetBasicAuth("admin", "admin-pass")
	auditRec := httptest.NewRecorder()
	server.ServeHTTP(auditRec, auditReq)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit status = %d, want %d: %s", auditRec.Code, http.StatusOK, auditRec.Body.String())
	}
	if !strings.Contains(auditRec.Body.String(), `"action":"attachment.upload"`) {
		t.Fatalf("audit response missing attachment upload: %s", auditRec.Body.String())
	}
}

func mustWriteField(t *testing.T, writer *multipart.Writer, key, value string) {
	t.Helper()
	if err := writer.WriteField(key, value); err != nil {
		t.Fatalf("write multipart field %s: %v", key, err)
	}
}

func TestTelemetryAcceptsProtocolLine(t *testing.T) {
	server := NewServer("", nil)
	req := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader("D,1500,125,1964,420,500,2\n"))
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
}

func TestTelemetryRejectsBadLine(t *testing.T) {
	server := NewServer("", nil)
	req := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader("bad"))
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestSetpointCallsCommandSink(t *testing.T) {
	var got protocol.Command
	server := NewServer("", func(_ context.Context, cmd protocol.Command) error {
		got = cmd
		return nil
	})
	req := httptest.NewRequest(http.MethodPost, "/setpoint", strings.NewReader(`{"throttle":500,"brake":200,"run":true}`))
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	want := protocol.Command{Mode: protocol.ModeThrottleDirect, SP: 500, Brake: 200, Run: protocol.RunIgnition}
	if got != want {
		t.Fatalf("command = %+v, want %+v", got, want)
	}
}

func TestSetpointAcceptsProtocol21Payload(t *testing.T) {
	var got protocol.Command
	server := NewServer("", func(_ context.Context, cmd protocol.Command) error {
		got = cmd
		return nil
	})
	req := httptest.NewRequest(http.MethodPost, "/setpoint", strings.NewReader(`{"mode":"rpm_hold","sp":7200,"brake":200,"run":true}`))
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	want := protocol.Command{Mode: protocol.ModeRPMHold, SP: 7200, Brake: 200, Run: protocol.RunIgnition}
	if got != want {
		t.Fatalf("command = %+v, want %+v", got, want)
	}
}

func TestAPIV1AuditLogRecordsMetadataAndCommands(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", func(_ context.Context, _ protocol.Command) error {
		return nil
	}, WithRunStore(runStore))

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/karts", strings.NewReader(`{"name":"Audit kart"}`))
	createRec := httptest.NewRecorder()
	server.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("kart create status = %d, want %d: %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/karts/1", strings.NewReader(`{"name":"Audit kart updated"}`))
	updateRec := httptest.NewRecorder()
	server.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("kart update status = %d, want %d: %s", updateRec.Code, http.StatusOK, updateRec.Body.String())
	}

	setpointReq := httptest.NewRequest(http.MethodPost, "/setpoint", strings.NewReader(`{"throttle":500,"brake":200,"run":true}`))
	setpointRec := httptest.NewRecorder()
	server.ServeHTTP(setpointRec, setpointReq)
	if setpointRec.Code != http.StatusOK {
		t.Fatalf("setpoint status = %d, want %d: %s", setpointRec.Code, http.StatusOK, setpointRec.Body.String())
	}

	auditReq := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	auditRec := httptest.NewRecorder()
	server.ServeHTTP(auditRec, auditReq)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit status = %d, want %d: %s", auditRec.Code, http.StatusOK, auditRec.Body.String())
	}
	for _, want := range []string{
		`"action":"kart.create"`,
		`"action":"kart.update"`,
		`"action":"command.setpoint"`,
		`"entity_type":"command"`,
	} {
		if !strings.Contains(auditRec.Body.String(), want) {
			t.Fatalf("audit response does not contain %s: %s", want, auditRec.Body.String())
		}
	}
}

func TestSetpointRejectsOutOfRange(t *testing.T) {
	server := NewServer("", nil)
	req := httptest.NewRequest(http.MethodPost, "/setpoint", strings.NewReader(`{"throttle":1001,"brake":0,"run":true}`))
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestRunsRecordTelemetryAndExportCSV(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/runs/start", strings.NewReader(`{"mode":"manual","notes":"test"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	telemetryReq := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader("D,1500,12.5,1963.5,42\n"))
	telemetryRec := httptest.NewRecorder()
	server.ServeHTTP(telemetryRec, telemetryReq)
	if telemetryRec.Code != http.StatusNoContent {
		t.Fatalf("telemetry status = %d, want %d: %s", telemetryRec.Code, http.StatusNoContent, telemetryRec.Body.String())
	}

	csvReq := httptest.NewRequest(http.MethodGet, "/runs/1/samples.csv", nil)
	csvRec := httptest.NewRecorder()
	server.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("csv status = %d, want %d: %s", csvRec.Code, http.StatusOK, csvRec.Body.String())
	}
	if !strings.Contains(csvRec.Body.String(), "1500,12.5,1963.5,42") {
		t.Fatalf("csv body does not contain telemetry sample: %s", csvRec.Body.String())
	}

	apiCSVReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/export.csv", nil)
	apiCSVRec := httptest.NewRecorder()
	server.ServeHTTP(apiCSVRec, apiCSVReq)
	if apiCSVRec.Code != http.StatusOK {
		t.Fatalf("api csv status = %d, want %d: %s", apiCSVRec.Code, http.StatusOK, apiCSVRec.Body.String())
	}
	if !strings.Contains(apiCSVRec.Body.String(), "1500,12.5,1963.5,42") {
		t.Fatalf("api csv body does not contain telemetry sample: %s", apiCSVRec.Body.String())
	}
}

func TestAPIV1RunExportParquet(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	telemetryReq := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader("D,1500,12.5,1963.5,42\n"))
	telemetryRec := httptest.NewRecorder()
	server.ServeHTTP(telemetryRec, telemetryReq)
	if telemetryRec.Code != http.StatusNoContent {
		t.Fatalf("telemetry status = %d, want %d: %s", telemetryRec.Code, http.StatusNoContent, telemetryRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/export.parquet", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("parquet status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.Bytes()
	if len(body) < 8 || !bytes.Equal(body[:4], []byte("PAR1")) || !bytes.Equal(body[len(body)-4:], []byte("PAR1")) {
		t.Fatalf("response is not a parquet file, len=%d", len(body))
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/vnd.apache.parquet" {
		t.Fatalf("Content-Type = %q, want application/vnd.apache.parquet", contentType)
	}
}

func TestAPIV1RunDetailIncludesSummaryMetrics(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"sweep","notes":"summary"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	for _, line := range []string{
		"D,1500,12.5,1963.5,42\n",
		"D,1800,14.0,2638.9,45\n",
	} {
		telemetryReq := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader(line))
		telemetryRec := httptest.NewRecorder()
		server.ServeHTTP(telemetryRec, telemetryReq)
		if telemetryRec.Code != http.StatusNoContent {
			t.Fatalf("telemetry status = %d, want %d: %s", telemetryRec.Code, http.StatusNoContent, telemetryRec.Body.String())
		}
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1", nil)
	detailRec := httptest.NewRecorder()
	server.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want %d: %s", detailRec.Code, http.StatusOK, detailRec.Body.String())
	}
	for _, want := range []string{
		`"samples":2`,
		`"max_power_W":2638.9`,
		`"max_torque_Nm":14`,
		`"rpm_at_max_power":1800`,
		`"max_temp_C":45`,
	} {
		if !strings.Contains(detailRec.Body.String(), want) {
			t.Fatalf("detail does not contain %s: %s", want, detailRec.Body.String())
		}
	}
}

func TestAPIV1RunSamplesJSONDownsampleAndRPMAxis(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"sweep"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}
	for _, line := range []string{
		"D,2000,10,2094,40\n",
		"D,1000,8,838,38\n",
		"D,3000,12,3770,42\n",
	} {
		req := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader(line))
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("telemetry status = %d, want %d: %s", rec.Code, http.StatusNoContent, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/samples?x=rpm&downsample=2", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("samples status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"rpm":1000`) || !strings.Contains(rec.Body.String(), `"rpm":3000`) {
		t.Fatalf("samples response does not contain expected rpm endpoints: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"rpm":2000`) {
		t.Fatalf("samples response was not downsampled: %s", rec.Body.String())
	}
}

func TestAPIV1RunSamplesTimeAxisDownsampleIsBounded(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"sweep"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d: %s", startRec.Code, startRec.Body.String())
	}

	const n = 60
	for i := 0; i < n; i++ {
		line := fmt.Sprintf("D,%d,10,2000,40\n", 1000+i)
		req := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader(line))
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("telemetry %d status = %d: %s", i, rec.Code, rec.Body.String())
		}
	}

	// Default time axis with a downsample limit: the response must be bounded to
	// ~limit samples, not the whole run.
	const limit = 8
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/runs/1/samples?downsample=%d", limit), nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("samples status = %d: %s", rec.Code, rec.Body.String())
	}
	var samples []store.TelemetrySample
	if err := json.Unmarshal(rec.Body.Bytes(), &samples); err != nil {
		t.Fatalf("decode samples: %v", err)
	}
	if len(samples) == 0 || len(samples) > limit+1 {
		t.Fatalf("downsampled response has %d samples, want 1..%d", len(samples), limit+1)
	}
	if len(samples) >= n {
		t.Fatalf("response was not downsampled: %d samples for a %d-sample run", len(samples), n)
	}
	if samples[0].RPM != 1000 || samples[len(samples)-1].RPM != float64(1000+n-1) {
		t.Fatalf("endpoints not preserved: first=%v last=%v", samples[0].RPM, samples[len(samples)-1].RPM)
	}

	// No downsample param returns the full series (unchanged behaviour).
	fullReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/samples", nil)
	fullRec := httptest.NewRecorder()
	server.ServeHTTP(fullRec, fullReq)
	var full []store.TelemetrySample
	if err := json.Unmarshal(fullRec.Body.Bytes(), &full); err != nil {
		t.Fatalf("decode full samples: %v", err)
	}
	if len(full) != n {
		t.Fatalf("full response has %d samples, want %d", len(full), n)
	}
}

func TestAPIV1ImportCSVAppendsSamples(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"imported"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	csvBody := `ts,rpm,torque_Nm,power_W,temp_C,throttle_act,mode
2026-06-28T00:00:00Z,1000,10,1047,30,500,2
2026-06-28T00:00:00.020Z,1200,12,1508,31,520,2
`
	importReq := httptest.NewRequest(http.MethodPost, "/api/v1/imports/csv?run_id=1", strings.NewReader(csvBody))
	importReq.Header.Set("Content-Type", "text/csv")
	importRec := httptest.NewRecorder()
	server.ServeHTTP(importRec, importReq)
	if importRec.Code != http.StatusCreated {
		t.Fatalf("import status = %d, want %d: %s", importRec.Code, http.StatusCreated, importRec.Body.String())
	}
	if !strings.Contains(importRec.Body.String(), `"samples":2`) {
		t.Fatalf("import response missing sample count: %s", importRec.Body.String())
	}

	samplesReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/samples", nil)
	samplesRec := httptest.NewRecorder()
	server.ServeHTTP(samplesRec, samplesReq)
	if samplesRec.Code != http.StatusOK {
		t.Fatalf("samples status = %d, want %d: %s", samplesRec.Code, http.StatusOK, samplesRec.Body.String())
	}
	if !strings.Contains(samplesRec.Body.String(), `"rpm":1000`) || !strings.Contains(samplesRec.Body.String(), `"rpm":1200`) {
		t.Fatalf("samples response missing imported data: %s", samplesRec.Body.String())
	}

	auditReq := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	auditRec := httptest.NewRecorder()
	server.ServeHTTP(auditRec, auditReq)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit status = %d, want %d: %s", auditRec.Code, http.StatusOK, auditRec.Body.String())
	}
	if !strings.Contains(auditRec.Body.String(), `"action":"import.csv"`) {
		t.Fatalf("audit response missing import event: %s", auditRec.Body.String())
	}
}

func TestAPIV1ImportAiMCSV(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"imported"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	aimBody := "\"Format\",\"AiM CSV File\"\n\"Sample Rate\",\"50\"\n\n" +
		"\"Time\",\"Engine RPM\",\"Water Temp\"\n\"s\",\"rpm\",\"C\"\n" +
		"0.00,1200,45\n0.02,8000,52\n"
	importReq := httptest.NewRequest(http.MethodPost, "/api/v1/imports/csv?run_id=1&format=aim", strings.NewReader(aimBody))
	importReq.Header.Set("Content-Type", "text/csv")
	importRec := httptest.NewRecorder()
	server.ServeHTTP(importRec, importReq)
	if importRec.Code != http.StatusCreated {
		t.Fatalf("import status = %d, want %d: %s", importRec.Code, http.StatusCreated, importRec.Body.String())
	}
	if !strings.Contains(importRec.Body.String(), `"samples":2`) {
		t.Fatalf("import response missing sample count: %s", importRec.Body.String())
	}

	samplesReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/samples", nil)
	samplesRec := httptest.NewRecorder()
	server.ServeHTTP(samplesRec, samplesReq)
	if !strings.Contains(samplesRec.Body.String(), `"rpm":8000`) {
		t.Fatalf("samples response missing imported AiM data: %s", samplesRec.Body.String())
	}
}

func TestTelemetryRecordingKeepsEngineChannel(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"manual"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader("D,2350,205,5045,1480,640,1,214,11750,7"))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("telemetry status = %d, want 204: %s", rec.Code, rec.Body.String())
	}

	samplesReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/samples", nil)
	samplesRec := httptest.NewRecorder()
	server.ServeHTTP(samplesRec, samplesReq)
	for _, want := range []string{`"torque_engine_Nm":21.4`, `"rpm_engine":11750`} {
		if !strings.Contains(samplesRec.Body.String(), want) {
			t.Fatalf("samples response missing %s: %s", want, samplesRec.Body.String())
		}
	}
}

func TestAsyncTelemetryBindsRunBeforeQueue(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))
	ctx := context.Background()

	first, err := runStore.StartRun(ctx, store.RunStart{Mode: "manual"})
	if err != nil {
		t.Fatalf("start first: %v", err)
	}
	if err := server.BroadcastTelemetryLine("D,1000,100,1047,300,0,2"); err != nil {
		t.Fatalf("broadcast telemetry: %v", err)
	}
	if _, err := runStore.StopActiveRun(ctx); err != nil {
		t.Fatalf("stop first: %v", err)
	}
	second, err := runStore.StartRun(ctx, store.RunStart{Mode: "manual"})
	if err != nil {
		t.Fatalf("start second: %v", err)
	}

	var firstSamples, secondSamples []store.TelemetrySample
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		firstSamples, _ = runStore.ListSamples(ctx, first.ID)
		secondSamples, _ = runStore.ListSamples(ctx, second.ID)
		if len(firstSamples) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(firstSamples) != 1 {
		t.Fatalf("first run samples = %d, want 1", len(firstSamples))
	}
	if len(secondSamples) != 0 {
		t.Fatalf("second run samples = %d, want 0", len(secondSamples))
	}
}

func TestAPIV1RunRecommendations(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"mode":"sweep"}`))
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want %d: %s", startRec.Code, http.StatusCreated, startRec.Body.String())
	}
	for _, sample := range []store.TelemetrySample{
		{RunID: 1, RPM: 7000, TorqueNm: 38, PowerW: 6100, TempC: 75},
		{RunID: 1, RPM: 7200, TorqueNm: 40, PowerW: 6500, TempC: 92},
	} {
		if _, err := runStore.AppendSample(context.Background(), sample); err != nil {
			t.Fatalf("append sample: %v", err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs/1/recommendations", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("recommendations status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	for _, want := range []string{`"code":"temperature_high"`, `"code":"power_peak"`, `"code":"torque_peak"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("recommendations missing %s: %s", want, rec.Body.String())
		}
	}
	if !strings.Contains(rec.Body.String(), `"rules_version":"rules-2026-06-28.1"`) {
		t.Fatalf("recommendations missing rules version: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"generated_at"`) {
		t.Fatalf("recommendations missing generated_at: %s", rec.Body.String())
	}
	stored, err := runStore.ListRecommendations(context.Background(), 1)
	if err != nil {
		t.Fatalf("list stored recommendations: %v", err)
	}
	if len(stored) != 0 {
		t.Fatalf("GET recommendations must be read-only; stored = %d, want 0", len(stored))
	}
}

func TestAPIV1RunsCompareBaselineDelta(t *testing.T) {
	ctx := context.Background()
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	baseline, err := runStore.StartRun(ctx, store.RunStart{Mode: "sweep", Notes: "baseline"})
	if err != nil {
		t.Fatalf("start baseline: %v", err)
	}
	candidate, err := runStore.StartRun(ctx, store.RunStart{Mode: "sweep", Notes: "candidate"})
	if err != nil {
		t.Fatalf("start candidate: %v", err)
	}
	for _, sample := range []store.TelemetrySample{
		{RunID: baseline.ID, RPM: 1000, TorqueNm: 10, PowerW: 1000, TempC: 40},
		{RunID: baseline.ID, RPM: 1120, TorqueNm: 12, PowerW: 1200, TempC: 42},
		{RunID: candidate.ID, RPM: 1020, TorqueNm: 11, PowerW: 1110, TempC: 41},
		{RunID: candidate.ID, RPM: 1110, TorqueNm: 13, PowerW: 1330, TempC: 43},
	} {
		if _, err := runStore.AppendSample(ctx, sample); err != nil {
			t.Fatalf("append sample: %v", err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs/compare?ids=1,2&baseline_id=1&bin_rpm=250", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("compare status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	for _, want := range []string{
		`"baseline_id":1`,
		`"bin_rpm":250`,
		`"notes":"baseline"`,
		`"notes":"candidate"`,
		`"delta_power_W":120`,
		`"delta_torque_Nm":1`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("compare response does not contain %s: %s", want, rec.Body.String())
		}
	}
}

func testAuthConfig() AuthConfig {
	return AuthConfig{
		Enabled: true,
		Realm:   "test",
		Users: map[string]AuthUser{
			"viewer":   {Password: "viewer-pass", Role: RoleViewer},
			"operator": {Password: "operator-pass", Role: RoleOperator},
			"engineer": {Password: "engineer-pass", Role: RoleEngineer},
			"admin":    {Password: "admin-pass", Role: RoleAdmin},
		},
	}
}

func TestSessionRecommendationsEndpoint(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore))

	session, err := runStore.CreateSession(context.Background(), store.SessionStart{Title: "repeatability"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	path := "/api/v1/sessions/" + strconv.FormatInt(session.ID, 10) + "/recommendations"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var payload struct {
		SessionID       int64 `json:"session_id"`
		Recommendations []struct {
			Code         string `json:"code"`
			RulesVersion string `json:"rules_version"`
		} `json:"recommendations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.SessionID != session.ID {
		t.Fatalf("session_id = %d, want %d", payload.SessionID, session.ID)
	}
	if len(payload.Recommendations) != 2 ||
		payload.Recommendations[0].Code != "insufficient_runs" ||
		payload.Recommendations[1].Code != "missing_conditions" {
		t.Fatalf("recommendations = %+v, want insufficient_runs + missing_conditions", payload.Recommendations)
	}
	if payload.Recommendations[0].RulesVersion != analytics.SessionRulesVersion {
		t.Fatalf("rules_version = %q, want %q", payload.Recommendations[0].RulesVersion, analytics.SessionRulesVersion)
	}
}

func TestSetpointClampsRPMHold(t *testing.T) {
	cmd, err := commandFromSetpointPayload("rpm_hold", 20000, 0, 100, true)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if cmd.SP != maxSafeRPM {
		t.Fatalf("rpm-hold SP = %d, want clamped to %d", cmd.SP, maxSafeRPM)
	}
	cmd2, err := commandFromSetpointPayload("throttle_direct", 900, 0, 100, true)
	if err != nil || cmd2.SP != 900 {
		t.Fatalf("throttle-direct SP = %d (err %v), want 900 unchanged", cmd2.SP, err)
	}
	if _, err := commandFromSetpointPayload("SWEEP", 8000, 0, 100, true); err == nil {
		t.Fatal("SWEEP must be rejected until the firmware protocol supports it")
	}
}

// A forward-auth identity header must only be believed when the request comes
// from a trusted proxy IP. A direct hit (bypassing the proxy) that spoofs
// X-Forwarded-User: admin must be rejected; the same headers from loopback
// (where the reverse proxy terminates) must be honored.
func TestForwardAuthRequiresTrustedProxy(t *testing.T) {
	_, loopback, err := net.ParseCIDR("127.0.0.0/8")
	if err != nil {
		t.Fatalf("parse loopback CIDR: %v", err)
	}
	auth := AuthConfig{
		Enabled:          true,
		Realm:            "test",
		TrustForwardAuth: true,
		TrustedProxies:   []*net.IPNet{loopback},
		Users:            map[string]AuthUser{},
	}
	server := NewServer(t.TempDir(), nil, WithRunStore(store.NewMemoryStore()), WithAuthConfig(auth))

	// audit-log requires RoleAdmin.
	newReq := func(remoteAddr string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
		req.RemoteAddr = remoteAddr
		req.Header.Set("X-Forwarded-User", "attacker")
		req.Header.Set("X-Forwarded-Roles", "admin")
		return req
	}

	// Untrusted source spoofing admin -> auth must fail (401).
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, newReq("203.0.113.7:5555"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("spoofed forward-auth from untrusted IP: status = %d, want 401", rec.Code)
	}

	// Trusted loopback proxy -> auth accepted (not 401/forbidden).
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, newReq("127.0.0.1:5555"))
	if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
		t.Fatalf("forward-auth admin from trusted loopback: status = %d, want authenticated", rec.Code)
	}

	// With no trusted proxies configured, forward-auth must never be honored.
	auth.TrustedProxies = nil
	server = NewServer(t.TempDir(), nil, WithRunStore(store.NewMemoryStore()), WithAuthConfig(auth))
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, newReq("127.0.0.1:5555"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("forward-auth with empty trusted-proxy list: status = %d, want 401 (fail closed)", rec.Code)
	}

	// Shared secret: even from a trusted IP, a missing/wrong token is rejected;
	// the correct token is accepted.
	auth.TrustedProxies = []*net.IPNet{loopback}
	auth.ForwardAuthToken = "s3cret"
	server = NewServer(t.TempDir(), nil, WithRunStore(store.NewMemoryStore()), WithAuthConfig(auth))

	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, newReq("127.0.0.1:5555")) // trusted IP, no token
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("forward-auth from trusted IP without the shared secret: status = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	withTok := newReq("127.0.0.1:5555")
	withTok.Header.Set("X-Forwarded-Auth-Token", "s3cret")
	server.ServeHTTP(rec, withTok)
	if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
		t.Fatalf("forward-auth from trusted IP with correct secret: status = %d, want authenticated", rec.Code)
	}
}

// Password hygiene: bcrypt hashes are recognized and authenticate the original
// password, while plaintext still works for backward compatibility.
func TestPasswordHashingHelpers(t *testing.T) {
	if IsBcryptHash("plain-text") {
		t.Fatal("plaintext misclassified as bcrypt hash")
	}
	hash, err := HashPassword("s3cret-pass")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !IsBcryptHash(hash) {
		t.Fatalf("HashPassword output not recognized as bcrypt: %q", hash)
	}
	if !passwordMatches(hash, "s3cret-pass") {
		t.Fatal("bcrypt hash did not match the original password")
	}
	if passwordMatches(hash, "wrong-pass") {
		t.Fatal("bcrypt hash matched a wrong password")
	}
	// Back-compat: a plaintext stored password still authenticates.
	if !passwordMatches("legacy-plain", "legacy-plain") {
		t.Fatal("plaintext password no longer authenticates (broke back-compat)")
	}
}

// A bcrypt-hashed password in AuthConfig authenticates a request end-to-end.
func TestAuthAcceptsBcryptHashedPassword(t *testing.T) {
	hash, err := HashPassword("engineer-secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	auth := AuthConfig{
		Enabled: true,
		Realm:   "test",
		Users:   map[string]AuthUser{"eng": {Password: hash, Role: RoleAdmin}},
	}
	server := NewServer(t.TempDir(), nil, WithRunStore(store.NewMemoryStore()), WithAuthConfig(auth))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	req.SetBasicAuth("eng", "engineer-secret")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
		t.Fatalf("bcrypt-hashed cred rejected: status = %d", rec.Code)
	}

	bad := httptest.NewRequest(http.MethodGet, "/api/v1/audit-log", nil)
	bad.SetBasicAuth("eng", "wrong")
	badRec := httptest.NewRecorder()
	server.ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password accepted: status = %d, want 401", badRec.Code)
	}
}

// The JSON telemetry path must enforce the same contract ranges as the line
// protocol — a valid JSON frame is accepted, an out-of-range one is rejected
// (previously JSON pulled bare numbers with no bounds).
func TestTelemetryJSONValidatesRanges(t *testing.T) {
	server := NewServer("", nil)

	good := httptest.NewRequest(http.MethodPost, "/telemetry",
		strings.NewReader(`{"rpm":1500,"torque_Nm":12.5,"power_W":1964,"temp_C":42,"throttle_act":500,"mode":"throttle_direct"}`))
	goodRec := httptest.NewRecorder()
	server.ServeHTTP(goodRec, good)
	if goodRec.Code != http.StatusNoContent {
		t.Fatalf("valid JSON telemetry: status = %d, want 204: %s", goodRec.Code, goodRec.Body.String())
	}

	// rpm far past the 16000 contract ceiling must be rejected, not stored.
	bad := httptest.NewRequest(http.MethodPost, "/telemetry",
		strings.NewReader(`{"rpm":999999,"torque_Nm":12.5,"power_W":1964,"temp_C":42}`))
	badRec := httptest.NewRecorder()
	server.ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range JSON telemetry: status = %d, want 400", badRec.Code)
	}
}

// /api/v1/status must report real readiness — store kind, DB-writable, transport,
// telemetry age and the recording-loss counters — not hardcoded decoration.
func TestMetricsEndpointExposesCounters(t *testing.T) {
	// Auth enabled to prove /metrics is public (scraped without credentials).
	server := NewServer("", nil, WithRunStore(store.NewMemoryStore()),
		WithAuthConfig(AuthConfig{Enabled: true, Users: map[string]AuthUser{
			"v": {Password: "p", Role: RoleViewer},
		}}))

	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics = %d, want 200 (must be unauthenticated)", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("/metrics content-type = %q, want text/plain exposition format", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"rotax_hostd_up 1",
		"# TYPE rotax_telemetry_recorded_samples_total counter",
		"rotax_telemetry_dropped_samples_total 0",
		"rotax_db_write_errors_total 0",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("/metrics missing %q:\n%s", want, body)
		}
	}
	// Age gauge is absent until the first frame, present afterwards.
	if strings.Contains(body, "rotax_telemetry_age_seconds") {
		t.Fatalf("age gauge present before any telemetry: %s", body)
	}
	if err := server.BroadcastTelemetryLine("D,1500,125,1964,420,500,2\n"); err != nil {
		t.Fatalf("inject telemetry: %v", err)
	}
	rec2 := httptest.NewRecorder()
	server.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec2.Body.String(), "rotax_telemetry_age_seconds") {
		t.Fatalf("age gauge missing after a frame: %s", rec2.Body.String())
	}
}

func TestAPIV1StatusReportsReadiness(t *testing.T) {
	runStore := store.NewMemoryStore()
	server := NewServer("", nil, WithRunStore(runStore), WithTransport("sil"))

	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"store":"memory"`, `"db_writable":true`, `"transport":"sil"`,
		`"dropped_samples":0`, `"db_write_errors":0`, `"telemetry_age_s":null`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("status missing %s: %s", want, body)
		}
	}

	// After a telemetry frame, the age becomes a number and daq goes live.
	tele := httptest.NewRequest(http.MethodPost, "/telemetry", strings.NewReader("D,1500,125,1964,420,500,2\n"))
	server.ServeHTTP(httptest.NewRecorder(), tele)
	rec2 := httptest.NewRecorder()
	server.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if strings.Contains(rec2.Body.String(), `"telemetry_age_s":null`) {
		t.Fatalf("telemetry age still null after a frame: %s", rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), `"daq":"online"`) {
		t.Fatalf("daq not online after a fresh frame: %s", rec2.Body.String())
	}
}

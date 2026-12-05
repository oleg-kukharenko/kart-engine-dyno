// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/analytics"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/ingestion"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type CommandSink func(context.Context, protocol.Command) error
type Option func(*Server)

type Role int

const (
	RoleViewer Role = iota
	RoleOperator
	RoleEngineer
	RoleAdmin
)

type AuthUser struct {
	Password string
	Role     Role
}

type AuthConfig struct {
	Enabled          bool
	Realm            string
	TrustForwardAuth bool
	// TrustedProxies are the networks a forward-auth request may originate from.
	// X-Forwarded-User/Roles headers are only honored when the request's client
	// IP falls inside one of these — otherwise anyone able to reach hostd
	// directly (bypassing the reverse proxy) could spoof the identity headers.
	// Empty means forward-auth is never honored (fail closed).
	TrustedProxies []*net.IPNet
	// ForwardAuthToken, when set, is a shared secret the reverse proxy must send
	// in X-Forwarded-Auth-Token. It raises the trust boundary from "any process
	// on a trusted-proxy IP" (e.g. anything on loopback) to "the proxy that
	// knows the secret", so a co-located process can't forge identity headers.
	ForwardAuthToken string
	Users            map[string]AuthUser
}

type authContextKey string

const (
	authActorKey authContextKey = "auth.actor"
	authRoleKey  authContextKey = "auth.role"
)

type Server struct {
	mux         *http.ServeMux
	hub         *hub
	commandSink CommandSink
	runStore    store.RunStore
	auth        AuthConfig
	transport   string // DAQ transport wired by main.go (sil|serial|mqtt|bridge)
	// Max attachment upload size. Attachments are stored in-DB (BYTEA) and read
	// whole into memory, so a large cap bloats the database and every backup
	// (review #7). Configurable via ROTAX_MAX_ATTACHMENT_MB; keep it small and use
	// external object storage for heavy artifacts.
	maxAttachmentBytes int64
	recordCh           chan store.TelemetrySample
	// Recording observability (review #3): telemetry recording is best-effort and
	// must never stall the realtime path, but silent loss on a dyno means an
	// incomplete curve nobody notices. These counters make loss visible (logged
	// periodically and surfaced in /api/v1/status).
	droppedSamples  atomic.Int64 // samples dropped because the record queue was full
	dbWriteErrors   atomic.Int64 // AppendSample failures in the worker (non ErrNoActiveRun)
	recordedSamples atomic.Int64 // samples successfully persisted
	lastTelemetryNS atomic.Int64 // unix-nano of the last telemetry frame ingested
	// Optional host-side safety supervisor hook (opt-in). Invoked for every
	// decoded telemetry frame so a coarse host limiter can react to a hard-limit
	// breach that develops between operator setpoints. nil unless wired by main.go.
	telemetryObserver func(protocol.Telemetry)
}

// IsBcryptHash reports whether stored looks like a bcrypt hash (as opposed to a
// plaintext password kept for backward compatibility).
func IsBcryptHash(stored string) bool {
	return strings.HasPrefix(stored, "$2a$") ||
		strings.HasPrefix(stored, "$2b$") ||
		strings.HasPrefix(stored, "$2y$")
}

// HashPassword returns a bcrypt hash of plain, so operators can move creds off
// plaintext (see hostd's hash-password subcommand).
func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	return string(h), err
}

func passwordMatches(stored, provided string) bool {
	if IsBcryptHash(stored) {
		return bcrypt.CompareHashAndPassword([]byte(stored), []byte(provided)) == nil
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(stored)) == 1
}

func ParseRole(raw string) (Role, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "viewer", "read":
		return RoleViewer, true
	case "operator", "op":
		return RoleOperator, true
	case "engineer", "eng":
		return RoleEngineer, true
	case "admin", "administrator":
		return RoleAdmin, true
	default:
		return RoleViewer, false
	}
}

func RoleName(role Role) string {
	switch role {
	case RoleAdmin:
		return "admin"
	case RoleEngineer:
		return "engineer"
	case RoleOperator:
		return "operator"
	default:
		return "viewer"
	}
}

// WithTransport records which DAQ transport hostd wired up (sil | serial | mqtt |
// bridge), so /api/v1/status can report it truthfully instead of a hardcode.
func WithTransport(name string) Option {
	return func(s *Server) { s.transport = name }
}

// WithTelemetryObserver registers a callback invoked with every decoded
// telemetry frame (both the line-protocol and JSON ingestion paths). It is used
// to drive the optional host-side safety supervisor; the callback must be cheap
// and non-blocking (it runs on the ingestion path).
func WithTelemetryObserver(fn func(protocol.Telemetry)) Option {
	return func(server *Server) { server.telemetryObserver = fn }
}

func (s *Server) notifyTelemetry(t protocol.Telemetry) {
	if s.telemetryObserver != nil {
		s.telemetryObserver(t)
	}
}

func WithRunStore(runStore store.RunStore) Option {
	return func(server *Server) {
		server.runStore = runStore
	}
}

func WithAuthConfig(auth AuthConfig) Option {
	return func(server *Server) {
		server.auth = auth
	}
}

func NewServer(dashboardDir string, commandSink CommandSink, opts ...Option) *Server {
	server := &Server{
		mux:         http.NewServeMux(),
		hub:         newHub(),
		commandSink: commandSink,
	}
	for _, opt := range opts {
		opt(server)
	}
	// Attachment cap: ROTAX_MAX_ATTACHMENT_MB (default 16 MiB). Bounds in-DB blob
	// growth; a heavy default would bloat every backup.
	server.maxAttachmentBytes = 16 << 20
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("ROTAX_MAX_ATTACHMENT_MB"))); err == nil && v > 0 {
		server.maxAttachmentBytes = int64(v) << 20
	}
	if server.runStore != nil {
		server.recordCh = make(chan store.TelemetrySample, 512)
		go server.recordWorker()
		go server.monitorRecording(30 * time.Second)
	}
	server.routes(dashboardDir)
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.auth.Enabled {
		next, ok := s.authorize(w, r)
		if !ok {
			return
		}
		r = next
	}
	s.mux.ServeHTTP(w, r)
}

// BroadcastTelemetryLine publishes one protocol telemetry line to WebSocket clients.
func (s *Server) BroadcastTelemetryLine(line string) error {
	telemetry, message, err := telemetryMessage([]byte(line), time.Now().UTC())
	if err != nil {
		return err
	}
	s.lastTelemetryNS.Store(time.Now().UnixNano())
	s.notifyTelemetry(telemetry)
	s.recordTelemetryAsync(telemetry)
	s.hub.broadcast(message)
	return nil
}

func (s *Server) routes(dashboardDir string) {
	s.mux.HandleFunc("/healthz", s.healthz)
	s.mux.HandleFunc("/api/v1/health", s.apiV1Health)
	s.mux.HandleFunc("/api/v1/status", s.apiV1Status)
	s.mux.HandleFunc("/metrics", s.metrics)
	s.mux.HandleFunc("/api/v1/runs", s.apiV1Runs)
	s.mux.HandleFunc("/api/v1/runs/", s.apiV1Run)
	s.mux.HandleFunc("/api/v1/sessions", s.apiV1Sessions)
	s.mux.HandleFunc("/api/v1/sessions/", s.apiV1Session)
	s.mux.HandleFunc("/api/v1/karts", s.apiV1Karts)
	s.mux.HandleFunc("/api/v1/karts/", s.apiV1Kart)
	s.mux.HandleFunc("/api/v1/engines", s.apiV1Engines)
	s.mux.HandleFunc("/api/v1/engines/", s.apiV1Engine)
	s.mux.HandleFunc("/api/v1/engine-references", s.apiV1EngineReferences)
	s.mux.HandleFunc("/api/v1/drivers", s.apiV1Drivers)
	s.mux.HandleFunc("/api/v1/drivers/", s.apiV1Driver)
	s.mux.HandleFunc("/api/v1/conditions", s.apiV1Conditions)
	s.mux.HandleFunc("/api/v1/conditions/", s.apiV1Condition)
	s.mux.HandleFunc("/api/v1/devices", s.apiV1Devices)
	s.mux.HandleFunc("/api/v1/calibrations", s.apiV1Calibrations)
	s.mux.HandleFunc("/api/v1/audit-log", s.apiV1AuditLog)
	s.mux.HandleFunc("/api/v1/imports/csv", s.apiV1ImportCSV)
	s.mux.HandleFunc("/api/v1/attachments", s.apiV1Attachments)
	s.mux.HandleFunc("/api/v1/attachments/", s.apiV1Attachment)
	s.mux.HandleFunc("/telemetry", s.telemetry)
	s.mux.HandleFunc("/setpoint", s.setpoint)
	s.mux.HandleFunc("/runs", s.runs)
	s.mux.HandleFunc("/runs/start", s.startRun)
	s.mux.HandleFunc("/runs/stop", s.stopRun)
	s.mux.HandleFunc("/runs/active", s.activeRun)
	s.mux.HandleFunc("/runs/", s.runAsset)
	s.mux.HandleFunc("/api/v1/ws", s.websocket)
	s.mux.HandleFunc("/ws", s.websocket)
	if dashboardDir != "" {
		s.mux.Handle("/", http.FileServer(http.Dir(dashboardDir)))
	}
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	required, protected := requiredRole(r)
	if !protected {
		return r, true
	}

	actor, role, ok := s.authenticate(r)
	if !ok {
		realm := s.auth.Realm
		if realm == "" {
			realm = "ROTAX_KZ_OK"
		}
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Basic realm=%q`, realm))
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return nil, false
	}
	if role < required {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}

	ctx := context.WithValue(r.Context(), authActorKey, actor)
	ctx = context.WithValue(ctx, authRoleKey, role)
	return r.WithContext(ctx), true
}

// forwardAuthAllowed reports whether the request arrives from a configured
// trusted proxy, so its X-Forwarded-* identity headers may be believed.
// Fails closed: no trusted-proxy allowlist -> forward-auth is never honored.
func (s *Server) forwardAuthAllowed(r *http.Request) bool {
	if len(s.auth.TrustedProxies) == 0 {
		return false
	}
	// If a shared secret is configured, the proxy must present it. This closes
	// the "any local process on a trusted IP can forge headers" gap: a bare IP
	// allowlist trusts the host, not specifically the proxy.
	if s.auth.ForwardAuthToken != "" {
		got := r.Header.Get("X-Forwarded-Auth-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.auth.ForwardAuthToken)) != 1 {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr // RemoteAddr may already be a bare IP
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	for _, network := range s.auth.TrustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) authenticate(r *http.Request) (string, Role, bool) {
	if s.auth.TrustForwardAuth && s.forwardAuthAllowed(r) {
		user := strings.TrimSpace(r.Header.Get("X-Forwarded-User"))
		if user != "" {
			// Only one canonical role header (X-Forwarded-Roles). Accepting a
			// second spelling would double what the proxy must strip and turn the
			// un-stripped one into a client-controlled escalation channel.
			role := highestRoleFromHeader(r.Header.Get("X-Forwarded-Roles"))
			return user, role, true
		}
	}

	username, password, ok := r.BasicAuth()
	if !ok {
		return "", RoleViewer, false
	}
	user, ok := s.auth.Users[username]
	if !ok {
		return "", RoleViewer, false
	}
	if !passwordMatches(user.Password, password) {
		return "", RoleViewer, false
	}
	return username, user.Role, true
}

func highestRoleFromHeader(raw string) Role {
	role := RoleViewer
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' '
	}) {
		if parsed, ok := ParseRole(part); ok && parsed > role {
			role = parsed
		}
	}
	return role
}

func requiredRole(r *http.Request) (Role, bool) {
	path := r.URL.Path
	if path == "/healthz" || path == "/api/v1/health" || path == "/metrics" {
		return RoleViewer, false
	}
	if path == "/api/v1/audit-log" {
		return RoleAdmin, true
	}
	if path == "/setpoint" || path == "/telemetry" || path == "/runs/start" || path == "/runs/stop" {
		return RoleOperator, true
	}
	if path == "/api/v1/runs" && r.Method == http.MethodPost {
		return RoleOperator, true
	}
	if strings.HasPrefix(path, "/api/v1/runs/") && r.Method != http.MethodGet {
		return RoleOperator, true
	}
	if strings.HasPrefix(path, "/api/v1/calibrations") || strings.HasPrefix(path, "/api/v1/devices") {
		if r.Method == http.MethodGet {
			return RoleViewer, true
		}
		return RoleEngineer, true
	}
	if strings.HasPrefix(path, "/api/v1/imports") {
		if r.Method == http.MethodGet {
			return RoleViewer, true
		}
		return RoleEngineer, true
	}
	if strings.HasPrefix(path, "/api/v1/attachments") {
		if r.Method == http.MethodGet {
			return RoleViewer, true
		}
		return RoleEngineer, true
	}
	// POST /api/v1/engines/{id}/health is a read-only wear computation (no store
	// write, no audit) — it must not fall through to mutatesMetadata's RoleEngineer,
	// or a viewer clicking "Assess wear" gets a 403.
	if r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/engines/") && strings.HasSuffix(path, "/health") {
		return RoleViewer, true
	}
	if mutatesMetadata(path, r.Method) {
		return RoleEngineer, true
	}
	return RoleViewer, true
}

func mutatesMetadata(path, method string) bool {
	if method != http.MethodPost && method != http.MethodPut && method != http.MethodPatch && method != http.MethodDelete {
		return false
	}
	for _, prefix := range []string{
		"/api/v1/sessions",
		"/api/v1/karts",
		"/api/v1/engines",
		"/api/v1/drivers",
		"/api/v1/conditions",
	} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) apiV1Health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, map[string]string{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339Nano),
	}, http.StatusOK)
}

// metrics exposes the recording/telemetry counters in Prometheus text-exposition
// format so a local Prometheus can scrape hostd health (review recommendation #6).
// Unauthenticated like the health probe — it reveals only aggregate operational
// counters (no telemetry data), so a scraper needs no credentials.
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dropped, dbErrors, recorded := s.recordingStats()
	var b strings.Builder
	metric := func(name, typ, help string, value float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n%s %g\n", name, help, name, typ, name, value)
	}
	metric("rotax_hostd_up", "gauge", "1 if hostd is serving requests.", 1)
	metric("rotax_telemetry_recorded_samples_total", "counter", "Telemetry samples persisted to the run store.", float64(recorded))
	metric("rotax_telemetry_dropped_samples_total", "counter", "Telemetry samples dropped because the record queue was full.", float64(dropped))
	metric("rotax_db_write_errors_total", "counter", "AppendSample failures in the recording worker.", float64(dbErrors))
	if ns := s.lastTelemetryNS.Load(); ns > 0 {
		metric("rotax_telemetry_age_seconds", "gauge", "Seconds since the last telemetry frame was ingested.", time.Since(time.Unix(0, ns)).Seconds())
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = io.WriteString(w, b.String())
}

func (s *Server) apiV1Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Readiness probe: one ActiveRun call tells us both whether the database is
	// reachable/writable and whether a run is recording. ErrNoActiveRun means the
	// store answered (healthy, just idle); any other error means the DB is down.
	var activeRunID *int64
	recording := false
	dbWritable := true
	storeKind := "none"
	if s.runStore != nil {
		if _, ok := s.runStore.(*store.PostgresStore); ok {
			storeKind = "postgres"
		} else {
			storeKind = "memory"
		}
		run, err := s.runStore.ActiveRun(r.Context())
		switch {
		case err == nil:
			recording = true
			activeRunID = &run.ID
		case errors.Is(err, store.ErrNoActiveRun):
			// reachable, not recording
		default:
			dbWritable = false
		}
	}

	// Transport liveness from the age of the last telemetry frame ingested.
	var telemetryAge *float64
	live := false
	if ns := s.lastTelemetryNS.Load(); ns > 0 {
		age := time.Since(time.Unix(0, ns)).Seconds()
		telemetryAge = &age
		live = age < 3.0
	}
	daq := "offline"
	if telemetryAge != nil {
		daq = "stale"
		if live {
			daq = "online"
		}
	}
	mqtt := "n/a"
	if s.transport == "mqtt" {
		if live {
			mqtt = "online"
		} else {
			mqtt = "offline"
		}
	}
	transport := s.transport
	if transport == "" {
		transport = "sil"
	}

	dropped, dbErrors, recorded := s.recordingStats()

	writeJSON(w, struct {
		Hostd           string   `json:"hostd"`
		Transport       string   `json:"transport"`
		Store           string   `json:"store"`
		DBWritable      bool     `json:"db_writable"`
		Recording       bool     `json:"recording"`
		ActiveRunID     *int64   `json:"active_run_id"`
		TelemetryAgeS   *float64 `json:"telemetry_age_s"`
		DroppedSamples  int64    `json:"dropped_samples"`
		DBWriteErrors   int64    `json:"db_write_errors"`
		RecordedSamples int64    `json:"recorded_samples"`
		// Back-compat fields the dashboard still reads:
		MQTT     string `json:"mqtt"`
		DAQ      string `json:"daq"`
		Contract string `json:"contract"`
	}{
		Hostd:           "online",
		Transport:       transport,
		Store:           storeKind,
		DBWritable:      dbWritable,
		Recording:       recording,
		ActiveRunID:     activeRunID,
		TelemetryAgeS:   telemetryAge,
		DroppedSamples:  dropped,
		DBWriteErrors:   dbErrors,
		RecordedSamples: recorded,
		MQTT:            mqtt,
		DAQ:             daq,
		Contract:        "2.2",
	}, http.StatusOK)
}

func (s *Server) apiV1Runs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.runs(w, r)
	case http.MethodPost:
		s.startRun(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Run(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/runs/")
	if path == "compare" {
		s.apiV1RunsCompare(w, r)
		return
	}
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	runID, err := store.RunIDFromString(parts[0])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(parts) == 2 && parts[1] == "samples" {
		s.apiV1RunSamples(w, r, runID)
		return
	}
	if len(parts) == 2 && parts[1] == "recommendations" {
		s.apiV1RunRecommendations(w, r, runID)
		return
	}
	if len(parts) == 2 && parts[1] == "export.csv" {
		s.apiV1RunExportCSV(w, r, runID)
		return
	}
	if len(parts) == 2 && parts[1] == "export.parquet" {
		s.apiV1RunExportParquet(w, r, runID)
		return
	}
	if len(parts) != 1 {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodGet:
		run, err := runStore.GetRun(r.Context(), runID)
		if errors.Is(err, store.ErrRunNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, run, http.StatusOK)
	case http.MethodPut:
		defer func() { _ = r.Body.Close() }()
		var update store.RunUpdate
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&update); err != nil {
			http.Error(w, "invalid run json", http.StatusBadRequest)
			return
		}
		run, err := runStore.UpdateRun(r.Context(), runID, update)
		if errors.Is(err, store.ErrRunNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, run, http.StatusOK)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1RunSamples(w http.ResponseWriter, r *http.Request, runID int64) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	limit := optionalNonNegativeInt(r.URL.Query().Get("downsample"), 0)
	var (
		samples []store.TelemetrySample
		err     error
	)
	switch r.URL.Query().Get("x") {
	case "", "time":
		// Time axis: stride in the store (SQL for Postgres) so a long run is not
		// materialised in full in host memory.
		samples, err = runStore.ListSamplesDownsampled(r.Context(), runID, limit)
	case "rpm":
		// RPM axis needs the full series to sort by rpm before striding; downsample
		// in memory after the sort.
		samples, err = runStore.ListSamples(r.Context(), runID)
		if err == nil {
			sortSamplesByRPM(samples)
			samples = downsampleSamples(samples, limit)
		}
	default:
		http.Error(w, "invalid x axis", http.StatusBadRequest)
		return
	}
	if errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, samples, http.StatusOK)
}

// stampNow marks freshly-computed (non-persisted) recommendations with the
// current time so generated_at reflects when they were produced instead of
// serializing as the zero time.
func stampNow(recs []analytics.Recommendation) []analytics.Recommendation {
	now := time.Now().UTC()
	for i := range recs {
		recs[i].GeneratedAt = now
	}
	return recs
}

func (s *Server) apiV1RunRecommendations(w http.ResponseWriter, r *http.Request, runID int64) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	run, err := runStore.GetRun(r.Context(), runID)
	if errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	samples, err := runStore.ListSamples(r.Context(), runID)
	if errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Read-only: compute and return deterministically. Persisting to the
	// recommendations table is owned by the Python offline layer (ADR-0008); a GET
	// must have no side effects (this route is gated only at Viewer).
	writeJSON(w, struct {
		RunID           int64                      `json:"run_id"`
		Recommendations []analytics.Recommendation `json:"recommendations"`
	}{
		RunID:           runID,
		Recommendations: stampNow(analytics.Recommendations(run, samples)),
	}, http.StatusOK)
}

func (s *Server) apiV1RunsCompare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	ids, err := parseCompareRunIDs(r.URL.Query().Get("ids"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	baselineID := ids[0]
	if raw := strings.TrimSpace(r.URL.Query().Get("baseline_id")); raw != "" {
		baselineID, err = store.RunIDFromString(raw)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !containsRunID(ids, baselineID) {
			http.Error(w, "baseline_id must be included in ids", http.StatusBadRequest)
			return
		}
	}
	binRPM := optionalNonNegativeInt(r.URL.Query().Get("bin_rpm"), 250)
	if binRPM < 50 {
		http.Error(w, "bin_rpm must be at least 50", http.StatusBadRequest)
		return
	}

	response := compareResponse{
		BaselineID: baselineID,
		BinRPM:     binRPM,
		Runs:       make([]compareRun, 0, len(ids)),
	}
	var baseline map[float64]comparePoint
	for _, id := range ids {
		run, err := runStore.GetRun(r.Context(), id)
		if errors.Is(err, store.ErrRunNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		samples, err := runStore.ListSamples(r.Context(), id)
		if errors.Is(err, store.ErrRunNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		points := binSamplesByRPM(samples, binRPM)
		if id == baselineID {
			baseline = comparePointMap(points)
		}
		response.Runs = append(response.Runs, compareRun{Run: run, Points: points})
	}
	if baseline == nil {
		http.Error(w, "baseline run is missing", http.StatusBadRequest)
		return
	}
	for runIdx := range response.Runs {
		applyCompareDeltas(response.Runs[runIdx].Points, baseline)
	}
	writeJSON(w, response, http.StatusOK)
}

func (s *Server) apiV1RunExportCSV(w http.ResponseWriter, r *http.Request, runID int64) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="run-%d-samples.csv"`, runID))
	if err := runStore.WriteSamplesCSV(r.Context(), runID, w); errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) apiV1RunExportParquet(w http.ResponseWriter, r *http.Request, runID int64) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apache.parquet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="run-%d-samples.parquet"`, runID))
	if err := runStore.WriteSamplesParquet(r.Context(), runID, w); errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) apiV1Sessions(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		sessions, err := runStore.ListSessions(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, sessions, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var start store.SessionStart
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&start); err != nil {
			http.Error(w, "invalid session json", http.StatusBadRequest)
			return
		}
		session, err := runStore.CreateSession(r.Context(), start)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "session.create", "session", strconv.FormatInt(session.ID, 10), session)
		writeJSON(w, session, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Session(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	idRaw := strings.TrimPrefix(r.URL.Path, "/api/v1/sessions/")
	if idRaw == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.SplitN(idRaw, "/", 2)
	sessionID, err := store.RunIDFromString(parts[0])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(parts) == 2 {
		if parts[1] == "recommendations" {
			s.apiV1SessionRecommendations(w, r, sessionID)
			return
		}
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodGet:
		session, err := runStore.GetSession(r.Context(), sessionID)
		if errors.Is(err, store.ErrSessionNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, session, http.StatusOK)
	case http.MethodPut:
		defer func() { _ = r.Body.Close() }()
		var update store.SessionUpdate
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&update); err != nil {
			http.Error(w, "invalid session json", http.StatusBadRequest)
			return
		}
		session, err := runStore.UpdateSession(r.Context(), sessionID, update)
		if errors.Is(err, store.ErrSessionNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, session, http.StatusOK)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1SessionRecommendations(w http.ResponseWriter, r *http.Request, sessionID int64) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	session, err := runStore.GetSession(r.Context(), sessionID)
	if errors.Is(err, store.ErrSessionNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var condition store.Condition
	if session.ConditionID > 0 {
		if fetched, err := runStore.GetCondition(r.Context(), session.ConditionID); err == nil {
			condition = fetched
		}
	}
	sessionRuns, err := runStore.ListRunsBySession(r.Context(), sessionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, struct {
		SessionID       int64                      `json:"session_id"`
		Recommendations []analytics.Recommendation `json:"recommendations"`
	}{
		SessionID:       sessionID,
		Recommendations: stampNow(analytics.SessionRecommendations(sessionRuns, condition)),
	}, http.StatusOK)
}

func (s *Server) apiV1Karts(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		karts, err := runStore.ListKarts(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, karts, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var kart store.Kart
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&kart); err != nil {
			http.Error(w, "invalid kart json", http.StatusBadRequest)
			return
		}
		created, err := runStore.CreateKart(r.Context(), kart)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "kart.create", "kart", strconv.FormatInt(created.ID, 10), created)
		writeJSON(w, created, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Kart(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "/api/v1/karts/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		kart, err := runStore.GetKart(r.Context(), id)
		writeReferenceResponse(w, kart, err)
	case http.MethodPut:
		defer func() { _ = r.Body.Close() }()
		var kart store.Kart
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&kart); err != nil {
			http.Error(w, "invalid kart json", http.StatusBadRequest)
			return
		}
		updated, err := runStore.UpdateKart(r.Context(), id, kart)
		if err == nil {
			s.audit(r.Context(), "kart.update", "kart", strconv.FormatInt(updated.ID, 10), updated)
		}
		writeReferenceResponse(w, updated, err)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Engines(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		engines, err := runStore.ListEngines(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, engines, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var engine store.Engine
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&engine); err != nil {
			http.Error(w, "invalid engine json", http.StatusBadRequest)
			return
		}
		created, err := runStore.CreateEngine(r.Context(), engine)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "engine.create", "engine", strconv.FormatInt(created.ID, 10), created)
		writeJSON(w, created, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Engine(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	// Sub-resource: /api/v1/engines/{id}/targets — factory target + engine baseline.
	tail := strings.TrimPrefix(r.URL.Path, "/api/v1/engines/")
	if idStr, sub, found := strings.Cut(tail, "/"); found {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, "invalid engine id", http.StatusBadRequest)
			return
		}
		if sub == "targets" {
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			s.engineTargets(w, r, runStore, id)
			return
		}
		if sub == "health" {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			s.engineHealth(w, r, runStore, id)
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	id, ok := pathID(w, r, "/api/v1/engines/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		engine, err := runStore.GetEngine(r.Context(), id)
		writeReferenceResponse(w, engine, err)
	case http.MethodPut:
		defer func() { _ = r.Body.Close() }()
		var engine store.Engine
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&engine); err != nil {
			http.Error(w, "invalid engine json", http.StatusBadRequest)
			return
		}
		updated, err := runStore.UpdateEngine(r.Context(), id, engine)
		if err == nil {
			s.audit(r.Context(), "engine.update", "engine", strconv.FormatInt(updated.ID, 10), updated)
		}
		writeReferenceResponse(w, updated, err)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// apiV1EngineReferences lists the factory class targets (engine_reference.json)
// for the dashboard dropdown that assigns a reference_id to an engine.
func (s *Server) apiV1EngineReferences(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	type item struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		PowerKW   float64 `json:"power_kw"`
		PowerRPM  float64 `json:"power_rpm"`
		TorqueNm  float64 `json:"torque_nm"`
		TorqueRPM float64 `json:"torque_rpm"`
		RPMLimit  int     `json:"rpm_limit"`
	}
	catalog := analytics.EngineReferenceCatalog()
	out := make([]item, 0, len(catalog))
	for _, e := range catalog {
		out = append(out, item{e.ID, e.Name, e.PowerKW, e.PowerRPM, e.TorqueNm, e.TorqueRPM, e.RPMLimit})
	}
	writeJSON(w, out, http.StatusOK)
}

// engineTargets returns the crank-side reference targets for one engine: the
// factory class curve (engine_reference.json by reference_id) and the engine's
// own recorded baseline (engine_baseline), each as [[n, torque_nm, power_kw]].
// The dashboard overlays the live crank curve (2nd channel) on both.
func (s *Server) engineTargets(w http.ResponseWriter, r *http.Request, runStore store.RunStore, id int64) {
	engine, err := runStore.GetEngine(r.Context(), id)
	if err != nil {
		writeReferenceResponse(w, store.Engine{}, err) // maps ErrReferenceNotFound -> 404
		return
	}
	type targetCurve struct {
		Name    string       `json:"name,omitempty"`
		Version string       `json:"version,omitempty"`
		PeakKW  float64      `json:"peak_kw,omitempty"`
		PeakNm  float64      `json:"peak_nm,omitempty"`
		Curve   [][3]float64 `json:"curve"`
	}
	resp := struct {
		EngineID    int64        `json:"engine_id"`
		EngineClass string       `json:"engine_class,omitempty"`
		ReferenceID string       `json:"reference_id,omitempty"`
		RPMLimit    int          `json:"rpm_limit,omitempty"`
		Reference   *targetCurve `json:"reference,omitempty"`
		Baseline    *targetCurve `json:"baseline,omitempty"`
	}{
		EngineID:    engine.ID,
		EngineClass: engine.EngineClass,
		ReferenceID: engine.ReferenceID,
		RPMLimit:    engine.RPMLimit,
	}
	if ref, ok := analytics.EngineReferenceByID(engine.ReferenceID); ok {
		resp.Reference = &targetCurve{Name: ref.Name, PeakKW: ref.PowerKW, PeakNm: ref.TorqueNm, Curve: ref.CrankCurve()}
		// The "Assign target" flow sets only reference_id, never the engine rpm_limit
		// column, so fall back to the factory reference limit — otherwise the redline
		// and readout stay blank after assigning a class target.
		if resp.RPMLimit == 0 {
			resp.RPMLimit = ref.RPMLimit
		}
	}
	if b, err := runStore.GetActiveEngineBaseline(r.Context(), id); err == nil {
		kw, nm := curvePeaks(b.Curve)
		resp.Baseline = &targetCurve{Version: b.Version, PeakKW: kw, PeakNm: nm, Curve: b.Curve}
	} else if !errors.Is(err, store.ErrReferenceNotFound) {
		// Genuine store/decode failure — surface it instead of silently dropping the
		// baseline (which would look like "no baseline recorded").
		http.Error(w, "engine baseline lookup failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, resp, http.StatusOK)
}

// engineHealth compares a submitted crank curve to the engine's active baseline
// and returns wear metrics. Go owns this live (ADR-0013); the Python
// intelligence.health module is the offline reference physics Go mirrors.
func (s *Server) engineHealth(w http.ResponseWriter, r *http.Request, runStore store.RunStore, id int64) {
	defer func() { _ = r.Body.Close() }()
	var body struct {
		Curve [][3]float64 `json:"curve"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil || len(body.Curve) < 2 {
		http.Error(w, "invalid or too-short crank curve", http.StatusBadRequest)
		return
	}
	baseline, err := runStore.GetActiveEngineBaseline(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrReferenceNotFound) {
			writeJSON(w, map[string]any{"status": "no_baseline", "message": "record an engine baseline first"}, http.StatusOK)
			return
		}
		// Real store/decode failure must not masquerade as a benign missing baseline.
		http.Error(w, "engine baseline lookup failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, analytics.EngineHealth(body.Curve, baseline.Curve), http.StatusOK)
}

// curvePeaks returns the max power_kw and max torque_nm over a [[n, M, P]] curve.
func curvePeaks(curve [][3]float64) (peakKW, peakNm float64) {
	for _, p := range curve {
		if p[1] > peakNm {
			peakNm = p[1]
		}
		if p[2] > peakKW {
			peakKW = p[2]
		}
	}
	return peakKW, peakNm
}

func (s *Server) apiV1Drivers(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		drivers, err := runStore.ListDrivers(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, drivers, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var driver store.Driver
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&driver); err != nil {
			http.Error(w, "invalid driver json", http.StatusBadRequest)
			return
		}
		created, err := runStore.CreateDriver(r.Context(), driver)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "driver.create", "driver", strconv.FormatInt(created.ID, 10), created)
		writeJSON(w, created, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Driver(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "/api/v1/drivers/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		driver, err := runStore.GetDriver(r.Context(), id)
		writeReferenceResponse(w, driver, err)
	case http.MethodPut:
		defer func() { _ = r.Body.Close() }()
		var driver store.Driver
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&driver); err != nil {
			http.Error(w, "invalid driver json", http.StatusBadRequest)
			return
		}
		updated, err := runStore.UpdateDriver(r.Context(), id, driver)
		if err == nil {
			s.audit(r.Context(), "driver.update", "driver", strconv.FormatInt(updated.ID, 10), updated)
		}
		writeReferenceResponse(w, updated, err)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Conditions(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		conditions, err := runStore.ListConditions(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, conditions, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var condition store.Condition
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&condition); err != nil {
			http.Error(w, "invalid condition json", http.StatusBadRequest)
			return
		}
		created, err := runStore.CreateCondition(r.Context(), condition)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "condition.create", "condition", strconv.FormatInt(created.ID, 10), created)
		writeJSON(w, created, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Condition(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "/api/v1/conditions/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		condition, err := runStore.GetCondition(r.Context(), id)
		writeReferenceResponse(w, condition, err)
	case http.MethodPut:
		defer func() { _ = r.Body.Close() }()
		var condition store.Condition
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&condition); err != nil {
			http.Error(w, "invalid condition json", http.StatusBadRequest)
			return
		}
		updated, err := runStore.UpdateCondition(r.Context(), id, condition)
		if err == nil {
			s.audit(r.Context(), "condition.update", "condition", strconv.FormatInt(updated.ID, 10), updated)
		}
		writeReferenceResponse(w, updated, err)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Devices(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		devices, err := runStore.ListDevices(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if len(devices) == 0 {
			devices = defaultDeviceStatuses()
		}
		writeJSON(w, devices, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var device store.DeviceStatus
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&device); err != nil {
			http.Error(w, "invalid device json", http.StatusBadRequest)
			return
		}
		updated, err := runStore.UpsertDevice(r.Context(), device)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "device.upsert", "device", updated.ID, updated)
		if strings.EqualFold(updated.Status, "offline") {
			s.audit(r.Context(), "device.offline", "device", updated.ID, updated)
		}
		writeJSON(w, updated, http.StatusOK)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Calibrations(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		calibrations, err := runStore.ListCalibrations(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, calibrations, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		var calibration store.Calibration
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&calibration); err != nil {
			http.Error(w, "invalid calibration json", http.StatusBadRequest)
			return
		}
		created, err := runStore.CreateCalibration(r.Context(), calibration)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.audit(r.Context(), "calibration.create", "calibration", strconv.FormatInt(created.ID, 10), created)
		writeJSON(w, created, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1AuditLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	events, err := runStore.ListAuditEvents(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, events, http.StatusOK)
}

func (s *Server) apiV1ImportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	runID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("run_id")); raw != "" {
		parsed, err := store.RunIDFromString(raw)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		runID = parsed
	}
	defer func() { _ = r.Body.Close() }()

	// Bound the request body BEFORE multipart parsing so FormFile cannot buffer an
	// unbounded upload into memory.
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	reader := io.Reader(r.Body)
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing multipart file field", http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()
		reader = file
	}
	var (
		samples []store.TelemetrySample
		err     error
	)
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format"))) {
	case "aim", "mychron", "racestudio":
		samples, err = ingestion.ParseAiMCSV(reader, runID, time.Now().UTC())
	default:
		samples, err = ingestion.ParseTelemetryCSV(reader, runID, time.Now().UTC())
	}
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "upload exceeds size limit", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	importRunID, err := runStore.AppendSamples(r.Context(), samples)
	if errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	} else if errors.Is(err, store.ErrNoActiveRun) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	response := struct {
		Status  string `json:"status"`
		RunID   int64  `json:"run_id,omitempty"`
		Samples int    `json:"samples"`
	}{
		Status:  "ok",
		RunID:   importRunID,
		Samples: len(samples),
	}
	s.audit(r.Context(), "import.csv", "run", strconv.FormatInt(response.RunID, 10), response)
	writeJSON(w, response, http.StatusCreated)
}

func (s *Server) apiV1Attachments(w http.ResponseWriter, r *http.Request) {
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		entityType := strings.TrimSpace(r.URL.Query().Get("entity_type"))
		entityID := strings.TrimSpace(r.URL.Query().Get("entity_id"))
		attachments, err := runStore.ListAttachments(r.Context(), entityType, entityID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, attachments, http.StatusOK)
	case http.MethodPost:
		defer func() { _ = r.Body.Close() }()
		maxAttach := s.maxAttachmentBytes
		r.Body = http.MaxBytesReader(w, r.Body, maxAttach)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			http.Error(w, "invalid or oversized multipart attachment upload", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing multipart file field", http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(io.LimitReader(file, maxAttach+1))
		if err != nil {
			http.Error(w, "cannot read attachment", http.StatusBadRequest)
			return
		}
		if int64(len(data)) > maxAttach {
			http.Error(w, fmt.Sprintf("attachment exceeds %d MiB limit", maxAttach>>20), http.StatusRequestEntityTooLarge)
			return
		}
		contentType := header.Header.Get("Content-Type")
		if contentType == "" {
			contentType = http.DetectContentType(data)
		}
		attachment, err := runStore.CreateAttachment(r.Context(), store.Attachment{
			EntityType:  r.FormValue("entity_type"),
			EntityID:    r.FormValue("entity_id"),
			Filename:    filepath.Base(header.Filename),
			ContentType: contentType,
			Data:        data,
			Actor:       actorFromContext(r.Context()),
			Notes:       r.FormValue("notes"),
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.audit(r.Context(), "attachment.upload", attachment.EntityType, attachment.EntityID, map[string]any{
			"id":           attachment.ID,
			"filename":     attachment.Filename,
			"content_type": attachment.ContentType,
			"size_bytes":   attachment.SizeBytes,
			"notes":        attachment.Notes,
		})
		attachment.Data = nil
		writeJSON(w, attachment, http.StatusCreated)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiV1Attachment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "/api/v1/attachments/")
	if !ok {
		return
	}
	attachment, err := runStore.GetAttachment(r.Context(), id)
	if errors.Is(err, store.ErrReferenceNotFound) {
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", attachment.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(attachment.SizeBytes, 10))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, attachment.Filename))
	_, _ = w.Write(attachment.Data)
}

func (s *Server) telemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer func() { _ = r.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "cannot read body", http.StatusBadRequest)
		return
	}
	telemetry, message, err := telemetryMessage(body, time.Now().UTC())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.lastTelemetryNS.Store(time.Now().UnixNano())
	s.notifyTelemetry(telemetry)
	s.recordTelemetry(r.Context(), telemetry)
	s.hub.broadcast(message)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer func() { _ = r.Body.Close() }()

	var payload struct {
		Mode     string `json:"mode"`
		SP       int    `json:"sp"`
		Throttle int    `json:"throttle"`
		Brake    int    `json:"brake"`
		Run      bool   `json:"run"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&payload); err != nil {
		http.Error(w, "invalid setpoint json", http.StatusBadRequest)
		return
	}

	cmd, err := commandFromSetpointPayload(payload.Mode, payload.SP, payload.Throttle, payload.Brake, payload.Run)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := protocol.EncodeCommand(cmd); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.commandSink != nil {
		if err := s.commandSink(r.Context(), cmd); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	s.audit(r.Context(), "command.setpoint", "command", "setpoint", cmd)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	raw := r.URL.Query()
	query, err := runQueryFromRequest(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Explicit ?limit=0 means "just the count, no rows" (preserving the prior
	// paginate behavior). Total is limit-independent in the store, so fetch a
	// single row cheaply and drop it rather than loading everything.
	emptyPage := raw.Get("limit") == "0"
	if emptyPage {
		query.Limit = 1
	}
	runs, total, err := runStore.ListRuns(r.Context(), query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if emptyPage {
		runs = []store.Run{}
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	writeJSON(w, runs, http.StatusOK)
}

// maxRunPageLimit caps how many runs one request may return, so an unbounded
// or hostile ?limit can't load the whole table into memory. A request without
// ?limit gets this default page size (not "all"), and X-Total-Count still
// reports the full match count for the client to page through.
const maxRunPageLimit = 500

func runQueryFromRequest(query url.Values) (store.RunQuery, error) {
	sessionID, err := optionalInt64(query.Get("session_id"))
	if err != nil {
		return store.RunQuery{}, err
	}
	from, err := optionalTime(query.Get("from"))
	if err != nil {
		return store.RunQuery{}, err
	}
	to, err := optionalTime(query.Get("to"))
	if err != nil {
		return store.RunQuery{}, err
	}
	limit := optionalNonNegativeInt(query.Get("limit"), maxRunPageLimit)
	if limit == 0 || limit > maxRunPageLimit {
		limit = maxRunPageLimit
	}
	return store.RunQuery{
		SessionID: sessionID,
		Mode:      strings.TrimSpace(query.Get("mode")),
		Tag:       store.NormalizeTag(query.Get("tag")),
		From:      from,
		To:        to,
		Limit:     limit,
		Offset:    optionalNonNegativeInt(query.Get("offset"), 0),
	}, nil
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	defer func() { _ = r.Body.Close() }()

	var start store.RunStart
	if r.Body != http.NoBody {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&start); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "invalid run json", http.StatusBadRequest)
			return
		}
	}
	run, err := runStore.StartRun(r.Context(), start)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r.Context(), "run.start", "run", strconv.FormatInt(run.ID, 10), run)
	writeJSON(w, run, http.StatusCreated)
}

func (s *Server) stopRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	run, err := runStore.StopActiveRun(r.Context())
	if errors.Is(err, store.ErrNoActiveRun) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r.Context(), "run.stop", "run", strconv.FormatInt(run.ID, 10), run)
	writeJSON(w, run, http.StatusOK)
}

func (s *Server) activeRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	run, err := runStore.ActiveRun(r.Context())
	if errors.Is(err, store.ErrNoActiveRun) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, run, http.StatusOK)
}

func (s *Server) runAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	runStore, ok := s.requireRunStore(w)
	if !ok {
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/runs/"), "/")
	if len(parts) != 2 || parts[1] != "samples.csv" {
		http.NotFound(w, r)
		return
	}
	runID, err := store.RunIDFromString(parts[0])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="run-%d-samples.csv"`, runID))
	if err := runStore.WriteSamplesCSV(r.Context(), runID, w); errors.Is(err, store.ErrRunNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) websocket(w http.ResponseWriter, r *http.Request) {
	if !isWebSocketUpgrade(r) {
		http.Error(w, "websocket upgrade required", http.StatusBadRequest)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing websocket key", http.StatusBadRequest)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket unsupported", http.StatusInternalServerError)
		return
	}
	conn, rw, err := hijacker.Hijack()
	if err != nil {
		http.Error(w, "websocket hijack failed", http.StatusInternalServerError)
		return
	}

	_, err = fmt.Fprintf(
		rw,
		"HTTP/1.1 101 Switching Protocols\r\n"+
			"Upgrade: websocket\r\n"+
			"Connection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: %s\r\n\r\n",
		websocketAccept(key),
	)
	if err != nil {
		_ = conn.Close()
		return
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return
	}

	s.hub.add(conn).writeLoop()
}

func telemetryMessage(body []byte, receivedAt time.Time) (protocol.Telemetry, []byte, error) {
	raw := strings.TrimSpace(string(body))
	if raw == "" {
		return protocol.Telemetry{}, nil, errors.New("empty telemetry")
	}
	if strings.HasPrefix(raw, "{") {
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			return protocol.Telemetry{}, nil, errors.New("invalid telemetry json")
		}
		telemetry := protocol.Telemetry{
			RPM:         floatFromJSON(payload["rpm"]),
			TorqueNm:    floatFromJSON(payload["torque_Nm"]),
			PowerW:      floatFromJSON(payload["power_W"]),
			TempC:       floatFromJSON(payload["temp_C"]),
			ThrottleAct: int(floatFromJSON(payload["throttle_act"])),
			Mode:        modeFromJSON(payload["mode"]),
		}
		if _, ok := payload["torque_engine_Nm"]; ok {
			telemetry.EngineTorqueNm = floatFromJSON(payload["torque_engine_Nm"])
			telemetry.HasEngine = true
		}
		if _, ok := payload["rpm_engine"]; ok {
			telemetry.EngineRPM = floatFromJSON(payload["rpm_engine"])
			telemetry.HasEngine = true
		}
		// Same contract-range validation as the line-protocol path — the JSON
		// branch previously pulled bare numbers with no bounds, so garbage/missing
		// fields sailed through into storage and analytics.
		if err := telemetry.Validate(); err != nil {
			return protocol.Telemetry{}, nil, err
		}
		payload["type"] = "telemetry"
		payload["received_at"] = receivedAt.Format(time.RFC3339Nano)
		message, err := json.Marshal(payload)
		return telemetry, message, err
	}

	telemetry, err := protocol.DecodeTelemetry(raw)
	if err != nil {
		return protocol.Telemetry{}, nil, err
	}
	message, err := json.Marshal(struct {
		Type           string   `json:"type"`
		RPM            float64  `json:"rpm"`
		TorqueNm       float64  `json:"torque_Nm"`
		PowerW         float64  `json:"power_W"`
		TempC          float64  `json:"temp_C"`
		ThrottleAct    int      `json:"throttle_act"`
		Mode           string   `json:"mode"`
		EngineTorqueNm *float64 `json:"torque_engine_Nm,omitempty"` // contract 2.2
		EngineRPM      *float64 `json:"rpm_engine,omitempty"`
		Seq            uint64   `json:"seq,omitempty"`
		ReceivedAt     string   `json:"received_at"`
	}{
		Type:           "telemetry",
		RPM:            telemetry.RPM,
		TorqueNm:       telemetry.TorqueNm,
		PowerW:         telemetry.PowerW,
		TempC:          telemetry.TempC,
		ThrottleAct:    telemetry.ThrottleAct,
		Mode:           modeName(telemetry.Mode),
		EngineTorqueNm: optionalFloat(telemetry.HasEngine, telemetry.EngineTorqueNm),
		EngineRPM:      optionalFloat(telemetry.HasEngine, telemetry.EngineRPM),
		Seq:            telemetry.Seq,
		ReceivedAt:     receivedAt.Format(time.RFC3339Nano),
	})
	return telemetry, message, err
}

// optionalFloat returns a pointer to v when present, else nil — so the 2.2
// engine-channel JSON fields are omitted (not zero) when no sensor is fitted.
func optionalFloat(present bool, v float64) *float64 {
	if !present {
		return nil
	}
	return &v
}

func sampleFromTelemetry(telemetry protocol.Telemetry) store.TelemetrySample {
	return store.TelemetrySample{
		TS:             time.Now().UTC(),
		RPM:            telemetry.RPM,
		TorqueNm:       telemetry.TorqueNm,
		PowerW:         telemetry.PowerW,
		TempC:          telemetry.TempC,
		Brake:          0,
		ThrottleAct:    float64(telemetry.ThrottleAct),
		Mode:           modeName(telemetry.Mode),
		EngineTorqueNm: telemetry.EngineTorqueNm,
		EngineRPM:      telemetry.EngineRPM,
	}
}

func (s *Server) recordTelemetry(ctx context.Context, telemetry protocol.Telemetry) {
	if s.runStore == nil {
		return
	}
	if _, err := s.runStore.AppendSample(ctx, sampleFromTelemetry(telemetry)); err != nil && !errors.Is(err, store.ErrNoActiveRun) {
		// Recording must not interrupt realtime telemetry.
		return
	}
}

// recordTelemetryAsync persists a sample off the realtime path: it enqueues to a
// bounded worker so a slow database can never stall live telemetry from the
// transport. Under backpressure the sample is dropped rather than blocking.
func (s *Server) recordTelemetryAsync(telemetry protocol.Telemetry) {
	if s.runStore == nil {
		return
	}
	sample := sampleFromTelemetry(telemetry)
	if sample.RunID == 0 {
		run, err := s.runStore.ActiveRun(context.Background())
		if err != nil {
			return
		}
		sample.RunID = run.ID
	}
	if s.recordCh == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = s.runStore.AppendSample(ctx, sample)
		cancel()
		return
	}
	select {
	case s.recordCh <- sample:
	default:
		// Drop under DB backpressure; realtime telemetry must not stall — but the
		// loss is counted and surfaced, not silent.
		s.droppedSamples.Add(1)
	}
}

func (s *Server) recordWorker() {
	for sample := range s.recordCh {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		// A write failure must never interrupt realtime telemetry, but it is
		// counted (ErrNoActiveRun is expected — no run recording — not an error).
		if _, err := s.runStore.AppendSample(ctx, sample); err != nil {
			if !errors.Is(err, store.ErrNoActiveRun) {
				s.dbWriteErrors.Add(1)
			}
		} else {
			s.recordedSamples.Add(1)
		}
		cancel()
	}
}

// recordingStats reports the recording observability counters for /status and logs.
func (s *Server) recordingStats() (dropped, dbErrors, recorded int64) {
	return s.droppedSamples.Load(), s.dbWriteErrors.Load(), s.recordedSamples.Load()
}

// monitorRecording logs a warning whenever samples are dropped or DB writes fail,
// so operators see data loss even without polling /status. Rate-limited to once
// per interval; only logs when a counter advanced.
func (s *Server) monitorRecording(interval time.Duration) {
	var lastDrop, lastErr int64
	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		drop, dbErr, _ := s.recordingStats()
		if drop > lastDrop || dbErr > lastErr {
			log.Printf("hostd: WARNING telemetry recording loss — dropped=%d (+%d) db_errors=%d (+%d); a slow/unhealthy database is losing samples",
				drop, drop-lastDrop, dbErr, dbErr-lastErr)
			lastDrop, lastErr = drop, dbErr
		}
	}
}

func (s *Server) requireRunStore(w http.ResponseWriter) (store.RunStore, bool) {
	if s.runStore == nil {
		http.Error(w, "run store is not configured", http.StatusServiceUnavailable)
		return nil, false
	}
	return s.runStore, true
}

func (s *Server) audit(ctx context.Context, action, entityType, entityID string, payload any) {
	if s.runStore == nil {
		return
	}
	event := store.AuditEvent{
		Actor:      actorFromContext(ctx),
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Payload:    auditPayload(payload),
	}
	_, _ = s.runStore.AppendAuditEvent(ctx, event)
}

func actorFromContext(ctx context.Context) string {
	if value, ok := ctx.Value(authActorKey).(string); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return "hostd"
}

func auditPayload(payload any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return map[string]any{"value": fmt.Sprint(payload)}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{"value": string(raw)}
	}
	return out
}

func writeJSON(w http.ResponseWriter, payload any, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func pathID(w http.ResponseWriter, r *http.Request, prefix string) (int64, bool) {
	idRaw := strings.TrimPrefix(r.URL.Path, prefix)
	if strings.Contains(idRaw, "/") || idRaw == "" {
		http.NotFound(w, r)
		return 0, false
	}
	id, err := store.RunIDFromString(idRaw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func writeReferenceResponse(w http.ResponseWriter, payload any, err error) {
	if errors.Is(err, store.ErrReferenceNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, payload, http.StatusOK)
}

func optionalInt64(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("invalid integer %q", raw)
	}
	return value, nil
}

func optionalNonNegativeInt(raw string, fallback int) int {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func optionalTime(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Time{}, nil
	}
	value, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timestamp %q", raw)
	}
	return value, nil
}

func sortSamplesByRPM(samples []store.TelemetrySample) {
	sort.SliceStable(samples, func(i, j int) bool {
		if samples[i].RPM == samples[j].RPM {
			return samples[i].TS.Before(samples[j].TS)
		}
		return samples[i].RPM < samples[j].RPM
	})
}

func downsampleSamples(samples []store.TelemetrySample, limit int) []store.TelemetrySample {
	if limit <= 0 || len(samples) <= limit {
		return samples
	}
	if limit == 1 {
		return samples[:1]
	}
	out := make([]store.TelemetrySample, 0, limit)
	last := len(samples) - 1
	for i := 0; i < limit; i++ {
		idx := int(float64(i*last) / float64(limit-1))
		out = append(out, samples[idx])
	}
	return out
}

func defaultDeviceStatuses() []store.DeviceStatus {
	now := time.Now().UTC()
	return []store.DeviceStatus{
		{
			ID:        "hostd",
			Kind:      "host",
			Status:    "online",
			Contract:  "2.2",
			LastSeen:  &now,
			UpdatedAt: now,
		},
		{
			ID:        "mqtt",
			Kind:      "mqtt",
			Status:    "unknown",
			Contract:  "2.2",
			UpdatedAt: now,
		},
		{
			ID:        "pico-main",
			Kind:      "pico",
			Status:    "unknown",
			Contract:  "2.2",
			UpdatedAt: now,
		},
		{
			ID:        "nano-hil",
			Kind:      "nano",
			Status:    "unknown",
			Contract:  "2.2",
			UpdatedAt: now,
		},
	}
}

type compareResponse struct {
	BaselineID int64        `json:"baseline_id"`
	BinRPM     int          `json:"bin_rpm"`
	Runs       []compareRun `json:"runs"`
}

type compareRun struct {
	Run    store.Run      `json:"run"`
	Points []comparePoint `json:"points"`
}

type comparePoint struct {
	RPM           float64 `json:"rpm"`
	TorqueNm      float64 `json:"torque_Nm"`
	PowerW        float64 `json:"power_W"`
	TempC         float64 `json:"temp_C"`
	Samples       int     `json:"samples"`
	DeltaTorqueNm float64 `json:"delta_torque_Nm"`
	DeltaPowerW   float64 `json:"delta_power_W"`
}

type compareBucket struct {
	rpmSum    float64
	torqueSum float64
	powerSum  float64
	tempSum   float64
	count     int
}

func parseCompareRunIDs(raw string) ([]int64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("ids query is required")
	}
	parts := strings.Split(raw, ",")
	if len(parts) < 2 || len(parts) > 6 {
		return nil, errors.New("compare requires 2-6 run ids")
	}
	ids := make([]int64, 0, len(parts))
	seen := make(map[int64]struct{}, len(parts))
	for _, part := range parts {
		id, err := store.RunIDFromString(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		if _, exists := seen[id]; exists {
			return nil, errors.New("ids must be unique")
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

func containsRunID(ids []int64, id int64) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

func binSamplesByRPM(samples []store.TelemetrySample, binRPM int) []comparePoint {
	if len(samples) == 0 {
		return []comparePoint{}
	}
	buckets := make(map[int]compareBucket)
	for _, sample := range samples {
		if sample.RPM <= 0 {
			continue
		}
		key := int(sample.RPM/float64(binRPM)) * binRPM
		bucket := buckets[key]
		bucket.rpmSum += sample.RPM
		bucket.torqueSum += sample.TorqueNm
		bucket.powerSum += sample.PowerW
		bucket.tempSum += sample.TempC
		bucket.count++
		buckets[key] = bucket
	}
	keys := make([]int, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	points := make([]comparePoint, 0, len(keys))
	for _, key := range keys {
		bucket := buckets[key]
		if bucket.count == 0 {
			continue
		}
		count := float64(bucket.count)
		points = append(points, comparePoint{
			RPM:      bucket.rpmSum / count,
			TorqueNm: bucket.torqueSum / count,
			PowerW:   bucket.powerSum / count,
			TempC:    bucket.tempSum / count,
			Samples:  bucket.count,
		})
	}
	return points
}

func comparePointMap(points []comparePoint) map[float64]comparePoint {
	out := make(map[float64]comparePoint, len(points))
	for _, point := range points {
		out[point.RPM] = point
	}
	return out
}

func applyCompareDeltas(points []comparePoint, baseline map[float64]comparePoint) {
	for i := range points {
		base, ok := baseline[points[i].RPM]
		if !ok {
			base = nearestComparePoint(points[i].RPM, baseline)
		}
		points[i].DeltaTorqueNm = points[i].TorqueNm - base.TorqueNm
		points[i].DeltaPowerW = points[i].PowerW - base.PowerW
	}
}

func nearestComparePoint(rpm float64, points map[float64]comparePoint) comparePoint {
	var nearest comparePoint
	bestDistance := -1.0
	for candidateRPM, point := range points {
		distance := candidateRPM - rpm
		if distance < 0 {
			distance = -distance
		}
		if bestDistance < 0 || distance < bestDistance {
			bestDistance = distance
			nearest = point
		}
	}
	return nearest
}

func floatFromJSON(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case string:
		parsed, _ := strconv.ParseFloat(v, 64)
		if math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0
		}
		return parsed
	default:
		return 0
	}
}

// maxSafeRPM caps a commanded RPM-hold target below the 16000 protocol/firmware
// hard limit so a dashboard setpoint cannot drive the stand to the redline.
const maxSafeRPM = 14000

func commandFromSetpointPayload(modeRaw string, sp, throttle, brake int, run bool) (protocol.Command, error) {
	mode, ok := commandModeFromString(modeRaw)
	if !ok {
		return protocol.Command{}, fmt.Errorf("unsupported mode %q", modeRaw)
	}
	if strings.TrimSpace(modeRaw) == "" {
		mode = protocol.ModeThrottleDirect
	}
	if sp == 0 && mode == protocol.ModeThrottleDirect {
		sp = throttle
	}
	if mode == protocol.ModeRPMHold && sp > maxSafeRPM {
		sp = maxSafeRPM
	}
	runState := protocol.RunStop
	if run {
		runState = protocol.RunIgnition
	}
	cmd := protocol.Command{Mode: mode, SP: sp, Brake: brake, Run: runState}
	if _, err := protocol.EncodeCommand(cmd); err != nil {
		return protocol.Command{}, err
	}
	return cmd, nil
}

func commandModeFromString(raw string) (protocol.Mode, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "off", "stop":
		return protocol.ModeOff, true
	case "rpm_hold", "rpm-hold", "hold", "hold_rpm":
		return protocol.ModeRPMHold, true
	case "throttle_direct", "throttle-direct", "manual", "direct":
		return protocol.ModeThrottleDirect, true
	default:
		if raw == "1" {
			return protocol.ModeRPMHold, true
		}
		if raw == "2" {
			return protocol.ModeThrottleDirect, true
		}
		return protocol.ModeOff, false
	}
}

func modeFromString(raw string) protocol.Mode {
	mode, ok := commandModeFromString(raw)
	if !ok {
		return protocol.ModeOff
	}
	return mode
}

func modeFromJSON(value any) protocol.Mode {
	switch v := value.(type) {
	case float64:
		return protocol.Mode(v)
	case string:
		return modeFromString(v)
	default:
		return protocol.ModeOff
	}
}

func modeName(mode protocol.Mode) string {
	switch mode {
	case protocol.ModeRPMHold:
		return "RPM_HOLD"
	case protocol.ModeThrottleDirect:
		return "THROTTLE_DIRECT"
	default:
		return "OFF"
	}
}

func DashboardDir() string {
	for _, candidate := range []string{
		os.Getenv("DASHBOARD_DIR"),
		"../dashboard",
		"dashboard",
		filepath.Join("..", "..", "dashboard"),
	} {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

func websocketAccept(key string) string {
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

type hub struct {
	mu      sync.Mutex
	clients map[*client]struct{}
	last    []byte
}

func newHub() *hub {
	return &hub{clients: make(map[*client]struct{})}
}

func (h *hub) add(conn net.Conn) *client {
	c := &client{conn: conn, send: make(chan []byte, 16), hub: h, done: make(chan struct{})}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	last := append([]byte(nil), h.last...)
	h.mu.Unlock()
	if len(last) > 0 {
		c.send <- last
	}
	return c
}

func (h *hub) remove(c *client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	c.close()
}

// close tears down the connection exactly once and signals both pumps to stop.
func (c *client) close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.conn.Close()
	})
}

func (h *hub) broadcast(message []byte) {
	h.mu.Lock()
	h.last = append(h.last[:0], message...)
	for c := range h.clients {
		select {
		case c.send <- message:
		default:
			go h.remove(c)
		}
	}
	h.mu.Unlock()
}

type client struct {
	conn net.Conn
	send chan []byte
	hub  *hub
	done chan struct{}
	once sync.Once
}

const (
	wsPingInterval = 30 * time.Second
	wsReadTimeout  = 90 * time.Second
	wsWriteTimeout = 5 * time.Second
)

func (c *client) writeLoop() {
	defer c.hub.remove(c)
	go c.readPump()
	ping := time.NewTicker(wsPingInterval)
	defer ping.Stop()
	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				return
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := writeTextFrame(c.conn, message); err != nil {
				return
			}
		case <-ping.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := writePingFrame(c.conn); err != nil {
				return
			}
		case <-c.done:
			return
		}
	}
}

// readPump drains client->server frames so a silently-dropped peer is detected.
// The browser's automatic pong to our ping resets the read deadline; any read
// error (peer close, or idle past wsReadTimeout with no pong) tears the client
// down and unblocks writeLoop via done.
func (c *client) readPump() {
	defer c.hub.remove(c)
	buf := make([]byte, 512)
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
		if _, err := c.conn.Read(buf); err != nil {
			return
		}
	}
}

func writePingFrame(w io.Writer) error {
	_, err := w.Write([]byte{0x89, 0x00})
	return err
}

func writeTextFrame(w io.Writer, payload []byte) error {
	header := []byte{0x81}
	switch {
	case len(payload) < 126:
		header = append(header, byte(len(payload)))
	case len(payload) <= 65535:
		header = append(header, 126, byte(len(payload)>>8), byte(len(payload)))
	default:
		return errors.New("websocket payload too large")
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

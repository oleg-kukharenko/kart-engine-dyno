// SPDX-License-Identifier: Apache-2.0

// Package store keeps dyno runs and telemetry samples.
package store

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/parquet-go/parquet-go"
)

var (
	ErrNoActiveRun       = errors.New("no active run")
	ErrRunNotFound       = errors.New("run not found")
	ErrSessionNotFound   = errors.New("session not found")
	ErrReferenceNotFound = errors.New("reference not found")
)

type SessionStart struct {
	Title       string `json:"title"`
	KartID      int64  `json:"kart_id,omitempty"`
	EngineID    int64  `json:"engine_id,omitempty"`
	DriverID    int64  `json:"driver_id,omitempty"`
	ConditionID int64  `json:"condition_id,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

type SessionUpdate struct {
	Title       string `json:"title"`
	KartID      int64  `json:"kart_id,omitempty"`
	EngineID    int64  `json:"engine_id,omitempty"`
	DriverID    int64  `json:"driver_id,omitempty"`
	ConditionID int64  `json:"condition_id,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

type Session struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	KartID      int64     `json:"kart_id,omitempty"`
	EngineID    int64     `json:"engine_id,omitempty"`
	DriverID    int64     `json:"driver_id,omitempty"`
	ConditionID int64     `json:"condition_id,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	StartedAt   time.Time `json:"started_at"`
	Runs        int       `json:"runs"`
}

type Kart struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Chassis   string    `json:"chassis,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Engine struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Model       string    `json:"model,omitempty"`
	SerialNo    string    `json:"serial_no,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	EngineClass string    `json:"engine_class,omitempty"` // Rotax | KZ | OK (engine-dyno)
	ReferenceID string    `json:"reference_id,omitempty"` // id in engine_reference.json (class target)
	RPMLimit    int       `json:"rpm_limit,omitempty"`
}

// EngineBaseline is a recorded "health passport" crank curve for one engine
// (engine-dyno pivot): [[n, torque_nm, power_kw], ...].
type EngineBaseline struct {
	ID        int64        `json:"id"`
	EngineID  int64        `json:"engine_id"`
	Version   string       `json:"version"`
	HoursAt   float64      `json:"hours_at,omitempty"`
	Curve     [][3]float64 `json:"curve"`
	Active    bool         `json:"active"`
	Notes     string       `json:"notes,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
}

type Driver struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Condition struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	AirTempC    float64   `json:"air_temp_C,omitempty"`
	HumidityPct float64   `json:"humidity_pct,omitempty"`
	PressureHPA float64   `json:"pressure_hPa,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type DeviceStatus struct {
	ID        string         `json:"id"`
	StandID   int64          `json:"stand_id,omitempty"`
	Kind      string         `json:"kind"`
	Status    string         `json:"status"`
	Firmware  string         `json:"firmware,omitempty"`
	Contract  string         `json:"contract,omitempty"`
	LastSeen  *time.Time     `json:"last_seen,omitempty"`
	LatencyMS int            `json:"latency_ms,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type Calibration struct {
	ID        int64          `json:"id"`
	StandID   int64          `json:"stand_id,omitempty"`
	Kind      string         `json:"kind"`
	Version   string         `json:"version"`
	Active    bool           `json:"active"`
	Params    map[string]any `json:"params"`
	Notes     string         `json:"notes,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

type AuditEvent struct {
	ID         int64          `json:"id"`
	TS         time.Time      `json:"ts"`
	Actor      string         `json:"actor,omitempty"`
	Action     string         `json:"action"`
	EntityType string         `json:"entity_type"`
	EntityID   string         `json:"entity_id,omitempty"`
	Payload    map[string]any `json:"payload,omitempty"`
}

type Recommendation struct {
	ID           int64          `json:"id,omitempty"`
	RunID        int64          `json:"run_id,omitempty"`
	Code         string         `json:"code"`
	Severity     string         `json:"severity"`
	Title        string         `json:"title"`
	Explanation  string         `json:"explanation"`
	Rank         int            `json:"rank"`
	RulesVersion string         `json:"rules_version"`
	Payload      map[string]any `json:"payload,omitempty"`
	GeneratedAt  time.Time      `json:"generated_at,omitempty"`
}

type Attachment struct {
	ID          int64     `json:"id"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	Data        []byte    `json:"-"`
	UploadedAt  time.Time `json:"uploaded_at"`
	Actor       string    `json:"actor,omitempty"`
	Notes       string    `json:"notes,omitempty"`
}

type RunStart struct {
	SessionID int64    `json:"session_id,omitempty"`
	Mode      string   `json:"mode"`
	Notes     string   `json:"notes"`
	Tags      []string `json:"tags,omitempty"`
	StartNow  bool     `json:"start_now,omitempty"`
}

type RunUpdate struct {
	SessionID int64    `json:"session_id,omitempty"`
	Mode      string   `json:"mode"`
	Notes     string   `json:"notes"`
	Tags      []string `json:"tags,omitempty"`
}

type Run struct {
	ID           int64         `json:"id"`
	SessionID    int64         `json:"session_id,omitempty"`
	Mode         string        `json:"mode"`
	Notes        string        `json:"notes,omitempty"`
	Tags         []string      `json:"tags,omitempty"`
	Calibrations []Calibration `json:"calibrations,omitempty"`
	Summary      RunSummary    `json:"summary"`
	StartedAt    time.Time     `json:"started_at"`
	EndedAt      *time.Time    `json:"ended_at,omitempty"`
	Samples      int           `json:"samples"`
}

// RunQuery filters and paginates a run listing. All filters are optional
// (zero value = not applied). Limit <= 0 means no limit; Offset skips the
// first N matches. Ordering is always newest-first.
type RunQuery struct {
	SessionID int64
	Mode      string
	Tag       string
	From      time.Time
	To        time.Time
	Limit     int
	Offset    int
}

type RunSummary struct {
	MaxPowerW     float64 `json:"max_power_W"`
	MaxTorqueNm   float64 `json:"max_torque_Nm"`
	RPMAtMaxPower float64 `json:"rpm_at_max_power"`
	MaxTempC      float64 `json:"max_temp_C"`
}

type TelemetrySample struct {
	RunID          int64     `json:"run_id"`
	TS             time.Time `json:"ts"`
	RPM            float64   `json:"rpm"`
	TorqueNm       float64   `json:"torque_Nm"`
	PowerW         float64   `json:"power_W"`
	TempC          float64   `json:"temp_C"`
	Brake          float64   `json:"brake,omitempty"`
	ThrottleAct    float64   `json:"throttle_act,omitempty"`
	Mode           string    `json:"mode,omitempty"`
	EngineTorqueNm float64   `json:"torque_engine_Nm,omitempty"`
	EngineRPM      float64   `json:"rpm_engine,omitempty"`
}

type RunStore interface {
	CreateSession(context.Context, SessionStart) (Session, error)
	GetSession(context.Context, int64) (Session, error)
	UpdateSession(context.Context, int64, SessionUpdate) (Session, error)
	ListSessions(context.Context) ([]Session, error)
	CreateKart(context.Context, Kart) (Kart, error)
	GetKart(context.Context, int64) (Kart, error)
	UpdateKart(context.Context, int64, Kart) (Kart, error)
	ListKarts(context.Context) ([]Kart, error)
	CreateEngine(context.Context, Engine) (Engine, error)
	GetEngine(context.Context, int64) (Engine, error)
	UpdateEngine(context.Context, int64, Engine) (Engine, error)
	ListEngines(context.Context) ([]Engine, error)
	GetActiveEngineBaseline(context.Context, int64) (EngineBaseline, error)
	CreateDriver(context.Context, Driver) (Driver, error)
	GetDriver(context.Context, int64) (Driver, error)
	UpdateDriver(context.Context, int64, Driver) (Driver, error)
	ListDrivers(context.Context) ([]Driver, error)
	CreateCondition(context.Context, Condition) (Condition, error)
	GetCondition(context.Context, int64) (Condition, error)
	UpdateCondition(context.Context, int64, Condition) (Condition, error)
	ListConditions(context.Context) ([]Condition, error)
	UpsertDevice(context.Context, DeviceStatus) (DeviceStatus, error)
	ListDevices(context.Context) ([]DeviceStatus, error)
	CreateCalibration(context.Context, Calibration) (Calibration, error)
	ListCalibrations(context.Context) ([]Calibration, error)
	AppendAuditEvent(context.Context, AuditEvent) (AuditEvent, error)
	ListAuditEvents(context.Context) ([]AuditEvent, error)
	UpsertRecommendations(context.Context, int64, []Recommendation) ([]Recommendation, error)
	ListRecommendations(context.Context, int64) ([]Recommendation, error)
	CreateAttachment(context.Context, Attachment) (Attachment, error)
	ListAttachments(context.Context, string, string) ([]Attachment, error)
	GetAttachment(context.Context, int64) (Attachment, error)
	StartRun(context.Context, RunStart) (Run, error)
	GetRun(context.Context, int64) (Run, error)
	UpdateRun(context.Context, int64, RunUpdate) (Run, error)
	StopActiveRun(context.Context) (Run, error)
	ActiveRun(context.Context) (Run, error)
	ListRuns(context.Context, RunQuery) ([]Run, int, error)
	ListRunsBySession(context.Context, int64) ([]Run, error)
	AppendSample(context.Context, TelemetrySample) (TelemetrySample, error)
	AppendSamples(context.Context, []TelemetrySample) (int64, error)
	ListSamples(context.Context, int64) ([]TelemetrySample, error)
	// ListSamplesDownsampled returns at most ~limit evenly-strided samples in
	// time order. A limit <= 0 means "no limit" and is equivalent to ListSamples.
	// The stride is applied at the storage layer (SQL for Postgres) so a long
	// run does not have to be materialised in full in host memory.
	ListSamplesDownsampled(context.Context, int64, int) ([]TelemetrySample, error)
	WriteSamplesCSV(context.Context, int64, io.Writer) error
	WriteSamplesParquet(context.Context, int64, io.Writer) error
}

type MemoryStore struct {
	mu                sync.Mutex
	nextRunID         int64
	nextSessionID     int64
	nextKartID        int64
	nextEngineID      int64
	nextDriverID      int64
	nextConditionID   int64
	nextCalibrationID int64
	nextAuditID       int64
	nextRecID         int64
	nextAttachmentID  int64
	active            int64
	runs              map[int64]Run
	sessions          map[int64]Session
	karts             map[int64]Kart
	engines           map[int64]Engine
	drivers           map[int64]Driver
	conditions        map[int64]Condition
	devices           map[string]DeviceStatus
	calibrations      map[int64]Calibration
	auditEvents       map[int64]AuditEvent
	recommendations   map[int64][]Recommendation
	attachments       map[int64]Attachment
	samples           map[int64][]TelemetrySample
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		nextRunID:         1,
		nextSessionID:     1,
		nextKartID:        1,
		nextEngineID:      1,
		nextDriverID:      1,
		nextConditionID:   1,
		nextCalibrationID: 1,
		nextAuditID:       1,
		nextRecID:         1,
		nextAttachmentID:  1,
		runs:              make(map[int64]Run),
		sessions:          make(map[int64]Session),
		karts:             make(map[int64]Kart),
		engines:           make(map[int64]Engine),
		drivers:           make(map[int64]Driver),
		conditions:        make(map[int64]Condition),
		devices:           make(map[string]DeviceStatus),
		calibrations:      make(map[int64]Calibration),
		auditEvents:       make(map[int64]AuditEvent),
		recommendations:   make(map[int64][]Recommendation),
		attachments:       make(map[int64]Attachment),
		samples:           make(map[int64][]TelemetrySample),
	}
}

func (s *MemoryStore) CreateSession(_ context.Context, start SessionStart) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if start.Title == "" {
		start.Title = "Untitled session"
	}
	session := Session{
		ID:          s.nextSessionID,
		Title:       start.Title,
		KartID:      start.KartID,
		EngineID:    start.EngineID,
		DriverID:    start.DriverID,
		ConditionID: start.ConditionID,
		Notes:       start.Notes,
		StartedAt:   time.Now().UTC(),
	}
	s.nextSessionID++
	s.sessions[session.ID] = session
	return session, nil
}

func (s *MemoryStore) ListSessions(_ context.Context) ([]Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sessions := make([]Session, 0, len(s.sessions))
	for id := s.nextSessionID - 1; id >= 1; id-- {
		session, ok := s.sessions[id]
		if !ok {
			continue
		}
		session.Runs = s.countRunsForSession(id)
		sessions = append(sessions, session)
	}
	return sessions, nil
}

func (s *MemoryStore) GetSession(_ context.Context, id int64) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	if !ok {
		return Session{}, ErrSessionNotFound
	}
	session.Runs = s.countRunsForSession(id)
	return session, nil
}

func (s *MemoryStore) UpdateSession(_ context.Context, id int64, update SessionUpdate) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	if !ok {
		return Session{}, ErrSessionNotFound
	}
	if update.Title == "" {
		update.Title = "Untitled session"
	}
	session.Title = update.Title
	session.KartID = update.KartID
	session.EngineID = update.EngineID
	session.DriverID = update.DriverID
	session.ConditionID = update.ConditionID
	session.Notes = update.Notes
	session.Runs = s.countRunsForSession(id)
	s.sessions[id] = session
	return session, nil
}

func (s *MemoryStore) CreateKart(_ context.Context, kart Kart) (Kart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kart.Name == "" {
		kart.Name = "Untitled kart"
	}
	kart.ID = s.nextKartID
	kart.CreatedAt = time.Now().UTC()
	s.nextKartID++
	s.karts[kart.ID] = kart
	return kart, nil
}

func (s *MemoryStore) GetKart(_ context.Context, id int64) (Kart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kart, ok := s.karts[id]
	if !ok {
		return Kart{}, ErrReferenceNotFound
	}
	return kart, nil
}

func (s *MemoryStore) UpdateKart(_ context.Context, id int64, update Kart) (Kart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kart, ok := s.karts[id]
	if !ok {
		return Kart{}, ErrReferenceNotFound
	}
	if update.Name == "" {
		update.Name = "Untitled kart"
	}
	kart.Name = update.Name
	kart.Chassis = update.Chassis
	kart.Notes = update.Notes
	s.karts[id] = kart
	return kart, nil
}

func (s *MemoryStore) ListKarts(_ context.Context) ([]Kart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	karts := make([]Kart, 0, len(s.karts))
	for id := s.nextKartID - 1; id >= 1; id-- {
		if kart, ok := s.karts[id]; ok {
			karts = append(karts, kart)
		}
	}
	return karts, nil
}

func (s *MemoryStore) CreateEngine(_ context.Context, engine Engine) (Engine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if engine.Name == "" {
		engine.Name = "Untitled engine"
	}
	engine.ID = s.nextEngineID
	engine.CreatedAt = time.Now().UTC()
	s.nextEngineID++
	s.engines[engine.ID] = engine
	return engine, nil
}

func (s *MemoryStore) GetEngine(_ context.Context, id int64) (Engine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	engine, ok := s.engines[id]
	if !ok {
		return Engine{}, ErrReferenceNotFound
	}
	return engine, nil
}

func (s *MemoryStore) UpdateEngine(_ context.Context, id int64, update Engine) (Engine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	engine, ok := s.engines[id]
	if !ok {
		return Engine{}, ErrReferenceNotFound
	}
	if update.Name == "" {
		update.Name = "Untitled engine"
	}
	engine.Name = update.Name
	engine.Model = update.Model
	engine.SerialNo = update.SerialNo
	engine.Notes = update.Notes
	engine.EngineClass = update.EngineClass
	engine.ReferenceID = update.ReferenceID
	engine.RPMLimit = update.RPMLimit
	s.engines[id] = engine
	return engine, nil
}

func (s *MemoryStore) ListEngines(_ context.Context) ([]Engine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	engines := make([]Engine, 0, len(s.engines))
	for id := s.nextEngineID - 1; id >= 1; id-- {
		if engine, ok := s.engines[id]; ok {
			engines = append(engines, engine)
		}
	}
	return engines, nil
}

// GetActiveEngineBaseline: the in-memory store keeps no baselines (SIL/tests),
// so there is never an active one — callers treat this as "no baseline yet".
func (s *MemoryStore) GetActiveEngineBaseline(_ context.Context, _ int64) (EngineBaseline, error) {
	return EngineBaseline{}, ErrReferenceNotFound
}

func (s *MemoryStore) CreateDriver(_ context.Context, driver Driver) (Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if driver.Name == "" {
		driver.Name = "Untitled driver"
	}
	driver.ID = s.nextDriverID
	driver.CreatedAt = time.Now().UTC()
	s.nextDriverID++
	s.drivers[driver.ID] = driver
	return driver, nil
}

func (s *MemoryStore) GetDriver(_ context.Context, id int64) (Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	driver, ok := s.drivers[id]
	if !ok {
		return Driver{}, ErrReferenceNotFound
	}
	return driver, nil
}

func (s *MemoryStore) UpdateDriver(_ context.Context, id int64, update Driver) (Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	driver, ok := s.drivers[id]
	if !ok {
		return Driver{}, ErrReferenceNotFound
	}
	if update.Name == "" {
		update.Name = "Untitled driver"
	}
	driver.Name = update.Name
	driver.Notes = update.Notes
	s.drivers[id] = driver
	return driver, nil
}

func (s *MemoryStore) ListDrivers(_ context.Context) ([]Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drivers := make([]Driver, 0, len(s.drivers))
	for id := s.nextDriverID - 1; id >= 1; id-- {
		if driver, ok := s.drivers[id]; ok {
			drivers = append(drivers, driver)
		}
	}
	return drivers, nil
}

func (s *MemoryStore) CreateCondition(_ context.Context, condition Condition) (Condition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if condition.Name == "" {
		condition.Name = "Untitled condition"
	}
	condition.ID = s.nextConditionID
	condition.CreatedAt = time.Now().UTC()
	s.nextConditionID++
	s.conditions[condition.ID] = condition
	return condition, nil
}

func (s *MemoryStore) GetCondition(_ context.Context, id int64) (Condition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	condition, ok := s.conditions[id]
	if !ok {
		return Condition{}, ErrReferenceNotFound
	}
	return condition, nil
}

func (s *MemoryStore) UpdateCondition(_ context.Context, id int64, update Condition) (Condition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	condition, ok := s.conditions[id]
	if !ok {
		return Condition{}, ErrReferenceNotFound
	}
	if update.Name == "" {
		update.Name = "Untitled condition"
	}
	condition.Name = update.Name
	condition.AirTempC = update.AirTempC
	condition.HumidityPct = update.HumidityPct
	condition.PressureHPA = update.PressureHPA
	condition.Notes = update.Notes
	s.conditions[id] = condition
	return condition, nil
}

func (s *MemoryStore) ListConditions(_ context.Context) ([]Condition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conditions := make([]Condition, 0, len(s.conditions))
	for id := s.nextConditionID - 1; id >= 1; id-- {
		if condition, ok := s.conditions[id]; ok {
			conditions = append(conditions, condition)
		}
	}
	return conditions, nil
}

func (s *MemoryStore) UpsertDevice(_ context.Context, device DeviceStatus) (DeviceStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if device.ID == "" {
		device.ID = device.Kind
	}
	if device.Kind == "" {
		device.Kind = "unknown"
	}
	if device.Status == "" {
		device.Status = "unknown"
	}
	if device.Payload == nil {
		device.Payload = map[string]any{}
	}
	device.UpdatedAt = time.Now().UTC()
	s.devices[device.ID] = device
	return device, nil
}

func (s *MemoryStore) ListDevices(_ context.Context) ([]DeviceStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	devices := make([]DeviceStatus, 0, len(s.devices))
	for _, device := range s.devices {
		devices = append(devices, device)
	}
	sort.Slice(devices, func(i, j int) bool {
		if devices[i].Kind == devices[j].Kind {
			return devices[i].ID < devices[j].ID
		}
		return devices[i].Kind < devices[j].Kind
	})
	return devices, nil
}

func (s *MemoryStore) CreateCalibration(_ context.Context, calibration Calibration) (Calibration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if calibration.Kind == "" {
		calibration.Kind = "unknown"
	}
	if calibration.Version == "" {
		calibration.Version = time.Now().UTC().Format("20060102-150405")
	}
	if calibration.Params == nil {
		calibration.Params = map[string]any{}
	}
	if calibration.Active {
		for id, existing := range s.calibrations {
			if existing.StandID == calibration.StandID && existing.Kind == calibration.Kind {
				existing.Active = false
				s.calibrations[id] = existing
			}
		}
	}
	calibration.ID = s.nextCalibrationID
	calibration.CreatedAt = time.Now().UTC()
	s.nextCalibrationID++
	s.calibrations[calibration.ID] = calibration
	return calibration, nil
}

func (s *MemoryStore) ListCalibrations(_ context.Context) ([]Calibration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	calibrations := make([]Calibration, 0, len(s.calibrations))
	for id := s.nextCalibrationID - 1; id >= 1; id-- {
		if calibration, ok := s.calibrations[id]; ok {
			calibrations = append(calibrations, calibration)
		}
	}
	return calibrations, nil
}

func (s *MemoryStore) AppendAuditEvent(_ context.Context, event AuditEvent) (AuditEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if event.Action == "" {
		event.Action = "unknown"
	}
	if event.EntityType == "" {
		event.EntityType = "unknown"
	}
	if event.TS.IsZero() {
		event.TS = time.Now().UTC()
	}
	event.ID = s.nextAuditID
	s.nextAuditID++
	s.auditEvents[event.ID] = event
	return event, nil
}

func (s *MemoryStore) ListAuditEvents(_ context.Context) ([]AuditEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	events := make([]AuditEvent, 0, len(s.auditEvents))
	for id := s.nextAuditID - 1; id >= 1; id-- {
		if event, ok := s.auditEvents[id]; ok {
			events = append(events, event)
		}
	}
	return events, nil
}

func (s *MemoryStore) UpsertRecommendations(_ context.Context, runID int64, recommendations []Recommendation) ([]Recommendation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.runs[runID]; !ok {
		return nil, ErrRunNotFound
	}
	now := time.Now().UTC()
	stored := make([]Recommendation, 0, len(recommendations))
	for _, rec := range recommendations {
		rec.ID = s.nextRecID
		s.nextRecID++
		rec.RunID = runID
		if rec.Rank == 0 {
			rec.Rank = 100
		}
		if rec.RulesVersion == "" {
			rec.RulesVersion = "unknown"
		}
		if rec.Payload == nil {
			rec.Payload = map[string]any{}
		}
		rec.GeneratedAt = now
		stored = append(stored, rec)
	}
	s.recommendations[runID] = stored
	return append([]Recommendation(nil), stored...), nil
}

func (s *MemoryStore) ListRecommendations(_ context.Context, runID int64) ([]Recommendation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.runs[runID]; !ok {
		return nil, ErrRunNotFound
	}
	recommendations := append([]Recommendation(nil), s.recommendations[runID]...)
	sort.SliceStable(recommendations, func(i, j int) bool {
		if recommendations[i].Rank == recommendations[j].Rank {
			return recommendations[i].Code < recommendations[j].Code
		}
		return recommendations[i].Rank < recommendations[j].Rank
	})
	return recommendations, nil
}

func (s *MemoryStore) CreateAttachment(_ context.Context, attachment Attachment) (Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	attachment.EntityType = strings.ToLower(strings.TrimSpace(attachment.EntityType))
	attachment.EntityID = strings.TrimSpace(attachment.EntityID)
	attachment.Filename = strings.TrimSpace(attachment.Filename)
	if attachment.EntityType == "" || attachment.EntityID == "" || attachment.Filename == "" {
		return Attachment{}, fmt.Errorf("attachment entity_type, entity_id and filename are required")
	}
	if attachment.ContentType == "" {
		attachment.ContentType = "application/octet-stream"
	}
	attachment.ID = s.nextAttachmentID
	s.nextAttachmentID++
	attachment.SizeBytes = int64(len(attachment.Data))
	attachment.UploadedAt = time.Now().UTC()
	attachment.Data = append([]byte(nil), attachment.Data...)
	s.attachments[attachment.ID] = attachment
	return attachment, nil
}

func (s *MemoryStore) ListAttachments(_ context.Context, entityType string, entityID string) ([]Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entityType = strings.ToLower(strings.TrimSpace(entityType))
	entityID = strings.TrimSpace(entityID)
	attachments := make([]Attachment, 0)
	for _, attachment := range s.attachments {
		if entityType != "" && attachment.EntityType != entityType {
			continue
		}
		if entityID != "" && attachment.EntityID != entityID {
			continue
		}
		attachment.Data = nil
		attachments = append(attachments, attachment)
	}
	sort.SliceStable(attachments, func(i, j int) bool {
		if attachments[i].UploadedAt.Equal(attachments[j].UploadedAt) {
			return attachments[i].ID > attachments[j].ID
		}
		return attachments[i].UploadedAt.After(attachments[j].UploadedAt)
	})
	return attachments, nil
}

func (s *MemoryStore) GetAttachment(_ context.Context, id int64) (Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	attachment, ok := s.attachments[id]
	if !ok {
		return Attachment{}, ErrReferenceNotFound
	}
	attachment.Data = append([]byte(nil), attachment.Data...)
	return attachment, nil
}

func (s *MemoryStore) StartRun(_ context.Context, start RunStart) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if start.Mode == "" {
		start.Mode = "manual"
	}
	if s.active != 0 {
		active := s.runs[s.active]
		now := time.Now().UTC()
		active.EndedAt = &now
		s.hydrateRun(&active)
		s.runs[active.ID] = active
		s.active = 0
	}
	now := time.Now().UTC()
	run := Run{
		ID:           s.nextRunID,
		SessionID:    start.SessionID,
		Mode:         start.Mode,
		Notes:        start.Notes,
		Tags:         normalizeTags(start.Tags),
		Calibrations: s.activeCalibrationSnapshot(),
		StartedAt:    now,
	}
	s.nextRunID++
	s.runs[run.ID] = run
	s.active = run.ID
	return run, nil
}

func (s *MemoryStore) GetRun(_ context.Context, id int64) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, ok := s.runs[id]
	if !ok {
		return Run{}, ErrRunNotFound
	}
	s.hydrateRun(&run)
	return run, nil
}

func (s *MemoryStore) UpdateRun(_ context.Context, id int64, update RunUpdate) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, ok := s.runs[id]
	if !ok {
		return Run{}, ErrRunNotFound
	}
	if update.Mode == "" {
		update.Mode = "manual"
	}
	run.SessionID = update.SessionID
	run.Mode = update.Mode
	run.Notes = update.Notes
	run.Tags = normalizeTags(update.Tags)
	s.hydrateRun(&run)
	s.runs[id] = run
	return run, nil
}

func (s *MemoryStore) StopActiveRun(_ context.Context) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.active == 0 {
		return Run{}, ErrNoActiveRun
	}
	run := s.runs[s.active]
	now := time.Now().UTC()
	run.EndedAt = &now
	s.hydrateRun(&run)
	s.runs[run.ID] = run
	s.active = 0
	return run, nil
}

func (s *MemoryStore) ActiveRun(_ context.Context) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.active == 0 {
		return Run{}, ErrNoActiveRun
	}
	run := s.runs[s.active]
	s.hydrateRun(&run)
	return run, nil
}

func (s *MemoryStore) ListRuns(_ context.Context, q RunQuery) ([]Run, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	matched := make([]Run, 0, len(s.runs))
	for id := s.nextRunID - 1; id >= 1; id-- {
		run, ok := s.runs[id]
		if !ok {
			continue
		}
		s.hydrateRun(&run)
		if !runMatchesQuery(run, q) {
			continue
		}
		matched = append(matched, run)
	}
	total := len(matched)

	if q.Offset >= total {
		return []Run{}, total, nil
	}
	page := matched[q.Offset:]
	if q.Limit > 0 && q.Limit < len(page) {
		page = page[:q.Limit]
	}
	// Copy out so callers can't alias the internal backing array.
	out := make([]Run, len(page))
	copy(out, page)
	return out, total, nil
}

func runMatchesQuery(run Run, q RunQuery) bool {
	if q.SessionID != 0 && run.SessionID != q.SessionID {
		return false
	}
	if q.Mode != "" && run.Mode != q.Mode {
		return false
	}
	if !q.From.IsZero() && run.StartedAt.Before(q.From) {
		return false
	}
	if !q.To.IsZero() && run.StartedAt.After(q.To) {
		return false
	}
	if q.Tag != "" {
		found := false
		for _, tag := range run.Tags {
			if tag == q.Tag {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (s *MemoryStore) AppendSample(_ context.Context, sample TelemetrySample) (TelemetrySample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sample.RunID == 0 {
		if s.active == 0 {
			return TelemetrySample{}, ErrNoActiveRun
		}
		sample.RunID = s.active
	}
	if _, ok := s.runs[sample.RunID]; !ok {
		return TelemetrySample{}, ErrRunNotFound
	}
	if sample.TS.IsZero() {
		sample.TS = time.Now().UTC()
	}
	s.samples[sample.RunID] = append(s.samples[sample.RunID], sample)
	run := s.runs[sample.RunID]
	updateRunSummary(&run, sample)
	run.Samples = len(s.samples[sample.RunID])
	s.runs[sample.RunID] = run
	return sample, nil
}

func (s *MemoryStore) ListRunsBySession(_ context.Context, sessionID int64) ([]Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	runs := make([]Run, 0)
	for id := s.nextRunID - 1; id >= 1; id-- {
		run, ok := s.runs[id]
		if !ok || run.SessionID != sessionID {
			continue
		}
		s.hydrateRun(&run)
		runs = append(runs, run)
	}
	return runs, nil
}

func (s *MemoryStore) AppendSamples(_ context.Context, samples []TelemetrySample) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(samples) == 0 {
		return 0, nil
	}
	runID := samples[0].RunID
	if runID == 0 {
		if s.active == 0 {
			return 0, ErrNoActiveRun
		}
		runID = s.active
	}
	if _, ok := s.runs[runID]; !ok {
		return 0, ErrRunNotFound
	}
	for i := range samples {
		if samples[i].RunID != 0 && samples[i].RunID != runID {
			return 0, fmt.Errorf("mixed run_id in telemetry batch: first %d, row %d has %d", runID, i+1, samples[i].RunID)
		}
	}
	run := s.runs[runID]
	now := time.Now().UTC()
	for i := range samples {
		samples[i].RunID = runID
		if samples[i].TS.IsZero() {
			samples[i].TS = now
		}
		s.samples[runID] = append(s.samples[runID], samples[i])
		updateRunSummary(&run, samples[i])
	}
	run.Samples = len(s.samples[runID])
	s.runs[runID] = run
	return runID, nil
}

func (s *MemoryStore) ListSamples(_ context.Context, runID int64) ([]TelemetrySample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.runs[runID]; !exists {
		return nil, ErrRunNotFound
	}
	return append([]TelemetrySample(nil), s.samples[runID]...), nil
}

func (s *MemoryStore) ListSamplesDownsampled(ctx context.Context, runID int64, limit int) ([]TelemetrySample, error) {
	samples, err := s.ListSamples(ctx, runID)
	if err != nil {
		return nil, err
	}
	return strideDownsample(samples, limit), nil
}

// strideDownsample keeps every stride-th sample (stride = ceil(n/limit)) plus the
// last one, yielding at most limit+1 evenly-spaced samples in the original order.
// It mirrors the SQL stride used by PostgresStore.ListSamplesDownsampled so both
// stores return equivalent series. A limit <= 0 or n <= limit returns the input.
func strideDownsample(samples []TelemetrySample, limit int) []TelemetrySample {
	n := len(samples)
	if limit <= 0 || n <= limit {
		return samples
	}
	stride := (n + limit - 1) / limit
	out := make([]TelemetrySample, 0, limit+1)
	for i := 0; i < n; i++ {
		if i%stride == 0 || i == n-1 {
			out = append(out, samples[i])
		}
	}
	return out
}

func (s *MemoryStore) WriteSamplesCSV(_ context.Context, runID int64, w io.Writer) error {
	s.mu.Lock()
	samples := s.samples[runID]
	if _, exists := s.runs[runID]; !exists {
		s.mu.Unlock()
		return ErrRunNotFound
	}
	copied := append([]TelemetrySample(nil), samples...)
	s.mu.Unlock()

	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"ts", "rpm", "torque_Nm", "power_W", "temp_C", "brake", "throttle_act", "mode", "torque_engine_Nm", "rpm_engine"}); err != nil {
		return err
	}
	for _, sample := range copied {
		row := []string{
			sample.TS.UTC().Format(time.RFC3339Nano),
			formatFloat(sample.RPM),
			formatFloat(sample.TorqueNm),
			formatFloat(sample.PowerW),
			formatFloat(sample.TempC),
			formatFloat(sample.Brake),
			formatFloat(sample.ThrottleAct),
			sample.Mode,
			formatFloat(sample.EngineTorqueNm),
			formatFloat(sample.EngineRPM),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func (s *MemoryStore) WriteSamplesParquet(_ context.Context, runID int64, w io.Writer) error {
	s.mu.Lock()
	samples := s.samples[runID]
	if _, exists := s.runs[runID]; !exists {
		s.mu.Unlock()
		return ErrRunNotFound
	}
	copied := append([]TelemetrySample(nil), samples...)
	s.mu.Unlock()
	return writeSamplesParquet(copied, w)
}

func (s *MemoryStore) countRunsForSession(sessionID int64) int {
	count := 0
	for _, run := range s.runs {
		if run.SessionID == sessionID {
			count++
		}
	}
	return count
}

func (s *MemoryStore) hydrateRun(run *Run) {
	run.Samples = len(s.samples[run.ID])
	run.Summary = summaryFromSamples(s.samples[run.ID])
}

func (s *MemoryStore) activeCalibrationSnapshot() []Calibration {
	calibrations := make([]Calibration, 0)
	for _, calibration := range s.calibrations {
		if calibration.Active {
			calibrations = append(calibrations, cloneCalibration(calibration))
		}
	}
	sort.Slice(calibrations, func(i, j int) bool {
		if calibrations[i].Kind == calibrations[j].Kind {
			return calibrations[i].ID < calibrations[j].ID
		}
		return calibrations[i].Kind < calibrations[j].Kind
	})
	return calibrations
}

func cloneCalibration(calibration Calibration) Calibration {
	if calibration.Params == nil {
		calibration.Params = map[string]any{}
		return calibration
	}
	params := make(map[string]any, len(calibration.Params))
	for key, value := range calibration.Params {
		params[key] = value
	}
	calibration.Params = params
	return calibration
}

func summaryFromSamples(samples []TelemetrySample) RunSummary {
	var summary RunSummary
	for _, sample := range samples {
		updateSummary(&summary, sample)
	}
	return summary
}

func updateRunSummary(run *Run, sample TelemetrySample) {
	updateSummary(&run.Summary, sample)
}

func updateSummary(summary *RunSummary, sample TelemetrySample) {
	if sample.PowerW > summary.MaxPowerW {
		summary.MaxPowerW = sample.PowerW
		summary.RPMAtMaxPower = sample.RPM
	}
	if sample.TorqueNm > summary.MaxTorqueNm {
		summary.MaxTorqueNm = sample.TorqueNm
	}
	if sample.TempC > summary.MaxTempC {
		summary.MaxTempC = sample.TempC
	}
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

type parquetSampleRow struct {
	RunID          int64     `parquet:"run_id"`
	TS             time.Time `parquet:"ts,timestamp(nanosecond)"`
	RPM            float64   `parquet:"rpm"`
	TorqueNm       float64   `parquet:"torque_Nm"`
	PowerW         float64   `parquet:"power_W"`
	TempC          float64   `parquet:"temp_C"`
	Brake          float64   `parquet:"brake"`
	ThrottleAct    float64   `parquet:"throttle_act"`
	Mode           string    `parquet:"mode"`
	EngineTorqueNm float64   `parquet:"torque_engine_Nm"`
	EngineRPM      float64   `parquet:"rpm_engine"`
}

func writeSamplesParquet(samples []TelemetrySample, w io.Writer) error {
	rows := make([]parquetSampleRow, 0, len(samples))
	for _, sample := range samples {
		rows = append(rows, parquetSampleRow{
			RunID:          sample.RunID,
			TS:             sample.TS.UTC(),
			RPM:            sample.RPM,
			TorqueNm:       sample.TorqueNm,
			PowerW:         sample.PowerW,
			TempC:          sample.TempC,
			Brake:          sample.Brake,
			ThrottleAct:    sample.ThrottleAct,
			Mode:           sample.Mode,
			EngineTorqueNm: sample.EngineTorqueNm,
			EngineRPM:      sample.EngineRPM,
		})
	}
	writer := parquet.NewGenericWriter[parquetSampleRow](w,
		parquet.CreatedBy("rotax-hostd", "0.1.0", ""),
		parquet.KeyValueMetadata("rotax.schema", "telemetry_samples.v1"),
	)
	if _, err := writer.Write(rows); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}

func normalizeTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	normalized := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := NormalizeTag(raw)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}
	return normalized
}

// NormalizeTag converts user-facing run tags into stable API/storage keys.
func NormalizeTag(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '.':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == ' ' || r == '\t':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 32 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

func RunIDFromString(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid run id %q", raw)
	}
	return id, nil
}

// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Close() error {
	return s.db.Close()
}

func (s *PostgresStore) CreateSession(ctx context.Context, start SessionStart) (Session, error) {
	if start.Title == "" {
		start.Title = "Untitled session"
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO sessions (title, kart_id, engine_id, driver_id, condition_id, notes)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, COALESCE(title, ''), COALESCE(kart_id, 0), COALESCE(engine_id, 0),
			COALESCE(driver_id, 0), COALESCE(condition_id, 0), COALESCE(notes, ''), started_at
	`, start.Title, nullInt64(start.KartID), nullInt64(start.EngineID), nullInt64(start.DriverID),
		nullInt64(start.ConditionID), start.Notes)

	var session Session
	if err := row.Scan(
		&session.ID,
		&session.Title,
		&session.KartID,
		&session.EngineID,
		&session.DriverID,
		&session.ConditionID,
		&session.Notes,
		&session.StartedAt,
	); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *PostgresStore) ListSessions(ctx context.Context) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, COALESCE(s.title, ''), COALESCE(s.kart_id, 0), COALESCE(s.engine_id, 0),
			COALESCE(s.driver_id, 0), COALESCE(s.condition_id, 0), COALESCE(s.notes, ''), s.started_at, COUNT(r.id)
		FROM sessions s
		LEFT JOIN runs r ON r.session_id = s.id
		GROUP BY s.id
		ORDER BY s.started_at DESC, s.id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var sessions []Session
	for rows.Next() {
		var session Session
		if err := rows.Scan(
			&session.ID,
			&session.Title,
			&session.KartID,
			&session.EngineID,
			&session.DriverID,
			&session.ConditionID,
			&session.Notes,
			&session.StartedAt,
			&session.Runs,
		); err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (s *PostgresStore) GetSession(ctx context.Context, id int64) (Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT s.id, COALESCE(s.title, ''), COALESCE(s.kart_id, 0), COALESCE(s.engine_id, 0),
			COALESCE(s.driver_id, 0), COALESCE(s.condition_id, 0), COALESCE(s.notes, ''), s.started_at, COUNT(r.id)
		FROM sessions s
		LEFT JOIN runs r ON r.session_id = s.id
		WHERE s.id = $1
		GROUP BY s.id
	`, id)
	session, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrSessionNotFound
	}
	return session, err
}

func (s *PostgresStore) UpdateSession(ctx context.Context, id int64, update SessionUpdate) (Session, error) {
	if update.Title == "" {
		update.Title = "Untitled session"
	}
	row := s.db.QueryRowContext(ctx, `
		UPDATE sessions
		SET title = $2, kart_id = $3, engine_id = $4, driver_id = $5, condition_id = $6, notes = $7
		WHERE id = $1
		RETURNING id, COALESCE(title, ''), COALESCE(kart_id, 0), COALESCE(engine_id, 0),
			COALESCE(driver_id, 0), COALESCE(condition_id, 0), COALESCE(notes, ''), started_at,
			(SELECT COUNT(*) FROM runs WHERE session_id = sessions.id)
	`, id, update.Title, nullInt64(update.KartID), nullInt64(update.EngineID),
		nullInt64(update.DriverID), nullInt64(update.ConditionID), update.Notes)
	session, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrSessionNotFound
	}
	return session, err
}

func (s *PostgresStore) CreateKart(ctx context.Context, kart Kart) (Kart, error) {
	if kart.Name == "" {
		kart.Name = "Untitled kart"
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO karts (name, chassis, notes)
		VALUES ($1, $2, $3)
		RETURNING id, name, COALESCE(chassis, ''), COALESCE(notes, ''), created_at
	`, kart.Name, kart.Chassis, kart.Notes)
	return scanKart(row)
}

func (s *PostgresStore) GetKart(ctx context.Context, id int64) (Kart, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, COALESCE(chassis, ''), COALESCE(notes, ''), created_at
		FROM karts
		WHERE id = $1
	`, id)
	kart, err := scanKart(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Kart{}, ErrReferenceNotFound
	}
	return kart, err
}

func (s *PostgresStore) UpdateKart(ctx context.Context, id int64, update Kart) (Kart, error) {
	if update.Name == "" {
		update.Name = "Untitled kart"
	}
	row := s.db.QueryRowContext(ctx, `
		UPDATE karts
		SET name = $2, chassis = $3, notes = $4
		WHERE id = $1
		RETURNING id, name, COALESCE(chassis, ''), COALESCE(notes, ''), created_at
	`, id, update.Name, update.Chassis, update.Notes)
	kart, err := scanKart(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Kart{}, ErrReferenceNotFound
	}
	return kart, err
}

func (s *PostgresStore) ListKarts(ctx context.Context) ([]Kart, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, COALESCE(chassis, ''), COALESCE(notes, ''), created_at
		FROM karts
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var karts []Kart
	for rows.Next() {
		kart, err := scanKart(rows)
		if err != nil {
			return nil, err
		}
		karts = append(karts, kart)
	}
	return karts, rows.Err()
}

func (s *PostgresStore) CreateEngine(ctx context.Context, engine Engine) (Engine, error) {
	if engine.Name == "" {
		engine.Name = "Untitled engine"
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO engines (name, model, serial_no, notes, engine_class, reference_id, rpm_limit)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, 0))
		RETURNING id, name, COALESCE(model, ''), COALESCE(serial_no, ''), COALESCE(notes, ''), created_at,
		          COALESCE(engine_class, ''), COALESCE(reference_id, ''), COALESCE(rpm_limit, 0)
	`, engine.Name, engine.Model, engine.SerialNo, engine.Notes, engine.EngineClass, engine.ReferenceID, engine.RPMLimit)
	return scanEngine(row)
}

func (s *PostgresStore) GetEngine(ctx context.Context, id int64) (Engine, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, COALESCE(model, ''), COALESCE(serial_no, ''), COALESCE(notes, ''), created_at,
		       COALESCE(engine_class, ''), COALESCE(reference_id, ''), COALESCE(rpm_limit, 0)
		FROM engines
		WHERE id = $1
	`, id)
	engine, err := scanEngine(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Engine{}, ErrReferenceNotFound
	}
	return engine, err
}

func (s *PostgresStore) UpdateEngine(ctx context.Context, id int64, update Engine) (Engine, error) {
	if update.Name == "" {
		update.Name = "Untitled engine"
	}
	row := s.db.QueryRowContext(ctx, `
		UPDATE engines
		SET name = $2, model = $3, serial_no = $4, notes = $5,
		    engine_class = NULLIF($6, ''), reference_id = NULLIF($7, ''), rpm_limit = NULLIF($8, 0)
		WHERE id = $1
		RETURNING id, name, COALESCE(model, ''), COALESCE(serial_no, ''), COALESCE(notes, ''), created_at,
		          COALESCE(engine_class, ''), COALESCE(reference_id, ''), COALESCE(rpm_limit, 0)
	`, id, update.Name, update.Model, update.SerialNo, update.Notes, update.EngineClass, update.ReferenceID, update.RPMLimit)
	engine, err := scanEngine(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Engine{}, ErrReferenceNotFound
	}
	return engine, err
}

func (s *PostgresStore) ListEngines(ctx context.Context) ([]Engine, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, COALESCE(model, ''), COALESCE(serial_no, ''), COALESCE(notes, ''), created_at,
		       COALESCE(engine_class, ''), COALESCE(reference_id, ''), COALESCE(rpm_limit, 0)
		FROM engines
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var engines []Engine
	for rows.Next() {
		engine, err := scanEngine(rows)
		if err != nil {
			return nil, err
		}
		engines = append(engines, engine)
	}
	return engines, rows.Err()
}

func (s *PostgresStore) GetActiveEngineBaseline(ctx context.Context, engineID int64) (EngineBaseline, error) {
	var (
		b        EngineBaseline
		curveRaw []byte
	)
	row := s.db.QueryRowContext(ctx, `
		SELECT id, engine_id, version, COALESCE(hours_at, 0), curve, active, COALESCE(notes, ''), created_at
		FROM engine_baseline
		WHERE engine_id = $1 AND active
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, engineID)
	if err := row.Scan(&b.ID, &b.EngineID, &b.Version, &b.HoursAt, &curveRaw, &b.Active, &b.Notes, &b.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return EngineBaseline{}, ErrReferenceNotFound
		}
		return EngineBaseline{}, err
	}
	if len(curveRaw) > 0 {
		if err := json.Unmarshal(curveRaw, &b.Curve); err != nil {
			return EngineBaseline{}, fmt.Errorf("parse engine_baseline curve: %w", err)
		}
	}
	return b, nil
}

func (s *PostgresStore) CreateDriver(ctx context.Context, driver Driver) (Driver, error) {
	if driver.Name == "" {
		driver.Name = "Untitled driver"
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO drivers (name, notes)
		VALUES ($1, $2)
		RETURNING id, name, COALESCE(notes, ''), created_at
	`, driver.Name, driver.Notes)
	return scanDriver(row)
}

func (s *PostgresStore) GetDriver(ctx context.Context, id int64) (Driver, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, COALESCE(notes, ''), created_at
		FROM drivers
		WHERE id = $1
	`, id)
	driver, err := scanDriver(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Driver{}, ErrReferenceNotFound
	}
	return driver, err
}

func (s *PostgresStore) UpdateDriver(ctx context.Context, id int64, update Driver) (Driver, error) {
	if update.Name == "" {
		update.Name = "Untitled driver"
	}
	row := s.db.QueryRowContext(ctx, `
		UPDATE drivers
		SET name = $2, notes = $3
		WHERE id = $1
		RETURNING id, name, COALESCE(notes, ''), created_at
	`, id, update.Name, update.Notes)
	driver, err := scanDriver(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Driver{}, ErrReferenceNotFound
	}
	return driver, err
}

func (s *PostgresStore) ListDrivers(ctx context.Context) ([]Driver, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, COALESCE(notes, ''), created_at
		FROM drivers
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var drivers []Driver
	for rows.Next() {
		driver, err := scanDriver(rows)
		if err != nil {
			return nil, err
		}
		drivers = append(drivers, driver)
	}
	return drivers, rows.Err()
}

func (s *PostgresStore) CreateCondition(ctx context.Context, condition Condition) (Condition, error) {
	if condition.Name == "" {
		condition.Name = "Untitled condition"
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO conditions (name, air_temp_c, humidity_pct, pressure_hpa, notes)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, COALESCE(air_temp_c, 0), COALESCE(humidity_pct, 0),
			COALESCE(pressure_hpa, 0), COALESCE(notes, ''), created_at
	`, condition.Name, condition.AirTempC, condition.HumidityPct, condition.PressureHPA, condition.Notes)
	return scanCondition(row)
}

func (s *PostgresStore) GetCondition(ctx context.Context, id int64) (Condition, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, COALESCE(air_temp_c, 0), COALESCE(humidity_pct, 0),
			COALESCE(pressure_hpa, 0), COALESCE(notes, ''), created_at
		FROM conditions
		WHERE id = $1
	`, id)
	condition, err := scanCondition(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Condition{}, ErrReferenceNotFound
	}
	return condition, err
}

func (s *PostgresStore) UpdateCondition(ctx context.Context, id int64, update Condition) (Condition, error) {
	if update.Name == "" {
		update.Name = "Untitled condition"
	}
	row := s.db.QueryRowContext(ctx, `
		UPDATE conditions
		SET name = $2, air_temp_c = $3, humidity_pct = $4, pressure_hpa = $5, notes = $6
		WHERE id = $1
		RETURNING id, name, COALESCE(air_temp_c, 0), COALESCE(humidity_pct, 0),
			COALESCE(pressure_hpa, 0), COALESCE(notes, ''), created_at
	`, id, update.Name, update.AirTempC, update.HumidityPct, update.PressureHPA, update.Notes)
	condition, err := scanCondition(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Condition{}, ErrReferenceNotFound
	}
	return condition, err
}

func (s *PostgresStore) ListConditions(ctx context.Context) ([]Condition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, COALESCE(air_temp_c, 0), COALESCE(humidity_pct, 0),
			COALESCE(pressure_hpa, 0), COALESCE(notes, ''), created_at
		FROM conditions
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var conditions []Condition
	for rows.Next() {
		condition, err := scanCondition(rows)
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, condition)
	}
	return conditions, rows.Err()
}

func (s *PostgresStore) UpsertDevice(ctx context.Context, device DeviceStatus) (DeviceStatus, error) {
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
	payload, err := json.Marshal(device.Payload)
	if err != nil {
		return DeviceStatus{}, err
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO devices (id, stand_id, kind, status, firmware, contract, last_seen, latency_ms, payload, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, now())
		ON CONFLICT (id) DO UPDATE SET
			stand_id = EXCLUDED.stand_id,
			kind = EXCLUDED.kind,
			status = EXCLUDED.status,
			firmware = EXCLUDED.firmware,
			contract = EXCLUDED.contract,
			last_seen = EXCLUDED.last_seen,
			latency_ms = EXCLUDED.latency_ms,
			payload = EXCLUDED.payload,
			updated_at = now()
		RETURNING id, COALESCE(stand_id, 0), kind, status, COALESCE(firmware, ''),
			COALESCE(contract, ''), last_seen, COALESCE(latency_ms, 0), payload, updated_at
	`, device.ID, nullInt64(device.StandID), device.Kind, device.Status,
		nullString(device.Firmware), nullString(device.Contract), nullTimePtr(device.LastSeen),
		nullInt(device.LatencyMS), string(payload))
	return scanDevice(row)
}

func (s *PostgresStore) ListDevices(ctx context.Context) ([]DeviceStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(stand_id, 0), kind, status, COALESCE(firmware, ''),
			COALESCE(contract, ''), last_seen, COALESCE(latency_ms, 0), payload, updated_at
		FROM devices
		ORDER BY kind ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var devices []DeviceStatus
	for rows.Next() {
		device, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}
	return devices, rows.Err()
}

func (s *PostgresStore) CreateCalibration(ctx context.Context, calibration Calibration) (Calibration, error) {
	if calibration.Kind == "" {
		calibration.Kind = "unknown"
	}
	if calibration.Version == "" {
		calibration.Version = time.Now().UTC().Format("20060102-150405")
	}
	if calibration.Params == nil {
		calibration.Params = map[string]any{}
	}
	params, err := json.Marshal(calibration.Params)
	if err != nil {
		return Calibration{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Calibration{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if calibration.Active {
		if _, err := tx.ExecContext(ctx, `
			UPDATE calibrations
			SET active = false
			WHERE COALESCE(stand_id, 0) = $1 AND kind = $2
		`, calibration.StandID, calibration.Kind); err != nil {
			return Calibration{}, err
		}
	}
	row := tx.QueryRowContext(ctx, `
		INSERT INTO calibrations (stand_id, kind, version, active, params, notes)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		RETURNING id, COALESCE(stand_id, 0), kind, version, active, params, COALESCE(notes, ''), created_at
	`, nullInt64(calibration.StandID), calibration.Kind, calibration.Version, calibration.Active,
		string(params), calibration.Notes)
	created, err := scanCalibration(row)
	if err != nil {
		return Calibration{}, err
	}
	if err := tx.Commit(); err != nil {
		return Calibration{}, err
	}
	return created, nil
}

func (s *PostgresStore) ListCalibrations(ctx context.Context) ([]Calibration, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(stand_id, 0), kind, version, active, params, COALESCE(notes, ''), created_at
		FROM calibrations
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var calibrations []Calibration
	for rows.Next() {
		calibration, err := scanCalibration(rows)
		if err != nil {
			return nil, err
		}
		calibrations = append(calibrations, calibration)
	}
	return calibrations, rows.Err()
}

func (s *PostgresStore) AppendAuditEvent(ctx context.Context, event AuditEvent) (AuditEvent, error) {
	if event.Action == "" {
		event.Action = "unknown"
	}
	if event.EntityType == "" {
		event.EntityType = "unknown"
	}
	if event.Payload == nil {
		event.Payload = map[string]any{}
	}
	payload, err := json.Marshal(event.Payload)
	if err != nil {
		return AuditEvent{}, err
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO audit_log (actor, action, entity_type, entity_id, payload)
		VALUES ($1, $2, $3, $4, $5::jsonb)
		RETURNING id, ts, COALESCE(actor, ''), action, entity_type, COALESCE(entity_id, ''), payload
	`, nullString(event.Actor), event.Action, event.EntityType, nullString(event.EntityID), string(payload))
	return scanAuditEvent(row)
}

func (s *PostgresStore) ListAuditEvents(ctx context.Context) ([]AuditEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ts, COALESCE(actor, ''), action, entity_type, COALESCE(entity_id, ''), payload
		FROM audit_log
		ORDER BY ts DESC, id DESC
		LIMIT 200
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var events []AuditEvent
	for rows.Next() {
		event, err := scanAuditEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *PostgresStore) UpsertRecommendations(ctx context.Context, runID int64, recommendations []Recommendation) ([]Recommendation, error) {
	if _, err := s.GetRun(ctx, runID); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM recommendations WHERE run_id = $1`, runID); err != nil {
		return nil, err
	}

	stored := make([]Recommendation, 0, len(recommendations))
	for _, rec := range recommendations {
		if rec.Rank == 0 {
			rec.Rank = 100
		}
		if rec.RulesVersion == "" {
			rec.RulesVersion = "unknown"
		}
		if rec.Payload == nil {
			rec.Payload = map[string]any{}
		}
		payload, err := json.Marshal(rec.Payload)
		if err != nil {
			return nil, err
		}
		row := tx.QueryRowContext(ctx, `
			INSERT INTO recommendations
				(run_id, code, severity, title, explanation, rank, rules_version, payload)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb)
			RETURNING id, run_id, code, severity, title, explanation, rank, rules_version, payload, generated_at
		`, runID, rec.Code, rec.Severity, rec.Title, rec.Explanation, rec.Rank, rec.RulesVersion, string(payload))
		storedRec, err := scanRecommendation(row)
		if err != nil {
			return nil, err
		}
		stored = append(stored, storedRec)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return stored, nil
}

func (s *PostgresStore) ListRecommendations(ctx context.Context, runID int64) ([]Recommendation, error) {
	if _, err := s.GetRun(ctx, runID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, code, severity, title, explanation, rank, rules_version, payload, generated_at
		FROM recommendations
		WHERE run_id = $1
		ORDER BY rank ASC, code ASC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var recommendations []Recommendation
	for rows.Next() {
		rec, err := scanRecommendation(rows)
		if err != nil {
			return nil, err
		}
		recommendations = append(recommendations, rec)
	}
	return recommendations, rows.Err()
}

func (s *PostgresStore) StartRun(ctx context.Context, start RunStart) (Run, error) {
	if start.Mode == "" {
		start.Mode = "manual"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE runs
		SET ended_at = now(), status = 'finished'
		WHERE ended_at IS NULL AND status = 'recording'
	`); err != nil {
		return Run{}, err
	}

	row := tx.QueryRowContext(ctx, `
		INSERT INTO runs (session_id, mode, notes, status, calibration_snapshot)
		VALUES (
			$1, $2, $3, 'recording',
			COALESCE((
				SELECT jsonb_agg(
					jsonb_build_object(
						'id', id,
						'stand_id', COALESCE(stand_id, 0),
						'kind', kind,
						'version', version,
						'active', active,
						'params', params,
						'notes', COALESCE(notes, ''),
						'created_at', created_at
					)
					ORDER BY kind ASC, id ASC
				)
				FROM calibrations
				WHERE active = true
			), '[]'::jsonb)
		)
		RETURNING id, COALESCE(session_id, 0), mode, COALESCE(notes, ''), started_at, ended_at,
			calibration_snapshot
	`, nullInt64(start.SessionID), start.Mode, start.Notes)
	run, err := scanRun(row)
	if err != nil {
		return Run{}, err
	}
	if err := replaceRunTags(ctx, tx, run.ID, start.Tags); err != nil {
		return Run{}, err
	}
	if err := tx.Commit(); err != nil {
		return Run{}, err
	}
	run.Tags = normalizeTags(start.Tags)
	return run, nil
}

func (s *PostgresStore) GetRun(ctx context.Context, id int64) (Run, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT r.id, COALESCE(r.session_id, 0), r.mode, COALESCE(r.notes, ''),
			r.started_at, r.ended_at, r.calibration_snapshot,
			COALESCE(r.max_power_w, 0), COALESCE(r.max_torque_nm, 0),
			COALESCE(r.rpm_at_max_power, 0), COALESCE(r.max_temp_c, 0),
			(SELECT COUNT(*) FROM telemetry_samples WHERE run_id = r.id),
			COALESCE((SELECT string_agg(tag, ',' ORDER BY tag) FROM run_tags WHERE run_id = r.id), '')
		FROM runs r
		WHERE r.id = $1
	`, id)
	run, err := scanRunWithSamples(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	return run, err
}

func (s *PostgresStore) UpdateRun(ctx context.Context, id int64, update RunUpdate) (Run, error) {
	if update.Mode == "" {
		update.Mode = "manual"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `
		UPDATE runs
		SET session_id = $2, mode = $3, notes = $4
		WHERE id = $1
		RETURNING id, COALESCE(session_id, 0), mode, COALESCE(notes, ''),
			started_at, ended_at, calibration_snapshot
	`, id, nullInt64(update.SessionID), update.Mode, update.Notes)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	if err != nil {
		return Run{}, err
	}
	if err := replaceRunTags(ctx, tx, id, update.Tags); err != nil {
		return Run{}, err
	}
	if err := tx.Commit(); err != nil {
		return Run{}, err
	}
	run.Tags = normalizeTags(update.Tags)
	return s.hydrateRun(ctx, run)
}

func (s *PostgresStore) StopActiveRun(ctx context.Context) (Run, error) {
	row := s.db.QueryRowContext(ctx, `
		WITH active AS (
			SELECT id
			FROM runs
			WHERE ended_at IS NULL AND status = 'recording'
			ORDER BY started_at DESC, id DESC
			LIMIT 1
		)
		UPDATE runs r
		SET ended_at = now(), status = 'finished'
		FROM active
		WHERE r.id = active.id
		RETURNING r.id, COALESCE(r.session_id, 0), r.mode, COALESCE(r.notes, ''),
			r.started_at, r.ended_at, r.calibration_snapshot
	`)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrNoActiveRun
	}
	if err != nil {
		return Run{}, err
	}
	return s.hydrateRun(ctx, run)
}

func (s *PostgresStore) ActiveRun(ctx context.Context) (Run, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, COALESCE(session_id, 0), mode, COALESCE(notes, ''), started_at, ended_at,
			calibration_snapshot
		FROM runs
		WHERE ended_at IS NULL AND status = 'recording'
		ORDER BY started_at DESC, id DESC
		LIMIT 1
	`)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrNoActiveRun
	}
	if err != nil {
		return Run{}, err
	}
	return s.hydrateRun(ctx, run)
}

func (s *PostgresStore) ListRuns(ctx context.Context, q RunQuery) ([]Run, int, error) {
	// Build the shared WHERE from the optional filters. Same predicates back the
	// COUNT (total across all pages) and the paged SELECT, so X-Total-Count is
	// consistent with the returned page.
	var where []string
	var args []interface{}
	add := func(clause string, val interface{}) {
		args = append(args, val)
		where = append(where, fmt.Sprintf(clause, len(args)))
	}
	if q.SessionID != 0 {
		add("r.session_id = $%d", q.SessionID)
	}
	if q.Mode != "" {
		add("r.mode = $%d", q.Mode)
	}
	if !q.From.IsZero() {
		add("r.started_at >= $%d", q.From)
	}
	if !q.To.IsZero() {
		add("r.started_at <= $%d", q.To)
	}
	if q.Tag != "" {
		add("EXISTS (SELECT 1 FROM run_tags t WHERE t.run_id = r.id AND t.tag = $%d)", q.Tag)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM runs r "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || q.Offset >= total {
		return []Run{}, total, nil
	}

	query := `
		SELECT r.id, COALESCE(r.session_id, 0), r.mode, COALESCE(r.notes, ''),
			r.started_at, r.ended_at, r.calibration_snapshot,
			COALESCE(r.max_power_w, 0), COALESCE(r.max_torque_nm, 0),
			COALESCE(r.rpm_at_max_power, 0), COALESCE(r.max_temp_c, 0),
			(SELECT COUNT(*) FROM telemetry_samples WHERE run_id = r.id),
			COALESCE((SELECT string_agg(tag, ',' ORDER BY tag) FROM run_tags WHERE run_id = r.id), '')
		FROM runs r
		` + whereSQL + `
		ORDER BY r.started_at DESC, r.id DESC`
	pageArgs := args
	if q.Limit > 0 {
		pageArgs = append(pageArgs, q.Limit)
		query += fmt.Sprintf(" LIMIT $%d", len(pageArgs))
	}
	if q.Offset > 0 {
		pageArgs = append(pageArgs, q.Offset)
		query += fmt.Sprintf(" OFFSET $%d", len(pageArgs))
	}

	rows, err := s.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	var runs []Run
	for rows.Next() {
		run, err := scanRunWithSamples(rows)
		if err != nil {
			return nil, 0, err
		}
		runs = append(runs, run)
	}
	return runs, total, rows.Err()
}

func (s *PostgresStore) AppendSample(ctx context.Context, sample TelemetrySample) (TelemetrySample, error) {
	if sample.RunID == 0 {
		run, err := s.ActiveRun(ctx)
		if err != nil {
			return TelemetrySample{}, err
		}
		sample.RunID = run.ID
	}
	if sample.TS.IsZero() {
		sample.TS = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
			INSERT INTO telemetry_samples (
				run_id, ts, rpm, torque_nm, power_w, temp_c, brake, throttle_act, mode,
				torque_engine_nm, rpm_engine
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`, sample.RunID, sample.TS, sample.RPM, sample.TorqueNm, sample.PowerW, sample.TempC,
		sample.Brake, sample.ThrottleAct, sample.Mode, sample.EngineTorqueNm, sample.EngineRPM)
	if err != nil {
		return TelemetrySample{}, err
	}
	if err := s.updateRunSummary(ctx, sample); err != nil {
		return TelemetrySample{}, err
	}
	return sample, nil
}

func (s *PostgresStore) ListRunsBySession(ctx context.Context, sessionID int64) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, COALESCE(r.session_id, 0), r.mode, COALESCE(r.notes, ''),
			r.started_at, r.ended_at, r.calibration_snapshot,
			COALESCE(r.max_power_w, 0), COALESCE(r.max_torque_nm, 0),
			COALESCE(r.rpm_at_max_power, 0), COALESCE(r.max_temp_c, 0),
			(SELECT COUNT(*) FROM telemetry_samples WHERE run_id = r.id),
			COALESCE((SELECT string_agg(tag, ',' ORDER BY tag) FROM run_tags WHERE run_id = r.id), '')
		FROM runs r
		WHERE r.session_id = $1
		ORDER BY r.started_at DESC, r.id DESC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var runs []Run
	for rows.Next() {
		run, err := scanRunWithSamples(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (s *PostgresStore) AppendSamples(ctx context.Context, samples []TelemetrySample) (int64, error) {
	if len(samples) == 0 {
		return 0, nil
	}
	runID := samples[0].RunID
	if runID == 0 {
		run, err := s.ActiveRun(ctx)
		if err != nil {
			return 0, err
		}
		runID = run.ID
	}
	now := time.Now().UTC()
	maxSample := TelemetrySample{
		RunID:    runID,
		PowerW:   samples[0].PowerW,
		RPM:      samples[0].RPM,
		TorqueNm: samples[0].TorqueNm,
		TempC:    samples[0].TempC,
	}
	for _, sample := range samples {
		if sample.PowerW > maxSample.PowerW {
			maxSample.PowerW = sample.PowerW
			maxSample.RPM = sample.RPM
		}
		if sample.TorqueNm > maxSample.TorqueNm {
			maxSample.TorqueNm = sample.TorqueNm
		}
		if sample.TempC > maxSample.TempC {
			maxSample.TempC = sample.TempC
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM runs WHERE id = $1)`, runID).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		return 0, ErrRunNotFound
	}
	for i := range samples {
		if samples[i].RunID != 0 && samples[i].RunID != runID {
			return 0, fmt.Errorf("mixed run_id in telemetry batch: first %d, row %d has %d", runID, i+1, samples[i].RunID)
		}
	}

	const cols = 11
	const maxRows = 5000
	for start := 0; start < len(samples); start += maxRows {
		end := start + maxRows
		if end > len(samples) {
			end = len(samples)
		}
		chunk := samples[start:end]
		args := make([]any, 0, len(chunk)*cols)
		var b strings.Builder
		b.WriteString("INSERT INTO telemetry_samples (run_id, ts, rpm, torque_nm, power_w, temp_c, brake, throttle_act, mode, torque_engine_nm, rpm_engine) VALUES ")
		for i, sample := range chunk {
			ts := sample.TS
			if ts.IsZero() {
				ts = now
			}
			if i > 0 {
				b.WriteByte(',')
			}
			base := i * cols
			fmt.Fprintf(&b, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10, base+11)
			args = append(args, runID, ts, sample.RPM, sample.TorqueNm, sample.PowerW, sample.TempC, sample.Brake, sample.ThrottleAct, sample.Mode, sample.EngineTorqueNm, sample.EngineRPM)
		}
		if _, err := tx.ExecContext(ctx, b.String(), args...); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE runs SET
			max_power_w = CASE WHEN max_power_w IS NULL OR $2 > max_power_w THEN $2 ELSE max_power_w END,
			rpm_at_max_power = CASE WHEN max_power_w IS NULL OR $2 > max_power_w THEN $3 ELSE rpm_at_max_power END,
			max_torque_nm = CASE WHEN max_torque_nm IS NULL OR $4 > max_torque_nm THEN $4 ELSE max_torque_nm END,
			max_temp_c = CASE WHEN max_temp_c IS NULL OR $5 > max_temp_c THEN $5 ELSE max_temp_c END
		WHERE id = $1
	`, runID, maxSample.PowerW, maxSample.RPM, maxSample.TorqueNm, maxSample.TempC); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return runID, nil
}

func (s *PostgresStore) ListSamples(ctx context.Context, runID int64) ([]TelemetrySample, error) {
	return s.ListSamplesDownsampled(ctx, runID, 0)
}

func (s *PostgresStore) ListSamplesDownsampled(ctx context.Context, runID int64, limit int) ([]TelemetrySample, error) {
	if exists, err := s.runExists(ctx, runID); err != nil {
		return nil, err
	} else if !exists {
		return nil, ErrRunNotFound
	}
	var (
		rows *sql.Rows
		err  error
	)
	if limit <= 0 {
		rows, err = s.db.QueryContext(ctx, `
			SELECT run_id, ts, COALESCE(rpm, 0), COALESCE(torque_nm, 0), COALESCE(power_w, 0),
				COALESCE(temp_c, 0), COALESCE(brake, 0), COALESCE(throttle_act, 0),
				COALESCE(mode, ''), COALESCE(torque_engine_nm, 0), COALESCE(rpm_engine, 0)
			FROM telemetry_samples
			WHERE run_id = $1
			ORDER BY ts ASC
		`, runID)
	} else {
		// Stride the rows in the database (stride = ceil(total/limit)) so the host
		// only receives ~limit samples instead of the whole run. Postgres evaluates
		// the window and WHERE server-side; the divisor is >= 1 whenever a row is
		// produced (total >= 1, limit >= 1), so there is no division by zero.
		rows, err = s.db.QueryContext(ctx, `
			WITH ordered AS (
				SELECT run_id, ts, rpm, torque_nm, power_w, temp_c, brake, throttle_act,
					mode, torque_engine_nm, rpm_engine,
					row_number() OVER (ORDER BY ts ASC) - 1 AS rn,
					count(*) OVER () AS total
				FROM telemetry_samples
				WHERE run_id = $1
			)
			SELECT run_id, ts, COALESCE(rpm, 0), COALESCE(torque_nm, 0), COALESCE(power_w, 0),
				COALESCE(temp_c, 0), COALESCE(brake, 0), COALESCE(throttle_act, 0),
				COALESCE(mode, ''), COALESCE(torque_engine_nm, 0), COALESCE(rpm_engine, 0)
			FROM ordered
			WHERE rn % ((total + $2 - 1) / $2) = 0 OR rn = total - 1
			ORDER BY ts ASC
		`, runID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var samples []TelemetrySample
	for rows.Next() {
		var sample TelemetrySample
		if err := rows.Scan(
			&sample.RunID,
			&sample.TS,
			&sample.RPM,
			&sample.TorqueNm,
			&sample.PowerW,
			&sample.TempC,
			&sample.Brake,
			&sample.ThrottleAct,
			&sample.Mode,
			&sample.EngineTorqueNm,
			&sample.EngineRPM,
		); err != nil {
			return nil, err
		}
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}

func (s *PostgresStore) WriteSamplesCSV(ctx context.Context, runID int64, w io.Writer) error {
	if exists, err := s.runExists(ctx, runID); err != nil {
		return err
	} else if !exists {
		return ErrRunNotFound
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT ts, COALESCE(rpm, 0), COALESCE(torque_nm, 0), COALESCE(power_w, 0),
			COALESCE(temp_c, 0), COALESCE(brake, 0), COALESCE(throttle_act, 0),
			COALESCE(mode, ''), COALESCE(torque_engine_nm, 0), COALESCE(rpm_engine, 0)
		FROM telemetry_samples
		WHERE run_id = $1
		ORDER BY ts ASC
	`, runID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"ts", "rpm", "torque_Nm", "power_W", "temp_C", "brake", "throttle_act", "mode", "torque_engine_Nm", "rpm_engine"}); err != nil {
		return err
	}
	for rows.Next() {
		var sample TelemetrySample
		if err := rows.Scan(
			&sample.TS,
			&sample.RPM,
			&sample.TorqueNm,
			&sample.PowerW,
			&sample.TempC,
			&sample.Brake,
			&sample.ThrottleAct,
			&sample.Mode,
			&sample.EngineTorqueNm,
			&sample.EngineRPM,
		); err != nil {
			return err
		}
		if err := cw.Write([]string{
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
		}); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

func (s *PostgresStore) WriteSamplesParquet(ctx context.Context, runID int64, w io.Writer) error {
	samples, err := s.ListSamples(ctx, runID)
	if err != nil {
		return err
	}
	return writeSamplesParquet(samples, w)
}

func (s *PostgresStore) CreateAttachment(ctx context.Context, attachment Attachment) (Attachment, error) {
	attachment.EntityType = strings.ToLower(strings.TrimSpace(attachment.EntityType))
	attachment.EntityID = strings.TrimSpace(attachment.EntityID)
	attachment.Filename = strings.TrimSpace(attachment.Filename)
	if attachment.EntityType == "" || attachment.EntityID == "" || attachment.Filename == "" {
		return Attachment{}, fmt.Errorf("attachment entity_type, entity_id and filename are required")
	}
	if attachment.ContentType == "" {
		attachment.ContentType = "application/octet-stream"
	}
	attachment.SizeBytes = int64(len(attachment.Data))
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO attachments (
			entity_type, entity_id, filename, content_type, size_bytes, data, actor, notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, entity_type, entity_id, filename, content_type, size_bytes, data,
			uploaded_at, COALESCE(actor, ''), COALESCE(notes, '')
	`, attachment.EntityType, attachment.EntityID, attachment.Filename, attachment.ContentType,
		attachment.SizeBytes, attachment.Data, attachment.Actor, attachment.Notes)
	return scanAttachment(row, true)
}

func (s *PostgresStore) ListAttachments(ctx context.Context, entityType string, entityID string) ([]Attachment, error) {
	entityType = strings.ToLower(strings.TrimSpace(entityType))
	entityID = strings.TrimSpace(entityID)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, entity_type, entity_id, filename, content_type, size_bytes, NULL::bytea,
			uploaded_at, COALESCE(actor, ''), COALESCE(notes, '')
		FROM attachments
		WHERE ($1 = '' OR entity_type = $1)
			AND ($2 = '' OR entity_id = $2)
		ORDER BY uploaded_at DESC, id DESC
	`, entityType, entityID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var attachments []Attachment
	for rows.Next() {
		attachment, err := scanAttachment(rows, false)
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, attachment)
	}
	return attachments, rows.Err()
}

func (s *PostgresStore) GetAttachment(ctx context.Context, id int64) (Attachment, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, entity_type, entity_id, filename, content_type, size_bytes, data,
			uploaded_at, COALESCE(actor, ''), COALESCE(notes, '')
		FROM attachments
		WHERE id = $1
	`, id)
	attachment, err := scanAttachment(row, true)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrReferenceNotFound
	}
	return attachment, err
}

func (s *PostgresStore) sampleCount(ctx context.Context, runID int64) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM telemetry_samples WHERE run_id = $1`, runID).Scan(&count)
	return count, err
}

func (s *PostgresStore) hydrateRun(ctx context.Context, run Run) (Run, error) {
	var err error
	run.Tags, err = s.runTags(ctx, run.ID)
	if err != nil {
		return Run{}, err
	}
	run.Samples, err = s.sampleCount(ctx, run.ID)
	if err != nil {
		return Run{}, err
	}
	run.Summary, err = s.runSummary(ctx, run.ID)
	return run, err
}

func (s *PostgresStore) runSummary(ctx context.Context, runID int64) (RunSummary, error) {
	var summary RunSummary
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(max_power_w, 0), COALESCE(max_torque_nm, 0),
			COALESCE(rpm_at_max_power, 0), COALESCE(max_temp_c, 0)
		FROM runs
		WHERE id = $1
	`, runID).Scan(
		&summary.MaxPowerW,
		&summary.MaxTorqueNm,
		&summary.RPMAtMaxPower,
		&summary.MaxTempC,
	)
	return summary, err
}

func (s *PostgresStore) updateRunSummary(ctx context.Context, sample TelemetrySample) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE runs
		SET max_power_w = CASE
				WHEN max_power_w IS NULL OR $2 > max_power_w THEN $2
				ELSE max_power_w
			END,
			rpm_at_max_power = CASE
				WHEN max_power_w IS NULL OR $2 > max_power_w THEN $3
				ELSE rpm_at_max_power
			END,
			max_torque_nm = CASE
				WHEN max_torque_nm IS NULL OR $4 > max_torque_nm THEN $4
				ELSE max_torque_nm
			END,
			max_temp_c = CASE
				WHEN max_temp_c IS NULL OR $5 > max_temp_c THEN $5
				ELSE max_temp_c
			END
		WHERE id = $1
	`, sample.RunID, sample.PowerW, sample.RPM, sample.TorqueNm, sample.TempC)
	return err
}

func (s *PostgresStore) runTags(ctx context.Context, runID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT tag
		FROM run_tags
		WHERE run_id = $1
		ORDER BY tag ASC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var tags []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (s *PostgresStore) runExists(ctx context.Context, runID int64) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM runs WHERE id = $1)`, runID).Scan(&exists)
	return exists, err
}

type txRunner interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func replaceRunTags(ctx context.Context, tx txRunner, runID int64, tags []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM run_tags WHERE run_id = $1`, runID); err != nil {
		return err
	}
	for _, tag := range normalizeTags(tags) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO run_tags (run_id, tag)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, runID, tag); err != nil {
			return err
		}
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSession(row rowScanner) (Session, error) {
	var session Session
	if err := row.Scan(
		&session.ID,
		&session.Title,
		&session.KartID,
		&session.EngineID,
		&session.DriverID,
		&session.ConditionID,
		&session.Notes,
		&session.StartedAt,
		&session.Runs,
	); err != nil {
		return Session{}, err
	}
	return session, nil
}

func scanKart(row rowScanner) (Kart, error) {
	var kart Kart
	if err := row.Scan(&kart.ID, &kart.Name, &kart.Chassis, &kart.Notes, &kart.CreatedAt); err != nil {
		return Kart{}, err
	}
	return kart, nil
}

func scanEngine(row rowScanner) (Engine, error) {
	var engine Engine
	if err := row.Scan(
		&engine.ID,
		&engine.Name,
		&engine.Model,
		&engine.SerialNo,
		&engine.Notes,
		&engine.CreatedAt,
		&engine.EngineClass,
		&engine.ReferenceID,
		&engine.RPMLimit,
	); err != nil {
		return Engine{}, err
	}
	return engine, nil
}

func scanDriver(row rowScanner) (Driver, error) {
	var driver Driver
	if err := row.Scan(&driver.ID, &driver.Name, &driver.Notes, &driver.CreatedAt); err != nil {
		return Driver{}, err
	}
	return driver, nil
}

func scanCondition(row rowScanner) (Condition, error) {
	var condition Condition
	if err := row.Scan(
		&condition.ID,
		&condition.Name,
		&condition.AirTempC,
		&condition.HumidityPct,
		&condition.PressureHPA,
		&condition.Notes,
		&condition.CreatedAt,
	); err != nil {
		return Condition{}, err
	}
	return condition, nil
}

func scanDevice(row rowScanner) (DeviceStatus, error) {
	var device DeviceStatus
	var lastSeen sql.NullTime
	var payload []byte
	if err := row.Scan(
		&device.ID,
		&device.StandID,
		&device.Kind,
		&device.Status,
		&device.Firmware,
		&device.Contract,
		&lastSeen,
		&device.LatencyMS,
		&payload,
		&device.UpdatedAt,
	); err != nil {
		return DeviceStatus{}, err
	}
	if lastSeen.Valid {
		device.LastSeen = &lastSeen.Time
	}
	device.Payload = map[string]any{}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &device.Payload); err != nil {
			return DeviceStatus{}, err
		}
	}
	return device, nil
}

func scanCalibration(row rowScanner) (Calibration, error) {
	var calibration Calibration
	var params []byte
	if err := row.Scan(
		&calibration.ID,
		&calibration.StandID,
		&calibration.Kind,
		&calibration.Version,
		&calibration.Active,
		&params,
		&calibration.Notes,
		&calibration.CreatedAt,
	); err != nil {
		return Calibration{}, err
	}
	calibration.Params = map[string]any{}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &calibration.Params); err != nil {
			return Calibration{}, err
		}
	}
	return calibration, nil
}

func scanAuditEvent(row rowScanner) (AuditEvent, error) {
	var event AuditEvent
	var payload []byte
	if err := row.Scan(
		&event.ID,
		&event.TS,
		&event.Actor,
		&event.Action,
		&event.EntityType,
		&event.EntityID,
		&payload,
	); err != nil {
		return AuditEvent{}, err
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &event.Payload); err != nil {
			return AuditEvent{}, err
		}
	}
	return event, nil
}

func scanRecommendation(row rowScanner) (Recommendation, error) {
	var rec Recommendation
	var payload []byte
	if err := row.Scan(
		&rec.ID,
		&rec.RunID,
		&rec.Code,
		&rec.Severity,
		&rec.Title,
		&rec.Explanation,
		&rec.Rank,
		&rec.RulesVersion,
		&payload,
		&rec.GeneratedAt,
	); err != nil {
		return Recommendation{}, err
	}
	rec.Payload = map[string]any{}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &rec.Payload); err != nil {
			return Recommendation{}, err
		}
	}
	return rec, nil
}

func scanAttachment(row rowScanner, includeData bool) (Attachment, error) {
	var attachment Attachment
	var data []byte
	if err := row.Scan(
		&attachment.ID,
		&attachment.EntityType,
		&attachment.EntityID,
		&attachment.Filename,
		&attachment.ContentType,
		&attachment.SizeBytes,
		&data,
		&attachment.UploadedAt,
		&attachment.Actor,
		&attachment.Notes,
	); err != nil {
		return Attachment{}, err
	}
	if includeData {
		attachment.Data = data
	}
	return attachment, nil
}

func scanRun(row rowScanner) (Run, error) {
	var run Run
	var endedAt sql.NullTime
	var calibrationSnapshot []byte
	if err := row.Scan(
		&run.ID,
		&run.SessionID,
		&run.Mode,
		&run.Notes,
		&run.StartedAt,
		&endedAt,
		&calibrationSnapshot,
	); err != nil {
		return Run{}, err
	}
	if endedAt.Valid {
		run.EndedAt = &endedAt.Time
	}
	if err := json.Unmarshal(calibrationSnapshot, &run.Calibrations); err != nil {
		return Run{}, err
	}
	return run, nil
}

func scanRunWithSamples(row rowScanner) (Run, error) {
	var run Run
	var endedAt sql.NullTime
	var calibrationSnapshot []byte
	var tags string
	if err := row.Scan(
		&run.ID,
		&run.SessionID,
		&run.Mode,
		&run.Notes,
		&run.StartedAt,
		&endedAt,
		&calibrationSnapshot,
		&run.Summary.MaxPowerW,
		&run.Summary.MaxTorqueNm,
		&run.Summary.RPMAtMaxPower,
		&run.Summary.MaxTempC,
		&run.Samples,
		&tags,
	); err != nil {
		return Run{}, err
	}
	if endedAt.Valid {
		run.EndedAt = &endedAt.Time
	}
	if err := json.Unmarshal(calibrationSnapshot, &run.Calibrations); err != nil {
		return Run{}, err
	}
	run.Tags = splitTags(tags)
	return run, nil
}

func splitTags(raw string) []string {
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
}

func nullInt64(value int64) sql.NullInt64 {
	return sql.NullInt64{Int64: value, Valid: value != 0}
}

func nullInt(value int) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(value), Valid: value != 0}
}

func nullString(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

func nullTimePtr(value *time.Time) sql.NullTime {
	if value == nil || value.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *value, Valid: true}
}

func FormatPostgresURL(host string, port int, user, password, dbname string) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, password, host, strconv.Itoa(port), dbname)
}

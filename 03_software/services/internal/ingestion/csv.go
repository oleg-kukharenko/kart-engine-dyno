// SPDX-License-Identifier: Apache-2.0

package ingestion

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

func ParseTelemetryCSV(r io.Reader, fallbackRunID int64, fallbackStart time.Time) ([]store.TelemetrySample, error) {
	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read csv header: %w", err)
	}
	index := headerIndex(header)
	required := []string{"rpm", "torque_nm", "power_w", "temp_c"}
	for _, key := range required {
		if _, ok := index[key]; !ok {
			return nil, fmt.Errorf("csv missing required column %q", key)
		}
	}
	if fallbackStart.IsZero() {
		fallbackStart = time.Now().UTC()
	}

	var samples []store.TelemetrySample
	for rowNum := 2; ; rowNum++ {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read csv row %d: %w", rowNum, err)
		}
		if emptyRow(row) {
			continue
		}
		sample := store.TelemetrySample{
			RunID: fallbackRunID,
			TS:    fallbackStart.Add(time.Duration(len(samples)) * 20 * time.Millisecond),
		}
		if col, ok := index["run_id"]; ok && strings.TrimSpace(valueAt(row, col)) != "" {
			sample.RunID, err = parseInt(valueAt(row, col), rowNum, "run_id")
			if err != nil {
				return nil, err
			}
		}
		if col, ok := index["ts"]; ok && strings.TrimSpace(valueAt(row, col)) != "" {
			sample.TS, err = parseTime(valueAt(row, col), rowNum)
			if err != nil {
				return nil, err
			}
		}
		if sample.RPM, err = parseFloat(valueAt(row, index["rpm"]), rowNum, "rpm"); err != nil {
			return nil, err
		}
		if sample.TorqueNm, err = parseFloat(valueAt(row, index["torque_nm"]), rowNum, "torque_nm"); err != nil {
			return nil, err
		}
		if sample.PowerW, err = parseFloat(valueAt(row, index["power_w"]), rowNum, "power_w"); err != nil {
			return nil, err
		}
		if sample.TempC, err = parseFloat(valueAt(row, index["temp_c"]), rowNum, "temp_c"); err != nil {
			return nil, err
		}
		if col, ok := index["brake"]; ok {
			if sample.Brake, err = parseOptionalFloat(valueAt(row, col), rowNum, "brake"); err != nil {
				return nil, err
			}
		}
		if col, ok := index["throttle_act"]; ok {
			if sample.ThrottleAct, err = parseOptionalFloat(valueAt(row, col), rowNum, "throttle_act"); err != nil {
				return nil, err
			}
		}
		if col, ok := index["mode"]; ok {
			sample.Mode = strings.TrimSpace(valueAt(row, col))
		}
		if col, ok := index["torque_engine_nm"]; ok {
			if sample.EngineTorqueNm, err = parseOptionalFloat(valueAt(row, col), rowNum, "torque_engine_nm"); err != nil {
				return nil, err
			}
		}
		if col, ok := index["rpm_engine"]; ok {
			if sample.EngineRPM, err = parseOptionalFloat(valueAt(row, col), rowNum, "rpm_engine"); err != nil {
				return nil, err
			}
		}
		samples = append(samples, sample)
	}
	if len(samples) == 0 {
		return nil, fmt.Errorf("csv contains no samples")
	}
	return samples, nil
}

// parseOptionalFloat treats an empty cell as zero but rejects a malformed
// non-empty value instead of silently zeroing it.
func parseOptionalFloat(value string, rowNum int, field string) (float64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	return parseFloat(value, rowNum, field)
}

func headerIndex(header []string) map[string]int {
	index := make(map[string]int, len(header))
	for i, name := range header {
		// First occurrence wins so a duplicated column name is deterministic
		// rather than silently taking the last one.
		if key := normalizeColumn(name); key != "" {
			if _, exists := index[key]; !exists {
				index[key] = i
			}
		}
	}
	return index
}

func normalizeColumn(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "-", "_")
	name = strings.ReplaceAll(name, " ", "_")
	switch name {
	case "time", "timestamp", "datetime":
		return "ts"
	case "torque", "torque_nm", "torque_nm_":
		return "torque_nm"
	case "power", "power_w":
		return "power_w"
	case "temp", "temperature", "temp_c":
		return "temp_c"
	case "throttle", "throttle_actual":
		return "throttle_act"
	case "torque_engine", "torque_engine_nm", "engine_torque", "engine_torque_nm":
		return "torque_engine_nm"
	case "engine_rpm", "rpm_engine":
		return "rpm_engine"
	default:
		return name
	}
}

func emptyRow(row []string) bool {
	for _, value := range row {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func valueAt(row []string, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return row[col]
}

func parseFloat(raw string, row int, col string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, fmt.Errorf("row %d column %s: invalid number %q", row, col, raw)
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("row %d column %s: non-finite number %q", row, col, raw)
	}
	return value, nil
}

func parseInt(raw string, row int, col string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("row %d column %s: invalid integer %q", row, col, raw)
	}
	return value, nil
}

func parseTime(raw string, row int) (time.Time, error) {
	value := strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("row %d column ts: invalid timestamp %q", row, raw)
}

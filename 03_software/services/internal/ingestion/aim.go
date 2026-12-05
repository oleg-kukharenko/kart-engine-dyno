// SPDX-License-Identifier: Apache-2.0

package ingestion

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

// ParseAiMCSV parses an AiM RaceStudio / MyChron CSV export into telemetry
// samples. These exports carry a quoted metadata block, then a channel-name row
// (first column "Time"), an optional units row, then time-series data where the
// first column is a relative time in seconds. RPM is required; temperature is
// mapped when present. Torque and power are not logged by these devices and stay
// zero, so imported logger data can be overlaid with dyno runs for comparison.
func ParseAiMCSV(r io.Reader, runID int64, start time.Time) ([]store.TelemetrySample, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	var rows [][]string
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read aim csv: %w", err)
		}
		rows = append(rows, row)
	}

	headerRow := -1
	for i, row := range rows {
		if len(row) >= 2 && isTimeHeader(valueAt(row, 0)) && rowHasRPMChannel(row) {
			headerRow = i
			break
		}
	}
	if headerRow < 0 {
		return nil, fmt.Errorf("aim csv: channel header row not found")
	}

	channels := rows[headerRow]
	colTime, colRPM, colTemp := 0, -1, -1
	for i, name := range channels {
		switch classifyChannel(name) {
		case channelTime:
			colTime = i
		case channelRPM:
			if colRPM < 0 {
				colRPM = i
			}
		case channelTemp:
			if colTemp < 0 {
				colTemp = i
			}
		}
	}
	if colRPM < 0 {
		return nil, fmt.Errorf("aim csv: no RPM channel found in header")
	}

	dataStart := headerRow + 1
	// Skip a units row (e.g. "s","rpm","C") when the time cell is not numeric.
	if dataStart < len(rows) && !isFloat(valueAt(rows[dataStart], colTime)) {
		dataStart++
	}
	if start.IsZero() {
		start = time.Now().UTC()
	}

	var samples []store.TelemetrySample
	for rowNum := dataStart; rowNum < len(rows); rowNum++ {
		row := rows[rowNum]
		if emptyRow(row) {
			continue
		}
		timeRaw := strings.TrimSpace(valueAt(row, colTime))
		if timeRaw == "" {
			continue
		}
		seconds, err := strconv.ParseFloat(timeRaw, 64)
		if err != nil {
			return nil, fmt.Errorf("aim csv row %d: invalid time %q", rowNum+1, timeRaw)
		}
		rpm, err := parseFloat(valueAt(row, colRPM), rowNum+1, "rpm")
		if err != nil {
			return nil, err
		}
		sample := store.TelemetrySample{
			RunID: runID,
			TS:    start.Add(time.Duration(seconds * float64(time.Second))),
			RPM:   rpm,
		}
		if colTemp >= 0 {
			if value, err := strconv.ParseFloat(strings.TrimSpace(valueAt(row, colTemp)), 64); err == nil {
				sample.TempC = value
			}
		}
		samples = append(samples, sample)
	}
	if len(samples) == 0 {
		return nil, fmt.Errorf("aim csv contains no samples")
	}
	return samples, nil
}

type channelKind int

const (
	channelOther channelKind = iota
	channelTime
	channelRPM
	channelTemp
)

func classifyChannel(name string) channelKind {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case n == "time":
		return channelTime
	case strings.Contains(n, "rpm") || strings.Contains(n, "engine speed") || strings.Contains(n, "engine_speed"):
		return channelRPM
	case strings.Contains(n, "temp") || n == "cht" || n == "egt":
		return channelTemp
	default:
		return channelOther
	}
}

func isTimeHeader(cell string) bool {
	return strings.EqualFold(strings.TrimSpace(cell), "time")
}

func rowHasRPMChannel(row []string) bool {
	for _, cell := range row {
		if classifyChannel(cell) == channelRPM {
			return true
		}
	}
	return false
}

func isFloat(raw string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	return err == nil
}

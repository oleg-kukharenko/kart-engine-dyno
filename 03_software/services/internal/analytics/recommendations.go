// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

// rulesData is the canonical per-run recommendation rule set. Go owns the
// analytics rules outright (ADR-0013); this embedded JSON is the single source.
//
//go:embed rules.json
var rulesData []byte

var activeRules = mustLoadRules(rulesData)

// RulesVersion is the version of the active embedded rule set.
var RulesVersion = activeRules.Version

type ruleCondition struct {
	Feature string  `json:"feature"`
	Op      string  `json:"op"`
	Value   float64 `json:"value"`
}

type ruleDef struct {
	Code        string          `json:"code"`
	Severity    string          `json:"severity"`
	Rank        int             `json:"rank"`
	When        []ruleCondition `json:"when"`
	Title       string          `json:"title"`
	Explanation string          `json:"explanation"`
}

type ruleSet struct {
	Version  string    `json:"version"`
	Rules    []ruleDef `json:"rules"`
	Fallback ruleDef   `json:"fallback"`
}

func mustLoadRules(data []byte) ruleSet {
	var rs ruleSet
	if err := json.Unmarshal(data, &rs); err != nil {
		panic(fmt.Sprintf("analytics: invalid embedded rules.json: %v", err))
	}
	if rs.Version == "" {
		panic("analytics: embedded rules.json has no version")
	}
	return rs
}

type Recommendation struct {
	Code         string    `json:"code"`
	Severity     string    `json:"severity"`
	Title        string    `json:"title"`
	Explanation  string    `json:"explanation"`
	Rank         int       `json:"rank"`
	RulesVersion string    `json:"rules_version"`
	GeneratedAt  time.Time `json:"generated_at,omitempty"`
}

// MarshalJSON omits generated_at when it is the zero time (an on-the-fly
// recommendation that was never persisted) instead of emitting "0001-01-01".
func (r Recommendation) MarshalJSON() ([]byte, error) {
	out := struct {
		Code         string     `json:"code"`
		Severity     string     `json:"severity"`
		Title        string     `json:"title"`
		Explanation  string     `json:"explanation"`
		Rank         int        `json:"rank"`
		RulesVersion string     `json:"rules_version"`
		GeneratedAt  *time.Time `json:"generated_at,omitempty"`
	}{r.Code, r.Severity, r.Title, r.Explanation, r.Rank, r.RulesVersion, nil}
	if !r.GeneratedAt.IsZero() {
		t := r.GeneratedAt
		out.GeneratedAt = &t
	}
	return json.Marshal(out)
}

// Recommendations evaluates the shared deterministic rule set over a run's
// telemetry samples. The run argument is kept for call-site compatibility;
// features are derived from samples to stay in lockstep with the Python engine.
func Recommendations(_ store.Run, samples []store.TelemetrySample) []Recommendation {
	return evaluateRules(extractRunFeatures(samples), activeRules)
}

func evaluateRules(features runFeatures, rs ruleSet) []Recommendation {
	var out []Recommendation
	for _, rule := range rs.Rules {
		if matchesAll(rule.When, features.values) {
			out = append(out, toRecommendation(rule, features.values, rs.Version))
		}
	}
	if len(out) == 0 {
		out = append(out, toRecommendation(rs.Fallback, features.values, rs.Version))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rank != out[j].Rank {
			return out[i].Rank < out[j].Rank
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func matchesAll(conditions []ruleCondition, features map[string]float64) bool {
	for _, condition := range conditions {
		if !matchCondition(condition, features) {
			return false
		}
	}
	return true
}

func matchCondition(condition ruleCondition, features map[string]float64) bool {
	value, ok := features[condition.Feature]
	if !ok {
		panic(fmt.Sprintf("analytics: unknown rule feature %q", condition.Feature))
	}
	switch condition.Op {
	case "eq":
		return value == condition.Value
	case "gt":
		return value > condition.Value
	case "gte":
		return value >= condition.Value
	case "lt":
		return value < condition.Value
	case "lte":
		return value <= condition.Value
	default:
		panic(fmt.Sprintf("analytics: unsupported rule operator %q", condition.Op))
	}
}

func toRecommendation(rule ruleDef, features map[string]float64, version string) Recommendation {
	return Recommendation{
		Code:         rule.Code,
		Severity:     rule.Severity,
		Title:        rule.Title,
		Explanation:  renderExplanation(rule.Explanation, features),
		Rank:         rule.Rank,
		RulesVersion: version,
	}
}

// placeholderRe matches Python str.format fields used in rule explanations:
// {feature} or {feature:.Nf}. Only the float precision spec is supported, which
// is all the canonical rules use.
var placeholderRe = regexp.MustCompile(`\{([a-z_]+)(?::(\.[0-9]+f))?\}`)

func renderExplanation(template string, features map[string]float64) string {
	return placeholderRe.ReplaceAllStringFunc(template, func(match string) string {
		parts := placeholderRe.FindStringSubmatch(match)
		name := parts[1]
		value, ok := features[name]
		if !ok {
			panic(fmt.Sprintf("analytics: unknown explanation feature %q", name))
		}
		spec := parts[2]
		if spec == "" {
			return strconv.FormatFloat(value, 'f', -1, 64)
		}
		precision, err := strconv.Atoi(spec[1 : len(spec)-1]) // strip leading '.' and trailing 'f'
		if err != nil {
			panic(fmt.Sprintf("analytics: bad explanation format spec %q", spec))
		}
		return strconv.FormatFloat(value, 'f', precision, 64)
	})
}

func ToStore(runID int64, recommendations []Recommendation) []store.Recommendation {
	out := make([]store.Recommendation, 0, len(recommendations))
	for _, rec := range recommendations {
		out = append(out, store.Recommendation{
			RunID:        runID,
			Code:         rec.Code,
			Severity:     rec.Severity,
			Title:        rec.Title,
			Explanation:  rec.Explanation,
			Rank:         rec.Rank,
			RulesVersion: rec.RulesVersion,
			Payload:      map[string]any{},
			GeneratedAt:  rec.GeneratedAt,
		})
	}
	return out
}

func FromStore(recommendations []store.Recommendation) []Recommendation {
	out := make([]Recommendation, 0, len(recommendations))
	for _, rec := range recommendations {
		out = append(out, Recommendation{
			Code:         rec.Code,
			Severity:     rec.Severity,
			Title:        rec.Title,
			Explanation:  rec.Explanation,
			Rank:         rec.Rank,
			RulesVersion: rec.RulesVersion,
			GeneratedAt:  rec.GeneratedAt,
		})
	}
	return out
}

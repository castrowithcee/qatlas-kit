package docker

import (
	"strings"
	"time"
)

// Limits on the health check results in Details.
const (
	// MaxHealthOutputBytes bounds the output of one HealthResult; a longer output is cut at a character
	// boundary and marked Truncated.
	MaxHealthOutputBytes = 4 << 10
	// MaxHealthResults bounds HealthCheck.Results; of more, the latest are kept.
	MaxHealthResults = 5
)

// HealthCheck is the health check of a container: its definition and its latest results. Test and the
// results' Output come from the container and its image, are not masked and can hold passwords after the
// Engine resolved variables; a caller masks them before it shows them.
type HealthCheck struct {
	// Test is the command as the Engine stores it, such as ["CMD-SHELL", "curl -f http://localhost/"].
	Test []string
	// Interval, Timeout, StartPeriod and StartInterval are zero if the Engine's default applies.
	// StartInterval needs API version 1.44 and is zero below it.
	Interval, Timeout, StartPeriod, StartInterval time.Duration
	Retries                                       int
	// FailingStreak is the number of consecutive failures.
	FailingStreak int
	// Results are the latest results, oldest first, at most MaxHealthResults; empty before the first run.
	Results []HealthResult
}

// HealthResult is one run of a health check. Start and End are zero if the Engine reports none or an
// invalid time.
type HealthResult struct {
	Start, End time.Time
	ExitCode   int
	Output     string
	Truncated  bool
}

type healthConfig struct {
	Test          []string `json:"Test"`
	Interval      int64    `json:"Interval"`
	Timeout       int64    `json:"Timeout"`
	StartPeriod   int64    `json:"StartPeriod"`
	StartInterval int64    `json:"StartInterval"`
	Retries       int      `json:"Retries"`
}

type healthLogEntry struct {
	Start    string `json:"Start"`
	End      string `json:"End"`
	ExitCode int    `json:"ExitCode"`
	Output   string `json:"Output"`
}

// healthCheck maps the answer. The presence comes from the configuration because State.Health is missing
// before the first run.
func (a *inspectAnswer) healthCheck() *HealthCheck {
	cfg := a.Config.Healthcheck
	if cfg == nil || len(cfg.Test) == 0 || cfg.Test[0] == "NONE" {
		return nil
	}
	h := &HealthCheck{
		Test:          append([]string(nil), cfg.Test...),
		Interval:      time.Duration(cfg.Interval),
		Timeout:       time.Duration(cfg.Timeout),
		StartPeriod:   time.Duration(cfg.StartPeriod),
		StartInterval: time.Duration(cfg.StartInterval),
		Retries:       cfg.Retries,
		Results:       []HealthResult{},
	}
	if a.State.Health == nil {
		return h
	}
	h.FailingStreak = a.State.Health.FailingStreak
	log := a.State.Health.Log
	if len(log) > MaxHealthResults {
		log = log[len(log)-MaxHealthResults:]
	}
	for _, e := range log {
		out, cut := cutAtRune(strings.ToValidUTF8(e.Output, "�"), MaxHealthOutputBytes)
		r := HealthResult{ExitCode: e.ExitCode, Output: out, Truncated: cut}
		r.Start, _ = time.Parse(time.RFC3339Nano, e.Start)
		r.End, _ = time.Parse(time.RFC3339Nano, e.End)
		h.Results = append(h.Results, r)
	}
	return h
}

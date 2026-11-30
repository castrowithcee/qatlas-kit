//go:build linux || darwin

package docker

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
)

func healthBody(config, health string) string {
	h := ""
	if health != "" {
		h = `,"Health":` + health
	}
	return `{"Id":"hhhhhhhhhhhh","Name":"/probe","State":{"Status":"running"` + h + `},"Config":{` + config + `}}`
}

func inspectHealth(t *testing.T, body string) (Details, error) {
	t.Helper()
	c := newFake(t, map[string]http.HandlerFunc{"/containers/probe/json": jsonHandler(body)}).client(t)
	return c.Inspect(context.Background(), "probe")
}

func logEntry(start, end string, code int, out string) string {
	return fmt.Sprintf(`{"Start":%q,"End":%q,"ExitCode":%d,"Output":%q}`, start, end, code, out)
}

func TestHealthCheckAbsent(t *testing.T) {
	for name, body := range map[string]string{
		"no config":  healthBody(``, ``),
		"null":       healthBody(`"Healthcheck":null`, ``),
		"empty test": healthBody(`"Healthcheck":{}`, ``),
		"none":       healthBody(`"Healthcheck":{"Test":["NONE"]}`, `{"Status":"none"}`),
		"state only": healthBody(``, `{"Status":"healthy"}`),
	} {
		d, err := inspectHealth(t, body)
		if err != nil || d.HealthCheck != nil {
			t.Errorf("%s: HealthCheck = %+v, %v, want nil", name, d.HealthCheck, err)
		}
	}
}

func TestHealthCheckWithoutResults(t *testing.T) {
	d, err := inspectHealth(t, healthBody(`"Healthcheck":{"Test":["CMD","true"]}`, ``))
	if err != nil {
		t.Fatal(err)
	}
	want := &HealthCheck{Test: []string{"CMD", "true"}, Results: []HealthResult{}}
	if !reflect.DeepEqual(d.HealthCheck, want) {
		t.Errorf("HealthCheck = %+v, want %+v", d.HealthCheck, want)
	}
	d, err = inspectHealth(t, healthBody(`"Healthcheck":{"Test":["CMD","true"]}`, `{"Status":"starting","FailingStreak":0,"Log":null}`))
	if err != nil || d.HealthCheck == nil || d.HealthCheck.Results == nil || len(d.HealthCheck.Results) != 0 {
		t.Errorf("starting: HealthCheck = %+v, %v", d.HealthCheck, err)
	}
}

func TestHealthCheckFields(t *testing.T) {
	config := fmt.Sprintf(`"Healthcheck":{"Test":["CMD-SHELL","login --password %s"],"Interval":30000000000,"Timeout":5000000000,"StartPeriod":60000000000,"StartInterval":2000000000,"Retries":4}`, "example-password")
	health := `{"Status":"unhealthy","FailingStreak":2,"Log":[` +
		logEntry("2026-01-02T03:04:05.5Z", "2026-01-02T03:04:06Z", 1, "failed\n") + `]}`
	d, err := inspectHealth(t, healthBody(config, health))
	if err != nil {
		t.Fatal(err)
	}
	h := d.HealthCheck
	if h == nil || !reflect.DeepEqual(h.Test, []string{"CMD-SHELL", "login --password example-password"}) ||
		h.Interval != 30*time.Second || h.Timeout != 5*time.Second || h.StartPeriod != time.Minute ||
		h.StartInterval != 2*time.Second || h.Retries != 4 || h.FailingStreak != 2 || len(h.Results) != 1 {
		t.Fatalf("HealthCheck = %+v", h)
	}
	r := h.Results[0]
	if r.ExitCode != 1 || r.Output != "failed\n" || r.Truncated ||
		!r.Start.Equal(time.Date(2026, 1, 2, 3, 4, 5, 500_000_000, time.UTC)) || !r.End.Equal(r.Start.Add(500*time.Millisecond)) {
		t.Errorf("result = %+v", r)
	}
}

func TestHealthResultsKeepLatest(t *testing.T) {
	var entries []string
	for i := 1; i <= MaxHealthResults+3; i++ {
		entries = append(entries, logEntry("2026-01-02T03:04:05Z", "2026-01-02T03:04:06Z", i, ""))
	}
	d, err := inspectHealth(t, healthBody(`"Healthcheck":{"Test":["CMD","true"]}`, `{"Status":"healthy","Log":[`+strings.Join(entries, ",")+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	rs := d.HealthCheck.Results
	if len(rs) != MaxHealthResults || rs[0].ExitCode != 4 || rs[len(rs)-1].ExitCode != MaxHealthResults+3 {
		t.Errorf("results = %+v", rs)
	}
}

func TestHealthOutputLimitAndUTF8(t *testing.T) {
	// 4095 bytes, then a two-byte character crossing the limit.
	long := strings.Repeat("a", MaxHealthOutputBytes-1) + "é" + "tail"
	exact := strings.Repeat("b", MaxHealthOutputBytes)
	health := `{"Status":"healthy","Log":[` +
		logEntry("2026-01-02T03:04:05Z", "2026-01-02T03:04:06Z", 0, long) + "," +
		logEntry("2026-01-02T03:04:05Z", "2026-01-02T03:04:06Z", 0, exact) + "," +
		`{"Start":"2026-01-02T03:04:05Z","End":"2026-01-02T03:04:06Z","ExitCode":0,"Output":"bad` + "\xff" + `byte"}]}`
	d, err := inspectHealth(t, healthBody(`"Healthcheck":{"Test":["CMD","true"]}`, health))
	if err != nil {
		t.Fatal(err)
	}
	rs := d.HealthCheck.Results
	if len(rs) != 3 {
		t.Fatalf("results = %d", len(rs))
	}
	if want := strings.Repeat("a", MaxHealthOutputBytes-1); rs[0].Output != want || !rs[0].Truncated {
		t.Errorf("long: len %d truncated %v", len(rs[0].Output), rs[0].Truncated)
	}
	if rs[1].Output != exact || rs[1].Truncated {
		t.Errorf("exact: len %d truncated %v", len(rs[1].Output), rs[1].Truncated)
	}
	if rs[2].Output != "bad�byte" || rs[2].Truncated {
		t.Errorf("invalid UTF-8: %q", rs[2].Output)
	}
}

func TestHealthResultInvalidTime(t *testing.T) {
	health := `{"Status":"healthy","Log":[` + logEntry("not a time", "", 0, "ok") + `]}`
	d, err := inspectHealth(t, healthBody(`"Healthcheck":{"Test":["CMD","true"]}`, health))
	if err != nil || len(d.HealthCheck.Results) != 1 {
		t.Fatalf("Inspect = %+v, %v", d.HealthCheck, err)
	}
	if r := d.HealthCheck.Results[0]; !r.Start.IsZero() || !r.End.IsZero() || r.Output != "ok" {
		t.Errorf("result = %+v", r)
	}
}

func TestHealthCheckErrorsLeakNothing(t *testing.T) {
	config := `"Healthcheck":{"Test":["CMD-SHELL","login --password ` + secretValue + `"],"Interval":"soon"}`
	_, err := inspectHealth(t, healthBody(config, `{"Status":"healthy","Log":[`+logEntry("", "", 0, secretValue)+`]}`))
	e := asError(t, err, output.CodeRuntime)
	if strings.Contains(e.Error(), "password") || strings.Contains(e.Error(), secretValue) {
		t.Errorf("message leaks the command: %q", e.Error())
	}
}

func TestListDetailsCarriesHealthCheck(t *testing.T) {
	body := healthBody(`"Healthcheck":{"Test":["CMD","true"]}`, ``)
	c := newFake(t, map[string]http.HandlerFunc{
		"/containers/json":              jsonHandler(`[{"Id":"hhhhhhhhhhhh","Names":["/probe"],"Image":"example/x","State":"running","Status":"Up","Labels":{}}]`),
		"/containers/hhhhhhhhhhhh/json": jsonHandler(body),
	}).client(t)
	used, err := c.listDetails(context.Background())
	if err != nil || len(used) != 1 || used[0].HealthCheck == nil {
		t.Fatalf("listDetails = %+v, %v", used, err)
	}
}

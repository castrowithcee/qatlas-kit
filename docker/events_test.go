//go:build linux || darwin

package docker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
)

const eventStart = `{"Type":"container","Action":"start","Actor":{"ID":"abc","Attributes":{"name":"web","com.docker.compose.project":"shop"}},"time":1700000000,"timeNano":1700000000123456789}` + "\n"

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func eventsRoute(h http.HandlerFunc) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{"/events": h}
}

func flushed(w http.ResponseWriter, body string) {
	_, _ = w.Write([]byte(body))
	w.(http.Flusher).Flush()
}

func readEvents(s *EventStream) ([]Event, error) {
	var out []Event
	for {
		ev, err := s.Next()
		if err != nil {
			return out, err
		}
		out = append(out, ev)
	}
}

func TestEventsQuery(t *testing.T) {
	cases := []struct {
		name    string
		opts    EventOptions
		filters string
		since   string
	}{
		{"all", EventOptions{}, `{"type":["container"]}`, ""},
		{"project", EventOptions{Project: "my_shop-1"}, `{"label":["com.docker.compose.project=my_shop-1"],"type":["container"]}`, ""},
		{"since", EventOptions{Since: time.Unix(1700000000, 5)}, `{"type":["container"]}`, "1700000000.000000005"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got atomic.Value
			f := newFake(t, eventsRoute(func(w http.ResponseWriter, r *http.Request) {
				got.Store(r.URL.Query())
				flushed(w, eventStart)
			}))
			s, err := f.client(t).Events(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			evs, err := readEvents(s)
			if err != io.EOF || len(evs) != 1 {
				t.Fatalf("events = %+v, err = %v", evs, err)
			}
			q := got.Load().(url.Values)
			if q.Get("filters") != tc.filters || q.Get("since") != tc.since || len(q) != 1+b2i(tc.since != "") {
				t.Errorf("query = %v", q)
			}
			ev := evs[0]
			if ev.Type != "container" || ev.Action != "start" || ev.ActorID != "abc" || ev.Attributes["name"] != "web" ||
				!ev.Time.Equal(time.Unix(0, 1700000000123456789)) {
				t.Errorf("event = %+v", ev)
			}
		})
	}
}

func TestEventsTimeFallsBackToSeconds(t *testing.T) {
	f := newFake(t, eventsRoute(bodyHandler([]byte(`{"Type":"container","Action":"die","Actor":{"ID":"abc"},"time":1700000000}`+"\n"))))
	s, err := f.client(t).Events(context.Background(), EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ev, err := s.Next()
	if err != nil || !ev.Time.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("event = %+v, err = %v", ev, err)
	}
}

func TestEventsRefusals(t *testing.T) {
	var requests atomic.Int32
	f := newFake(t, eventsRoute(func(w http.ResponseWriter, _ *http.Request) { requests.Add(1) }))
	c := f.client(t)
	bad := map[string]EventOptions{
		"uppercase project":  {Project: "Shop"},
		"project with dot":   {Project: "a.b"},
		"project with space": {Project: "a b"},
		"project with slash": {Project: "a/b"},
		"project with label": {Project: "x\",\"y"},
		"since before epoch": {Since: time.Unix(-5, 0)},
		"negative size":      {MaxEventBytes: -1},
		"size over maximum":  {MaxEventBytes: MaxEventBytes + 1},
		"negative rate":      {MaxEventsPerSecond: -1},
	}
	for name, opts := range bad {
		_, err := c.Events(context.Background(), opts)
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		asError(t, err, output.CodeInvalidRequest)
	}
	if requests.Load() != 0 || f.pings.Load() != 0 {
		t.Errorf("a request was sent: events %d, pings %d", requests.Load(), f.pings.Load())
	}
}

func TestEventsStatusError(t *testing.T) {
	f := newFake(t, eventsRoute(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	_, err := f.client(t).Events(context.Background(), EventOptions{})
	asError(t, err, output.CodeRuntime)
}

func TestEventsInvalidInput(t *testing.T) {
	big := `{"Type":"container","Action":"exec_create: sh -c ` + secretValue + strings.Repeat("x", 300) + `","time":1}` + "\n"
	cases := map[string]struct {
		body string
		max  int
	}{
		"oversized":      {big, 256},
		"oversized tail": {strings.Repeat("a", 300), 256},
		"broken json":    {`{"Type":"container","Action":"` + secretValue + "\n", 0},
		"wrong type":     {`{"Type":"image","Action":"pull","Actor":{"ID":"x","Attributes":{"k":"` + secretValue + `"}},"time":1}` + "\n", 0},
		"no time":        {`{"Type":"container","Action":"start","Actor":{"ID":"x"}}` + "\n", 0},
		"bad attributes": {`{"Type":"container","Actor":{"Attributes":{"k":["` + secretValue + `"]}},"time":1}` + "\n", 0},
		"cut mid line":   {eventStart + `{"Type":"container","Action":"` + secretValue, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, eventsRoute(bodyHandler([]byte(tc.body))))
			s, err := f.client(t).Events(context.Background(), EventOptions{MaxEventBytes: tc.max})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			_, err = readEvents(s)
			asError(t, err, output.CodeRuntime)
			if _, again := s.Next(); again != err {
				t.Errorf("error did not stay: %v then %v", err, again)
			}
		})
	}
}

func TestEventsEndBetweenLinesIsEOF(t *testing.T) {
	f := newFake(t, eventsRoute(bodyHandler([]byte(eventStart+eventStart))))
	s, err := f.client(t).Events(context.Background(), EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	evs, err := readEvents(s)
	if err != io.EOF || len(evs) != 2 {
		t.Fatalf("events = %d, err = %v", len(evs), err)
	}
}

func TestEventAtSizeLimitIsAccepted(t *testing.T) {
	f := newFake(t, eventsRoute(bodyHandler([]byte(eventStart))))
	s, err := f.client(t).Events(context.Background(), EventOptions{MaxEventBytes: len(eventStart) - 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Next(); err != nil {
		t.Fatal(err)
	}
}

func blockingEvents(f **fake) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flushed(w, eventStart)
		select {
		case <-r.Context().Done():
		case <-(*f).release:
		}
	}
}

func TestEventsContextCancelWhileBlocked(t *testing.T) {
	var f *fake
	f = newFake(t, eventsRoute(blockingEvents(&f)))
	ctx, cancel := context.WithCancel(context.Background())
	s, err := f.client(t).Events(ctx, EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Next(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Next(); done <- err }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if e := asError(t, err, output.CodeRuntime); !errors.Is(e, context.Canceled) {
			t.Errorf("cause = %v", e.Unwrap())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Next stayed blocked after cancel")
	}
}

func TestEventsCloseWhileBlocked(t *testing.T) {
	var f *fake
	f = newFake(t, eventsRoute(blockingEvents(&f)))
	s, err := f.client(t).Events(context.Background(), EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Next(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Next(); done <- err }()
	time.Sleep(50 * time.Millisecond)
	_ = s.Close()
	_ = s.Close()
	select {
	case err := <-done:
		asError(t, err, output.CodeRuntime)
	case <-time.After(3 * time.Second):
		t.Fatal("Next stayed blocked after Close")
	}
}

func TestEventsHaveNoOverallTimeout(t *testing.T) {
	f := newFake(t, eventsRoute(func(w http.ResponseWriter, _ *http.Request) {
		flushed(w, eventStart)
		time.Sleep(600 * time.Millisecond)
		flushed(w, eventStart)
	}))
	c, err := New(Options{Socket: f.socket, Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := c.Events(context.Background(), EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if evs, err := readEvents(s); err != io.EOF || len(evs) != 2 {
		t.Fatalf("events = %d, err = %v", len(evs), err)
	}
}

func TestEventsHeaderTimeout(t *testing.T) {
	f := newFake(t, eventsRoute(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	c, err := New(Options{Socket: f.socket, Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, err = c.Events(context.Background(), EventOptions{})
	asError(t, err, output.CodeTimeout)
}

func TestEventsRateLimit(t *testing.T) {
	// The bucket starts full with one second of the rate; the sixth event waits for a token.
	f := newFake(t, eventsRoute(bodyHandler([]byte(strings.Repeat(eventStart, 7)))))
	s, err := f.client(t).Events(context.Background(), EventOptions{MaxEventsPerSecond: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Now()
	evs, err := readEvents(s)
	if err != io.EOF || len(evs) != 7 {
		t.Fatalf("events = %d, err = %v", len(evs), err)
	}
	if took := time.Since(start); took < 300*time.Millisecond {
		t.Errorf("7 events at 5 per second took %v", took)
	}
}

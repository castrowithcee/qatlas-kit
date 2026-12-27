package preview

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode"
)

// clock drives the polling: idle receives when the watcher waits, tick lets it poll once.
type clock struct {
	idle chan struct{}
	tick chan time.Time
}

func (c *clock) after(time.Duration) <-chan time.Time {
	c.idle <- struct{}{}
	return c.tick
}

// poll runs one query and returns when it is done.
func (c *clock) poll(t *testing.T) {
	t.Helper()
	c.tick <- time.Time{}
	receive(t, c.idle)
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(30 * time.Second):
		t.Fatal("nothing received")
		panic("unreachable")
	}
}

func startClocked(t *testing.T, opts Options, setup ...func(*Server)) (*Server, string, *clock) {
	t.Helper()
	s, err := Listen(opts)
	if err != nil {
		t.Fatal(err)
	}
	// Buffered, so a watcher that outlives its test does not block.
	c := &clock{idle: make(chan struct{}, 100), tick: make(chan time.Time)}
	s.after = c.after
	for _, f := range setup {
		f(s)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background()) }()
	t.Cleanup(func() {
		s.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return s, "http://127.0.0.1:" + strconv.Itoa(s.port), c
}

var described = regexp.MustCompile(`^preview;desc="([^"]+)"$`)

// got fetches p and returns the description the server gave with the file.
func got(t *testing.T, base, cookie, p string) string {
	t.Helper()
	res, _ := do(t, "GET", base+p, "Cookie", cookie)
	m := described.FindStringSubmatch(res.Header.Get("Server-Timing"))
	if res.StatusCode != http.StatusOK || m == nil {
		t.Fatalf("%s: %d %q", p, res.StatusCode, res.Header.Get("Server-Timing"))
	}
	return m[1]
}

func eventsURL(base string, files ...string) string {
	return base + eventsPath + "?" + url.Values{"f": files}.Encode()
}

// stream opens an event stream and returns, once the server watches, a channel with the rest of it.
func stream(t *testing.T, address, cookie string) <-chan string {
	t.Helper()
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookie)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	r := bufio.NewReader(res.Body)
	if _, err := r.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	rest := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		rest <- strings.TrimSpace(string(b))
	}()
	return rest
}

func quiet(t *testing.T, events <-chan string) {
	t.Helper()
	select {
	case e := <-events:
		t.Fatalf("stream ended with %q", e)
	default:
	}
}

func file(data string, seconds int64) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(data), ModTime: time.Unix(seconds, 0)}
}

func TestChangesReloadOnce(t *testing.T) {
	files := fstest.MapFS{"a page.html": file("<p>a</p>", 1), "style.css": file("p{}", 1), "other.css": file("p{}", 1)}
	s, base, clock := startClocked(t, Options{Files: files, View: Normal})
	c := cookie(t, s)
	page := func() []string {
		return []string{got(t, base, c, "/a%20page.html"), got(t, base, c, "/style.css")}
	}
	for _, name := range []string{"a page.html", "style.css"} {
		events := stream(t, eventsURL(base, page()...), c)
		receive(t, clock.idle)
		files["other.css"] = file("p{color:red}", 2) // not included
		clock.poll(t)
		quiet(t, events)
		files[name] = file("changed", 3)
		clock.tick <- time.Time{}
		if e := receive(t, events); e != "data: reload" {
			t.Errorf("%s: %q", name, e)
		}
		// Without a page the watcher ends instead of waiting again.
		receive(t, clock.idle)
		clock.tick <- time.Time{}

		// The page loaded anew does not reload again.
		events = stream(t, eventsURL(base, page()...), c)
		receive(t, clock.idle)
		clock.poll(t)
		quiet(t, events)
		s.mu.Lock()
		for p := range s.pages {
			close(p.changed)
			delete(s.pages, p)
		}
		s.mu.Unlock()
		receive(t, events)
		clock.tick <- time.Time{}
	}
}

func TestChangeBeforeTheStreamIsNotLost(t *testing.T) {
	files := fstest.MapFS{"x.txt": file("old", 1)}
	s, base, clock := startClocked(t, Options{Files: files})
	c := cookie(t, s)
	seen := got(t, base, c, "/x.txt")
	files["x.txt"] = file("new", 2)
	got(t, base, c, "/x.txt") // another page gets the new state
	events := stream(t, eventsURL(base, seen), c)
	receive(t, clock.idle)
	clock.tick <- time.Time{}
	if e := receive(t, events); e != "data: reload" {
		t.Errorf("%q", e)
	}
}

func TestMissingFileIsWaitedFor(t *testing.T) {
	files := fstest.MapFS{"x.txt": file("old", 1), "y.txt": file("y", 1)}
	s, base, clock := startClocked(t, Options{Files: files})
	c := cookie(t, s)
	events := stream(t, eventsURL(base, got(t, base, c, "/x.txt"), got(t, base, c, "/y.txt")), c)
	receive(t, clock.idle)
	delete(files, "x.txt")
	clock.poll(t)
	quiet(t, events)
	files["x.txt"] = file("new", 2)
	clock.tick <- time.Time{}
	if e := receive(t, events); e != "data: reload" {
		t.Errorf("%q", e)
	}
}

// batch is a source with its own query for several files; answers come from the channel.
type batch struct {
	fstest.MapFS
	asked  chan []string
	answer chan error
}

func (b batch) StatBatch(ctx context.Context, names []string) ([]fs.FileInfo, error) {
	b.asked <- slices.Clone(names)
	select {
	case err := <-b.answer:
		infos := make([]fs.FileInfo, len(names))
		for i, name := range names {
			infos[i], _ = fs.Stat(b.MapFS, name)
		}
		return infos, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestBatchQuery(t *testing.T) {
	files := fstest.MapFS{"x.txt": file("old", 1), "y.txt": file("y", 1)}
	source := batch{files, make(chan []string, 10), make(chan error)}
	s, base, clock := startClocked(t, Options{Files: source})
	c := cookie(t, s)
	x, y := got(t, base, c, "/x.txt"), got(t, base, c, "/y.txt")
	first := stream(t, eventsURL(base, x, y), c)
	second := stream(t, eventsURL(base, x), c)
	receive(t, clock.idle)
	files["x.txt"] = file("new", 2)

	clock.tick <- time.Time{}
	names := receive(t, source.asked)
	slices.Sort(names)
	if !slices.Equal(names, []string{"x.txt", "y.txt"}) {
		t.Errorf("asked %q", names)
	}
	// A slow source holds up no request.
	got(t, base, c, "/y.txt")
	source.answer <- errors.New("invented failure")
	receive(t, clock.idle)
	quiet(t, first)

	clock.tick <- time.Time{}
	receive(t, source.asked)
	source.answer <- nil
	for _, events := range []<-chan string{first, second} {
		if e := receive(t, events); e != "data: reload" {
			t.Errorf("%q", e)
		}
	}
}

func TestEndWithOpenStreamAndHangingSource(t *testing.T) {
	for _, how := range []string{"context", "close"} {
		source := batch{fstest.MapFS{"x.txt": file("x", 1)}, make(chan []string, 10), make(chan error)}
		s, err := Listen(Options{Files: hanging{source}})
		if err != nil {
			t.Fatal(err)
		}
		clock := &clock{idle: make(chan struct{}, 100), tick: make(chan time.Time)}
		s.after = clock.after
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- s.Serve(ctx) }()
		c := cookie(t, s)
		base := "http://127.0.0.1:" + strconv.Itoa(s.port)
		events := stream(t, eventsURL(base, got(t, base, c, "/x.txt")), c)
		receive(t, clock.idle)
		clock.tick <- time.Time{}
		receive(t, source.asked)
		started := time.Now()
		if how == "context" {
			cancel()
		} else {
			s.Close()
		}
		if err := receive(t, done); err != nil {
			t.Errorf("%s: %v", how, err)
		}
		if d := time.Since(started); d >= shutdownTimeout {
			t.Errorf("%s: took %v", how, d)
		}
		if e := receive(t, events); e != "" {
			t.Errorf("%s: %q", how, e)
		}
		cancel()
	}
}

// hanging ignores the context, as a source without a way to stop a query does.
type hanging struct{ batch }

func (h hanging) StatBatch(_ context.Context, names []string) ([]fs.FileInfo, error) {
	return h.batch.StatBatch(context.Background(), names)
}

func TestStreamOutlivesTheWriteTimeout(t *testing.T) {
	files := fstest.MapFS{"x.txt": file("x", 1)}
	const short = 100 * time.Millisecond
	s, base, clock := startClocked(t, Options{Files: files}, func(s *Server) { s.server.WriteTimeout = short })
	c := cookie(t, s)
	events := stream(t, eventsURL(base, got(t, base, c, "/x.txt")), c)
	receive(t, clock.idle)
	time.Sleep(2 * short) // the deadline under test has to pass
	files["x.txt"] = file("new", 2)
	clock.tick <- time.Time{}
	if e := receive(t, events); e != "data: reload" {
		t.Errorf("%q", e)
	}
}

func TestStreamRefusals(t *testing.T) {
	s, base, _ := startClocked(t, Options{Files: testFiles()})
	c := cookie(t, s)
	ok := got(t, base, c, "/index.html")
	for _, tt := range []struct {
		why, method, address string
		header               []string
		status               int
	}{
		{"no cookie", "GET", eventsURL(base, ok), nil, 403},
		{"foreign host", "GET", eventsURL(base, ok), []string{"Host", "evil.example", "Cookie", c}, 400},
		{"POST", "POST", eventsURL(base, ok), []string{"Cookie", c}, 405},
		{"service worker", "GET", eventsURL(base, ok), []string{"Service-Worker", "script", "Cookie", c}, 403},
		{"no file", "GET", base + eventsPath, []string{"Cookie", c}, 400},
		{"hidden file", "GET", eventsURL(base, ".env/6_0"), []string{"Cookie", c}, 400},
		{"outside", "GET", eventsURL(base, "..%2Fx/6_0"), []string{"Cookie", c}, 400},
		{"no stamp", "GET", eventsURL(base, "index.html"), []string{"Cookie", c}, 400},
		{"too many files", "GET", eventsURL(base, slices.Repeat([]string{ok}, maxWatched+1)...), []string{"Cookie", c}, 400},
		{"other spelling", "GET", base + "/%2epreview/events?f=" + ok, []string{"Cookie", c}, 404},
		{"other path", "GET", base + "/.preview/events/", []string{"Cookie", c}, 404},
	} {
		res, _ := do(t, tt.method, tt.address, tt.header...)
		if res.StatusCode != tt.status {
			t.Errorf("%s: %d, want %d", tt.why, res.StatusCode, tt.status)
		}
		checkHeaders(t, res)
	}
	for range maxStreams {
		stream(t, eventsURL(base, ok), c)
	}
	if res, _ := do(t, "GET", eventsURL(base, ok), "Cookie", c); res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("one stream too many: %d", res.StatusCode)
	}
}

func TestScriptAndShell(t *testing.T) {
	if strings.ContainsFunc(reloadScript, func(r rune) bool { return r > unicode.MaxASCII }) {
		t.Error("the script is not ASCII")
	}
	files := testFiles()
	files["wide.html"] = &fstest.MapFile{Data: []byte("\xff\xfe<\x00p\x00>\x00")}
	files["wide-be.html"] = &fstest.MapFile{Data: []byte("\x00<\x00p\x00>")}
	for _, view := range []View{Safe, Normal} {
		for _, noReload := range []bool{false, true} {
			s, base := start(t, Options{Files: files, View: view, NoReload: noReload})
			c := cookie(t, s)
			for p, ctype := range map[string]string{"/index.html": "html", "/latin.html": "html", "/wide.html": "html",
				"/wide-be.html": "html", "/pic.svg": "svg", "/doc.pdf": "pdf", "/blob.xyz": "other"} {
				data := string(files[p[1:]].Data)
				res, body := do(t, "GET", base+p, "Cookie", c)
				appended := !noReload && view == Normal && ctype == "html" && !strings.HasPrefix(p, "/wide")
				if !strings.HasPrefix(body, data) || (body != data) != appended ||
					appended && !strings.HasSuffix(body, "</script>") || res.ContentLength != int64(len(body)) {
					t.Errorf("%v %v %s: %d bytes %q", view, noReload, p, res.ContentLength, body)
				}
				head, _ := do(t, "HEAD", base+p, "Cookie", c)
				if head.ContentLength != res.ContentLength {
					t.Errorf("%v %v %s: HEAD %d, GET %d", view, noReload, p, head.ContentLength, res.ContentLength)
				}
				if (res.Header.Get("Server-Timing") == "") != noReload {
					t.Errorf("%v %v %s: timing %q", view, noReload, p, res.Header.Get("Server-Timing"))
				}

				res, body = do(t, "GET", base+p, "Cookie", c, "Sec-Fetch-Dest", "document")
				shell := !noReload && (ctype == "svg" || ctype == "pdf" || ctype == "html" && view == Safe)
				if strings.Contains(body, "<iframe>") != shell {
					t.Errorf("%v %v %s: shell %q", view, noReload, p, body)
				}
				if shell {
					policy := res.Header.Get("Content-Security-Policy")
					if !strings.Contains(policy, "script-src 'nonce-") || strings.Contains(policy, "sandbox") ||
						strings.Contains(body, data) {
						t.Errorf("shell %s: %q", p, policy)
					}
					checkHeaders(t, res)
				}
			}
			if noReload {
				if res, _ := do(t, "GET", base+eventsPath, "Cookie", c); res.StatusCode != http.StatusNotFound {
					t.Errorf("events without reload: %d", res.StatusCode)
				}
			}
		}
	}
}

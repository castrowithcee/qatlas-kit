package preview

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

const odd = "sub/ä b#?%.html"

func testFiles() fstest.MapFS {
	m := fstest.MapFS{}
	for name, data := range map[string]string{
		"index.html": "<p>root</p>", "sub/index.html": "<p>sub</p>", odd: "<p>odd</p>",
		"latin.html": "<p>\xe4</p>", "pic.svg": "<svg/>", "doc.pdf": "0123456789", "blob.xyz": "data",
		"empty/x.txt": "x",
		// Present in the source, so a 404 proves the refusal.
		".env": "SECRET", ".git/config": "SECRET", "a/.env": "SECRET", "a/x.txt": "x", "a:b": "SECRET",
		`a\b`: "SECRET", "trail.": "SECRET", "trail ": "SECRET", "ENV~1": "SECRET", "GIT~1/config": "SECRET",
		"env~1.loc": "SECRET", "n\x00l": "SECRET",
	} {
		m[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return m
}

// start runs a server and returns it with its base address.
func start(t *testing.T, opts Options) (*Server, string) {
	t.Helper()
	if opts.Files == nil {
		opts.Files = testFiles()
	}
	s, err := Listen(opts)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background()) }()
	t.Cleanup(func() {
		s.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return s, "http://127.0.0.1:" + strconv.Itoa(s.port)
}

var client = &http.Client{
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Timeout:       30 * time.Second,
}

// do sends a request; header holds name and value pairs, "Host" sets the Host header.
func do(t *testing.T, method, address string, header ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			req.Host = header[i+1]
		} else {
			req.Header.Add(header[i], header[i+1])
		}
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

func address(t *testing.T, s *Server, name string) string {
	t.Helper()
	u, err := s.URL(name)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// cookie opens a one-time address and returns the Cookie header value it sets.
func cookie(t *testing.T, s *Server) string {
	t.Helper()
	res, _ := do(t, "GET", address(t, s, "."))
	if res.StatusCode != http.StatusSeeOther || len(res.Cookies()) != 1 {
		t.Fatalf("enter: %d, cookies %v", res.StatusCode, res.Cookies())
	}
	c := res.Cookies()[0]
	return c.Name + "=" + c.Value
}

func checkHeaders(t *testing.T, res *http.Response) {
	t.Helper()
	for name, want := range map[string]string{
		"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
	} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("%d: %s = %q, want %q", res.StatusCode, name, got, want)
		}
	}
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Errorf("%d: policy %q", res.StatusCode, res.Header.Get("Content-Security-Policy"))
	}
}

func TestOneTimeAddress(t *testing.T) {
	s, base := start(t, Options{})
	u := address(t, s, odd)

	res, _ := do(t, "HEAD", u)
	if res.StatusCode != http.StatusSeeOther || len(res.Cookies()) != 0 {
		t.Fatalf("HEAD: %d, cookies %v", res.StatusCode, res.Cookies())
	}
	res, _ = do(t, "GET", u)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("first use: %d", res.StatusCode)
	}
	checkHeaders(t, res)
	c := res.Cookies()[0]
	if c.Name != "preview-"+strconv.Itoa(s.port) || !c.HttpOnly || c.Path != "/" ||
		c.SameSite != http.SameSiteStrictMode || len(c.Value) < 26 {
		t.Errorf("cookie %v", c)
	}
	location := res.Header.Get("Location")
	if !strings.HasPrefix(location, "/sub/") || strings.ContainsAny(location, "# ?ä") {
		t.Fatalf("location %q", location)
	}
	res, body := do(t, "GET", base+location, "Cookie", c.Name+"="+c.Value)
	if res.StatusCode != http.StatusOK || body != "<p>odd</p>" {
		t.Errorf("file: %d %q", res.StatusCode, body)
	}
	checkHeaders(t, res)

	// Used up, also for the holder of the cookie.
	for _, method := range []string{"GET", "HEAD"} {
		if res, _ := do(t, method, u, "Cookie", c.Name+"="+c.Value); res.StatusCode != http.StatusForbidden {
			t.Errorf("second %s: %d", method, res.StatusCode)
		}
	}
}

func TestOneTimeKeyIsUsedOnceByConcurrentRequests(t *testing.T) {
	s, _ := start(t, Options{})
	u := address(t, s, ".")
	var entered atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			res, err := client.Get(u)
			if err != nil {
				t.Error(err)
				return
			}
			res.Body.Close()
			if res.StatusCode == http.StatusSeeOther {
				entered.Add(1)
			}
		})
	}
	wg.Wait()
	if n := entered.Load(); n != 1 {
		t.Errorf("%d requests entered", n)
	}
}

func TestUnusedKeysAreBounded(t *testing.T) {
	s, _ := start(t, Options{})
	first := address(t, s, ".")
	second := address(t, s, ".")
	for range maxKeys - 1 {
		address(t, s, ".")
	}
	if res, _ := do(t, "GET", first); res.StatusCode != http.StatusForbidden {
		t.Errorf("oldest key: %d", res.StatusCode)
	}
	if res, _ := do(t, "GET", second); res.StatusCode != http.StatusSeeOther {
		t.Errorf("kept key: %d", res.StatusCode)
	}
}

func TestRefusals(t *testing.T) {
	s, base := start(t, Options{})
	c := cookie(t, s)
	name, _, _ := strings.Cut(c, "=")
	other, _ := start(t, Options{})
	_, foreign, _ := strings.Cut(cookie(t, other), "=")

	for _, tt := range []struct {
		why, method, path string
		header            []string
		status            int
	}{
		{"foreign host", "GET", "/", []string{"Host", "evil.example", "Cookie", c}, 400},
		{"rebound name", "GET", "/", []string{"Host", "localhost.evil.example:80", "Cookie", c}, 400},
		{"odd port", "GET", "/", []string{"Host", "localhost:x", "Cookie", c}, 400},
		{"no cookie", "GET", "/", nil, 403},
		{"no cookie, missing file", "GET", "/nothing", nil, 403},
		{"wrong cookie", "GET", "/", []string{"Cookie", name + "=" + foreign}, 403},
		{"cookie of another port", "GET", "/", []string{"Host", "localhost:1", "Cookie", c}, 403},
		{"wrong key", "GET", "/?preview-key=AAAA", []string{"Cookie", c}, 403},
		{"empty key", "GET", "/?preview-key=", nil, 403},
		{"POST", "POST", "/", []string{"Cookie", c}, 405},
		{"OPTIONS", "OPTIONS", "/", []string{"Cookie", c}, 405},
		{"service worker", "GET", "/", []string{"Service-Worker", "script", "Cookie", c}, 403},
		{"folder without index", "GET", "/empty/", []string{"Cookie", c}, 404},
		{"file with slash", "GET", "/doc.pdf/", []string{"Cookie", c}, 404},
		{"missing", "GET", "/nothing", []string{"Cookie", c}, 404},
	} {
		res, body := do(t, tt.method, base+tt.path, tt.header...)
		if res.StatusCode != tt.status || strings.Contains(body, "root") {
			t.Errorf("%s: %d %q, want %d", tt.why, res.StatusCode, body, tt.status)
		}
		checkHeaders(t, res)
	}
}

func TestHiddenNamesAreNeverServed(t *testing.T) {
	s, base := start(t, Options{View: Normal})
	c := cookie(t, s)
	for _, p := range []string{
		"/.env", "/%2eenv", "/.git/config", "/a/.env", "/a/../.env", "/a/%2e%2e/.env", "/a%2f..%2f.env",
		"/a%2Fx.txt", "/./index.html", "//index.html", "/a//x.txt", "/a:b", "/a%3ab", "/a%3A%3A$DATA", `/a%5cb`,
		"/trail.", "/trail%20", "/ENV~1", "/env%7e1", "/GIT~1/config", "/env~1.loc", "/n%00l", "/.preview/x",
		"/index.html%00",
	} {
		for _, header := range [][]string{{"Cookie", c}, nil} {
			res, body := do(t, "GET", base+p, header...)
			if res.StatusCode != http.StatusNotFound || strings.Contains(body, "SECRET") ||
				res.Header.Get("Location") != "" {
				t.Errorf("%s: %d %q %q", p, res.StatusCode, res.Header.Get("Location"), body)
			}
		}
	}
	for _, name := range []string{"", ".env", "a/../.env", "/index.html", "ENV~1", "a:b"} {
		if _, err := s.URL(name); !errors.Is(err, ErrPath) {
			t.Errorf("URL(%q): %v", name, err)
		}
	}
}

func TestFiles(t *testing.T) {
	files := testFiles()
	s, base := start(t, Options{Files: files})
	c := cookie(t, s)
	get := func(p string, header ...string) (*http.Response, string) {
		return do(t, "GET", base+p, append(header, "Cookie", c)...)
	}
	for _, tt := range []struct{ path, body, ctype string }{
		{"/", "<p>root</p>", "text/html; charset=utf-8"},
		{"/sub/", "<p>sub</p>", "text/html; charset=utf-8"},
		{"/latin.html", "<p>\xe4</p>", "text/html"},
		{"/pic.svg", "<svg/>", "image/svg+xml"},
		{"/doc.pdf", "0123456789", "application/pdf"},
		{"/blob.xyz", "data", "application/octet-stream"},
	} {
		res, body := get(tt.path)
		if res.StatusCode != 200 || body != tt.body || res.Header.Get("Content-Type") != tt.ctype {
			t.Errorf("%s: %d %q %q", tt.path, res.StatusCode, body, res.Header.Get("Content-Type"))
		}
	}
	if res, _ := get("/sub"); res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/sub/" {
		t.Errorf("folder: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	res, body := get("/doc.pdf", "Range", "bytes=2-4")
	if res.StatusCode != http.StatusPartialContent || body != "234" {
		t.Errorf("range: %d %q", res.StatusCode, body)
	}
	res, _ = get("/doc.pdf", "Range", "bytes=50-")
	if res.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("bad range: %d", res.StatusCode)
	}
	checkHeaders(t, res)
	res, body = do(t, "HEAD", base+"/doc.pdf", "Cookie", c)
	if res.StatusCode != 200 || body != "" || res.ContentLength != 10 {
		t.Errorf("HEAD: %d %q %d", res.StatusCode, body, res.ContentLength)
	}

	// Read at every request: a new state of the folder shows. No request runs during the change.
	files["doc.pdf"] = &fstest.MapFile{Data: []byte("new")}
	if _, body := get("/doc.pdf"); body != "new" {
		t.Errorf("after change: %q", body)
	}
}

type noSeek struct{ fs.FS }

func (n noSeek) Open(name string) (fs.File, error) {
	f, err := n.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return struct{ fs.File }{f}, nil
}

func TestWithoutSeekerTheWholeFileIsSent(t *testing.T) {
	s, base := start(t, Options{Files: noSeek{testFiles()}})
	c := cookie(t, s)
	res, body := do(t, "GET", base+"/doc.pdf", "Range", "bytes=2-4", "Cookie", c)
	if res.StatusCode != 200 || body != "0123456789" {
		t.Errorf("%d %q", res.StatusCode, body)
	}
}

func TestViews(t *testing.T) {
	for _, view := range []View{Safe, Normal} {
		s, base := start(t, Options{View: view})
		c := cookie(t, s)
		for _, p := range []string{"/", "/pic.svg", "/doc.pdf"} {
			res, _ := do(t, "GET", base+p, "Cookie", c)
			policy := res.Header.Get("Content-Security-Policy")
			if view == Normal {
				if policy != normalPolicy {
					t.Errorf("normal %s: %q", p, policy)
				}
				continue
			}
			for _, want := range []string{"script-src 'none'", "connect-src 'self'", "form-action 'none'"} {
				if !strings.Contains(policy, want) {
					t.Errorf("safe %s: %q lacks %q", p, policy, want)
				}
			}
			// The sandbox would break the PDF viewer.
			if strings.Contains(policy, "sandbox") == (p == "/doc.pdf") {
				t.Errorf("safe %s: sandbox in %q", p, policy)
			}
		}
	}
}

func TestListenRefusesBadOptions(t *testing.T) {
	for _, opts := range []Options{{}, {Files: testFiles(), View: 2}, {Files: testFiles(), Port: -1},
		{Files: testFiles(), Port: 65536}} {
		if s, err := Listen(opts); err == nil {
			s.Close()
			t.Errorf("%+v accepted", opts)
		}
	}
}

func TestBothLoopbackAddresses(t *testing.T) {
	s, _ := start(t, Options{})
	if l, err := net.Listen("tcp6", "[::1]:0"); err != nil {
		t.Skip("no IPv6 loopback")
	} else {
		l.Close()
	}
	u, err := url.Parse(address(t, s, "."))
	if err != nil {
		t.Fatal(err)
	}
	u.Host = net.JoinHostPort("::1", u.Port())
	if res, _ := do(t, "GET", u.String()); res.StatusCode != http.StatusSeeOther {
		t.Errorf("over ::1: %d", res.StatusCode)
	}
	for _, l := range s.listeners {
		if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
			t.Errorf("bound %v", l.Addr())
		}
	}
}

func TestTakenPort(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		host := map[string]string{"tcp4": "127.0.0.1:0", "tcp6": "[::1]:0"}[network]
		l, err := net.Listen(network, host)
		if err != nil {
			if network == "tcp6" {
				continue
			}
			t.Fatal(err)
		}
		s, err := Listen(Options{Files: testFiles(), Port: l.Addr().(*net.TCPAddr).Port})
		if !errors.Is(err, ErrPortInUse) {
			t.Errorf("%s: %v", network, err)
		}
		if s != nil {
			s.Close()
		}
		l.Close()
	}
}

func TestEndFreesThePort(t *testing.T) {
	for _, how := range []string{"context", "close", "close without serve"} {
		s, err := Listen(Options{Files: testFiles()})
		if err != nil {
			t.Fatal(err)
		}
		if want := "LocalForward " + strconv.Itoa(s.port) + " 127.0.0.1:" + strconv.Itoa(s.port); s.LocalForward() != want {
			t.Errorf("LocalForward = %q", s.LocalForward())
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		if how != "close without serve" {
			go func() { done <- s.Serve(ctx) }()
			do(t, "GET", address(t, s, "."))
		}
		if how == "context" {
			cancel()
		} else {
			s.Close()
		}
		if how != "close without serve" {
			if err := <-done; err != nil {
				t.Errorf("%s: %v", how, err)
			}
		}
		cancel()
		again, err := Listen(Options{Files: testFiles(), Port: s.port})
		if err != nil {
			t.Errorf("%s: %v", how, err)
			continue
		}
		again.Close()
	}
}

func TestConnectionLimits(t *testing.T) {
	s, err := Listen(Options{Files: testFiles()})
	if err != nil {
		t.Fatal(err)
	}
	if s.server.ReadHeaderTimeout != readHeaderTimeout || s.server.IdleTimeout != idleTimeout {
		t.Error("timeouts not set")
	}
	s.server.ReadHeaderTimeout = 50 * time.Millisecond
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background()) }()
	t.Cleanup(func() { s.Close(); <-done })

	dial := func() net.Conn {
		conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(s.port)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		return conn
	}
	// A silent connection is closed by the server, not by the deadline of this test.
	if _, err := io.ReadAll(dial()); err != nil {
		t.Errorf("silent connection: %v", err)
	}
	s.server.SetKeepAlivesEnabled(false)
	conn := dial()
	go func() {
		_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: localhost\r\nX: "+strings.Repeat("a", 2*maxHeaderBytes))
	}()
	status, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.Contains(status, "431") {
		t.Errorf("large header: %q %v", status, err)
	}
}

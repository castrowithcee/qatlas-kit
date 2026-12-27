package snippetsync

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The names lead to the servers of the test only through its proxy.
const (
	webHost   = "snippets.example.com"
	otherHost = "other.example.com"
	webRepo   = "https://" + webHost + "/team/x.git"
)

// web is every server for https that a test reaches, all with the same repository.
type web struct {
	repo  string
	proxy string
	mu    sync.Mutex
	// read and write are the passwords that suffice for each. An empty one opens it to anybody.
	read, write []string
	// before answers a request in place of the server, if it returns true.
	before func(w http.ResponseWriter, r *http.Request) bool
	// seen holds host and password of each request, and plain the ones without encryption.
	seen  []string
	plain int
}

func newWeb(t *testing.T, repo string) *web {
	t.Helper()
	s := &web{repo: repo}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	about := &x509.Certificate{
		Subject:      pkix.Name{CommonName: "invented"}, // curl refuses a certificate without an issuer
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		DNSNames: []string{webHost, otherHost}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, about, about, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(s)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	write(t, ca, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	t.Setenv("GIT_SSL_CAINFO", filepath.ToSlash(ca))
	for _, name := range []string{"NO_PROXY", "no_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(name, "")
	}

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			s.mu.Lock()
			s.plain++
			s.mu.Unlock()
			return
		}
		to, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			return
		}
		from, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			_ = to.Close()
			return
		}
		_, _ = io.WriteString(from, "HTTP/1.1 200 OK\r\n\r\n")
		go func() { _, _ = io.Copy(to, from); _ = to.Close() }()
		_, _ = io.Copy(from, to)
		_ = from.Close()
	}))
	t.Cleanup(proxy.Close)
	s.proxy = proxy.URL
	addConfig(t, "[http]\n\tproxy = "+proxy.URL+"\n")
	if runtime.GOOS == "windows" { // the other one asks Windows for the certificates
		addConfig(t, "[http]\n\tsslBackend = openssl\n")
	}
	return s
}

func addConfig(t *testing.T, lines string) {
	t.Helper()
	path := os.Getenv("GIT_CONFIG_GLOBAL")
	write(t, path, read(t, path)+lines)
}

func (s *web) set(read, write []string, before func(http.ResponseWriter, *http.Request) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read, s.write, s.before, s.seen, s.plain = read, write, before, nil, 0
}

func (s *web) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, password, _ := r.BasicAuth()
	s.mu.Lock()
	s.seen = append(s.seen, r.Host+" "+password)
	may, before := s.read, s.before
	if strings.Contains(r.URL.String(), "git-receive-pack") {
		may = s.write
	}
	s.mu.Unlock()
	switch {
	case before != nil && before(w, r):
		return
	case !slices.Contains(may, password) && password == "":
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	case !slices.Contains(may, password): // a server that repeats what it got
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprintf(w, "%s %s %q\n", password, r.Header.Get("Authorization"), password)
		return
	}
	service := strings.TrimPrefix(r.URL.Query().Get("service"), "git-")
	asks := service != ""
	if !asks {
		service = strings.TrimPrefix(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], "git-")
	}
	if service != "upload-pack" && service != "receive-pack" {
		http.NotFound(w, r)
		return
	}
	args, kind := []string{service, "--stateless-rpc"}, "result"
	if asks {
		args, kind = append(args, "--advertise-refs"), "advertisement"
	}
	cmd := exec.Command("git", append(args, s.repo)...)
	cmd.Stdin = r.Body
	if r.Header.Get("Content-Encoding") == "gzip" {
		cmd.Stdin, _ = gzip.NewReader(r.Body)
	}
	var out bytes.Buffer
	if asks {
		line := "# service=git-" + service + "\n"
		fmt.Fprintf(&out, "%04x%s0000", len(line)+4, line)
	}
	cmd.Stdout = &out
	_ = cmd.Run()
	w.Header().Set("Content-Type", "application/x-git-"+service+"-"+kind)
	_, _ = w.Write(out.Bytes())
}

// hosts returns the hosts that got the password.
func (s *web) hosts(password string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []string
	for _, one := range s.seen {
		if host, got, _ := strings.Cut(one, " "); got == password && !slices.Contains(found, host) {
			found = append(found, host)
		}
	}
	return found
}

// invented returns a token that is nowhere else.
func invented() string { return "invented+" + rand.Text() }

func setToken(t *testing.T, f *Folder, host, user, token string) {
	t.Helper()
	given := []byte(token)
	if err := f.SetToken(t.Context(), host, user, given); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(given, make([]byte, len(given))) {
		t.Error("the token is still in the memory of the caller")
	}
}

func TestHostsOfTokens(t *testing.T) {
	for address, want := range map[string]string{
		"https://Example.COM/a":           "example.com",
		"https://example.com.:443/a":      "example.com",
		"https://example.com:08443/a":     "example.com:8443",
		"https://[2001:DB8:0::1]:8443/a":  "[2001:db8::1]:8443",
		"https://[::1]/a":                 "[::1]",
		"ssh://Example.com:2222/a":        "example.com",
		"ssh://git@[::1]:2222/a":          "[::1]",
		"ada@example.com:a/b":             "example.com",
		"work:a/b":                        "work", // no name of a server, and never replaced by one
		"https://example.com:443443443/a": "",
		"https://example.com../a":         "",
		"ssh://git:x@example.com/a":       "",
		filepath.Join(t.TempDir(), "a"):   "",
	} {
		if got, err := TokenHost(address); got != want || (err == nil) != (want != "") {
			t.Errorf("%s: %q, %v", address, got, err)
		}
	}
	for text, want := range map[string]string{
		"Example.com.": "example.com", "example.com:443": "example.com", "example.com:22": "example.com:22", "[::1]:443": "[::1]",
		"": "", "https://example.com": "", "example.com/a": "", "example.com:": "", "example.com:0": "", "example.com:+1": "", "::1": "",
		"[::1": "", "[fe80::1%eth0]": "", "[127.0.0.1]": "", "ada@example.com": "", "*.example.com": "", "a=b": "", "a\nb": "",
	} {
		if got, err := hostOf(text); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	for address, want := range map[string][2]string{
		"https://example.com:8443/a b/c=d.git": {"https://example.com:8443/a%20b/c%3Dd.git", "ssh://git@example.com/a%20b/c%3Dd.git"},
		"ssh://ada@example.com:2222/~/a":       {"https://example.com/~/a", "ssh://ada@example.com:2222/~/a"},
		"ada@example.com:/a?b%c":               {"https://example.com/a%3Fb%25c", "ada@example.com:/a?b%c"},
	} {
		p, err := placeOf(address)
		if got := [2]string{"https://" + p.host() + p.path, p.forSSH(address)}; err != nil || got != want {
			t.Errorf("%s: %q, %v", address, got, err)
		}
	}
}

func TestTokensOnTheDevice(t *testing.T) {
	f := newFolder(t)
	ctx := t.Context()
	if hosts, err := f.Tokens(ctx); err != nil || len(hosts) != 0 {
		t.Error(hosts, err)
	}
	first, second := invented(), invented()
	setToken(t, f, "Example.com:443", "", first)
	setToken(t, f, "example.com", "ada", second)
	setToken(t, f, "[::1]:8443", "", first)
	write(t, f.localPath("token-NO"), "x")
	hosts, err := f.Tokens(ctx)
	slices.Sort(hosts)
	if err != nil || !slices.Equal(hosts, []string{"[::1]:8443", "example.com"}) {
		t.Errorf("%q, %v", hosts, err)
	}
	if user, token, err := f.tokens.Token(ctx, "example.com"); err != nil || user != "ada" || string(token) != second {
		t.Error("another token came back", err)
	}
	private(t, f.localPath("token-example.com"))
	private(t, f.localPath(""))
	if read(t, f.localPath(".gitignore")) != "*\n" {
		t.Error("a repository around the folder would take the tokens up")
	}

	for _, bad := range []string{"", "abc", "in\nvented", "invented\r", "in\x00vented", "in\u202evented", "in\xffvented", strings.Repeat("x", 9<<10)} {
		if err := f.SetToken(ctx, "example.com", "", []byte(bad)); err == nil || len(bad) > 3 && strings.Contains(err.Error(), "vented") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	for _, user := range []string{"a:b", "a\nb"} {
		if err := f.SetToken(ctx, "example.com", user, []byte(first)); err == nil || strings.Contains(err.Error(), first) {
			t.Errorf("%q: %v", user, err)
		}
	}
	if err := f.SetToken(ctx, "https://example.com", "", []byte(first)); err == nil {
		t.Error("an address became a host")
	}

	// An interrupted call left its file.
	write(t, f.localPath("new-example.com"), second)
	if err := f.RemoveToken(ctx, "EXAMPLE.com"); err != nil {
		t.Fatal(err)
	}
	if err := f.RemoveToken(ctx, "example.com"); !errors.Is(err, ErrNoToken) {
		t.Error(err)
	}
	nowhere(t, f.dir, second)
	if _, err := New(f.dir, WithTokenStore(nil)); err == nil {
		t.Error("there is no place for tokens")
	}
}

// nowhere checks that no file below dir holds a secret.
func nowhere(t *testing.T, dir string, secrets ...string) {
	t.Helper()
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		holds(t, path, string(data), secrets...)
		return err
	}); err != nil {
		t.Error(err)
	}
}

func holds(t *testing.T, what, text string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		for _, form := range []string{secret, url.QueryEscape(secret), base64.StdEncoding.EncodeToString([]byte("git:" + secret))} {
			if strings.Contains(text, form) {
				t.Errorf("%s holds a secret", what)
			}
		}
	}
}

func TestTransferWithToken(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	s := newWeb(t, remote)
	target := filepath.ToSlash(filepath.Join(t.TempDir(), "traced"))
	addConfig(t, "[trace2]\n\tnormalTarget = "+target+"\n\tperfTarget = "+target+"\n\tenvVars = SNIPPETS_TOKEN,LC_ALL\n\tconfigParams = *\n")
	for _, name := range []string{"GIT_TRACE", "GIT_TRACE_CURL", "GIT_CURL_VERBOSE", "GIT_TRACE_PACKET", "GIT_TRACE2"} {
		t.Setenv(name, target)
	}
	t.Setenv("GIT_TRACE_REDACT", "0")
	token, readOnly := invented(), invented()
	s.set([]string{token, readOnly}, []string{token}, nil)
	f, source := started(t)
	add(t, source, "one")
	if err := f.Connect(t.Context(), "own", webRepo); !errors.Is(err, ErrNoAccess) {
		t.Fatal(err)
	}
	setToken(t, f, webHost, "", token)
	if err := f.Connect(t.Context(), "own", webRepo); err != nil {
		t.Fatal(err)
	}
	upToDate(t, f, "own", Write)
	publish(t, remote, item{path: "snippets/two.yaml", content: snippetText})
	add(t, source, "three")
	syncs(t, f, "own", nil)
	if got := inFolder(t, source); len(got) != 4 {
		t.Errorf("%q", got)
	}
	upToDate(t, f, "own", Write)
	nowhere(t, source.Dir(), token)
	before := git(t, remote, "for-each-ref")

	setToken(t, f, webHost, "ada", readOnly)
	if access, err := f.CheckAccess(t.Context(), "own"); access != Read || err != nil {
		t.Error(access, err)
	}
	add(t, source, "four")
	syncs(t, f, "own", ErrReadOnly)
	if st := stateOf(t, f, "own"); st.Access != Read || !errors.Is(st.Err, ErrReadOnly) {
		t.Errorf("%+v", st)
	} else {
		holds(t, "the state", st.Err.Error(), readOnly)
	}
	setToken(t, f, webHost, "", token)
	if access, err := f.CheckAccess(t.Context(), "own"); access != Write || err != nil {
		t.Error(access, err)
	}
	if st := stateOf(t, f, "own"); st.Access != Write || !st.Pending {
		t.Errorf("%+v", st)
	}
	if err := f.RemoveToken(t.Context(), webHost); err != nil {
		t.Fatal(err)
	}
	if access, err := f.CheckAccess(t.Context(), "own"); access != "" || !errors.Is(err, ErrNoAccess) {
		t.Error(access, err)
	}
	if after := git(t, remote, "for-each-ref"); after != before {
		t.Errorf("a check changed the remote: %s", after)
	}
	said := read(t, target)
	if !strings.Contains(said, "LC_ALL") {
		t.Error("the trace of the user is empty")
	}
	holds(t, "the trace of the user", said, token, readOnly)
}

// vault is a place for tokens as an application has one.
type vault struct {
	TokenStore
	token string
	err   error
	asked int
	given [][]byte
}

func (v *vault) Token(_ context.Context, host string) (string, []byte, error) {
	v.asked++
	if v.err != nil {
		return "", nil, v.err
	}
	if host != webHost {
		return "", nil, ErrNoToken
	}
	v.given = append(v.given, []byte(v.token))
	return "", v.given[len(v.given)-1], nil
}

func TestLoginOfTheUserComesFirst(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	s := newWeb(t, remote)
	locked := errors.New("the vault is locked")
	v := &vault{token: invented(), err: locked}
	f, err := New(filepath.Join(t.TempDir(), "sources"), WithTokenStore(v))
	if err := errors.Join(err, f.Add(Entry{Name: "team", Address: webRepo})); err != nil {
		t.Fatal(err)
	}
	addConfig(t, "[credential]\n\thelper = \"!f() { echo username=ada; echo password=ofada; }; f\"\n")

	// It suffices, so nobody asks the vault.
	s.set([]string{"ofada", v.token}, []string{"ofada", v.token}, nil)
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	if v.asked != 0 {
		t.Errorf("the vault was asked %d times", v.asked)
	}

	// It may only read.
	s.set([]string{"ofada", v.token}, []string{v.token}, nil)
	source, err := f.Source("team")
	if err != nil {
		t.Fatal(err)
	}
	add(t, source, "mine")
	err = f.Sync(t.Context(), "team")
	if !errors.Is(err, ErrTokenStore) || !errors.Is(err, locked) || errors.Is(err, ErrNoAccess) || errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
	if st := stateOf(t, f, "team"); !errors.Is(st.Err, ErrTokenStore) || !strings.Contains(st.Err.Error(), locked.Error()) {
		t.Errorf("%+v", st)
	}
	v.err, v.asked = nil, 0
	s.set([]string{"ofada", v.token}, []string{v.token}, nil)
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	if v.asked != 1 || !bytes.Equal(v.given[0], make([]byte, len(v.token))) {
		t.Errorf("%d tokens, and the last one is %q", v.asked, v.given)
	}

	// A server that hides the repository, and one that knows neither of the two.
	s.set(nil, nil, func(w http.ResponseWriter, r *http.Request) bool {
		if _, password, _ := r.BasicAuth(); password == "ofada" {
			http.NotFound(w, r)
			return true
		}
		return false
	})
	s.read = []string{v.token}
	v.asked = 0
	syncs(t, f, "team", nil)
	if v.asked != 1 {
		t.Errorf("the vault was asked %d times", v.asked)
	}
	s.set(nil, nil, nil)
	syncs(t, f, "team", ErrNoAccess)
	if st := stateOf(t, f, "team"); st.Err == nil || !strings.Contains(st.Err.Error(), "with the stored token") {
		t.Errorf("%+v", st)
	} else {
		holds(t, "the state", st.Err.Error(), v.token)
	}
}

func TestTokenGoesOnlyToItsHost(t *testing.T) {
	isolate(t, "")
	remote := newRemote(t)
	publish(t, remote, item{path: "a", content: "a"})
	s := newWeb(t, remote)
	helped := filepath.ToSlash(filepath.Join(t.TempDir(), "helped"))
	// All of this would weaken a call with the token.
	addConfig(t, "[http]\n\tfollowRedirects = true\n\tsslVerify = false\n\textraHeader = \"Authorization: Basic YTpi\"\n"+
		"[http \"https://"+webHost+"/team\"]\n\tfollowRedirects = true\n\tsslVerify = false\n"+
		"[credential]\n\thelper = \"!f() { echo $1 >>'"+helped+"'; cat >>'"+helped+"'; }; f\"\n"+
		"[credential \"https://"+webHost+"\"]\n\thelper = \"!f() { echo $1 >>'"+helped+"'; cat >>'"+helped+"'; }; f\"\n"+
		"[url \"https://"+otherHost+"/\"]\n\tinsteadOf = https://"+webHost+"/rewritten\n\tpushInsteadOf = https://"+webHost+"/\n"+
		"[url \"https://"+otherHost+"/all.git\"]\n\tinsteadOf = https://"+webHost+"/rewritten.git\n")
	token := invented()
	f := newFolder(t)
	for _, host := range []string{webHost, "wrong.example.com"} {
		setToken(t, f, host, "", token)
	}
	ask := func(address string) error {
		r := testRepo(t)
		r.tokens = f.tokens
		_, tip, err := r.tip(t.Context(), address, "refs/heads/main")
		if err == nil && tip == "" {
			t.Error("the answer is empty")
		}
		if err != nil {
			holds(t, "the error", err.Error(), token)
		}
		return err
	}
	redirect := func(host string, first bool, to string) func(http.ResponseWriter, *http.Request) bool {
		return func(w http.ResponseWriter, r *http.Request) bool {
			_, password, _ := r.BasicAuth()
			if r.Host != host || !strings.HasPrefix(r.URL.Path, "/team/") || !first && password != token {
				return false
			}
			http.Redirect(w, r, to+strings.TrimPrefix(r.URL.String(), "/team"), http.StatusFound)
			return true
		}
	}
	only := []string{token}
	for name, c := range map[string]struct {
		address string
		before  func(http.ResponseWriter, *http.Request) bool
		works   bool
		sent    bool
	}{
		"plain":                          {webRepo, nil, true, true},
		"rewritten":                      {"https://" + webHost + "/rewritten.git", nil, true, true},
		"moved on the same host":         {webRepo, redirect(webHost, false, "/new"), true, true},
		"moved to another host at first": {webRepo, redirect(webHost, true, "https://"+otherHost), false, true},
		"moved to another host":          {webRepo, redirect(webHost, false, "https://"+otherHost), false, true},
		"moved to another port":          {webRepo, redirect(webHost, false, "https://"+webHost+":8443"), false, true},
		"moved without encryption":       {webRepo, redirect(webHost, false, "http://"+webHost), false, true},
		"another port":                   {"https://" + webHost + ":8443/team/x.git", nil, false, false},
		"another host":                   {"https://" + otherHost + "/team/x.git", nil, false, false},
		"wrong certificate":              {"https://wrong.example.com/team/x.git", nil, false, false},
	} {
		s.set(only, only, c.before)
		if err := ask(c.address); (err == nil) != c.works {
			t.Errorf("%s: %v", name, err)
		}
		got, want := s.hosts(token), []string{webHost}
		if !c.sent {
			want = nil
		}
		// An older Git does not send it before the server asks.
		if !slices.Equal(got, want) && (len(got) > 0 || c.works) {
			t.Errorf("%s: the token went to %q", name, got)
		}
		if s.plain != 0 {
			t.Errorf("%s: a request was not encrypted", name)
		}
	}
	s.set(only, only, nil)
	r := testRepo(t)
	r.tokens = f.tokens
	if access, err := r.access(t.Context(), webRepo); access != Write || err != nil {
		t.Error(access, err)
	}
	if got := s.hosts(token); !slices.Equal(got, []string{webHost}) {
		t.Errorf("a push took the token to %q", got)
	}

	// Without the smart protocol the server may name another one that has the objects.
	id := git(t, remote, "rev-parse", "main")
	s.set(only, only, func(w http.ResponseWriter, r *http.Request) bool {
		_, password, _ := r.BasicAuth()
		if password != token && r.Host == webHost {
			return false
		}
		switch path := r.URL.Path; {
		case strings.HasSuffix(path, "/info/refs"):
			_, _ = fmt.Fprintf(w, "%s\trefs/heads/main\n", id)
		case strings.HasSuffix(path, "/HEAD"):
			_, _ = io.WriteString(w, "ref: refs/heads/main\n")
		case strings.HasSuffix(path, "/http-alternates"):
			_, _ = io.WriteString(w, "https://"+otherHost+"/x.git/objects\n")
		default:
			http.NotFound(w, r)
		}
		return true
	})
	if _, err := r.fetch(t.Context(), webRepo, "refs/heads/main"); err == nil {
		t.Error("there are no objects")
	}
	if got := s.hosts(token); !slices.Equal(got, []string{webHost}) {
		t.Errorf("the token went to %q", got)
	}

	// Git asks the helper with the token for no other server.
	_, c, err := r.prepare(t.Context(), byToken, webRepo, []string{webRepo})
	if err != nil {
		t.Fatal(err)
	}
	c.args = []string{"credential", "fill"}
	for server, want := range map[string]bool{"https\nhost=" + webHost: true, "http\nhost=" + webHost: false, "https\nhost=" + webHost + ":8443": false,
		"https\nhost=" + otherHost: false, "https\nhost=" + webHost + ".example.org": false} {
		c.stdin = "protocol=" + server + "\n\n"
		if out, _ := r.run(t.Context(), c); strings.Contains(string(out), token) != want {
			t.Errorf("%q has a token: %v", server, !want)
		}
	}
	said := read(t, helped)
	holds(t, "a helper of the user", said, token)
	if !strings.Contains(said, "get\n") {
		t.Errorf("no helper was asked: %q", said)
	}
}

const (
	helperGit = "SNIPPETSYNC_TEST_GIT"
	helperLog = "SNIPPETSYNC_TEST_LOG"
)

// watchedGit runs the real Git and makes it write the arguments of each process it starts into a file.
func watchedGit(program string) int {
	cmd := exec.Command(program, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "GIT_TRACE2_EVENT="+os.Getenv(helperLog), "GIT_TRACE2_ENV_VARS=NONE")
	if err := cmd.Run(); cmd.ProcessState == nil {
		fmt.Fprintln(os.Stderr, err)
		return 127
	}
	return cmd.ProcessState.ExitCode()
}

func TestTokenShowsNowhere(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	s := newWeb(t, remote)
	dir := t.TempDir()
	log, shims := filepath.Join(dir, "arguments"), filepath.Join(dir, "bin")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(shims, "git")
	if runtime.GOOS == "windows" {
		shim += ".exe"
	}
	if err := errors.Join(os.Mkdir(shims, 0o700), os.WriteFile(shim, program, 0o700)); err != nil {
		t.Fatal(err)
	}

	token, refused := invented(), invented()
	s.set([]string{token}, []string{token}, nil)
	f, source := device(t, Entry{Name: "team", Address: webRepo})
	add(t, source, "mine")
	t.Setenv("GORACE", "atexit_sleep_ms=0") // else each call of the program below waits for a second at its end
	t.Setenv(helperGit, real)
	t.Setenv(helperLog, log)
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	setToken(t, f, webHost, "", refused)
	syncs(t, f, "team", ErrNoAccess)
	holds(t, "the state", stateOf(t, f, "team").Err.Error(), refused)
	setToken(t, f, webHost, "", token)
	syncs(t, f, "team", nil)
	if !slices.Equal(s.hosts(token), []string{webHost}) || !slices.Equal(s.hosts(refused), []string{webHost}) {
		t.Error("the tokens were not used")
	}

	arguments := read(t, log)
	for _, want := range []string{"child_start", "remote-https", "SNIPPETS_TOKEN", "push"} {
		if !strings.Contains(arguments, want) {
			t.Fatalf("the arguments are not complete, %s is missing", want)
		}
	}
	holds(t, "an argument", arguments, token, refused)
	config := read(t, filepath.Join(source.Dir(), ".git", "config"))
	if !strings.Contains(config, webRepo) {
		t.Errorf("%s", config)
	}
	nowhere(t, source.Dir(), token, refused)
	holds(t, "the list", read(t, f.list.Path()), token, refused)
}

func TestLongMessageHidesTheToken(t *testing.T) {
	isolate(t, "")
	s := newWeb(t, newRemote(t))
	token := strings.Repeat("invented", 512)
	f := newFolder(t)
	setToken(t, f, webHost, "", token)
	s.set(nil, nil, nil) // it repeats the token
	r := testRepo(t)
	r.tokens = f.tokens
	if _, _, err := r.tip(t.Context(), webRepo, "refs/heads/main"); !errors.Is(err, ErrNoAccess) || strings.Contains(err.Error(), "ntedinv") {
		t.Error(err)
	}
}

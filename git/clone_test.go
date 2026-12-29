package git_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

// secure serves handler over TLS, whose certificate git does not check, and returns its address.
func secure(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

// served makes the repository tool.git and returns a handler that serves it as git does.
func served(t *testing.T) (home string, backend http.Handler) {
	t.Helper()
	root := newRepo(t)
	home = tempDir(t)
	gitIn(t, root, "clone", "-q", "--bare", root, filepath.Join(home, "tool.git"))
	gitIn(t, root, "config", "--global", "http.sslVerify", "false")
	program, err := exec.LookPath("git")
	must(t, err)
	return home, &cgi.Handler{Path: program, Args: []string{"http-backend"},
		Env:        []string{"GIT_PROJECT_ROOT=" + home, "GIT_HTTP_EXPORT_ALL=1"},
		InheritEnv: []string{"HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "SystemRoot"}}
}

// locked lets only who logs in with password through.
func locked(password string, next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if user, given, _ := r.BasicAuth(); user != "me" || given != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	}
}

func source(t *testing.T, typed string) git.Source {
	t.Helper()
	s, err := git.ParseSource(typed)
	must(t, err)
	return s
}

// holds fails unless dir holds nothing but names.
func holds(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	must(t, err)
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, names) {
		t.Errorf("%s holds %q, want %q", dir, got, names)
	}
}

func absent(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is there, %v", name, err)
	}
}

func TestCloneBringsARepository(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home, backend := served(t)
		address := secure(t, backend.ServeHTTP) + "/tool.git"
		dir := filepath.Join(home, "a", "b")
		var mu sync.Mutex
		var progress []string
		must(t, git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(dir), Name: "my tool ü",
			Report: git.Report{Progress: func(line string, _ int) { mu.Lock(); progress = append(progress, line); mu.Unlock() }}}))
		holds(t, dir, "my tool ü")
		holds(t, filepath.Join(dir, "my tool ü"), ".git", "a.txt")
		if got := gitIn(t, filepath.Join(dir, "my tool ü"), "remote", "get-url", "origin"); got != address+"\n" {
			t.Errorf("the remote is %q", got)
		}
		if len(progress) == 0 {
			t.Error("no progress")
		}
	})
}

func TestCloneReplacesNothing(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home := isolate(t)
		putAll(t, home, map[string]string{"full/mine": "1", "file": "1"})
		must(t, os.Mkdir(filepath.Join(home, "empty"), 0o755))
		names := []string{"full", "file", "empty"}
		if !onWindows {
			must(t, os.Symlink("nowhere", filepath.Join(home, "link")))
			names = append(names, "link")
		}
		for _, name := range names {
			err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, "https://example.com/tool"), Dir: path(home), Name: name})
			if !errors.Is(err, fsys.ErrExist) {
				t.Errorf("%s: got %v", name, err)
			}
		}
		holds(t, filepath.Join(home, "full"), "mine")
		holds(t, filepath.Join(home, "empty"))
		slices.Sort(names)
		holds(t, home, names...)
	})
}

func TestCloneWithoutRights(t *testing.T) {
	if onWindows || os.Geteuid() == 0 {
		t.Skip("no folder here refuses a write")
	}
	eachHost(t, func(t *testing.T, h git.Host) {
		locked := filepath.Join(isolate(t), "locked")
		must(t, os.Mkdir(locked, 0o555))
		for _, dir := range []string{locked, filepath.Join(locked, "below")} {
			err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, "https://example.com/tool"), Dir: path(dir), Name: "tool"})
			if !errors.Is(err, fsys.ErrPermission) {
				t.Errorf("%s: got %v", dir, err)
			}
		}
		holds(t, locked)
	})
}

// TestCloneRefuses also covers a Source that did not come from ParseSource.
func TestCloneRefuses(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home := isolate(t)
		account := git.Account{User: "me", Password: "made-up"}
		const fine = "https://example.com/tool"
		for _, c := range []struct {
			spec git.CloneSpec
			want error
		}{
			{git.CloneSpec{From: git.Source{URL: "https://me:made-up@example.com/tool"}, Name: "x"}, git.ErrSourcePassword},
			{git.CloneSpec{From: git.Source{URL: "ext::sh -c id"}, Name: "x"}, git.ErrSource},
			{git.CloneSpec{From: git.Source{URL: "--upload-pack=id"}, Name: "x"}, git.ErrSource},
			{git.CloneSpec{From: git.Source{URL: "git@example.com:tool"}, Name: "x", Account: account}, git.ErrAccount},
			{git.CloneSpec{From: git.Source{URL: fine}, Name: "x", Account: git.Account{User: "me"}}, git.ErrAccount},
			{git.CloneSpec{From: git.Source{URL: fine}, Name: "x", Account: git.Account{User: "me", Password: "a\nb"}}, git.ErrAccount},
			{git.CloneSpec{From: git.Source{URL: fine}, Name: ".."}, fsys.ErrInvalid},
			{git.CloneSpec{From: git.Source{URL: fine}, Name: "a/b"}, fsys.ErrInvalid},
			{git.CloneSpec{From: git.Source{URL: fine}, Name: "x", TempPrefix: "seen"}, fsys.ErrInvalid},
		} {
			c.spec.Dir = path(home) + "/new"
			if err := git.Clone(t.Context(), h, c.spec); !errors.Is(err, c.want) || strings.Contains(err.Error(), "made-up") {
				t.Errorf("%+v: got %v", c.spec.From, err)
			}
		}
		holds(t, home)
	})
}

func TestCloneThatFailsLeavesNothing(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home, backend := served(t)
		address := secure(t, backend.ServeHTTP) + "/nothing"
		err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(home) + "/a/b", Name: "nothing"})
		var refused *git.Error
		if !errors.As(err, &refused) || refused.Text == "" || errors.Is(err, git.ErrLogin) ||
			strings.Contains(refused.Text, ".tmp") || strings.Contains(refused.Text, address) {
			t.Errorf("got %v", err)
		}
		holds(t, home, "tool.git")
	})
}

// stopClone ends a clone while the server holds back the objects, after during has seen the unfinished folder.
func stopClone(t *testing.T, h git.Host, home string, backend http.Handler, during func(temp string)) (error, string) {
	t.Helper()
	asked := make(chan struct{}, 1)
	address := secure(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte("want ")) {
			asked <- struct{}{}
			<-r.Context().Done()
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		backend.ServeHTTP(w, r)
	}) + "/tool.git"
	dir := filepath.Join(home, "all")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ended := make(chan error, 1)
	go func() {
		ended <- git.Clone(ctx, h, git.CloneSpec{From: source(t, address), Dir: path(dir), Name: "tool", TempPrefix: ".part-"})
	}()
	select {
	case <-asked:
	case err := <-ended:
		t.Fatalf("the clone ended early: %v", err)
	}
	found, err := filepath.Glob(filepath.Join(dir, ".part-*"))
	must(t, err)
	if len(found) != 1 {
		t.Fatalf("the unfinished folders are %q", found)
	}
	_, err = os.Stat(filepath.Join(found[0], ".git", "HEAD"))
	must(t, err)
	during(found[0])
	stop()
	return <-ended, found[0]
}

func TestCloneStops(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home, backend := served(t)
		if err, _ := stopClone(t, h, home, backend, func(string) {}); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
		absent(t, filepath.Join(home, "all"))
	})
}

func TestCloneReportsWhatStays(t *testing.T) {
	if !onWindows && os.Geteuid() == 0 {
		t.Skip("root may remove everything")
	}
	eachHost(t, func(t *testing.T, h git.Host) {
		home, backend := served(t)
		err, temp := stopClone(t, h, home, backend, func(temp string) {
			put(t, temp, "stuck/file", "1")
			if !onWindows {
				stuck := filepath.Join(temp, "stuck")
				must(t, os.Chmod(stuck, 0o500))
				t.Cleanup(func() { _ = os.Chmod(stuck, 0o700) })
				return
			}
			// Windows removes no file that is open.
			f, err := os.Open(filepath.Join(temp, "stuck", "file"))
			must(t, err)
			t.Cleanup(func() { _ = f.Close() })
		})
		var left *git.LeftoverError
		if !errors.As(err, &left) || left.Path != path(temp) || !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), left.Path) {
			t.Errorf("got %v", err)
		}
		absent(t, filepath.Join(home, "all", "tool"))
	})
}

func TestCloneWithoutALogin(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home, backend := served(t)
		address := secure(t, locked(rand.Text(), backend)) + "/tool.git"
		wrong := rand.Text()
		for _, account := range []git.Account{{}, {User: "me", Password: wrong}} {
			err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(home), Name: "new", Account: account})
			want := git.ErrLogin
			if account != (git.Account{}) && onWindows && strings.HasSuffix(t.Name(), "/over") {
				want = errors.ErrUnsupported
			}
			if !errors.Is(err, want) || strings.Contains(err.Error(), wrong) {
				t.Errorf("got %v, want %v", err, want)
			}
		}
		holds(t, home, "tool.git")
	})
}

// commandLines is the list of the command lines of all processes.
func commandLines(t *testing.T) string {
	out, err := exec.Command("ps", "-A", "-ww", "-o", "args").Output()
	if err != nil {
		t.Error(err)
	}
	return string(out)
}

// TestCloneKeepsTheAccountToItself looks for the password everywhere while and after git uses it.
func TestCloneKeepsTheAccountToItself(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		if onWindows && strings.HasSuffix(t.Name(), "/over") {
			t.Skip("an account is refused here, see TestCloneWithoutALogin")
		}
		home, backend := served(t)
		password := "made up " + rand.Text()
		var mu sync.Mutex
		var seen, said string
		address := secure(t, locked(password, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !onWindows {
				list := commandLines(t)
				mu.Lock()
				seen += list
				mu.Unlock()
			}
			backend.ServeHTTP(w, r)
		}))) + "/tool.git"
		marks := tempDir(t)
		mark := filepath.ToSlash(marks)
		gitIn(t, home, "config", "--global", "credential.helper", "!f() { cat >>'"+mark+"/helper'; }; f")
		script(t, filepath.Join(marks, "hooks"), "post-checkout", "env >'"+mark+"/hook'")
		gitIn(t, home, "config", "--global", "core.hooksPath", mark+"/hooks")
		report := func(line string) { mu.Lock(); said += line + "\n"; mu.Unlock() }
		must(t, git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(home), Name: "new",
			Account: git.Account{User: "me", Password: password},
			Report:  git.Report{Say: report, Progress: func(line string, _ int) { report(line) }}}))
		if !onWindows && !strings.Contains(seen, address) {
			t.Error("the list of processes does not show the clone")
		}
		secret := strings.TrimPrefix(password, "made up ")
		for name, text := range map[string]string{"a list of processes": seen, "a report": said} {
			if strings.Contains(text, secret) {
				t.Errorf("%s shows the password", name)
			}
		}
		must(t, filepath.WalkDir(filepath.Join(home, "new"), func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(name)
			if bytes.Contains(data, []byte(secret)) || bytes.Contains(data, []byte("credential")) && d.Name() == "config" {
				t.Errorf("%s keeps the account", name)
			}
			return err
		}))
		holds(t, marks, "hooks") // neither the helper of the user nor a hook ran
	})
}

func TestAccountGoesToNoOtherHost(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		if onWindows && strings.HasSuffix(t.Name(), "/over") {
			t.Skip("an account is refused here")
		}
		home, _ := served(t)
		var mu sync.Mutex
		var asked, shown int
		other := secure(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			asked++
			if r.Header.Get("Authorization") != "" {
				shown++
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
		})
		// The same server under another name.
		other = strings.Replace(other, "127.0.0.1", "localhost", 1)
		password := rand.Text()
		// It redirects only after it has got the account.
		redirecting := secure(t, locked(password, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other+r.URL.RequestURI(), http.StatusFound)
		})))
		gitIn(t, home, "config", "--global", "url."+other+"/.insteadOf", "https://example.com/")
		for _, address := range []string{redirecting + "/tool.git", "https://example.com/tool.git"} {
			err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(home), Name: "new",
				Account: git.Account{User: "me", Password: password}})
			if !errors.Is(err, git.ErrLogin) {
				t.Errorf("%s: got %v", address, err)
			}
		}
		if asked < 2 || shown != 0 {
			t.Errorf("the other host was asked %d times and saw the account %d times", asked, shown)
		}
	})
}

// TestCloneRunsNoTransportProgram proves that a rewritten address brings back neither a program nor a local path.
func TestCloneRunsNoTransportProgram(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home, _ := served(t)
		proof := filepath.Join(home, "proof")
		gitIn(t, home, "config", "--global", "url.ext::git init "+filepath.ToSlash(proof)+" .insteadOf", "https://evil.example/")
		gitIn(t, home, "config", "--global", "url."+filepath.ToSlash(home)+"/.insteadOf", "https://local.example/")
		gitIn(t, home, "config", "--global", "protocol.ext.allow", "always")
		for _, address := range []string{"https://evil.example/x", "https://local.example/tool.git"} {
			err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(home), Name: "x"})
			var refused *git.Error
			if !errors.As(err, &refused) || !strings.Contains(refused.Text, "not allowed") {
				t.Errorf("%s: got %v", address, err)
			}
		}
		holds(t, home, "tool.git")
	})
}

func TestCloneOverSSH(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home, _ := served(t)
		fakeSSH(t, `for last; do :; done; exec sh -c "$last"`)
		far := filepath.ToSlash(home) + "/tool.git"
		for name, address := range map[string]string{"short": "git@example.com:" + far, "long": "ssh://git@example.com" + far} {
			must(t, git.Clone(t.Context(), h, git.CloneSpec{From: source(t, address), Dir: path(home) + "/all", Name: name}))
		}
		holds(t, filepath.Join(home, "all"), "long", "short")
		for said, login := range map[string]bool{"git@example.com: Permission denied (publickey).": true,
			"Host key verification failed.": true, "ssh: Could not resolve hostname": false} {
			fakeSSH(t, "echo '"+said+"' >&2; exit 255")
			err := git.Clone(t.Context(), h, git.CloneSpec{From: source(t, "git@example.com:tool"), Dir: path(home), Name: "new"})
			if err == nil || !strings.Contains(err.Error(), said) || errors.Is(err, git.ErrLogin) != login {
				t.Errorf("%s: got %v", said, err)
			}
		}
		absent(t, filepath.Join(home, "new"))
	})
}

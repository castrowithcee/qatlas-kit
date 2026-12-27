package snippetsync

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// isolate gives Git a home and a configuration of the test, with the given lines, and none of the person who runs it.
func isolate(t *testing.T, config string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, entry := range os.Environ() {
		if name, value, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, value) // restores it
			_ = os.Unsetenv(name)
		}
	}
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	write(t, filepath.Join(home, "config"), config)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

const person = "[user]\n\tname = Ada Example\n\temail = ada@example.com\n"

// git runs Git the way a person does, in dir.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := tryGit(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

func tryGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_EDITOR=true", "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=core.autocrlf", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=commit.gpgSign", "GIT_CONFIG_VALUE_1=false")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func testRepo(t *testing.T) *repo {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "--quiet")
	program, err := findGit(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r, err := openRepo(t.Context(), program, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCancelEndsEveryProcess(t *testing.T) {
	isolate(t, "")
	r := testRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	started := filepath.Join(r.dir, "started")
	cancelled := make(chan time.Time, 1)
	go func() {
		for {
			if _, err := os.Lstat(started); err == nil || t.Context().Err() != nil {
				cancelled <- time.Now()
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	// The shell and sleep keep the output open, so the call ends before killDelay only if they are gone.
	_, err := r.run(ctx, call{args: []string{"hang"}, config: []string{"alias.hang=!echo >started; sleep 60; echo done"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if took := time.Since(<-cancelled); took >= killDelay {
		t.Errorf("a process stayed for %v", took)
	}
}

func TestOutputIsLimited(t *testing.T) {
	isolate(t, "")
	r := testRepo(t)
	if err := os.WriteFile(filepath.Join(r.dir, "big"), make([]byte, maxOutput+1), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := r.answer(t.Context(), call{args: []string{"hash-object", "-w", "big"}})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := r.run(t.Context(), call{args: []string{"cat-file", "blob", id}}); err == nil || out != nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("%d bytes, %v", len(out), err)
	}
	var end tail
	for range maxMessage {
		_, _ = end.Write([]byte("abc"))
	}
	_, _ = end.Write([]byte("fatal: x"))
	if len(end.kept) != maxMessage || !strings.HasSuffix(string(end.kept), "abcfatal: x") {
		t.Errorf("%d bytes are kept", len(end.kept))
	}
}

func TestProtocolsAreLimited(t *testing.T) {
	isolate(t, "[protocol]\n\tallow = always\n")
	r := testRepo(t)
	other := t.TempDir()
	git(t, other, "init", "--quiet", "--bare")
	ask := func(address, protocols string) error {
		_, err := r.run(t.Context(), call{args: []string{"ls-remote", address}, protocols: protocols, outside: true})
		return err
	}
	if err := ask(other, "file"); err != nil {
		t.Error(err)
	}
	for _, refused := range [][2]string{{other, ""}, {other, "https:ssh"}, {"ext::echo x", "https:ssh"}} {
		if err := ask(refused[0], refused[1]); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%v: %v", refused, err)
		}
	}
}

func TestGitDoesNotAsk(t *testing.T) {
	asked := filepath.ToSlash(filepath.Join(t.TempDir(), "asked"))
	isolate(t, "[core]\n\taskPass = echo >"+asked+"; echo\n")
	t.Setenv("GIT_ASKPASS", "echo >"+asked+"; echo")
	t.Setenv("SSH_ASKPASS", "echo >"+asked+"; echo")
	t.Setenv("GIT_TERMINAL_PROMPT", "1")
	r := testRepo(t)
	_, err := r.run(t.Context(), call{args: []string{"credential", "fill"}, stdin: "protocol=https\nhost=example.com\nusername=ada\n\n"})
	if err == nil {
		t.Error("there is a password")
	}
	if _, err := os.Lstat(asked); err == nil {
		t.Error("a program asked for the password")
	}
}

func TestLoginOfTheUserStays(t *testing.T) {
	isolate(t, "[credential]\n\thelper = \"!f() { echo password=invented; }; f\"\n")
	r := testRepo(t)
	out, err := r.run(t.Context(), call{args: []string{"credential", "fill"}, stdin: "protocol=https\nhost=example.com\nusername=ada\n\n"})
	if err != nil || !strings.Contains(string(out), "password=invented") {
		t.Errorf("%q, %v", out, err)
	}
	env := r.environment([]string{"SSH_AUTH_SOCK=/a", "HOME=/b", "GIT_SSH_COMMAND=c", "GIT_CONFIG_GLOBAL=d"}, call{})
	for _, want := range []string{"SSH_AUTH_SOCK=/a", "HOME=/b", "GIT_SSH_COMMAND=c", "GIT_CONFIG_GLOBAL=d"} {
		if !slices.Contains(env, want) {
			t.Errorf("%s is lost", want)
		}
	}
}

func TestEnvironmentLeadsNowhereElse(t *testing.T) {
	r := &repo{dir: filepath.FromSlash("/source")}
	env := r.environment([]string{
		"GIT_DIR=/x", "git_work_tree=/x", "GIT_INDEX_FILE=/x", "GIT_OBJECT_DIRECTORY=/x", "GIT_COMMON_DIR=/x", "GIT_NAMESPACE=x",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=/x", "GIT_CONFIG_PARAMETERS=x", "GIT_CONFIG_COUNT=1", "GIT_CONFIG=/x", "GIT_EXEC_PATH=/x",
		"GIT_TRACE=/x", "GIT_TEMPLATE_DIR=/x", "GIT_EXTERNAL_DIFF=/x", "GIT_AUTHOR_NAME=x", "GIT_SSL_NO_VERIFY=x",
		"GIT_ALLOW_PROTOCOL=ext", "SSH_ASKPASS=/x", "LANGUAGE=x",
	}, call{})
	for _, entry := range env {
		if strings.HasSuffix(entry, "=x") || strings.HasSuffix(entry, "=/x") || strings.HasSuffix(entry, "=ext") || entry == "GIT_CONFIG_COUNT=1" {
			t.Errorf("%s comes from the environment", entry)
		}
	}
	for _, want := range []string{"GIT_DIR=/source/.git", "GIT_WORK_TREE=/source", "GIT_ALLOW_PROTOCOL=none", "LC_ALL=C"} {
		if !slices.Contains(env, want) {
			t.Errorf("%s is missing", want)
		}
	}
}

func TestFilterThatCannotBeTurnedOffIsRefused(t *testing.T) {
	isolate(t, "[filter \"a=b\"]\n\tclean = cat\n")
	program, err := findGit(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openRepo(t.Context(), program, t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "turned off") {
		t.Error(err)
	}
}

func TestMessageOfGitIsClean(t *testing.T) {
	isolate(t, "")
	r := testRepo(t)
	_, err := r.run(t.Context(), call{args: []string{"fetch", "https://user:hunter2@example.com/a?token=hunter2"}})
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Error(err)
	}
	var failed *gitError
	if !errors.As(err, &failed) || failed.code != 128 || failed.message == "" {
		t.Errorf("%#v", err)
	}
}

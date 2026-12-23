//go:build unix

package sudosftp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeSudo stands in for sudo. It gives no rights and logs into the folder it gets in place of LOG, where files
// say how it behaves.
const fakeSudo = `#!/bin/sh
log='LOG'
echo "$*" >>"$log/calls"
if [ "$2" = -n ]; then [ -e "$log/nopasswd" ]; exit; fi
prompt=$4; shift 7
if [ -e "$log/strange" ]; then
	printf 'Verification code: ' >&2
	read -r got && echo "$got" >>"$log/sent"
	exit 1
fi
if { [ ! -e "$log/nopasswd" ] && [ ! -e "$log/silent" ]; } || [ -e "$log/liar" ]; then
	echo 'We trust you have received the usual lecture.' >&2
	tries=0
	while printf %s "$prompt" >&2; read -r got; do
		echo "$got" >>"$log/sent"
		if [ "$got" = invented-right ]; then break; fi
		tries=$((tries+1))
		if [ $tries = 3 ]; then echo 'sudo: 3 incorrect password attempts' >&2; exit 1; fi
		echo 'Sorry, try again.' >&2
	done
fi
if [ -e "$log/denied" ]; then echo 'me is not in the sudoers file.' >&2; exit 1; fi
: >"$log/ran"
exec "$@"
`

const firstPacket = "first-packet"

// host is this host with a fake sudo, a fake service and a person who answers.
type host struct {
	t         *testing.T
	bin, log  string
	questions []Question
	answer    func(Question) ([]byte, error)
}

// newHost puts only fakes and cat into PATH, so that no real sudo can be found, whatever goes wrong.
func newHost(t *testing.T, behaves ...string) *host {
	t.Helper()
	h := &host{t: t, bin: t.TempDir(), log: t.TempDir(), answer: func(Question) ([]byte, error) { return []byte("invented-right"), nil }}
	cat, err := exec.LookPath("cat")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cat, filepath.Join(h.bin, "cat")); err != nil {
		t.Fatal(err)
	}
	h.program("id", "#!/bin/sh\necho 1000\n")
	h.program("sudo", strings.ReplaceAll(fakeSudo, "LOG", h.log))
	h.program("server", "#!/bin/sh\nprintf "+firstPacket+"\nexec cat\n")
	old := servers
	servers = filepath.Join(h.bin, "absent") + " " + filepath.Join(h.bin, "server")
	t.Cleanup(func() { servers = old })
	t.Setenv("PATH", h.bin)
	t.Setenv("BASH_ENV", "")
	t.Setenv("ENV", "")
	if found, err := exec.LookPath("sudo"); err != nil || found != filepath.Join(h.bin, "sudo") {
		t.Fatalf("sudo in PATH is %q, %v", found, err)
	}
	for _, name := range behaves {
		if err := os.WriteFile(filepath.Join(h.log, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *host) program(name, text string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.bin, name), []byte(text), 0o700); err != nil {
		h.t.Fatal(err)
	}
}

func (h *host) read(name string) string {
	data, _ := os.ReadFile(filepath.Join(h.log, name))
	return string(data)
}

func (h *host) ask(_ context.Context, q Question) ([]byte, error) {
	h.questions = append(h.questions, q)
	return h.answer(q)
}

func (h *host) open(o Options) (io.ReadWriteCloser, error) {
	if o.Ask == nil {
		o.Ask = h.ask
	}
	return Open(h.t.Context(), o)
}

// usable checks that the stream begins with the service and carries data to it.
func (h *host) usable(stream io.ReadWriteCloser, err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
	defer stream.Close()
	got := make([]byte, len(firstPacket))
	if _, err := io.ReadFull(stream, got); err != nil || string(got) != firstPacket {
		h.t.Fatalf("first bytes %q, %v", got, err)
	}
	if _, err := io.WriteString(stream, "request"); err != nil {
		h.t.Fatal(err)
	}
	got = make([]byte, len("request"))
	if _, err := io.ReadFull(stream, got); err != nil || string(got) != "request" {
		h.t.Fatalf("echo %q, %v", got, err)
	}
}

func (h *host) asked(want ...Question) {
	h.t.Helper()
	if !slices.Equal(h.questions, want) {
		h.t.Errorf("asked %+v, want %+v", h.questions, want)
	}
}

var (
	password = Question{Password: true}
	again    = Question{Password: true, Again: true}
	consent  = Question{}
)

func TestPassword(t *testing.T) {
	h := newHost(t)
	var given [][]byte
	h.answer = func(Question) ([]byte, error) {
		text := []byte([]string{"invented-wrong", "invented-right"}[len(given)])
		given = append(given, text)
		return text, nil
	}
	h.usable(h.open(Options{}))
	h.asked(password, again)
	for _, text := range given {
		if len(bytes.Trim(text, "\x00")) > 0 {
			t.Error("the password stays in memory")
		}
	}
	if got := h.read("sent"); got != "invented-wrong\ninvented-right\n" {
		t.Errorf("sent %q", got)
	}
	calls := h.read("calls")
	if strings.Contains(calls, "invented-") || !strings.Contains(calls, "-k -n -l\n-k -S -p ") {
		t.Errorf("arguments of sudo:\n%s", calls)
	}
}

func TestThreeWrongPasswords(t *testing.T) {
	h := newHost(t)
	h.answer = func(Question) ([]byte, error) { return []byte("invented-wrong"), nil }
	_, err := h.open(Options{})
	if !errors.Is(err, ErrWrong) || strings.Contains(err.Error(), "invented-wrong") {
		t.Errorf("error %v", err)
	}
	h.asked(password, again, again)
}

func TestDeclined(t *testing.T) {
	for _, behaves := range []string{"ordinary", "nopasswd", "silent"} {
		h := newHost(t, behaves)
		h.answer = func(Question) ([]byte, error) { return nil, errors.New("no") }
		if _, err := h.open(Options{}); !errors.Is(err, ErrDeclined) {
			t.Errorf("%s: error %v", behaves, err)
		}
		if _, err := Open(t.Context(), Options{}); !errors.Is(err, ErrDeclined) {
			t.Errorf("%s without Ask: error %v", behaves, err)
		}
		if h.read("sent") != "" {
			t.Errorf("%s: sent %q", behaves, h.read("sent"))
		}
	}
}

func TestContextEndsTheQuestion(t *testing.T) {
	h := newHost(t)
	ctx, leave := context.WithCancel(t.Context())
	_, err := Open(ctx, Options{Ask: func(asking context.Context, _ Question) ([]byte, error) {
		leave()
		<-asking.Done()
		return nil, asking.Err()
	}})
	if !errors.Is(err, context.Canceled) || h.read("sent") != "" {
		t.Errorf("error %v, sent %q", err, h.read("sent"))
	}
}

func TestConsentWithoutPassword(t *testing.T) {
	for _, behaves := range []string{"nopasswd", "silent"} {
		h := newHost(t, behaves)
		h.answer = func(Question) ([]byte, error) { return nil, nil }
		h.usable(h.open(Options{}))
		h.asked(consent)
		if h.read("sent") != "" {
			t.Errorf("%s: sent %q", behaves, h.read("sent"))
		}
	}
}

// The list of sudo may need no password although the service does.
func TestListOfSudoIsWrong(t *testing.T) {
	h := newHost(t, "nopasswd", "liar")
	h.usable(h.open(Options{}))
	h.asked(consent, password)
}

func TestPasswordWithLineBreak(t *testing.T) {
	h := newHost(t)
	h.answer = func(Question) ([]byte, error) { return []byte("invented-right\nmore"), nil }
	if _, err := h.open(Options{}); !errors.Is(err, ErrFailed) || h.read("sent") != "" {
		t.Errorf("error %v, sent %q", err, h.read("sent"))
	}
}

func TestNotAllowed(t *testing.T) {
	h := newHost(t, "denied")
	if _, err := h.open(Options{}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("error %v", err)
	}
}

func TestNoSudo(t *testing.T) {
	h := newHost(t)
	if err := os.Remove(filepath.Join(h.bin, "sudo")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.open(Options{}); !errors.Is(err, ErrNoSudo) {
		t.Errorf("error %v", err)
	}
	h.asked()
}

func TestNoServer(t *testing.T) {
	h := newHost(t)
	servers = filepath.Join(h.bin, "absent")
	if _, err := h.open(Options{}); !errors.Is(err, ErrNoServer) {
		t.Errorf("error %v", err)
	}
}

func TestAlreadyRoot(t *testing.T) {
	h := newHost(t)
	h.program("id", "#!/bin/sh\necho 0\n")
	if _, err := h.open(Options{}); !errors.Is(err, ErrRoot) {
		t.Errorf("error %v", err)
	}
	h.asked()
	if h.read("calls") != "" {
		t.Error("root used sudo")
	}
}

func TestPatience(t *testing.T) {
	h := newHost(t, "strange")
	if _, err := h.open(Options{Patience: time.Second}); !errors.Is(err, ErrFailed) {
		t.Errorf("error %v", err)
	}
	h.asked()
	if h.read("sent") != "" {
		t.Errorf("sent %q", h.read("sent"))
	}
	if _, err := h.open(Options{Patience: -1}); err == nil {
		t.Error("a negative patience was taken")
	}
}

// startFile is this host behind start files that run text before the script.
type startFile func(script string) string

func (f startFile) Start(ctx context.Context, script string, said io.Writer) (io.ReadWriteCloser, error) {
	return Device{}.Start(ctx, f(script)+"\n"+script, said)
}

func TestNoiseOfStartFiles(t *testing.T) {
	quoted := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	for name, noise := range map[string]startFile{
		"text without a line end": func(string) string { return "printf 'Welcome '; printf 'motd ' >&2" },
		"tracing":                 func(string) string { return "set -xv" },
		"the script itself": func(s string) string {
			return "printf '%s\\n' " + quoted(s) + "; printf '%s\\n' " + quoted(s) + " >&2"
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			h.usable(h.open(Options{Starter: noise}))
			h.asked(password)
		})
	}
}

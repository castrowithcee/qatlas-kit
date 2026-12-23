package sudosftp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// servers are the places of the SFTP service: Debian and Ubuntu, RHEL, SUSE and Arch, macOS. Tests replace them.
var servers = "/usr/lib/openssh/sftp-server /usr/libexec/openssh/sftp-server /usr/lib/ssh/sftp-server /usr/libexec/sftp-server"

// The words the script says after its mark.
const (
	wordRoot     = "root"     // the user is root
	wordNoSudo   = "nosudo"   // there is no sudo
	wordAsk      = "ask"      // sudo wants no password; the script waits for a line
	wordReady    = "ready"    // what follows is the SFTP service with the rights of root
	wordNoServer = "noserver" // there is no such service
	wordPassword = "password" // the prompt of sudo, on the error output
)

// script starts the service. The mark is split so that a repeat of the script text does not contain it, and
// each word starts on a line of its own, also after noise without a line end.
func script(mark string) string {
	half := len(mark) / 2
	return `set +xv
LC_ALL=C; export LC_ALL
m='` + mark[:half] + `''` + mark[half:] + `'
say() { printf '\n%s %s\n' "$m" "$1"; }
if [ "$(id -u)" = 0 ]; then say ` + wordRoot + `; exit; fi
command -v sudo >/dev/null 2>&1 || { say ` + wordNoSudo + `; exit; }
if sudo -k -n -l </dev/null >/dev/null 2>&1; then say ` + wordAsk + `; read -r go || exit; fi
exec sudo -k -S -p "$m ` + wordPassword + `" -u root -- /bin/sh -c 'for s in ` + servers + `; do
if [ -x "$s" ]; then printf "\n%s ` + wordReady + `\n" "$1"; exec "$s"; fi
done; printf "\n%s ` + wordNoServer + `\n" "$1"' sh "$m"
`
}

// launch is one start of the service.
type launch struct {
	Options
	stream io.ReadWriteCloser
	// agreed says that the person wants sudo, and sent that a password went to it.
	agreed, sent bool
}

// run returns the service once it is ready. The password goes only to a prompt with the mark.
func (l *launch) run(ctx context.Context) (io.ReadWriteCloser, error) {
	mark := rand.Text()
	said := &output{prompt: []byte(mark + " " + wordPassword), seen: make(chan struct{}, 16)}
	stream, err := l.Starter.Start(ctx, script(mark), said)
	if err != nil {
		return nil, err
	}
	l.stream = stream
	out := bufio.NewReader(stream)
	words, ended := make(chan string, 4), make(chan struct{})
	go listen(out, mark, words, ended)
	for err == nil {
		select {
		case <-ctx.Done():
			err = context.Cause(ctx)
		case <-time.After(l.Patience):
			err = &Error{Kind: ErrFailed, Detail: said.last()}
		case <-said.seen:
			err = l.password(ctx, ended)
		case word := <-words:
			var ready bool
			if ready, err = l.hear(ctx, ended, word); ready {
				return &begun{stream, out}, nil
			}
		case <-ended:
			if len(words) == 0 {
				err = said.reason()
			}
		}
	}
	_ = stream.Close()
	return nil, err
}

// hear acts on a word of the script.
func (l *launch) hear(ctx context.Context, ended <-chan struct{}, word string) (ready bool, err error) {
	switch word {
	case wordRoot:
		return false, ErrRoot
	case wordNoSudo:
		return false, &Error{Kind: ErrNoSudo}
	case wordNoServer:
		return false, &Error{Kind: ErrNoServer}
	case wordAsk:
		text, ok, err := l.ask(ctx, ended, Question{})
		clear(text)
		if ok {
			l.agreed = true
			_, _ = io.WriteString(l.stream, "\n")
		}
		return false, err
	case wordReady:
		// sudo asked for nothing although its list said otherwise. The service does nothing before the first
		// packet. ended is closed by now, as nothing more is listened for.
		if !l.agreed {
			text, ok, err := l.ask(ctx, nil, Question{})
			clear(text)
			return ok, err
		}
		return true, nil
	}
	return false, nil
}

// password answers a prompt of sudo.
func (l *launch) password(ctx context.Context, ended <-chan struct{}) error {
	text, ok, err := l.ask(ctx, ended, Question{Password: true, Again: l.sent})
	defer clear(text)
	if !ok {
		return err
	}
	// The rest after a line break would reach whatever reads the input next.
	if bytes.ContainsAny(text, "\r\n") {
		return fmt.Errorf("%w: the password holds a line break", ErrFailed)
	}
	l.agreed, l.sent = true, true
	line := make([]byte, len(text)+1)
	defer clear(line)
	copy(line, text)
	line[len(text)] = '\n'
	// A failed write shows in the end of the script.
	_, _ = l.stream.Write(line)
	return nil
}

// ask puts q to the person. ok says yes; without it and without an error the script ended first, which run
// hears of.
func (l *launch) ask(ctx context.Context, ended <-chan struct{}, q Question) (text []byte, ok bool, err error) {
	select {
	case <-ended:
		return nil, false, nil
	default:
	}
	asking, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		select {
		case <-ended:
			stop()
		case <-asking.Done():
		}
	}()
	text, err = l.Ask(asking, q)
	switch {
	case ctx.Err() != nil:
		return text, false, context.Cause(ctx)
	case err != nil && asking.Err() != nil:
		return text, false, nil
	case err != nil:
		return text, false, ErrDeclined
	}
	return text, true, nil
}

// maxNoise bounds what may come before the last word, such as the text of a start file.
const maxNoise = 64 << 10

// listen passes on the words of the script. It stops after one that ends the script or begins the protocol, so
// that nothing of that is lost.
func listen(out *bufio.Reader, mark string, words chan<- string, ended chan<- struct{}) {
	defer close(ended)
	whole := true // the next piece begins a line
	for noise := 0; noise < maxNoise; {
		line, err := out.ReadSlice('\n')
		noise += len(line)
		if word, ok := strings.CutPrefix(string(line), mark+" "); ok && whole && err == nil {
			word = strings.TrimRight(word, "\r\n")
			words <- word
			if word != wordAsk {
				return
			}
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return
		}
		whole = err == nil
	}
}

// begun is the service behind the words of the script.
type begun struct {
	io.ReadWriteCloser
	out *bufio.Reader
}

func (b *begun) Read(p []byte) (int, error) { return b.out.Read(p) }

// output takes the error output and tells about each prompt of sudo in it.
type output struct {
	prompt []byte
	seen   chan struct{}

	mu   sync.Mutex
	text []byte
	// looked is how much of text holds no prompt that is still to be told.
	looked int
}

// maxSaid bounds what is kept.
const maxSaid = 64 << 10

func (o *output) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.text = append(o.text, b...)
	for {
		i := bytes.Index(o.text[o.looked:], o.prompt)
		if i < 0 {
			break
		}
		o.looked += i + len(o.prompt)
		select {
		case o.seen <- struct{}{}:
		default:
		}
	}
	if drop := len(o.text) - maxSaid; drop > 0 {
		o.text = o.text[drop:]
		o.looked = max(o.looked-drop, 0)
	}
	return len(b), nil
}

// last is the end of what sudo said, without the prompts.
func (o *output) last() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var lines []string
	for line := range strings.Lines(strings.ReplaceAll(string(o.text), string(o.prompt), "\n")) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines[max(len(lines)-2, 0):], "\n")
}

// reasons are the words of sudo and of sudo-rs, with LC_ALL=C.
var reasons = []struct {
	words string
	kind  error
}{
	{"incorrect password attempt", ErrWrong}, {"incorrect authentication attempt", ErrWrong},
	{"is not in the sudoers file", ErrNotAllowed}, {"may not run sudo", ErrNotAllowed}, {"is not allowed to ", ErrNotAllowed},
	{"I'm sorry ", ErrNotAllowed},
}

// reason is why the script ended.
func (o *output) reason() error {
	last := o.last()
	for _, r := range reasons {
		if strings.Contains(last, r.words) {
			return &Error{Kind: r.kind}
		}
	}
	return &Error{Kind: ErrFailed, Detail: last}
}

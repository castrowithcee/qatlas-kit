package sudosftp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// scripted is a Starter without a shell. It says what says returns for the mark and then ends, unless a line
// is wanted first.
type scripted struct {
	says func(mark string) (stdout, stderr string)
	wait bool

	mu    sync.Mutex
	input bytes.Buffer
}

var split = regexp.MustCompile(`(?m)^m='([A-Z2-7]+)''([A-Z2-7]+)'$`)

func (s *scripted) Start(_ context.Context, script string, said io.Writer) (io.ReadWriteCloser, error) {
	m := split.FindStringSubmatch(script)
	if m == nil {
		return nil, errors.New("no mark in the script")
	}
	if strings.Contains(script, m[1]+m[2]) {
		return nil, errors.New("the script holds the whole mark")
	}
	stdout, stderr := s.says(m[1] + m[2])
	_, _ = io.WriteString(said, stderr)
	r, w := io.Pipe()
	got := make(chan struct{})
	go func() {
		_, _ = io.WriteString(w, stdout)
		if s.wait {
			<-got
		}
		_ = w.Close()
	}()
	return &scriptedStream{PipeReader: r, s: s, got: sync.OnceFunc(func() { close(got) })}, nil
}

type scriptedStream struct {
	*io.PipeReader
	s   *scripted
	got func()
}

func (c *scriptedStream) Write(p []byte) (int, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	defer c.got()
	return c.s.input.Write(p)
}

func (c *scriptedStream) Close() error { c.got(); return c.PipeReader.Close() }

func TestPasswordGoesOnlyToThePromptWithTheMark(t *testing.T) {
	foreign := &scripted{says: func(mark string) (string, string) {
		return "", "Password: \n[sudo] password for user: \n" + strings.Repeat("A", len(mark)) + " password\n" + mark + "\npassword"
	}}
	_, err := Open(t.Context(), Options{Starter: foreign, Ask: func(context.Context, Question) ([]byte, error) {
		t.Error("asked without the prompt")
		return []byte("invented-right"), nil
	}})
	if !errors.Is(err, ErrFailed) || foreign.input.Len() != 0 {
		t.Errorf("error %v, input %q", err, foreign.input.String())
	}

	own := &scripted{wait: true, says: func(mark string) (string, string) { return "", mark + " password" }}
	_, err = Open(t.Context(), Options{Starter: own, Ask: func(context.Context, Question) ([]byte, error) {
		return []byte("invented-right"), nil
	}})
	if !errors.Is(err, ErrFailed) || own.input.String() != "invented-right\n" {
		t.Errorf("error %v, input %q", err, own.input.String())
	}
}

func TestMarkWithinNoiseIsNoWord(t *testing.T) {
	s := &scripted{says: func(mark string) (string, string) {
		long := strings.Repeat("x", 4096) // fills the read buffer, so that the mark begins the next piece
		return "trace: " + mark + " ready\n" + long + mark + " ready\n" + mark + " ready", ""
	}}
	if _, err := Open(t.Context(), Options{Starter: s}); !errors.Is(err, ErrFailed) {
		t.Errorf("error %v", err)
	}
}

// A Starter of the application works on every platform, also where Device does not.
func TestStarterOfTheApplication(t *testing.T) {
	s := &scripted{says: func(mark string) (string, string) { return "\n" + mark + " ready\nfirst-packet", "" }}
	asked := 0
	stream, err := Open(t.Context(), Options{Starter: s, Ask: func(_ context.Context, q Question) ([]byte, error) {
		asked++
		if q != (Question{}) {
			t.Errorf("asked %+v, want consent", q)
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	got, err := io.ReadAll(stream)
	if err != nil || string(got) != "first-packet" || asked != 1 {
		t.Errorf("stream %q, %v, asked %d times", got, err, asked)
	}
}

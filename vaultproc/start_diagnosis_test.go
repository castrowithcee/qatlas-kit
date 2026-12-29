//go:build linux || darwin || windows

// A start that runs into its timeout says nothing about the process. So every helper process notes the stations
// it reached in a file, and every few seconds the stacks of its goroutines; a failed test logs both.

package vaultproc

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/background"
)

const (
	diagnosisEnv      = "VAULT_PROCESS_DIAGNOSIS"       // the file the helper processes write to
	diagnosisAfterEnv = "VAULT_PROCESS_DIAGNOSIS_AFTER" // how often they write their stacks
	// Well before background.DefaultTimeout, the shortest timeout a start of these tests waits for.
	diagnosisAfter = 5 * time.Second
	stacksEnd      = "end of the stacks\n"
)

// A package variable, so that the first station is noted before any test code runs: without it, the process
// stood before the initialization of this package.
var _ = startDiagnosis()

func startDiagnosis() bool {
	if os.Getenv(diagnosisEnv) == "" {
		return false
	}
	station("test program started")
	after, err := time.ParseDuration(os.Getenv(diagnosisAfterEnv))
	if err != nil {
		after = diagnosisAfter
	}
	go func() {
		for {
			time.Sleep(after)
			writeStacks()
		}
	}()
	return true
}

// note appends text to the file, if there is one. It opens it each time, so it holds no descriptor the start
// could be confused by.
func note(text string) {
	f, err := os.OpenFile(os.Getenv(diagnosisEnv), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(text)
}

func station(name string) {
	note(fmt.Sprintf("%s process %d: %s\n", time.Now().Format("15:04:05.000"), os.Getpid(), name))
}

// writeStacks uses the profile form with debug 1: function names and lines only, no argument values that
// could carry the key or the document.
func writeStacks() {
	var b bytes.Buffer
	_ = pprof.Lookup("goroutine").WriteTo(&b, 1)
	note(fmt.Sprintf("stacks of process %d:\n%s%s", os.Getpid(), b.String(), stacksEnd))
}

// noteRun notes the stations of Run that a test reaches from outside without changing what Run does.
func noteRun(opts *RunOptions) {
	adjust := opts.adjust
	opts.adjust = func(s *Server) {
		station("handover read and opened, so Harden returned")
		if adjust != nil {
			adjust(s)
		}
		accept := s.beforeAccept
		var once sync.Once
		s.beforeAccept = func() {
			once.Do(func() { station("channel open, reported, serving") })
			if accept != nil {
				accept()
			}
		}
	}
	station("calling Run, before Harden")
}

// diagnose makes the helper processes t starts from now on write their diagnosis, and logs it if t fails.
func diagnose(t *testing.T) {
	t.Helper()
	// Not t.TempDir: a process that is still ending may write while the directory is removed.
	dir, err := os.MkdirTemp("", "vp-diagnosis-")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "stations")
	t.Setenv(diagnosisEnv, file)
	t.Cleanup(func() {
		if t.Failed() {
			data, _ := os.ReadFile(file)
			t.Logf("helper processes (nothing here: none started, or it stood before the test code):\n%s", data)
		}
		_ = os.RemoveAll(dir)
	})
}

// haltHelper is where the helper of mode "serve-halted" stands for good, with the state already read.
func haltHelper(*Server) { select {} }

func TestDiagnosisShowsWhereAHaltedHelperStands(t *testing.T) {
	e, id := testEndpoint(t), newIdentity(t)
	file := os.Getenv(diagnosisEnv) // set by testEndpoint
	state, err := encodeState(State{Identity: id, Document: []byte(testDocument)})
	if err != nil {
		t.Fatal(err)
	}
	cmd := helperCommand("serve-halted", e)
	cmd.Env = append(cmd.Env, diagnosisAfterEnv+"=200ms")
	ctx, cancel := context.WithCancel(testContext(t))
	ended := make(chan error, 1)
	go func() {
		_, err := background.Start(ctx, cmd, state, background.Options{Timeout: eventLimit})
		ended <- err
	}()
	defer cancel()
	var log string
	eventually(t, "the stacks", func() bool {
		data, _ := os.ReadFile(file)
		log = string(data)
		return strings.Contains(log, "vaultproc.haltHelper") && strings.HasSuffix(log, stacksEnd)
	})
	cancel()
	if err := await(t, "the end of Start", ended); err == nil {
		t.Fatal("a halted process started")
	}
	for _, want := range []string{"test program started", "calling Run", "so Harden returned"} {
		if !strings.Contains(log, want) {
			t.Errorf("the diagnosis lacks %q:\n%s", want, log)
		}
	}
	for _, secret := range []string{testDocument, id.Text(), string(state)} {
		if strings.Contains(log, secret) {
			t.Error("the diagnosis holds a test value of the vault")
		}
	}
}

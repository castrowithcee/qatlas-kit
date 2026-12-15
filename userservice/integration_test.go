package userservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// integrationEnv enables the tests that install a real user service of the running user.
const integrationEnv = "USERSERVICE_INTEGRATION"

// sleeper runs until it is ended, like a service.
const sleeper = `package main

import "time"

func main() {
	for {
		time.Sleep(time.Hour)
	}
}
`

func TestIntegrationLifecycle(t *testing.T) {
	if os.Getenv(integrationEnv) == "" {
		t.Skip("set " + integrationEnv + "=1 to install a real user service")
	}
	ctx := context.Background()
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	name := "kittest-" + hex.EncodeToString(suffix)
	s, err := New(Config{Program: name, Args: []string{"serve"}})
	if err != nil {
		t.Fatal(err)
	}
	p := s.Paths()
	removeCreatedDirs(t, p.Program)
	switch runtime.GOOS {
	case "linux":
		// Enabling the unit creates the directory of its link next to the unit.
		removeCreatedDirs(t, filepath.Join(filepath.Dir(p.Definition), "default.target.wants", name+".service"))
	case "darwin":
		removeCreatedDirs(t, p.Definition)
	}
	src := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(src, []byte(sleeper), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p.Program), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(p.Program); err != nil && !os.IsNotExist(err) {
			t.Errorf("removing the test program: %v", err)
		}
	})
	if out, err := exec.Command("go", "build", "-o", p.Program, src).CombinedOutput(); err != nil {
		t.Fatalf("building the test program: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if err := s.Remove(context.Background()); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	if err := s.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if !loginEntry(t, s) {
		t.Fatal("no login entry after Install")
	}
	if st, err := s.Status(ctx); err != nil || !st.Installed || st.Running {
		t.Fatalf("after Install: %+v, %v", st, err)
	}
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	first := waitFor(t, s, func(st Status) bool { return st.Running && st.PID > 0 })
	if err := s.Restart(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, func(st Status) bool { return st.Running && st.PID > 0 && st.PID != first.PID })
	if err := s.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, func(st Status) bool { return st.Installed && !st.Running })
	if err := s.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	if loginEntry(t, s) {
		t.Fatal("login entry left after Remove")
	}
	waitFor(t, s, func(st Status) bool { return st == Status{} })
}

// waitFor polls the status until ok accepts it.
func waitFor(t *testing.T, s *Service, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		st, err := s.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if ok(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("status stayed %+v", st)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// removeCreatedDirs removes, after the test, the missing parent directories of file that the test creates,
// if they are empty by then.
func removeCreatedDirs(t *testing.T, file string) {
	var created []string
	for dir := filepath.Dir(file); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		created = append(created, dir)
	}
	t.Cleanup(func() {
		for _, dir := range created {
			_ = os.Remove(dir)
		}
	})
}

//go:build linux || darwin

package vaultproc

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

// TestSuccessorOfAnEarlierRelease plays the vault process of v0.58.0, the release before long operations: it starts
// its successor with one socket as descriptors 3 and 4 and nothing else, sends the state in the bytes written here once
// it is asked, moves the channel after "ready" and ends. It drives none of that through this version's own code, so
// a change that release would not understand fails here.
func TestSuccessorOfAnEarlierRelease(t *testing.T) {
	p := newProcesses(t)
	e := p.client.Endpoint
	l, err := e.ListenWith(localipc.ListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	starter, other := linkPair(t)
	conn := starter.conn
	inherit, err := other.conn.File()
	_ = other.conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], handoverHelperArgs("successor", e)...)
	cmd.Env, cmd.Dir = p.env(), "/"
	cmd.ExtraFiles = []*os.File{inherit, inherit}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = inherit.Close()
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		await(t, "the end of the successor", ended)
	})

	_ = conn.SetDeadline(time.Now().Add(eventLimit))
	lines := bufio.NewReader(conn)
	if line, err := lines.ReadString('\n'); err != nil || line != " handover\n" {
		t.Fatalf("the successor asks with %q, %v", line, err)
	}
	unlocked := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	locks, encode := unlocked.Add(10*time.Minute), base64.StdEncoding.EncodeToString
	state := fmt.Sprintf(`{"v":1,"identity":"%s","document":"%s","unlocked_at":"%s","locks_at":"%s","max_unlock":1800000000000}`,
		encode([]byte(p.id.Text())), encode([]byte(testDocument)), unlocked.Format(time.RFC3339Nano), locks.Format(time.RFC3339Nano))
	if _, err := conn.Write([]byte(state)); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if line, err := lines.ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the successor reports %q, %v", line, err)
	}
	_ = conn.Close()
	if err := localipc.HandOver(l); err != nil {
		t.Fatal(err)
	}
	_ = l.Close()

	eventually(t, "the takeover", func() bool { _, err := p.client.Status(testContext(t)); return err == nil })
	status, err := p.client.Status(testContext(t))
	if err != nil || status.PID != cmd.Process.Pid || !status.LocksAt.Equal(locks) ||
		!status.UnlockEndsAt.Equal(unlocked.Add(30*time.Minute)) {
		t.Errorf("status = %+v, %v; want process %d until %v", status, err, cmd.Process.Pid, locks)
	}
	var got string
	if err := p.client.Call(testContext(t), "peek", nil, &got); err != nil || got != testDocument {
		t.Errorf("peek = %q, %v", got, err)
	}
	if got := p.busy(t); got != "false" {
		t.Errorf("busy = %s although no predecessor drains", got)
	}
	// The next update goes on from here with everything this version does.
	call, _ := p.begin(t, "wait")
	p.update(t)
	p.write(t, helperRelease, "")
	if got, err := outcome(call); err != nil || got != "result" {
		t.Errorf("an operation across the next update = %q, %v", got, err)
	}
	if err := p.client.Lock(testContext(t)); err != nil {
		t.Errorf("Lock = %v", err)
	}
	await(t, "the end of the successor", ended)
}

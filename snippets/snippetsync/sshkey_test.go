package snippetsync

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// sshServer gives access to one repository on this device, whatever path is asked for.
type sshServer struct {
	address string
	repo    string
	listen  net.Listener
	key     atomic.Pointer[ssh.Signer]
	// The server lets nobody in, does not take changes, or sends only a part and then nothing.
	closed, readOnly, stuck atomic.Bool
	calls                   atomic.Int32
	// only is the one key that opens the server, if it is set. offered gets each key that ssh offers.
	only       atomic.Pointer[string]
	offered    sync.Map
	hangs, end chan struct{}
}

func newSSHServer(t *testing.T, repo string) *sshServer {
	t.Helper()
	listen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &sshServer{address: fmt.Sprintf("ssh://git@%s/x.git", listen.Addr()), repo: repo, listen: listen, hangs: make(chan struct{}, 9), end: make(chan struct{})}
	var open sync.WaitGroup
	t.Cleanup(func() { // so that no Git keeps the files of the test open
		_ = listen.Close()
		close(s.end)
		open.Wait()
	})
	go func() {
		for {
			conn, err := listen.Accept()
			if err != nil {
				return
			}
			open.Go(func() { s.serve(conn) })
		}
	}()
	return s
}

func (s *sshServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	only := s.only.Load()
	config := &ssh.ServerConfig{NoClientAuth: !s.closed.Load() && only == nil, PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		s.offered.Store(authorized(key), true)
		if only != nil && authorized(key) == *only {
			return nil, nil
		}
		return nil, errors.New("no")
	}}
	config.AddHostKey(*s.key.Load())
	_, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for request := range channels {
		channel, requests, err := request.Accept()
		if err != nil {
			return
		}
		for r := range requests {
			_ = r.Reply(r.Type == "exec", nil)
			if r.Type == "exec" {
				var command struct{ Text string }
				_ = ssh.Unmarshal(r.Payload, &command)
				go ssh.DiscardRequests(requests)
				code := s.run(command.Text, channel)
				_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{code}))
				break
			}
		}
		_ = channel.Close()
	}
}

func authorized(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func (s *sshServer) run(command string, channel ssh.Channel) uint32 {
	if command == "exit" { // asks only for the key
		return 0
	}
	s.calls.Add(1)
	program, _, _ := strings.Cut(command, " ")
	service, ok := map[string]string{"git-upload-pack": "upload-pack", "git-receive-pack": "receive-pack"}[program]
	if !ok || service == "receive-pack" && s.readOnly.Load() {
		_, _ = io.WriteString(channel.Stderr(), "ERROR: Permission to x denied to ada.\n")
		return 1
	}
	cmd := exec.Command("git", service, s.repo)
	in, err := cmd.StdinPipe()
	if err != nil {
		return 1
	}
	go func() { _, _ = io.Copy(in, channel); _ = in.Close() }()
	cmd.Stdout = channel
	if s.stuck.Load() {
		cmd.Stdout = &stuck{to: channel, left: 100 << 10, reached: s.hangs, end: s.end}
	}
	if cmd.Run() != nil {
		return 1
	}
	return 0
}

// stuck passes on the first bytes and then waits for the end.
type stuck struct {
	to      io.Writer
	left    int
	reached chan struct{}
	end     chan struct{}
}

func (s *stuck) Write(p []byte) (int, error) {
	if s.left -= len(p); s.left <= 0 {
		s.reached <- struct{}{}
		<-s.end
		return 0, io.ErrClosedPipe
	}
	return s.to.Write(p)
}

func (s *sshServer) newKey(t *testing.T, elliptical bool) ssh.Signer {
	t.Helper()
	var private any
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if elliptical {
		private, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	s.key.Store(&signer)
	return signer
}

// sshConfig makes ssh take a configuration of the test and none of the person who runs it. The configuration accepts
// every key, and goes on with more. It returns the file for the known ones.
func sshConfig(t *testing.T, more ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ssh"); err != nil && runtime.GOOS != "windows" {
		t.Skip("ssh is not installed")
	}
	dir := filepath.Join(t.TempDir(), "of ada")
	known := filepath.Join(dir, "keys", "known hosts")
	config := filepath.Join(dir, "config")
	write(t, config, fmt.Sprintf("UserKnownHostsFile \"%s\" \"%s-2\"\nGlobalKnownHostsFile /dev/null\nIdentityFile none\nIdentityAgent none\n"+
		"StrictHostKeyChecking no\nHashKnownHosts yes\nLogLevel ERROR\n%s", filepath.ToSlash(known), filepath.ToSlash(known), strings.Join(more, "\n")+"\n"))
	t.Setenv("GIT_SSH_COMMAND", "ssh -F '"+filepath.ToSlash(config)+"' -o StrictHostKeyChecking=no")
	return known
}

func TestKeysOfServers(t *testing.T) {
	isolate(t, person)
	known := sshConfig(t)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	server := newSSHServer(t, remote)
	first := server.newKey(t, false)
	f, s := device(t, Entry{Name: "team", Address: server.address})

	report := func(changed bool, want ssh.Signer) HostKey {
		t.Helper()
		var key *HostKeyError
		if err := f.Sync(t.Context(), "team"); !errors.As(err, &key) || key.Changed != changed || key.Fingerprint != ssh.FingerprintSHA256(want.PublicKey()) ||
			key.Type != want.PublicKey().Type() || !strings.Contains(key.Host, "127.0.0.1") {
			t.Fatalf("%v", err)
		}
		var again *HostKeyError
		if st := stateOf(t, f, "team"); !errors.As(st.Err, &again) || again.HostKey != key.HostKey {
			t.Errorf("%+v", st)
		}
		return key.HostKey
	}
	key := report(false, first)
	wrong := key
	wrong.Fingerprint = "SHA256:invented"
	var other *HostKeyError
	if err := f.AcceptHostKey(t.Context(), "team", wrong); !errors.As(err, &other) || other.HostKey != key {
		t.Error(err)
	}
	if _, err := os.Lstat(known); err == nil || server.calls.Load() != 0 {
		t.Error("the key was accepted")
	}
	line := string(ssh.MarshalAuthorizedKey(first.PublicKey()))
	write(t, known, "damaged ssh-ed25519 AAAA\n@cert-authority * "+line+"example.com "+strings.TrimSpace(line)) // without a line break
	if err := errors.Join(f.AcceptHostKey(t.Context(), "team", key), f.AcceptHostKey(t.Context(), "team", key)); err != nil {
		t.Fatal(err)
	}
	accepted := read(t, known)
	if lines := strings.Split(accepted, "\n"); len(lines) != 5 || !strings.HasPrefix(lines[3], "|1|") {
		t.Errorf("%q", accepted)
	}
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	if got := inFolder(t, s); len(got) != 1 {
		t.Errorf("%q", got)
	}

	for _, elliptical := range []bool{false, true} {
		key := report(true, server.newKey(t, elliptical))
		if err := f.AcceptHostKey(t.Context(), "team", key); !errors.As(err, &other) || !other.Changed {
			t.Error(err)
		}
	}
	if got := read(t, known); got != accepted {
		t.Errorf("%q", got)
	}
}

func TestServerThatDoesNotDoIt(t *testing.T) {
	isolate(t, person)
	known := sshConfig(t)
	remote := newRemote(t)
	noise := make([]byte, 1<<20)
	_, _ = rand.Read(noise)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText}, item{path: "noise", content: string(noise)})
	server := newSSHServer(t, remote)
	host, port, _ := net.SplitHostPort(server.listen.Addr().String())
	write(t, known, fmt.Sprintf("[%s]:%s %s", host, port, ssh.MarshalAuthorizedKey(server.newKey(t, false).PublicKey())))
	f, s := device(t, Entry{Name: "team"})

	// The list takes the address only once the remote has let the person in.
	server.closed.Store(true)
	if err := f.Connect(t.Context(), "team", server.address); !errors.Is(err, ErrNoAccess) {
		t.Fatal(err)
	}
	if st := stateOf(t, f, "team"); st.Address != "" {
		t.Errorf("%+v", st)
	}
	server.closed.Store(false)

	// It is ended in the middle of the transfer.
	server.stuck.Store(true)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-server.hangs
		cancel()
	}()
	start := time.Now()
	if err := f.Connect(ctx, "team", server.address); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("it took %v", took)
	}
	server.stuck.Store(false)
	if st := stateOf(t, f, "team"); st.Err != nil || !st.Transferred.IsZero() {
		t.Errorf("%+v", st)
	}
	if got := inFolder(t, s); len(got) != 0 {
		t.Errorf("%q", got)
	}

	server.readOnly.Store(true)
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Read)
	add(t, s, "mine")
	syncs(t, f, "team", ErrReadOnly)
	if st := stateOf(t, f, "team"); !errors.Is(st.Err, ErrReadOnly) || !st.Pending || st.Access != Read {
		t.Errorf("%+v", st)
	}

	// Without the network the change stays a commit here.
	server.readOnly.Store(false)
	_ = server.listen.Close()
	add(t, s, "more")
	syncs(t, f, "team", ErrUnreachable)
	if st := stateOf(t, f, "team"); !errors.Is(st.Err, ErrUnreachable) || !st.Pending || st.Transferred.IsZero() {
		t.Errorf("%+v", st)
	}
	if got := git(t, s.Dir(), "log", "-1", "--format=%s"); got != "Add snippets/more.yaml" {
		t.Errorf("%q", got)
	}
}

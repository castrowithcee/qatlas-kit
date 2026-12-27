package snippetsync

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestKeysOnTheDevice(t *testing.T) {
	f := newFolder(t)
	if err := f.Add(Entry{Name: "Team"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.MakeKey("other"); !errors.Is(err, ErrUnknown) {
		t.Error(err)
	}
	if _, err := f.PublicKey("team"); !errors.Is(err, ErrNoKey) {
		t.Error(err)
	}
	public, err := f.MakeKey("team")
	if err != nil {
		t.Fatal(err)
	}
	if fields := strings.Fields(public); len(fields) != 3 || fields[0] != ssh.KeyAlgoED25519 || fields[2] != keyComment {
		t.Errorf("%q", public)
	}
	private(t, f.localPath("key-team"))
	private(t, f.localPath(""))
	content := read(t, f.localPath("key-team"))
	if signer, err := ssh.ParsePrivateKey([]byte(content)); err != nil || authorized(signer.PublicKey())+" "+keyComment != public {
		t.Error("the file holds another key", err)
	}
	if _, err := f.MakeKey("TEAM"); !errors.Is(err, ErrKeyExists) || read(t, f.localPath("key-team")) != content {
		t.Error("the key was replaced", err)
	}
	if again, err := f.PublicKey("Team"); again != public || err != nil {
		t.Errorf("%q, %v", again, err)
	}
	write(t, f.localPath("key-gone"), "damaged invented")
	names, err := f.Keys()
	slices.Sort(names)
	if err != nil || !slices.Equal(names, []string{"Team", "gone"}) {
		t.Errorf("%q, %v", names, err)
	}
	if _, err := f.PublicKey("gone"); err == nil || strings.Contains(err.Error(), "invented") {
		t.Error(err)
	}
	for _, bad := range []string{"../key-team", "", "a b"} {
		_, made := f.MakeKey(bad)
		_, shown := f.PublicKey(bad)
		if made == nil || shown == nil || f.RemoveKey(bad) == nil {
			t.Errorf("%q names a source", bad)
		}
	}
	if err := errors.Join(f.RemoveKey("gone"), f.RemoveKey("team")); err != nil {
		t.Error(err)
	}
	if err := f.RemoveKey("team"); !errors.Is(err, ErrNoKey) {
		t.Error(err)
	}
	if files, err := os.ReadDir(f.localPath("")); err != nil || len(files) != 1 {
		t.Error(files, err)
	}
}

func TestTransferWithDeployKey(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	// The user has other keys, in the configuration of ssh and among the arguments, and maybe an agent.
	others := newFolder(t)
	if err := others.Add(Entry{Name: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := others.MakeKey("a"); err != nil {
		t.Fatal(err)
	}
	other := filepath.ToSlash(others.localPath("key-a"))
	server := newSSHServer(t, remote)
	host := server.newKey(t, false)
	name, port, _ := net.SplitHostPort(server.listen.Addr().String())
	known := sshConfig(t, "IdentityFile \""+other+"\"", "Host "+webHost, "HostName "+name, "Port "+port)
	t.Setenv("GIT_SSH_COMMAND", os.Getenv("GIT_SSH_COMMAND")+" -i '"+other+"'")
	s := newWeb(t, remote) // it lets nobody in
	// The way of the key leads to ssh all the same.
	addConfig(t, "[url \"https://"+webHost+"/\"]\n\tinsteadOf = ssh://git@"+webHost+"/\n")

	f, source := device(t, Entry{Name: "team", Address: webRepo})
	syncs(t, f, "team", ErrNoAccess)
	public, err := f.MakeKey("team")
	if err != nil {
		t.Fatal(err)
	}
	mine := strings.TrimSuffix(public, " "+keyComment)
	foreign, err := others.PublicKey("a")
	if err != nil {
		t.Fatal(err)
	}
	foreign = strings.TrimSuffix(foreign, " "+keyComment)
	server.only.Store(&foreign) // the server knows only that one yet

	var key *HostKeyError
	if err := f.Sync(t.Context(), "team"); !errors.As(err, &key) || key.Address != "ssh://git@"+webHost+"/team/x.git" ||
		key.Fingerprint != ssh.FingerprintSHA256(host.PublicKey()) || key.Changed {
		t.Fatal(err)
	}
	if _, err := os.Lstat(known); err == nil {
		t.Error("the key of the server was accepted")
	}
	if err := f.AcceptHostKey(t.Context(), "team", key.HostKey); err != nil {
		t.Fatal(err)
	}
	offered := func(want ...string) {
		t.Helper()
		var got []string
		server.offered.Range(func(key, _ any) bool { got = append(got, key.(string)); return true })
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("ssh offered %q, not %q", got, want)
		}
		server.offered.Clear()
	}
	offered()
	syncs(t, f, "team", ErrNoAccess)
	offered(mine)
	if st := stateOf(t, f, "team"); st.Err == nil || !strings.Contains(st.Err.Error(), "with the deploy key") {
		t.Errorf("%+v", st)
	}
	server.only.Store(&mine)
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	add(t, source, "mine")
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	offered(mine)
	nowhere(t, source.Dir(), "PRIVATE KEY")

	server.readOnly.Store(true)
	before := git(t, remote, "for-each-ref")
	if access, err := f.CheckAccess(t.Context(), "team"); access != Read || err != nil {
		t.Error(access, err)
	}
	server.readOnly.Store(false)
	if access, err := f.CheckAccess(t.Context(), "team"); access != Write || err != nil {
		t.Error(access, err)
	}
	if after := git(t, remote, "for-each-ref"); after != before {
		t.Errorf("a check changed the remote: %s", after)
	}

	// With an address for ssh the user's own login comes first, and the token for the host last, as https.
	if err := errors.Join(f.Disconnect(t.Context(), "team"), others.Add(Entry{Name: "b", Address: "git@" + webHost + ":team/x.git"})); err != nil {
		t.Fatal(err)
	}
	if again, err := f.PublicKey("team"); again != public || err != nil {
		t.Error("the key went away with the remote", err)
	}
	server.offered.Clear()
	addConfig(t, "[url \"ssh://git@"+webHost+"/\"]\n\tinsteadOf = https://"+webHost+"/\n")
	server.closed.Store(true)
	server.only.Store(nil)
	token := invented()
	s.set([]string{token}, []string{token}, nil)
	setToken(t, others, webHost, "", token)
	second, err := others.MakeKey("b")
	if err != nil {
		t.Fatal(err)
	}
	syncs(t, others, "b", nil)
	upToDate(t, others, "b", Write)
	offered(foreign, strings.TrimSuffix(second, " "+keyComment))
	// The token needs no key of the server for ssh, but one that has changed is always told.
	write(t, known, "")
	syncs(t, others, "b", nil)
	server.newKey(t, false)
	write(t, known, fmt.Sprintf("[%s]:%s %s", name, port, ssh.MarshalAuthorizedKey(host.PublicKey())))
	if err := others.Sync(t.Context(), "b"); !errors.As(err, &key) || !key.Changed {
		t.Error(err)
	}

	// The key goes with its source.
	if err := others.Remove(t.Context(), "b", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(others.localPath("key-b")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the key is still there", err)
	}
	if names, err := others.Keys(); err != nil || !slices.Equal(names, []string{"a"}) {
		t.Errorf("%q, %v", names, err)
	}
	if hosts, err := others.Tokens(t.Context()); err != nil || !slices.Equal(hosts, []string{webHost}) {
		t.Errorf("%q, %v", hosts, err)
	}
}

func TestSourceThatStaysKeepsItsKey(t *testing.T) {
	isolate(t, person)
	f, _ := device(t, Entry{Name: "team"})
	if _, err := f.MakeKey("team"); err != nil {
		t.Fatal(err)
	}
	s, _ := f.Source("team")
	write(t, filepath.Join(s.Dir(), "snippets", "a.yaml"), snippetText)
	if err := f.Remove(t.Context(), "team", false); !errors.Is(err, ErrNotTransferred) {
		t.Fatal(err)
	}
	if _, err := f.PublicKey("team"); err != nil {
		t.Error(err)
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}
	// The key cannot be deleted. The error says so, and a further call takes it.
	if err := os.Chmod(f.localPath(""), 0o500); err != nil {
		t.Fatal(err)
	}
	err := f.Remove(t.Context(), "team", true)
	if chmod := os.Chmod(f.localPath(""), 0o700); chmod != nil {
		t.Fatal(chmod)
	}
	if err == nil || !strings.Contains(err.Error(), "not its deploy key") {
		t.Error(err)
	}
	if names, err := f.Keys(); err != nil || !slices.Equal(names, []string{"team"}) {
		t.Errorf("%q, %v", names, err)
	}
	if err := f.RemoveKey("team"); err != nil {
		t.Error(err)
	}
}

func TestSSHWithDeployKeyOnly(t *testing.T) {
	isolate(t, "")
	sshConfig(t, "Host work", "HostName snippets.example.com", "Port 2222", "User ada", "ProxyCommand echo 'a b' \"%h\"", "IdentityFile ~/other", "ControlPath ~/master")
	r := testRepo(t)
	r.keyFile = filepath.Join(t.TempDir(), "50% of it", "key-a")
	way, err := r.keySSH(t.Context(), "work:team/x.git")
	if err != nil {
		t.Fatal(err)
	}
	command := way.command("-G ")
	if !strings.Contains(command, " -F none ") { // else it reads the file of the person who runs the test
		t.Fatal(command)
	}
	out, err := r.shell(t.Context(), command, "", way.target...)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hostname snippets.example.com", "port 2222", "user ada", `proxycommand echo 'a b' "%h"`, "identitiesonly yes",
		"identityagent none", "batchmode yes"} {
		if !strings.Contains(out, want+"\n") && !strings.Contains(out, want+"\r\n") {
			t.Errorf("%q is missing in %s", want, out)
		}
	}
	if strings.Count(out, "identityfile ") != 1 || !strings.Contains(out, "key-a") || strings.Contains(out, "controlpath ") {
		t.Error(out)
	}
	for putty, want := range map[string]string{`"C:/a b/plink.exe" -v`: "plink", "TortoisePlink.exe": "tortoiseplink", "ssh -v": ""} {
		if _, kind := programIn(putty); kind != want { // it cannot read the key, so ssh takes its place
			t.Errorf("%s is %q", putty, kind)
		}
	}
}

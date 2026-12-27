package snippetsync

import (
	"errors"
	"strings"
	"testing"
)

func TestKindsOfFailures(t *testing.T) {
	const address = "https://example.com/connection refused/denied.git"
	for message, want := range map[string]error{
		"fatal: unable to access 'x': Could not resolve host: example.com":                       ErrUnreachable,
		"fatal: unable to access 'x': Failed to connect to example.com port 443":                 ErrUnreachable,
		"fatal: unable to access 'x': The requested URL returned error: 503":                     ErrUnreachable,
		"ssh: Could not resolve hostname example.com: Name or service not known":                 ErrUnreachable,
		"ssh: connect to host example.com port 22: Connection refused\nfatal: Could not read":    ErrUnreachable,
		"Timeout, server example.com not responding.":                                            ErrUnreachable,
		"kex_exchange_identification: Connection closed by remote host":                          ErrUnreachable,
		"fatal: could not read Username for 'https://example.com': terminal prompts disabled":    ErrNoAccess,
		"fatal: unable to get password from user":                                                ErrNoAccess,
		"remote: Invalid username or token.\nfatal: Authentication failed for 'x'":               ErrNoAccess,
		"git@example.com: Permission denied (publickey).\nfatal: Could not read from remote":     ErrNoAccess,
		"fatal: unable to access 'x': The requested URL returned error: 403":                     ErrNoAccess,
		"fatal: unable to access 'x': The requested URL returned error: 500":                     nil,
		"fatal: repository 'x' not found":                                                        nil,
		"remote: Connection refused\nremote: Permission denied (publickey)\nfatal: something":    nil,
		"fatal: '" + address + "' does not appear to be a git repository":                        nil,
		"fatal: unable to access 'x': SSL certificate problem: self-signed certificate in chain": nil,
	} {
		if got := kindOf(message, address); got != want {
			t.Errorf("%q: %v", message, got)
		}
	}
	for message, want := range map[string]error{
		"remote: x\nTo x\n ! [remote rejected] a -> main (pre-receive hook declined)\nerror: failed":                ErrRejected,
		"To x\n ! [remote rejected] a -> main (connection refused)\nerror: failed":                                  ErrRejected,
		"To x\n ! [rejected]        a -> main (fetch first)\nerror: failed":                                         errAgain,
		"remote:  ! [rejected] a\nfatal: something":                                                                 nil,
		"ERROR: Permission to a/b.git denied to c.\nfatal: Could not read from remote repository.":                  ErrReadOnly,
		"remote: Permission to a/b.git denied.\nfatal: unable to access 'x': The requested URL returned error: 403": ErrReadOnly,
		"remote: You are not allowed to push code to this project.\nfatal: Could not read from remote":              ErrReadOnly,
		"fatal: unable to access 'x': Could not resolve host: example.com":                                          ErrUnreachable,
		"fatal: '" + address + "' does not appear to be a git repository":                                           nil,
	} {
		if got := pushKindOf(message, address); got != want {
			t.Errorf("%q: %v", message, got)
		}
	}
	for _, k := range kinds {
		if err := (last{}).next("", k.err).error(); !errors.Is(err, k.err) || err.Error() != k.err.Error() {
			t.Errorf("%v became %v", k.err, err)
		}
	}
}

func TestOptionsForSSH(t *testing.T) {
	for command, want := range map[string]string{
		"ssh":                             "ssh -o X",
		"ssh -o StrictHostKeyChecking=no": "ssh -o X -o StrictHostKeyChecking=no",
		` A=1 B="x y" ssh -i 'a b'`:       ` A=1 B="x y" ssh -o X -i 'a b'`,
		`exec ssh -v`:                     `exec ssh -o X -v`,
		`"C:/Program Files/s/ssh.exe" -4`: `"C:/Program Files/s/ssh.exe" -o X -4`,
		`/a\ b/ssh -4`:                    `/a\ b/ssh -o X -4`,
		`'C:\x\plink.exe' -v`:             `'C:\x\plink.exe' -batch -v`,
		`TortoisePlink.exe`:               `TortoisePlink.exe`,
	} {
		if got := withOptions(command, "-o X"); got != want {
			t.Errorf("%s became %s", command, got)
		}
	}
}

func TestCommandOfSSH(t *testing.T) {
	isolate(t, "")
	r := &repo{known: map[string]string{}}
	check := func(begin, end string) {
		t.Helper()
		if got := r.sshCommand(""); !strings.HasPrefix(got, begin+" -o BatchMode=yes -o StrictHostKeyChecking=yes ") || !strings.HasSuffix(got, end) {
			t.Error(got)
		}
	}
	check("ssh", "")
	t.Setenv("GIT_SSH", "/it's/ssh")
	check(`'/it'\''s/ssh'`, "")
	r.known["core.sshcommand"] = "ssh -4"
	check("ssh", " -4")
	t.Setenv("GIT_SSH_COMMAND", "ssh -6")
	check("ssh", " -6")
}

package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// HostKey is the key a server showed that ssh does not trust.
type HostKey struct {
	// Address is the one that led to the server.
	Address string `json:"address"`
	// Host is the name under which ssh keeps the key, as host or [host]:port.
	Host string `json:"host"`
	// Type is the kind of the key, such as ssh-ed25519.
	Type string `json:"type"`
	// Fingerprint is what the person compares, as SHA256:...
	Fingerprint string `json:"fingerprint"`
	// Changed says that ssh knows another key for the host, or knows this one as revoked. The server may be another
	// one, so AcceptHostKey refuses it.
	Changed bool `json:"changed"`
}

// HostKeyError means that the key of the server is not known or has changed. The server got no login and nothing of the
// source.
type HostKeyError struct{ HostKey }

func (e *HostKeyError) Error() string {
	if e.Changed {
		return fmt.Sprintf("the key of the server %s is not the one that is known. It has the fingerprint %s (%s)", clean(e.Host), e.Fingerprint, e.Type)
	}
	return fmt.Sprintf("the key of the server %s is not known. It has the fingerprint %s (%s)", clean(e.Host), e.Fingerprint, e.Type)
}

const (
	// sshOptions stand before the options of the user, as the first of a name counts.
	sshOptions = "-o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o VerifyHostKeyDNS=no -o ForwardAgent=no" +
		" -o ControlMaster=no -o ConnectTimeout=20 -o ServerAliveInterval=15 -o ServerAliveCountMax=4"

	// shownKey is the file that takes the key of a server. No other call reads it.
	shownKey = snippets.WorkFolder + "/host-key"
	// showOptions make ssh write the key into shownKey and log in nowhere.
	showOptions = "-o StrictHostKeyChecking=no -o UserKnownHostsFile=" + shownKey + " -o GlobalKnownHostsFile=/dev/null" +
		" -o HashKnownHosts=no -o ControlPath=none -o PreferredAuthentications=none -o PubkeyAuthentication=no -o ClearAllForwardings=yes "
)

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// sshCommand returns the command for ssh that the user has configured, with first and sshOptions before its options.
func (r *repo) sshCommand(first string) string {
	command := os.Getenv("GIT_SSH_COMMAND")
	if command == "" {
		command = r.known["core.sshcommand"]
	}
	if program := os.Getenv("GIT_SSH"); command == "" && program != "" {
		command = "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
	}
	if strings.TrimSpace(command) == "" {
		command = "ssh"
	}
	return withOptions(command, first+sshOptions)
}

// withOptions puts options behind the program in a command for a shell.
func withOptions(command, options string) string {
	end, program := 0, ""
	for {
		start := end + len(command[end:]) - len(strings.TrimLeft(command[end:], " \t\n"))
		if start == len(command) {
			break
		}
		end, program = wordAt(command, start)
		if !assignment.MatchString(program) && program != "exec" && program != "env" {
			break
		}
	}
	name := strings.ToLower(program[strings.LastIndexAny(program, `/\`)+1:])
	switch strings.TrimSuffix(name, ".exe") {
	case "plink": // It knows the keys of PuTTY alone, and refuses any other one with this option.
		options = "-batch"
	case "tortoiseplink": // Git gives it the option.
		return command
	}
	return command[:end] + " " + options + command[end:]
}

// wordAt returns the end of the word of a shell that begins at start, and the word without its quotes.
func wordAt(command string, start int) (end int, word string) {
	var text strings.Builder
	quote := byte(0)
	for end = start; end < len(command); end++ {
		switch c := command[end]; {
		case quote == 0 && strings.IndexByte(" \t\n", c) >= 0:
			return end, text.String()
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && end+1 < len(command) && (quote == 0 || strings.IndexByte("\"\\$`", command[end+1]) >= 0):
			end++
			text.WriteByte(command[end])
		default:
			text.WriteByte(c)
		}
	}
	return end, text.String()
}

// shell runs a command of a shell with arguments. Git does it, so it is the shell and the ssh that Git takes.
func (r *repo) shell(ctx context.Context, command, stdin string, args ...string) (string, error) {
	out, err := r.run(ctx, call{args: append([]string{"snippets-shell"}, args...), stdin: stdin, config: []string{"alias.snippets-shell=!" + command}})
	return string(out), err
}

// sshTarget returns the arguments for ssh that lead to the server of address, as Git would give them.
func (r *repo) sshTarget(ctx context.Context, address string) ([]string, error) {
	address, err := r.answer(ctx, call{args: []string{"ls-remote", "--get-url", address}})
	if err != nil {
		return nil, err
	}
	user, host, port := "", "", ""
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "ssh" {
			return nil, errors.New("the address does not lead to ssh")
		}
		user, host, port = u.User.Username(), u.Hostname(), u.Port()
	} else if m := scpForm.FindStringSubmatch(address); m != nil {
		user, host = strings.TrimSuffix(m[1], "@"), strings.Trim(m[2], "[]")
	}
	if !hostName.MatchString(host) && !hostName.MatchString("["+host+"]") || user != "" && !userName.MatchString(user) {
		return nil, errors.New("the address does not lead to ssh")
	}
	if user != "" {
		host = user + "@" + host
	}
	if port != "" {
		return []string{"-p", port, host}, nil
	}
	return []string{host}, nil
}

// hostKey asks the server of address for its key and compares it with the known ones. trust holds what is needed to
// accept it.
func (r *repo) hostKey(ctx context.Context, address string) (key HostKey, trust hostTrust, err error) {
	target, err := r.sshTarget(ctx, address)
	if err != nil {
		return key, trust, err
	}
	shown := filepath.Join(r.dir, filepath.FromSlash(shownKey))
	defer func() { _ = os.Remove(shown) }()
	if err := os.Remove(shown); err != nil && !errors.Is(err, os.ErrNotExist) {
		return key, trust, err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, answerTime, fmt.Errorf("%w: there is no answer after %v", ErrUnreachable, answerTime))
	defer cancel()
	_, sshErr := r.shell(ctx, r.sshCommand(showOptions), "", append(target, "exit")...)
	data, err := os.ReadFile(shown)
	if err != nil {
		return key, trust, errors.Join(errors.New("the key of the server cannot be read"), sshErr)
	}
	_, hosts, public, _, _, err := ssh.ParseKnownHosts(data)
	if err != nil {
		return key, trust, err
	}
	key = HostKey{Address: address, Host: hosts[0], Type: public.Type(), Fingerprint: ssh.FingerprintSHA256(public)}
	trust, err = r.hostTrust(ctx, target)
	if err != nil {
		return key, trust, err
	}
	name := key.Host
	if trust.hashed {
		name = knownhosts.HashHostname(name)
	}
	trust.line = name + " " + string(ssh.MarshalAuthorizedKey(public))
	place := key.Host
	if _, _, err := net.SplitHostPort(place); err != nil {
		place = net.JoinHostPort(strings.Trim(place, "[]"), "22")
	}
	if err := os.WriteFile(shown, []byte(trust.entries), 0o600); err != nil {
		return key, trust, err
	}
	known, err := knownhosts.New(shown)
	if err != nil {
		return key, trust, errors.New("no line can be read in the files with the known keys of servers")
	}
	err = known(place, &net.TCPAddr{IP: net.IPv4zero}, public)
	var other *knownhosts.KeyError
	switch {
	case err == nil:
		trust.known = true
	case !errors.As(err, &other) || len(other.Want) > 0: // revoked, or another key
		key.Changed = true
	}
	return key, trust, nil
}

// hostTrust is what ssh knows about servers.
type hostTrust struct {
	file    string // takes new keys
	entries string // of all files
	hashed  bool   // names are not to be read in the file
	line    string // for the key
	known   bool   // the key is among the entries
}

// hostTrust reads the files with the keys that ssh uses for target.
func (r *repo) hostTrust(ctx context.Context, target []string) (hostTrust, error) {
	out, err := r.shell(ctx, r.sshCommand("-G "), "", target...)
	if err != nil {
		return hostTrust{}, err
	}
	var trust hostTrust
	var files []string
	for line := range strings.Lines(out) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch strings.ToLower(key) {
		case "hashknownhosts":
			trust.hashed = value == "yes"
		case "userknownhostsfile":
			files = append(splitPaths(value), files...)
			trust.file = files[0]
		case "globalknownhostsfile":
			files = append(files, splitPaths(value)...)
		}
	}
	if trust.file == "" || trust.file == "none" || trust.file == "/dev/null" {
		return hostTrust{}, errors.New("ssh is configured to remember no keys of servers")
	}
	// A file that is missing is no reason to fail.
	text, err := r.shell(ctx, `f() { for at; do if [ -e "$at" ]; then cat "$at" && echo || return 2; fi; done; }; f`, "", files...)
	if err != nil {
		return hostTrust{}, err
	}
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(strings.TrimSpace(line), "@cert-authority") {
			trust.entries += line
		}
	}
	return trust, nil
}

var pathStart = regexp.MustCompile(`^(/|~|\\|[A-Za-z]:|none$)`)

// splitPaths splits a list of files that ssh wrote. It writes a blank in a path like the one between two.
func splitPaths(list string) []string {
	home, _ := os.UserHomeDir()
	var paths []string
	for _, part := range strings.Split(list, " ") {
		if len(paths) > 0 && !pathStart.MatchString(part) {
			paths[len(paths)-1] += " " + part
			continue
		}
		if rest, ok := strings.CutPrefix(part, "~/"); ok {
			part = filepath.ToSlash(home) + "/" + rest
		}
		paths = append(paths, part)
	}
	return paths
}

// AcceptHostKey puts a key that a HostKeyError reported among the ones ssh knows, after the person agreed to its
// fingerprint. It asks the server again and takes the key only if it is still that one. Another one is a new
// *HostKeyError, and so is a key that has changed: a person has to look into that with the tools of ssh.
func (f *Folder) AcceptHostKey(ctx context.Context, name string, key HostKey) error {
	if err := CheckAddress(key.Address); err != nil {
		return err
	}
	if isAbsolute(key.Address, runtime.GOOS) || key.Fingerprint == "" {
		return errors.New("no key of a server is to be accepted")
	}
	m, err := f.member(ctx, name)
	if err != nil {
		return err
	}
	return m.alone(ctx, func() error {
		r, err := m.open(ctx)
		if err != nil {
			return err
		}
		now, trust, err := r.hostKey(ctx, key.Address)
		switch {
		case err != nil:
			return err
		case key.Changed || now.Changed || now.Fingerprint != key.Fingerprint || now.Host != key.Host:
			return &HostKeyError{now}
		case trust.known:
			return nil
		}
		// The shell of Git may name files in another way than this program does.
		_, err = r.shell(ctx, `f() { umask 077; mkdir -p "$(dirname "$1")" && { [ ! -s "$1" ] || [ -z "$(tail -c 1 "$1")" ] || echo >>"$1"; } && cat >>"$1"; }; f`,
			trust.line, trust.file)
		return err
	})
}

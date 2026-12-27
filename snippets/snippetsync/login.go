package snippetsync

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// login is one of the ways into a remote, in the order in which they are tried.
type login int

const (
	ofUser login = iota // whatever Git and ssh are configured with
	byKey
	byToken
	logins
)

// localFolder lies beside the sources and in none of them. It holds what belongs to this device alone, such as
// its secrets.
const localFolder = "local"

// ownAddress stands among the arguments in place of the address, and a setting of the call says what it means. So no
// url.*.insteadOf of the user leads a stored login elsewhere, as Git replaces an address only once.
const ownAddress = "snippets://login/"

// giveToken is a helper for credentials that takes the token from the environment. Git asks it only for the host it is
// set for, and what it is told to store goes nowhere. printf is part of the shell, so there is no process with the token.
const giveToken = `!f() { if test "$1" = get; then printf 'username=%s\npassword=%s\n' "$SNIPPETS_USER" "$SNIPPETS_TOKEN"; fi; }; f`

// errNoLogin means that nothing is stored for a way.
var errNoLogin = errors.New("there is no such login")

// prepare returns the call with args for the way l, and the address it leads to.
func (r *repo) prepare(ctx context.Context, l login, address string, args []string) (string, call, error) {
	c := call{args: args, protocols: "file", config: []string{
		// A connection that says nothing for a minute ends. sshOptions do the same.
		"http.lowSpeedLimit=100", "http.lowSpeedTime=60",
		"push.followTags=false", "push.gpgSign=false", "fetch.writeCommitGraph=false",
	}}
	remote := !isAbsolute(address, runtime.GOOS)
	if l == ofUser {
		if remote {
			// The configuration of the user may turn an address of one kind into the other.
			c.protocols = "https:ssh"
			c.env = []string{"GIT_SSH_COMMAND=" + r.sshCommand("")}
		}
		return address, c, nil
	}
	if !remote {
		return "", c, errNoLogin
	}
	to, err := placeOf(address)
	if err != nil { // so nothing can be stored for it
		return "", c, errNoLogin
	}
	if l == byKey {
		if !r.hasKey() {
			return "", c, errNoLogin
		}
		way, err := r.keySSH(ctx, to.forSSH(address))
		if err != nil {
			return "", c, err
		}
		c.protocols, c.env = "ssh", []string{"GIT_SSH_COMMAND=" + way.command(""), "GIT_SSH_VARIANT=ssh"}
		return way.address, c.leadTo(address, way.address), nil
	}
	if r.tokens == nil {
		return "", c, errNoLogin
	}
	user, token, err := r.tokens.Token(ctx, to.host())
	defer clear(token)
	if err == nil {
		err = checkToken(user, token)
	}
	switch {
	case errors.Is(err, ErrNoToken):
		return "", c, errNoLogin
	case err != nil:
		return "", c, fmt.Errorf("%w: %w", ErrTokenStore, err)
	}
	if user == "" {
		user = "git"
	}
	web := "https://" + to.host()
	target := web + to.path
	c.protocols = "https"
	c.config = append(c.config,
		// The more an address in the configuration of the user says, the more its settings count. This one says all.
		"http."+target+".followRedirects=initial",
		"http."+target+".sslVerify=true",
		"http."+target+".extraHeader=",
		"http."+target+".proactiveAuth=basic",
		// The empty one turns off all other helpers for this host.
		"credential."+web+".helper=",
		"credential."+web+".helper="+giveToken,
	)
	secret := string(token)
	c.env = []string{"SNIPPETS_USER=" + user, "SNIPPETS_TOKEN=" + secret, "GIT_TRACE2=0", "GIT_TRACE2_PERF=0", "GIT_TRACE2_EVENT=0"}
	c.hide = &redact.Redactor{}
	c.hide.Add(secret, url.QueryEscape(secret), url.PathEscape(secret), base64.StdEncoding.EncodeToString([]byte(user+":"+secret)))
	return target, c.leadTo(address, target), nil
}

// leadTo makes the call go to target, whatever the user has configured for the address among its arguments.
func (c call) leadTo(address, target string) call {
	if strings.Contains(target, "=") { // no setting can hold it, and only an address for ssh has it
		return c
	}
	c.args = slices.Clone(c.args)
	c.args[slices.Index(c.args, address)] = ownAddress
	c.config = append(c.config, "url."+target+".insteadOf="+ownAddress)
	return c
}

// place is where an address for https or ssh leads.
type place struct {
	name string // of the host, as hostOf returns it
	port string // for https, or empty
	path string // as in a URL, with / at its begin
	ssh  bool
}

func (p place) host() string { return p.name + p.port }

// forSSH is the address for ssh. One that is for ssh already keeps its user, its port and its kind of path.
func (p place) forSSH(address string) string {
	if p.ssh {
		return address
	}
	return "ssh://git@" + p.name + p.path
}

// placeOf splits an address that CheckAddress allows and that is no path on this device.
func placeOf(address string) (place, error) {
	var p place
	var host string
	u := &url.URL{}
	if strings.Contains(address, "://") {
		var err error
		if u, err = url.Parse(address); err != nil {
			return p, errors.New("the address is no valid URL")
		}
		p.ssh, host = u.Scheme == "ssh", u.Host
	} else if m := scpForm.FindStringSubmatch(address); m != nil {
		p.ssh, host = true, m[2]
		u.Path = m[3]
	}
	if p.ssh && u.Port() != "" {
		host = strings.TrimSuffix(host, ":"+u.Port()) // it is the one of ssh
	}
	full, err := hostOf(strings.TrimSuffix(host, ":"))
	if err != nil {
		return p, err
	}
	p.name = full
	if at := strings.LastIndexByte(full, ':'); at > strings.LastIndexByte(full, ']') {
		p.name, p.port = full[:at], full[at:]
	}
	p.path = "/" + strings.ReplaceAll(strings.TrimLeft(u.EscapedPath(), "/"), "=", "%3D")
	return p, nil
}

// hostOf returns the one spelling of a host with an optional port for https: in small letters, without the dot at the
// end and the port 443, and an address of IPv6 in brackets in its short form.
func hostOf(text string) (string, error) {
	bad := errors.New("the host must be a name or an address, with :port where it is not 443")
	host, port := strings.ToLower(text), ""
	if at := strings.LastIndexByte(host, ':'); at > strings.LastIndexByte(host, ']') {
		n, err := strconv.ParseUint(host[at+1:], 10, 16)
		if err != nil || n == 0 {
			return "", bad
		}
		if n != 443 {
			port = ":" + strconv.FormatUint(n, 10)
		}
		host = host[:at]
	}
	if inner, ok := strings.CutPrefix(host, "["); ok {
		addr, err := netip.ParseAddr(strings.TrimSuffix(inner, "]"))
		if err != nil || !addr.Is6() || addr.Zone() != "" || !strings.HasSuffix(inner, "]") {
			return "", bad
		}
		return "[" + addr.String() + "]" + port, nil
	}
	host = strings.TrimSuffix(host, ".")
	if !hostName.MatchString(host) || strings.HasSuffix(host, ".") {
		return "", bad
	}
	return host + port, nil
}

// TokenHost returns the host a token has to be stored for so that it opens address. For an address for ssh that is its
// host with the usual port of https, and a name that only the configuration of ssh knows is taken as it is.
func TokenHost(address string) (string, error) {
	if err := CheckAddress(address); err != nil {
		return "", err
	}
	if isAbsolute(address, runtime.GOOS) {
		return "", errors.New("a path on this device needs no token")
	}
	p, err := placeOf(address)
	return p.host(), err
}

// localPath is where something of this device lies.
func (f *Folder) localPath(name string) string { return filepath.Join(f.dir, localFolder, name) }

// LocalDir is the folder local of this device beside the sources. It is never a source.
func (f *Folder) LocalDir() string { return f.localPath("") }

// MakeLocal makes the folder of LocalDir, for the current user alone. No Git takes it up if the folder of the sources
// lies in a repository.
func (f *Folder) MakeLocal() error {
	if err := configfile.MkdirPrivate(f.localPath("")); err != nil {
		return err
	}
	err := configfile.WriteNewPrivateFile(f.localPath(".gitignore"), []byte("*\n"))
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}

// localNames returns what stands behind prefix in the names of the files of this device.
func (f *Folder) localNames(prefix string) ([]string, error) {
	files, err := os.ReadDir(f.localPath(""))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var names []string
	for _, file := range files {
		if name, ok := strings.CutPrefix(file.Name(), prefix); ok {
			names = append(names, name)
		}
	}
	return names, nil
}

package installer

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/castrowithcee/qatlas-kit/sysservice"
	"golang.org/x/crypto/ssh"
)

// Params describes the program an installer installs.
type Params struct {
	// Program is the program file name without ".exe", such as "tool".
	Program string
	// DisplayName names the program in messages. Empty means Program.
	DisplayName string
	// ReleasesURL is the https URL of the release page, such as "https://github.com/owner/repo/releases".
	// The installers download from <ReleasesURL>/latest and <ReleasesURL>/download/<tag>/<asset>.
	ReleasesURL string
	// Namespace is the SSH signature namespace of checksums.txt; it is also the principal of the keys.
	Namespace string
	// SignatureAsset is the name of the release file that holds the signature over checksums.txt. It is
	// required and has no default.
	SignatureAsset string
	// TrustedKeys are the Ed25519 keys whose signature over checksums.txt is accepted.
	TrustedKeys []ssh.PublicKey
	// Targets are the built platforms as "goos/goarch", such as "linux/amd64".
	Targets []string
	// NextStep is an optional line of printable ASCII shown after a successful installation.
	NextStep string
	// PostInstall, if not nil, is the argument list of a step that install.sh and install.ps1 run with the
	// installed program, as the installing user, after a successful installation. Each argument is non-empty
	// printable ASCII; an empty list is an error. The step reads from the terminal if there is one, else
	// from empty input. It cannot be combined with Service, which has its own PostInstall.
	PostInstall []string
	// Service, if set, selects the system service variant of install.sh. It allows only linux/amd64 and
	// linux/arm64 targets, and PowerShell refuses it.
	Service *Service
	// ScriptName is the release file name of install.sh, which its usage comment names. Empty means
	// "install.sh". It cannot be combined with Service and PowerShell refuses it.
	ScriptName string
	// OmitFiles are archive paths that install.sh does not install, such as the documents that belong to a
	// system service only. It cannot be combined with Service and PowerShell refuses it.
	OmitFiles []string
}

// Service selects the system service variant of install.sh.
type Service struct {
	Groups            []string // supplementary groups of the service user
	AddInstallingUser bool     // a fresh install adds SUDO_USER to the group <program>
	WritableConfig    bool     // /etc/<program> is owned by the service user
	// PostInstall, if not nil, is the argument list of a step that runs the installed program as root after
	// the service has started, on a fresh install and on an update. Each argument is non-empty printable
	// ASCII; an empty list is an error.
	PostInstall []string
}

var (
	//go:embed install.sh.tmpl
	shellSource string
	//go:embed install.ps1.tmpl
	powerShellSource string
	//go:embed install_system.sh.tmpl
	systemSource string

	shellTemplate      = template.Must(template.New("install.sh").Option("missingkey=error").Funcs(quoting).Parse(shellSource))
	systemTemplate     = template.Must(template.New("install.sh").Option("missingkey=error").Funcs(quoting).Parse(systemSource))
	powerShellTemplate = template.Must(template.New("install.ps1").Option("missingkey=error").Funcs(quoting).Parse(powerShellSource))

	quoting = template.FuncMap{
		"sh":   shellQuote,
		"ps":   func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" },
		"join": strings.Join,
	}

	programPattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	displayPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)
	namespacePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
	assetPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	filePattern      = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

type values struct {
	Program, DisplayName, ReleasesURL, Namespace, SignatureAsset, Signers, NextStep, Env string
	Unix, Windows                                                                        []string
	ScriptName                                                                           string
	OmitWords                                                                            string // the quoted OmitFiles

	// System service variant only.
	Groups                            []string
	AddInstallingUser, WritableConfig bool
	PostInstall                       []string
	PostInstallCommand                string // PostInstall as a copyable command line
	PostInstallArgs                   string // the quoted PostInstall words, for the user variant
	Paths                             sysservice.Paths
	UnitEntry                         string
}

// Shell renders install.sh. Params must name at least one linux or darwin target. With Params.Service it
// renders the system service variant.
func Shell(p Params) ([]byte, error) {
	v, err := p.values()
	if err != nil {
		return nil, err
	}
	if len(v.Unix) == 0 {
		return nil, errors.New("install.sh needs a linux or darwin target")
	}
	if p.Service != nil {
		return render(systemTemplate, v)
	}
	return render(shellTemplate, v)
}

// PowerShell renders install.ps1. Params must name at least one windows target and no Service.
func PowerShell(p Params) ([]byte, error) {
	if p.Service != nil {
		return nil, errors.New("install.ps1 cannot install a system service")
	}
	if p.ScriptName != "" || p.OmitFiles != nil {
		return nil, errors.New("install.ps1 has no script name and omits no files")
	}
	v, err := p.values()
	if err != nil {
		return nil, err
	}
	if len(v.Windows) == 0 {
		return nil, errors.New("install.ps1 needs a windows target")
	}
	return render(powerShellTemplate, v)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func render(t *template.Template, v values) ([]byte, error) {
	var out bytes.Buffer
	if err := t.Execute(&out, v); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (p Params) values() (values, error) {
	if !programPattern.MatchString(p.Program) {
		return values{}, fmt.Errorf("invalid program name %q", p.Program)
	}
	v := values{Program: p.Program, DisplayName: p.DisplayName, Namespace: p.Namespace, NextStep: p.NextStep}
	if v.DisplayName == "" {
		v.DisplayName = p.Program
	}
	if !displayPattern.MatchString(v.DisplayName) {
		return values{}, fmt.Errorf("invalid display name %q", v.DisplayName)
	}
	v.Env = strings.ToUpper(strings.ReplaceAll(p.Program, "-", "_"))
	base, err := url.Parse(p.ReleasesURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" ||
		base.ForceQuery || base.Opaque != "" || strings.HasSuffix(base.Path, "/") || base.String() != p.ReleasesURL || strings.ContainsAny(p.ReleasesURL, "'\"`$\\ ") {
		return values{}, fmt.Errorf("releases URL %q must be an https URL without query or trailing slash", p.ReleasesURL)
	}
	v.ReleasesURL = p.ReleasesURL
	if !namespacePattern.MatchString(p.Namespace) {
		return values{}, fmt.Errorf("invalid signature namespace %q", p.Namespace)
	}
	// The name must not collide with a file the scripts write next to the downloads.
	if !assetPattern.MatchString(p.SignatureAsset) || p.SignatureAsset == "checksums.txt" || p.SignatureAsset == "allowed-signers" ||
		p.SignatureAsset == "verify.out" || p.SignatureAsset == "verify.err" || strings.HasPrefix(p.SignatureAsset, p.Program+"_") {
		return values{}, fmt.Errorf("invalid signature asset name %q", p.SignatureAsset)
	}
	v.SignatureAsset = p.SignatureAsset
	if p.Service != nil && (p.ScriptName != "" || p.OmitFiles != nil) {
		return values{}, errors.New("a script name and omitted files cannot be combined with a service")
	}
	v.ScriptName = p.ScriptName
	if v.ScriptName == "" {
		v.ScriptName = "install.sh"
	}
	if !assetPattern.MatchString(v.ScriptName) || v.ScriptName == "checksums.txt" || v.ScriptName == p.SignatureAsset {
		return values{}, fmt.Errorf("invalid script name %q", p.ScriptName)
	}
	omit := make([]string, len(p.OmitFiles))
	for i, file := range p.OmitFiles {
		if !filePattern.MatchString(file) || path.Clean(file) != file || file == "." || file == ".." || strings.HasPrefix(file, "../") {
			return values{}, fmt.Errorf("invalid omitted file %q", file)
		}
		omit[i] = shellQuote(file)
	}
	v.OmitWords = strings.Join(omit, " ")
	if len(p.TrustedKeys) == 0 {
		return values{}, errors.New("at least one trusted key is required")
	}
	var signers []string
	for _, key := range p.TrustedKeys {
		if key == nil || key.Type() != ssh.KeyAlgoED25519 {
			return values{}, errors.New("trusted keys must be Ed25519 keys")
		}
		signers = append(signers, p.Namespace+" "+strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))))
	}
	v.Signers = strings.Join(signers, "\n")
	for _, r := range p.NextStep {
		if r < 0x20 || r > 0x7e {
			return values{}, errors.New("next step must be a single line of printable ASCII")
		}
	}
	for _, target := range p.Targets {
		goos, goarch, _ := strings.Cut(target, "/")
		if goarch != "amd64" && goarch != "arm64" {
			return values{}, fmt.Errorf("unsupported target %q", target)
		}
		switch goos {
		case "linux", "darwin":
			v.Unix = append(v.Unix, target)
		case "windows":
			v.Windows = append(v.Windows, goarch)
		default:
			return values{}, fmt.Errorf("unsupported target %q", target)
		}
	}
	if len(v.Unix)+len(v.Windows) != len(slices.Compact(slices.Sorted(slices.Values(p.Targets)))) {
		return values{}, errors.New("targets must be unique")
	}
	if p.PostInstall != nil {
		if p.Service != nil {
			return values{}, errors.New("post-install arguments cannot be combined with a service. Use Service.PostInstall")
		}
		words, err := quotePostInstall(p.PostInstall)
		if err != nil {
			return values{}, err
		}
		v.PostInstall, v.PostInstallArgs = slices.Clone(p.PostInstall), strings.Join(words, " ")
	}
	if p.Service != nil {
		if err := v.service(p.Program, p.Service, p.Targets); err != nil {
			return values{}, err
		}
	}
	return v, nil
}

func (v *values) service(program string, s *Service, targets []string) error {
	if err := sysservice.ValidateGroups(program, s.Groups); err != nil {
		return err
	}
	for _, target := range targets {
		if target != "linux/amd64" && target != "linux/arm64" {
			return fmt.Errorf("a system service supports only linux/amd64 and linux/arm64 targets, not %q", target)
		}
	}
	if s.PostInstall != nil {
		words, err := quotePostInstall(s.PostInstall)
		if err != nil {
			return err
		}
		command := append([]string{shellQuote(sysservice.InstallPaths(program).Program)}, words...)
		v.PostInstall, v.PostInstallCommand = slices.Clone(s.PostInstall), strings.Join(command, " ")
	}
	v.Groups = slices.Clone(s.Groups)
	v.AddInstallingUser, v.WritableConfig = s.AddInstallingUser, s.WritableConfig
	v.Paths = sysservice.InstallPaths(program)
	v.UnitEntry = sysservice.UnitEntry(program)
	return nil
}

// quotePostInstall checks post-install arguments and returns them as shell words.
func quotePostInstall(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("post-install arguments must not be an empty list")
	}
	words := make([]string, len(args))
	for i, arg := range args {
		if arg == "" || strings.ContainsFunc(arg, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
			return nil, fmt.Errorf("post-install argument %q must be non-empty printable ASCII", arg)
		}
		words[i] = shellQuote(arg)
	}
	return words, nil
}

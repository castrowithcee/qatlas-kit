package releasebuild

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/release"
	"github.com/castrowithcee/qatlas-kit/release/installer"
	"github.com/castrowithcee/qatlas-kit/sysservice"
)

// defaultUserScript is the file name of the installer of Config.UserInstall without a name of its own.
const defaultUserScript = "install-user.sh"

// Options holds what Build needs besides the Config.
type Options struct {
	// Dir is the module directory to build in. Empty means the current directory.
	Dir string
	// Program is the program file name without ".exe".
	Program string
	// Namespace is the signature namespace, <name>-release with a name that starts with a lowercase letter
	// and has at most 64 lowercase letters, digits and hyphens. It is the application's own and need not
	// derive from Program.
	Namespace string
	// SignatureAsset is the name of the release file that holds the signature over checksums.txt. It is
	// required, has no default, and must not name an asset of the build.
	SignatureAsset string
	// PreviousSignature, when set, names the signature under the former namespace and file name that the
	// release workflow publishes in addition; see PreviousSignature. Build itself writes the same assets.
	PreviousSignature *PreviousSignature
	// AllowedSigners is the allowed signers file, relative to Dir, whose keys the installers trust.
	AllowedSigners string
	// ReleasesURL is the https release page the installers download from.
	ReleasesURL string
	// Version is the SemVer tag of the release.
	Version string
	// Output is the directory for the assets; it must be missing or empty.
	Output string
	// SourceDate is the time recorded in archives and passed on as SOURCE_DATE_EPOCH.
	SourceDate time.Time
	// Log receives the output of the manpage command and of go build. Nil discards it.
	Log io.Writer
}

// PreviousSignature describes the additional signature over checksums.txt that a release carries after an
// application renamed its signature namespace and signature file. It is made with the same key for the
// updaters of earlier releases, which still verify the former namespace and download the former file. The
// installers of the build verify the current namespace and file only.
type PreviousSignature struct {
	// Namespace is the former signature namespace. It must differ from Options.Namespace and is not bound
	// to the <name>-release form of the current one.
	Namespace string
	// SignatureAsset is the former release file name. It must differ from Options.SignatureAsset and must
	// not name an asset of the build.
	SignatureAsset string
}

var minimumSourceDate = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// Build writes the release assets to o.Output and returns their names, sorted.
func Build(ctx context.Context, c Config, o Options) ([]string, error) {
	plan, err := prepare(c, o)
	if err != nil {
		return nil, err
	}
	if err := emptyOutput(o.Output); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "release-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	assets, err := plan.archives(ctx, work, plan.targets)
	if err != nil {
		return nil, err
	}
	return plan.finish(assets, o.Output)
}

// archives builds the archives of targets and returns them by name.
func (p *plan) archives(ctx context.Context, work string, targets []target) (map[string][]byte, error) {
	manpages, err := p.manpages(ctx, work, p.Program)
	if err != nil {
		return nil, err
	}
	var previousManpages map[string][]byte
	if prev := p.PreviousArchive; prev != nil {
		if previousManpages, err = p.manpages(ctx, work, prev.Program); err != nil {
			return nil, err
		}
	}
	assets := map[string][]byte{}
	for _, t := range targets {
		body, err := p.build(ctx, work, t)
		if err != nil {
			return nil, err
		}
		name, data, err := p.archive(t, p.Program, body, manpages, true)
		if err != nil {
			return nil, err
		}
		assets[name] = data
		if prev := p.PreviousArchive; prev != nil {
			if name, data, err = p.archive(t, prev.Program, body, previousManpages, false); err != nil {
				return nil, err
			}
			assets[name] = data
		}
	}
	return assets, nil
}

// finish adds the installers, the direct update file and checksums.txt to the archives, checks the
// checksums and writes everything to dir. Build and Merge end the same way.
func (p *plan) finish(assets map[string][]byte, dir string) ([]string, error) {
	maps.Copy(assets, p.installers)
	if p.direct != nil {
		assets[release.DirectUpdateAsset] = p.direct
	}
	names := slices.Sorted(maps.Keys(assets))
	var checksums strings.Builder
	for _, name := range names {
		sum := sha256.Sum256(assets[name])
		checksums.WriteString(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	}
	assets["checksums.txt"] = []byte(checksums.String())
	for _, name := range names {
		want, err := release.ChecksumFor(assets["checksums.txt"], name)
		if sum := sha256.Sum256(assets[name]); err != nil || want != hex.EncodeToString(sum[:]) {
			return nil, fmt.Errorf("checksums.txt does not list %s correctly", name)
		}
	}
	names = append(names, "checksums.txt")
	slices.Sort(names)
	return names, writeAssets(dir, names, assets)
}

func writeAssets(dir string, names []string, assets map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), assets[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

type plan struct {
	Config
	Options
	pkg        string
	targets    []target
	installers map[string][]byte
	direct     []byte // content of release.DirectUpdateAsset, nil without OldestDirectVersion
	unit       []byte // content of the checked service unit, nil without Service
	log        io.Writer
}

// prepare checks every input before anything is built or written.
func prepare(c Config, o Options) (*plan, error) {
	p := &plan{Config: c, Options: o, log: o.Log}
	if p.log == nil {
		p.log = io.Discard
	}
	if p.Dir == "" {
		p.Dir = "."
	}
	if !programPattern.MatchString(o.Program) {
		return nil, fmt.Errorf("invalid program name %q", o.Program)
	}
	if !namespacePattern.MatchString(o.Namespace) {
		return nil, fmt.Errorf("signature namespace %q must be <name>-release with a lowercase name of at most 64 letters, digits and hyphens", o.Namespace)
	}
	if !versionPattern.MatchString(o.Version) {
		return nil, fmt.Errorf("version %q must be a SemVer tag such as v1.2.3 or v1.2.3-rc.1", o.Version)
	}
	if !assetPattern.MatchString(o.SignatureAsset) {
		return nil, fmt.Errorf("invalid signature asset name %q", o.SignatureAsset)
	}
	if o.Output == "" {
		return nil, errors.New("output directory is required")
	}
	if o.SourceDate.Before(minimumSourceDate) {
		return nil, errors.New("source date must not be before 1980")
	}
	p.SourceDate = o.SourceDate.UTC().Truncate(time.Second)
	var err error
	if p.pkg, err = c.mainPackage(); err != nil {
		return nil, err
	}
	if !variablePattern.MatchString(c.VersionVariable) {
		return nil, fmt.Errorf("invalid version variable %q", c.VersionVariable)
	}
	if p.targets, err = c.targets(); err != nil {
		return nil, err
	}
	reserved := []string{"checksums.txt", "install.sh", "install.ps1", release.DirectUpdateAsset}
	if c.OldestDirectVersion != "" {
		if p.direct, err = release.MarshalDirectUpdate(c.OldestDirectVersion); err != nil {
			return nil, err
		}
		if !below(c.OldestDirectVersion, o.Version) {
			return nil, fmt.Errorf("oldest direct version %s must be below the version %s", c.OldestDirectVersion, o.Version)
		}
	}
	for _, t := range p.targets {
		reserved = append(reserved, ArchiveName(o.Program, o.Version, t.goos, t.goarch))
	}
	if prev := c.PreviousArchive; prev != nil {
		if !programPattern.MatchString(prev.Program) {
			return nil, fmt.Errorf("invalid previous program name %q", prev.Program)
		}
		if prev.Program == o.Program {
			return nil, errors.New("previous program name must differ from the program name")
		}
		if c.Service != nil {
			return nil, errors.New("previous archive cannot be combined with service")
		}
		if !slices.ContainsFunc(c.ManpageCommand, func(arg string) bool { return strings.Contains(arg, "{program}") }) {
			return nil, errors.New(`previous archive needs a manpage command that takes the program name "{program}"`)
		}
		for _, t := range p.targets {
			name := ArchiveName(prev.Program, o.Version, t.goos, t.goarch)
			if slices.Contains(reserved, name) {
				return nil, fmt.Errorf("previous archive name %q collides with an asset of the build", name)
			}
			reserved = append(reserved, name)
		}
	}
	var script string
	if u := c.UserInstall; u != nil {
		if c.Service == nil {
			return nil, errors.New("userInstall needs service")
		}
		if script = u.Script; script == "" {
			script = defaultUserScript
		}
		if !assetPattern.MatchString(script) {
			return nil, fmt.Errorf("invalid userInstall script name %q", script)
		}
		// Names that differ only in case would overwrite each other on some file systems.
		if slices.ContainsFunc(reserved, func(name string) bool { return strings.EqualFold(name, script) }) {
			return nil, fmt.Errorf("userInstall script name %q collides with an asset of the build", script)
		}
		reserved = append(reserved, script)
		if err := checkPostInstall("userInstall postInstall", u.PostInstall); err != nil {
			return nil, err
		}
	}
	if slices.Contains(reserved, o.SignatureAsset) {
		return nil, fmt.Errorf("signature asset name %q collides with an asset of the build", o.SignatureAsset)
	}
	if prev := o.PreviousSignature; prev != nil {
		if !previousNamespacePattern.MatchString(prev.Namespace) {
			return nil, fmt.Errorf("invalid previous signature namespace %q", prev.Namespace)
		}
		if prev.Namespace == o.Namespace {
			return nil, errors.New("previous signature namespace must differ from the namespace")
		}
		if !assetPattern.MatchString(prev.SignatureAsset) {
			return nil, fmt.Errorf("invalid previous signature asset name %q", prev.SignatureAsset)
		}
		if prev.SignatureAsset == o.SignatureAsset {
			return nil, errors.New("previous signature asset name must differ from the signature asset name")
		}
		if slices.Contains(reserved, prev.SignatureAsset) {
			return nil, fmt.Errorf("previous signature asset name %q collides with an asset of the build", prev.SignatureAsset)
		}
	}
	if len(c.ManpageCommand) == 0 || c.ManpageCommand[0] == "" || !slices.Contains(c.ManpageCommand, "{dir}") {
		return nil, errors.New(`manpage command is required and must take the output directory "{dir}"`)
	}
	if err := c.cgoSettings(); err != nil {
		return nil, err
	}
	if err := c.runnerSettings(); err != nil {
		return nil, err
	}
	if err := c.files(); err != nil {
		return nil, err
	}
	for _, f := range c.Files {
		info, err := os.Lstat(filepath.Join(p.Dir, filepath.FromSlash(f.Source)))
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("source %s is not a regular file", f.Source)
		}
	}
	if err := checkPostInstall("installer postInstall", c.Installer.PostInstall); err != nil {
		return nil, err
	}
	if c.Installer.PostInstall != nil && c.Service != nil {
		return nil, errors.New("installer postInstall cannot be combined with service. Use service postInstall")
	}
	if c.Service != nil {
		if err := c.service(o.Program); err != nil {
			return nil, err
		}
		file := filepath.Join(p.Dir, filepath.FromSlash(c.Service.Unit))
		info, err := os.Lstat(file)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("service unit %s is not a regular file", c.Service.Unit)
		}
		if p.unit, err = os.ReadFile(file); err != nil {
			return nil, err
		}
		rules := sysservice.UnitRules{Program: o.Program, Groups: c.Service.Groups, WritableConfig: c.Service.WritableConfig}
		if err := sysservice.ValidateUnit(p.unit, rules); err != nil {
			return nil, fmt.Errorf("service unit %s: %w", c.Service.Unit, err)
		}
	}
	if o.AllowedSigners == "" {
		return nil, errors.New("allowed signers file is required")
	}
	signers, err := os.ReadFile(filepath.Join(p.Dir, o.AllowedSigners))
	if err != nil {
		return nil, err
	}
	keys, err := ParseAllowedSigners(signers, o.Namespace)
	if err != nil {
		return nil, err
	}
	params := installer.Params{
		Program: o.Program, DisplayName: c.Installer.DisplayName, ReleasesURL: o.ReleasesURL,
		Namespace: o.Namespace, SignatureAsset: o.SignatureAsset, TrustedKeys: keys, Targets: c.Targets, NextStep: c.Installer.NextStep,
		PostInstall: slices.Clone(c.Installer.PostInstall),
	}
	if s := c.Service; s != nil {
		params.Service = &installer.Service{Groups: slices.Clone(s.Groups), AddInstallingUser: s.AddInstallingUser, WritableConfig: s.WritableConfig, PostInstall: slices.Clone(s.PostInstall)}
	}
	p.installers = map[string][]byte{}
	if u := c.UserInstall; u != nil {
		user := params
		user.Service, user.ScriptName = nil, script
		user.NextStep, user.PostInstall = u.NextStep, slices.Clone(u.PostInstall)
		for _, f := range c.Files {
			if f.ServiceOnly {
				user.OmitFiles = append(user.OmitFiles, f.Path)
			}
		}
		if p.installers[script], err = installer.Shell(user); err != nil {
			return nil, fmt.Errorf("userInstall: %w", err)
		}
		// install.sh installs the system service, which exists on linux only.
		params.Targets = slices.DeleteFunc(slices.Clone(c.Targets), func(t string) bool { return !strings.HasPrefix(t, "linux/") })
	}
	if slices.ContainsFunc(p.targets, func(t target) bool { return t.goos != "windows" }) {
		if p.installers["install.sh"], err = installer.Shell(params); err != nil {
			return nil, err
		}
	}
	if slices.ContainsFunc(p.targets, func(t target) bool { return t.goos == "windows" }) {
		if p.installers["install.ps1"], err = installer.PowerShell(params); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func emptyOutput(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("output directory %s is not empty", dir)
	}
	return nil
}

func (p *plan) env(extra ...string) []string {
	return append(os.Environ(), append([]string{"SOURCE_DATE_EPOCH=" + strconv.FormatInt(p.SourceDate.Unix(), 10)}, extra...)...)
}

// manpages runs the manpage command for program and returns the pages by file name.
func (p *plan) manpages(ctx context.Context, work, program string) (map[string][]byte, error) {
	dir := filepath.Join(work, "man-"+program)
	if err := os.Mkdir(dir, 0o755); err != nil {
		return nil, err
	}
	args := make([]string, len(p.ManpageCommand))
	for i, arg := range p.ManpageCommand {
		args[i] = strings.NewReplacer("{version}", p.Version, "{dir}", dir, "{program}", program).Replace(arg)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = p.Dir, p.env(), p.log, p.log
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("manpage command: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	pages := map[string][]byte{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !manpagePattern.MatchString(entry.Name()) {
			return nil, fmt.Errorf("manpage command wrote %s, not a regular <name>.1 file", entry.Name())
		}
		if pages[entry.Name()], err = os.ReadFile(filepath.Join(dir, entry.Name())); err != nil {
			return nil, err
		}
	}
	if len(pages) == 0 {
		return nil, errors.New("manpage command wrote no manpage")
	}
	return pages, nil
}

// build builds the program for t and returns it.
func (p *plan) build(ctx context.Context, work string, t target) ([]byte, error) {
	binary := filepath.Join(work, t.goos+"_"+t.goarch, p.Program)
	if t.goos == "windows" {
		binary += ".exe"
	}
	env := p.env("CGO_ENABLED=0", "GOOS="+t.goos, "GOARCH="+t.goarch)
	if g, ok := p.CGO[t.goos+"/"+t.goarch]; ok {
		var cleanup func()
		var err error
		env, cleanup, err = p.cgoBuild(ctx, g, t)
		defer cleanup()
		if err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-ldflags", "-s -w -X "+p.VersionVariable+"="+p.Version, "-o", binary, p.pkg)
	cmd.Dir, cmd.Stdout, cmd.Stderr = p.Dir, p.log, p.log
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("build %s/%s: %w", t.goos, t.goarch, err)
	}
	return os.ReadFile(binary)
}

// archive returns the checked archive of the built program under programName for t. Only the archive of
// the current program carries the service unit and the extra files, the unit and the files of the service
// only on linux.
func (p *plan) archive(t target, programName string, body []byte, manpages map[string][]byte, current bool) (string, []byte, error) {
	program := programName
	if t.goos == "windows" {
		program += ".exe"
	}
	entries := []entry{{name: "bin/" + program, body: body, executable: true}}
	if t.goos != "windows" {
		for name, page := range manpages {
			entries = append(entries, entry{name: "share/man/man1/" + name, body: page})
		}
	}
	if current {
		if p.unit != nil && t.goos == "linux" {
			entries = append(entries, entry{name: sysservice.UnitEntry(p.Program), body: p.unit})
		}
		for _, f := range p.Files {
			if f.ServiceOnly && t.goos != "linux" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(p.Dir, filepath.FromSlash(f.Source)))
			if err != nil {
				return "", nil, err
			}
			entries = append(entries, entry{name: f.Path, body: data})
		}
	}
	name := ArchiveName(programName, p.Version, t.goos, t.goarch)
	data, err := writeArchive(name, entries, p.SourceDate)
	if err != nil {
		return "", nil, err
	}
	got, err := release.ProgramSHA256(name, data, "bin/"+program)
	if sum := sha256.Sum256(body); err != nil || got != hex.EncodeToString(sum[:]) {
		return "", nil, fmt.Errorf("check %s: program does not verify: %v", name, err)
	}
	return name, data, nil
}

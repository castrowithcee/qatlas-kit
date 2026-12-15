package launchd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

// fakeHost answers dscl and launchctl like a macOS host with a local directory and a system domain.
type fakeHost struct {
	records map[string]map[string]map[string][]string // kind, record name, attribute
	loaded  map[string]bool
	calls   []string
	failOn  string // a call starting with it fails
	chowns  []string
}

func newFakeHost() *fakeHost {
	h := &fakeHost{records: map[string]map[string]map[string][]string{"Users": {}, "Groups": {}}, loaded: map[string]bool{}}
	h.records["Users"]["root"] = map[string][]string{"UniqueID": {"0"}, "PrimaryGroupID": {"0"}}
	h.records["Users"]["_other"] = map[string][]string{"UniqueID": {"499"}}
	h.records["Groups"]["_another"] = map[string][]string{"PrimaryGroupID": {"498"}}
	h.records["Groups"]["empty"] = map[string][]string{}
	return h
}

// kitAccount adds the account that Install creates for service.
func (h *fakeHost) kitAccount(service string, id string) {
	h.records["Users"]["_"+service] = map[string][]string{
		"UniqueID": {id}, "PrimaryGroupID": {id}, "UserShell": {"/usr/bin/false"}, "NFSHomeDirectory": {"/var/empty"},
		"IsHidden": {"1"}, "RealName": {service + " service account"}, "Password": {"*"},
	}
	h.records["Groups"]["_"+service] = map[string][]string{"PrimaryGroupID": {id}, "RealName": {service + " service account"}, "Password": {"*"}}
}

func (h *fakeHost) options(root string) []Option {
	return []Option{WithRoot(root), WithRunner(h.run), func(o *options) {
		o.retryDelay = 0
		o.chown = func(name string, uid, gid int) error {
			h.chowns = append(h.chowns, fmt.Sprintf("%s %d:%d", filepath.Base(name), uid, gid))
			return nil
		}
	}}
}

func (h *fakeHost) run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := path.Base(name) + " " + strings.Join(args, " ")
	h.calls = append(h.calls, call)
	if h.failOn != "" && strings.HasPrefix(call, h.failOn) {
		return []byte("secret detail"), errors.New("exit status 1")
	}
	switch {
	case name == dscl && len(args) == 4 && args[1] == "-list":
		var b strings.Builder
		for rec, attrs := range h.records[strings.TrimPrefix(args[2], "/")] {
			fmt.Fprintf(&b, "%-20s %s\n", rec, strings.Join(attrs[args[3]], " "))
		}
		return []byte(b.String()), nil
	case name == dscl && len(args) == 4 && args[0] == "-plist" && args[2] == "-read":
		kind, rec, _ := strings.Cut(strings.TrimPrefix(args[3], "/"), "/")
		attrs, ok := h.records[kind][rec]
		if !ok {
			return nil, errors.New("exit status 56")
		}
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<plist version=\"1.0\">\n<dict>\n")
		b.WriteString("\t<key>dsAttrTypeNative:blob</key>\n\t<array>\n\t\t<data>AAEC</data>\n\t</array>\n")
		for key, values := range attrs {
			// Like dscl, report IsHidden as a native attribute.
			prefix := "dsAttrTypeStandard:"
			if key == "IsHidden" {
				prefix = "dsAttrTypeNative:"
			}
			fmt.Fprintf(&b, "\t<key>%s%s</key>\n\t<array>\n", prefix, key)
			for _, v := range values {
				fmt.Fprintf(&b, "\t\t<string>%s</string>\n", v)
			}
			b.WriteString("\t</array>\n")
		}
		b.WriteString("</dict>\n</plist>\n")
		return []byte(b.String()), nil
	case name == dscl && args[1] == "-create":
		kind, rec, _ := strings.Cut(strings.TrimPrefix(args[2], "/"), "/")
		if h.records[kind][rec] == nil {
			h.records[kind][rec] = map[string][]string{}
		}
		if len(args) == 5 {
			h.records[kind][rec][args[3]] = []string{args[4]}
		}
		return nil, nil
	case name == dscl && args[1] == "-delete":
		kind, rec, _ := strings.Cut(strings.TrimPrefix(args[2], "/"), "/")
		delete(h.records[kind], rec)
		return nil, nil
	case name == launchctl && args[0] == "bootstrap":
		h.loaded[strings.TrimSuffix(filepath.Base(args[2]), ".plist")] = true
		return nil, nil
	case name == launchctl && args[0] == "bootout":
		label := strings.TrimPrefix(args[1], "system/")
		if !h.loaded[label] {
			return nil, errors.New("exit status 3")
		}
		delete(h.loaded, label)
		return nil, nil
	case name == launchctl && (args[0] == "print" || args[0] == "kickstart"):
		if !h.loaded[strings.TrimPrefix(args[len(args)-1], "system/")] {
			return nil, errors.New("exit status 113")
		}
		return []byte("state = running"), nil
	}
	return nil, fmt.Errorf("unexpected call %q", call)
}

func (h *fakeHost) count(prefix string) int {
	n := 0
	for _, c := range h.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func executable(t *testing.T) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "build-output")
	if err := os.WriteFile(name, []byte("example program"), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestInstallCreatesAccountAndFiles(t *testing.T) {
	root, h := t.TempDir(), newFakeHost()
	if err := Install(context.Background(), example, executable(t), h.options(root)...); err != nil {
		t.Fatal(err)
	}
	// 499 is taken by a user and 498 by a group, so the account gets 497.
	user, group := h.records["Users"]["_tool-worker"], h.records["Groups"]["_tool-worker"]
	if !slices.Equal(user["UniqueID"], []string{"497"}) || !slices.Equal(group["PrimaryGroupID"], []string{"497"}) ||
		!slices.Equal(user["UserShell"], []string{"/usr/bin/false"}) || !slices.Equal(user["IsHidden"], []string{"1"}) {
		t.Fatalf("account: user %v, group %v", user, group)
	}
	if !slices.Equal(h.chowns, []string{"tool-worker 497:497", "tool-worker 497:497"}) {
		t.Fatalf("chowns %q", h.chowns)
	}
	p := ServicePaths("tool", "tool-worker")
	host := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	if got, err := os.ReadFile(host(p.Program)); err != nil || string(got) != "example program" {
		t.Fatalf("program %q, %v", got, err)
	}
	want, _ := Plist(example)
	if got, err := os.ReadFile(host(p.Plist)); err != nil || string(got) != string(want) {
		t.Fatalf("plist %q, %v", got, err)
	}
	for _, dir := range []string{p.Config, p.State} {
		if info, err := os.Stat(host(dir)); err != nil || !info.IsDir() {
			t.Fatalf("%s: %v", dir, err)
		}
	}
	if runtime.GOOS != "windows" {
		for name, mode := range map[string]os.FileMode{p.Program: 0o755, p.Plist: 0o644, p.State: 0o750 | os.ModeDir} {
			if info, _ := os.Stat(host(name)); info.Mode() != mode {
				t.Fatalf("%s mode %v, want %v", name, info.Mode(), mode)
			}
		}
	}
	if h.count("launchctl") != 0 {
		t.Fatalf("Install loaded the daemon: %q", h.calls)
	}

	// A second installation from the installed program keeps the program and the account of the kit.
	creates := h.count("dscl . -create")
	if err := Install(context.Background(), example, host(p.Program), h.options(root)...); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(host(p.Program)); err != nil || string(got) != "example program" {
		t.Fatalf("program after reinstall %q, %v", got, err)
	}
	if h.count("dscl . -create") != creates {
		t.Fatalf("account created again: %q", h.calls)
	}
}

func TestInstallRefusesForeignAccount(t *testing.T) {
	tests := map[string]func(h *fakeHost){
		"user only":  func(h *fakeHost) { h.kitAccount("tool", "450"); delete(h.records["Groups"], "_tool") },
		"group only": func(h *fakeHost) { h.kitAccount("tool", "450"); delete(h.records["Users"], "_tool") },
		"login shell": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Users"]["_tool"]["UserShell"] = []string{"/bin/zsh"}
		},
		"visible": func(h *fakeHost) { h.kitAccount("tool", "450"); delete(h.records["Users"]["_tool"], "IsHidden") },
		"other real name": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Users"]["_tool"]["RealName"] = []string{"Example Person"}
		},
		"password": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Users"]["_tool"]["AuthenticationAuthority"] = []string{"x"}
		},
		"group members": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Groups"]["_tool"]["GroupMembership"] = []string{"alex"}
		},
		"other group mark": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Groups"]["_tool"]["RealName"] = []string{"x"}
		},
		"person range": func(h *fakeHost) { h.kitAccount("tool", "501") },
		"root id":      func(h *fakeHost) { h.kitAccount("tool", "0") },
		"ids differ": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Groups"]["_tool"]["PrimaryGroupID"] = []string{"451"}
		},
		"user without id": func(h *fakeHost) { h.kitAccount("tool", "450"); delete(h.records["Users"]["_tool"], "UniqueID") },
		"two ids": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Users"]["_tool"]["UniqueID"] = []string{"450", "451"}
		},
		"other primary grp": func(h *fakeHost) {
			h.kitAccount("tool", "450")
			h.records["Users"]["_tool"]["PrimaryGroupID"] = []string{"20"}
		},
	}
	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			root, h := t.TempDir(), newFakeHost()
			setup(h)
			before := fmt.Sprint(h.records)
			err := Install(context.Background(), Daemon{Program: "tool"}, executable(t), h.options(root)...)
			if err == nil || !strings.Contains(err.Error(), "_tool") {
				t.Fatalf("err %v", err)
			}
			if h.count("dscl . -create")+h.count("dscl . -delete") != 0 || fmt.Sprint(h.records) != before {
				t.Fatalf("account changed: %q", h.calls)
			}
			if entries, _ := os.ReadDir(root); len(entries) != 0 {
				t.Fatalf("files written: %v", entries)
			}
			h.calls = nil
			if err := Remove(context.Background(), "tool", h.options(root)...); err == nil || h.count("dscl . -delete") != 0 {
				t.Fatalf("Remove: err %v, calls %q", err, h.calls)
			}
		})
	}
}

func TestInstallRollsBackPartialAccount(t *testing.T) {
	for _, failOn := range []string{"dscl . -create /Groups/_tool RealName", "dscl . -create /Users/_tool IsHidden"} {
		root, h := t.TempDir(), newFakeHost()
		h.failOn = failOn
		err := Install(context.Background(), Daemon{Program: "tool"}, executable(t), h.options(root)...)
		if err == nil || strings.Contains(err.Error(), "secret detail") {
			t.Fatalf("%s: err %v", failOn, err)
		}
		if h.records["Users"]["_tool"] != nil || h.records["Groups"]["_tool"] != nil {
			t.Fatalf("%s: account left behind: %v", failOn, h.records)
		}
	}
}

func TestInstallRefusesNoFreeIDAndBadInput(t *testing.T) {
	root, h := t.TempDir(), newFakeHost()
	for id := minAccountID; id <= maxAccountID; id++ {
		h.records["Users"][fmt.Sprintf("_taken%d", id)] = map[string][]string{"UniqueID": {fmt.Sprint(id)}}
	}
	if err := Install(context.Background(), Daemon{Program: "tool"}, executable(t), h.options(root)...); err == nil {
		t.Fatal("installed without a free ID")
	}
	h = newFakeHost()
	if err := Install(context.Background(), Daemon{Program: "tool"}, "", h.options(root)...); err == nil || len(h.calls) != 0 {
		t.Fatalf("empty executable: %v, %q", err, h.calls)
	}
	if err := Install(context.Background(), Daemon{Program: "tool", Service: "admin"}, executable(t), h.options(root)...); err == nil || len(h.calls) != 0 {
		t.Fatalf("reserved service: %v, %q", err, h.calls)
	}
	if err := Install(context.Background(), Daemon{Program: "tool"}, root, h.options(root)...); err == nil {
		t.Fatal("directory installed as program")
	}
	h.records["Users"]["broken"] = map[string][]string{"UniqueID": {"x"}}
	if err := Install(context.Background(), Daemon{Program: "tool"}, executable(t), h.options(t.TempDir())...); err == nil {
		t.Fatal("unknown dscl format accepted")
	}
}

func TestInstallRefusesSymlinkedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	root, h := t.TempDir(), newFakeHost()
	if err := os.MkdirAll(filepath.Join(root, "var", "db"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "var", "db", "tool")); err != nil {
		t.Fatal(err)
	}
	if err := Install(context.Background(), Daemon{Program: "tool"}, executable(t), h.options(root)...); err == nil {
		t.Fatal("symbolic link accepted as state directory")
	}
	if len(h.chowns) != 1 || !strings.HasPrefix(h.chowns[0], "tool ") {
		t.Fatalf("chowns %q", h.chowns)
	}
}

func TestStartStopRemove(t *testing.T) {
	root, h := t.TempDir(), newFakeHost()
	ctx, d := context.Background(), Daemon{Program: "tool"}
	if err := Install(ctx, d, executable(t), h.options(root)...); err != nil {
		t.Fatal(err)
	}
	plist := filepath.Join(root, "Library", "LaunchDaemons", "tool.plist")
	h.calls = nil
	if err := Start(ctx, d, h.options(root)...); err != nil || !slices.Equal(h.calls, []string{"launchctl bootstrap system " + plist}) {
		t.Fatalf("Start: %v, %q", err, h.calls)
	}
	h.calls = nil
	if err := Stop(ctx, "tool", h.options(root)...); err != nil || !slices.Equal(h.calls, []string{"launchctl bootout system/tool"}) {
		t.Fatalf("Stop: %v, %q", err, h.calls)
	}
	if err := Stop(ctx, "tool", h.options(root)...); err == nil || !strings.Contains(err.Error(), "launchctl bootout system/tool") {
		t.Fatalf("Stop of an unloaded daemon: %v", err)
	}
	if err := Start(ctx, d, h.options(root)...); err != nil {
		t.Fatal(err)
	}
	h.calls = nil
	if err := Remove(ctx, "tool", h.options(root)...); err != nil {
		t.Fatal(err)
	}
	if h.loaded["tool"] || h.count("launchctl bootout system/tool") != 1 || h.records["Users"]["_tool"] != nil || h.records["Groups"]["_tool"] != nil {
		t.Fatalf("Remove left: loaded %v, records %v, calls %q", h.loaded, h.records, h.calls)
	}
	if _, err := os.Stat(plist); !os.IsNotExist(err) {
		t.Fatalf("plist left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "var", "db", "tool")); err != nil {
		t.Fatalf("state removed: %v", err)
	}
	h.calls = nil
	if err := Remove(ctx, "tool", h.options(root)...); err != nil || h.count("launchctl bootout") != 0 {
		t.Fatalf("Remove of a removed daemon: %v, %q", err, h.calls)
	}
	for _, f := range []func() error{
		func() error { return Stop(ctx, "root", h.options(root)...) },
		func() error { return Remove(ctx, "Tool", h.options(root)...) },
		func() error { return Start(ctx, Daemon{Program: "wheel"}, h.options(root)...) },
	} {
		h.calls = nil
		if err := f(); err == nil || len(h.calls) != 0 {
			t.Fatalf("invalid name: %v, %q", err, h.calls)
		}
	}
}

func TestStartRefusesTamperedPlist(t *testing.T) {
	root, h := t.TempDir(), newFakeHost()
	ctx, d := context.Background(), Daemon{Program: "tool"}
	if err := Install(ctx, d, executable(t), h.options(root)...); err != nil {
		t.Fatal(err)
	}
	plist := filepath.Join(root, "Library", "LaunchDaemons", "tool.plist")
	data, _ := os.ReadFile(plist)
	if err := os.WriteFile(plist, []byte(strings.ReplaceAll(string(data), "_tool", "root")), 0o644); err != nil {
		t.Fatal(err)
	}
	h.calls = nil
	if err := Start(ctx, d, h.options(root)...); err == nil || len(h.calls) != 0 {
		t.Fatalf("tampered plist: %v, %q", err, h.calls)
	}
	if err := Start(ctx, Daemon{Program: "other"}, h.options(root)...); err == nil || len(h.calls) != 0 {
		t.Fatalf("missing plist: %v, %q", err, h.calls)
	}
}

func TestBootstrapRetriesThenFails(t *testing.T) {
	root, h := t.TempDir(), newFakeHost()
	ctx, d := context.Background(), Daemon{Program: "tool"}
	if err := Install(ctx, d, executable(t), h.options(root)...); err != nil {
		t.Fatal(err)
	}
	h.failOn = "launchctl bootstrap"
	err := Start(ctx, d, h.options(root)...)
	if err == nil || strings.Contains(err.Error(), "secret detail") || h.count("launchctl bootstrap") != 10 {
		t.Fatalf("err %v, calls %q", err, h.calls)
	}
}

func TestRestart(t *testing.T) {
	root, h := t.TempDir(), newFakeHost()
	ctx, d := context.Background(), Daemon{Program: "tool"}
	if err := Install(ctx, d, executable(t), h.options(root)...); err != nil {
		t.Fatal(err)
	}
	if err := Start(ctx, d, h.options(root)...); err != nil {
		t.Fatal(err)
	}
	plist := Companion("tool", WithRoot(root)).Path

	h.calls = nil
	if err := Restart(ctx, d, selfupdate.Result{Latest: "v1.1.0"}, h.options(root)...); err != nil || !slices.Equal(h.calls, []string{"launchctl kickstart -k system/tool"}) {
		t.Fatalf("unchanged plist: %v, %q", err, h.calls)
	}
	h.calls = nil
	if err := Restart(ctx, d, selfupdate.Result{}, h.options(root)...); err != nil || len(h.calls) != 1 {
		t.Fatalf("zero result: %v, %q", err, h.calls)
	}
	h.calls = nil
	written := selfupdate.Result{Current: "v1.0.0", Latest: "v1.1.0", Companions: []string{"/other", plist}}
	if err := Restart(ctx, d, written, h.options(root)...); err != nil ||
		!slices.Equal(h.calls, []string{"launchctl bootout system/tool", "launchctl bootstrap system " + plist}) {
		t.Fatalf("written plist: %v, %q", err, h.calls)
	}

	h.calls, h.failOn = nil, "launchctl bootout"
	err := Restart(ctx, d, written, h.options(root)...)
	if err == nil || !strings.Contains(err.Error(), "v1.1.0") || !strings.Contains(err.Error(), "bootout system/tool") ||
		strings.Contains(err.Error(), "v1.0.0") || strings.Contains(err.Error(), "secret detail") || h.count("launchctl bootstrap") != 0 {
		t.Fatalf("bootout error: %v, calls %q", err, h.calls)
	}
	h.calls, h.failOn = nil, "launchctl kickstart"
	if err := Restart(ctx, d, selfupdate.Result{Latest: "v1.1.0"}, h.options(root)...); err == nil || !strings.Contains(err.Error(), "v1.1.0") || !strings.Contains(err.Error(), "kickstart") {
		t.Fatalf("kickstart error: %v", err)
	}

	h.calls, h.failOn = nil, ""
	if err := os.WriteFile(plist, []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Restart(ctx, d, written, h.options(root)...); err == nil || !strings.Contains(err.Error(), "v1.1.0") || len(h.calls) != 0 {
		t.Fatalf("invalid written plist: %v, %q", err, h.calls)
	}
	if err := Restart(ctx, Daemon{Program: "Tool"}, written, h.options(root)...); err == nil || len(h.calls) != 0 {
		t.Fatalf("invalid name: %v, %q", err, h.calls)
	}
}

func TestCompanionPassesSelfupdatePathCheck(t *testing.T) {
	root := t.TempDir()
	c := Companion("tool-worker", WithRoot(root))
	if c.Entry != "Library/LaunchDaemons/tool-worker.plist" || filepath.Base(c.Path) != "tool-worker.plist" || !filepath.IsAbs(c.Path) {
		t.Fatalf("companion: %+v", c)
	}
	if got := Companion("tool-worker"); got.Path != "/Library/LaunchDaemons/tool-worker.plist" {
		t.Fatalf("path without root: %q", got.Path)
	}
	if got := Companion("root"); got.Path != "" {
		t.Fatalf("reserved name has a path: %q", got.Path)
	}
}

func TestDefaultRunnerIsMacOSOnly(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the default runner works on macOS")
	}
	root := t.TempDir()
	err := Install(context.Background(), Daemon{Program: "tool"}, executable(t), WithRoot(root))
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("err %v", err)
	}
	if err := Remove(context.Background(), "tool", WithRoot(root)); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Remove: %v", err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("files written: %v", entries)
	}
}

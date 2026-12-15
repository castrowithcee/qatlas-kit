package winservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

var example = Service{Program: "tool", Service: "tool-worker", Args: []string{"serve", "--dir", `C:\Example Data\tool`}}

// escapeCases are command line arguments with the quoting syscall.EscapeArg gives them on Windows.
var escapeCases = map[string]string{
	"":                     `""`,
	"serve":                `serve`,
	`C:\Program Files\x`:   `"C:\Program Files\x"`,
	"tab\there":            "\"tab\there\"",
	`C:\tool\`:             `C:\tool\`,
	`C:\Program Files\x\`:  `"C:\Program Files\x\\"`,
	`say "hi"`:             `"say \"hi\""`,
	`a\"b`:                 `a\\\"b`,
	`a\\"b c`:              `"a\\\\\"b c"`,
	`"quoted"`:             `\"quoted\"`,
	`--name="two words"\\`: `"--name=\"two words\"\\\\"`,
}

func TestEscapeArg(t *testing.T) {
	for arg, want := range escapeCases {
		if got := escapeArg(arg); got != want {
			t.Errorf("escapeArg(%q) = %s, want %s", arg, got, want)
		}
	}
}

func TestServicePaths(t *testing.T) {
	root := t.TempDir()
	p, err := ServicePaths("tool", "tool-worker", WithRoot(root))
	if err != nil {
		t.Fatal(err)
	}
	want := Paths{
		Program: filepath.Join(root, "Program Files", "tool", "tool.exe"),
		Config:  filepath.Join(root, "ProgramData", "tool-worker", "config"),
		State:   filepath.Join(root, "ProgramData", "tool-worker", "state"),
	}
	if p != want {
		t.Fatalf("paths %+v, want %+v", p, want)
	}
	if p, _ := ServicePaths("tool", "", WithRoot(root)); p.State != filepath.Join(root, "ProgramData", "tool", "state") {
		t.Fatalf("default service: %+v", p)
	}
	if _, err := ServicePaths("tool", "", WithRoot("relative")); err == nil {
		t.Fatal("relative root accepted")
	}
}

func TestServiceDefinitionPassesValidation(t *testing.T) {
	root := t.TempDir()
	def, err := ServiceDefinition(example, WithRoot(root))
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(root, "Program Files", "tool", "tool.exe")
	want := Definition{
		BinaryPathName:   escapeArg(program) + ` serve --dir "C:\Example Data\tool"`,
		ServiceStartName: `NT SERVICE\tool-worker`,
		StartType:        0x2,
		ServiceType:      0x10,
	}
	if def != want {
		t.Fatalf("definition %+v, want %+v", def, want)
	}
	if !strings.HasPrefix(def.BinaryPathName, `"`) {
		t.Fatalf("a program path with a space is not quoted: %s", def.BinaryPathName)
	}
	if err := ValidateDefinition(def, example, WithRoot(root)); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidServiceIsRejected(t *testing.T) {
	root := t.TempDir()
	for name, s := range map[string]Service{
		"program":         {Program: "Tool"},
		"empty program":   {},
		"reserved":        {Program: "tool", Service: "admin"},
		"long service":    {Program: "tool", Service: strings.Repeat("a", 33)},
		"control":         {Program: "tool", Args: []string{"a\nb"}},
		"NUL":             {Program: "tool", Args: []string{"a\x00b"}},
		"invalid UTF-8":   {Program: "tool", Args: []string{"\xff"}},
		"path in program": {Program: `..\tool`},
	} {
		if _, err := ServiceDefinition(s, WithRoot(root)); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if err := ValidateDefinition(Definition{}, s, WithRoot(root)); err == nil {
			t.Errorf("%s: validated", name)
		}
		if err := Install(context.Background(), s, "example", WithRoot(root)); err == nil || errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: Install: %v", name, err)
		}
		if err := Remove(context.Background(), s, WithRoot(root)); err == nil || errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: Remove: %v", name, err)
		}
	}
	if err := Stop(context.Background(), "root"); err == nil || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Stop: %v", err)
	}
	if err := Install(context.Background(), example, "", WithRoot(root)); err == nil || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Install without executable: %v", err)
	}
}

func TestValidateDefinitionRejects(t *testing.T) {
	root := t.TempDir()
	good, err := ServiceDefinition(example, WithRoot(root))
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(root, "Program Files", "tool", "tool.exe")
	cases := map[string]struct {
		change func(*Definition)
		want   string
	}{
		"unquoted path": {func(d *Definition) {
			d.BinaryPathName = program + ` serve --dir "C:\Example Data\tool"`
		}, "BinaryPathName must be exactly"},
		"other program": {func(d *Definition) {
			d.BinaryPathName = strings.Replace(d.BinaryPathName, "tool.exe", "other.exe", 1)
		}, "BinaryPathName"},
		"extra argument":   {func(d *Definition) { d.BinaryPathName += " --debug" }, "BinaryPathName"},
		"missing argument": {func(d *Definition) { d.BinaryPathName = escapeArg(program) + " serve" }, "BinaryPathName"},
		"split argument": {func(d *Definition) {
			d.BinaryPathName = escapeArg(program) + ` serve --dir C:\Example Data\tool`
		}, "BinaryPathName"},
		"LocalSystem by default": {func(d *Definition) { d.ServiceStartName = "" }, "must not be a built-in account"},
		"LocalSystem":            {func(d *Definition) { d.ServiceStartName = "localsystem" }, "must not be a built-in account"},
		"local LocalSystem":      {func(d *Definition) { d.ServiceStartName = `.\LocalSystem` }, "must not be a built-in account"},
		"SYSTEM":                 {func(d *Definition) { d.ServiceStartName = `NT AUTHORITY\SYSTEM` }, "must not be a built-in account"},
		"LocalService":           {func(d *Definition) { d.ServiceStartName = `NT AUTHORITY\LocalService` }, "must not be a built-in account"},
		"NetworkService":         {func(d *Definition) { d.ServiceStartName = `nt authority\networkservice` }, "must not be a built-in account"},
		"other virtual account":  {func(d *Definition) { d.ServiceStartName = `NT SERVICE\tool` }, `ServiceStartName must be "NT SERVICE\\tool-worker"`},
		"user account":           {func(d *Definition) { d.ServiceStartName = `.\example-user` }, "ServiceStartName must be"},
		"other case":             {func(d *Definition) { d.ServiceStartName = `NT SERVICE\TOOL-WORKER` }, "ServiceStartName must be"},
		"manual start":           {func(d *Definition) { d.StartType = 0x3 }, "StartType must be automatic"},
		"disabled":               {func(d *Definition) { d.StartType = 0x4 }, "StartType"},
		"shared process":         {func(d *Definition) { d.ServiceType = 0x20 }, "ServiceType must be an own process"},
		"interactive":            {func(d *Definition) { d.ServiceType = 0x110 }, "ServiceType"},
		"kernel driver":          {func(d *Definition) { d.ServiceType = 0x1 }, "ServiceType"},
	}
	for name, c := range cases {
		d := good
		c.change(&d)
		err := ValidateDefinition(d, example, WithRoot(root))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want %q", name, err, c.want)
		}
	}
	err = ValidateDefinition(Definition{}, example, WithRoot(root))
	for _, want := range []string{"BinaryPathName", "built-in account", "StartType", "ServiceType"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("zero definition: err %v lacks %q", err, want)
		}
	}
}

func TestHostFunctionsAreWindowsOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the host functions work on Windows")
	}
	root := t.TempDir()
	ctx := context.Background()
	exe := filepath.Join(t.TempDir(), "build-output")
	if err := os.WriteFile(exe, []byte("example program"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"Install": Install(ctx, example, exe, WithRoot(root)),
		"Start":   Start(ctx, example, WithRoot(root)),
		"Stop":    Stop(ctx, "tool-worker"),
		"Restart": Restart(ctx, example, selfupdate.Result{}, WithRoot(root)),
		"Remove":  Remove(ctx, example, WithRoot(root)),
		"Run":     Run(func(context.Context) error { return nil }),
	} {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	err := Restart(ctx, example, selfupdate.Result{Latest: "v0.0.1"}, WithRoot(root))
	if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "version v0.0.1 is installed, but") {
		t.Errorf("Restart after an update: %v", err)
	}
	if _, err := ServicePaths("tool", ""); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("ServicePaths without root: %v", err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("files written: %v", entries)
	}
}

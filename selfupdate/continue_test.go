package selfupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/release"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"golang.org/x/crypto/ssh"
)

// updaterConfig is the configuration that testdata/updater reads.
type updaterConfig struct {
	API, Key, Record, Manpage string
	Transition, Continue      map[string]string
	Pending                   []string
}

func buildUpdater(t *testing.T, version string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), programFile("sample"))
	cmd := exec.Command("go", "build", "-ldflags", "-s -w -X main.version="+version, "-o", out, "./testdata/updater")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", version, err, output)
	}
	program, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// updaterReleases are releases of real programs: v2.0.0 updates from every version, each later one needs
// the stable one before.
type updaterReleases struct {
	api      *releaseAPI
	signer   ssh.Signer
	programs map[string][]byte
}

func publishUpdaters(t *testing.T) *updaterReleases {
	t.Helper()
	r := &updaterReleases{newReleaseAPI(t), releasetest.NewSigner(t), map[string][]byte{"v1.0.0": buildUpdater(t, "v1.0.0")}}
	oldest := ""
	for _, version := range []string{"v2.0.0", "v3.0.0", "v4.0.0", "v5.0.0-rc.1"} {
		r.programs[version] = buildUpdater(t, version)
		files := map[string][]byte{tarName(version): cliArchive(t, string(r.programs[version]), "man "+version)}
		if oldest != "" {
			files[release.DirectUpdateAsset] = directFile(t, oldest)
		}
		r.api.publish(version, releasetest.Release(t, r.signer, testNamespace, testSignatureAsset, files))
		oldest = version
	}
	return r
}

// updaterHost is an installation of v1.0.0.
type updaterHost struct {
	releases *updaterReleases
	client   *Client
	config   updaterConfig
	output   bytes.Buffer
}

func newUpdaterHost(t *testing.T, releases *updaterReleases, edit func(*updaterConfig)) *updaterHost {
	t.Helper()
	prefix, executable := installation(t)
	h := &updaterHost{releases: releases, config: updaterConfig{API: releases.api.base,
		Key:    string(ssh.MarshalAuthorizedKey(releases.signer.PublicKey())),
		Record: filepath.Join(t.TempDir(), "record"), Manpage: filepath.Join(prefix, "sample.1")}}
	if err := os.WriteFile(executable, releases.programs["v1.0.0"], 0o755); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(&h.config)
	}
	t.Setenv("SAMPLE_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	h.writeConfig(t)
	h.client = releases.api.client(releases.signer, executable)
	h.client.runStep = nil
	h.client.Companions = []Companion{{"share/man/man1/sample.1", h.config.Manpage}}
	h.client.ContinueArgs = []string{"continue"}
	h.client.TransitionPending = func(context.Context) (bool, error) { return false, nil }
	h.client.TransitionStdout, h.client.TransitionStderr = &h.output, &h.output
	return h
}

func (h *updaterHost) writeConfig(t *testing.T) {
	t.Helper()
	data, err := json.Marshal(h.config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("SAMPLE_CONFIG"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// update updates to tag in this process, which stands in for v1.0.0.
func (h *updaterHost) update(t *testing.T, ctx context.Context, tag string) (Result, error) {
	t.Helper()
	r, err := route(t, h.client, tag)
	if err != nil {
		t.Fatal(err)
	}
	return h.client.InstallRoute(ctx, r)
}

// run runs the update command of the installed program.
func (h *updaterHost) run(t *testing.T) (string, error) {
	t.Helper()
	out, err := exec.Command(h.client.Executable, "update").CombinedOutput()
	return string(out), err
}

func (h *updaterHost) assertInstalled(t *testing.T, version string) {
	t.Helper()
	got, err := os.ReadFile(h.client.Executable)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, h.releases.programs[version]) {
		t.Fatalf("the installed program is not %s\n%s", version, h.output.String())
	}
	if version != "v1.0.0" {
		assertFile(t, h.config.Manpage, "man "+version)
	}
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(h.client.Executable), ".selfupdate-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("leftovers %v, %v", leftovers, err)
	}
}

func (h *updaterHost) assertRecord(t *testing.T, want ...string) {
	t.Helper()
	assertFile(t, h.config.Record, strings.Join(want, "\n")+"\n")
}

func assertStopped(t *testing.T, h *updaterHost, result Result, err error, target, installed string) *ContinuationError {
	t.Helper()
	var stopped *ContinuationError
	if !errors.As(err, &stopped) || stopped.Target != target || stopped.Installed != installed {
		t.Fatalf("error = %v, want a *ContinuationError to %s at %s\n%s", err, target, installed, h.output.String())
	}
	if result.Latest != installed || !result.Updated || result.Current != "v1.0.0" {
		t.Fatalf("result %+v", result)
	}
	h.assertInstalled(t, installed)
	return stopped
}

func TestUpdateThroughIntermediateVersions(t *testing.T) {
	releases := publishUpdaters(t)
	ctx := context.Background()

	for _, test := range []struct {
		target string
		record []string
	}{
		{"v2.0.0", []string{"v2.0.0 transition v1.0.0"}},
		{"v3.0.0", []string{"v2.0.0 transition v1.0.0", "v2.0.0 continue v2.0.0 v3.0.0", "v3.0.0 transition v2.0.0"}},
		{"v5.0.0-rc.1", []string{"v2.0.0 transition v1.0.0", "v2.0.0 continue v2.0.0 v5.0.0-rc.1", "v3.0.0 transition v2.0.0",
			"v3.0.0 continue v3.0.0 v5.0.0-rc.1", "v4.0.0 transition v3.0.0", "v4.0.0 continue v4.0.0 v5.0.0-rc.1",
			"v5.0.0-rc.1 transition v4.0.0"}},
	} {
		t.Run("to "+test.target, func(t *testing.T) {
			h := newUpdaterHost(t, releases, nil)
			result, err := h.update(t, ctx, test.target)
			if err != nil {
				t.Fatalf("%v\n%s", err, h.output.String())
			}
			if result.Current != "v1.0.0" || result.Latest != test.target || !result.Updated || !result.UpdateAvailable ||
				result.Prerelease != strings.Contains(test.target, "-") || !slices.Equal(result.Companions, []string{h.config.Manpage}) {
				t.Fatalf("result %+v", result)
			}
			h.assertInstalled(t, test.target)
			h.assertRecord(t, test.record...)
		})
	}

	t.Run("from the running program", func(t *testing.T) {
		h := newUpdaterHost(t, releases, nil)
		if out, err := h.run(t); err != nil || !strings.HasSuffix(strings.TrimSpace(out), "updated v4.0.0") {
			t.Fatalf("%v\n%s", err, out)
		}
		h.assertInstalled(t, "v4.0.0")
		h.assertRecord(t, "v1.0.0 update", "v2.0.0 transition v1.0.0", "v2.0.0 continue v2.0.0 v4.0.0",
			"v3.0.0 transition v2.0.0", "v3.0.0 continue v3.0.0 v4.0.0", "v4.0.0 transition v3.0.0")
	})

	t.Run("from a prerelease", func(t *testing.T) {
		h := newUpdaterHost(t, releases, nil)
		h.client.CurrentVersion = "v2.0.0-rc.1"
		if _, err := h.update(t, ctx, "v3.0.0"); err != nil {
			t.Fatalf("%v\n%s", err, h.output.String())
		}
		h.assertInstalled(t, "v3.0.0")
		h.assertRecord(t, "v2.0.0 transition v2.0.0-rc.1", "v2.0.0 continue v2.0.0 v3.0.0", "v3.0.0 transition v2.0.0")
	})

	t.Run("first transition fails", func(t *testing.T) {
		h := newUpdaterHost(t, releases, func(c *updaterConfig) { c.Transition = map[string]string{"v2.0.0": "failed"} })
		result, err := h.update(t, ctx, "v4.0.0")
		var te *TransitionError
		if !errors.As(err, &te) || te.Reverted || result.Latest != "v2.0.0" || !result.Updated {
			t.Fatalf("result %+v, %v", result, err)
		}
		h.assertInstalled(t, "v2.0.0")
		h.assertRecord(t, "v2.0.0 transition v1.0.0")
	})

	// Each of these ends at v2.0.0 with the update incomplete; once the cause is gone, a new update of the
	// installed program reaches the newest release.
	for name, test := range map[string]struct {
		edit   func(*updaterConfig)
		record []string
		text   string
	}{
		"later step reverted": {func(c *updaterConfig) { c.Transition = map[string]string{"v3.0.0": "reverted"} },
			[]string{"v3.0.0 transition v2.0.0"}, "previous version restored"},
		"version cannot continue":  {func(c *updaterConfig) { c.Continue = map[string]string{"v2.0.0": "failed"} }, nil, "did not continue"},
		"version exits as success": {func(c *updaterConfig) { c.Continue = map[string]string{"v2.0.0": "silent"} }, nil, "did not continue"},
		"version is another one":   {func(c *updaterConfig) { c.Continue = map[string]string{"v2.0.0": "wrong version"} }, nil, "not v2.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newUpdaterHost(t, releases, test.edit)
			result, err := h.update(t, ctx, "v4.0.0")
			if stopped := assertStopped(t, h, result, err, "v4.0.0", "v2.0.0"); !strings.Contains(stopped.Error(), test.text) {
				t.Fatalf("error %q does not contain %q", stopped, test.text)
			}
			record := append([]string{"v2.0.0 transition v1.0.0", "v2.0.0 continue v2.0.0 v4.0.0"}, test.record...)
			h.assertRecord(t, record...)
			h.config.Transition, h.config.Continue = nil, nil
			h.writeConfig(t)
			if out, err := h.run(t); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			h.assertInstalled(t, "v4.0.0")
			h.assertRecord(t, append(record, "v2.0.0 update", "v3.0.0 transition v2.0.0", "v3.0.0 continue v3.0.0 v4.0.0",
				"v4.0.0 transition v3.0.0")...)
		})
	}

	t.Run("later step fails", func(t *testing.T) {
		h := newUpdaterHost(t, releases, func(c *updaterConfig) { c.Transition = map[string]string{"v3.0.0": "failed"} })
		result, err := h.update(t, ctx, "v4.0.0")
		assertStopped(t, h, result, err, "v4.0.0", "v3.0.0")
		h.assertRecord(t, "v2.0.0 transition v1.0.0", "v2.0.0 continue v2.0.0 v4.0.0", "v3.0.0 transition v2.0.0")
	})

	t.Run("exit code after reaching the target", func(t *testing.T) {
		h := newUpdaterHost(t, releases, func(c *updaterConfig) { c.Continue = map[string]string{"v2.0.0": "exit after"} })
		result, err := h.update(t, ctx, "v3.0.0")
		stopped := assertStopped(t, h, result, err, "v3.0.0", "v3.0.0")
		var exit *exec.ExitError
		if !errors.As(stopped, &exit) || exit.ExitCode() != 3 {
			t.Fatalf("error %v", stopped)
		}
	})

	t.Run("pending transition", func(t *testing.T) {
		h := newUpdaterHost(t, releases, func(c *updaterConfig) { c.Pending = []string{"v3.0.0"} })
		result, err := h.update(t, ctx, "v4.0.0")
		var pending *TransitionPendingError
		if !errors.As(err, &pending) || pending.Version != "v3.0.0" || pending.Target != "v4.0.0" || result.Latest != "v3.0.0" || !result.Updated {
			t.Fatalf("result %+v, %v\n%s", result, err, h.output.String())
		}
		h.assertInstalled(t, "v3.0.0")
		if out, err := h.run(t); err == nil || !strings.Contains(out, "pending transition") {
			t.Fatalf("update with a pending transition: %v\n%s", err, out)
		}
		h.assertInstalled(t, "v3.0.0")
		h.config.Pending = nil
		h.writeConfig(t)
		if out, err := h.run(t); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		h.assertInstalled(t, "v4.0.0")
	})

	// cancelAt ends the context once the record holds line.
	cancelAt := func(t *testing.T, h *updaterHost, line string) context.Context {
		ctx, cancel := context.WithCancel(ctx)
		t.Cleanup(cancel)
		go func() {
			for ctx.Err() == nil {
				if data, _ := os.ReadFile(h.config.Record); strings.Contains(string(data), line) {
					cancel()
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		return ctx
	}

	t.Run("cancelled in a later step", func(t *testing.T) {
		h := newUpdaterHost(t, releases, func(c *updaterConfig) { c.Transition = map[string]string{"v3.0.0": "hang"} })
		result, err := h.update(t, cancelAt(t, h, "v3.0.0 transition"), "v4.0.0")
		if stopped := assertStopped(t, h, result, err, "v4.0.0", "v3.0.0"); !errors.Is(stopped, context.Canceled) {
			t.Fatalf("error %v", stopped)
		}
	})

	t.Run("cancelled without an answer", func(t *testing.T) {
		h := newUpdaterHost(t, releases, func(c *updaterConfig) { c.Continue = map[string]string{"v2.0.0": "hang"} })
		h.client.continueGrace = 10 * time.Millisecond
		result, err := h.update(t, cancelAt(t, h, "v2.0.0 continue"), "v4.0.0")
		if stopped := assertStopped(t, h, result, err, "v4.0.0", "v2.0.0"); !errors.Is(stopped, context.Canceled) {
			t.Fatalf("error %v", stopped)
		}
	})

	if runtime.GOOS != "windows" {
		t.Run("version cannot start", func(t *testing.T) {
			h := newUpdaterHost(t, releases, nil)
			h.client.AfterReplace = func(context.Context, ReleaseFiles) {
				if err := os.Chmod(h.client.Executable, 0o600); err != nil {
					t.Error(err)
				}
			}
			result, err := h.update(t, ctx, "v4.0.0")
			assertStopped(t, h, result, err, "v4.0.0", "v2.0.0")
		})
	}
}

func TestReadReportAcceptsOnlyConfirmedResults(t *testing.T) {
	name := filepath.Join(t.TempDir(), "report.json")
	for _, good := range []string{
		`{"format":1,"target":"v4.0.0","installed":"v4.0.0","state":"complete","companions":["a"]}`,
		`{"format":1,"target":"v4.0.0","installed":"v2.0.0","state":"pending"}`,
		`{"format":1,"target":"v4.0.0","installed":"v3.0.0","state":"failed","error":"why"}`,
	} {
		writeFile(t, name, good)
		if _, err := readReport(name, "v2.0.0", "v4.0.0"); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{
		``, `{`, `{}`,
		`{"format":2,"target":"v4.0.0","installed":"v4.0.0","state":"complete"}`,
		`{"format":1,"target":"v5.0.0","installed":"v4.0.0","state":"complete"}`,
		`{"format":1,"target":"v4.0.0","installed":"v3.0.0","state":"complete"}`,
		`{"format":1,"target":"v4.0.0","installed":"v4.0.0","state":"pending"}`,
		`{"format":1,"target":"v4.0.0","installed":"v1.0.0","state":"failed","error":"why"}`,
		`{"format":1,"target":"v4.0.0","installed":"v5.0.0","state":"failed","error":"why"}`,
		`{"format":1,"target":"v4.0.0","installed":"","state":"failed","error":"why"}`,
		`{"format":1,"target":"v4.0.0","installed":"v3.0.0","state":"failed"}`,
		`{"format":1,"target":"v4.0.0","installed":"v4.0.0","state":"done"}`,
		`{"format":1,"target":"v4.0.0","installed":"v4.0.0","state":"complete","more":1}`,
		`{"format":1,"target":"v4.0.0","installed":"v4.0.0","state":"complete"}{}`,
		`{"format":1,"target":"v4.0.0","installed":"v4.0.0","state":"complete"}` + strings.Repeat(" ", maxReportBytes),
	} {
		writeFile(t, name, bad)
		if r, err := readReport(name, "v2.0.0", "v4.0.0"); err == nil || r != nil {
			t.Errorf("accepted %.120s", bad)
		}
	}
	if _, err := readReport(name+".missing", "v2.0.0", "v4.0.0"); err == nil {
		t.Error("accepted a missing report")
	}
}

func TestContinueRefusesBeforeAnyChange(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishRoute(t, api, signer)
	open, stop := io.Pipe()
	defer stop.Close()
	existing := filepath.Join(t.TempDir(), "existing")
	writeFile(t, existing, "kept")
	for name, test := range map[string]struct {
		args  []string
		stdin io.Reader
		edit  func(*Client)
	}{
		"no arguments":      {args: nil},
		"too many":          {args: []string{"v2.0.0", "v3.0.0", "", ""}},
		"relative report":   {args: []string{"v2.0.0", "v3.0.0", "report.json"}},
		"existing report":   {args: []string{"v2.0.0", "v3.0.0", existing}},
		"other version":     {args: []string{"v2.1.0", "v3.0.0", ""}},
		"older target":      {args: []string{"v2.0.0", "v1.5.0", ""}},
		"same target":       {args: []string{"v2.0.0", "v2.0.0", ""}},
		"invalid target":    {args: []string{"v2.0.0", "3.0.0", ""}},
		"missing target":    {args: []string{"v2.0.0", "v9.0.0", ""}},
		"input has ended":   {args: []string{"v2.0.0", "v3.0.0", ""}, stdin: strings.NewReader("")},
		"no continuation":   {args: []string{"v2.0.0", "v3.0.0", ""}, edit: func(c *Client) { c.ContinueArgs, c.TransitionPending = nil, nil }},
		"development build": {args: []string{"v2.0.0", "v3.0.0", ""}, edit: func(c *Client) { c.CurrentVersion = "dev" }},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := routeClient(t, api, signer, "v2.0.0")
			if test.edit != nil {
				test.edit(c)
			}
			report := ""
			if len(test.args) == 3 && test.args[2] == "" {
				report = filepath.Join(t.TempDir(), "report.json")
				test.args[2] = report
			}
			if test.stdin == nil {
				test.stdin = open
			} else {
				// The input may end only after the download began, so the hook waits for it.
				c.BeforeReplace = func(ctx context.Context, _ ReleaseFiles) error {
					<-ctx.Done()
					return ctx.Err()
				}
			}
			result, err := c.continueFrom(context.Background(), test.args, test.stdin)
			if err == nil || result.Updated {
				t.Fatalf("result %+v, %v", result, err)
			}
			assertFile(t, c.Executable, "old program")
			assertFile(t, existing, "kept")
			if report != "" && test.args[1] == "v3.0.0" && test.args[0] == "v2.0.0" {
				r, err := readReport(report, "v2.0.0", "v3.0.0")
				if err != nil || r.State != continueFailed || r.Installed != "v2.0.0" {
					t.Fatalf("report %+v, %v", r, err)
				}
			}
		})
	}
}

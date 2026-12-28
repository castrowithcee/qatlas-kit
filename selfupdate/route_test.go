package selfupdate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"golang.org/x/crypto/ssh"
)

// routeClient is a client that can continue an update. Its releases are not built to run.
func routeClient(t *testing.T, api *releaseAPI, signer ssh.Signer, current string) (*Client, *recorder) {
	t.Helper()
	c, rec := directClient(t, api, signer, current)
	c.ContinueArgs = []string{"continue"}
	c.TransitionPending = func(context.Context) (bool, error) { return false, nil }
	return c, rec
}

// publishRoute publishes v2.0.0, which updates from every version, v3.0.0 and v4.0.0, which each need the
// one before, and prereleases between and after them.
func publishRoute(t *testing.T, api *releaseAPI, signer ssh.Signer) {
	t.Helper()
	publishSigned(t, api, signer, "v2.0.0", testNamespace, testSignatureAsset)
	publishSigned(t, api, signer, "v2.5.0-rc.1", testNamespace, testSignatureAsset)
	publishDirect(t, api, signer, "v3.0.0", directFile(t, "v2.0.0"), true)
	publishDirect(t, api, signer, "v4.0.0", directFile(t, "v3.0.0"), true)
	publishDirect(t, api, signer, "v5.0.0-rc.1", directFile(t, "v4.0.0"), true)
}

func route(t *testing.T, c *Client, tag string) (*Route, error) {
	t.Helper()
	target, err := c.Target(context.Background(), tag)
	if err != nil {
		t.Fatal(err)
	}
	return c.Route(context.Background(), target)
}

func TestRouteListsRequiredVersionsWithoutArchives(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishRoute(t, api, signer)
	for _, test := range []struct {
		current, target string
		want            []string
	}{
		{"v1.0.0", "v2.0.0", []string{"v2.0.0"}},
		{"v2.0.0", "v3.0.0", []string{"v3.0.0"}},
		{"v1.0.0", "v3.0.0", []string{"v2.0.0", "v3.0.0"}},
		{"v1.0.0", "v4.0.0", []string{"v2.0.0", "v3.0.0", "v4.0.0"}},
		{"v2.1.0", "v4.0.0", []string{"v3.0.0", "v4.0.0"}},
		{"v1.0.0", "v5.0.0-rc.1", []string{"v2.0.0", "v3.0.0", "v4.0.0", "v5.0.0-rc.1"}},
		{"v2.0.0-rc.1", "v3.0.0", []string{"v2.0.0", "v3.0.0"}},
		{"v3.0.0-rc.1", "v4.0.0", []string{"v3.0.0", "v4.0.0"}},
		{"v4.0.0", "v3.0.0", []string{"v3.0.0"}},
	} {
		c, rec := routeClient(t, api, signer, test.current)
		r, err := route(t, c, test.target)
		if err != nil || !slices.Equal(r.Versions(), test.want) {
			t.Errorf("%s to %s: %+v, %v; want %v", test.current, test.target, r, err, test.want)
		}
		for _, rel := range api.releases {
			if rec.fetched(api, rel.TagName, tarName(rel.TagName)) {
				t.Errorf("%s to %s downloaded the archive of %s", test.current, test.target, rel.TagName)
			}
		}
	}
}

func TestRouteWithoutContinuationIsRefused(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishRoute(t, api, signer)
	c, _ := directClient(t, api, signer, "v1.0.0")
	_, routeErr := route(t, c, "v4.0.0")
	_, updateErr := c.Update(context.Background())
	for _, err := range []error{routeErr, updateErr} {
		var direct *DirectUpdateError
		if !errors.As(err, &direct) || direct.Version != "v4.0.0" || direct.OldestDirect != "v3.0.0" {
			t.Errorf("error = %v", err)
		}
	}
	assertFile(t, c.Executable, "old program")
}

func TestRouteNamesUnusableIntermediateVersion(t *testing.T) {
	signer := releasetest.NewSigner(t)
	for name, test := range map[string]struct {
		publish func(t *testing.T, api *releaseAPI)
		reason  TargetReason
	}{
		"missing": {func(*testing.T, *releaseAPI) {}, TargetNotFound},
		"draft": {func(t *testing.T, api *releaseAPI) {
			publishSigned(t, api, signer, "v2.0.0", testNamespace, testSignatureAsset)
			api.releases[len(api.releases)-1].Draft = true
		}, TargetIneligible},
		"unsigned": {func(t *testing.T, api *releaseAPI) {
			assets := releasetest.Release(t, signer, testNamespace, testSignatureAsset, archives(t, "v2.0.0"))
			delete(assets, testSignatureAsset)
			api.publish("v2.0.0", assets)
		}, TargetIneligible},
		"foreign key": {func(t *testing.T, api *releaseAPI) {
			publishSigned(t, api, releasetest.NewSigner(t), "v2.0.0", testNamespace, testSignatureAsset)
		}, 0},
		"foreign asset": {func(t *testing.T, api *releaseAPI) {
			publishSigned(t, api, signer, "v2.0.0", testNamespace, testSignatureAsset)
			api.releases[len(api.releases)-1].Assets[0].APIURL = "https://example.org/asset"
		}, TargetIneligible},
		"archive not listed": {func(t *testing.T, api *releaseAPI) {
			assets := releasetest.Release(t, signer, testNamespace, testSignatureAsset, archives(t, "v1.9.0"))
			assets[tarName("v2.0.0")] = assets[tarName("v1.9.0")]
			api.publish("v2.0.0", assets)
		}, 0},
		"invalid boundary": {func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", []byte(`{"format":2,"oldestDirect":"v1.0.0"}`), true)
		}, TargetIneligible},
		"boundary at itself": {func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", directFile(t, "v2.0.0"), true)
		}, TargetIneligible},
		"boundary above": {func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", directFile(t, "v3.0.0"), true)
		}, TargetIneligible},
	} {
		t.Run(name, func(t *testing.T) {
			api := newReleaseAPI(t)
			publishDirect(t, api, signer, "v3.0.0", directFile(t, "v2.0.0"), true)
			test.publish(t, api)
			c, rec := routeClient(t, api, signer, "v1.0.0")
			_, routeErr := route(t, c, "v3.0.0")
			_, updateErr := c.Update(context.Background())
			for _, err := range []error{routeErr, updateErr} {
				var failed *RouteError
				if !errors.As(err, &failed) || failed.Version != "v2.0.0" || !strings.Contains(err.Error(), "v2.0.0") {
					t.Fatalf("error = %v, want a *RouteError for v2.0.0", err)
				}
				var target *TargetError
				if errors.As(err, &target) != (test.reason != 0) || target != nil && target.Reason != test.reason {
					t.Errorf("error = %v, want reason %d", err, test.reason)
				}
			}
			for _, tag := range []string{"v2.0.0", "v3.0.0"} {
				if rec.fetched(api, tag, tarName(tag)) {
					t.Errorf("archive of %s was downloaded", tag)
				}
			}
			assertFile(t, c.Executable, "old program")
		})
	}
}

func TestRouteRefusesTargetBoundaryAboveItself(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishDirect(t, api, signer, "v3.0.0", directFile(t, "v4.0.0"), true)
	publishDirect(t, api, signer, "v4.0.0", directFile(t, "v3.0.0"), true)
	c, _ := routeClient(t, api, signer, "v1.0.0")
	if _, err := route(t, c, "v3.0.0"); !isIneligible(err) {
		t.Fatalf("error = %v", err)
	}
}

func TestRollbackIsOneStep(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishRoute(t, api, signer)
	c, rec := routeClient(t, api, signer, "v5.0.0")
	c.TransitionPending = func(context.Context) (bool, error) { return true, nil }
	r, err := route(t, c, "v3.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.InstallRoute(context.Background(), r); err == nil || !strings.Contains(err.Error(), "rollback validation") {
		t.Fatalf("rollback without validation: %v", err)
	}
	c.ValidateRollback = func(context.Context, *Prepared) error { return nil }
	result, err := c.InstallRoute(context.Background(), r)
	if err != nil || result.Latest != "v3.0.0" || !result.Updated {
		t.Fatalf("rollback: %+v, %v", result, err)
	}
	if rec.fetched(api, "v3.0.0", release.DirectUpdateAsset) {
		t.Error("rollback read the direct update file")
	}
	assertFile(t, c.Executable, "program v3.0.0")
}

func TestPendingTransitionStopsBeforeReleaseWithBoundary(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishRoute(t, api, signer)
	c, rec := routeClient(t, api, signer, "v3.0.0")
	pending, checkErr := true, error(nil)
	c.TransitionPending = func(context.Context) (bool, error) { return pending, checkErr }
	_, err := c.Update(context.Background())
	var stopped *TransitionPendingError
	if !errors.As(err, &stopped) || stopped.Version != "v3.0.0" || stopped.Target != "v4.0.0" {
		t.Fatalf("update: %v", err)
	}
	pending, checkErr = false, errors.New("unreadable state")
	if _, err := c.Update(context.Background()); !errors.Is(err, checkErr) {
		t.Fatalf("update with a failing check: %v", err)
	}
	if rec.fetched(api, "v4.0.0", tarName("v4.0.0")) {
		t.Error("archive was downloaded")
	}
	assertFile(t, c.Executable, "old program")

	pending, checkErr, c.CurrentVersion = true, nil, "v1.0.0"
	r, err := route(t, c, "v2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := c.InstallRoute(context.Background(), r); err != nil || result.Latest != "v2.0.0" {
		t.Fatalf("release without a boundary: %+v, %v", result, err)
	}
}

func TestInstallRouteRefusesForeignRoute(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishRoute(t, api, signer)
	c, _ := routeClient(t, api, signer, "v1.0.0")
	r, err := route(t, c, "v3.0.0")
	if err != nil {
		t.Fatal(err)
	}
	other, plain := *c, *c
	other.CurrentVersion = "v2.5.0"
	plain.ContinueArgs, plain.TransitionPending = nil, nil
	for name, run := range map[string]func() (Result, error){
		"nil":             func() (Result, error) { return c.InstallRoute(context.Background(), nil) },
		"empty":           func() (Result, error) { return c.InstallRoute(context.Background(), &Route{}) },
		"other version":   func() (Result, error) { return other.InstallRoute(context.Background(), r) },
		"no continuation": func() (Result, error) { return plain.InstallRoute(context.Background(), r) },
	} {
		if _, err := run(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	assertFile(t, c.Executable, "old program")
}

func TestContinuationOptionsNeedEachOther(t *testing.T) {
	c, _ := testClient(t, nil)
	c.ContinueArgs = []string{"continue"}
	if _, err := c.validate(); err == nil {
		t.Error("continuation without a check for a pending transition accepted")
	}
	c.ContinueArgs, c.TransitionPending = nil, func(context.Context) (bool, error) { return false, nil }
	if _, err := c.validate(); err == nil {
		t.Error("check for a pending transition without continuation accepted")
	}
}

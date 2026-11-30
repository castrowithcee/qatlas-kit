package selfupdate

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"golang.org/x/crypto/ssh"
)

// recorder remembers the asset URLs a client requests.
type recorder struct {
	next http.RoundTripper
	mu   sync.Mutex
	urls []string
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.urls = append(r.urls, req.URL.Path)
	r.mu.Unlock()
	return r.next.RoundTrip(req)
}

// fetched reports whether the asset of release tag with the given name was requested.
func (r *recorder) fetched(api *releaseAPI, tag, name string) bool {
	for _, rel := range api.releases {
		if rel.TagName != tag {
			continue
		}
		for _, a := range rel.Assets {
			if a.Name == name {
				for _, u := range r.urls {
					if strings.HasSuffix(a.APIURL, u) {
						return true
					}
				}
			}
		}
	}
	return false
}

func directClient(t *testing.T, api *releaseAPI, signer ssh.Signer, current string) (*Client, *recorder) {
	t.Helper()
	_, executable := installation(t)
	c := api.client(signer, executable)
	c.CurrentVersion = current
	rec := &recorder{next: c.HTTPClient.Transport}
	hc := *c.HTTPClient
	hc.Transport = rec
	c.HTTPClient = &hc
	return c, rec
}

// publishDirect publishes tag with the direct update file. listed makes checksums.txt list it; without it
// the file is added to the release unsigned.
func publishDirect(t *testing.T, api *releaseAPI, signer ssh.Signer, tag string, content []byte, listed bool) {
	t.Helper()
	files := archives(t, tag)
	if listed {
		files[release.DirectUpdateAsset] = content
	}
	assets := releasetest.Release(t, signer, testNamespace, testSignatureAsset, files)
	assets[release.DirectUpdateAsset] = content
	api.publish(tag, assets)
}

func directFile(t *testing.T, oldest string) []byte {
	t.Helper()
	data, err := release.MarshalDirectUpdate(oldest)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func prepareTag(t *testing.T, c *Client, tag string) error {
	t.Helper()
	target, err := c.Target(context.Background(), tag)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Prepare(context.Background(), target)
	return err
}

func TestDirectUpdateRefusesBelowBoundaryBeforeArchive(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishDirect(t, api, signer, "v2.0.0", directFile(t, "v1.5.0"), true)
	c, rec := directClient(t, api, signer, "v1.0.0")
	err := prepareTag(t, c, "v2.0.0")
	var direct *DirectUpdateError
	if !errors.As(err, &direct) || direct.Version != "v2.0.0" || direct.OldestDirect != "v1.5.0" {
		t.Fatalf("prepare: %v", err)
	}
	if rec.fetched(api, "v2.0.0", tarName("v2.0.0")) {
		t.Error("archive was downloaded")
	}
	if !rec.fetched(api, "v2.0.0", release.DirectUpdateAsset) {
		t.Error("direct update file was not read")
	}
	if _, err := c.Update(context.Background()); !errors.As(err, &direct) || direct.OldestDirect != "v1.5.0" {
		t.Fatalf("update: %v", err)
	}
	if rec.fetched(api, "v2.0.0", tarName("v2.0.0")) {
		t.Error("update downloaded the archive")
	}
	assertFile(t, c.Executable, "old program")
}

func TestDirectUpdateAtOrAboveBoundaryPreparesNormally(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishDirect(t, api, signer, "v2.0.0", directFile(t, "v1.5.0"), true)
	for _, current := range []string{"v1.5.0", "v1.6.0"} {
		c, rec := directClient(t, api, signer, current)
		if err := prepareTag(t, c, "v2.0.0"); err != nil {
			t.Fatalf("%s: %v", current, err)
		}
		if !rec.fetched(api, "v2.0.0", tarName("v2.0.0")) {
			t.Errorf("%s: archive was not downloaded", current)
		}
	}
}

func TestDirectUpdateListedButUnusableIsIneligible(t *testing.T) {
	signer := releasetest.NewSigner(t)
	good := directFile(t, "v1.5.0")
	cases := map[string]func(t *testing.T, api *releaseAPI){
		"missing": func(t *testing.T, api *releaseAPI) {
			files := archives(t, "v2.0.0")
			files[release.DirectUpdateAsset] = good
			assets := releasetest.Release(t, signer, testNamespace, testSignatureAsset, files)
			delete(assets, release.DirectUpdateAsset)
			api.publish("v2.0.0", assets)
		},
		"duplicate asset": func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", good, true)
			r := &api.releases[0]
			for _, a := range r.Assets {
				if a.Name == release.DirectUpdateAsset {
					r.Assets = append(r.Assets, a)
					break
				}
			}
		},
		"duplicate listing": func(t *testing.T, api *releaseAPI) {
			files := archives(t, "v2.0.0")
			files[release.DirectUpdateAsset] = good
			assets := releasetest.Release(t, signer, testNamespace, testSignatureAsset, files)
			checksums := slices.Clone(assets["checksums.txt"])
			for _, line := range strings.Split(string(checksums), "\n") {
				if strings.HasSuffix(line, release.DirectUpdateAsset) {
					checksums = append(checksums, line+"\n"...)
				}
			}
			assets["checksums.txt"] = checksums
			assets[testSignatureAsset] = releasetest.Sign(t, signer, testNamespace, "sha512", checksums)
			api.publish("v2.0.0", assets)
		},
		"wrong checksum": func(t *testing.T, api *releaseAPI) {
			files := archives(t, "v2.0.0")
			files[release.DirectUpdateAsset] = good
			assets := releasetest.Release(t, signer, testNamespace, testSignatureAsset, files)
			assets[release.DirectUpdateAsset] = directFile(t, "v1.9.0")
			api.publish("v2.0.0", assets)
		},
		"unknown format": func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", []byte(`{"format":2,"oldestDirect":"v1.5.0"}`+"\n"), true)
		},
		"unknown field": func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", []byte(`{"format":1,"oldestDirect":"v1.5.0","extra":1}`), true)
		},
		"trailing data": func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", append(good[:len(good):len(good)], `{}`...), true)
		},
		"invalid version": func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", []byte(`{"format":1,"oldestDirect":"1.5.0"}`), true)
		},
		"prerelease boundary": func(t *testing.T, api *releaseAPI) {
			publishDirect(t, api, signer, "v2.0.0", []byte(`{"format":1,"oldestDirect":"v1.5.0-rc.1"}`), true)
		},
	}
	for name, publish := range cases {
		t.Run(name, func(t *testing.T) {
			api := newReleaseAPI(t)
			publish(t, api)
			c, rec := directClient(t, api, signer, "v1.0.0")
			if err := prepareTag(t, c, "v2.0.0"); !isIneligible(err) {
				t.Fatalf("prepare: %v", err)
			}
			if rec.fetched(api, "v2.0.0", tarName("v2.0.0")) {
				t.Error("archive was downloaded")
			}
		})
	}
}

func TestDirectUpdateOversizeFileFailsBeforeArchive(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishDirect(t, api, signer, "v2.0.0", []byte(strings.Repeat(" ", maxDirectUpdateBytes+1)), true)
	c, rec := directClient(t, api, signer, "v1.0.0")
	if err := prepareTag(t, c, "v2.0.0"); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("prepare: %v", err)
	}
	if rec.fetched(api, "v2.0.0", tarName("v2.0.0")) {
		t.Error("archive was downloaded")
	}
}

func TestDirectUpdateUnlistedFileIsIgnored(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishDirect(t, api, signer, "v2.0.0", directFile(t, "v1.5.0"), false)
	c, rec := directClient(t, api, signer, "v1.0.0")
	if err := prepareTag(t, c, "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	if rec.fetched(api, "v2.0.0", release.DirectUpdateAsset) {
		t.Error("unlisted file was downloaded")
	}
}

func TestDirectUpdateDoesNotApplyToRollback(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	publishDirect(t, api, signer, "v1.4.0", directFile(t, "v1.3.0"), true)
	c, rec := directClient(t, api, signer, "v1.0.0")
	c.CurrentVersion = "v2.0.0"
	if err := prepareTag(t, c, "v1.4.0"); err != nil {
		t.Fatal(err)
	}
	if rec.fetched(api, "v1.4.0", release.DirectUpdateAsset) {
		t.Error("rollback read the direct update file")
	}
}

func TestDirectUpdateRunsAfterSignatureCheck(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	files := archives(t, "v2.0.0")
	files[release.DirectUpdateAsset] = directFile(t, "v1.5.0")
	assets := releasetest.Release(t, releasetest.NewSigner(t), testNamespace, testSignatureAsset, files)
	api.publish("v2.0.0", assets)
	c, rec := directClient(t, api, signer, "v1.0.0")
	err := prepareTag(t, c, "v2.0.0")
	var direct *DirectUpdateError
	if err == nil || errors.As(err, &direct) || rec.fetched(api, "v2.0.0", release.DirectUpdateAsset) {
		t.Fatalf("prepare with foreign signature: %v", err)
	}
}

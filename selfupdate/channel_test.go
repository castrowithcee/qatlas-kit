package selfupdate

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

func TestChannelChoosesTheNewestRelease(t *testing.T) {
	cases := []struct {
		name      string
		channel   Channel
		current   string
		tags      []string
		latest    string
		available bool
		pre       bool
	}{
		{"stable only by default", ChannelStable, "v1.0.0", []string{"v1.1.0", "v1.2.0-rc.1"}, "v1.1.0", true, false},
		{"newest of both", ChannelPrerelease, "v1.0.0", []string{"v1.1.0", "v1.2.0-rc.1"}, "v1.2.0-rc.1", true, true},
		{"stable newer than its prerelease", ChannelPrerelease, "v1.0.0", []string{"v1.2.0-rc.3", "v1.2.0"}, "v1.2.0", true, false},
		{"prerelease of the next minor", ChannelPrerelease, "v1.0.0", []string{"v1.2.0", "v1.3.0-rc.1"}, "v1.3.0-rc.1", true, true},
		{"only prereleases", ChannelPrerelease, "v1.0.0", []string{"v1.1.0-rc.1", "v1.1.0-rc.2"}, "v1.1.0-rc.2", true, true},
		{"only prereleases in the stable channel", ChannelStable, "v1.0.0", []string{"v1.1.0-rc.1"}, "v1.0.0", false, false},
		{"nothing newer", ChannelPrerelease, "v1.2.0", []string{"v1.2.0", "v1.2.0-rc.1"}, "v1.2.0", false, false},
		{"installed prerelease, stable channel", ChannelStable, "v1.3.0-rc.1", []string{"v1.2.0", "v1.3.0-rc.1"}, "v1.2.0", false, false},
		{"installed prerelease, its stable release", ChannelStable, "v1.3.0-rc.1", []string{"v1.2.0", "v1.3.0"}, "v1.3.0", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var releases []githubRelease
			for _, tag := range tc.tags {
				releases = append(releases, testRelease("", tag, true))
			}
			c, _ := testClient(t, releases)
			c.Channel, c.CurrentVersion = tc.channel, tc.current
			result, err := c.Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if result.Latest != tc.latest || result.UpdateAvailable != tc.available || result.Prerelease != tc.pre {
				t.Fatalf("check: %+v, want latest %s, update %v, prerelease %v", result, tc.latest, tc.available, tc.pre)
			}
		})
	}
}

func TestChannelKeepsDraftsAndMinimumOut(t *testing.T) {
	draft := testRelease("", "v1.3.0-rc.1", true)
	draft.Draft = true
	releases := []githubRelease{draft, testRelease("", "v1.2.0-rc.1", false), testRelease("", "v0.9.0-rc.1", true),
		testRelease("", "v1.1.0-rc.1", true)}
	// A release flagged otherwise than its tag says is no prerelease of either channel.
	mismatch := testRelease("", "v1.4.0-rc.1", true)
	mismatch.Prerelease = false
	releases = append(releases, mismatch)
	c, _ := testClient(t, releases)
	c.Channel = ChannelPrerelease
	result, err := c.Check(context.Background())
	if err != nil || result.Latest != "v1.1.0-rc.1" {
		t.Fatalf("check: %+v, %v, want v1.1.0-rc.1", result, err)
	}
}

func TestUnknownChannelIsRefused(t *testing.T) {
	c, requests := testClient(t, nil)
	c.Channel = Channel(7)
	if _, err := c.Check(context.Background()); err == nil || *requests != 0 {
		t.Fatalf("unknown channel: %v, requests: %d", err, *requests)
	}
}

func TestUpdateInstallsThePrereleaseOfItsChannel(t *testing.T) {
	signer := releasetest.NewSigner(t)
	api := newReleaseAPI(t)
	for _, tag := range []string{"v1.1.0", "v1.2.0-rc.1"} {
		archive := releasetest.Archive(t, tarName(tag), releasetest.File{Name: "bin/" + programFile("sample"), Body: []byte("program " + tag)})
		api.publish(tag, releasetest.Release(t, signer, testNamespace, testSignatureAsset, map[string][]byte{tarName(tag): archive}))
	}
	_, executable := installation(t)
	c := api.client(signer, executable)
	c.Channel = ChannelPrerelease
	result, err := c.Update(context.Background())
	if err != nil || !result.Updated || result.Latest != "v1.2.0-rc.1" || !result.Prerelease {
		t.Fatalf("update: %+v, %v", result, err)
	}
	assertFile(t, executable, "program v1.2.0-rc.1")
}

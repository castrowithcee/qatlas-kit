package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	releaseverify "github.com/castrowithcee/qatlas-kit/release"
)

// maxDirectUpdateBytes bounds the direct update file, which holds one short JSON object.
const maxDirectUpdateBytes = 4 << 10

// DirectUpdateError reports a release that cannot be installed directly from the running version because
// the running version is older than the oldest version from which the release updates directly. The
// application words the next step and may offer OldestDirect through Target.
type DirectUpdateError struct {
	// Version is the release that was refused.
	Version string
	// OldestDirect is the oldest version from which Version updates directly.
	OldestDirect string
}

func (e *DirectUpdateError) Error() string {
	return "release " + e.Version + " updates directly only from " + e.OldestDirect + " or newer"
}

// checkDirectUpdate refuses an update from a version below the boundary that the signed checksums list
// for the release. A file that checksums.txt does not list is not part of the release and is ignored.
// It runs before the archive is downloaded, on verified checksums only.
func (c *Client) checkDirectUpdate(ctx context.Context, p policy, target Target, version semver, checksums []byte) error {
	if !listsFile(checksums, releaseverify.DirectUpdateAsset) || version.compare(p.current) < 0 {
		return nil
	}
	ineligible := &TargetError{target.Version, TargetIneligible}
	var rawURL string
	count := 0
	for _, a := range target.rel.Assets {
		if a.Name == releaseverify.DirectUpdateAsset {
			rawURL = a.APIURL
			count++
		}
	}
	if count != 1 || !validAssetURL(p.base, rawURL) {
		return ineligible
	}
	want, err := releaseverify.ChecksumFor(checksums, releaseverify.DirectUpdateAsset)
	if err != nil {
		return ineligible
	}
	data, err := c.download(ctx, p, rawURL, maxDirectUpdateBytes, nil)
	if err != nil {
		return fmt.Errorf("download %s: %w", releaseverify.DirectUpdateAsset, err)
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return ineligible
	}
	oldest, err := releaseverify.ParseDirectUpdate(data)
	if err != nil {
		return ineligible
	}
	boundary, err := parseSemver(oldest)
	if err != nil {
		return ineligible
	}
	if p.current.compare(boundary) < 0 {
		return &DirectUpdateError{target.Version, oldest}
	}
	return nil
}

// listsFile reports whether any line of checksums.txt names file, however often and however malformed.
func listsFile(checksums []byte, file string) bool {
	for _, line := range bytes.Split(checksums, []byte("\n")) {
		fields := strings.Fields(string(line))
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file {
			return true
		}
	}
	return false
}

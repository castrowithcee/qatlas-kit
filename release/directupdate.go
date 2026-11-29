package release

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

// DirectUpdateAsset is the fixed name of the release file that names the oldest version from which a
// release updates directly. It is a permanent contract: installations read it across many releases.
const DirectUpdateAsset = "direct-update.json"

const directUpdateFormat = 1

// The digit limit keeps every number far below overflow in any reader.
var directVersionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

type directUpdate struct {
	Format       int    `json:"format"`
	OldestDirect string `json:"oldestDirect"`
}

// ValidDirectVersion reports whether v is a stable SemVer tag such as v1.2.3, the only form a direct
// update boundary may take.
func ValidDirectVersion(v string) bool { return directVersionPattern.MatchString(v) }

// MarshalDirectUpdate returns the content of DirectUpdateAsset for the oldest direct version.
func MarshalDirectUpdate(oldestDirect string) ([]byte, error) {
	if !ValidDirectVersion(oldestDirect) {
		return nil, fmt.Errorf("oldest direct version %q must be a stable SemVer tag such as v1.2.3", oldestDirect)
	}
	data, err := json.Marshal(directUpdate{directUpdateFormat, oldestDirect})
	return append(data, '\n'), err
}

// ParseDirectUpdate returns the oldest direct version held by the content of DirectUpdateAsset. Unknown
// fields, trailing data, an unknown format number and an invalid version are errors. Verify the file
// against the signed checksums first.
func ParseDirectUpdate(data []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var d directUpdate
	if err := decoder.Decode(&d); err != nil {
		return "", fmt.Errorf("decode %s: %w", DirectUpdateAsset, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("decode %s: trailing data", DirectUpdateAsset)
	}
	if d.Format != directUpdateFormat {
		return "", fmt.Errorf("%s has unknown format %d", DirectUpdateAsset, d.Format)
	}
	if !ValidDirectVersion(d.OldestDirect) {
		return "", fmt.Errorf("%s holds invalid version %q", DirectUpdateAsset, d.OldestDirect)
	}
	return d.OldestDirect, nil
}

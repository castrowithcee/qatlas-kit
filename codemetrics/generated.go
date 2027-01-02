package codemetrics

import (
	"path"
	"regexp"
	"strings"
)

// generatedLines is how far into a file the mark of generated code is looked for.
const generatedLines = 5

var generatedMark = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// generatedName reports whether the file name alone tells that a tool wrote the file.
func generatedName(rel string) bool {
	switch base := strings.ToLower(path.Base(rel)); base {
	case "go.sum", "yarn.lock", "pnpm-lock.yaml":
		return true
	default:
		return strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css")
	}
}

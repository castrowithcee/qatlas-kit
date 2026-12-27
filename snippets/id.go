package snippets

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/internal/winname"
)

const (
	fileEnding = ".yaml"
	// maxDepth is how many folders an ID may lead through.
	maxDepth = 8
	// maxPart is the longest part of an ID in bytes. It leaves room for the ending and for the names of the lock, the
	// backups and the temporary files beside a file, as names of 255 bytes are the limit of most file systems.
	maxPart = 160
	// maxNewID is the longest ID made from a name in bytes, without its number.
	maxNewID = 60
)

// idProblem returns why id cannot name a snippet on every system, or an empty text. An ID is the path of a file
// below the folder of the snippets, with / between its parts and without the ending.
func idProblem(id string) string {
	parts := strings.Split(id, "/")
	if len(parts) > maxDepth+1 {
		return fmt.Sprintf("it lies more than %d folders deep", maxDepth)
	}
	for _, part := range parts {
		switch why := winname.Problem(part); {
		case part == "":
			return "a part of it is empty"
		case part[0] == '.':
			return "it begins with a dot"
		case why != "":
			return why
		case hasControl(part):
			return "it holds control characters"
		case len(part) > maxPart:
			return "it is too long"
		}
	}
	return ""
}

// foldID returns the same text for two IDs that differ only in the case of their letters, as they name one file on
// Windows and macOS.
func foldID(id string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, id)
}

var spelledOut = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// newID makes the ID of a new snippet from its name: small letters a to z and digits, with - for everything between
// them. Other letters would depend on how a system spells them in file names. A name without any of them is
// "snippet". Where taken reports that a file has the ID, or no system allows it, a number follows, from 2.
func newID(name string, taken func(id string) bool) string {
	words := strings.FieldsFunc(spelledOut.Replace(strings.ToLower(name)), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	base := strings.Join(words, "-")
	if len(base) > maxNewID {
		base = strings.TrimRight(base[:maxNewID], "-")
	}
	if base == "" {
		base = "snippet"
	}
	id := base
	for n := 2; idProblem(id) != "" || taken(id); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

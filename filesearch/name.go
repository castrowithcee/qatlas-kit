package filesearch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrExpression reports an invalid regular expression.
var ErrExpression = errors.New("filesearch: invalid regular expression")

// NamePattern matches the name of an entry, which is the last element of its path, regardless of case. The zero value
// matches every name.
type NamePattern struct {
	text string
	// parts are what stands between the stars of a wildcard pattern, in small letters. re is set instead for a
	// regular expression.
	parts []string
	re    *regexp.Regexp
}

// Wildcard returns the pattern in which * stands for any characters, none included, and everything else for itself.
// With a * the pattern has to match the whole name; without one the name only has to contain the text. An empty text
// and one of only stars match every name.
func Wildcard(text string) NamePattern {
	return NamePattern{text: text, parts: strings.Split(fold(text), "*")}
}

// Expression returns the pattern of a regular expression of Go, which matches anywhere in the name unless it is
// anchored with ^ or $. The error wraps ErrExpression.
func Expression(expr string) (NamePattern, error) {
	if _, err := regexp.Compile(expr); err != nil {
		return NamePattern{}, fmt.Errorf("%w: %w", ErrExpression, err)
	}
	re, err := regexp.Compile("(?i)" + expr)
	if err != nil { // the flag can take an expression at the size limit over it
		return NamePattern{}, fmt.Errorf("%w: %w", ErrExpression, err)
	}
	return NamePattern{text: expr, re: re}, nil
}

// FindName returns the entries whose name matches p, files and folders, the shorter path first. Like Find it returns
// false when ctx ends first.
func (f *Finder) FindName(ctx context.Context, p NamePattern) (Hits, bool) {
	mask := uint64(0)
	for _, part := range p.parts {
		mask |= maskOf(part)
	}
	return f.find(ctx, search{text: p.text, name: true, expression: p.re != nil}, matcher{mask: mask, score: p.score})
}

// score is 1 for a match and 0 otherwise.
func (p NamePattern) score(path, folded string) int {
	if p.re != nil {
		if p.re.MatchString(path[strings.LastIndexByte(path, '/')+1:]) {
			return 1
		}
		return 0
	}
	if p.matches(folded[strings.LastIndexByte(folded, '/')+1:]) {
		return 1
	}
	return 0
}

func (p NamePattern) matches(name string) bool {
	switch len(p.parts) {
	case 0:
		return true
	case 1:
		return strings.Contains(name, p.parts[0])
	}
	name, ok := strings.CutPrefix(name, p.parts[0])
	if !ok {
		return false
	}
	name, ok = strings.CutSuffix(name, p.parts[len(p.parts)-1])
	if !ok {
		return false
	}
	// The earliest place of each part leaves the most room for the ones after it.
	for _, part := range p.parts[1 : len(p.parts)-1] {
		at := strings.Index(name, part)
		if at < 0 {
			return false
		}
		name = name[at+len(part):]
	}
	return true
}

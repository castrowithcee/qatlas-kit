package logline

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// MaxLineBytes is the longest line that gets sections.
const MaxLineBytes = 16384

// Role is what a section of a log line is.
type Role uint8

// The roles. RoleDim is a time or a line of debug output.
const (
	RolePlain Role = iota
	RoleDim
	RoleInfo
	RoleOK
	RoleWarn
	RoleFail
	RoleSource
	RoleAddress
	RoleString
	RoleNumber
)

// Span is a section of a line, from byte Start up to, not including, byte End.
type Span struct {
	Start, End int
	Role       Role
}

var (
	composeRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9_.-]*) +\| ?`)
	stampRe   = regexp.MustCompile(`^\[?(?:\d{4}[-/]\d\d[-/]\d\d(?:[T ]\d\d:\d\d(?::\d\d(?:[.,]\d+)?)?(?:Z|[+-]\d\d:?\d\d)?)?|` +
		`\d\d:\d\d:\d\d(?:[.,]\d+)?|(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) [ 0-3]\d \d\d:\d\d:\d\d)\]?(?: +|\t|$)`)
	levelRe = regexp.MustCompile(`^(?:\[ *([A-Za-z]+) *\]:?|([A-Za-z]+):|([A-Z]+))(?:[ \t]|$)`)
	pairRe  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.-]*)=("(?:[^"\\]|\\.)*"|[^ \t"]*)(?:[ \t]+|$)`)
)

// Spans returns the sections of line, which is one line without its line break. A part without a section is
// plain text.
func Spans(line string) []Span {
	if len(line) > MaxLineBytes {
		return nil
	}
	var out []Span
	at := 0
	if m := composeRe.FindStringSubmatchIndex(line); m != nil {
		out, at = append(out, Span{m[2], m[3], RoleSource}), m[1]
	}
	for range 2 {
		m := stampRe.FindString(line[at:])
		if m == "" {
			break
		}
		out = append(out, Span{at, at + len(strings.TrimRight(m, " \t")), RoleDim})
		at += len(m)
	}
	end := len(strings.TrimRight(line, " \t"))
	if at >= end {
		return out
	}
	if fields, ok := jsonFields(line[at:end], at); ok {
		return structured(out, line, at, end, fields)
	} else if line[at] == '{' && line[end-1] == '}' {
		return out // an object without a known level says nothing about its members
	}
	if fields, ok := pairFields(line[at:end], at); ok {
		return structured(out, line, at, end, fields)
	}
	if m := levelRe.FindStringSubmatchIndex(line[at:end]); m != nil {
		for g := 2; g < len(m); g += 2 {
			if m[g] < 0 {
				continue
			}
			role, ok := level(line[at+m[g] : at+m[g+1]])
			if !ok {
				break
			}
			word := len(strings.TrimRight(line[at:at+m[1]], " \t"))
			if role == RoleFail || role == RoleDim {
				return append(out, Span{at, end, role})
			}
			out = append(out, Span{at, at + word, role})
			at += word
		}
	}
	return paint(out, line, at, end)
}

// level is the role of a level word; false for any other word.
func level(word string) (Role, bool) {
	switch strings.ToLower(word) {
	case "trace", "debug":
		return RoleDim, true
	case "info", "notice":
		return RoleInfo, true
	case "ok", "success", "done":
		return RoleOK, true
	case "warn", "warning":
		return RoleWarn, true
	case "error", "err", "fatal", "critical", "crit", "panic", "fail", "failed", "alert", "emerg":
		return RoleFail, true
	}
	return RolePlain, false
}

// field is one member of a structured line; start and end are those of the value in the line.
type field struct {
	key        string
	start, end int
}

func jsonFields(text string, base int) ([]field, bool) {
	if len(text) < 2 || text[0] != '{' || text[len(text)-1] != '}' || !json.Valid([]byte(text)) {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(text))
	if _, err := dec.Token(); err != nil {
		return nil, false
	}
	var out []field
	for dec.More() {
		key, err := dec.Token()
		var raw json.RawMessage
		if err != nil || dec.Decode(&raw) != nil {
			return nil, false
		}
		end := base + int(dec.InputOffset())
		name, _ := key.(string)
		out = append(out, field{name, end - len(raw), end})
	}
	return out, hasLevel(text, base, out)
}

func pairFields(text string, base int) ([]field, bool) {
	var out []field
	for at := 0; at < len(text); {
		m := pairRe.FindStringSubmatchIndex(text[at:])
		if m == nil {
			return nil, false
		}
		out = append(out, field{text[at+m[2] : at+m[3]], base + at + m[4], base + at + m[5]})
		at += m[1]
	}
	return out, hasLevel(text, base, out)
}

func isLevelKey(key string) bool { return key == "level" || key == "lvl" || key == "severity" }

func hasLevel(text string, base int, fields []field) bool {
	return slices.ContainsFunc(fields, func(f field) bool {
		_, ok := level(strings.Trim(text[f.start-base:f.end-base], `"`))
		return ok && isLevelKey(f.key)
	})
}

// structured adds the sections of a line of named members, which hasLevel accepted.
func structured(out []Span, line string, from, end int, fields []field) []Span {
	whole := RolePlain
	for _, f := range fields {
		if role, ok := level(strings.Trim(line[f.start:f.end], `"`)); ok && isLevelKey(f.key) &&
			(role == RoleFail || role == RoleDim) {
			whole = role
		}
	}
	at := from
	for _, f := range fields {
		var role Role
		switch f.key {
		case "time", "ts", "timestamp", "t", "@timestamp":
			role = RoleDim
		case "source", "component", "service", "logger", "module", "app":
			role = RoleSource
		}
		if f.start >= f.end {
			continue
		}
		switch {
		case whole != RolePlain:
			// The whole line takes the role, around the times and sources.
			if role != RolePlain {
				if at < f.start {
					out = append(out, Span{at, f.start, whole})
				}
				out, at = append(out, Span{f.start, f.end, role}), f.end
			}
		case role != RolePlain:
			out = append(out, Span{f.start, f.end, role})
		case isLevelKey(f.key):
			if r, ok := level(strings.Trim(line[f.start:f.end], `"`)); ok {
				out = append(out, Span{f.start, f.end, r})
			}
		case line[f.start] == '"' && (f.key == "msg" || f.key == "message"):
			out = paint(out, line, f.start+1, f.end-1)
		case line[f.start] != '{' && line[f.start] != '[':
			out = paint(out, line, f.start, f.end)
		}
	}
	if whole != RolePlain && at < end {
		out = append(out, Span{at, end, whole})
	}
	return out
}

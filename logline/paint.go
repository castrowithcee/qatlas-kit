package logline

import (
	"net/netip"
	"strings"
)

// paint adds the addresses, quoted texts and numbers of line[from:to]. It reads by hand, so the time stays
// linear also where a quote is never closed.
func paint(out []Span, line string, from, to int) []Span {
	s := line[:to]
	open := false // a quote without an end; no later one is looked for
	for i := from; i < to; {
		c := s[i]
		if c == '"' && !open {
			if end := quoteEnd(s, i+1); end > 0 {
				out, i = append(out, Span{i, end, RoleString}), end
				continue
			}
			open = true
		}
		if i > from && inWord(s[i-1]) {
			i++
			continue
		}
		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "http://") || strings.HasPrefix(rest, "https://"),
			(strings.HasPrefix(rest, "~/") || c == '/' && len(rest) > 1 && isAlnum(rest[1])) &&
				(i == from || strings.IndexByte(" \t=(:", s[i-1]) >= 0):
			end := i
			for end < to && strings.IndexByte(" \t\"<>", s[end]) < 0 {
				end++
			}
			next := end
			for strings.IndexByte(".,;:)]}'", s[end-1]) >= 0 {
				end--
			}
			out, i = append(out, Span{i, end, RoleAddress}), next
		case isDigit(c) || c == 'v' && len(rest) > 1 && isDigit(rest[1]):
			end, role := number(s, i)
			if role != RolePlain {
				out = append(out, Span{i, end, role})
			}
			i = max(end, i+1)
		default:
			i++
		}
	}
	return out
}

// quoteEnd is the index after the quote that closes a string from i on, or 0.
func quoteEnd(s string, i int) int {
	for ; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return 0
}

// number reads the number or IPv4 address at i and returns where it ends, with RolePlain where it is part of
// a longer word.
func number(s string, i int) (int, Role) {
	end := i + 1
	for end < len(s) && (isDigit(s[end]) || s[end] == '.' || s[end] == ':') {
		end++
	}
	for s[end-1] == '.' || s[end-1] == ':' {
		end--
	}
	word := s[i:end]
	if _, err := netip.ParseAddrPort(word); err == nil && strings.Count(word, ".") == 3 {
		return end, RoleAddress
	}
	if a, err := netip.ParseAddr(word); err == nil && a.Is4() {
		return end, RoleAddress
	}
	ends := func(at int) bool {
		return at >= len(s) || !inWord(s[at]) || s[at] == '.' && (at+1 >= len(s) || !inWord(s[at+1]))
	}
	for _, unit := range []string{"ms", "µs", "us", "ns", "min", "s", "m", "h", "d", "%", "KiB", "MiB", "GiB", "TiB", "kB",
		"KB", "MB", "GB", "TB", "B", " KiB", " MiB", " GiB", " TiB", " kB", " KB", " MB", " GB", " TB", " %"} {
		if strings.HasPrefix(s[end:], unit) && ends(end+len(unit)) {
			return end + len(unit), RoleNumber
		}
	}
	if ends(end) {
		return end, RoleNumber
	}
	return end, RolePlain
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlnum(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// inWord reports whether c continues a word, a name or a path; every byte of a character outside ASCII does.
func inWord(c byte) bool {
	return isAlnum(c) || c >= 0x80 || c == '_' || c == '-' || c == '.' || c == '/'
}

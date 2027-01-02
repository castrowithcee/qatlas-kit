package codemetrics

import (
	"slices"
	"strings"
)

// srcLine is one line of a source file and the same line with strings and comments blanked out.
type srcLine struct {
	text, code string
	// stmt is true when a statement can start on the line: it begins outside of strings, comments and brackets.
	stmt bool
}

// maskLines splits the source into lines and blanks what the scanner takes for a string or a comment, so that
// keywords inside them are not seen. LF and CRLF are the same.
func maskLines(syn *syntax, src []byte) []srcLine {
	sc := &scanner{syn: syn}
	var out []srcLine
	depth := 0
	for _, text := range strings.Split(string(src), "\n") {
		text = strings.TrimSuffix(text, "\r")
		open := sc.mode == inCode && depth == 0
		sc.mask = []byte(strings.Repeat(" ", len(text)))
		sc.line(text)
		code := string(sc.mask)
		depth = max(0, depth+strings.Count(code, "(")+strings.Count(code, "[")+strings.Count(code, "{")-
			strings.Count(code, ")")-strings.Count(code, "]")-strings.Count(code, "}"))
		out = append(out, srcLine{text: text, code: code, stmt: open && strings.TrimSpace(code) != ""})
	}
	return out
}

type word struct {
	s  string
	at int
}

func isIdent(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// words lists the identifiers of a masked line, leaving out member names, symbols and labels (".end", ":end",
// "end:"), which are no keywords.
func words(code string) []word {
	var out []word
	for i := 0; i < len(code); {
		if !isIdent(code[i]) {
			i++
			continue
		}
		j := i
		for j < len(code) && isIdent(code[j]) {
			j++
		}
		k := j
		if k < len(code) && (code[k] == '?' || code[k] == '!') && !strings.HasPrefix(code[k+1:], "=") {
			k++
		}
		member := i > 0 && strings.IndexByte(".:@$", code[i-1]) >= 0
		label := k < len(code) && code[k] == ':'
		if !member && !label {
			out = append(out, word{code[i:k], i})
		}
		i = k
	}
	return out
}

// branchSums holds at index n the number of words of branch and occurrences of ops in the first n lines, so that
// many functions on one long line do not each read it again.
func branchSums(lines []srcLine, branch []string, ops ...string) []int {
	sums := make([]int, len(lines)+1)
	for i, l := range lines {
		c := sums[i]
		for _, w := range words(l.code) {
			if slices.Contains(branch, w.s) {
				c++
			}
		}
		for _, op := range ops {
			c += strings.Count(l.code, op)
		}
		sums[i+1] = c
	}
	return sums
}

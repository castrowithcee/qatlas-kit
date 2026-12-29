package snippets

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	psMark         = `\{\{[^\n]*?\}\}`
	psPlain        = "[^\\s\"'`$(){},;|&<>\u2018\u2019\u201a\u201b\u201c\u201d\u201e]"
	psDoubleString = "[\"\u201c\u201d\u201e](?:`(?s:.)|[^`\"\u201c\u201d\u201e])*[\"\u201c\u201d\u201e]"
	psSingleString = "['\u2018\u2019\u201a\u201b][^'\u2018\u2019\u201a\u201b]*['\u2018\u2019\u201a\u201b]"
	psEscapedRune  = "`(?s:.)"
)

var (
	// psLabel is :name at the end of a word. Where a token begins with it, PowerShell takes the next quotes for text.
	psLabel = regexp.MustCompile(`:[\p{L}_][\p{L}\p{N}_]*$`)
	// psParameters are parameters such as -Name:, after which a token begins.
	psParameters = regexp.MustCompile("^(?:[-\u2013\u2014\u2015][\\p{L}_?][^:]*:)+")
	// psInToken is what may stand before :name so that it goes on a token: text that begins one for sure, a
	// variable whose name it goes on, or a path that a variable begins.
	psInToken = regexp.MustCompile(`^(?:[\p{L}\p{N}_/\\~]|[-!#%*+.:=?@[^\x{2013}-\x{2015}]` + psPlain + `|\$[\p{L}\p{N}_]+$|\$(?:\{[^}]*\}|[\p{L}\p{N}_:]+)[/\\])(?:` + psPlain + "|" + psMark + `|\$(?:\{[^}]*\})?)*$`)

	// psParameter is a parameter such as -name that goes on up to here, in which a backtick is text. A quote in it makes
	// the word an ordinary one, and more than one dash begins none.
	psParameter = regexp.MustCompile("(?:^|[^-\u2013\u2014\u2015])([-\u2013\u2014\u2015][\\p{L}_?][^\\s\"'(){};,|&.:[\u2018\u2019\u201a\u201b\u201c\u201d\u201e]*)$")
	// psInWord is what may stand before a dash so that it begins no parameter, with " for each string and escaped
	// character: text that begins a word for sure, or a variable without a member or an index.
	psInWord = regexp.MustCompile(`^(?:[\p{L}\p{N}_/\\~]|[-\x{2013}-\x{2015}]{2}|[!#%*+.?^][\p{L}\p{N}_/\\.*?-]|[-\x{2013}-\x{2015}][\p{N}/\\.*]|\$(?:\{[^}]*\}|[\p{L}\p{N}_]+(?::[\p{L}\p{N}_]+)?|[$?^])(?:[^\s'` + "`" + `(){},;|&<>.:[\p{L}\p{N}_]|$))(?:"|` + psPlain + "|" + psMark + `|\$(?:\{[^}]*\})?)*$`)

	// psWideBlanks is text up to the last blank beyond ASCII, which splits words as a space does. Windows PowerShell also
	// takes U+180E for one.
	psWideBlanks = regexp.MustCompile(`^(?s:.*)[\x{85}\x{a0}\x{1680}\x{180e}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]`)

	psWordRest = regexp.MustCompile("^(?:" + psMark + "|" + psDoubleString + "|" + psSingleString + "|" + psEscapedRune + "|\\$[({]|[^ \t\n;,|&(){}])*")
	psNoCode   = regexp.MustCompile("(" + psDoubleString + ")|" + psMark + "|" + psSingleString + "|" + psEscapedRune)
	psKept     = regexp.MustCompile("(" + psMark + ")|" + psDoubleString + "|" + psSingleString + "|" + psEscapedRune)
	psEscaped  = regexp.MustCompile(psEscapedRune)
	psVariable = regexp.MustCompile(`\$[\p{L}\p{N}_?^$({:]`)
)

// psBare looks at mark, a placeholder without quotes that begins here, and reports whether its value needs double
// quotes in a line: in a word with a variable PowerShell takes {0} in single quotes for that variable. It refuses mark
// where no quotes would keep the value as it is.
func (r *reader) psBare(mark string) (double bool) {
	before, after := r.src[r.token:r.at], r.rest()[len(mark):]
	if !beforeString.MatchString(before) {
		text := psNoCode.ReplaceAllString(before+mark+psWordRest.FindString(after), "$1")
		double = psVariable.MatchString(psEscaped.ReplaceAllString(text, ""))
	}
	want := byte('\'')
	if double {
		want = '"'
	}
	kind, _ := quoteAt(after)
	place := ""
	switch {
	case r.psLabelAt():
		place = "a word such as :name"
	case kind == want, r.closed == r.at && r.closedBy == want:
		// Two quotes of a kind side by side are a quote in the text.
		place = "a word beside another value or quotes"
	}
	if place != "" && r.err == nil {
		r.err = fmt.Errorf("%w: %s stands in %s", ErrPosition, mark, place)
	}
	return double
}

// psInCall returns what stands for mark, a placeholder without quotes that begins here, in a call, with $ for its
// variable, or an empty text for the variable alone. The brace of the variable would end a parameter such as -name.
func (r *reader) psInCall(mark string) string {
	if !r.psParameterAt() {
		return ""
	}
	if kind, _ := quoteAt(r.rest()[len(mark):]); kind == '"' {
		return `""$` // quotes around the variable would make a doubled one of the next
	}
	return `"$"`
}

// endToken begins a new token here if the one so far began at from.
func (r *reader) endToken(from int) {
	if r.token == from {
		r.token = r.at
	}
}

// psLabelAt reports whether a :name ends here that may begin a token.
func (r *reader) psLabelAt() bool {
	before := r.src[r.token:r.at]
	label := psLabel.FindStringIndex(before)
	if label == nil {
		return false
	}
	before = before[:label[0]]
	if r.token > r.word && before != "" && strings.IndexByte(".:[", before[0]) >= 0 {
		return true // a member of the string before it
	}
	tail := psWideBlanks.ReplaceAllString(before, "")
	if strings.HasSuffix(r.src[:r.token], ">&") && strings.IndexAny(tail, "12") == 0 {
		tail = tail[1:] // a redirection such as 2>&1 ends there
	}
	return psTokenEnds(before) || psTokenEnds(tail)
}

// psTokenEnds reports whether a token may end with before, the text of a word, so that the next one begins after it.
func psTokenEnds(before string) bool {
	before = before[strings.LastIndexByte(before, ',')+1:]
	before = psParameters.ReplaceAllString(before, "")
	return strings.HasSuffix(before, "=") || !psInToken.MatchString(before)
}

// psParameterAt reports whether a parameter such as -name that may begin a token goes on up to here.
func (r *reader) psParameterAt() bool {
	text := psKept.ReplaceAllString(r.src[r.token:r.at], `${1}"`)
	text = psWideBlanks.ReplaceAllString(text, "")
	dash := psParameter.FindStringSubmatchIndex(text)
	if dash == nil {
		return false
	}
	before := text[:dash[2]]
	if strings.HasSuffix(r.src[:r.token], ">&") || r.token > r.word && before != "" && strings.IndexByte(".:[", before[0]) >= 0 {
		return true // after a redirection such as 2>&1, or a member of the string before it
	}
	before = before[strings.LastIndexAny(before, ",=")+1:]
	return !psInWord.MatchString(psParameters.ReplaceAllString(before, ""))
}

// close remembers that a string or a placeholder without quotes ends here, and the kind of its quotes in a line.
func (r *reader) close(double bool) {
	r.closed, r.closedBy = r.at, '\''
	if double {
		r.closedBy = '"'
	}
}

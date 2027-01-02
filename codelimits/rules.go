package codelimits

import (
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

// Rule names one limit of a file or a function.
type Rule string

// The rules, with their built-in limits in Rules.
const (
	LinesCode      Rule = "lines-code"
	CharsCode      Rule = "chars-code"
	LinesTest      Rule = "lines-test"
	CharsTest      Rule = "chars-test"
	LinesMarkdown  Rule = "lines-markdown"
	CharsMarkdown  Rule = "chars-markdown"
	LinesOther     Rule = "lines-other"
	CharsOther     Rule = "chars-other"
	CommentRatio   Rule = "comment-ratio"
	CommentBlock   Rule = "comment-block"
	FuncLines      Rule = "func-lines"
	FuncComplexity Rule = "func-complexity"
)

// Limit is the highest value that is still allowed, or Off. A limit that is not set is absent from a map, which
// is not the same as Off.
type Limit int

// Off is the limit of a rule that does not check.
const Off Limit = -1

// maxLimit bounds every limit of a count. No measured file comes near it, so that each can be frozen.
const maxLimit = math.MaxInt32

func (l Limit) String() string {
	if l == Off {
		return "off"
	}
	return strconv.Itoa(int(l))
}

type ruleSpec struct {
	rule      Rule
	def, most Limit
}

var ruleSpecs = []ruleSpec{
	{LinesCode, 500, maxLimit},
	{CharsCode, Off, maxLimit},
	{LinesTest, 1000, maxLimit},
	{CharsTest, Off, maxLimit},
	{LinesMarkdown, 300, maxLimit},
	{CharsMarkdown, 20000, maxLimit},
	{LinesOther, Off, maxLimit},
	{CharsOther, Off, maxLimit},
	{CommentRatio, Off, 100},
	{CommentBlock, Off, maxLimit},
	{FuncLines, 60, maxLimit},
	{FuncComplexity, 15, maxLimit},
}

// Rules lists every rule in the order they are shown.
func Rules() []Rule {
	out := make([]Rule, len(ruleSpecs))
	for i, s := range ruleSpecs {
		out[i] = s.rule
	}
	return out
}

func (r Rule) spec() (ruleSpec, bool) {
	i := slices.IndexFunc(ruleSpecs, func(s ruleSpec) bool { return s.rule == r })
	if i < 0 {
		return ruleSpec{}, false
	}
	return ruleSpecs[i], true
}

// Default is the built-in limit of the rule, Off for an unknown one.
func (r Rule) Default() Limit {
	if s, ok := r.spec(); ok {
		return s.def
	}
	return Off
}

// PerFunction reports whether the rule checks each function and not each file.
func (r Rule) PerFunction() bool { return r == FuncLines || r == FuncComplexity }

// fileRules are the rules that check a file. A test is a test whatever its language, then markdown, then a
// programming language, and anything else is other.
func fileRules(f codemetrics.File) (lines, chars Rule) {
	switch {
	case f.Test:
		return LinesTest, CharsTest
	case f.Language == "markdown":
		return LinesMarkdown, CharsMarkdown
	case codemetrics.Programming(f.Language):
		return LinesCode, CharsCode
	}
	return LinesOther, CharsOther
}

// Switch names a yes or no setting.
type Switch string

// The switches. Display is on where nothing says otherwise, NotifyAgents off.
const (
	Display      Switch = "display"
	NotifyAgents Switch = "notify-agents"
)

var switchDefaults = map[Switch]bool{Display: true, NotifyAgents: false}

// Switches lists every switch.
func Switches() []Switch { return slices.Sorted(maps.Keys(switchDefaults)) }

// DefaultSkip is the folders left out where the file does not set its own list for all projects.
func DefaultSkip() []string { return []string{"third_party/", "vendor/", "node_modules/"} }

package helppages

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// DefaultMaxLines is the number of text lines a page may have unless Coverage.MaxLines says otherwise.
const DefaultMaxLines = 40

// Coverage is the help of an application and what it has to cover.
type Coverage struct {
	// Pages are the pages as Load reads them.
	Pages fs.FS
	// Screens are the IDs of every screen the application can show, see the package documentation. An ID may
	// stand there more than once.
	Screens []string
	// Languages are the languages of the application. Every page must exist in each of them; English always does.
	Languages []i18n.Lang
	// Placeholder reports whether the application knows the placeholder name, as Options.Placeholder. An
	// application without placeholders returns false for every name.
	Placeholder func(name string) bool
	// MaxLines is the number of text lines a page may have in any language, without its front matter and blank
	// lines; 0 takes DefaultMaxLines.
	MaxLines int
	// Missing are the screens without a page that are excused.
	Missing []MissingPage
}

// MissingPage excuses one screen that has no page. Reason must say why.
type MissingPage struct {
	Screen, Reason string
}

// CheckCoverage reports every breach of c at once, each with the path of the page or the ID of the screen, or nil
// when the pages cover the application. Pages that Load refuses are reported alone.
func CheckCoverage(c Coverage) error {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if c.Pages == nil {
		fail("coverage: no pages")
	}
	if len(c.Screens) == 0 {
		fail("coverage: no screens to check")
	}
	if c.Placeholder == nil {
		fail("coverage: Placeholder is missing")
	}
	if c.MaxLines < 0 {
		fail("coverage: MaxLines %d is negative", c.MaxLines)
	}
	for _, l := range c.Languages {
		if known, ok := i18n.Parse(string(l)); !ok || known != l {
			fail("coverage: unknown language %q", l)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	set, err := Load(c.Pages, Options{})
	if err != nil {
		return err
	}
	limit := c.MaxLines
	if limit == 0 {
		limit = DefaultMaxLines
	}
	screens := map[string]bool{}
	for _, id := range c.Screens {
		screens[id] = true
	}

	for _, t := range set.Topics {
		for _, p := range append([]*Page{t.Index}, t.Pages...) {
			for _, id := range p.Screens {
				if !screens[id] {
					fail("%s: unknown screen %q", p.path, id)
				}
			}
			for _, l := range c.Languages {
				if _, ok := p.tr[l]; !ok && l != i18n.English {
					fail("%s: missing, the help shows English instead", p.pathIn(l))
				}
			}
			for _, l := range append([]i18n.Lang{i18n.English}, slices.Sorted(maps.Keys(p.tr))...) {
				text := p.In(l).Text
				for _, name := range Placeholders(text) {
					if !c.Placeholder(name) {
						fail("%s: unknown placeholder {%s}", p.pathIn(l), name)
					}
				}
				if n := textLines(text); n > limit {
					fail("%s: %d text lines, at most %d are allowed", p.pathIn(l), n, limit)
				}
			}
		}
	}

	excused := map[string]bool{}
	for _, m := range c.Missing {
		_, _, covered := set.Screen(m.Screen)
		switch {
		case strings.TrimSpace(m.Reason) == "":
			fail("screen %q: the exception has no reason", m.Screen)
			continue
		case excused[m.Screen]:
			fail("screen %q: the exception is listed twice", m.Screen)
		case !screens[m.Screen]:
			fail("screen %q: the exception names no screen; remove it", m.Screen)
		case covered:
			fail("screen %q: the exception is stale, the screen has a page; remove it", m.Screen)
		}
		excused[m.Screen] = true
	}
	reported := map[string]bool{}
	for _, id := range c.Screens {
		if _, _, ok := set.Screen(id); !ok && !excused[id] && !reported[id] {
			reported[id] = true
			fail("screen %q: no page", id)
		}
	}
	return errors.Join(errs...)
}

// pathIn is the path of the file that holds the page in lang, whether it exists or not.
func (p *Page) pathIn(lang i18n.Lang) string {
	if lang == i18n.English {
		return p.path
	}
	return strings.TrimSuffix(p.path, ".md") + "." + string(lang) + ".md"
}

func textLines(text string) int {
	n := 0
	for line := range strings.Lines(text) {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

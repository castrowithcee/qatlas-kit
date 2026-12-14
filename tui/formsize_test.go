package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

var needSize = regexp.MustCompile(`Need (\d+)x(\d+)`)

// formNeed is the size a form asks for at width by height, with ok false where it draws.
func formNeed(f *Form, width, height int) (w, h int, asks bool) {
	view, _ := f.View(Styles{}, width, height)
	m := needSize.FindStringSubmatch(view)
	if m == nil {
		return 0, 0, false
	}
	w, _ = strconv.Atoi(m[1])
	h, _ = strconv.Atoi(m[2])
	return w, h, true
}

func TestFormSizeHintCountsHintAndHeading(t *testing.T) {
	f := newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.Fields[0].Hint = "lead.form"
		s.Sections = s.Sections[:1]
		s.Fields = s.Fields[:3]
	})
	f.SetFocused(true)
	f.Focus("name")
	_, h, asks := formNeed(f, 40, 3)
	if !asks {
		t.Fatal("a form of three lines asks for more")
	}
	if _, _, asks := formNeed(f, 40, h); asks {
		t.Errorf("the form asks for a larger terminal at the height %d it reported", h)
	}
	if _, _, asks := formNeed(f, 40, h-1); !asks {
		t.Errorf("the form draws one line below the height %d it reported", h)
	}
}

func TestFormSizeHintIsTheSmallestSizeThatDraws(t *testing.T) {
	variants := map[string]func(*FormSpec){
		"plain":    nil,
		"buttons":  withButtons,
		"sections": func(s *FormSpec) { s.Fields[0].Hint = "lead.form" },
		"flat": func(s *FormSpec) {
			s.Sections, s.Fields = nil, []FormField{{ID: "name", Kind: FieldText, Label: "f.name", Hint: "lead.long"}}
		},
	}
	for name, edit := range variants {
		for _, problem := range []bool{false, true} {
			for _, id := range []FieldID{"name", "kind", "water", "token", "notes", "soil"} {
				for _, width := range []int{12, 20, 28, 40, 60, 90} {
					t.Run(fmt.Sprintf("%s/%s/%v/%d", name, id, problem, width), func(t *testing.T) {
						f := newSampleForm(t, i18n.English, edit)
						f.SetFocused(true)
						if !f.Focus(id) {
							t.Skip("no such field")
						}
						if problem {
							f.SetProblems([]FormProblem{{Field: id, Cause: "The value is wrong for this plant.", NextStep: "Pick another one."}})
						}
						needW, needH, asks := formNeed(f, width, 3)
						if !asks {
							return
						}
						if f.neededHeight(max(width, needW), Styles{}) == 0 {
							// The width asked for is that of the focused section; another section's labels may need more.
							t.Skip("no height draws at the width asked for")
						}
						// At the height asked for, the form draws in the width asked for, and one line less asks again.
						if _, _, asks := formNeed(f, max(width, needW), needH); asks {
							t.Errorf("asks at %dx%d, which it reported", max(width, needW), needH)
						}
						if needH > 3 {
							if _, _, asks := formNeed(f, max(width, needW), needH-1); !asks {
								t.Errorf("draws at %dx%d, below the reported %dx%d", max(width, needW), needH-1, needW, needH)
							}
						}
					})
				}
			}
		}
	}
}

func TestFormSizeHintKeepsTheScrollOfTheText(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.Focus("name")
	typeForm(f, " with a rather long text that scrolls")
	f.View(Styles{}, 60, 20)
	before := f.fields[0].line.offset
	f.neededHeight(12, Styles{})
	if f.fields[0].line.offset != before {
		t.Errorf("the search moved the scroll of the text from %d to %d", before, f.fields[0].line.offset)
	}
}

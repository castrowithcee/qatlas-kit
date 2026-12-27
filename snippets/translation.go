package snippets

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Translation is a snippet or a script in another language. An empty field is not translated.
type Translation struct {
	Name string `yaml:"name,omitempty"`
	// Text stands for the text of a snippet of KindText. A command and a script are never translated.
	Text string `yaml:"text,omitempty"`
	// Variables are the comments by the name of the value, which is the same in every language.
	Variables map[string]TranslatedVariable `yaml:"variables,omitempty"`
}

// TranslatedVariable is what a Translation says about a value.
type TranslatedVariable struct {
	Comment string `yaml:"comment,omitempty"`
}

var (
	languageTag       = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)
	translationSchema = schema{"*": {"name": nil, "text": nil, "variables": {"*": {"comment": nil}}}}
)

// checkTranslations returns why a value in s.Translations is wrong, or an empty text.
func (s Snippet) checkTranslations() string {
	seen := map[string]string{}
	for _, lang := range slices.Sorted(maps.Keys(s.Translations)) {
		if !languageTag.MatchString(lang) {
			return fmt.Sprintf("translations: %q is no language, such as de or de-AT", lang)
		}
		if other, ok := seen[strings.ToLower(lang)]; ok {
			return fmt.Sprintf("translations: %q and %q are the same language", other, lang)
		}
		seen[strings.ToLower(lang)] = lang
		t := s.Translations[lang]
		switch {
		case hasControl(t.Name):
			return fmt.Sprintf("translation %q: name must not contain control characters", lang)
		case hasOtherControl(t.Text):
			return fmt.Sprintf("translation %q: text must not contain control characters other than line breaks and tabs", lang)
		}
		for _, name := range slices.Sorted(maps.Keys(t.Variables)) {
			if !isVariable(name) {
				return fmt.Sprintf("translation %q: variable %q must have only letters, digits, - and _", lang, name)
			}
			if hasOtherControl(t.Variables[name].Comment) {
				return fmt.Sprintf("translation %q: variable %q must not contain control characters other than line breaks and tabs", lang, name)
			}
		}
	}
	return ""
}

// checkText returns why t cannot give the text of s, or nil.
func (s Snippet) checkText(t Translation) error {
	if s.KindOf() != KindText {
		return fmt.Errorf("a %s is not translated", KindCommand)
	}
	want, got := needs(textParts(s.Command)), needs(textParts(t.Text))
	for _, list := range [][]string{want.Names, want.Scripts, got.Names, got.Scripts} {
		slices.Sort(list)
	}
	switch {
	case !slices.Equal(want.Names, got.Names):
		return fmt.Errorf("it asks for the values %q and the snippet for %q", got.Names, want.Names)
	case !slices.Equal(want.Scripts, got.Scripts):
		return fmt.Errorf("it refers to the scripts %q and the snippet to %q", got.Scripts, want.Scripts)
	}
	return nil
}

// TextProblems says by language why the text of a translation is not used, so that In gives the one of s itself. It is
// nil where each can be used.
func (s Snippet) TextProblems() map[string]error {
	var out map[string]error
	for lang, t := range s.Translations {
		if t.Text == "" {
			continue
		}
		if err := s.checkText(t); err != nil {
			if out == nil {
				out = map[string]error{}
			}
			out[lang] = err
		}
	}
	return out
}

// TextProblems says by language that the text of a translation is not used, as a script has none.
func (i ScriptInfo) TextProblems() map[string]error { return i.snippet().TextProblems() }

// In returns s in the language lang, a tag such as de-AT, and without Translations. Each field comes from the first
// translation that has it, for de-AT that of de-AT and then that of de, and else from s. An unknown or empty lang gives
// the fields of s. Do not hand the result to Source.Change, which would write it in place of s and its translations.
func (s Snippet) In(lang string) Snippet {
	found := s.translationsFor(lang)
	s.Translations = nil
	// From the last to the first, so the closest one wins.
	for _, t := range slices.Backward(found) {
		if t.Name != "" {
			s.Name = t.Name
		}
		for name, v := range t.Variables {
			if v.Comment == "" {
				continue
			}
			if s.Variables = maps.Clone(s.Variables); s.Variables == nil {
				s.Variables = map[string]Variable{}
			}
			help := s.Variables[name]
			help.Comment = v.Comment
			s.Variables[name] = help
		}
	}
	if i := slices.IndexFunc(found, func(t Translation) bool { return t.Text != "" }); i >= 0 && s.checkText(found[i]) == nil {
		s.Command = found[i].Text
	}
	return s
}

// In is Snippet.In for the metadata of a script.
func (i ScriptInfo) In(lang string) ScriptInfo {
	sn := i.snippet().In(lang)
	i.Name, i.Variables, i.Translations = sn.Name, sn.Variables, nil
	return i
}

// translationsFor returns the translations for lang, the closest one first.
func (s Snippet) translationsFor(lang string) (out []Translation) {
	for lang != "" {
		for tag, t := range s.Translations {
			if strings.EqualFold(tag, lang) {
				out = append(out, t)
			}
		}
		lang = lang[:max(strings.LastIndexByte(lang, '-'), 0)]
	}
	return out
}

func translationsNode(translations map[string]Translation) *yaml.Node {
	out := mapping()
	for _, lang := range slices.Sorted(maps.Keys(translations)) {
		t, n := translations[lang], mapping()
		n.putText("name", t.Name)
		n.putText("text", t.Text)
		if len(t.Variables) > 0 {
			variables := mapping()
			for _, name := range slices.Sorted(maps.Keys(t.Variables)) {
				v := mapping()
				v.putText("comment", t.Variables[name].Comment)
				variables.put(name, v.Node)
			}
			n.put("variables", variables.Node)
		}
		out.put(lang, n.Node)
	}
	return out.Node
}

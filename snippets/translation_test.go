package snippets

import (
	"reflect"
	"strings"
	"testing"
)

const portSnippet = `# kept
name: Who uses this port
text: lsof -nP -iTCP:{{port}} -sTCP:LISTEN
variables:
  port:
    comment: Shown beside the field
    default: "80"
translations:
  de: # also kept
    name: Wer nutzt diesen Port
    note: unknown
    variables:
      port:
        comment: Steht neben dem Feld
  DE-at:
    name: Wer hat den Port
`

func parsedSnippet(t *testing.T, data string) Snippet {
	t.Helper()
	sn, _, err := parseSnippet("x.yaml", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return sn
}

func TestInChoosesEachField(t *testing.T) {
	sn := parsedSnippet(t, portSnippet)
	for _, tt := range []struct{ lang, name, comment string }{
		{"de", "Wer nutzt diesen Port", "Steht neben dem Feld"},
		{"de-CH", "Wer nutzt diesen Port", "Steht neben dem Feld"},
		{"de-AT", "Wer hat den Port", "Steht neben dem Feld"},
		{"de-AT-1996", "Wer hat den Port", "Steht neben dem Feld"},
		{"en", "Who uses this port", "Shown beside the field"},
		{"d", "Who uses this port", "Shown beside the field"},
		{"-de", "Who uses this port", "Shown beside the field"},
		{"", "Who uses this port", "Shown beside the field"},
	} {
		got := sn.In(tt.lang)
		if got.Name != tt.name || !reflect.DeepEqual(got.Variables["port"], Variable{Comment: tt.comment, Default: "80"}) {
			t.Errorf("%q gives %q with %+v", tt.lang, got.Name, got.Variables)
		}
		if got.Command != sn.Command || got.Translations != nil {
			t.Errorf("%q gives the command %q and the translations %v", tt.lang, got.Command, got.Translations)
		}
	}
	if sn.Variables["port"].Comment != "Shown beside the field" {
		t.Error("In changed the original")
	}
	if got := (Snippet{Name: "x", Command: "{{a}}", Translations: map[string]Translation{
		"de": {Variables: map[string]TranslatedVariable{"a": {Comment: "neu"}, "b": {}}}}}).In("de"); len(got.Variables) != 1 || got.Variables["a"].Comment != "neu" {
		t.Errorf("a comment without one in the original gives %+v", got.Variables)
	}
}

func TestInTranslatesOnlyFittingTexts(t *testing.T) {
	const text = "Hello {{who}}, run {{script:a.sh}} by {{day}}"
	for name, tt := range map[string]struct {
		kind, text string
		problem    string
	}{
		"fits in another order": {KindText, `Bis {{day}}: {{script:a.sh}}, {{who}} und \{{mehr}}`, ""},
		"another value":         {KindText, "Hallo {{wer}}, {{script:a.sh}} bis {{day}}", "values"},
		"one value is missing":  {KindText, "Hallo {{who}}, {{script:a.sh}}", "values"},
		"another script":        {KindText, "Hallo {{who}}, {{script:b.sh}} bis {{day}}", "scripts"},
		"a command":             {"", text + " ", "not translated"},
	} {
		t.Run(name, func(t *testing.T) {
			sn := Snippet{Name: "Handover", Kind: tt.kind, Command: text, Translations: map[string]Translation{
				"de": {Name: "Übergabe", Text: tt.text}, "fr": {Name: "Remise"}}}
			got, problems := sn.In("de"), sn.TextProblems()
			if got.Name != "Übergabe" {
				t.Errorf("the name is %q", got.Name)
			}
			if tt.problem == "" {
				if got.Command != tt.text || problems != nil {
					t.Errorf("the text is %q with %v", got.Command, problems)
				}
				return
			}
			if got.Command != text || len(problems) != 1 || problems["de"] == nil || !strings.Contains(problems["de"].Error(), tt.problem) {
				t.Errorf("the text is %q with %v", got.Command, problems)
			}
		})
	}
	// The closest text decides, also where one farther away would fit.
	sn := Snippet{Kind: KindText, Command: "{{a}}", Translations: map[string]Translation{"de": {Text: "de {{a}}"}, "de-AT": {Text: "at"}}}
	if got := sn.In("de-AT").Command; got != "{{a}}" {
		t.Errorf("a text that does not fit gives %q", got)
	}
}

func TestWrongTranslations(t *testing.T) {
	for data, want := range map[string]string{
		"translations: x\n":                                            "",
		"translations:\n  de: x\n":                                     "",
		"translations:\n  de_AT:\n    name: x\n":                       "is no language",
		"translations:\n  de: {}\n  DE: {}\n":                          "the same language",
		"translations:\n  de:\n    name: \"a\\nb\"\n":                  "name must not",
		"translations:\n  de:\n    text: \"a\\eb\"\n":                  "text must not",
		"translations:\n  de:\n    variables:\n      a b: {}\n":        "letters, digits",
		"translations:\n  de:\n    variables: {a: {comment: \"\\e\"}}": "must not contain",
	} {
		_, _, err := parseSnippet("x.yaml", []byte("name: a\ntext: b\n"+data))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q gives %v", data, err)
		}
		if _, _, err := parseMeta("x.yaml", []byte(data)); err == nil {
			t.Errorf("%q is taken as metadata", data)
		}
	}
	if err := (Snippet{Name: "a", Command: "b", Translations: map[string]Translation{"de": {}}}).validate(); err == nil {
		t.Error("a File takes a translation it cannot hold")
	}
}

func TestChangeKeepsTranslations(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/port.yaml": portSnippet})
	old := stored(t, s, "port")
	next := old.Snippet
	next.Name = "Port in use"
	if _, err := s.Change("port", old.Revision, next); err != nil {
		t.Fatal(err)
	}
	if got, want := content(t, s, "port"), strings.Replace(portSnippet, "Who uses this port", "Port in use", 1); got != want {
		t.Errorf("the file is\n%s\nnot\n%s", got, want)
	}
	now := stored(t, s, "port")
	if got := now.In("de").Name; got != "Wer nutzt diesen Port" {
		t.Errorf("the German name is %q", got)
	}

	// An own version begins in the language shown and has no translations.
	mine := newSource(t, nil)
	out, err := mine.AddVersion(s, "port", now.Revision, now.In("de"))
	if err != nil {
		t.Fatal(err)
	}
	if got := content(t, mine, out.ID); !strings.Contains(got, "name: Wer nutzt diesen Port") || strings.Contains(got, "translations") {
		t.Errorf("the own version is\n%s", got)
	}

	// A new file holds them as well.
	added, err := mine.Add(now.Snippet)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored(t, mine, added.ID).Translations, now.Translations) {
		t.Errorf("the new file is\n%s", content(t, mine, added.ID))
	}
}

func TestScriptTranslations(t *testing.T) {
	const meta = "name: Save it\nargs: \"{{days}}\"\ntranslations:\n  de:\n    name: Sichern\n    text: x\n    variables:\n      days:\n        comment: Tage\n"
	s := newSource(t, map[string]string{"scripts/db.sh": "#!/bin/sh\n", "scripts/db.sh.yaml": meta})
	c, _, _ := load(t, s)
	sc := c.Scripts[0]
	got := sc.In("de-AT")
	if got.Name != "Sichern" || got.Variables["days"].Comment != "Tage" || got.Args != "{{days}}" || got.Translations != nil {
		t.Errorf("the script is %+v", got)
	}
	if sc.TextProblems()["de"] == nil {
		t.Error("nothing says that a script has no text")
	}
	info := sc.ScriptInfo
	info.Confirm = true
	if _, err := s.ChangeScript(sc.Path, sc.Revision, info); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, s)["scripts/db.sh.yaml"]; got != meta+"confirm: true\n" {
		t.Errorf("the metadata are\n%s", got)
	}
}

func TestRenamedScriptStaysInTranslations(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/a.sh": "x", "snippets/a.yaml": `name: a
kind: text
text: run {{script:a.sh}}
translations:
  de:
    text: starte {{script:a.sh}}, nicht \{{script:a.sh}}
`})
	c, _, _ := load(t, s)
	if _, err := s.RenameScript("a.sh", c.Scripts[0].Revision, "b/c.sh"); err != nil {
		t.Fatal(err)
	}
	sn := stored(t, s, "a")
	if got := sn.In("de").Command; got != `starte {{script:b/c.sh}}, nicht \{{script:a.sh}}` || sn.TextProblems() != nil {
		t.Errorf("the text is %q with %v", got, sn.TextProblems())
	}
}

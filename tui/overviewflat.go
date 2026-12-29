package tui

import (
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

// needle is the text searched for, without the spaces around it and in lower case.
func (o *ActionOverview) needle() string { return strings.ToLower(strings.TrimSpace(o.query.String())) }

// shown are the rows the filter lets through, the best matches first.
func (o *ActionOverview) shown() []keyRow {
	q := o.needle()
	if q == "" {
		return o.initial()
	}
	type found struct {
		row  keyRow
		rank int
	}
	var hits []found
	for _, r := range o.rows() {
		if rank := searchRank(r, q); rank > 0 {
			hits = append(hits, found{r, rank})
		}
	}
	// A command ranks by name and alias as the command line ranks it, an exact one before every action, and else
	// by its description.
	ranks := map[int]int{}
	if len(o.spec.Commands) > 0 {
		for group, indexes := range rankCommands(o.spec.Commands, o.query.String()) {
			for _, i := range indexes {
				ranks[i] = []int{0, 1, 1, 2}[group]
			}
		}
	}
	for i := range o.spec.Commands {
		r := o.commandRow(i)
		rank, ok := ranks[i]
		if !ok && strings.Contains(strings.ToLower(r.text), q) {
			rank, ok = 3, true
		}
		if ok {
			hits = append(hits, found{r, rank})
		}
	}
	slices.SortStableFunc(hits, func(a, b found) int { return a.rank - b.rank })
	rows := make([]keyRow, len(hits))
	for i, h := range hits {
		rows[i] = h.row
	}
	return rows
}

// searchRank is how well a row matches q, which is in lower case; a lower rank is better and 0 is no match: 1 the
// first letters of the words of the name or its start, 2 the name, 3 the sentence, 4 the keys.
func searchRank(r keyRow, q string) int {
	name := strings.ToLower(r.name)
	var initials []rune
	for _, word := range strings.FieldsFunc(name, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) && !unicode.IsMark(c) }) {
		initials = append(initials, []rune(word)[0])
	}
	switch {
	case strings.HasPrefix(name, q), strings.HasPrefix(string(initials), q):
		return 1
	case strings.Contains(name, q):
		return 2
	case strings.Contains(strings.ToLower(r.text), q):
		return 3
	case strings.Contains(r.search, q):
		return 4
	}
	return 0
}

// build draws rows in width cells, where grouped with a heading above each group: every row holds the icon, the name,
// the sentence and, at the right end, the keys of its action. A sentence column too narrow moves the sentence under
// the name. The columns come from all, so they do not change with the filter. It returns the lines and the span of
// every row.
func (o *ActionOverview) build(styles Styles, width int, rows, all []keyRow, grouped bool) ([]string, []keySpan) {
	icon := func(r keyRow) string {
		if r.cmd == 0 {
			return styles.iconIn(o.groupColor(r.group), o.keys.iconName(r.action))
		}
		c := o.spec.Commands[r.cmd-1]
		if glyph := styles.iconOr(c.IconName, c.Icon); c.IconName == "" || glyph != styles.Icon(c.IconName) {
			return glyph
		}
		return styles.iconIn(o.groupColor(r.group), c.IconName)
	}
	iconW, nameW, keyW := 0, 0, 0
	for _, r := range all {
		if r.keys == "" && r.cmd == 0 {
			continue // a target has no sentence beside it, so its name takes that room too
		}
		if i := icon(r); i != "" {
			iconW = max(iconW, lipgloss.Width(i)+1)
		}
		limit := actionOverviewNameW
		if r.cmd > 0 {
			limit = actionOverviewCommandW
		}
		nameW = max(nameW, min(lipgloss.Width(r.name), limit))
		keyW = max(keyW, min(lipgloss.Width(r.keys), actionOverviewKeyW))
	}
	room := max(width-2, 1)
	sentenceW := room - iconW - nameW - keyW - 4
	stacked := sentenceW < actionOverviewMinSentence
	indent := iconW + nameW + 2
	if stacked {
		indent = iconW
		sentenceW = room - iconW
		nameW = max(room-iconW-keyW-2, 1)
	}
	sentenceW = max(sentenceW, 1)
	lines := []string{}
	spans := make([]keySpan, len(rows))
	var group, sub TextID
	for i, r := range rows {
		from := len(lines)
		if grouped {
			lines, from = o.headings(styles, width, lines, i == 0, r, &group, &sub)
		}
		var sentence []string
		if r.text != "" {
			sentence = wrapWords(r.text, sentenceW)
		}
		head := Pad(icon(r), iconW) + Pad(styles.Truncate(r.name, nameW), nameW)
		if r.keys == "" && r.text == "" {
			head = Pad(icon(r), iconW) + styles.Truncate(r.name, max(room-iconW, 1))
		}
		keys := styles.Render(StyleFooterKey, styles.Truncate(r.keys, keyW))
		if r.cmd > 0 {
			// A command that does not act here is dimmed; choosing it says why.
			if ok, _ := o.spec.Commands[r.cmd-1].Available(o.spec.Context); !ok {
				head = Pad(icon(r), iconW) + styles.Render(StyleHint, Pad(styles.Truncate(r.name, nameW), nameW))
				keys = styles.Render(StyleHint, styles.Truncate(r.keys, keyW))
			}
		}
		var texts []string
		if !stacked && (r.keys != "" || r.text != "") {
			first := ""
			if len(sentence) > 0 {
				first, sentence = sentence[0], sentence[1:]
			}
			head += "  " + Pad(styles.Render(StyleHint, first), sentenceW)
		}
		texts = append(texts, Pad(head, max(room-lipgloss.Width(keys), 0))+keys)
		for _, s := range sentence {
			texts = append(texts, strings.Repeat(" ", indent)+styles.Render(StyleHint, s))
		}
		spans[i] = keySpan{from: from, start: len(lines)}
		for _, t := range texts {
			lines = append(lines, styles.Row(t, width, i == o.cursor))
		}
		spans[i].to = len(lines)
	}
	return lines, spans
}

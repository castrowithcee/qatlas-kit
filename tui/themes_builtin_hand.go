package tui

// ThemeMosaikDark is the name of the dark theme the kit brings itself: a near-black ground, white text, green
// frames, and orange for what is active or selected. It is the one place the name is spelled out.
const ThemeMosaikDark = "qatlas mosaik dark"

// builtinHandPicked are the hand-picked built-in themes, offered before the generated schemes. They are the
// kit's own work and carry no third-party notice.
func builtinHandPicked() []Theme {
	return []Theme{mosaikDark()}
}

// mosaikDark paints a ground of its own in every profile with colour. Text on an accent fill is the base, as for
// every theme. The 16-colour palette has no orange, so the accent is the terminal's yellow and the warning its
// bright yellow; the selection is the grey slot, since a coloured fill would not carry white text everywhere.
func mosaikDark() Theme {
	return Theme{Name: ThemeMosaikDark, Profiles: map[ColorProfile]Palette{
		ProfileTrueColor: {
			Base: "#02090b", Surface: "#12303a", Panel: "#07151a",
			Border: "#37c16d", BorderFocus: "#d9692e",
			Text: "#ffffff", TextDim: "#9aa8ad",
			Accent: "#d9692e", OK: "#37c16d", Fail: "#f2545b", Warn: "#f0d24a",
			Selection: "#6a3a16",
			SyntaxKey: "#f08a4b", SyntaxString: "#6fd98f", SyntaxNumber: "#f0d24a", SyntaxComment: "#9aa8ad", SyntaxKeyword: "#6fb7f0",
			Heat:  [5]Color{"#122a31", "#1d7a47", "#2ea35d", "#52c97e", "#9cf0b6"},
			Brand: [8]Color{"#d9692e", "#37c16d", "#f0d24a", "#4aa8e8", "#b583f0", "#2fc4b8", "#ec6fa8", "#f2545b"},
		},
		ProfileANSI256: {
			Base: "16", Surface: "235", Panel: "233",
			Border: "41", BorderFocus: "166",
			Text: "231", TextDim: "247",
			Accent: "166", OK: "41", Fail: "203", Warn: "221",
			Selection: "94",
			SyntaxKey: "209", SyntaxString: "114", SyntaxNumber: "221", SyntaxComment: "247", SyntaxKeyword: "75",
			Heat:  [5]Color{"234", "29", "35", "78", "121"},
			Brand: [8]Color{"166", "41", "221", "75", "141", "43", "211", "203"},
		},
		ProfileANSI16: {
			Base: "0", Surface: "0", Panel: "0",
			Border: "2", BorderFocus: "3",
			Text: "15", TextDim: "7",
			Accent: "3", OK: "10", Fail: "9", Warn: "11",
			Selection: "8",
			SyntaxKey: "3", SyntaxString: "10", SyntaxNumber: "11", SyntaxComment: "7", SyntaxKeyword: "12",
			Heat:  [5]Color{"8", "2", "2", "10", "10"},
			Brand: [8]Color{"3", "10", "11", "12", "13", "6", "5", "9"},
		},
	}}
}

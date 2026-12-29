// Package logline tells the parts of one line of a log apart, such as the time, the level and an address, so
// that a user interface or a command line can colour them. It knows no terminal and imports only the
// standard library: it says what a part is, and whoever draws the line picks the colour. tui.LogViewSpec.Colors
// and cli.LogWriter both draw its sections.
//
// The line is never changed. A level stays readable as its word, so nothing depends on colour alone.
//
// # What is recognised
//
//   - At the start of the line: the name of a Compose service before "|", then up to two times (RFC 3339, date
//     and time, the time of day, the syslog form), also in square brackets.
//   - The level behind them: a word in capitals such as INFO, OK, WARN, ERROR or DEBUG, or any spelling of it
//     in square brackets or before a colon. An error colours the line from the level to its end, debug dims it.
//   - A line of key=value pairs or a JSON object, if it names a known level under level, lvl or severity.
//   - In the rest of a message: http and https addresses, IPv4 addresses, paths that start with "/" or "~/",
//     text in double quotes and numbers with or without a unit.
//
// A part that is not certain stays plain: a level in lower case within a sentence, a number inside a word or a
// line of JSON without a level.
//
// # Always enforced
//
// The sections of a line are ascending, do not overlap, are not empty, lie inside the line and, in valid
// UTF-8, start and end on character boundaries. A line longer than MaxLineBytes has none. The time is linear in
// the length of the line, and there is no package state.
//
// # Options
//
// The package has no options.
package logline

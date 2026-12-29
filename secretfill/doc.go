// Package secretfill generates passwords and keys and finds the places in the text of an env or Compose file
// that need one. Find changes nothing; the application writes the values into the text itself.
//
// Find reads line by line and parses neither format. A line is a place where it has the form "KEY=", "KEY:",
// "- KEY=" or "- KEY:", also behind "export ", and its value is empty, a pair of empty quotes or a
// placeholder such as "changeme", "change-me", "replace-me", "xxx", "todo" or "<...>". A "KEY:" that indented
// lines or list items follow is no place, nor is a comment or a value with a reference such as "${NAME}".
// Lines of a block scalar are read like any other.
//
// Field.From and Field.To are byte offsets in the text given to Find, so line ends, tabs and characters of
// several bytes count with their bytes and no conversion is needed where the same text is edited. The new
// text of that range is Field.Replacement of the value, not the value alone.
//
// # Always enforced
//
// Random values come from crypto/rand only, every character of a password with the same chance. A failure of
// the source is an error, never a weaker value, and no error names a value. An unknown format, a length
// outside its bounds, symbols for another format than Password and a length for UUID are refused. A password
// has 8 to 1024 characters, a Hex or Base64 value 8 to 1024 random bytes. A value never holds "$", "#", a
// quote, a backslash or a space. Find refuses a text of more than MaxBytes.
//
// # Options
//
//   - Options.Format: Password, Hex, Base64 or UUID. Default: Password.
//   - Options.Length: the characters of a password or the random bytes of Hex and Base64. Default:
//     DefaultLength.
//   - Options.Symbols: adds the characters -_.+=^/ to those of a password. Default: false, letters and digits.
package secretfill

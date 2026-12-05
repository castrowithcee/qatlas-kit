package mcpserver

import (
	"strings"
	"testing"
)

func TestIDScanner(t *testing.T) {
	long := strings.Repeat("a", maxIDBytes)
	tests := []struct {
		name, in, want string
	}{
		{"id at start", `{"id":7,"method":"x","params":{"a":[1,2]}}`, `7`},
		{"id at end", `{"params":{"a":{"b":"}"}},"id":"abc"}`, `"abc"`},
		{"nested only", `{"params":{"id":5},"x":[{"id":6}]}`, ``},
		{"escapes and braces", `{"a\"}{":"\"id\":9}","b":"{\\","id":"q\"}"}`, `"q\"}"`},
		{"string value id is no key", `{"a":"id","b":"id","id":3}`, `3`},
		{"value id before colon-less key", `{"x":"id"}`, ``},
		{"duplicate last wins", `{"id":1,"id":"two"}`, `"two"`},
		{"duplicate last invalid", `{"id":1,"id":null}`, ``},
		{"duplicate last nested", `{"id":1,"id":{"a":1}}`, ``},
		{"number forms", `{"id":-1.5e+3 }`, `-1.5e+3`},
		{"null", `{"id":null}`, ``},
		{"bool", `{"id":true}`, ``},
		{"array id", `{"id":[1]}`, ``},
		{"array message", `[{"id":1}]`, ``},
		{"id too long", `{"id":"` + long + `"}`, ``},
		{"id at limit", `{"id":"` + long[:maxIDBytes-2] + `"}`, `"` + long[:maxIDBytes-2] + `"`},
		{"invalid escape", `{"id":"\x"}`, ``},
		{"whitespace", " {\n\"id\" :\t 12 }", `12`},
		{"truncated value", `{"id":"abc`, ``},
		{"content after object", `{"id":1}{"id":2}`, `1`},
		{"escaped key never matches", `{"\` + `u0069d":1}`, ``},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			whole := &idScanner{}
			whole.feed([]byte(tc.in))
			if got := string(whole.ID()); got != tc.want {
				t.Fatalf("whole = %q, want %q", got, tc.want)
			}
			bytewise := &idScanner{}
			for i := 0; i < len(tc.in); i++ {
				bytewise.feed([]byte{tc.in[i]})
			}
			if got := string(bytewise.ID()); got != tc.want {
				t.Fatalf("bytewise = %q, want %q", got, tc.want)
			}
		})
	}
}

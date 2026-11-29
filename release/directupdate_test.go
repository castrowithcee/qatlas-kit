package release

import "testing"

func TestDirectUpdateRoundTrip(t *testing.T) {
	data, err := MarshalDirectUpdate("v1.2.0")
	if err != nil || string(data) != "{\"format\":1,\"oldestDirect\":\"v1.2.0\"}\n" {
		t.Fatalf("marshal: %q, %v", data, err)
	}
	if got, err := ParseDirectUpdate(data); err != nil || got != "v1.2.0" {
		t.Fatalf("parse: %q, %v", got, err)
	}
	for _, bad := range []string{"", "1.2.0", "v1.2", "v1.2.0-rc.1", "v1.2.0+b", "v01.2.0", "v1.2.1234567890"} {
		if _, err := MarshalDirectUpdate(bad); err == nil {
			t.Errorf("marshal accepted %q", bad)
		}
	}
}

func TestParseDirectUpdateIsStrict(t *testing.T) {
	for name, data := range map[string]string{
		"empty":          "",
		"unknown field":  `{"format":1,"oldestDirect":"v1.2.0","x":1}`,
		"trailing data":  `{"format":1,"oldestDirect":"v1.2.0"} {}`,
		"unknown format": `{"format":2,"oldestDirect":"v1.2.0"}`,
		"no format":      `{"oldestDirect":"v1.2.0"}`,
		"no version":     `{"format":1}`,
		"bad version":    `{"format":1,"oldestDirect":"v1.2"}`,
	} {
		if got, err := ParseDirectUpdate([]byte(data)); err == nil {
			t.Errorf("%s: accepted, got %q", name, got)
		}
	}
}

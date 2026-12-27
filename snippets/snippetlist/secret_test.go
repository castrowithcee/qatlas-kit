package snippetlist

import (
	"strings"
	"testing"
)

func TestLooksSecret(t *testing.T) {
	made := strings.Repeat("a1", 18)
	for _, text := range []string{
		"mysql --password hunter2", "export API_KEY=abc123def", "DB_PASSWORD='s3cret!' run", `{"token": "abc123"}`,
		"curl -H 'Authorization: Bearer " + made + "'", "git clone https://user:pa55word@example.com/r.git",
		"ghp_" + made, "-----BEGIN " + "OPENSSH PRIVATE KEY-----", "tool --token=abc123",
	} {
		if !LooksSecret(text) {
			t.Errorf("missed: %s", text)
		}
	}
	for _, text := range []string{
		"ls -l", "mysql --password {{password}}", "export TOKEN=$TOKEN", "docker login --password-stdin",
		"TOKEN_FILE=/run/secrets/token run", "gh auth token", "git clone https://example.com/r.git",
		"tool --token <token>", "ssh git@example.com",
	} {
		if LooksSecret(text) {
			t.Errorf("false alarm: %s", text)
		}
	}
}

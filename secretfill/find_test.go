package secretfill

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// filled is text with "V" in every place and the names of the places, secret ones marked by "*".
func filled(t *testing.T, text string) (string, []string) {
	t.Helper()
	fields, err := Find(text)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range slices.Backward(fields) {
		if line := strings.Count(text[:f.From], "\n") + 1; line != f.Line {
			t.Errorf("%s: line %d, the range starts in %d", f.Name, f.Line, line)
		}
		name := f.Name
		if f.Secret {
			name += "*"
		}
		names = append(names, name)
		text = text[:f.From] + f.Replacement("V") + text[f.To:]
	}
	slices.Reverse(names)
	return text, names
}

func TestFindEnv(t *testing.T) {
	const in = "# DB_PASSWORD=\nDB_PASSWORD=\nexport API_TOKEN=\"\"\nAPP_KEY='changeme' # note\nSALT=  # note\n" +
		"ADMIN_PASS=<your password>\nNAME=xxx  \nHOST=db\nREF_SECRET=${OTHER}\nQUOTED_REF=\"$OTHER\"\nHASH=#abc\n" +
		"OPEN=\"\nPASSWORD_FILE=todo\nPUBLIC_KEY=   \n"
	const want = "# DB_PASSWORD=\nDB_PASSWORD=V\nexport API_TOKEN=\"V\"\nAPP_KEY='V' # note\nSALT=V  # note\n" +
		"ADMIN_PASS=V\nNAME=V  \nHOST=db\nREF_SECRET=${OTHER}\nQUOTED_REF=\"$OTHER\"\nHASH=#abc\n" +
		"OPEN=\"\nPASSWORD_FILE=V\nPUBLIC_KEY=V\n"
	wantNames := []string{"DB_PASSWORD*", "API_TOKEN*", "APP_KEY*", "SALT*", "ADMIN_PASS*", "NAME", "PASSWORD_FILE", "PUBLIC_KEY"}
	for _, crlf := range []bool{false, true} {
		in, want := in, want
		if crlf {
			in, want = strings.ReplaceAll(in, "\n", "\r\n"), strings.ReplaceAll(want, "\n", "\r\n")
		}
		got, names := filled(t, "\ufeff"+in)
		if got != "\ufeff"+want || !slices.Equal(names, wantNames) {
			t.Errorf("crlf %v: %q %q", crlf, got, names)
		}
	}
}

func TestFindCompose(t *testing.T) {
	const in = `services:
  db:
    image: example/db:1
    environment:
      POSTGRES_PASSWORD:
      POSTGRES_USER: ""
      # nested:
      API_KEY: changeme
    labels:
    - traefik=true
    secrets:

    - db_key
  app:
    environment:
      - SESSION_SECRET=
      - TZ=
      - JWT_TOKEN:
      - password:
          value: x
      - REF=${REF}
    command:
      - run
volumes:
  secret_data:
  token_cache: # named volume
networks:
  key_net:
x-auth_token:
`
	const want = `services:
  db:
    image: example/db:1
    environment:
      POSTGRES_PASSWORD: V
      POSTGRES_USER: "V"
      # nested:
      API_KEY: V
    labels:
    - traefik=true
    secrets:

    - db_key
  app:
    environment:
      - SESSION_SECRET=V
      - TZ=V
      - JWT_TOKEN: V
      - password:
          value: x
      - REF=${REF}
    command:
      - run
volumes:
  secret_data: V
  token_cache: V # named volume
networks:
  key_net: V
x-auth_token: V
`
	wantNames := []string{"POSTGRES_PASSWORD*", "POSTGRES_USER", "API_KEY*", "SESSION_SECRET*", "TZ", "JWT_TOKEN*",
		"secret_data", "token_cache", "key_net", "x-auth_token*"}
	got, names := filled(t, in)
	if got != want || !slices.Equal(names, wantNames) {
		t.Errorf("%s\n%q", got, names)
	}
}

func TestSecretNamesAndSuggestions(t *testing.T) {
	for name, secret := range map[string]bool{
		"PGPASSWORD": true, "apiKey": true, "secret_key_base": true, "authtoken": true, "AUTH_SALT": true,
		"MONKEY": false, "KEYBOARD": false, "COMPASS": false, "TOKEN_TTL": false, "SECRET_PATH": false, "ACCESS_KEY_ID": false,
	} {
		if isSecret(name) != secret {
			t.Errorf("%s: secret %v", name, !secret)
		}
	}
	for name, format := range map[string]Format{"DB_PASSWORD": Password, "API_TOKEN": Hex, "APP_SECRET": Base64, "NODE_UUID": UUID} {
		o := suggest(name)
		if _, err := Generate(o); err != nil || o.Format != format {
			t.Errorf("%s: %+v, %v", name, o, err)
		}
	}
}

func TestFindLimit(t *testing.T) {
	if _, err := Find(strings.Repeat("\n", MaxBytes)); err != nil {
		t.Error(err)
	}
	_, err := Find(strings.Repeat("\n", MaxBytes+1))
	if !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
}

package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"
)

const (
	hybridStanza = "mlkem768x25519"
	x25519Stanza = "X25519"
)

// stanzaTypes returns the distinct types of the recipient stanzas in the header of the age file data.
func stanzaTypes(t *testing.T, data []byte) []string {
	t.Helper()
	header, err := age.ExtractHeader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, line := range strings.Split(string(header), "\n") {
		if rest, ok := strings.CutPrefix(line, "-> "); ok {
			types = append(types, strings.Fields(rest)[0])
		}
	}
	slices.Sort(types)
	return slices.Compact(types)
}

// wantStanzas fails unless every file in paths, and every file in a directory among them, has recipient
// stanzas of type alone.
func wantStanzas(t *testing.T, stanza string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		entries, err := os.ReadDir(path)
		if err == nil {
			if len(entries) == 0 {
				t.Fatalf("%s is empty", path)
			}
			for _, e := range entries {
				wantStanzas(t, stanza, filepath.Join(path, e.Name()))
			}
			continue
		}
		if got := stanzaTypes(t, readBytes(t, path)); !slices.Equal(got, []string{stanza}) {
			t.Fatalf("%s has stanzas %q, want only %s", filepath.Base(path), got, stanza)
		}
	}
}

// decryptText decrypts the age file path with id and returns its plaintext as text.
func decryptText(t *testing.T, path string, id age.Identity) string {
	t.Helper()
	plain, err := decryptFrom(readBytes(t, path), id)
	if err != nil {
		t.Fatalf("%s does not decrypt: %v", filepath.Base(path), err)
	}
	return string(plain)
}

func scryptIdentity(t *testing.T, passphrase string) age.Identity {
	t.Helper()
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestKeyTextAndRecipient(t *testing.T) {
	for _, hybrid := range []bool{true, false} {
		key, err := generateKey(hybrid)
		if err != nil {
			t.Fatal(err)
		}
		keyPrefix, recipientPrefix := x25519KeyPrefix, "age1"
		if hybrid {
			keyPrefix, recipientPrefix = hybridKeyPrefix, "age1pq1"
		}
		if !strings.HasPrefix(key.Text(), keyPrefix) || !strings.HasPrefix(key.Recipient().String(), recipientPrefix) {
			t.Fatalf("hybrid %v: key or recipient of the wrong kind", hybrid)
		}
		parsed, err := ParseKey(key.Text())
		if err != nil || parsed.Text() != key.Text() || parsed.hybrid() != hybrid {
			t.Fatalf("hybrid %v: ParseKey(Text()) does not return the key: %v", hybrid, err)
		}
		recipient, err := ParseRecipient(key.Recipient().String())
		if err != nil || recipient.String() != key.Recipient().String() {
			t.Fatalf("hybrid %v: ParseRecipient(String()) does not return the recipient: %v", hybrid, err)
		}
		data, err := encryptTo([]byte("example"), recipient)
		if err != nil {
			t.Fatal(err)
		}
		if got := decryptText(t, writeTemp(t, data), key); got != "example" {
			t.Fatalf("hybrid %v: the key decrypts %q", hybrid, got)
		}

		// Formatting shows no part of the secret.
		body := strings.TrimPrefix(key.Text(), keyPrefix)[:16]
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q"} {
			for _, value := range []any{key, *key} {
				if out := strings.ToUpper(fmt.Sprintf(verb, value)); strings.Contains(out, "AGE-SECRET-KEY") ||
					strings.Contains(out, body) {
					t.Fatalf("hybrid %v: %s shows the key", hybrid, verb)
				}
			}
		}
	}
}

func TestHybridRecipientRefusesAClassicOne(t *testing.T) {
	hybrid, _ := generateKey(true)
	classic, _ := generateKey(false)
	if _, err := encryptTo([]byte("example"), hybrid.Recipient(), classic.Recipient()); err == nil {
		t.Fatal("a file encrypted to a hybrid and an X25519 recipient together")
	}
}

func TestParseKeyRefusesWithoutTheText(t *testing.T) {
	key, _ := GenerateKey()
	text := key.Text()
	// A different character at the same place, so the key is damaged whatever it was.
	swapped := "Q"
	if text[30] == 'Q' {
		swapped = "P"
	}
	for _, bad := range []string{"", "example", text[:40], strings.ToLower(text), " " + text, text[:30] + swapped + text[31:],
		"AGE-SECRET-KEY-1" + text[len(hybridKeyPrefix):]} {
		_, err := ParseKey(bad)
		if err == nil {
			t.Fatalf("ParseKey() of a damaged key error = nil")
		}
		noKeyIn(t, err, text)
	}
	for _, bad := range []string{"", "example", text, key.Recipient().String()[:20]} {
		if _, err := ParseRecipient(bad); err != errRecipientText {
			t.Fatalf("ParseRecipient() of a damaged recipient error = %v", err)
		}
	}
}

func writeTemp(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.age")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewVaultIsHybridInEveryFile(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, map[string]string{"example": "value"})
	if err := v.WriteSealed(sealedName, []byte("example settings")); err != nil {
		t.Fatal(err)
	}
	addPending(t, newVault(t, v.opts), testEntry{Name: "added", Value: "example-added"})
	if !strings.HasPrefix(string(readBytes(t, v.recipientPath())), "age1pq1") {
		t.Fatal("the recipient file holds no hybrid recipient")
	}
	key := decryptText(t, v.keyPath(), scryptIdentity(t, testPassphrase))
	if !strings.HasPrefix(key, "# vault key format 3\n"+hybridKeyPrefix) {
		t.Fatal("the key file holds no hybrid key in format 3")
	}
	wantStanzas(t, hybridStanza, v.documentPath(), v.path(sealedName), v.pendingPath(),
		v.path(recoveryName), v.path(machineName))
	unlockEach(t, v.opts, testPassphrase, recoveryKey, machineKey)

	// A passphrase change keeps the key file in format 3.
	if err := v.ChangePassphrase(testPassphrase, "example new passphrase"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(decryptText(t, v.keyPath(), scryptIdentity(t, "example new passphrase")), "# vault key format 3\n") {
		t.Fatal("ChangePassphrase() dropped format 3")
	}
}

func TestEncryptMakesAHybridVault(t *testing.T) {
	v := newVault(t, testOptions(filepath.Join(t.TempDir(), "vault")))
	if err := v.CreateUnencrypted(encodeDoc(t, map[string]string{"example": "value"})); err != nil {
		t.Fatal(err)
	}
	if err := v.Encrypt(testPassphrase); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(readBytes(t, v.recipientPath())), "age1pq1") {
		t.Fatal("the recipient file holds no hybrid recipient")
	}
	wantStanzas(t, hybridStanza, v.documentPath())
}

func TestX25519VaultStaysWhileACheckpointIsOpen(t *testing.T) {
	opts := copyExisting(t, "encrypted").opts
	opts.Files.RecoveryKey, opts.Files.MachineKey = recoveryName, machineName
	opts.WorkFactor = 4
	v := newVault(t, opts)
	recipient := readBytes(t, v.recipientPath())
	restore, err := v.Checkpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Unlock(existingPassphrase); err != nil {
		t.Fatal(err)
	}
	doc, _ := v.Document()
	if err := v.Write(doc); err != nil {
		t.Fatal(err)
	}
	if err := v.WriteSealed("settings.age", []byte("example settings")); err != nil {
		t.Fatal(err)
	}
	addPending(t, newVault(t, opts), testEntry{Name: "added", Value: "example-added"})
	if err := v.ChangePassphrase(existingPassphrase, testPassphrase); err != nil {
		t.Fatal(err)
	}
	recoveryKey, machineKey := newRecoveryKey(t, v), newMachineKey(t, v)
	if !strings.HasPrefix(recoveryKey, x25519KeyPrefix) || !bytes.HasPrefix(machineKey, []byte(x25519KeyPrefix)) {
		t.Fatal("a new key of an X25519 vault is not an X25519 identity")
	}

	if !bytes.Equal(readBytes(t, v.recipientPath()), recipient) {
		t.Fatal("the recipient file changed")
	}
	if key := decryptText(t, v.keyPath(), scryptIdentity(t, testPassphrase)); !strings.HasPrefix(key, x25519KeyPrefix) {
		t.Fatal("the key file does not hold the bare X25519 key")
	}
	recovery, _ := ParseKey(recoveryKey)
	if !strings.HasPrefix(decryptText(t, v.path(recoveryName), recovery), "# vault key format 2\n"+x25519KeyPrefix) {
		t.Fatal("the recovery key file is not in format 2")
	}
	wantStanzas(t, x25519Stanza, v.documentPath(), v.path("settings.age"), v.pendingPath(),
		v.path(recoveryName), v.path(machineName))
	for _, name := range []string{opts.Files.Bridge, opts.Files.PreviousKey} {
		if exists, err := fileExists(v.path(name)); err != nil || exists {
			t.Fatalf("%s exists while a checkpoint is open: %v", name, err)
		}
	}

	// A reset with the recovery key keeps the bare key as well.
	if err := newVault(t, opts).ResetPassphrase(recoveryKey, "example reset passphrase"); err != nil {
		t.Fatal(err)
	}
	if key := decryptText(t, v.keyPath(), scryptIdentity(t, "example reset passphrase")); !strings.HasPrefix(key, x25519KeyPrefix) {
		t.Fatal("ResetPassphrase() does not keep the bare X25519 key")
	}

	// The restore puts the recorded files back, and the vault opens with the earlier passphrase.
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if _, err := newVault(t, opts).Unlock(existingPassphrase); err != nil {
		t.Fatalf("Unlock() after the restore error = %v", err)
	}
}

func TestKeyWithPrevious(t *testing.T) {
	hybrid, _ := generateKey(true)
	earlier, _ := generateKey(false)
	key := hybrid.withPrevious(earlier)

	parsed, err := ParseKey(key.Text())
	if err != nil || parsed.Text() != key.Text() || parsed.Previous() == nil ||
		parsed.Previous().Text() != earlier.Text() || parsed.Recipient().String() != hybrid.Recipient().String() {
		t.Fatalf("ParseKey(Text()) does not return the key with its previous key: %v", err)
	}
	if hybrid.Previous() != nil || earlier.Previous() != nil {
		t.Fatal("a single key has a previous key")
	}
	// The key decrypts files of both keys, and its derived keys stay its own.
	for _, recipient := range []age.Recipient{hybrid.Recipient(), earlier.Recipient()} {
		if got := decryptText(t, writeTemp(t, encryptFor(t, recipient, []byte("example"))), parsed); got != "example" {
			t.Fatalf("the key decrypts %q", got)
		}
	}
	if a, _ := MAC(parsed, "example label", nil); a != mustMAC(t, hybrid) || a == mustMAC(t, earlier) {
		t.Fatal("the previous key changes the derived keys")
	}

	text, second := hybrid.Text(), earlier.Text()
	for _, bad := range []string{second + "\n" + text, text + "\n" + text, second + "\n" + second,
		text + "\n" + second + "\n", text + "\n" + second + "\n" + second, text + "\n", text + "\r\n" + second} {
		_, err := ParseKey(bad)
		if err == nil {
			t.Fatal("ParseKey() of a key with a damaged previous key error = nil")
		}
		noKeyIn(t, err, text, second)
	}
	body := strings.TrimPrefix(second, x25519KeyPrefix)[:16]
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := strings.ToUpper(fmt.Sprintf(verb, *key)); strings.Contains(out, "AGE-SECRET-KEY") ||
			strings.Contains(out, body) {
			t.Fatalf("%s shows the previous key", verb)
		}
	}
}

func mustMAC(t *testing.T, key *Key) string {
	t.Helper()
	mac, err := MAC(key, "example label", nil)
	if err != nil {
		t.Fatal(err)
	}
	return mac
}

func TestKeyFileRefusesAPreviousKey(t *testing.T) {
	hybrid, _ := generateKey(true)
	earlier, _ := generateKey(false)
	plain := []byte("# vault key format 3\n" + hybrid.withPrevious(earlier).Text() + "\n")
	if _, err := parseKeyText(plain); !errors.Is(err, ErrDamaged) {
		t.Fatalf("parseKeyText() of a key file with two keys error = %v, want ErrDamaged", err)
	}
}

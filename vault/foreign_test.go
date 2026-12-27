package vault

import (
	"errors"
	"path/filepath"
	"testing"
)

// startOver replaces the vault in the directory of opts by a new one, as another process does, and stores a
// secret in it.
func startOver(t *testing.T, opts Options) {
	t.Helper()
	for _, name := range []string{opts.Files.Key, opts.Files.Recipient, opts.Files.Document, opts.Files.Plain} {
		if exists, err := fileExists(filepath.Join(opts.Dir, name)); err != nil {
			t.Fatal(err)
		} else if exists {
			removeFile(t, opts, name)
		}
	}
	other := newVault(t, opts)
	if err := other.Create(anotherPassphrase, encodeDoc(t, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Update(setAndMerge("token", "example-other")); err != nil {
		t.Fatal(err)
	}
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func TestLockedRestoreLeavesAnotherVault(t *testing.T) {
	create := func(t *testing.T, v *Vault) string {
		must(t, v.Create(testPassphrase, encodeDoc(t, nil)))
		return ""
	}
	createPlain := func(t *testing.T, v *Vault) string {
		must(t, v.CreateUnencrypted(encodeDoc(t, nil)))
		return ""
	}
	cases := []struct {
		name   string
		before func(t *testing.T, v *Vault) string
		// since is what this value does after the checkpoint. It returns the passphrase of the other vault when
		// that one is there already, and "" to have it made afterwards.
		since func(t *testing.T, v *Vault) string
	}{
		{"create", nil, create},
		{"create unencrypted", nil, createPlain},
		{"encrypt", createPlain, func(t *testing.T, v *Vault) string {
			must(t, v.Encrypt(testPassphrase))
			return ""
		}},
		{"decrypt", create, func(t *testing.T, v *Vault) string {
			must(t, v.Decrypt(testPassphrase))
			return ""
		}},
		{"encrypt and decrypt", createPlain, func(t *testing.T, v *Vault) string {
			must(t, v.Encrypt(testPassphrase), v.Decrypt(testPassphrase))
			return ""
		}},
		{"change passphrase", create, func(t *testing.T, v *Vault) string {
			must(t, v.ChangePassphrase(testPassphrase, "example new passphrase"))
			return ""
		}},
		{"change passphrase of the other vault", create, func(t *testing.T, v *Vault) string {
			v.Forget()
			startOver(t, v.opts)
			must(t, v.ChangePassphrase(anotherPassphrase, "example new passphrase"))
			return "example new passphrase"
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			opts := lockedOptions(filepath.Join(t.TempDir(), "vault"))
			v := newVault(t, opts)
			if c.before != nil {
				c.before(t, v)
			}
			restore, err := v.Checkpoint()
			must(t, err)
			passphrase := c.since(t, v)
			if passphrase == "" {
				startOver(t, opts)
				passphrase = anotherPassphrase
			}
			before := vaultFiles(t, opts.Dir)
			for range 2 {
				if err := restore(); !errors.Is(err, ErrConflict) {
					t.Fatalf("restore() error = %v, want %v", err, ErrConflict)
				}
			}
			wantFiles(t, vaultFiles(t, opts.Dir), before)
			reader := newVault(t, opts)
			_, err = reader.Unlock(passphrase)
			must(t, err)
			if got := decodeDoc(t, heldDocument(t, reader))["token"]; got != "example-other" {
				t.Fatalf("token = %q, want the secret of the other vault", got)
			}
		})
	}
}

func TestLockedRestoreLeavesAnotherPlainDocument(t *testing.T) {
	doc := func(name, value string) []byte { return encodeDoc(t, map[string]string{name: value}) }
	switches := map[string]func(v *Vault) error{
		"create":  func(v *Vault) error { return v.CreateUnencrypted(doc("reader", "example-1")) },
		"decrypt": func(v *Vault) error { return v.Decrypt(testPassphrase) },
	}
	others := map[string]func(t *testing.T, other *Vault){
		"replaced": func(t *testing.T, other *Vault) {
			removeFile(t, other.opts, other.opts.Files.Plain)
			must(t, other.CreateUnencrypted(doc("token", "example-other")))
		},
		"written": func(t *testing.T, other *Vault) { must(t, other.Write(doc("token", "example-other"))) },
		// The own write after it does not make the document this value's own.
		"written before an own write": func(t *testing.T, other *Vault) {
			must(t, other.Write(doc("token", "example-other")))
		},
	}
	for by, own := range switches {
		for how, change := range others {
			t.Run(by+"/"+how, func(t *testing.T) {
				opts := lockedOptions(filepath.Join(t.TempDir(), "vault"))
				v := newVault(t, opts)
				if by == "decrypt" {
					must(t, v.Create(testPassphrase, doc("reader", "example-1")))
				}
				restore, err := v.Checkpoint()
				must(t, err, own(v), v.Write(doc("reader", "example-2")))
				change(t, newVault(t, opts))
				if how == "written before an own write" {
					_, err := v.Update(setAndMerge("reader", "example-3"))
					must(t, err)
				}
				before := vaultFiles(t, opts.Dir)
				if err := restore(); !errors.Is(err, ErrConflict) {
					t.Fatalf("restore() error = %v, want %v", err, ErrConflict)
				}
				wantFiles(t, vaultFiles(t, opts.Dir), before)
				if got := decodeDoc(t, readBytes(t, v.plainPath()))["token"]; got != "example-other" {
					t.Fatalf("token = %q, want the secret of the other writer", got)
				}
			})
		}
	}
}

func TestLockedRestoreTakesBackOwnWritesAroundSwitches(t *testing.T) {
	opts := lockedOptions(filepath.Join(t.TempDir(), "vault"))
	v := newVault(t, opts)
	must(t, v.CreateUnencrypted(encodeDoc(t, map[string]string{"reader": "example-1"})))
	before := vaultFiles(t, opts.Dir)
	restore, err := v.Checkpoint()
	must(t, err)
	write := func(value string) error {
		_, err := v.Update(setAndMerge("reader", value))
		return err
	}
	must(t, write("example-2"), v.Encrypt(testPassphrase), write("example-3"), v.Decrypt(testPassphrase),
		write("example-4"), v.Write(encodeDoc(t, nil)), restore())
	wantFiles(t, vaultFiles(t, opts.Dir), before)
}

func TestLockedRestoreTakesBackOwnSwitches(t *testing.T) {
	opts := lockedOptions(filepath.Join(t.TempDir(), "vault"))
	v := newVault(t, opts)
	must(t, v.CreateUnencrypted(encodeDoc(t, map[string]string{"reader": "example-1"})))
	before := vaultFiles(t, opts.Dir)
	restore, err := v.Checkpoint()
	must(t, err)
	must(t, v.Encrypt(testPassphrase))
	inner, err := v.Checkpoint()
	must(t, err)
	must(t, v.ChangePassphrase(testPassphrase, anotherPassphrase), v.Decrypt(anotherPassphrase))

	// A restore that fails halfway leaves its own files, so repeating it is no conflict.
	rename := v.rename
	v.rename = func(oldpath, newpath string) error {
		if filepath.Base(newpath) == opts.Files.Key {
			return errExample
		}
		return rename(oldpath, newpath)
	}
	if err := inner(); !errors.Is(err, errExample) {
		t.Fatalf("restore() error = %v, want the failed write", err)
	}
	v.rename = rename
	must(t, inner(), newVault(t, opts).VerifyPassphrase(testPassphrase))
	must(t, restore())
	wantFiles(t, vaultFiles(t, opts.Dir), before)
}

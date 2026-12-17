package vault

import (
	"bytes"
	"crypto/rand"
	"errors"
	"maps"
	"path/filepath"
	"testing"
)

// secret returns a random printable secret and a copy to compare the argument against after a call.
func secret(t *testing.T) (value, before []byte) {
	t.Helper()
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		raw[i] = 'a' + raw[i]%26
	}
	value = append([]byte("example-"), raw...)
	return value, bytes.Clone(value)
}

func TestBytesVariantsUnlockEveryStateAndLeaveArgumentsAlone(t *testing.T) {
	for state := 1; state <= 6; state++ {
		for way, unlock := range map[string]func(*Vault, *transition) (int, error){
			"passphrase":          func(v *Vault, _ *transition) (int, error) { return v.UnlockBytes([]byte(testPassphrase)) },
			"verified passphrase": func(v *Vault, _ *transition) (int, error) { return v.UnlockVerifiedBytes([]byte(testPassphrase)) },
			"recovery key": func(v *Vault, tr *transition) (int, error) {
				return v.UnlockWithRecoveryKeyBytes([]byte(tr.recovery))
			},
		} {
			tr := newTransition(t, state)
			v := newVault(t, tr.opts)
			merged, err := unlock(v, tr)
			if err != nil || merged != tr.pending {
				t.Fatalf("state %d, %s: unlock = %d, %v, want %d entries merged", state, way, merged, err, tr.pending)
			}
			doc, _ := v.Document()
			if got := decodeDoc(t, doc); !maps.Equal(got, tr.want) {
				t.Fatalf("state %d, %s: document = %v, want %v", state, way, got, tr.want)
			}
		}
	}
}

func TestBytesVariantsKeepTheCallersSlice(t *testing.T) {
	opts := keyOptions(filepath.Join(t.TempDir(), "vault"))
	v := newVault(t, opts)
	pass, passBefore := secret(t)
	other, otherBefore := secret(t)
	check := func(step string) {
		t.Helper()
		if !bytes.Equal(pass, passBefore) || !bytes.Equal(other, otherBefore) {
			t.Fatalf("%s changed an argument", step)
		}
	}

	if err := v.CreateBytes(pass, encodeDoc(t, map[string]string{"reader": "example-1"})); err != nil {
		t.Fatalf("CreateBytes() error = %v", err)
	}
	check("CreateBytes")
	key, err := v.NewRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	recovery := []byte(" " + key[:10] + " " + key[10:] + "\n")
	recoveryBefore := bytes.Clone(recovery)

	// Each step leaves the vault openable with the passphrase the next one expects.
	steps := []struct {
		name string
		call func() error
	}{
		{"VerifyPassphraseBytes", func() error { return v.VerifyPassphraseBytes(pass) }},
		{"ChangePassphraseBytes", func() error { return v.ChangePassphraseBytes(pass, other) }},
		{"ResetPassphraseBytes", func() error { return v.ResetPassphraseBytes(recovery, pass) }},
		{"DecryptBytes", func() error { return v.DecryptBytes(pass) }},
		{"EncryptBytes", func() error { return v.EncryptBytes(other) }},
		{"VerifyPassphraseBytes", func() error { return v.VerifyPassphraseBytes(other) }},
	}
	for _, s := range steps {
		if err := s.call(); err != nil {
			t.Fatalf("%s error = %v", s.name, err)
		}
		check(s.name)
		if !bytes.Equal(recovery, recoveryBefore) {
			t.Fatalf("%s changed the recovery key", s.name)
		}
	}
}

func TestBytesVariantsRefuseWhatTheStringMethodsRefuse(t *testing.T) {
	opts := keyOptions(filepath.Join(t.TempDir(), "vault"))
	v := newVault(t, opts)
	doc := encodeDoc(t, map[string]string{"reader": "example-1"})
	if err := v.CreateBytes(nil, doc); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("CreateBytes(nil) error = %v, want ErrEmptyPassphrase", err)
	}
	if err := v.CreateBytes([]byte(testPassphrase), doc); err != nil {
		t.Fatal(err)
	}
	if err := v.CreateBytes([]byte(testPassphrase), doc); !errors.Is(err, ErrExists) {
		t.Fatalf("second CreateBytes error = %v, want ErrExists", err)
	}
	locked := newVault(t, opts)
	if err := locked.VerifyPassphraseBytes([]byte("example wrong")); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("VerifyPassphraseBytes(wrong) error = %v, want ErrWrongPassphrase", err)
	}
	if err := locked.VerifyPassphraseBytes(nil); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("VerifyPassphraseBytes(nil) error = %v, want ErrWrongPassphrase", err)
	}
	if _, err := locked.UnlockWithRecoveryKeyBytes([]byte("example wrong")); !errors.Is(err, ErrWrongRecoveryKey) {
		t.Fatalf("UnlockWithRecoveryKeyBytes(wrong) error = %v, want ErrWrongRecoveryKey", err)
	}
	if err := locked.ChangePassphraseBytes([]byte(testPassphrase), nil); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("ChangePassphraseBytes(nil) error = %v, want ErrEmptyPassphrase", err)
	}
	if _, err := locked.UnlockVerifiedBytes([]byte("example wrong")); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("UnlockVerifiedBytes(wrong) error = %v, want ErrWrongPassphrase", err)
	}
}

func TestCreateWithUndoBytesNeedsRevertLikeTheStringMethod(t *testing.T) {
	v := newVault(t, testOptions(filepath.Join(t.TempDir(), "vault")))
	_, err := v.CreateWithUndoBytes([]byte(testPassphrase), encodeDoc(t, nil))
	if !errors.Is(err, ErrCreateUndoNeedsRevert) {
		t.Fatalf("CreateWithUndoBytes() error = %v, want ErrCreateUndoNeedsRevert", err)
	}
}

func TestReadPassphraseBytesRefusesANonInteractiveProcess(t *testing.T) {
	original := interactive
	interactive = func() bool { return false }
	t.Cleanup(func() { interactive = original })
	if got, err := ReadPassphraseBytes("example prompt: "); !errors.Is(err, ErrNoTerminal) || got != nil {
		t.Fatalf("ReadPassphraseBytes() = %q, %v, want nil and ErrNoTerminal", got, err)
	}
}

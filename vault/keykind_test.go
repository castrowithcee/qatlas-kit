package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func wantKinds(t *testing.T, v *Vault, key, recovery, machine KeyKind) {
	t.Helper()
	st, err := v.Status()
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if st.Key != key || st.RecoveryKey != recovery || st.MachineKey != machine {
		t.Fatalf("Status() kinds = %s, %s, %s, want %s, %s, %s",
			st.Key, st.RecoveryKey, st.MachineKey, key, recovery, machine)
	}
}

func TestStatusKeyKinds(t *testing.T) {
	t.Run("hybrid vault", func(t *testing.T) {
		v, _, _ := withKeys(t, nil)
		wantKinds(t, v, KeyCurrent, KeyCurrent, KeyCurrent)
		// A locked value reads the same without a passphrase.
		wantKinds(t, newVault(t, v.opts), KeyCurrent, KeyCurrent, KeyCurrent)
	})

	t.Run("existing X25519 vault", func(t *testing.T) {
		v := copyExisting(t, "encrypted")
		wantKinds(t, v, KeyStale, KeyAbsent, KeyAbsent)

		opts := v.opts
		opts.Files.RecoveryKey, opts.Files.MachineKey = recoveryName, machineName
		opts.WorkFactor = 4
		v = newVault(t, opts)
		wantKinds(t, v, KeyStale, KeyAbsent, KeyAbsent)
		// An X25519 vault with recovery and machine keys, as an earlier version wrote it.
		tr := newTransition(t, 1)
		wantKinds(t, newVault(t, tr.opts), KeyStale, KeyStale, KeyStale)
		// Unlocking with the machine key moves the vault key; the key files stay X25519.
		if _, err := newVault(t, tr.opts).UnlockWithMachineKey(tr.machine); err != nil {
			t.Fatal(err)
		}
		wantKinds(t, newVault(t, tr.opts), KeyCurrent, KeyStale, KeyStale)
	})

	t.Run("keys not named or missing", func(t *testing.T) {
		v, _, _ := withKeys(t, nil)
		opts := v.opts
		opts.Files.RecoveryKey, opts.Files.MachineKey = "", ""
		wantKinds(t, newVault(t, opts), KeyCurrent, KeyAbsent, KeyAbsent)
		if err := v.RemoveRecoveryKey(); err != nil {
			t.Fatal(err)
		}
		wantKinds(t, v, KeyCurrent, KeyAbsent, KeyCurrent)
	})

	t.Run("absent and unencrypted", func(t *testing.T) {
		opts := keyOptions(filepath.Join(t.TempDir(), "vault"))
		v := newVault(t, opts)
		wantKinds(t, v, KeyAbsent, KeyAbsent, KeyAbsent)
		if err := v.CreateUnencrypted(encodeDoc(t, nil)); err != nil {
			t.Fatal(err)
		}
		wantKinds(t, v, KeyAbsent, KeyAbsent, KeyAbsent)
	})
}

func TestStatusRefusesAnUnreadableKeyHeader(t *testing.T) {
	tests := map[string][]byte{
		"not age":   []byte("example text"),
		"empty":     nil,
		"no header": []byte("age-encryption.org/v1\n"),
		"unknown":   []byte("age-encryption.org/v1\n-> scrypt c2FsdA 18\nAAAA\n--- AAAA\n"),
		"mixed": []byte("age-encryption.org/v1\n-> X25519 AAAA\nAAAA\n-> mlkem768x25519 AAAA\nAAAA\n" +
			"--- AAAA\n"),
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			v, _, _ := withKeys(t, nil)
			if err := os.WriteFile(v.path(recoveryName), data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := v.Status(); !errors.Is(err, ErrDamaged) {
				t.Fatalf("Status() error = %v, want ErrDamaged", err)
			}
		})
	}
}

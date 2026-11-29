package approval

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"
)

func ownStore(t *testing.T, v *vault.Vault) *Store {
	t.Helper()
	return storeWith(t, v, func(o *Options) { o.UndoOnlyOwnChange = true })
}

func holds(t *testing.T, s *Store, name string, state any) {
	t.Helper()
	if err := s.Check(name, state); err != nil {
		t.Fatalf("Check(%s) error = %v, want it approved", name, err)
	}
}

func absent(t *testing.T, s *Store, name string) {
	t.Helper()
	if err := s.Check(name, exampleState); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("Check(%s) error = %v, want ErrNotApproved", name, err)
	}
}

func TestOwnUndoOfRevokeKeepsForeignApproval(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "one", exampleState)
	approve(t, s, a, "two", exampleState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, a, "three", otherState)
	if err := undo(); err != nil {
		t.Fatalf("Undo() error = %v", err)
	}
	holds(t, s, "one", exampleState)
	holds(t, s, "two", exampleState)
	holds(t, s, "three", otherState)
}

func TestOwnUndoOfMoveCopyAndRename(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "one", exampleState)
	untouched, _ := s.Approvals()

	undo, err := s.Move("one", "two")
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, a, "three", otherState)
	if err := undo(); err != nil {
		t.Fatalf("Undo() of Move error = %v", err)
	}
	holds(t, s, "one", exampleState)
	holds(t, s, "three", otherState)
	absent(t, s, "two")

	undo, err = s.Copy("one", "copy", "tag-1")
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, a, "four", otherState)
	if err := undo(); err != nil {
		t.Fatalf("Undo() of Copy error = %v", err)
	}
	got, _ := s.Approvals()
	if got["one"].Tag != "" || got["one"].Fingerprint != untouched["one"].Fingerprint {
		t.Fatalf("source after Undo() = %+v, want the tag reset", got["one"])
	}
	absent(t, s, "copy")
	holds(t, s, "four", otherState)

	approve(t, s, a, "alpha", renameBase)
	next := renamed(func(*renameState) {})
	undo, err = s.Rename(ownName, renameItem("alpha", renameBase, next))
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, a, "five", otherState)
	if err := undo(); err != nil {
		t.Fatalf("Undo() of Rename error = %v", err)
	}
	holds(t, s, "alpha", renameBase)
	holds(t, s, "five", otherState)
	if err := s.Check("alpha", next); !errors.Is(err, ErrDeviates) {
		t.Fatalf("Check(alpha, renamed) error = %v, want ErrDeviates", err)
	}
}

func TestOwnUndoKeepsNameChangedByAnotherProcess(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "one", exampleState)
	approve(t, s, a, "two", exampleState)
	_, undo, err := s.Revoke("one", "two")
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, a, "one", otherState)
	if err := undo(); err != nil {
		t.Fatalf("Undo() error = %v", err)
	}
	holds(t, s, "one", otherState)
	holds(t, s, "two", exampleState)
}

func TestOwnUndoComparesTheTag(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	approve(t, s, admin(t, v), "src", exampleState)
	undo, err := s.Copy("src", "dst", "tag-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Copy("src", "other", "tag-2"); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Approvals()
	if got["src"].Tag != "tag-2" || got["other"].Tag != "tag-2" {
		t.Fatalf("Approvals() = %+v, want the foreign tag kept", got)
	}
	absent(t, s, "dst")
}

func TestOwnUndoWithNothingToUndoWritesNothing(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	approve(t, s, admin(t, v), "one", exampleState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, admin(t, v), "one", otherState)
	foreign := sealedBytes(t, v)
	if err := undo(); err != nil {
		t.Fatalf("Undo() with nothing to undo error = %v", err)
	}
	if !bytes.Equal(foreign, sealedBytes(t, v)) {
		t.Fatal("Undo() with nothing to undo wrote the file")
	}
	if err := undo(); !errors.Is(err, ErrModified) {
		t.Fatalf("second Undo() error = %v, want ErrModified", err)
	}
	if !bytes.Equal(foreign, sealedBytes(t, v)) {
		t.Fatal("second Undo() wrote the file")
	}
}

func TestOwnUndoTwiceFailsWithErrModified(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	approve(t, s, admin(t, v), "one", exampleState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	restored := sealedBytes(t, v)
	if err := undo(); !errors.Is(err, ErrModified) {
		t.Fatalf("second Undo() error = %v, want ErrModified", err)
	}
	if !bytes.Equal(restored, sealedBytes(t, v)) {
		t.Fatal("second Undo() wrote the file")
	}
	// Revoked again by someone else, the spent Undo still does not bring it back.
	if _, _, err := s.Revoke("one"); err != nil {
		t.Fatal(err)
	}
	if err := undo(); !errors.Is(err, ErrModified) {
		t.Fatalf("Undo() after a new revoke error = %v, want ErrModified", err)
	}
	absent(t, s, "one")
}

func TestOwnUndoIgnoresRenewalOfFingerprintsByAnotherWrite(t *testing.T) {
	v, _ := encryptedVault(t)
	s := storeWith(t, v, func(o *Options) { withPrevious(o); o.UndoOnlyOwnChange = true })
	a := admin(t, v)
	approve(t, s, a, "one", exampleState)
	approve(t, s, a, "two", otherState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	// Another writer with the previous label leaves "two" with the same content and an old fingerprint.
	two, _ := s.Approvals()
	old := two["two"]
	old.Fingerprint = labelFingerprint(t, previousFingerprintLabel, otherState)
	body, err := json.Marshal(map[string]Approval{"two": old})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, v, signed(t, v, testMACLabel, fileSchema, string(body)))
	if err := undo(); err != nil {
		t.Fatalf("Undo() error = %v", err)
	}
	holds(t, s, "one", exampleState)
	holds(t, s, "two", otherState)
	if got, _ := s.Approvals(); got["two"].Fingerprint != labelFingerprint(t, testFingerprintLabel, otherState) {
		t.Fatal("Undo() did not write the current label")
	}
}

func TestOwnUndoCannotTellARestoredStateFromItsOwn(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "one", exampleState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	// Someone approves and revokes again: the file holds what the own Revoke left, so the earlier approval
	// returns.
	approve(t, s, a, "one", otherState)
	if _, _, err := s.Revoke("one"); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	holds(t, s, "one", exampleState)
}

func TestOwnUndoRefusesDamagedFile(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	approve(t, s, admin(t, v), "one", exampleState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	bad := `{"example":{"fingerprint":"00","state":{},"approved":"2030-01-02T03:04:05Z"}}`
	cases := map[string]func(){
		"inconsistent fingerprint": func() { writeFile(t, v, signed(t, v, testMACLabel, fileSchema, bad)) },
		"wrong check value": func() {
			writeFile(t, v, signed(t, v, "another label", fileSchema, `{}`))
		},
		"not json": func() {
			if err := v.WriteSealed(testFile, []byte("not json")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			damage()
			before := sealedBytes(t, v)
			if err := undo(); err == nil {
				t.Fatal("Undo() of a damaged file succeeded")
			}
			if !bytes.Equal(before, sealedBytes(t, v)) {
				t.Fatal("a refused Undo() wrote the file")
			}
		})
	}
}

func TestOwnUndoSealsLikeEveryChange(t *testing.T) {
	v, _ := encryptedVault(t)
	s := ownStore(t, v)
	approve(t, s, admin(t, v), "one", exampleState)
	_, undo, err := s.Revoke("one")
	if err != nil {
		t.Fatal(err)
	}
	approve(t, s, admin(t, v), "three", otherState)
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Approvals(); err != nil || len(got) != 2 {
		t.Fatalf("Approvals() = %v, %v, want a verified file of two", got, err)
	}
}

package approval

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"
)

func approveTagged(t *testing.T, s *Store, a Admin, name, tag string, state any) {
	t.Helper()
	if err := s.Approve(a, Item{Name: name, State: state, Shown: fingerprint(t, state), Tag: tag}); err != nil {
		t.Fatalf("Approve(%s) error = %v", name, err)
	}
}

func schemaOf(t *testing.T, v *vault.Vault) int {
	t.Helper()
	var file approvalsFile
	if err := json.Unmarshal(sealedBytes(t, v), &file); err != nil {
		t.Fatal(err)
	}
	return file.Schema
}

func TestTagIsOutsideFingerprintAndCheck(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "plain", exampleState)
	approveTagged(t, s, a, "tagged", "tag-1", exampleState)
	got, err := s.Approvals()
	if err != nil {
		t.Fatal(err)
	}
	if got["tagged"].Tag != "tag-1" || got["plain"].Tag != "" || got["tagged"].Fingerprint != got["plain"].Fingerprint {
		t.Fatalf("Approvals() = %+v, want a tag and an equal fingerprint", got)
	}
	if err := s.Check("tagged", exampleState); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if d, err := s.Compare("tagged", exampleState); d != nil || err != nil {
		t.Fatalf("Compare() = %v, %v, want nil", d, err)
	}
	// Approving again without a tag removes it.
	approve(t, s, a, "tagged", exampleState)
	if got, _ = s.Approvals(); got["tagged"].Tag != "" {
		t.Fatalf("Approve() without a tag kept %q", got["tagged"].Tag)
	}
}

func TestTagIsWrittenOnlyInSchema2(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "plain", exampleState)
	if schemaOf(t, v) != 1 {
		t.Fatal("a file without tags is not schema 1")
	}
	approveTagged(t, s, a, "tagged", "tag-1", exampleState)
	if schemaOf(t, v) != 2 {
		t.Fatal("a file with a tag is not schema 2")
	}
	if _, err := s.Approvals(); err != nil {
		t.Fatalf("Approvals() of schema 2 error = %v", err)
	}
	if _, _, err := s.Revoke("tagged"); err != nil {
		t.Fatal(err)
	}
	if schemaOf(t, v) != 1 {
		t.Fatal("a file whose last tag is gone is not schema 1 again")
	}
}

// legacyFile is a schema 1 file as an earlier kit wrote it, byte for byte.
func legacyFile(t *testing.T, v *vault.Vault) []byte {
	t.Helper()
	state := `{"endpoint":"https://api.example.test","effects":["read"],"secret_id":"id-1"}`
	body := fmt.Sprintf(`{"example":{"fingerprint":%q,"state":%s,"approved":"2030-01-02T03:04:05Z"}}`,
		fingerprint(t, json.RawMessage(state)), state)
	file := signed(t, v, testMACLabel, 1, body)
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, v, file)
	return data
}

func TestFileWithoutTagStaysByteIdentical(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	legacy := legacyFile(t, v)
	approvals, err := s.Approvals()
	if err != nil || len(approvals) != 1 {
		t.Fatalf("Approvals() = %v, %v", approvals, err)
	}
	// Writing the same approvals again yields the exact bytes of the earlier kit.
	if err := s.Adopt(admin(t, v), approvals); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(legacy, sealedBytes(t, v)) {
		t.Fatalf("rewritten file differs:\n%s\n%s", legacy, sealedBytes(t, v))
	}
}

func TestTagInSchema1IsDamagedAndSchema3Unsupported(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	state := `{"endpoint":"https://api.example.test","effects":["read"],"secret_id":"id-1"}`
	body := fmt.Sprintf(`{"example":{"fingerprint":%q,"state":%s,"approved":"2030-01-02T03:04:05Z","tag":"tag-1"}}`,
		fingerprint(t, json.RawMessage(state)), state)
	for schema, want := range map[int]error{1: vault.ErrDamaged, 3: vault.ErrUnsupportedSchema} {
		writeFile(t, v, signed(t, v, testMACLabel, schema, body))
		if _, err := s.Approvals(); !errors.Is(err, want) {
			t.Fatalf("schema %d: Approvals() error = %v, want %v", schema, err, want)
		}
	}
	writeFile(t, v, signed(t, v, testMACLabel, 2, body))
	got, err := s.Approvals()
	if err != nil || got["example"].Tag != "tag-1" {
		t.Fatalf("schema 2: Approvals() = %v, %v", got, err)
	}
	// The tag is covered by the check value: changing it without re-signing is refused.
	forged := signed(t, v, testMACLabel, 2, body)
	forged.Approvals = json.RawMessage(bytes.Replace([]byte(body), []byte("tag-1"), []byte("tag-2"), 1))
	writeFile(t, v, forged)
	if _, err := s.Approvals(); !errors.Is(err, vault.ErrMACMismatch) {
		t.Fatalf("forged tag: Approvals() error = %v, want ErrMACMismatch", err)
	}
}

func TestMoveRenameAdoptDelegatedHandleTag(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	a := admin(t, v)
	approveTagged(t, s, a, "old", "tag-1", renameBase)
	if _, err := s.Move("old", "moved"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Approvals()
	if got["moved"].Tag != "tag-1" {
		t.Fatalf("Move() tag = %q", got["moved"].Tag)
	}
	next := renamed(func(*renameState) {})
	item := renameItem("moved", renameBase, next)
	if _, err := s.Rename(ownName, item); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Approvals(); got["moved"].Tag != "tag-1" {
		t.Fatalf("Rename() tag = %q, want it kept", got["moved"].Tag)
	}
	approveTagged(t, s, a, "second", "tag-1", renameBase)
	item = renameItem("second", renameBase, next)
	item.NewName, item.Tag = "again", "tag-2"
	if _, err := s.Rename(ownName, item); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Approvals(); got["again"].Tag != "tag-2" {
		t.Fatalf("RenameItem.Tag = %q, want tag-2", got["again"].Tag)
	}
	adopted := got["again"]
	if err := s.Adopt(a, map[string]Approval{"adopted": adopted}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Approvals(); got["adopted"].Tag != "tag-2" {
		t.Fatalf("Adopt() tag = %q", got["adopted"].Tag)
	}
	fixedClock(t)
	p := DelegatedProof{Vault: v, Unlimited: true, Covers: coversAll}
	if err := s.ApproveDelegated(p, Item{Name: "delegated", State: exampleState, Shown: fingerprint(t, exampleState),
		Tag: "tag-3"}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Approvals(); got["delegated"].Tag != "tag-3" {
		t.Fatalf("ApproveDelegated() tag = %q", got["delegated"].Tag)
	}
}

func TestCopy(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "src", exampleState)
	was, _ := s.Approvals()
	undo, err := s.Copy("src", "dst", "tag-1")
	if err != nil || undo == nil {
		t.Fatalf("Copy() = %v, %v", undo != nil, err)
	}
	got, _ := s.Approvals()
	if len(got) != 2 || got["src"].Tag != "tag-1" || got["dst"].Tag != "tag-1" ||
		got["dst"].Fingerprint != was["src"].Fingerprint || !got["dst"].Approved.Equal(was["src"].Approved) ||
		string(got["dst"].State) != string(was["src"].State) {
		t.Fatalf("Approvals() = %+v, want source kept and a tagged copy", got)
	}
	if err := s.Check("dst", exampleState); err != nil {
		t.Fatalf("Check(dst) error = %v", err)
	}
	// The same tag replaces the copy.
	if _, err := s.Copy("src", "dst", "tag-1"); err != nil {
		t.Fatalf("Copy() onto a copy with the same tag error = %v", err)
	}
}

func TestCopyReplacesOnlyTargetWithSameTag(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "src", exampleState)
	approve(t, s, a, "untagged", otherState)
	approveTagged(t, s, a, "foreign", "tag-other", otherState)
	approveTagged(t, s, a, "mine", "tag-1", otherState)
	start := sealedBytes(t, v)
	for _, target := range []string{"untagged", "foreign"} {
		if undo, err := s.Copy("src", target, "tag-1"); !errors.Is(err, ErrExists) || undo != nil {
			t.Fatalf("Copy() onto %s error = %v, want ErrExists", target, err)
		}
	}
	if undo, err := s.Copy("src", "src", "tag-1"); !errors.Is(err, ErrExists) || undo != nil {
		t.Fatalf("Copy() onto an untagged source error = %v, want ErrExists", err)
	}
	if _, err := s.Copy("absent", "new", "tag-1"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("Copy() of a missing source error = %v, want ErrNotApproved", err)
	}
	for _, args := range [][3]string{{"", "x", "t"}, {"src", "", "t"}, {"src", "untagged", ""}, {"src", "src", ""}} {
		if _, err := s.Copy(args[0], args[1], args[2]); err == nil {
			t.Fatalf("Copy(%q) succeeded", args)
		}
	}
	if !bytes.Equal(start, sealedBytes(t, v)) {
		t.Fatal("a refused Copy() wrote the file")
	}
	if _, err := s.Copy("src", "mine", "tag-1"); err != nil {
		t.Fatalf("Copy() onto the same tag error = %v", err)
	}
	got, _ := s.Approvals()
	if err := s.Check("mine", exampleState); err != nil || got["mine"].Tag != "tag-1" || got["src"].Tag != "tag-1" {
		t.Fatalf("Check(mine) = %v, approvals %+v, want the replaced copy and a tagged source", err, got)
	}
	// Copying onto itself with its own tag writes nothing.
	before := sealedBytes(t, v)
	if undo, err := s.Copy("src", "src", "tag-1"); err != nil || undo != nil || !bytes.Equal(before, sealedBytes(t, v)) {
		t.Fatalf("Copy() onto itself = %v, %v", undo != nil, err)
	}
}

func TestCopyUndoRestoresReplacedBytes(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	a := admin(t, v)
	approve(t, s, a, "src", exampleState)
	approveTagged(t, s, a, "mine", "tag-1", otherState)
	before := sealedBytes(t, v)
	undo, err := s.Copy("src", "mine", "tag-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil || !bytes.Equal(before, sealedBytes(t, v)) {
		t.Fatalf("Undo() = %v, bytes restored %v", err, bytes.Equal(before, sealedBytes(t, v)))
	}
	if err := undo(); !errors.Is(err, ErrModified) {
		t.Fatalf("second Undo() error = %v, want ErrModified", err)
	}
}

func TestCopyNeedsNoAdminAndRefusesDamagedFile(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	approve(t, s, admin(t, v), "src", exampleState)
	if _, err := s.Copy("src", "dst", "tag-1"); err != nil {
		t.Fatalf("Copy() error = %v", err)
	}
	if err := v.WriteSealed(testFile, []byte("not json")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Copy("src", "dst2", "tag-1"); !errors.Is(err, vault.ErrDamaged) {
		t.Fatalf("Copy() of a damaged file error = %v, want ErrDamaged", err)
	}
}

func TestCopyWithoutTag(t *testing.T) {
	v, _ := encryptedVault(t)
	s := newStore(t, v)
	approveTagged(t, s, admin(t, v), "src", "tag-1", exampleState)
	if _, err := s.Copy("src", "dst", ""); err != nil {
		t.Fatalf("Copy() without a tag error = %v", err)
	}
	got, _ := s.Approvals()
	if got["src"].Tag != "" || got["dst"].Tag != "" {
		t.Fatalf("approvals %+v, want both without a tag", got)
	}
	if err := s.Check("dst", exampleState); err != nil {
		t.Fatalf("Check(dst) error = %v", err)
	}
	if undo, err := s.Copy("src", "dst", ""); !errors.Is(err, ErrExists) || undo != nil {
		t.Fatalf("Copy() onto an untagged copy error = %v, want ErrExists", err)
	}
}

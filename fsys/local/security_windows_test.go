package local

import (
	"errors"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
)

const (
	everyone  = "S-1-1-0"
	anonymous = "S-1-5-7"
	system    = "S-1-5-18"
	admins    = "S-1-5-32-544"
)

// guarded is a file in an empty folder that can go at the end whatever a test does to the rights in it.
func guarded(t *testing.T) (files *FS, file, at string) {
	t.Helper()
	files, dir := place(t)
	t.Cleanup(func() {
		if out, err := exec.Command("icacls", fsys.Native("", dir), "/reset", "/T", "/C", "/Q").CombinedOutput(); err != nil {
			t.Logf("icacls: %v\n%s", err, out)
		}
	})
	file = dir + "/file"
	must(t, files.Create(t.Context(), file, 0o644, strings.NewReader("x")))
	return files, file, fsys.Native("", file)
}

func security(t *testing.T, files *FS, name string) fsys.Security {
	t.Helper()
	s, err := files.Security(t.Context(), name)
	must(t, err)
	return s
}

// setList writes a list in the notation of Windows.
func setList(t *testing.T, at, text string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(text)
	must(t, err)
	list, _, err := sd.DACL()
	must(t, err)
	must(t, windows.SetNamedSecurityInfo(at, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil))
}

// TestSecurityKeepsOddEntries adds an entry beside one with a condition and others with odd rights, as Windows shows them.
func TestSecurityKeepsOddEntries(t *testing.T) {
	files, file, at := guarded(t)
	setList(t, at, `D:P(D;;CCDC;;;AN)(A;;FA;;;OW)(A;;FA;;;BA)(XA;;FR;;;WD;(@User.Title=="PM"))(A;;0x100081;;;AU)`)
	before := rights(t, at)
	was := security(t, files, file)
	if entries, err := winacl.Entries(was); err != nil || len(entries) != 5 || !entries[3].Other || entries[3].SID != everyone || entries[4].Level() != winacl.Special {
		t.Fatalf("got %+v, %v", entries, err)
	}
	now, err := winacl.Change{Add: []winacl.Entry{{SID: system, Mask: winacl.Read.Mask(false)}, {SID: system, Deny: true, Mask: 0x40}}}.Of(was, nil)
	must(t, err)
	must(t, files.SetSecurity(t.Context(), file, was, now))
	got, added := rights(t, at), regexp.MustCompile(`\([AD];;[^;]*;;;SY\)`)
	_, old, _ := strings.Cut(before, "(")
	if _, left, _ := strings.Cut(added.ReplaceAllString(got, ""), "("); left != old || len(added.FindAllString(got, -1)) != 2 {
		t.Errorf("the rights are\n%s, before\n%s", got, before)
	}
	must(t, files.SetSecurity(t.Context(), file, now, was))
	if got := security(t, files, file); !slices.Equal(got.ACL, was.ACL) || got.AutoInherited != was.AutoInherited || !got.Protected {
		t.Errorf("got %+v, want %+v", got, was)
	}
}

// TestSecurityWithoutAList tells a list without entries from none.
func TestSecurityWithoutAList(t *testing.T) {
	files, file, at := guarded(t)
	must(t, windows.SetNamedSecurityInfo(at, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, nil, nil))
	open := security(t, files, file)
	if !open.Open || open.ACL != nil {
		t.Fatalf("got %+v", open)
	}
	closed := open
	closed.Open, closed.ACL = false, []byte{2, 0, 8, 0, 0, 0, 0, 0}
	must(t, files.SetSecurity(t.Context(), file, open, closed))
	if got := security(t, files, file); got.Open || !winacl.Same(got, closed) {
		t.Errorf("got %+v", got)
	}
	if _, err := files.Open(t.Context(), file); !errors.Is(err, fsys.ErrPermission) {
		t.Errorf("a file closed to all opens: %v", err)
	}
	must(t, files.SetSecurity(t.Context(), file, closed, open))
	if got := security(t, files, file); !got.Open {
		t.Errorf("got %+v", got)
	}
}

// TestSecurityTellsAccess compares what winacl says the user may do with what Windows lets the user do. Every list leaves
// the owner the right to set the next one.
func TestSecurityTellsAccess(t *testing.T) {
	files, file, at := guarded(t)
	who, err := files.Identity(t.Context())
	must(t, err)
	for _, list := range []string{
		"D:P", "D:P(A;;FR;;;WD)", "D:P(D;;CC;;;WD)(A;;FA;;;WD)", "D:P(A;;FA;;;BA)", "D:P(A;;FRWD;;;OW)(A;;0x100002;;;AU)", "D:P(A;;FA;;;" + who.User + ")", "D:P(D;;DC;;;BA)(A;;0x1301bf;;;WD)",
	} {
		setList(t, at, list)
		may := winacl.Access(who, security(t, files, file))
		for _, right := range []uint32{windows.FILE_READ_DATA, windows.FILE_WRITE_DATA, windows.FILE_APPEND_DATA, windows.WRITE_DAC} {
			path, err := native(file)
			must(t, err)
			h, err := openSecurity(path, right)
			if err == nil {
				must(t, windows.CloseHandle(h))
			}
			if (err == nil) != (may&right != 0) {
				t.Errorf("%s: the right %x: %v, want one of %x", list, right, err, may)
			}
		}
	}
}

func TestSecurityOwner(t *testing.T) {
	files, file, _ := guarded(t)
	who, err := files.Identity(t.Context())
	must(t, err)
	was := security(t, files, file)
	give := func(to string) error {
		now := was
		now.Owner = to
		if err := files.SetSecurity(t.Context(), file, was, now); err != nil {
			return err
		}
		if got := security(t, files, file); got.Owner != to || !winacl.SameList(got, was) {
			t.Errorf("got %+v, want the owner %s", got, to)
		}
		return files.SetSecurity(t.Context(), file, now, was)
	}
	must(t, give(who.User))
	// Only an administrator with all rights gives an entry to somebody else.
	err = give(system)
	if elevated := windows.GetCurrentProcessToken().IsElevated(); elevated && err != nil || !elevated && !errors.Is(err, fsys.ErrPermission) {
		t.Errorf("elevated %v: %v", elevated, err)
	}
	if got := security(t, files, file); !winacl.Same(got, was) {
		t.Errorf("got %+v, want %+v", got, was)
	}
}

// TestSecurityOfADrive changes nothing, even if the drive were taken for an entry.
func TestSecurityOfADrive(t *testing.T) {
	files, dir := place(t)
	volume, _, _ := fsys.Volume(dir)
	was := security(t, files, "/"+volume)
	if !was.Folder || was.Link {
		t.Errorf("got %+v", was)
	}
	if err := files.SetSecurity(t.Context(), "/"+volume, was, was); !errors.Is(err, fsys.ErrOnlyDrives) {
		t.Errorf("got %v", err)
	}
	if _, err := files.Security(t.Context(), "/"); !errors.Is(err, fsys.ErrOnlyDrives) {
		t.Errorf("got %v", err)
	}
}

// TestSecurityInSteps has a user who may only do one thing at a time, and one whom the last step is refused.
func TestSecurityInSteps(t *testing.T) {
	was := fsys.Security{Owner: system, ACL: []byte{2, 0, 8, 0, 0, 0, 0, 0}}
	now := fsys.Security{Owner: admins, Open: true, Attributes: fsys.HiddenEntry}
	for _, refuse := range []bool{false, true} {
		present, steps := was, 0
		err := setSecurity(was, now, func(from, to fsys.Security) error {
			changes := 0
			for _, differs := range []bool{from.Owner != to.Owner, !winacl.SameList(from, to), from.Attributes != to.Attributes} {
				if differs {
					changes++
				}
			}
			if changes > 1 || refuse && to.Attributes != 0 {
				return windows.ERROR_ACCESS_DENIED
			}
			if !winacl.Same(present, from) {
				t.Errorf("a step from %+v at %+v", from, present)
			}
			present = to
			steps++
			return nil
		})
		want, count := now, 3
		if refuse {
			want, count = was, 4
		}
		if (err != nil) != refuse || !winacl.Same(present, want) || steps != count {
			t.Errorf("after %d steps it is %+v, %v", steps, present, err)
		}
	}
}

func TestAccountNames(t *testing.T) {
	files, _ := place(t)
	// What the group is called depends on the language of Windows.
	got, err := files.Accounts(t.Context(), []string{admins})
	must(t, err)
	_, short, ok := strings.Cut(got[0].Name, `\`)
	again, err := files.Accounts(t.Context(), []string{short, got[0].Name, "s-1-5-32-544"})
	must(t, err)
	if !ok || again[0] != got[0] || again[1] != got[0] || again[2] != got[0] {
		t.Errorf("got %+v and %+v", got, again)
	}
}

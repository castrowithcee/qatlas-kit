package trash

import (
	"context"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// user is who works on a host.
type user struct {
	known bool
	uid   int
	// data is XDG_DATA_HOME, and zone the one of the host, nil where it does not say.
	data string
	zone *time.Location
}

func ask(ctx context.Context, files fsys.FS) user {
	var out strings.Builder
	if !files.Can(fsys.CanRun) {
		return user{}
	}
	code, err := files.Run(ctx, fsys.Command{Args: []string{"sh", "-c", `id -u; date +%z; echo "$XDG_DATA_HOME"`}, Stdout: &out})
	lines := strings.SplitN(out.String(), "\n", 3)
	if err != nil || code != 0 || len(lines) < 3 {
		return user{}
	}
	uid, err := strconv.Atoi(lines[0])
	if err != nil {
		return user{}
	}
	who := user{known: true, uid: uid, data: strings.TrimSuffix(lines[2], "\n")}
	if at, err := time.Parse("-0700", lines[1]); err == nil {
		_, offset := at.Zone()
		who.zone = time.FixedZone("", offset)
	}
	return who
}

// maxText bounds what is read of a file of the host.
const maxText = 4 << 20

func read(ctx context.Context, files fsys.FS, name string, limit int64) (string, error) {
	f, err := files.Open(ctx, name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	// The size of a file in /proc says nothing.
	text, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(ctx, f), 0, limit))
	return string(text), err
}

func homeOfRoot(ctx context.Context, files fsys.FS) (string, error) {
	text, err := read(ctx, files, "/etc/passwd", maxText)
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(text) {
		if fields := strings.Split(line, ":"); len(fields) > 5 && fields[2] == "0" && path.IsAbs(fields[5]) {
			return path.Clean(fields[5]), nil
		}
	}
	return "/root", nil
}

// kernelTypes are file systems without files of people. Looking into one of type autofs would mount it.
var kernelTypes = []string{"autofs", "binfmt_misc", "bpf", "cgroup", "cgroup2", "configfs", "debugfs", "devpts", "devtmpfs", "efivarfs", "fusectl",
	"hugetlbfs", "mqueue", "nsfs", "proc", "pstore", "rpc_pipefs", "securityfs", "selinuxfs", "squashfs", "sysfs", "tracefs"}

// mounts returns the roots of the file systems of a host.
func mounts(ctx context.Context, files fsys.FS, mac bool) ([]string, error) {
	if mac {
		var out strings.Builder
		if _, err := files.Run(ctx, fsys.Command{Args: []string{"df", "-P"}, Stdout: &out}); err != nil {
			return nil, err
		}
		return mountsOfDF(out.String()), nil
	}
	text, err := read(ctx, files, "/proc/self/mounts", maxText)
	if err != nil {
		return nil, err
	}
	return mountsOfProc(text), nil
}

var octal = regexp.MustCompile(`\\[0-7]{3}`)

func mountsOfProc(text string) []string {
	var out []string
	for line := range strings.Lines(text) {
		fields := strings.Split(line, " ")
		if len(fields) < 3 || slices.Contains(kernelTypes, fields[2]) {
			continue
		}
		out = append(out, octal.ReplaceAllStringFunc(fields[1], func(code string) string {
			n, _ := strconv.ParseUint(code[1:], 8, 8)
			return string([]byte{byte(n)})
		}))
	}
	return out
}

// used ends what df writes before the root of a file system. Its first column may hold spaces.
var used = regexp.MustCompile(`\s(?:\d+%|-)\s+/`)

func mountsOfDF(text string) []string {
	var out []string
	for line := range strings.Lines(text) {
		if at := used.FindStringIndex(line); at != nil {
			out = append(out, strings.TrimSuffix(line[at[1]-1:], "\n"))
		}
	}
	return out
}

// topOf is the root of the file system that holds name, or "".
func topOf(tops []string, name string) string {
	best := ""
	for _, top := range tops {
		if within(name, top) && len(top) > len(best) {
			best = top
		}
	}
	return best
}

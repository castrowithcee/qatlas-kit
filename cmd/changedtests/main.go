package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxFuncs bounds the run time of the repeated tests; the rest is reported and skipped.
const maxFuncs = 40

// span is an inclusive range of lines in the new version of a file.
type span struct{ from, to int }

var hunkHeader = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// parseDiff reads the output of `git diff -U0` into the changed line spans per new file path.
func parseDiff(diff string) map[string][]span {
	spans := map[string][]span{}
	file := ""
	for _, line := range strings.Split(diff, "\n") {
		if p, ok := strings.CutPrefix(line, "+++ b/"); ok {
			file = p
			continue
		}
		m := hunkHeader.FindStringSubmatch(line)
		if m == nil || file == "" {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		if n == 0 {
			// Pure deletion: the lines on both sides of the cut count as changed.
			spans[file] = append(spans[file], span{start, start + 1})
			continue
		}
		spans[file] = append(spans[file], span{start, start + n - 1})
	}
	return spans
}

// changedTests returns the names of the Test functions of src that overlap a span.
func changedTests(name string, src []byte, spans []span) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || !isTestName(fd.Name.Name) {
			continue
		}
		from, to := fset.Position(fd.Pos()).Line, fset.Position(fd.End()).Line
		for _, s := range spans {
			if s.from <= to && s.to >= from {
				names = append(names, fd.Name.Name)
				break
			}
		}
	}
	return names, nil
}

// isTestName follows go test: the prefix Test, then no lower-case letter.
func isTestName(n string) bool {
	rest, ok := strings.CutPrefix(n, "Test")
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(r)
}

// collect maps each package directory to its changed test functions. Files that no longer exist are skipped.
func collect(root string, spans map[string][]span) (map[string][]string, error) {
	byDir := map[string][]string{}
	for file, sp := range spans {
		if !strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		names, err := changedTests(file, src, sp)
		if err != nil {
			return nil, err
		}
		dir := "./" + filepath.ToSlash(filepath.Dir(file))
		if dir == "./." {
			dir = "."
		}
		byDir[dir] = append(byDir[dir], names...)
	}
	return byDir, nil
}

// format renders at most limit functions, packages and names sorted, and reports how many were left out.
func format(byDir map[string][]string, limit int) (lines []string, skipped int) {
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	left := limit
	for _, d := range dirs {
		names := byDir[d]
		sort.Strings(names)
		if len(names) > left {
			skipped += len(names) - left
			names = names[:left]
		}
		left -= len(names)
		if len(names) > 0 {
			lines = append(lines, d+"\t"+strings.Join(names, "|"))
		}
	}
	return lines, skipped
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: changedtests <base>")
		os.Exit(2)
	}
	lines, skipped, err := run(".", os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "changedtests:", err)
		os.Exit(1)
	}
	if skipped > 0 {
		fmt.Fprintf(os.Stderr, "changedtests: more than %d changed test functions, %d are not repeated\n", maxFuncs, skipped)
	}
	for _, l := range lines {
		fmt.Println(l)
	}
}

// run diffs the module in root against base and returns the output lines.
func run(root, base string) (lines []string, skipped int, err error) {
	cmd := exec.Command("git", "diff", "-U0", "--no-renames", "--diff-filter=d", base, "--", "*_test.go")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, 0, fmt.Errorf("git diff: %w", err)
	}
	byDir, err := collect(root, parseDiff(string(out)))
	if err != nil {
		return nil, 0, err
	}
	lines, skipped = format(byDir, maxFuncs)
	return lines, skipped, nil
}

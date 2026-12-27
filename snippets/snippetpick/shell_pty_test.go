package snippetpick

import (
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/ptytest"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	helperEnv  = "SNIPPETPICK_HELPER"
	helperWait = 15 * time.Second
	ptyColumns = 80
	ptyRows    = 24
)

// TestShellHelperProcess is the program the terminal tests start: it writes two rows, runs Shell under them and
// reports what it returned. It does nothing in a normal run.
func TestShellHelperProcess(t *testing.T) {
	dir := os.Getenv(helperEnv)
	if dir == "" {
		return
	}
	folder, err := snippetsync.New(dir)
	if err != nil {
		os.Exit(2)
	}
	list, err := snippetlist.New(folder)
	if err != nil {
		os.Exit(2)
	}
	environ := os.Environ()
	set, err := tui.NewThemeSet(nil)
	if err != nil {
		os.Exit(2)
	}
	styles, _ := set.Resolve(tui.ThemeTerminal, tui.DetectColorProfile(os.Stdout, environ), tui.CharsetASCII, nil)
	keys := keymap(t, tui.CharsetASCII)
	text, err := tui.NewTranslator(i18n.English, Catalog(), keys)
	if err != nil {
		os.Exit(2)
	}
	os.Stdout.WriteString("above one\r\nabove two\r\n")
	spec := ShellSpec{Spec: Spec{Keys: exampleKeys(), List: list, Entries: sampleEntries, Filter: os.Getenv(helperEnv + "_FILTER")}, Styles: styles}
	line, chosen, err := Shell(os.Stdin, os.Stdout, environ, spec, keys, text)
	switch {
	case err != nil:
		os.Stdout.WriteString("FAILED " + err.Error() + "\r\n")
		os.Exit(1)
	case chosen:
		os.Stdout.WriteString("RESULT[" + line + "]\r\n")
	default:
		os.Stdout.WriteString("CANCELLED\r\n")
	}
	os.Exit(0)
}

// startShell runs the helper at a pseudo-terminal of 80 by 24 cells.
func startShell(t *testing.T, filter string) *ptytest.Terminal {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the pseudo console of Windows renders the screen itself, so its output differs")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	_, dir := folderOf(t, sample(), nil)
	term, err := ptytest.Start(ptytest.Command{Path: self, Args: []string{"-test.run=^TestShellHelperProcess$"},
		Env:  []string{helperEnv + "=" + dir, helperEnv + "_FILTER=" + filter, "TERM=xterm-256color", "NO_COLOR=1", "LANG=C.UTF-8"},
		Size: ptytest.Size{Columns: ptyColumns, Rows: ptyRows}})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return term
}

func onScreen(output, text string) bool {
	return strings.Contains(strings.Join(screen(output, ptyColumns, ptyRows), "\n"), text)
}

func expect(t *testing.T, term *ptytest.Terminal, text string) {
	t.Helper()
	if err := term.WaitFor(helperWait, func(out string) bool { return onScreen(out, text) }); err != nil {
		t.Fatalf("waiting for %q: %v\n%s", text, err, strings.Join(screen(term.Output(), ptyColumns, ptyRows), "\n"))
	}
}

func typeInto(t *testing.T, term *ptytest.Terminal, input string) {
	t.Helper()
	if _, err := term.Write([]byte(input)); err != nil {
		t.Fatal(err)
	}
}

func rows(term *ptytest.Terminal) []string {
	var out []string
	for _, l := range screen(term.Output(), ptyColumns, ptyRows) {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// The list stands under what the program wrote, the start filter narrows it, and a cancel takes the list away and
// leaves the rows above as they were, with nothing returned.
func TestShellPtyKeepsTheScreenAboveAndCancelReturnsNothing(t *testing.T) {
	term := startShell(t, "files")
	expect(t, term, "enter open")
	lines := screen(term.Output(), ptyColumns, ptyRows)
	if lines[0] != "above one" || lines[1] != "above two" || !strings.HasPrefix(lines[2], "files") {
		t.Fatalf("the list is not under the rows:\n%s", strings.Join(lines, "\n"))
	}
	if onScreen(term.Output(), "greet") || !onScreen(term.Output(), "copy") {
		t.Fatalf("the start filter does not hold:\n%s", strings.Join(lines, "\n"))
	}
	typeInto(t, term, "\x1b") // clears the filter
	expect(t, term, "greet")
	typeInto(t, term, "\x1b")
	expect(t, term, "CANCELLED")
	if code, err := term.Wait(helperWait); err != nil || code != 0 {
		t.Fatalf("ended with %d, %v", code, err)
	}
	if got := strings.Join(rows(term), "|"); got != "above one|above two|CANCELLED" {
		t.Fatalf("rows left: %q", got)
	}
}

// The finished line stands there before it is returned, can be changed, and goes back only with a second enter.
func TestShellPtyShowsTheLineBeforeItIsReturnedAndTakesChanges(t *testing.T) {
	term := startShell(t, "copy")
	expect(t, term, "enter open")
	typeInto(t, term, "\r") // one hit does not go on by itself, the choice does
	expect(t, term, "Value for target")
	typeInto(t, term, "dest\r")
	expect(t, term, "$ cp 'a.log' 'b.txt' 'dir/c.tmp' 'dest'")
	if onScreen(term.Output(), "RESULT") {
		t.Fatal("returned before the line was taken")
	}
	typeInto(t, term, "X") // at the first {}
	expect(t, term, "$ cp X'a.log'")
	typeInto(t, term, "\r")
	expect(t, term, "RESULT[")
	if code, err := term.Wait(helperWait); err != nil || code != 0 {
		t.Fatalf("ended with %d, %v", code, err)
	}
	got := rows(term)
	want := []string{"above one", "above two", "RESULT[cp X'a.log' 'b.txt' 'dir/c.tmp' 'dest']"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("rows left:\n%s", strings.Join(got, "\n"))
	}
}

// A cancel in the line returns nothing either.
func TestShellPtyCancelInTheLineReturnsNothing(t *testing.T) {
	term := startShell(t, "tail")
	expect(t, term, "enter open")
	typeInto(t, term, "\r")
	expect(t, term, "use line")
	typeInto(t, term, "zz\x1b")
	expect(t, term, "CANCELLED")
	if got := strings.Join(rows(term), "|"); got != "above one|above two|CANCELLED" {
		t.Fatalf("rows left: %q", got)
	}
}

// screen replays the output of the program on a grid of columns by rows cells and returns the lines as a
// person sees them. A screen is drawn as the difference to the last one, so the raw output holds only the
// changed cells. It knows the few sequences the renderer writes (cursor moves, tabs, erase, delete, insert, line insert and delete, reverse index, scroll regions, repeat and backspace); any
// other sequence, such as colours and modes, changes no cell. Every character takes one cell, which holds
// for the ASCII text and the one-cell icons of the program.
func screen(output string, columns, rows int) []string {
	grid := make([][]rune, rows)
	clear := func(row, from, to int) {
		for c := from; c < to && c < columns; c++ {
			grid[row][c] = ' '
		}
	}
	for r := range grid {
		grid[r] = make([]rune, columns)
		clear(r, 0, columns)
	}
	row, col := 0, 0
	top, bottom := 0, rows-1 // the scroll region, set by CSI r
	var last rune
	// scroll moves the lines of the scroll region up or down by one; the line that comes in is empty.
	scroll := func(up bool) {
		if top >= bottom {
			return
		}
		if up {
			copy(grid[top:bottom], grid[top+1:bottom+1])
			grid[bottom] = make([]rune, columns)
			clear(bottom, 0, columns)
		} else {
			copy(grid[top+1:bottom+1], grid[top:bottom])
			grid[top] = make([]rune, columns)
			clear(top, 0, columns)
		}
	}
	// Tab stops sit every 8 columns, the terminal default; a tab never leaves the last column.
	tab := func(forward bool) {
		if forward {
			col = min((col/8+1)*8, columns-1)
		} else {
			col = max((col-1)/8*8, 0)
		}
	}
	put := func(r rune) {
		if row < rows && col < columns {
			grid[row][col] = r
		}
		col++
		last = r
	}
	for i := 0; i < len(output); {
		b := output[i]
		switch {
		case b == '\x1b' && i+1 < len(output) && output[i+1] == '[':
			j := i + 2
			for j < len(output) && (output[j] < 0x40 || output[j] > 0x7e) {
				j++
			}
			if j >= len(output) {
				i = len(output)
				continue
			}
			params, final := output[i+2:j], output[j]
			i = j + 1
			if strings.ContainsAny(params, "?<>=$ ") {
				continue
			}
			var n []int
			for _, p := range strings.Split(params, ";") {
				v, _ := strconv.Atoi(p)
				n = append(n, v)
			}
			arg := func(k, def int) int {
				if k < len(n) && n[k] > 0 {
					return n[k]
				}
				return def
			}
			switch final {
			case 'H', 'f':
				row, col = arg(0, 1)-1, arg(1, 1)-1
			case 'G':
				col = arg(0, 1) - 1
			case 'd':
				row = arg(0, 1) - 1
			case 'A':
				row -= arg(0, 1)
			case 'B':
				row += arg(0, 1)
			case 'C':
				col += arg(0, 1)
			case 'D':
				col -= arg(0, 1)
			case 'K':
				if row < rows {
					switch arg(0, 0) {
					case 0:
						clear(row, col, columns)
					case 1:
						clear(row, 0, col+1)
					default:
						clear(row, 0, columns)
					}
				}
			case 'X':
				if row < rows {
					clear(row, col, col+arg(0, 1))
				}
			case 'J':
				for r := range grid {
					if arg(0, 0) == 2 || r > row {
						clear(r, 0, columns)
					}
				}
				if arg(0, 0) == 0 && row < rows {
					clear(row, col, columns)
				}
			case 'P', '@':
				if row < rows && col < columns {
					k := min(arg(0, 1), columns-col)
					line := grid[row]
					if final == 'P' {
						copy(line[col:], line[col+k:])
						clear(row, columns-k, columns)
					} else {
						copy(line[col+k:], line[col:columns-k])
						clear(row, col, col+k)
					}
				}
			case 'r':
				top, bottom = min(arg(0, 1)-1, rows-1), min(arg(1, rows)-1, rows-1)
				row, col = 0, 0
			case 'S', 'T':
				for k := 0; k < arg(0, 1); k++ {
					scroll(final == 'S')
				}
			case 'L', 'M':
				// Insert or delete lines at the cursor row, inside the scroll region.
				if row >= top && row <= bottom {
					saved := top
					top = row
					for k := 0; k < arg(0, 1); k++ {
						scroll(final == 'M')
					}
					top = saved
				}
			case 'b':
				for k := 0; k < arg(0, 1); k++ {
					put(last)
				}
			case 'I', 'Z':
				for k := 0; k < arg(0, 1); k++ {
					tab(final == 'I')
				}
			}
			row, col = max(row, 0), max(col, 0)
		case b == '\x1b' && i+1 < len(output) && output[i+1] == 'M':
			// Reverse index: up one row, scrolling the region down at its top.
			if row == top {
				scroll(false)
			} else {
				row = max(row-1, 0)
			}
			i += 2
		case b == '\x1b':
			i += 2
		case b == '\r':
			col, i = 0, i+1
		case b == '\n':
			if row == bottom {
				scroll(true)
			} else {
				row++
			}
			i++
		case b == '\b':
			col, i = max(col-1, 0), i+1
		case b == '\t':
			tab(true)
			i++
		case b < 0x20:
			i++
		default:
			r, size := utf8.DecodeRuneInString(output[i:])
			put(r)
			i += size
		}
	}
	lines := make([]string, rows)
	for r := range grid {
		lines[r] = strings.TrimRight(string(grid[r]), " ")
	}
	return lines
}

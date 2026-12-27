package main

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

// snippetsTab is the running demo on the tab Snippets of the settings, with the focus in the page.
type snippetsTab struct {
	t *testing.T
	p *tuitest.Program
}

func openSnippetsTab(t *testing.T) snippetsTab {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	p := startScreen(onSettingsPage(sectionSources))(t, tuitest.Env{Language: i18n.English, Width: 100, Height: 50,
		Environ: []string{"TERM=xterm-256color", "LANG=C.UTF-8", "NO_COLOR=yes"}})
	s := snippetsTab{t, p}
	s.folder().wait = time.Millisecond
	s.sees("Your snippets", "Connect repository", "orchard", "https://example.com/private.git")
	return s
}

func (s snippetsTab) folder() *demoFolder { return s.p.Model().(*model).snippetsTab().folder }

func (s snippetsTab) screen() string { return ansi.Strip(s.p.View()) }

// flat is the content beside the list of the sections as one line, so a sentence reads whole where it wraps.
func (s snippetsTab) flat() string {
	lines := strings.Split(s.screen(), "\n")
	for i, l := range lines {
		if _, content, ok := strings.Cut(l, "│"); ok {
			lines[i] = content
		}
	}
	return strings.Join(strings.Fields(strings.Join(lines, "\n")), " ")
}

func (s snippetsTab) sees(words ...string) {
	s.t.Helper()
	for _, w := range words {
		if !strings.Contains(s.flat(), w) {
			s.t.Fatalf("no %q in\n%s", w, s.screen())
		}
	}
}

// walk moves the focus by key up and down to the first control whose line shows the focus mark before label. Above
// the first control stand the sections, from where it starts again in the content.
func (s snippetsTab) walk(label string) {
	s.t.Helper()
	m := s.p.Model().(*model)
	for _, key := range []string{"down", "up"} {
		for range 30 {
			if strings.Contains(s.screen(), "> "+label) {
				return
			}
			s.p.Press(key)
			if !m.sourcesPart.focused {
				m.settingsView.Show(sectionSources)
				s.p.Press("down")
			}
		}
	}
	s.t.Fatalf("no control %q in\n%s", label, s.screen())
}

// click clicks the first place that shows word, or the last one.
func (s snippetsTab) click(word string, last bool) {
	s.t.Helper()
	lines := strings.Split(s.screen(), "\n")
	order := make([]int, len(lines))
	for i := range order {
		order[i] = i
	}
	if last {
		slices.Reverse(order)
	}
	for _, y := range order {
		at := strings.Index(lines[y], word)
		if last {
			at = strings.LastIndex(lines[y], word)
		}
		if at >= 0 {
			s.p.Click(ansi.StringWidth(lines[y][:at])+1, y)
			return
		}
	}
	s.t.Fatalf("no %q in\n%s", word, s.screen())
}

func (s snippetsTab) enter(text string) {
	s.t.Helper()
	for _, r := range text {
		s.p.Press(string(r))
	}
}

// The ways of the demo by keyboard: connect the own collection, turn the offered source on and off, transfer,
// disconnect and remove, and the picker shows the new sources.
func TestSnippetsSettingsByKeyboard(t *testing.T) {
	s := openSnippetsTab(t)
	s.walk("Connect repository")
	s.p.Press("enter")
	s.enter(addressMine)
	s.p.Press("ctrl+s")
	s.sees("Connected.", addressMine, "Up to date.")

	s.walk("○ off")
	s.p.Press("enter")
	s.sees("● on", addressOrchard+", read and write")
	s.walk("Sync now")
	s.p.Press("enter")
	s.sees("Synced.")

	m := s.p.Model().(*model)
	// A change of the language makes a new panel, which goes on with the same servers.
	if b := (&snippetsPart{m: m}); m.newPanel(b) != nil || b.folder != s.folder() {
		t.Error("a new panel begins with other servers")
	}
	m.openSnippets()
	m.refresh()
	s.enter("apples")
	s.sees("pick-apples")
	s.p.Press("esc", "esc")

	s.walk("Disconnect")
	s.p.Press("enter")
	s.sees("Disconnect the repository?")
	s.p.Press("y")
	s.sees("Disconnected.", "Connect repository")

	s.walk("Remove")
	s.p.Press("enter", "y")
	s.sees("Delete the changes that were not sent?")
	s.p.Press("y")
	if strings.Contains(s.screen(), "Garden team") {
		t.Fatalf("the source stays\n%s", s.screen())
	}
	s.p.Press("esc")
	if m.zone == "form" {
		t.Error("back does not leave the page")
	}
}

// The same ways by mouse.
func TestSnippetsSettingsByMouse(t *testing.T) {
	s := openSnippetsTab(t)
	s.click("Connect repository", false)
	s.enter(addressMine)
	s.click("Connect", true)
	s.sees("Connected.", "Disconnect")

	s.click("Add repository", false)
	s.enter(addressHerbs)
	s.click("Add", true)
	s.sees("Connected.", addressHerbs+", read and write")

	s.click("○ off", false)
	s.sees(addressOrchard + ", read and write")
	s.click("● on", true)
	s.sees("○ off")

	s.click("Disconnect", false)
	s.click("Disconnect", true)
	s.sees("Disconnected.")

	s.click("Remove", false)
	s.click("Remove", true)
	s.click("Delete anyway", true)
	if strings.Contains(s.screen(), "Garden team") {
		t.Fatalf("the source stays\n%s", s.screen())
	}
}

// The addresses that cause failures: each says why and what to do, and access, a key of the server or a cancel ends it.
func TestSnippetsSettingsShowsFailuresAndWaysOn(t *testing.T) {
	s := openSnippetsTab(t)
	add := func(address, name string) {
		t.Helper()
		s.walk("Add repository")
		s.p.Press("enter")
		s.enter(address)
		if name != "" {
			s.p.Press("tab")
			for range 20 {
				s.p.Press("backspace")
			}
			s.enter(name)
		}
		s.p.Press("ctrl+s")
	}
	add(addressOffline, "far")
	s.sees("The server cannot be reached. Try again.")
	s.walk("Give up")
	s.p.Press("enter")

	add(addressNewKey, "")
	s.sees("The key of the server is not known yet. Compare its fingerprint and accept it.", "example.org")
	s.walk("Trust this key")
	s.p.Press("enter")
	s.sees(addressNewKey + ", read and write")

	add(addressPrivate, "")
	s.sees("Give it access with a token or a deploy key.")
	s.walk("Deploy key")
	s.p.Press("enter")
	s.sees("ssh-ed25519 ", "Copy key")
	s.walk("Check again")
	s.p.Press("enter")
	s.sees(addressPrivate + ", read and write")

	add(addressPrivate, "second")
	s.p.Press("ctrl+s") // the same address is a hint, which sending again passes
	s.sees("Give it access with a token or a deploy key.")
	s.walk("Token")
	s.p.Press("enter")
	s.enter("example")
	s.p.Press("ctrl+s")
	s.sees(addressPrivate + ", read and write")
	for range 30 {
		s.p.Press("down")
	}
	s.sees("Token for example.com")
}

// Without the example addresses nothing is reached, and a slow one ends with its context.
func TestSnippetsDemoReachesOnlyItsAddresses(t *testing.T) {
	f := newDemoFolder(nil, t.TempDir())
	if err := f.answer(t.Context(), "x", "https://example.net/x.git"); err == nil {
		t.Error("another address is reached")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.answer(ctx, "x", addressSlow); err != ctx.Err() {
		t.Errorf("a cancelled slow address: %v", err)
	}
}

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Environ(), time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "tuidemo:", err)
		var usage usageError
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// schema is what the workbench offers the preferences check besides themes and areas, which newModel adds.
func schema() uiprefs.Schema {
	return uiprefs.Schema{DefaultArea: "overview", DefaultNavigation: uiprefs.NavigationTabs, UsageLine: true, StatusBar: true, Pictures: true, RightClick: true,
		Navigations: []string{uiprefs.NavigationTabs, uiprefs.NavigationPathLine, uiprefs.NavigationPathHeader,
			uiprefs.NavigationHeaderChoice, uiprefs.NavigationSidebar}}
}

type usageError struct{ error }

func run(args []string, out io.Writer, environ []string, now func() time.Time) error {
	flags := flag.NewFlagSet("tuidemo", flag.ContinueOnError)
	prefs := uiprefs.Default(schema())
	flags.StringVar(&prefs.Theme, "theme", prefs.Theme, "start theme")
	flags.StringVar(&prefs.Language, "language", prefs.Language, "start language: english, deutsch or system")
	flags.StringVar(&prefs.Icons, "icons", prefs.Icons, "start icons: unicode, nerdfont or none")
	flags.StringVar(&prefs.Navigation, "navigation", prefs.Navigation, "start navigation: tabs, pathline, header, choice or sidebar")
	flags.BoolVar(&prefs.MouseEnabled, "mouse", prefs.MouseEnabled, "start with the mouse on")
	flags.BoolVar(&prefs.UsageLine, "usage", prefs.UsageLine, "start with the usage line shown")
	flags.BoolVar(&prefs.Pictures, "pictures", prefs.Pictures, "start with icons drawn as pictures where the terminal can")
	flat := flags.Bool("flat", true, "start with the flat look, false for the framed one")
	delay := flags.Duration("tooltip", 500*time.Millisecond, "how long the pointer rests before a tooltip shows, 0 for none")
	if err := flags.Parse(args); err != nil {
		return usageError{err}
	}
	if *delay < 0 {
		return usageError{errors.New("the delay of -tooltip is negative")}
	}
	look := tui.FieldsFramed
	if *flat {
		look = tui.FieldsFlat
	}
	if flags.NArg() > 0 && flags.Arg(0) == "snippets" {
		return runSnippetShell(prefs, look, flags.Args()[1:], os.Stdin, out, environ)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("the only command is snippets, with search words")}
	}
	root, err := newSampleRoot()
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }() // the folder is the program's own, removed on every way out
	m, err := newModel(prefs, tui.DetectColorProfile(out, environ), tui.DetectCharsetMode(environ), environ, root, now)
	if err != nil {
		return err
	}
	defer func() { m.sources.remove() }()
	if err := m.keys.SetLook(look); err != nil {
		return err
	}
	// A platform without a source leaves the line without values, which the frame does not draw.
	if s, err := hostmetrics.New(hostmetrics.Options{}); err == nil {
		m.sample = s.Sample
	}
	m.tip = tui.Tooltip{Off: *delay == 0, Delay: *delay}
	filter := tui.NewInputFilter(nil)
	program := tea.NewProgram(m, tea.WithFilter(filter.Filter), tea.WithOutput(out), tea.WithEnvironment(environ))
	filter.Attach(program.Send)
	m.send = program.Send
	_, err = program.Run()
	return err
}

// withAreas adds the themes and areas of the running program to the schema.
func withAreas(s uiprefs.Schema, themes, areas []string) uiprefs.Schema {
	s.Themes, s.Areas = themes, areas
	return s
}

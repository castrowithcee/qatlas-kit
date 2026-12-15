package userservice

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// launchctl print shows the process ID of a running job on a line of its own at the top level.
var pidLine = regexp.MustCompile(`(?m)^\tpid = ([0-9]+)$`)

// launchAgent returns the property list of the launch agent that starts program at login and again after
// it ended.
func launchAgent(cfg Config, program string) []byte {
	var b bytes.Buffer
	str := func(indent, s string) {
		b.WriteString(indent + "<string>")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>\n")
	}
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n\t<key>Label</key>\n")
	str("\t", cfg.name())
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	for _, a := range append([]string{program}, cfg.Args...) {
		str("\t\t", a)
	}
	b.WriteString("\t</array>\n\t<key>RunAtLoad</key>\n\t<true/>\n\t<key>KeepAlive</key>\n\t<true/>\n</dict>\n</plist>\n")
	return b.Bytes()
}

type plistNode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr  `xml:",any,attr"`
	Text     string      `xml:",chardata"`
	Children []plistNode `xml:",any"`
}

// validateLaunchAgent accepts exactly the keys launchAgent writes: Label is the service name, the program
// arguments start program, and RunAtLoad and KeepAlive are true. Every other key, such as UserName, is an
// error.
func validateLaunchAgent(data []byte, cfg Config, program string) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root plistNode
	if err := dec.Decode(&root); err != nil {
		return fmt.Errorf("property list is not well-formed: %w", err)
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("property list is not well-formed: %w", err)
		}
		switch t := tok.(type) {
		case xml.Comment:
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return errors.New("property list has text after its end")
			}
		default:
			return errors.New("property list has content after its end")
		}
	}
	if root.XMLName != (xml.Name{Local: "plist"}) || len(root.Attrs) != 1 ||
		root.Attrs[0] != (xml.Attr{Name: xml.Name{Local: "version"}, Value: "1.0"}) ||
		!onlyElements(root) || len(root.Children) != 1 || root.Children[0].XMLName != (xml.Name{Local: "dict"}) {
		return errors.New("property list must be a plist version 1.0 holding one dict")
	}
	dict := root.Children[0]
	if len(dict.Attrs) != 0 || !onlyElements(dict) || len(dict.Children)%2 != 0 {
		return errors.New("dict must hold key and value pairs")
	}
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	seen := map[string]bool{}
	for i := 0; i < len(dict.Children); i += 2 {
		k, v := dict.Children[i], dict.Children[i+1]
		key, ok := text(k, "key")
		if !ok {
			return errors.New("dict must hold key and value pairs")
		}
		if seen[key] {
			fail("key %s is set twice", key)
			continue
		}
		seen[key] = true
		switch key {
		case "Label":
			if s, ok := text(v, "string"); !ok || s != cfg.name() {
				fail("Label must be the string %q", cfg.name())
			}
		case "ProgramArguments":
			if !startsProgram(v, program) {
				fail("ProgramArguments must be an array of strings that starts with %s", program)
			}
		case "RunAtLoad", "KeepAlive":
			if s, ok := text(v, "true"); !ok || s != "" {
				fail("%s must be true", key)
			}
		default:
			fail("key %s is not allowed", key)
		}
	}
	for _, key := range []string{"Label", "ProgramArguments", "RunAtLoad", "KeepAlive"} {
		if !seen[key] {
			fail("key %s is missing", key)
		}
	}
	return errors.Join(errs...)
}

func startsProgram(array plistNode, program string) bool {
	if array.XMLName != (xml.Name{Local: "array"}) || len(array.Attrs) != 0 || !onlyElements(array) || len(array.Children) == 0 {
		return false
	}
	for i, c := range array.Children {
		s, ok := text(c, "string")
		if !ok || (i == 0 && s != program) {
			return false
		}
	}
	return true
}

// text returns the text of a leaf element named name.
func text(n plistNode, name string) (string, bool) {
	if n.XMLName != (xml.Name{Local: name}) || len(n.Attrs) != 0 || len(n.Children) != 0 {
		return "", false
	}
	return n.Text, true
}

// onlyElements reports whether n holds nothing but elements and whitespace.
func onlyElements(n plistNode) bool { return strings.TrimSpace(n.Text) == "" }

type launchd struct{ s *Service }

func (b launchd) target() string { return b.domain() + "/" + b.s.cfg.name() }
func (b launchd) domain() string { return "gui/" + strconv.Itoa(b.s.o.uid) }

func (b launchd) ctl(ctx context.Context, args ...string) error {
	if _, err := b.s.o.run(ctx, "launchctl", args...); err != nil {
		return fmt.Errorf("launchctl %s failed: %w", args[0], err)
	}
	return nil
}

// loaded reports whether launchd knows the job and its process ID while it runs.
func (b launchd) loaded(ctx context.Context) (bool, int, error) {
	out, err := b.s.o.run(ctx, "launchctl", "print", b.target())
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, fmt.Errorf("launchctl print failed: %w", err)
	}
	m := pidLine.FindSubmatch(out)
	if m == nil {
		return true, 0, nil
	}
	pid, err := strconv.Atoi(string(m[1]))
	if err != nil || pid <= 0 {
		return false, 0, errors.New("launchctl print reported no readable process ID")
	}
	return true, pid, nil
}

func (b launchd) install(context.Context) error {
	return b.s.writeDefinition(launchAgent(b.s.cfg, b.s.paths.Program))
}

func (b launchd) start(ctx context.Context) error {
	loaded, _, err := b.loaded(ctx)
	if err != nil {
		return err
	}
	if loaded {
		return b.ctl(ctx, "kickstart", b.target())
	}
	return b.ctl(ctx, "bootstrap", b.domain(), b.s.paths.Definition)
}

func (b launchd) stop(ctx context.Context) error {
	loaded, _, err := b.loaded(ctx)
	if err != nil || !loaded {
		return err
	}
	return b.ctl(ctx, "bootout", b.target())
}

func (b launchd) restart(ctx context.Context) error {
	loaded, _, err := b.loaded(ctx)
	if err != nil {
		return err
	}
	if loaded {
		return b.ctl(ctx, "kickstart", "-k", b.target())
	}
	return b.ctl(ctx, "bootstrap", b.domain(), b.s.paths.Definition)
}

func (b launchd) remove(ctx context.Context) error {
	if err := b.stop(ctx); err != nil {
		return err
	}
	return b.s.removeDefinition()
}

func (b launchd) status(ctx context.Context) (Status, error) {
	present, err := b.s.definition(func(data []byte) error { return validateLaunchAgent(data, b.s.cfg, b.s.paths.Program) })
	if err != nil {
		return Status{}, err
	}
	_, pid, err := b.loaded(ctx)
	if err != nil {
		return Status{}, err
	}
	return Status{Installed: present, Running: pid > 0, PID: pid}, nil
}

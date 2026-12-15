package launchd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/sysservice/internal/servicename"
)

// Daemon names a launchd system daemon and the command it runs.
type Daemon struct {
	Program string   // program the daemon starts
	Service string   // label, property list, account and directory name; empty means Program
	Args    []string // arguments after the program
}

// Paths are the absolute POSIX installation paths of a launchd daemon.
type Paths struct {
	Program string // executable
	Plist   string // launchd property list
	Config  string // configuration directory
	State   string // state directory, also the working directory
}

// allowedKeys are the only keys a daemon's property list may hold.
var allowedKeys = []string{"Label", "ProgramArguments", "UserName", "GroupName", "RunAtLoad", "KeepAlive", "WorkingDirectory"}

func (d Daemon) service() string {
	if d.Service == "" {
		return d.Program
	}
	return d.Service
}

func (d Daemon) validate() error {
	if err := servicename.ValidateProgram(d.Program); err != nil {
		return err
	}
	if err := servicename.ValidateService(d.service()); err != nil {
		return err
	}
	for _, a := range d.Args {
		// A control character would be altered or rejected by XML, so the written list could differ from Args.
		if !utf8.ValidString(a) || strings.IndexFunc(a, unicode.IsControl) >= 0 {
			return fmt.Errorf("argument %q must be valid UTF-8 without control characters", a)
		}
	}
	return nil
}

// account is the name of the hidden user and group of service. The underscore keeps it apart from the
// names of people, as for the system accounts of macOS.
func account(service string) string { return "_" + service }

// PlistEntry returns the archive path of the property list of service.
func PlistEntry(service string) string {
	return path.Join("Library/LaunchDaemons", service+".plist")
}

// ServicePaths returns the installation paths of the daemon that runs program; an empty service means
// program. It does not validate the names.
func ServicePaths(program, service string) Paths {
	if service == "" {
		service = program
	}
	return Paths{
		Program: path.Join("/usr/local/bin", program),
		Plist:   path.Join("/Library/LaunchDaemons", service+".plist"),
		Config:  path.Join("/etc", service),
		State:   path.Join("/var/db", service),
	}
}

// Plist returns the property list of d, which passes ValidatePlist for d.
func Plist(d Daemon) ([]byte, error) {
	if err := d.validate(); err != nil {
		return nil, err
	}
	service := d.service()
	p := ServicePaths(d.Program, service)
	var b bytes.Buffer
	str := func(s string) {
		b.WriteString("<string>")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>")
	}
	entry := func(key, value string) {
		b.WriteString("\t<key>" + key + "</key>\n\t")
		str(value)
		b.WriteString("\n")
	}
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	entry("Label", service)
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	for _, a := range append([]string{p.Program}, d.Args...) {
		b.WriteString("\t\t")
		str(a)
		b.WriteString("\n")
	}
	b.WriteString("\t</array>\n")
	entry("UserName", account(service))
	entry("GroupName", account(service))
	entry("WorkingDirectory", p.State)
	b.WriteString("\t<key>RunAtLoad</key>\n\t<true/>\n\t<key>KeepAlive</key>\n\t<true/>\n</dict>\n</plist>\n")
	return b.Bytes(), nil
}

// ValidatePlist checks plist against the fixed rules for d. It validates d first and then reports every
// violated rule.
func ValidatePlist(plist []byte, d Daemon) error {
	if err := d.validate(); err != nil {
		return err
	}
	v, err := parsePlist(plist)
	if err != nil {
		return err
	}
	dict, ok := v.(map[string]any)
	if !ok {
		return errors.New("plist: the top-level value must be a dict")
	}
	service := d.service()
	p := ServicePaths(d.Program, service)
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	for _, k := range slices.Sorted(maps.Keys(dict)) {
		if !slices.Contains(allowedKeys, k) {
			fail("key %q is not allowed", k)
		}
	}
	if v := dict["Label"]; v != service {
		fail("Label must be %q, is %s", service, describe(v))
	}
	for _, key := range []string{"UserName", "GroupName"} {
		v := dict[key]
		switch s, _ := v.(string); {
		case isRoot(s):
			fail("%s must not be root or ID 0", key)
		case s != account(service):
			fail("%s must be %q, is %s", key, account(service), describe(v))
		}
	}
	want := append([]string{p.Program}, d.Args...)
	if got, ok := stringList(dict["ProgramArguments"]); !ok || !slices.Equal(got, want) {
		fail("ProgramArguments must be exactly %q, is %s", want, describe(dict["ProgramArguments"]))
	}
	for _, key := range []string{"RunAtLoad", "KeepAlive"} {
		if v, ok := dict[key]; ok {
			if _, isBool := v.(bool); !isBool {
				fail("%s must be true or false, is %s", key, describe(v))
			}
		}
	}
	if v, ok := dict["WorkingDirectory"]; ok && v != p.State {
		fail("WorkingDirectory must be %q, is %s", p.State, describe(v))
	}
	return errors.Join(errs...)
}

func isRoot(v string) bool {
	return v == "root" || v != "" && strings.Trim(v, "0") == ""
}

// stringList returns v as a list of strings.
func stringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, e := range list {
		s, ok := e.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func describe(v any) string {
	switch v := v.(type) {
	case nil:
		return "missing"
	case string:
		return strconv.Quote(v)
	case scalar:
		return "<" + v.kind + ">"
	case []any:
		if s, ok := stringList(v); ok {
			return fmt.Sprintf("%q", s)
		}
		return "an array"
	case map[string]any:
		return "a dict"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// scalar is a value of a plist type no rule reads as more than its kind: integer, real, date or data.
type scalar struct{ kind, text string }

const maxDepth = 16

// parsePlist reads an XML property list strictly: one plist element of version 1.0, the value types of
// the format, unique dict keys and nothing else. A dict becomes map[string]any, an array []any, a string
// string and true or false bool.
func parsePlist(data []byte) (any, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	var root xml.StartElement
prolog:
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("plist: %w", unexpectedEOF(err))
		}
		switch t := tok.(type) {
		case xml.ProcInst:
			if t.Target != "xml" {
				return nil, fmt.Errorf("plist: processing instruction %q is not allowed", t.Target)
			}
		case xml.Directive:
			if !bytes.HasPrefix(t, []byte("DOCTYPE plist ")) || bytes.ContainsRune(t, '[') {
				return nil, errors.New("plist: only the plist DOCTYPE is allowed")
			}
		case xml.Comment:
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return nil, errors.New("plist: text outside the plist element")
			}
		case xml.StartElement:
			root = t.Copy()
			break prolog
		default:
			return nil, fmt.Errorf("plist: unexpected %T", tok)
		}
	}
	if root.Name.Local != "plist" || root.Name.Space != "" || len(root.Attr) != 1 ||
		root.Attr[0].Name.Local != "version" || root.Attr[0].Name.Space != "" || root.Attr[0].Value != "1.0" {
		return nil, errors.New(`plist: the root element must be <plist version="1.0">`)
	}
	start, err := next(d)
	if err != nil {
		return nil, err
	}
	if start == nil {
		return nil, errors.New("plist: the plist element is empty")
	}
	v, err := value(d, *start, 0)
	if err != nil {
		return nil, err
	}
	if extra, err := next(d); err != nil || extra != nil {
		return nil, errors.Join(err, errors.New("plist: the plist element must hold exactly one value"))
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return v, nil
		}
		if err != nil {
			return nil, fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.Comment:
		case xml.CharData:
			if len(bytes.TrimSpace(t)) == 0 {
				continue
			}
			return nil, errors.New("plist: content after the plist element")
		default:
			return nil, errors.New("plist: content after the plist element")
		}
	}
}

func unexpectedEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// next returns the next start element, or nil at the end element of the enclosing element. It skips
// comments and whitespace and rejects anything else.
func next(d *xml.Decoder) (*xml.StartElement, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("plist: %w", unexpectedEOF(err))
		}
		switch t := tok.(type) {
		case xml.StartElement:
			s := t.Copy()
			if len(s.Attr) != 0 {
				return nil, fmt.Errorf("plist: element <%s> must have no attributes", s.Name.Local)
			}
			return &s, nil
		case xml.EndElement:
			return nil, nil
		case xml.Comment:
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return nil, errors.New("plist: text between elements")
			}
		default:
			return nil, fmt.Errorf("plist: unexpected %T", tok)
		}
	}
}

func value(d *xml.Decoder, start xml.StartElement, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("plist: values are nested too deeply")
	}
	if start.Name.Space != "" {
		return nil, fmt.Errorf("plist: element <%s:%s> is not allowed", start.Name.Space, start.Name.Local)
	}
	switch kind := start.Name.Local; kind {
	case "dict":
		dict := map[string]any{}
		for {
			k, err := next(d)
			if err != nil || k == nil {
				return dict, err
			}
			if k.Name.Local != "key" || k.Name.Space != "" {
				return nil, fmt.Errorf("plist: <%s> where a dict expects <key>", k.Name.Local)
			}
			key, err := text(d)
			if err != nil {
				return nil, err
			}
			if _, dup := dict[key]; dup {
				return nil, fmt.Errorf("plist: key %q is listed twice", key)
			}
			s, err := next(d)
			if err != nil {
				return nil, err
			}
			if s == nil {
				return nil, fmt.Errorf("plist: key %q has no value", key)
			}
			if dict[key], err = value(d, *s, depth+1); err != nil {
				return nil, err
			}
		}
	case "array":
		list := []any{}
		for {
			s, err := next(d)
			if err != nil || s == nil {
				return list, err
			}
			v, err := value(d, *s, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
	case "string":
		return text(d)
	case "true", "false":
		if s, err := next(d); err != nil || s != nil {
			return nil, errors.Join(err, fmt.Errorf("plist: <%s/> must be empty", kind))
		}
		return kind == "true", nil
	case "integer", "real", "date", "data":
		t, err := text(d)
		if err != nil {
			return nil, err
		}
		if _, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); kind == "integer" && err != nil {
			return nil, fmt.Errorf("plist: integer %q is malformed", t)
		}
		return scalar{kind, t}, nil
	default:
		return nil, fmt.Errorf("plist: element <%s> is not allowed", kind)
	}
}

// text returns the character data of an element that holds no other element.
func text(d *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return "", fmt.Errorf("plist: %w", unexpectedEOF(err))
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.Comment:
		case xml.EndElement:
			return b.String(), nil
		default:
			return "", errors.New("plist: a text element must hold text only")
		}
	}
}

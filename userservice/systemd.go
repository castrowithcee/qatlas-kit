package userservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// homeBin is where the unit names the program, relative to the home directory systemd substitutes for %h.
const homeBin = "%h/.local/bin/"

var execKeys = []string{"ExecStart", "ExecStartPre", "ExecStartPost", "ExecReload", "ExecStop", "ExecStopPost", "ExecCondition"}

// UnitEntry returns the archive path of the unit of the service name.
func UnitEntry(name string) string {
	return path.Join("lib/systemd/user", name+".service")
}

// Unit returns the systemd user unit of the service of cfg. It names the program relative to the home
// directory, so the same unit serves every user.
func Unit(cfg Config) ([]byte, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	start := strings.Join(append([]string{homeBin + cfg.Program}, cfg.Args...), " ")
	return fmt.Appendf(nil, `[Unit]
Description=%s

[Service]
ExecStart=%s
Restart=on-failure
NoNewPrivileges=yes

[Install]
WantedBy=default.target
`, cfg.name(), start), nil
}

// ValidateUnit checks unit against the fixed rules of a user service for cfg. It validates cfg first and
// then reports every violated rule.
func ValidateUnit(unit []byte, cfg Config) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	u, err := parseUnit(string(unit))
	if err != nil {
		return err
	}
	if !u.hasService {
		return errors.New("unit has no [Service] section")
	}
	program := homeBin + cfg.Program
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if n := len(u.list("Service", "ExecStart")); n != 1 {
		fail("ExecStart must be set exactly once, is set %d times", n)
	}
	if v := u.last("Service", "NoNewPrivileges"); !isTrue(v) {
		fail("NoNewPrivileges must be yes, is %q", v)
	}
	if v := u.last("Service", "Restart"); v != "on-failure" && v != "always" {
		fail("Restart must be on-failure or always, is %q", v)
	}
	if !slices.Contains(u.words("Install", "WantedBy"), "default.target") {
		fail("WantedBy must list default.target")
	}
	for _, e := range u.entries {
		switch e.key {
		case "User", "Group", "SupplementaryGroups", "AmbientCapabilities":
			if e.value != "" {
				fail("%s is not allowed (section [%s] line %d)", e.key, e.section, e.line)
			}
		case "DynamicUser", "PermissionsStartOnly":
			// Anything but an explicit false or a reset is rejected, so an unparsable value cannot hide a true one.
			if e.value != "" && !isFalse(e.value) {
				fail("%s is not allowed (section [%s] line %d)", e.key, e.section, e.line)
			}
		}
		// Only the prefixes - and : leave the command as it is; every other prefix fails the program check.
		if slices.Contains(execKeys, e.key) && e.value != "" && !startsWithWord(strings.TrimLeft(e.value, "-:"), program) {
			fail("%s must run %s without the +, ! or @ prefix (section [%s] line %d)", e.key, program, e.section, e.line)
		}
	}
	return errors.Join(errs...)
}

type systemd struct{ s *Service }

func (b systemd) unit() string { return b.s.cfg.name() + ".service" }

func (b systemd) ctl(ctx context.Context, args ...string) error {
	if _, err := b.s.o.run(ctx, "systemctl", append([]string{"--user"}, args...)...); err != nil {
		return fmt.Errorf("systemctl --user %s failed: %w", strings.Join(args, " "), err)
	}
	return nil
}

func (b systemd) install(ctx context.Context) error {
	unit, err := Unit(b.s.cfg)
	if err != nil {
		return err
	}
	if err := b.s.writeDefinition(unit); err != nil {
		return err
	}
	if err := b.ctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	return b.ctl(ctx, "enable", b.unit())
}

func (b systemd) start(ctx context.Context) error   { return b.ctl(ctx, "start", b.unit()) }
func (b systemd) stop(ctx context.Context) error    { return b.ctl(ctx, "stop", b.unit()) }
func (b systemd) restart(ctx context.Context) error { return b.ctl(ctx, "restart", b.unit()) }

func (b systemd) remove(ctx context.Context) error {
	if _, err := os.Lstat(b.s.paths.Definition); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := b.ctl(ctx, "disable", "--now", b.unit()); err != nil {
		return err
	}
	if err := b.s.removeDefinition(); err != nil {
		return err
	}
	return b.ctl(ctx, "daemon-reload")
}

func (b systemd) status(ctx context.Context) (Status, error) {
	present, err := b.s.definition(func(unit []byte) error { return ValidateUnit(unit, b.s.cfg) })
	if err != nil {
		return Status{}, err
	}
	out, err := b.s.o.run(ctx, "systemctl", "--user", "show", "--property=ActiveState,MainPID,UnitFileState", b.unit())
	if err != nil {
		return Status{}, fmt.Errorf("systemctl --user show failed: %w", err)
	}
	props := map[string]string{}
	for line := range strings.Lines(string(out)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			props[k] = v
		}
	}
	pid, err := strconv.Atoi(props["MainPID"])
	if err != nil || pid < 0 || props["ActiveState"] == "" {
		return Status{}, errors.New("systemctl --user show reported no readable state")
	}
	st := Status{Installed: present && props["UnitFileState"] == "enabled"}
	if a := props["ActiveState"]; (a == "active" || a == "reloading") && pid > 0 {
		st.Running, st.PID = true, pid
	}
	return st, nil
}

type entry struct {
	section, key, value string
	line                int
}

type unitFile struct {
	entries    []entry
	hasService bool
}

// parseUnit reads a unit the way systemd does: comments, continuation lines and whitespace around =.
// Anything else it cannot interpret is an error.
func parseUnit(text string) (*unitFile, error) {
	u := &unitFile{}
	var logical strings.Builder
	var section string
	continued := false
	startLine := 0
	flush := func() error {
		line := strings.TrimSpace(logical.String())
		logical.Reset()
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") || len(line) < 3 {
				return fmt.Errorf("line %d: malformed section header %q", startLine, line)
			}
			section = line[1 : len(line)-1]
			if section == "Service" {
				u.hasService = true
			}
			return nil
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return fmt.Errorf("line %d: not a key=value assignment", startLine)
		}
		if section == "" {
			return fmt.Errorf("line %d: assignment outside a section", startLine)
		}
		u.entries = append(u.entries, entry{section: section, key: key, value: strings.TrimSpace(value), line: startLine})
		return nil
	}
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || line[0] == '#' || line[0] == ';' {
			// An empty line ends a continuation; a comment inside one is skipped.
			if continued && line == "" {
				continued = false
				if err := flush(); err != nil {
					return nil, err
				}
			}
			continue
		}
		if !continued {
			startLine = i + 1
		}
		if strings.HasSuffix(line, `\`) {
			logical.WriteString(strings.TrimSuffix(line, `\`) + " ")
			continued = true
			continue
		}
		logical.WriteString(line)
		continued = false
		if err := flush(); err != nil {
			return nil, err
		}
	}
	if continued {
		if err := flush(); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// list returns the effective values of a list-valued key: an empty assignment resets it.
func (u *unitFile) list(section, key string) []string {
	var out []string
	for _, e := range u.entries {
		if e.section != section || e.key != key {
			continue
		}
		if e.value == "" {
			out = nil
			continue
		}
		out = append(out, e.value)
	}
	return out
}

func (u *unitFile) words(section, key string) []string {
	var out []string
	for _, v := range u.list(section, key) {
		out = append(out, strings.Fields(v)...)
	}
	return out
}

// last returns the effective value of a single-valued key: the last assignment wins.
func (u *unitFile) last(section, key string) string {
	v := ""
	for _, e := range u.entries {
		if e.section == section && e.key == key {
			v = e.value
		}
	}
	return v
}

func isTrue(v string) bool {
	switch strings.ToLower(v) {
	case "1", "yes", "true", "on":
		return true
	}
	return false
}

func isFalse(v string) bool {
	switch strings.ToLower(v) {
	case "0", "no", "false", "off":
		return true
	}
	return false
}

func startsWithWord(s, prefix string) bool {
	rest, ok := strings.CutPrefix(s, prefix)
	return ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t')
}

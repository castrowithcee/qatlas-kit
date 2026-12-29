package git

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
)

// actEnv is the environment of every git that changes something. Nobody would see a question, so nothing may ask: not
// git, not ssh, not gpg, not an editor and not a helper that opens a window. Credentials come from what the host has,
// such as a helper or an agent. A Host gives git no terminal, so a program that asks there fails and does not wait.
var actEnv = []string{"GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true", "GIT_MERGE_AUTOEDIT=no",
	"GIT_ASKPASS=", "SSH_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never", "GPG_TTY="}

// changing is the call of a git that changes something in dir. It runs what the configuration names, beside a file
// system monitor.
func changing(dir string, env []string, args ...string) Call {
	return Call{Dir: dir, Unset: slices.Clone(foreign), Env: slices.Concat(actEnv, env),
		Args: slices.Concat([]string{"--no-pager", "-c", "core.fsmonitor=false"}, args)}
}

// once starts a git that changes something, and never again: with ErrHeld it has done its work, and its code counts.
func once(ctx context.Context, h Host, c Call) (int, error) {
	code, err := h.Run(ctx, c)
	if errors.Is(err, ErrHeld) {
		err = nil
	}
	return code, err
}

// sshEnv makes ssh refuse a question, without taking the ssh command of the person: where GIT_SSH_COMMAND, GIT_SSH or
// core.sshCommand name one, that stays as it is, since it may be another program than ssh and have its own way. Only
// this device tells its variables, so another host gets nothing.
func sshEnv(ctx context.Context, h Host, root string) []string {
	if _, here := h.(*localHost); !here || os.Getenv("GIT_SSH_COMMAND") != "" || os.Getenv("GIT_SSH") != "" {
		return nil
	}
	out, err := run(ctx, h, root, "config", "--default", "", "--get", "core.sshCommand")
	if err != nil || strings.TrimSpace(out) != "" {
		return nil
	}
	return []string{"GIT_SSH_COMMAND=ssh -o BatchMode=yes"}
}

// act runs a git that may reach a remote or run hooks. Each line of the standard output also goes to seen, where that
// is not nil.
func act(ctx context.Context, h Host, root string, r Report, seen func(string), args ...string) error {
	said := &talk{Report: r}
	out, errs := &lines{take: func(line string) {
		if seen != nil {
			seen(line)
		}
		said.take(line)
	}}, &lines{take: said.take}
	c := changing(root, sshEnv(ctx, h, root), args...)
	c.Stdout, c.Stderr = out, errs
	code, err := once(ctx, h, c)
	out.end()
	errs.end()
	switch {
	case err != nil:
		return err
	case code == 0:
		return nil
	case said.text() == "":
		return ended{code: code}.refusal()
	}
	return &Error{Text: said.text(), code: code}
}

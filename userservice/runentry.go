package userservice

import (
	"errors"
	"fmt"
	"strings"
)

// runEntry returns the command line Windows runs at login: the quoted program and the arguments, which
// need no quoting.
func runEntry(cfg Config, program string) (string, error) {
	if strings.Contains(program, `"`) {
		return "", fmt.Errorf("program path %s must not contain a quote", program)
	}
	return strings.Join(append([]string{`"` + program + `"`}, cfg.Args...), " "), nil
}

// validateRunEntry accepts a command line that starts the quoted program, followed only by arguments that
// need no quoting.
func validateRunEntry(entry string, program string) error {
	quoted := `"` + program + `"`
	if len(entry) < len(quoted) || !strings.EqualFold(entry[:len(quoted)], quoted) {
		return fmt.Errorf("the entry must start the quoted program %s", program)
	}
	rest := entry[len(quoted):]
	if rest != "" && rest[0] != ' ' {
		return errors.New("the entry must separate the program from its arguments by a space")
	}
	for _, a := range strings.Split(rest, " ")[1:] {
		if !argPattern.MatchString(a) {
			return fmt.Errorf("the entry holds an argument that does not match %s", argPattern)
		}
	}
	return nil
}

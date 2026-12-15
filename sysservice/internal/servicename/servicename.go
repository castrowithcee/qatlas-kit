// Package servicename holds the name rules that every system service of the kit shares.
package servicename

import (
	"fmt"
	"regexp"
	"slices"
)

// Pattern is the rule for program and service names. The service name defaults to the program name and
// becomes a system user name, so both follow its rules.
var Pattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// Reserved reports whether name is a privileged user or group that a service must never be or join.
func Reserved(name string) bool {
	return slices.Contains([]string{"root", "sudo", "wheel", "admin"}, name)
}

// ValidateProgram checks a program name.
func ValidateProgram(program string) error {
	if !Pattern.MatchString(program) {
		return fmt.Errorf("program name %q must match %s", program, Pattern)
	}
	return nil
}

// ValidateService rejects a name that would make the service run as root or as a privileged group.
func ValidateService(service string) error {
	if !Pattern.MatchString(service) {
		return fmt.Errorf("service name %q must match %s", service, Pattern)
	}
	if Reserved(service) {
		return fmt.Errorf("service name %q is privileged and not allowed", service)
	}
	return nil
}

// Package browser opens a web address in the browser of the person at the machine the program runs on.
//
// Open checks the address and starts the opener of the system: xdg-open, open on macOS, ShellExecute on
// Windows. It does not wait for the browser, so a nil error says that the opener started, not that a page is
// visible. Reachable tells beforehand whether a browser would be seen, for example to choose a fixed port for a
// port forwarding instead.
//
// # Always enforced
//
// Addresses come from programs and are untrusted. Open starts nothing for an address that Check refuses with
// ErrAddress: anything but http:// and https:// in lower case with a host, more than 8 KiB, invalid UTF-8, and
// control characters, blanks and invisible characters such as those that turn the writing direction. An
// address thus starts with its scheme, so no program reads it as an option, and it never passes a shell.
//
// Open and Reachable fail with ErrNoBrowser where nobody would see the browser: over SSH without DISPLAY and
// WAYLAND_DISPLAY, and on systems other than macOS and Windows without one of the two. Open also does when the
// opener is not installed.
//
// # Options
//
//   - Options.Getenv: reads the environment, for tests. Default: os.Getenv.
//   - Options.Start: hands the checked address to the system, for tests. Default: the opener of the system.
package browser

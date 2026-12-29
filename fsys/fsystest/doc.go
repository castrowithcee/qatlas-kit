// Package fsystest checks that a way to a host keeps the contract of fsys.FS.
//
// Run runs all checks, each on a target of its own, and Security only those of the rights of Windows. A target
// names an empty directory made for the test; the checks create, change and remove entries in it and, where the
// way runs commands, start programs of the system.
//
// It is for tests. It does not confine the way under test, so hand it only a directory and a host that may be
// lost, and set the home directory to a temporary one for a way that runs commands there.
//
// # Always enforced
//
// Every check has a deadline, which the environment variable TEST_TIME_SCALE stretches and never shortens. A
// check is left out only where the target or the way does not offer what it needs.
//
// # Options
//
//   - Target.Root: permissions do not stop the user, so checks of refusals are left out. Default: they do.
//   - Target.UTF8Only: the file system refuses names that are no valid UTF-8. Default: it takes them.
//   - Target.Link, Target.Inode, Target.Fill, Target.SetFree: what the contract needs from outside of the way.
//     Default: nil, which leaves out the checks that need it.
package fsystest

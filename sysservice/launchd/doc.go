// Package launchd sets up, checks and runs a caller-supplied program as a launchd system daemon on macOS,
// with the same naming as the systemd service of package sysservice.
//
// A daemon has two names. The program is the executable the daemon starts. The service name is the launchd
// label and names the property list, the configuration and state directories and, with a leading
// underscore as for the system accounts of macOS, the hidden user and group the daemon runs as. It defaults
// to the program name. Both names and the arguments of the program come from the caller in a [Daemon].
//
// [ServicePaths] returns the fixed paths: the program in /usr/local/bin/<program>, the property list in
// /Library/LaunchDaemons/<service>.plist, the configuration in /etc/<service> and the state, also the
// working directory, in /var/db/<service>. [PlistEntry] is the archive path of the property list. [Plist]
// writes the property list of a daemon and [ValidatePlist] checks one. Both work on every system.
//
// [Install] creates the account, copies the program, creates the configuration and state directories owned
// by the account with mode 0750 and writes the property list, without loading it. [Start] loads the daemon
// into the system domain with "launchctl bootstrap", which starts it, [Stop] unloads it with "launchctl
// bootout", and [Remove] unloads it if it is loaded and deletes its property list and account.
//
// [Companion] lets selfupdate install the property list together with the program. After the
// installation, [Restart] unloads and loads the daemon again if the property list was written, and
// otherwise restarts it with "launchctl kickstart -k".
//
//	d := launchd.Daemon{Program: "tool", Args: []string{"serve"}}
//	client.Companions = []selfupdate.Companion{launchd.Companion("tool")}
//	result, err := client.Update(ctx)
//	if err == nil && result.Updated {
//		err = launchd.Restart(ctx, d, result)
//	}
//
// # Always enforced
//
// Program and service names follow the rules of sysservice, and the service name must not be root, sudo,
// wheel or admin. An argument must be valid UTF-8 without control characters. Every function validates the
// names before it touches the host. For an invalid service name Companion has no path, which selfupdate
// refuses.
//
// [ValidatePlist] checks a property list against fixed rules that cannot be switched off. It reads XML
// property lists only, strictly: one plist element of version 1.0 that holds one dict, unique keys, the
// element types of the format and nothing else; a binary property list, an internal DTD subset, an
// attribute or stray text is an error. The dict may hold Label, ProgramArguments, UserName, GroupName,
// RunAtLoad, KeepAlive and WorkingDirectory and no other key. Label must be <service>, UserName and GroupName
// must be _<service>, never root or ID 0, and ProgramArguments must be exactly /usr/local/bin/<program>
// followed by the arguments of the Daemon. RunAtLoad and KeepAlive must be booleans and WorkingDirectory
// the state directory if they are present. [Start] and [Restart] validate the installed property list
// before they load it.
//
// The account is a hidden user and group named _<service> that share one free ID from 300 to 499, with the
// shell /usr/bin/false, the home /var/empty, no password and no group members. Install creates it with
// dscl and deletes a half-created account again. Install keeps and Remove deletes an existing account only
// if user and group carry exactly these marks; otherwise both refuse and leave it unchanged, so the kit
// never takes over or deletes an account it did not create. Install refuses a configuration or state path
// that is a symbolic link.
//
// launchctl and dscl run by their absolute paths, and their output never reaches an error. Restart errors
// name the installed version and the failed step. A load is repeated for up to five seconds, because launchd
// may still be unloading the daemon. Remove keeps the program, which other services may run, and the
// configuration and state directories; their files keep the ID of the deleted account. No function checks
// for root. On other systems the functions that reach the host return an error that wraps
// errors.ErrUnsupported.
//
// # Options
//
//   - Daemon.Service: the label, property list, account and directory name. Default: the program name.
//   - Daemon.Args: the arguments after the program. Default: none.
//   - WithRoot: prepends a directory to every host path, for tests. Default: the host paths are used as they
//     are.
//   - WithRunner: replaces running launchctl and dscl, for tests. Default: the commands run.
package launchd

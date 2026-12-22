// Package userservice runs a caller-supplied program as a service of the user who runs the calling process:
// a systemd user service on Linux, a launch agent on macOS and a value under the Run key of the user's
// registry on Windows. The service starts when the user logs in and ends when the user logs out, unless the user
// lingers on Linux. Setting it up, running and removing it needs no administrator rights and writes only below
// the user's home directory and registry, so every user of a computer has a service of their own.
//
// [Config] names the program, the service and the arguments; the service name defaults to the program name.
// [New] validates them and derives the [Paths] on the running system: the program in ~/.local/bin on Linux
// and macOS and in %LOCALAPPDATA%\Programs\<program>\bin on Windows, where the release installers put it, the
// definition and the configuration and state directories of the service. The program must be in place before
// [Service.Install], which writes the entry that starts the service at login without starting it.
// [Service.Start], [Service.Stop], [Service.Restart] and [Service.Remove] act at once; [Service.Status]
// reports whether the entry exists, whether the service runs and its process ID.
//
//	svc, err := userservice.New(userservice.Config{Program: "tool", Args: []string{"run"}})
//	if err == nil {
//		err = svc.Install(ctx)
//	}
//	if err == nil {
//		err = svc.Start(ctx)
//	}
//
// On Linux and macOS the service manager starts the service again after it crashed. On Windows nothing does:
// Status then reports the service as installed and not running, and Start starts it again. Windows knows the
// service by the command line of its process, the program path and the arguments, which a program the user
// starts by hand with other arguments does not match. On Windows Restart ends every instance but the calling
// process and starts a new one, so a service that restarts itself exits afterwards.
//
// [Service.Companion] lets selfupdate install the unit together with the program on Linux; the unit names the
// program relative to the home directory, so one unit from [Unit] serves every user. A launch agent and a Run
// value name the program by its absolute path, which a release cannot know, so on macOS and Windows the kit
// writes the entry itself and Companion reports errors.ErrUnsupported. After the installation,
// [Service.RestartAfterUpdate] checks a written unit and reloads the user's systemd, then restarts the
// service.
//
//	if c, err := svc.Companion(); err == nil {
//		client.Companions = append(client.Companions, c)
//	}
//	result, err := client.Update(ctx)
//	if err == nil && result.Updated {
//		err = svc.RestartAfterUpdate(ctx, result)
//	}
//
// On Linux the services of a user end with the last logout and start after a boot only once the user logs in.
// On a computer nobody logs in to they need lingering, which systemd-logind keeps for each user. It applies to
// all services of the user, not only to this one, so no other call of the package enables or disables it:
// [Service.Linger] reads it and [Service.EnableLinger] enables it, once the application has asked the user.
// Some systems leave that to an administrator, then the error is a [*LingerRefusedError] with the command to
// run. On macOS and Windows both report errors.ErrUnsupported.
//
//	var refused *userservice.LingerRefusedError
//	if err := svc.EnableLinger(ctx); errors.As(err, &refused) {
//		fmt.Println("An administrator has to run:", refused.Command)
//	}
//
// # Always enforced
//
// The program name is lowercase letters, digits and hyphens, starts with a letter and has at most 32
// characters. The service name has at most 64 characters in dot-separated parts of the same kind, so a
// reverse domain name fits. Neither may be a Windows device name such as con or nul. Every argument consists
// of letters, digits and _ . , : = @ / + -, so it needs no quoting and expands nothing in any definition.
//
// [ValidateUnit] checks a unit against fixed rules that cannot be switched off. The Service section must set ExecStart
// exactly once, to %h/.local/bin/<program> with optional arguments, set NoNewPrivileges and Restart=on-failure
// or always, and the Install section must list default.target in WantedBy. Every Exec command must run the program, with
// no prefix but - and :, so + ! and @ are refused. User, Group, SupplementaryGroups and AmbientCapabilities
// must not be set, and DynamicUser and PermissionsStartOnly must be false, in every section. The unit is read
// the way systemd reads it, and anything the parser cannot interpret is an error.
//
// The property list of a launch agent must be a well-formed plist version 1.0 with exactly the keys Label,
// the service name, ProgramArguments, strings that start with the program path, and RunAtLoad and KeepAlive,
// both true. Any other key, such as UserName, GroupName or Program, a key set twice and anything after the
// plist is an error. The Run value must start the quoted program path, followed only by arguments as above.
//
// Status and RestartAfterUpdate refuse an installed definition that fails its check, and Install
// refuses a program path that is not a regular file. Errors name the failed command and step but never the
// output of systemctl, loginctl or launchctl. EnableLinger acts only for the calling user, asks for no password
// on the terminal and never runs sudo. A relative XDG_CONFIG_HOME or XDG_STATE_HOME is ignored, and a relative
// HOME or USERPROFILE is an error. On other systems New returns an error that wraps errors.ErrUnsupported.
//
// The checks verify the definition text; they do not sandbox the program, which runs with the rights of the
// user. The user can always stop, change or remove their own service.
//
// # Options
//
//   - Config.Name: the name of the unit, launch agent label, Run value and directories. Default: the
//     program name.
//   - Config.Args: the arguments the service starts the program with. Default: none.
//   - WithRunner: replaces running systemctl, loginctl and launchctl, for tests. Default: the commands run.
//   - WithEnv: replaces reading HOME, XDG_CONFIG_HOME, XDG_STATE_HOME, USERPROFILE, LOCALAPPDATA and APPDATA,
//     for tests. Default: the environment of the process.
package userservice

// Package winservice sets up, checks and runs a caller-supplied program as a Windows service under its own
// virtual service account, with the same naming as the systemd service of package sysservice.
//
// A service has two names. The program is the executable the service starts. The service name names the
// service in the service control manager, its virtual account NT SERVICE\<service> and its data directory.
// It defaults to the program name. Both names and the arguments of the program come from the caller in a
// [Service].
//
// [ServicePaths] returns the fixed paths below the known folders Program Files and ProgramData, which it
// reads from Windows and not from the environment: the program in %ProgramFiles%\<program>\<program>.exe and
// the configuration and state in %ProgramData%\<service>\config and %ProgramData%\<service>\state.
// [ServiceDefinition] returns the definition of a service in the service control manager and
// [ValidateDefinition] checks one. With [WithRoot] the three work on every system.
//
// [Install] copies the program, creates the service and the configuration and state directories, without
// starting it. [Start] starts the service, [Stop] stops it and waits until it stopped, and [Remove] stops
// and deletes it. [Run] lets the program run under the service control manager: the program calls it from
// main when it is started as the service, for example recognized by its arguments.
//
//	s := winservice.Service{Program: "tool", Args: []string{"serve"}}
//	// in the program started as the service:
//	err := winservice.Run(serve)
//
// The service has no definition file, so selfupdate installs no companion for it, and the package offers
// no Companion. selfupdate replaces the program at Client.Executable, which is ServicePaths(...).Program:
// Windows cannot overwrite a running program, so selfupdate moves the program the service runs aside to a
// .old file and puts the new one in its place, while the service keeps running the old one. [Restart] then
// validates the definition, stops the service and starts it again, so it runs the new program. Restart must
// run in another process than the service, such as the program started by an administrator to update.
// Once no process runs the old program any more, selfupdate.CleanupLeftovers removes it, for example on the
// next start of the program.
//
//	result, err := client.Update(ctx)
//	if err == nil && result.Updated {
//		err = winservice.Restart(ctx, s, result)
//	}
//
// # Always enforced
//
// Program and service names follow the rules of sysservice, and the service name must not be root, sudo,
// wheel or admin. An argument must be valid UTF-8 without control characters. Every function validates the
// names before it touches the host.
//
// [ValidateDefinition] checks a definition against fixed rules that cannot be switched off.
// BinaryPathName must be exactly the program path followed by the arguments, each quoted by the rules of
// CommandLineToArgvW, so the program path with its space is always quoted. ServiceStartName must be exactly
// NT SERVICE\<service>; LocalSystem, SYSTEM, LocalService, NetworkService and every other account are
// rejected. StartType must be automatic and ServiceType a service in its own process. [Start], [Restart]
// and [Remove] check the installed definition before they act, and Install keeps an existing service only
// if its definition passes. A service of the same name with another definition is never started, taken
// over or deleted; Install also checks the definition it just created and deletes the service again if it
// fails.
//
// Install gives every directory it uses a protected access control list that inherits nothing from its
// parent and makes administrators the owner of a directory it creates. The program directory grants full
// access to administrators and SYSTEM and read and execute to users. The data directory
// %ProgramData%\<service> and its config and state directories grant full access to administrators and
// SYSTEM and read, write, execute and delete to the service account, but not the right to change the rules;
// other users get no access. An existing directory must be a plain directory, not a link or junction, owned by
// administrators or SYSTEM; otherwise Install refuses it, so a directory another user prepared never
// reaches the service. Remove resets the three data directories to administrators and SYSTEM only, which
// takes the rights of the account off them and off the files that inherit from them.
//
// The service runs as its virtual account, which Windows manages without a password and removes with the
// service. Errors carry Windows
// error messages and never the output of another process. Restart errors name the installed version and
// the failed step. Stop and Restart wait at most 30 seconds for the service to stop. Install fails while
// the service runs a program it would replace. Remove keeps the program, which other services may run, and
// the directories with their files. No function checks for administrator rights. On other systems
// [ServicePaths] without WithRoot and every function that reaches the host return an error that wraps
// errors.ErrUnsupported.
//
// # Options
//
//   - Service.Service: the service, account and data directory name. Default: the program name.
//   - Service.Args: the arguments after the program. Default: none.
//   - WithRoot: replaces the known folders by <dir>\Program Files and <dir>\ProgramData, for tests.
//     Default: the known folders of Windows.
package winservice

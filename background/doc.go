// Package background starts a program as a background process that is detached from the terminal and
// session of the starter, hands it optional bytes through an inherited descriptor, and waits for the report
// the process gives once it runs.
//
// The caller supplies the program, its arguments and its environment; the arguments typically select a hidden
// subcommand of the same binary. The started process uses Inherit to read the handover and to report.
// Child.ReadHandover asks for the handover, so a process that receives a secret first hardens itself with
// localipc.Harden and then calls it. Start returns a Process handle: its Done channel closes when the process
// ends, and Kill ends it, as a process that hands its state to a successor needs. Options.Link leaves the two
// processes connected after the start.
//
// # Always enforced
//
// Nothing is put on the command line or in the environment on the package's behalf, so a handover never
// appears there. Start sends it only after the process asked for it, never before and never because a time
// passed; a process that never asks ends at the timeout. ReportReady without asking for a handover that is
// not empty is ErrHandoverNotTaken. ReadHandover requires a size limit, fails above it, and clears what it
// read when it fails. Any report other than ReportReady or ReportRunning ends the process before Start
// returns an error, and so does a context or timeout that ends first. A report is read only up to 4096 bytes
// and a failure reason is cut to one line. A negative timeout is refused.
//
// On Linux and macOS the handover and the report share a socket pair, which no other process inherits. Linux
// refuses to open a socket through /proc/<pid>/fd, so another program of the same user cannot open the
// handover there, neither before nor after the process hardened itself. On Windows they are two anonymous
// pipes.
//
// The connection of Options.Link is an unnamed socket pair, which nobody can connect to and which no process
// started later on either side inherits. Each side reads the end of the connection when the other one closed it or
// ended, however it ended.
//
// The process gets the null device as its standard streams and a fixed working directory (the root
// directory on Unix, the system directory on Windows). On Linux and macOS it also leads a session of its
// own. On Windows it has no console and its own process group; its standard input and output are the
// handover and report pipes, and it leaves the job object of the starter where the job allows that.
//
// A process also takes the handover of a starter with an earlier version of this package, which passes two
// pipes and sends at once; that one handover has the protection of the earlier version. A process with an
// earlier version cannot take the handover of this one: Start sends it nothing and fails, at the timeout at
// the latest.
//
// Limits: detaching from the session does not protect the process from a service manager that ends it
// with the user's login session; see LogoutBehavior. A Windows job that forbids breakaway still ends the
// process with the job.
//
// The handover is not protected against an administrator, nor against a program of the same user that may
// control the process: on Linux with ptrace_scope 0, or where the process asks before it hardened itself. On
// Windows, a program of the same user that opened the process before it hardened itself may hold a copy of
// the pipe and read what is sent later.
//
// # Options
//
//   - Command.Program: the file to run. Default: the running program (os.Executable).
//   - Command.Args: the arguments after the program name. Default: none.
//   - Command.Env: the environment as key=value pairs. Default: the environment of the starter.
//   - Options.Timeout: bounds the wait for the report; the context can end it sooner. Default:
//     DefaultTimeout, 10 seconds.
//   - Options.Link: connects both processes for the time after the start, through Result.Link and Child.Link. A
//     process with a version of this package that does not know it fails to start. Only on Linux and macOS;
//     elsewhere Start returns an error that wraps errors.ErrUnsupported. Default: no connection.
package background

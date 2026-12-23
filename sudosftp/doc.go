// Package sudosftp starts the SFTP service of OpenSSH with the rights of root through sudo and returns its
// data stream, for a host the application reaches as an ordinary user.
//
// Open runs a shell script through a Starter, by default Device for this host; another Starter runs it on
// another host, for example over SSH. The script asks sudo to run the first installed sftp-server of OpenSSH,
// and the returned stream begins with that service's first packet of SFTP. The SFTP client, how long the
// stream stays open and which operations may use it stay with the application. Closing the stream ends the
// service by closing its input.
//
// Every failure to get the rights matches one of ErrDeclined, ErrWrong, ErrNotAllowed, ErrNoSudo, ErrNoServer,
// ErrRoot, ErrFailed and ErrUnsupported with errors.Is. An *Error with ErrFailed carries the end of what sudo
// said, which is untrusted text: Error quotes it, and an application that shows Detail itself escapes it.
//
// The package does not protect against other code that runs as the same user or as root on the host, which
// includes whatever the user's PATH finds as sudo.
//
// # Always enforced
//
// Only the sftp-server of OpenSSH, from a fixed list of its locations, runs with more rights, never the
// application or a command of its choice. The one exception is the shell of root that sudo starts to find and
// execute it. sudo is called with -k, so it neither uses nor leaves a cached credential. The person agrees
// before the stream is returned, also where sudo wants no password.
//
// The password goes to sudo on its standard input, once for each prompt, and only for a prompt that carries a
// random mark of this start. A password with a line break is refused. The bytes the Asker returns and the
// copy made of them are overwritten. The script switches shell tracing off and holds the mark only in two
// parts, so that text of start files, also one that repeats the script, counts neither as a prompt nor as an
// answer of the script, and nothing before that answer reaches the stream. What is read of such text and what
// is kept of the error output are bounded.
//
// Where Go reports a platform other than Unix, such as Windows, Device starts nothing and returns
// ErrUnsupported. Another Starter works there under the same checks.
//
// # Options
//
//   - Options.Ask: asks the person for the password or for consent. Default: nobody is asked, so Open
//     returns ErrDeclined wherever sudo could be used.
//   - Options.Starter: runs the script. Default: Device, on this host.
//   - Options.Patience: how long the script and sudo may say nothing the package knows before Open gives up
//     with ErrFailed; the time in Ask does not count. A negative value is an error. Default: one minute.
package sudosftp

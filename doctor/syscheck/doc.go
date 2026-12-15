// Package syscheck provides general checks of a system service for package doctor. Each constructor takes
// the check's identity (ID, Title, Area, Requires and Timeout of a doctor.Check; its Run is replaced) and the
// application's wanted state, and returns a doctor.Check. Every path, name and group comes from the
// application. The package keeps no state and runs no command while it checks.
//
// NewUnit checks the installed unit: present, equal to the unit the application embeds, valid by the rule the
// application passes, and not shadowed by a complete unit under /etc/systemd/system. NewState asks systemd
// whether the service is active and reports failed, inactive and restart-limit states with the text systemd
// gives. NewTmpfiles checks that the tmpfiles.d rule file equals the application's rule byte for byte. These
// three apply to Linux only and are unchecked elsewhere.
//
// NewPaths checks owner, group and mode of directories and files without following a link at the last
// component. A link in place of the path, a missing path and a wrong type are findings. Each deviating path
// is one finding with the ID suffix of its PathSpec. NewChannelDir applies the rule a service applies to its
// channel directory (localipc.ServiceEndpoint.CheckDir) without opening the channel and reports the reason
// of the refusal. NewReplacedProgram finds a running service whose process started from a program file that
// was replaced or removed since, by comparing the process's executable with the file on disk by device and
// inode (Linux). NewGroupMember checks that the operator is a member of the application's group, and tells
// a member of the database whose process lacks the group to log in again.
//
// A repair is offered where it is plain: NewUnit and NewTmpfiles write the application's file and run
// systemctl daemon-reload or systemd-tmpfiles --create, NewState resets the failed state and restarts the
// unit, NewPaths sets owner, group and mode of an existing path, NewChannelDir
// gives the channel directory to the service user and group and closes it to others, NewReplacedProgram
// restarts the unit. A repair is a doctor.Repair that needs root, shows its exact commands, and runs them one
// by one through a Runner, never through a shell. NewGroupMember offers none, since a membership grants
// access and the administrator decides on it.
//
// # Always enforced
//
// A path is examined with Lstat and never followed at its last component; a link is never accepted as the
// directory or file it points to. Links in parent directories are resolved. A repair that writes a file
// refuses a link or other non-regular file at the path, also when it appeared after the plan was shown, and
// never writes through it. NewUnit offers a repair only when the embedded unit passes the application's
// validation. Output of systemd is only read: its text is stripped of control characters and bounded, and
// never becomes part of a command. Unit names are checked against a plain pattern before they reach a command.
// Owner and mode are compared exactly, including setuid, setgid and sticky bits. The channel directory check
// applies the rule of Listen (localipc.ServiceEndpoint.CheckDir): owner against the service user (Listen
// checks against its own process, which runs as that user), group and mode equal. A repair refuses to run when
// its path became a link or, for the channel directory, stopped being a directory after the plan was shown,
// and offers nothing for a link, a missing path or a name that is not a plain account name. An invalid
// specification, an unknown account or an unreadable state is a finding of severity error, never a pass. Where
// the platform cannot answer (owner and mode outside Unix, the channel directory outside Linux and macOS, the
// executable of another user's process without root) the finding is unchecked with a reason.
//
// # Options
//
//   - UnitSpec.Validate: checks the installed unit, for instance around sysservice.ValidateUnit. Default: no check.
//   - UnitSpec.Root, TmpfilesSpec.Root: a prefix for the file paths and the shadowing directory. Default: the file system root.
//   - StateSpec.Query: asks systemd and returns its output. Default: ExecQuerier (systemctl show).
//   - UnitSpec.Runner, StateSpec.Runner, TmpfilesSpec.Runner: run the commands of a repair. Default: ExecRunner.
//   - PathsSpec.Root: a prefix for every path, to examine a copy of the tree. Default: the file system root.
//   - PathsSpec.LookupUser, PathsSpec.LookupGroup: resolve names to ids. Default: the system databases.
//   - PathSpec.Owner, PathSpec.Group: empty skips that comparison. Default: not compared.
//   - PathsSpec.Runner, ChannelSpec.Runner, ReplacedSpec.Runner: run the commands of a repair. Default: ExecRunner.
//   - ReplacedSpec.ProcRoot: the process information tree. Default: /proc.
//   - ReplacedSpec.Service: the unit the repair restarts. Default: no repair.
//   - GroupSpec.User: the operator. Default: the user of the process.
//   - GroupSpec.Database: returns the id and members of a group. Default: /etc/group, which does not see
//     groups that only a directory service provides.
//   - GroupSpec.ProcessGroups: the group ids of the process. Default: the groups of this process.
package syscheck

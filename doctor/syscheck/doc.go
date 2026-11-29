// Package syscheck provides general checks of a system service for package doctor. Each constructor takes
// the check's identity (ID, Title, Area, Requires and Timeout of a doctor.Check; its Run is replaced) and the
// application's wanted state, and returns a doctor.Check. Every path, name and group comes from the
// application. The package keeps no state and runs no command while it checks.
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
// A repair is offered where it is plain: NewPaths sets owner, group and mode of an existing path, NewChannelDir
// gives the channel directory to the service user and group and closes it to others, NewReplacedProgram
// restarts the unit. A repair is a doctor.Repair that needs root, shows its exact commands, and runs them one
// by one through a Runner, never through a shell. NewGroupMember offers none, since a membership grants
// access and the administrator decides on it.
//
// # Always enforced
//
// A path is examined with Lstat and never followed at its last component; a link is never accepted as the
// directory or file it points to. Owner and mode are compared exactly, including setuid, setgid and sticky
// bits. The channel directory check is the code Listen uses, so it is exactly as strict. A repair refuses
// to run when its path became a link or, for the channel directory, stopped being a directory after the plan
// was shown, and offers nothing for a link, a missing path or a name that is not a plain account name.
// An invalid specification, an unknown account or an unreadable state is a finding of severity error, never
// a pass. Where the platform cannot answer (owner and mode outside Unix, the channel outside Linux, the
// executable of another user's process without root) the finding is unchecked with a reason.
//
// # Options
//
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

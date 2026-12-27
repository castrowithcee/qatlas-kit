// Package snippetsync keeps several sources of snippets in one folder that all programs of a person on a device share,
// with a list that turns each on or off, and records the changes of a source in a Git repository on the device. Reading
// and changing the snippets of a source is the part of package snippets.
//
// # The folder
//
//	<folder>/
//	  sources.yaml     version: 1 and the list of the sources
//	  <name>/          one source for each entry, as package snippets describes it
//	    .git/          its repository, where Init made one
//	  local/           reserved for data that belongs to this device alone, never a source
//	  backups/         older contents of sources.yaml
//
// The application names the folder, the package has no default. The list looks like this:
//
//	version: 1
//	sources:
//	  - name: own
//	  - name: team
//	    address: https://example.com/team/snippets.git
//	    disabled: true
//
// The name is that of the folder and never changes. It has the letters a to z, digits, - and _, begins with a letter
// or a digit and has at most 64 characters. Two names that differ only in capital letters are the same. The names
// local and backups are reserved, in any spelling, and so are the names Windows keeps for devices. The name to show is
// the one the source has itself.
//
// The address says where the repository comes from: https://host/path, ssh://user@host/path, user@host:path, or an
// absolute path on this device, which is meant for tests. An address with a login is refused with ErrCredentials, also
// where it holds only a user name for https: Git has its own ways to log in. CheckAddress and CheckName check an input
// before it is used.
//
// Unknown keys and comments stay when a program changes the list. Blank lines between entries are lost. A damaged list
// is a *snippets.FormatError with nothing read from it. A list of a newer version is a *snippets.NewerError. Neither is
// ever written. Without a version it is read as version 1.
//
// # The repository of a source
//
// Init makes the repository, with the branch main, or takes one that is there on the branch it is on. Commit then
// records the folder as it is, no matter whether this package, another program or a person changed it, and makes no
// commit where nothing changed. A program that calls it after each change gets a commit for each. What was changed
// meanwhile without it comes with the next one. The message names the file, or the number of files.
//
// Both need the installed git and return ErrNoGit without it. The sources can be read and changed all the same, and a
// later Init and Commit take up what is there. Both refuse a source that package snippets does not write, as it is of a
// newer version.
//
// Some files never get into a commit: the folder for the work of package snippets, what editors and systems leave
// behind, such as .DS_Store, a name that ends with ~ and the swap files of vim, and what the .gitignore of the source or
// the configuration of the user makes Git ignore. A repository within the folder is left out as well, and a link is
// recorded as a link. Contents are recorded as they are, without the settings of the user for line breaks. Only
// attributes such as text in a .gitattributes of the source itself count. Programs for filters never run, so a file for
// Git LFS is recorded in full.
//
// A commit has the user.name and user.email of the configuration of Git. Where one of them is missing, that commit has
// the name Snippets, and nothing tells the account or the computer.
//
// Commit touches nothing while a person works in the repository, and the error tells why: ErrUnfinished for a merge,
// rebase, cherry-pick, revert, bisect or conflict that is not finished, ErrOtherBranch for another branch than the one
// Init recorded, ErrDetached for none, and ErrBusy while another Git holds its lock. A lock file that an interrupted Git
// left stays, as nobody can tell whether it is still in use, and ErrBusy names it.
//
// # Several programs at a time
//
// Commit holds the lock under which package snippets writes, and the one Git takes for its index. So no commit sees half
// of a change, and two commits come one after the other. Reading a source waits for neither. A change waits for a commit
// that is being made. A cancelled Commit changes nothing, or is finished if it was about to end. Only the wait for
// another program that changes the source cannot be cancelled. It lasts for moments.
//
// # Always enforced
//
// Every call of Git runs under the same conditions, whatever is configured. It takes only the repository of the source,
// never one around it, and of the variables GIT_* only those that name the configuration and the login of the user. It
// runs no hook, no program for a filter and no file system monitor, signs nothing, enters no submodule and starts no
// clean-up in the background. It has no terminal and opens no window for a password. It reaches no other repository.
// What it returns is limited in size. A cancelled call ends with every process it started.
//
// The names and addresses in the list are checked when it is read and before it is written, and no error repeats an
// address that was refused. Messages of Git lose control characters and the login and query of an address. No secret
// goes into the list. The history is never rewritten.
//
// # Options
//
// The package has no options. The folder comes with New.
package snippetsync

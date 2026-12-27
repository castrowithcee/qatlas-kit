// Package snippetsync keeps several sources of snippets in one folder that all programs of a person on a device share,
// with a list that turns each on or off, records the changes of a source in a Git repository on the device, and
// transfers them from and to a remote on any Git server. Reading and changing the snippets of a source is the part of
// package snippets.
//
// A program begins with New and Add. Init and Commit keep the history of a source on the device, Connect gives it a
// remote, and Sync brings both to the same state. State tells how that stands. If two devices changed the same snippet,
// both versions stay.
//
// # The folder
//
//	<folder>/
//	  sources.yaml     version: 1 and the list of the sources
//	  <name>/          one source for each entry, as package snippets describes it
//	    .git/          its repository, where Init or Sync made one
//	  local/           what belongs to this device, such as its tokens and deploy keys, never a source
//	  backups/         older contents of sources.yaml
//
// The application names the folder, the package has no default. The list looks like this:
//
//	version: 1
//	sources:
//	  - name: mine
//	    own: true
//	  - name: team
//	    address: https://example.com/team/snippets.git
//	    disabled: true
//
// The name is that of the folder and never changes. It has the letters a to z, digits, - and _, begins with a letter
// or a digit and has at most 64 characters. Two names that differ only in capital letters are the same. The names
// local and backups are reserved, in any spelling, and so are the names Windows keeps for devices. The name to show is
// the one the source has itself.
//
// A source with own: true belongs to the person, and everything in it counts. Any other source is taken for one of
// others and limited to snippets and scripts, as described below, also where it has no address, such as one that was
// disconnected. A source without an address is never transferred.
//
// The address says where the remote lies: https://host/path, ssh://user@host/path, user@host:path, or an
// absolute path on this device, which is meant for tests. An address with a login is refused with ErrCredentials, also
// where it holds only a user name for https: the section on private remotes tells how to log in. CheckAddress and
// CheckName check an input before it is used.
//
// Unknown keys and comments stay when a program changes the list. Blank lines between entries are lost. A damaged list
// is a *snippets.FormatError with nothing read from it. A list of a newer version is a *snippets.NewerError. Neither is
// ever written. Without a version it is read as version 1.
//
// # The repository of a source
//
// Init makes the repository, with the branch main, or takes one that is there on the branch it is on. A source with an
// address gets it from Sync, so that it does not begin with another history than the remote. Commit then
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
// In a source of others only the file and the two folders of package snippets are recorded, without files whose names
// would not come to the folder either. There no .gitignore and no .gitattributes count.
//
// A commit has the user.name and user.email of the configuration of Git. Where one of them is missing, that commit has
// the name Snippets, and nothing tells the account or the computer.
//
// Commit touches nothing while a person works in the repository, and the error tells why: ErrUnfinished for a merge,
// rebase, cherry-pick, revert, bisect or conflict that is not finished, ErrOtherBranch for another branch than the one
// Init recorded, ErrDetached for none, and ErrBusy while another Git holds its lock. A lock file that an interrupted Git
// left stays, as nobody can tell whether it is still in use, and ErrBusy names it.
//
// # The remote
//
// Connect gives a source a remote, empty or with snippets. A source of others comes to the list with Add and its
// address. Sync does everything else: it records the folder, gets the commits of the remote, merges them with the ones
// that are new here and transfers the result. The branch is the main branch of the remote, whatever its name. Nothing is
// ever forced, and no history is written anew.
//
// Sync runs as long as the network needs, so an application calls it in the background and cancels its context to end
// it. The first question to a server ends after a minute, and a connection on which nothing arrives after about a
// minute. There is no limit for a large transfer that goes on: that is the part of the context. A cancelled or failed
// Sync leaves the folder on the old state or on the new one. If the program is killed while the files get their places,
// the next Commit or Sync puts them in order.
//
// Disconnect takes the remote away and keeps the snippets, the history and the deploy key, which a further Connect uses
// again. Remove deletes a source of others with its folder and its deploy key, and refuses that with ErrNotTransferred
// while something in it is nowhere else. The key goes last. If that alone fails, the error says so, Keys still names it
// and RemoveKey takes it. Tokens stay in both cases, as they belong to a host and not to a source. Unsent tells before
// either one whether something in a source is nowhere else.
//
// # Private remotes
//
// Each call begins with the login of the user: the helpers for credentials, the agent and whatever else Git and ssh are
// configured with. Only where that does not suffice to read, or to change, come the ones that are stored for this
// package on the device, first the deploy key of the source and then the token for the host. The key comes first because
// it opens less. A login does not suffice if the server refuses it, allows only reading where a change is to be
// transferred, or says that there is no such repository, as many do for a stranger. If the server for ssh has a key that
// is not known, the token is still tried, as it does not go over ssh. If the server does not answer at all, no other
// login is tried. One transfer stays with the login that worked. The next one begins anew, so a login that is
// repaired is used at once. If all fail, the error names each.
//
// A token belongs to a host. SetToken stores it, and it opens each source on this host that the server lets it open.
// TokenHost tells the host for an address. Two hosts are the same without regard to capital letters, a dot at the end,
// the port 443 and the spelling of an address of IPv6. Any other port is another host. An address for ssh is turned into
// one for https on the usual port, as the port of ssh says nothing about it. A server that has https on another port
// needs an address for https. A name that only the configuration of ssh knows, such as work in work:team/snippets.git, is
// not looked up there: only a token for the host work would count, and it would go to https://work.
//
// A deploy key belongs to one source on one device. MakeKey makes it, of the kind ed25519, and returns the public part,
// which the person gives to the server. PublicKey shows it again. The private part stays here. An address for https is
// turned into one for ssh with the user git on the usual port. An address for ssh stays as it is, and a name from the
// configuration of ssh still works. ssh gets the deploy key alone: no agent and no other key. Of the configuration of ssh
// hold only the host, port, user, the way through other servers and the files with the known keys of servers. A server on
// the way finds no configuration, so its name must be a real one. The key needs OpenSSH, which also takes the place of
// PuTTY where that is configured.
//
// CheckAccess finds out whether all of this suffices to read and to change the remote, and changes nothing there. Call it
// after a login was stored or removed, as State knows only what was found out before. Tokens and Keys list what is
// stored, as hosts and as names of sources. RemoveToken and RemoveKey delete it from the device. The person takes it back
// at the server.
//
// Without WithTokenStore a token is a file of its own in the folder local, and so is each deploy key. They are not
// encrypted. Only the user may read them, on Windows through the access list, and any program of the user can. There is
// no copy of an older one. A .gitignore in that folder keeps them out of a repository around the folder of the sources.
// The store of an application gets and returns tokens as bytes. If it fails, as a vault that is locked, the error is an
// ErrTokenStore with the one of the store within it, and never says that there is no token.
//
// Git gets a token through a helper for credentials and the environment of that one call. Other programs of the same
// user can read the environment of a process while it runs. The bytes of a token and of a private key are overwritten
// after use. The copies that Go makes for the environment and for parsing cannot be.
//
// Known limits: with a token, Git sends no header from http.extraHeader, as it could hold another login. Before Git 2.46
// a login in ~/.netrc that the server knows but does not let in stands before the token. With a curl before 7.83 a
// token could follow a redirect to another port of the same host.
//
// # Changes on both sides
//
// Where both sides have commits the other one does not have, or no common history at all, Sync makes a merge commit with
// both as its parents. It compares each file with the last common state:
//
//   - What only one side made, changed or deleted is taken over, and what both changed in the same way counts once.
//   - What one side deleted and the other one changed stays, with the change.
//   - A snippet that both sides changed in different ways, or made with the same ID, stays in both versions. One keeps
//     the ID, and the other one gets a free ID with a number, such as release-install-2, and the same number in its
//     name, such as Release install (2). Lines are never mixed within a file.
//   - A script and its metadata count as one thing and stay together. A second version is backup/db-2.sh, with the
//     number also in the name in its metadata.
//   - A snippet that only one side made or changed goes on with the script of that side, so its reference follows a
//     script that got another path. One that is the same on both sides keeps its reference.
//   - Of a damaged snippet and one that can be read, the second keeps the ID. Damaged ones stay byte for byte, and so
//     does any other file of the own source, such as README-2.md. No file ever gets the marks of a conflict.
//   - Of qatlas-snippets.yaml there is only one. The newer format version wins. With the same version, one with a name
//     wins, and of two names always the same one. This is the only file of which a version can be left in the history
//     alone.
//   - Where a file on one side has the name of a folder on the other, the file gets a number. If it is one that may not
//     get another name, which is qatlas-snippets.yaml or, in a source of others, a file outside of the snippets and
//     scripts, nothing is changed and the error is an ErrDiverged. A person has to rename one of the two.
//
// Which version keeps its place follows from the contents alone, so it is the same on every device. A device that did
// not see the result yet comes to the same one, and a further Sync makes no more copies. If one device changes a
// snippet again while another one settles the conflict, the new change goes to the version it was made on, also under its
// number. A person who wants only one of two versions deletes the other. A name that is too long is cut, and one that
// some system does not allow becomes file-2. In a source of others everything outside of the file and the two folders
// stays as the remote has it.
//
// # What comes to the folder
//
// This package writes the files itself from the contents in the repository. In the own source that is every file, with
// what a .gitattributes there says about line breaks and encoding. A link comes only if it stays inside the source, and
// not on Windows. From a source of others come only the file with the version, and the snippets and scripts, byte for
// byte. These stay out:
//
//   - links, submodules and everything outside of the file and the two folders,
//   - names that begin with a dot, and those that lead into a repository or into the folder for the work on some system,
//   - names Windows or macOS do not allow or spell in another way, and the second of two that differ only in capital
//     letters, also in the name of a folder. In the own source this holds only on the system it concerns,
//   - names with characters nobody sees, more than ten parts, or parts of more than 200 bytes,
//   - texts that end with .md, as an agent that works in the folder could take them for its instructions,
//   - files above 1 MiB, and more than 7000 files.
//
// What stays out stays in the repository and on the remote as it is. The index has the mark skip-worktree for it, so
// Git shows a person no deletion. State.LeftOut names the files. A file that a person puts at such a place is not
// recorded, and neither is one outside of the snippets and scripts in a source of others.
//
// A file that Git ignores, or that was changed since the last commit, is never overwritten. The first stays, and the
// one from the remote stays out. The second becomes a commit first. A commit of the remote whose qatlas-snippets.yaml
// is of a newer version, or damaged, is not taken, as nothing could be changed after it.
//
// # State and rights
//
// State tells whether the source is up to date or has something for the remote, and why the last transfer failed:
// ErrUnreachable, ErrNoAccess, ErrTokenStore, ErrReadOnly, ErrRejected, ErrDiverged, a *HostKeyError or an error with the
// text of Git. It asks no server, waits for no lock, and knows what the last transfer found out after a restart too. The
// kind of an error comes from the messages of Git, curl and ssh. A message that is not known stays an error with its
// text. A server that hides a repository from a stranger says that there is none, so this is such an error.
//
// The first transfer finds out whether the remote may be changed, with a push that changes nothing. After that each
// transfer of a change does, and CheckAccess. A protected branch refuses only the real one, which is an ErrRejected. The
// change then stays a commit on the device, and each Sync tries again. The same holds for a change of a source that may
// only be read: new commits of the remote still come and are merged with it.
//
// # Keys of servers
//
// ssh never takes a key it does not know, even if its configuration allows it. The error is a *HostKeyError with the
// fingerprint. After the person agreed, AcceptHostKey takes exactly this key into the known_hosts file that ssh is
// configured with. A host that ssh knows with another key has a changed one, also if the kind of the key is another.
// AcceptHostKey refuses that, and a person has to look into it with the tools of ssh.
//
// Everything else in the configuration of ssh holds, but for a deploy key: the agent, the file of ssh itself,
// core.sshCommand, GIT_SSH_COMMAND and GIT_SSH. Known limits: a program in the place of ssh that sets these options
// itself, and the servers on the way that ProxyJump names, follow their own configuration. PuTTY is told not to ask, but
// its unknown keys are errors with its text.
//
// # Several programs at a time
//
// Commit holds the lock under which package snippets writes, and the one Git takes for its index. So no commit sees half
// of a change, and two commits come one after the other. Reading a source waits for neither. A change waits for a commit
// that is being made. A cancelled Commit changes nothing, or is finished if it was about to end. Only the wait for
// another program that changes the source cannot be cancelled. It lasts for moments.
//
// Sync holds these locks only while it commits and while files get their places, never while it waits for the network.
// Two transfers of one source come one after the other, under a lock of their own.
//
// # Always enforced
//
// Every call of Git runs under the same conditions, whatever is configured. It takes only the repository of the source,
// never one around it, and of the variables GIT_* only those that name the configuration and the login of the user. It
// runs no hook, no program for a filter and no file system monitor, signs nothing, enters no submodule and starts no
// clean-up in the background. It has no terminal and opens no window for a password, and ssh asks nothing. Only a
// transfer reaches another repository, with https and ssh or, for a path on this device, as a file. What a call
// returns is limited in size. A cancelled call ends with every process it started.
//
// A repository is not trusted. Git checks no file out, no link is followed on the way to a file, and the rules above
// hold for each name before it is written.
//
// The names and addresses in the list are checked when it is read and before it is written, and no error repeats an
// address that was refused. Messages of Git lose control characters and the login and query of an address. The history is
// never rewritten.
//
// No token and no private key ever stands in an argument of a process, in an address, in the configuration of a
// repository, in the list, in a message or in a trace that the user has configured for Git. A message in which the server
// repeats a token loses it. A token goes only to the host and port it is stored for, only with https and a valid
// certificate, whatever the configuration of the user says about addresses, redirects and certificates. No helper of the
// user gets it to keep. Tokens with control characters are refused. A deploy key is never replaced, and a file for a
// secret is private before anything is written into it.
//
// # Options
//
//   - WithTokenStore: keeps the tokens in a TokenStore of the application, such as its vault. Default: one file for each
//     host in the folder local, which only the user may read. Deploy keys always lie there, as ssh needs a file.
package snippetsync

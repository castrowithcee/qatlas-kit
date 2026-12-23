// Package installer renders the release installers install.sh, for Linux, macOS and WSL, and install.ps1,
// for Windows, of a caller-supplied program.
//
// By default the scripts install without administrator rights: install.sh into ~/.local, install.ps1 into
// %LOCALAPPDATA%\Programs\<program>. They download the archive of the running platform with checksums.txt
// and the signature file from the release, verify the signature with ssh-keygen against the trusted keys
// embedded at render time, require the archive to be listed exactly once in checksums.txt with a matching
// SHA-256, and only then extract it next to the target. The program is moved into place last. They
// install bin/<program> (bin\<program>.exe on Windows), the section 1 manpages under share/man/man1 and
// the regular files under share/doc/<program>, and touch nothing else except the PATH entry.
//
// None of the checks can be switched off: a missing ssh-keygen, an invalid signature, a missing or
// duplicate checksum and a mismatching archive each abort before the installation changes. The
// environment variables <PREFIX>_VERSION, <PREFIX>_INSTALL_BASE_URL and <PREFIX>_INSTALL_PREFIX, with
// <PREFIX> the program name in upper case, select a release, a download mirror and the installation
// prefix; none of them changes which key is trusted. install.ps1 also reads
// <PREFIX>_INSTALL_USER_PATH_FILE, a file that stands in for the user PATH in the registry, for tests.
//
// # Post-install step
//
// With [Params.PostInstall], install.sh and install.ps1 run the installed program as the installing user
// with exactly those arguments after a successful installation: after the signature and checksum checks,
// the replacement of the program and the PATH change. The step may ask questions at the terminal, also
// when install.sh is piped from curl: the script is then its standard input, so install.sh gives the step
// /dev/tty if that can be opened and empty input otherwise, never the script. install.ps1 starts the step
// in the console of the session. Each argument is passed as its own word and never evaluated by a shell. It
// must be non-empty printable ASCII and the list must not be empty; [Params.Service] has its own
// [Service.PostInstall] and cannot be combined with it. Without it the installers are unchanged. A failing
// step leaves the installation in place, but the installer says that the step failed, names the command to
// repeat it and exits non-zero without the next step line.
//
// The caller supplies the program name, the releases URL, the signature namespace, the name of the
// signature file, the trusted Ed25519 keys and the built targets. The installers are release assets
// themselves, so checksums.txt has to list them and its signature covers them.
//
// # System service variant
//
// With [Params.Service], install.sh installs the program as a systemd service that runs as its own system
// user, and install.ps1 is refused. The program name must also be a valid service user name and the
// supplementary groups pass [sysservice.ValidateGroups]; only linux/amd64 and linux/arm64 targets are
// allowed. The script runs as root through sudo and installs to the [sysservice.InstallPaths]; manpages
// and documents go under /usr/local/share. Before any change it checks root, Linux, a running systemd,
// the architecture, the required commands, the supplementary groups and, for AddInstallingUser, SUDO_USER;
// it then downloads and verifies the release as above into a private temporary directory and requires
// bin/<program> and the unit at [sysservice.UnitEntry] as regular files. Only then does it create the
// group and user <program> if missing, add missing supplementary groups, create /etc/<program> if missing,
// replace unit, manpages, documents and program in this order and enable and start, or on an update
// restart, the service. If [Service.PostInstall] is set, the script then runs the installed program as root
// with exactly those arguments, each passed as its own quoted word and never evaluated by a shell, on a fresh
// install and on an update, and shows its output. A failing step leaves program and unit installed and the
// service started, but the script prints that the installation is in place and the post-install step failed,
// names the command to repeat it and exits non-zero without the report. Each argument must be non-empty
// printable ASCII and the list must not be empty. A fresh install, one without the installed unit, adds
// SUDO_USER to the group <program> if AddInstallingUser is set; an update changes no membership of a person.
// The script never touches /etc/systemd/system: it warns when a unit there hides the installed one and leaves
// drop-ins alone.
//
// With --uninstall instead of a version, the script downloads and verifies nothing. Before any change it
// checks root, Linux, a running systemd, the commands it needs and a regular unit file; without one it
// fails as not installed. It then runs systemctl disable --now, so a failure leaves everything in place,
// removes the program, the unit, the manpages <program>.1 and <program>-*.1 and the regular files of
// /usr/local/share/doc/<program>, removes that directory only if it is then empty and runs systemctl
// daemon-reload. It never deletes a symbolic link, follows none and touches nothing inside a symlinked
// directory. /etc/<program>, /var/lib/<program>, drop-ins and a unit in /etc/systemd/system, the user and
// the group stay: the script prints the rm -r, userdel and groupdel command for each that exists and runs
// none of them.
//
// A release may offer an installation for one user besides the service: a second script of the default
// variant, rendered without Service from all linux and darwin targets, with its release file name in
// [Params.ScriptName] and the archive paths that belong to the service only in [Params.OmitFiles]. The
// install.sh of the service is then rendered from the linux targets.
//
// The script reads <PREFIX>_VERSION and <PREFIX>_INSTALL_BASE_URL but no installation prefix.
// <PREFIX>_INSTALL_ROOT exists for tests only: it is prepended to every host path the script reads or
// writes, but not to commands, the trusted keys or the home directory recorded for the service user.
package installer

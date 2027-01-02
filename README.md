# Qatlas Kit

Qatlas Kit is a Go module with reusable building blocks for terminal and command-line applications: CLI output
and diagnostics, terminal user interface texts and preferences, configuration files, hash-chained logs, local
processes and channels, an encrypted vault, and signed updates and releases. Several independent applications
build on it, so a fix, especially a security fix, reaches each of them with a version upgrade.

## Building on the kit

The kit is a store of building blocks, and its demo `cmd/tuidemo` is not a template for an application. Start
with [AGENTS.md](AGENTS.md), whether you build alone or with an agent.

## Packages

One line per package, in alphabetical order. The package documentation holds the contract.

- [`approval`](approval): binds the use of a secret to a state a person approved, with fingerprints, a sealed approvals file and a readable diff.
- [`archive`](archive): packs files and folders into zip, tar.gz and further tar archives, and reads and unpacks them without letting an entry out of the target folder, over narrow interfaces to the files.
- [`archtest`](archtest): checks import boundaries, forbidden names, key literals and text catalogs of a module's source against exceptions that can only shrink.
- [`auditlog`](auditlog): appends entries to daily files linked by a signed hash chain and verifies, reads and aggregates them.
- [`background`](background): starts a detached background process and waits for its report.
- [`browser`](browser): opens a checked web address in the browser of the user without a shell and tells when no browser would be seen, such as over SSH.
- [`checksum`](checksum): computes the SHA-256 checksums of files on any host, by the way itself or a program of a remote host where one can, so that the files stay there, and else by reading them.
- [`cli`](cli): maps errors to exit codes and diagnostics, checks the confirmation of commands and prints log lines in colour.
- [`cmd/changedtests`](cmd/changedtests): prints the test functions that a diff against a base revision adds or changes, started in the root of a Go module with `go run github.com/castrowithcee/qatlas-kit/cmd/changedtests@<version> <base>`.
- [`cmd/previewdemo`](cmd/previewdemo): shows a local file and its folder in the browser to try the preview, in the normal or the safe view, started with `go run ./cmd/previewdemo <file>`.
- [`cmd/releasebuild`](cmd/releasebuild): runs `release/releasebuild` for the module in the current directory.
- [`cmd/tuidemo`](cmd/tuidemo): shows the terminal building blocks at work with invented data, started with `go run ./cmd/tuidemo`. It is not a template, see [AGENTS.md](AGENTS.md).
- [`cmd/webdemo`](cmd/webdemo): serves a small browser interface on loopback to try the one-time-code sign-in with invented content, started with `go run ./cmd/webdemo`.
- [`cobracli`](cobracli): applies the shared flags, help, version and error conventions to a Cobra command tree.
- [`codelimits`](codelimits): keeps the limits of long files and functions, for all projects and per project, with exceptions and a frozen list, in one YAML file that several programs can share, on this or another host, and lists what of a measurement is over them.
- [`codemetrics`](codemetrics): measures the content of a source file: lines, Unicode characters and an estimate of the tokens, code, comment and blank lines by language, the longest comment blocks, test files and the length and complexity of functions, without binary and generated files, also for all files of a project on this or another host, with their changes in git and the reuse of earlier results.
- [`configfile`](configfile): writes configuration documents atomically, with locking, transactions and backups.
- [`diskusage`](diskusage): finds out what takes the room below a folder of any host of `fsys`, with interim results, hard links counted once and folders it could not read marked; on another host the `du` there counts.
- [`docker`](docker): reads containers from a Docker Engine over its Unix socket, groups them by Compose project, finds those that use a path, shows the details of a health check, reads their CPU and memory use, streams their logs and events, starts, stops and restarts them and waits until they are healthy.
- [`doctor`](doctor): registers checks of a host, reports findings with cause and next step as text or JSON, and, with a Cobra command to attach, repairs them after a plan and one question or `--confirm`; only repairs marked harmless run at a terminal without asking.
- [`doctor/doctorview`](doctor/doctorview): shows the findings of `doctor` in the terminal user interface, sorted by severity with their details, runs the checks again and repairs a finding after a confirmation, or at once where its repair is marked harmless, through an executor the application supplies.
- [`doctor/syscheck`](doctor/syscheck): general checks of a system service for `doctor`: the installed unit, its state at systemd, the tmpfiles rule, owner, group and mode of paths, the channel directory, a running program that was replaced and the operator's group, with repairs where they are plain.
- [`exteditor`](exteditor): hands a text to the user's editor on a private copy and returns the checked change, also as root for a target user.
- [`extprogram`](extprogram): fetches a foreign program in a fixed version over https, checks it against its SHA-256 and lays it unpacked into a folder of the user.
- [`favorites`](favorites): keeps bookmarks of files and folders on any host in one YAML file that several programs can share, and keeps comments and unknown keys when it writes.
- [`filelock`](filelock): provides an exclusive whole-file lock across processes.
- [`fileops`](fileops): creates, renames, copies, moves, deletes to the trash, restores and changes rights, owner and attributes of files over `fsys`, with conflicts, progress, stop and undo, and also with the rights of root.
- [`fileretry`](fileretry): repeats a file operation that fails only because another process holds the file.
- [`filesearch`](filesearch): finds files and folders below a folder of any host of `fsys` by a part of their path or by a name with `*` or a regular expression, with matches while the tree is still read, without system folders such as `/proc`, and only where asked with the `find` and Git of the host, with low priority or without network drives.
- [`fsys`](fsys): the contract for the files and commands of a host, with one kind of error for every way, paths, locations and the rights of Windows.
- [`fsys/archivefs`](fsys/archivefs): shows what an archive holds as folders and files below its path, for reading only, over any way of `fsys`.
- [`fsys/fsystest`](fsys/fsystest): checks in tests that a way to a host keeps the contract of `fsys`.
- [`fsys/local`](fsys/local): the way of `fsys` to this device, which replaces nothing unasked, keeps owner, permissions and hard links when it writes into a file, runs commands and tells where network drives are.
- [`fsys/memfs`](fsys/memfs): a host in memory that keeps the contract of `fsys` and can be told to fail, for tests.
- [`fsys/recyclebin`](fsys/recyclebin): finds and makes the Recycle Bins of Windows on this device.
- [`fsys/sftp`](fsys/sftp): the way of `fsys` through the SFTP service of OpenSSH, which it starts on a host or is handed while it runs, also with the rights of root.
- [`fsys/winacl`](fsys/winacl): reads and changes access control lists, owners and attributes as Windows stores them, on every platform.
- [`git`](git): reads, changes and clones repositories with the installed Git, on this device or on a host behind `fsys`, without running anything a repository names while it only reads.
- [`helppages`](helppages): loads Markdown help pages from an `fs.FS`, checks them and that they cover every screen, and splits their text into blocks a user interface can draw.
- [`helptopics`](helptopics): shares plain-text help topics and terms between CLI, TUI and manpage.
- [`highlight`](highlight): turns a text and its file name into the sections a text view draws in its syntax roles, for YAML, env files, JSON, INI, TOML, shell and Dockerfile.
- [`highlight/code`](highlight/code): highlights programming languages such as Go, Python, PHP, JavaScript, TypeScript, Markdown, SQL, HTML and CSS next to the formats of `highlight`, with the lexers of chroma, which only an application that imports this package carries.
- [`hostmetrics`](hostmetrics): measures CPU, memory, swap, file systems, network traffic and GPUs of the host, with every value marked available or not and without cgo. Linux and Windows deliver all of them, macOS all but the CPU.
- [`httpx`](httpx): provides a client without redirects, bound cursors, status classes and bounded reading of answers.
- [`i18n`](i18n): holds the language choice of an application and the lookup of its texts.
- [`jobs`](jobs): runs long work in the background, at most two jobs on the same host, with progress, failures, stop and retry.
- [`jsonschema`](jsonschema): checks JSON values against a strict subset of JSON Schema and names the first violation.
- [`localipc`](localipc): provides a local channel between processes of one user and the channel of a system service, both with checked peer identity.
- [`logline`](logline): tells the parts of a log line apart, such as the time, the level and an address, for the colours of a log view and of printed lines.
- [`manpage`](manpage): adds help topics to a manpage generated from a command tree.
- [`markdown`](markdown): splits a Markdown text into blocks and inline spans that know where in the text they come from, for a user interface to draw.
- [`mcpserver`](mcpserver): serves tools to a local agent over MCP on stdio, checks each call's arguments against the tool's schema, and bounds message size and concurrent calls.
- [`notify`](notify): delivers notifications over a signed webhook, Slack, Telegram and SMTP with retries, spacing and redaction, receives replies to a Telegram bot by long polling, and verifies webhook signatures.
- [`output`](output): renders ordered results in the CLI output formats and defines the shared error codes.
- [`pdf`](pdf): opens a PDF of any reader, tells the number and sizes of its pages and renders a page as an image in the size asked for, with PDFium in a WebAssembly sandbox without cgo, limits for file, pixels and memory and its own errors for damaged, too large and protected documents; it adds about 11 MB to a program.
- [`picture`](picture): recognises PNG, JPEG, GIF and WebP by the content, names format and size, and decodes the image within limits of pixels and file size, a JPEG turned by its orientation.
- [`preview`](preview): shows the files of one folder in the browser of the user over loopback, with a one-time address per file, a safe view without scripts and Internet or a normal one, fixed host, key and hidden-file checks and the line for an SSH port forward.
- [`projectpath`](projectpath): expands, resolves and compares paths, finds Git working tree roots, suggests completions for a typed path and searches below a start path for a name part.
- [`ptytest`](ptytest): runs a program at a pseudo-terminal or pseudo console in tests, types input and waits for its output.
- [`ratelimit`](ratelimit): spaces the requests of one credential, holds them when the remote side asks to wait, and counts units per key in a sliding or daily window.
- [`redact`](redact): replaces registered secret values, also quoted or JSON-escaped, in text, errors and writers.
- [`release`](release): verifies signed release checksums and archive contents offline.
- [`release/installer`](release/installer): renders the install.sh and install.ps1 installers of a signed release.
- [`release/releasebuild`](release/releasebuild): builds reproducible release archives, installers and checksums.txt, and documents the reusable release workflow.
- [`release/releasetest`](release/releasetest): builds signed test releases and serves them from a local release server in tests.
- [`secretfill`](secretfill): generates passwords, keys and UUIDs from `crypto/rand` and finds the empty values and placeholders of env and Compose files that need one.
- [`selfupdate`](selfupdate): selects, verifies and installs signed releases of the running program.
- [`snippets`](snippets): reads, checks and changes stored commands and texts, as a folder with one YAML file for each snippet that suits a Git repository or as a single file, with comments and unknown keys kept, gives a snippet in the language asked for where its file has a translation, takes a single file over into such a folder, lists and changes scripts that lie beside the snippets, makes an own version of a snippet or script of another source, renames one with every reference to it and builds its call for `sh` and PowerShell, and turns a command with placeholders into a safe call for `sh`, as a script that takes the values as arguments or as a line with the values quoted.
- [`snippets/snippetlist`](snippets/snippetlist): makes one list of the snippets and scripts of all sources, own ones first and the last used on top, with search, filters and counts of what is left out, lets an own version stand in for its original, remembers use and confirmations for all tools on a device, gives each entry in the language of the tool where it has a translation, asks for a confirmation of each content of others, and tells whether a text looks like a password or token.
- [`snippets/snippetmanage`](snippets/snippetmanage): shows the sources of snippets of `snippets/snippetsource` as a window or a page of the settings, connects, adds, switches, transfers, disconnects and removes them with keys and mouse, asks before anything is lost, shows each running action with a way to cancel it and every failure with its reason and next step, in English and German, with a help page.
- [`snippets/snippetpick`](snippets/snippetpick): lets a person choose a stored command, text or script of all sources in a list with search and filters, in a window or under the input line of a shell, asks for the values of its placeholders, shows what others wrote in full before a tool runs it, hands the tool the finished call or an editable line, and writes and changes snippets and scripts in a form with a row for each placeholder, keeps what the form does not show, makes an own version of what others wrote, and asks before it saves what looks like a password.
- [`snippets/snippetsource`](snippets/snippetsource): tells without a user interface how the own collection and the other sources of a folder stand and which actions they allow, connects, adds, transfers, disconnects and removes them, takes back or keeps visible a connection that did not finish, and gives every failure a kind and a next step.
- [`snippets/snippetsync`](snippets/snippetsync): keeps several sources of snippets in one folder that all tools on a device share, with a list that names them and turns each on or off, records every change of a source as a commit in a Git repository on the device and transfers it from and to a remote on any Git server, with the installed `git` and its login or, where that does not suffice, a deploy key of the source or a token for the host, both kept on the device alone, keeps both versions of a snippet or script that two devices changed, takes only snippets and scripts from a repository of others, tells the state and the rights of each source without the network, and runs no hooks or filters, asks nothing in the terminal and accepts no unknown SSH host key by itself.
- [`sqlite`](sqlite): opens an embedded SQLite database without cgo, migrates its schema in numbered steps and backs it up first.
- [`sudosftp`](sudosftp): starts the SFTP service of OpenSSH with the rights of root through sudo, on this or another host, and returns its data stream.
- [`sysservice`](sysservice): lays out a systemd system service for a program, checks its unit file and restarts the service after a self-update.
- [`sysservice/launchd`](sysservice/launchd): installs, checks, starts, stops, restarts and removes a program as a launchd daemon on macOS with its own hidden account, and restarts it after a self-update.
- [`sysservice/winservice`](sysservice/winservice): installs, checks, starts, stops, restarts and removes a program as a Windows service under its own virtual account, runs the program under the service control manager and restarts the service after a self-update.
- [`tcppeer`](tcppeer): tells which user of the host is at the other end of a TCP connection accepted on loopback, as the system records it.
- [`textsearch`](textsearch): finds text in the files below a folder of any host of `fsys`, with matches while it still searches, reading the files itself or, only where asked, with `rg` or `grep` of the host, with low priority or without network drives.
- [`transition`](transition): runs the registered transitions of a release once per host, with a log, a lock, a backup before each transition and the rollback of the whole run when one fails.
- [`trash`](trash): puts entries into the trash of the host they lie on, that of the user or of root, lists them, restores them and deletes them for good, on Linux, macOS and Windows.
- [`treediff`](treediff): compares two folders with everything below them, each on a host of its own, first by size and time and on demand by content, and never counts what it could not read as the same.
- [`tui`](tui): provides the text catalogs, themes, styles, basic widgets, key table, frame with tabs, a line of tabs for open documents, focus zones and footer, mouse targets, command line, lists, filter bar, forms, dialogs, a chat with a multi-line input, a file browser over entries the application supplies, a read-only text view with search and masked sections, a view of formatted Markdown with search and links, a text editor with undo, selection, search and replace, syntax colours and a formatted display of Markdown, help and explanations of a terminal user interface.
- [`tui/hostusage`](tui/hostusage): builds the values of the usage line of a `tui` frame from a `hostmetrics` snapshot.
- [`tui/icons`](tui/icons): brings the general icon set of `tui` with its pictures, which only an application that imports this package carries.
- [`tui/logos`](tui/logos): brings logos of widespread services for `tui` with their pictures, checked for license and trademark, which only an application that imports this package carries.
- [`tuitest`](tuitest): runs a terminal user interface in tests without a terminal until everything is loaded, and checks that each of its screens fits every size and language, that every key and button it shows acts by key and by click, and that a deviation from the standard keys is confirmed with a reason.
- [`uiprefs`](uiprefs): loads and saves the device-local preferences of a terminal user interface and gives the form fields of their settings page.
- [`userservice`](userservice): runs a program as a service of the logged-in user that starts at login, as a systemd user service, a launch agent or a Run entry, without administrator rights, checks its definition and restarts it after a self-update.
- [`vault`](vault): stores secrets in an age-encrypted directory unlocked by a passphrase.
- [`vaultproc`](vaultproc): keeps an unlocked vault in a hardened background process and hands it to the program an update installs.
- [`web`](web): serves the browser interface of an application on loopback or, with TLS or declared proxies, on the network, with fixed host, origin and session checks, cookie sessions with a one-time-code sign-in, strict headers with a CSP nonce, size and time limits, detail-free error pages and redirects that stay on the server.

## Installation

Add the module with an exact tagged version:

```sh
go get github.com/castrowithcee/qatlas-kit@vX.Y.Z
```

`go.mod` and `go.sum` of the application then pin that version. A newer version reaches the application
only when it upgrades on purpose.

## Strict by default, the application supplies names

Security checks are part of the kit and cannot be switched off or relaxed by an application. Where a
legitimate second way exists, the kit offers it as an explicit, typed option whose zero value is the safe
choice. Such an option replaces a check with an equivalent one, never with none.

The kit knows no application. Names, prefixes, paths, signing namespaces, trusted keys, cryptographic
labels, texts and schemas come from the application through parameters, options or interfaces. Two
applications never share a technical name.

## Versioning

The module follows [Semantic Versioning](https://semver.org) with tags `vX.Y.Z`. Before `v1.0.0`, a minor
release may break the API, and its release notes name each break and how to adapt. Patch releases never
break the API.

## Local development

To develop an application against a local checkout of the kit, create a Go workspace in the application
and keep it out of version control:

```sh
go work init . ../qatlas-kit
```

Do not commit `go.work` or `go.work.sum`. A release of the application builds without the workspace and
binds only a tagged version of the kit.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md) for requesting an extension of the kit, for conventions and checks, and
[SECURITY.md](SECURITY.md) for reporting a vulnerability.

## License

AGPL-3.0, see [LICENSE](LICENSE). Components of other authors are listed in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

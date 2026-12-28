// Package releasebuild builds the assets of a signed release reproducibly: one archive per target,
// install.sh and install.ps1, with Config.UserInstall a second shell installer, and checksums.txt over all
// of them. Signing checksums.txt is left to a separate step that sees nothing else, such as the reusable
// workflow .github/workflows/release.yml of this module. The application names the release file of that
// signature in Options.SignatureAsset; the installers download it, and it must not collide with an asset of
// the build.
//
// # Archives
//
// ArchiveName names each archive <program>_<version>_<goos>_<goarch>, with .zip for windows and .tar.gz
// otherwise. An archive holds bin/<program> (bin/<program>.exe on windows), the section 1 manpages under
// share/man/man1 (not on windows), and the extra files of the Config. Entries have no leading "./", are
// sorted by name, belong to user and group 0, carry the source date as modification time, and have mode
// 0755 for directories and the program and 0644 otherwise. This is the layout the release and selfupdate
// packages and the installers of the installer package read. Build checks every archive with
// release.ProgramSHA256 before it writes checksums.txt.
//
// After an application renamed its program, Config.PreviousArchive keeps the updaters of earlier releases
// finding their archive: every target also gets an archive under the former program name, with the same
// program file under that name and the manpages written for it, but without extra files or service unit.
// The installers download the current archive only.
//
// # Build
//
// The program is built, unless Config.CGO says otherwise, with CGO_ENABLED=0, -trimpath, -buildvcs=false
// and -ldflags "-s -w -X <VersionVariable>=<version>", so the same source, Go version and source date give
// byte-identical assets.
// The manpage command of the Config runs first, once per program name with "{program}" replaced by it, with
// SOURCE_DATE_EPOCH set, and must write at least one <name>.1 file and nothing else. The version must be a
// SemVer tag such as v1.2.3 or v1.2.3-rc.1, the signature namespace must have the form <name>-release that
// Options.Namespace describes, independent of the program name, and the allowed signers file must list
// only Ed25519 keys for that namespace, without options; the installers embed these keys.
//
// # Targets with cgo
//
// By default every target is built without cgo and nothing below applies. Config.CGO switches cgo on for the
// targets it names, keyed as in Targets. The application states everything: the C compiler command, the
// C and linker flags, more environment variables such as CGO_LDFLAGS_ALLOW, and optionally a preparing
// command; the build has no default for any of them. LoadConfig and Build reject an empty compiler
// command, a key that is not a target, a reserved or malformed variable name and "{prepare}" without a
// preparing command. The build sets CGO_ENABLED=1, CC, CGO_CFLAGS and CGO_LDFLAGS itself, so values from the
// caller's environment do not leak in, but other variables of the environment such as CXX or PKG_CONFIG_PATH
// still reach the compiler.
//
// The preparing command runs in the module directory before the build of its target, with the environment
// of that build, as an argument list and never through a shell. It may build a C library or install the
// compiler. It writes into a fresh directory that "{dir}" names in its arguments and "{prepare}" names in
// the compiler, flags and variables of the build. A failing command stops the build.
//
// Archives of cgo targets are byte-identical across builds as long as the compiler, the C library, the Go
// version and the source date are the same, because the build passes -trimpath and -ldflags "-s -w". Go
// hashes the C flags into the identity of the binary, so a changing path in a flag would break this. The
// directory of the preparing command therefore has a stable name that depends only on the module
// directory, version and target. Whatever the compiler or the preparing command embeds on its own, such as
// timestamps, absolute paths or debug information, is the application's to remove, for instance with
// -ffile-prefix-map. Cross compilers and the C library they link differ between machines and then give
// different bytes; a cgo target on macOS in particular is only as reproducible as its toolchain.
//
// # Building on several machines
//
// One machine cannot always build every target: a target with cgo may need the system libraries of its
// own platform. BuildTargets builds only the selected targets and writes just their archives, without
// installers or checksums.txt, to an empty directory. Merge combines the directories of such builds into
// the assets that Build writes in one run, byte for byte, with the same Options except Output. Both take
// the same Config and Options as Build and check them in full, so every machine needs the allowed signers
// file and the module; Merge runs no command and builds nothing.
//
// The outputs of other machines are untrusted input. Merge reads only regular files and never follows a
// symbolic link. It refuses, before it writes anything, a part that holds a file that is no archive of
// the build, a checksums.txt, installer or direct update file (it takes none from a part and writes them
// itself, as Build does), an archive that two parts hold, an archive whose entries have an unsafe,
// non-canonical or repeated path or that lacks its program, an archive above 512 MiB, and a missing
// archive. It does not compare the other contents of an archive with the Config, so the trust in the
// machines that built the parts is the trust in the programs they built.
//
// Config.Groups tells which machine builds which targets, so a workflow can start one job per machine.
// Config.Runners names the machine of a target, keyed as in Targets. Without an entry, a darwin target
// with an entry in Config.CGO builds on "macos-latest" and every other target on "ubuntu-latest", the
// labels of the GitHub hosted runners. Both are defaults: a machine name is any value of at most 64 letters,
// digits, dot, underscore and hyphen. Without cgo and without Runners there is one group of all targets,
// and Build is unchanged. The command line of cmd/releasebuild offers all three steps.
//
// # System service
//
// With Config.Service the build produces the system variant: every archive also holds the unit at
// sysservice.UnitEntry and install.sh installs the program as a system service. Only linux/amd64 and
// linux/arm64 targets are allowed, with Config.UserInstall also darwin/amd64 and darwin/arm64, so there is
// no install.ps1. The unit file is read and checked with sysservice.ValidateUnit once, before anything is
// built, and Files must not use its archive path or any directory on it.
//
// Service.PostInstall optionally names the arguments of a step that install.sh runs as root with the
// installed program after it has started the service, on a fresh install and on an update. The arguments are
// checked before anything is built: a list must not be empty and each argument is non-empty printable ASCII.
// What the step does is up to the application.
//
// Installer.PostInstall optionally names the arguments of a step that install.sh and install.ps1 run with the
// installed program, as the installing user, after a successful installation. It reads from the terminal if
// there is one, so it may ask questions, also when install.sh is piped from curl. The arguments are checked
// before anything is built: a list must not be empty, each argument is non-empty printable ASCII, and the list
// cannot be combined with Service, which has its own PostInstall. What the step does is up to the application.
//
// # Service and installation for one user
//
// Config.UserInstall adds to a service release a second installer, UserInstall.Script, by default
// install-user.sh. It is the installer for one user of the installer package: it needs no root, installs
// into ~/.local on Linux, macOS and WSL, and installs no unit. The targets may then include darwin/amd64 and
// darwin/arm64 besides the linux targets, of which at least one is required. Their archives carry neither
// the unit nor the Files marked serviceOnly; all other Files go into every archive. The linux archives are
// the ones install.sh uses, from which the second installer takes the program, the manpages and the
// documents under share/doc/<program> that are not serviceOnly. install.sh offers the linux targets only,
// and checksums.txt lists all archives and both installers. The second installer has its own nextStep and
// postInstall. In release.json:
//
//	"service": {"unit": "tool.service"},
//	"userInstall": {"script": "install-user.sh", "nextStep": "Run tool."},
//	"files": [
//	  {"source": "LICENSE", "path": "share/doc/tool/LICENSE"},
//	  {"source": "admin.md", "path": "share/doc/tool/admin.md", "serviceOnly": true}
//	]
//
// An installed program that updates itself with the selfupdate package names the service unit as a
// companion only where it runs as the system service: the archives for macOS hold no unit, and an
// installation for one user has none. Additional entries of an archive do not disturb an update.
//
// The reusable workflow reserves install-user.sh, like install.sh, for the signature file names. A script of
// another name is checked against them by the build.
//
// # Command
//
// The command github.com/castrowithcee/qatlas-kit/cmd/releasebuild runs Build for the module in the
// current directory.
//
// # Workflow
//
// An application calls the reusable workflow from a workflow that runs on its release tags:
//
//	on:
//	  push:
//	    tags: ["v*.*.*"]
//	permissions: {}
//	jobs:
//	  release:
//	    uses: castrowithcee/qatlas-kit/.github/workflows/release.yml@<commit>
//	    permissions:
//	      contents: write
//	    with:
//	      program: tool
//	      namespace: tool-release
//	      signature-asset: checksums.txt.example.sig
//	    secrets:
//	      RELEASE_SIGNING_KEY: ${{ secrets.RELEASE_SIGNING_KEY }}
//
// The plan job checks the inputs and the tag, checks out the commit to release, runs gofmt, go vet and go test
// once, and asks the releasebuild command of the kit version that the application's go.mod requires which
// machine builds which targets (see Groups). One build job per machine then builds only its targets, with
// the same command, and uploads their archives as the artifact part-<machine>. Build jobs read contents and
// no secret. Without cgo and Runners in the configuration there is one build job on ubuntu-latest, and the
// assets are the same as when one job built everything. The merge job on Linux downloads all parts, merges
// them with the same command and uploads the artifacts release-dist, the assets, and signing-input, which
// holds only checksums.txt and the allowed signers file. The sign job waits for the merge job, runs in the
// protected environment named by the input environment (default release), checks out nothing, receives only
// signing-input, signs with the private key from the secret
// RELEASE_SIGNING_KEY of the calling repository (passed by the caller or set in that environment),
// verifies the signature and uploads it as the release file named by the input signature-asset. With the
// input set-tag, the tag job then creates the release tag. The
// publish job creates the GitHub release; a tag with a pre-release suffix becomes a pre-release. The inputs
// config (default release.json) and allowed-signers (default .github/release-allowed-signers) name the
// files in the application repository.
//
// The inputs dry-run, version and commit select one of three modes: a release on a pushed tag leaves
// version and commit empty, a release from a calling workflow sets both, and a dry run sets version only.
// The workflow refuses any other combination. The input set-tag (default false) lets the workflow create
// the tag in a release from a calling workflow; it is refused for a release on a pushed tag and has no
// effect in a dry run.
//
// The input verified-commit (default empty) is the full SHA of a commit whose complete tests the calling
// workflow has proved itself, for example with a check of its own. If the plan job checked out exactly this
// commit, it skips go test; gofmt and go vet always run. With another commit or without the input the tests
// run, in a dry run too, and a value that is no full SHA is refused. The workflow does not check the proof.
//
// # Release from a calling workflow
//
// A tag created with the GITHUB_TOKEN starts no other workflow, so a workflow that is not started by a tag,
// for example one started by hand, publishes the release in the same run. It passes the tag name as version
// and the full 40-character lowercase SHA of the commit to release as commit. With set-tag it sets no tag
// itself:
//
//	on:
//	  workflow_dispatch:
//	    inputs:
//	      version:
//	        required: true
//	permissions: {}
//	jobs:
//	  release:
//	    uses: castrowithcee/qatlas-kit/.github/workflows/release.yml@<commit>
//	    permissions:
//	      contents: write
//	    with:
//	      version: ${{ inputs.version }}
//	      commit: ${{ github.sha }}
//	      set-tag: true
//	      program: tool
//	      namespace: tool-release
//	      signature-asset: checksums.txt.example.sig
//	    secrets:
//	      RELEASE_SIGNING_KEY: ${{ secrets.RELEASE_SIGNING_KEY }}
//
// The tag job runs after the sign job and before the publish job and creates a lightweight tag on commit.
// If the build, the approval of the environment or the signature fails, no tag exists and the version can be
// used again. A tag that already points to commit is accepted, so an interrupted run can be repeated; a tag
// on another commit is refused, by the plan job before anything is built and again by the tag job. A tag is
// never moved. A failed tag job publishes nothing.
//
// Without set-tag the tag must exist before the call: the calling workflow sets it in a job that the call
// waits for with needs:. A caller that tests the commit in an earlier job passes its SHA as verified-commit
// too, so the tests do not run a second time.
//
// In a called workflow github.ref and github.sha belong to the caller, here the branch the run started on,
// so this mode takes nothing from them. The plan job refuses a tag refs/tags/<version> that does not
// resolve, as a lightweight or annotated tag, to commit, and without set-tag also a missing one; it checks
// out commit, takes the release version from version and the source date from commit. The publish job checks
// again that the tag in the repository points to commit before it creates the release. A refusal of the plan
// job names its reason in the name of a failed step. Deployment rules of the environment are checked against
// the caller's ref as well: a rule that allows only tags v* refuses the sign job of a run started on main and
// must allow that branch.
//
// # Dry run
//
// The input dry-run runs only the plan, build and merge jobs, on any ref, so a release can be tried on a branch before its
// tag exists. It needs the input version, a SemVer tag name such as v1.2.3, which replaces the tag name as
// the release version, and takes the source date from HEAD. The sign, tag and publish jobs are skipped: a
// skipped job neither enters the protected environment nor receives the secret, and no signature or
// release exists afterwards. Without dry-run the workflow still refuses a ref that is not a tag, unless
// version and commit are set together for a release from a calling workflow. The assets of a dry run are
// the artifact release-dist. An application starts it from a workflow of its own, which grants the same
// permissions as for a release because the jobs of a called workflow may not request more than the caller
// grants, whether or not they run:
//
//	on:
//	  workflow_dispatch:
//	    inputs:
//	      version:
//	        description: Version to build, such as v1.2.3
//	        required: true
//	permissions: {}
//	jobs:
//	  dry-run:
//	    uses: castrowithcee/qatlas-kit/.github/workflows/release.yml@<commit>
//	    permissions:
//	      contents: write
//	    with:
//	      dry-run: true
//	      version: ${{ inputs.version }}
//	      program: tool
//	      namespace: tool-release
//	      signature-asset: checksums.txt.example.sig
//
// This module tries the workflow itself with a sample program that has a small C file, in
// .github/workflows/release-dry-run.yml. Its configuration under testdata/example builds all six targets
// with cgo and the C compiler "zig cc". It runs only when a pull request or a push to main changes the
// workflow files, release, cmd/releasebuild, a package they import or the module files, and then checks
// that the assets are the six archives, the installers and checksums.txt without a signature, and that the
// Linux program runs. .github/workflows/release-dry-run-service.yml does the same on the same changes for a
// system service with Config.UserInstall, with a sample without cgo under testdata/example/service.
//
// # Compiler for a program with cgo
//
// An application installs its C compiler with the preparing command of Config.CGO, which runs on the machine
// of the build job before each target. The sample's script testdata/example/install-zig.sh downloads a fixed
// Zig release into the directory "{dir}". It tries a fixed list of sources in order, community mirrors that
// the Zig project lists and ziglang.org last, and leaves a source that fails, is too slow or takes too long.
// It refuses any file whose SHA-256 differs from the one fixed in the script, whatever the source, and fails
// if no source delivers the file. The compiler of the target is "{prepare}/zig" with cc and -target. Zig
// brings no macOS system libraries, so on macOS the script also links the SDK of the machine into "{dir}" and
// the darwin targets pass its library and framework directories with -L and -F. A new Zig release needs the
// new version and the checksums of its archives for each machine.
//
// # Direct update
//
// A release that cannot be installed over every older version names the oldest version from which it
// updates directly: Config.OldestDirectVersion, a stable SemVer tag such as v1.2.0 that must be below the
// version of the build. The build then writes release.DirectUpdateAsset, the fixed file direct-update.json
// with the content {"format":1,"oldestDirect":"v1.2.0"} and a final newline, and lists it in checksums.txt,
// so the signature covers it. The name is reserved: it must not be the signature asset or the previous
// signature asset. Without the setting the build writes no such file and the assets are unchanged.
//
// An installed program that sets selfupdate.Client.ContinueArgs installs the named version first and has it
// continue the update; any other one refuses the update and names that version. The named version must
// therefore stay published with its signature, be reachable from older versions itself, directly or through
// the version it names in turn, and be built with that continuation for the update to go on by itself. The
// build does not check any of this. The setting is meant for releases that cannot take over older versions
// themselves, for example after a migration.
//
// The file name and format are a permanent contract that selfupdate reads in installed programs across many
// releases, and the format number changes only with an incompatible format. The installers do not read the
// file.
//
// # Previous signature
//
// An application that renamed its signature namespace and signature file keeps the updaters of earlier
// releases working by setting the inputs previous-namespace and previous-signature-asset together (or
// Options.PreviousSignature). The sign job then signs checksums.txt a second time with the same key under
// the former namespace and publishes that signature as the former file; the allowed signers file keeps
// listing the key under the current namespace only. The installers verify the current signature only. The
// former namespace is not bound to the <name>-release form.
package releasebuild

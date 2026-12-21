// Package selfupdate selects, verifies and installs signed GitHub releases of the running program.
//
// A Client reads the releases of one repository through its API. Check reports the newest eligible release
// of its channel, List offers versions to choose from, and Target selects an exact one, an older one for a
// rollback included. Update installs the newest release of the channel in one call when it is newer, and
// never an older one, also not after a change of channel. For a chosen
// target, Prepare downloads and verifies the release without changing anything, and InstallPrepared
// installs it. Consequences returns the data the application words its question before an installation
// from; all texts belong to the application.
//
// The application supplies the repository, the versions, the archive name of each version, the program
// name, the signature namespace, the name of the signature file, the trusted keys and every installation
// path; the signature file has no default.
//
// # Always enforced
//
// The repository API address must be https, or http on the local machine, and name /repos/owner/repository.
// A release is eligible only if it is published, carries a valid version not below MinimumVersion, and lists
// its archive, checksums.txt and the signature file exactly once each, at asset URLs under the repository's
// own API path. A build without a release version is refused with ErrDevelopmentBuild.
//
// Prepare checks the signature with release.VerifyChecksums before it downloads the archive, then the
// archive's checksum and its contents with release.ProgramSHA256. Every archive entry must have a safe path
// that no other entry shares; a single leading "./" is accepted. The program is "bin/<program>" in the
// archive, with ".exe" added in a .zip archive, and each Companion must be one non-empty regular file. The
// program is at most 256 MiB and a companion at most 2 MiB. Metadata files and the archive are read only up
// to a size limit, and a download ends after 30 seconds without data. The release API never follows a
// redirect. An asset download follows a redirect only to https hosts of GitHub, at most ten times. The token
// is sent to the repository's API host only, never along a redirect.
//
// When checksums.txt lists release.DirectUpdateAsset, the release must carry that file exactly once under
// a valid asset URL, and its SHA-256 must match the signed checksums.txt before it is parsed; it is read up
// to 4 KiB and parsed strictly, so unknown fields, trailing data and an unknown format number make the
// release ineligible. Prepare, and so Update, then refuses an update to a newer release from a running
// version below the oldest direct version with a *DirectUpdateError, before it downloads the archive and
// before anything is changed. The check does not apply to an older release, so a rollback is never refused
// by it. A file that checksums.txt does not list is ignored.
//
// A Prepared release is bound to the repository and keys of the client that prepared it and to the namespace,
// signature file, archive, program and companion entries of its version; InstallPrepared refuses it under any
// other policy. It refuses a program path that is not a regular file named after the program, or for a
// release of the old set after the current or the previous program, and companion paths that are not regular
// files named after the entries of the release's set, that are not absolute or that are not unique. An older
// release is installed only after ValidateRollback accepted it. Companions are installed first and the
// program last, each staged next to its target and renamed into place; on Windows the running program is
// moved aside first and CleanupLeftovers removes it later. If the program cannot be replaced, every
// companion is restored.
//
// After every installation, a rollback included, InstallPrepared runs the transition step of the program it
// just installed at Client.Executable, never a path from the release or the environment, with
// Client.TransitionArgs and the version installed before as the last argument. The step runs in the caller's
// environment under the context of InstallPrepared; once the step or the context ended, InstallPrepared waits
// at most one second for output still held open. The new release carries its own transitions of setup and
// stored state in that step, so an installed version never needs to know them. The arguments are a lasting
// contract of the application, because every older installation calls the new program with them; an
// application without transitions answers them with success. Until the step ended, a copy of the previous
// program and of every replaced companion stays next to its target. Exit code 0 means success, and only then
// AfterReplace runs. Exit code ExitTransitionReverted means that the step failed and took back everything it
// changed: the previous program and then the previous companions are put back, on Windows with the new
// program moved aside as at the installation, Result.Updated is false and the *TransitionError reports
// Reverted. If the previous program cannot be put back, the new program and its companions stay; if a
// previous companion cannot, the previous program stays back. RevertErr says why. Every other end of the
// step, another exit code, a program that cannot start, an abort or the end of the context, leaves the new
// program in place with Result.Updated true and a *TransitionError without Reverted, so the application can
// have the step run again. A process that BeforeReplace prepared for a handover waits for AfterReplace only
// for a limited time, vaultproc for HandoverTimeout; a step that fails or outlasts that time ends the
// handover on the hook's failure path, which for vaultproc locks the vault.
//
// # Options
//
//   - Client.Channel: ChannelPrerelease makes Check and Update take prereleases too, the newest by SemVer
//     among prereleases and stable releases, so v1.2.0 wins over v1.2.0-rc.3 and v1.3.0-rc.1 over v1.2.0.
//     Result.Prerelease tells which kind Latest is. List and Target are the same in both channels.
//     Default: ChannelStable, stable releases only.
//   - Client.Token: a bearer token for the repository's API, for example for a private repository.
//     Default: no token is sent.
//   - Client.HTTPClient: the HTTP client for the release API and the downloads, copied with its redirect
//     rules replaced. Default: a client with a 30 second timeout for the API; downloads are bounded by the
//     stall limit only.
//   - Client.Companions: files the archive carries next to the program, such as a manpage, installed with
//     it and restored if the program cannot be replaced. Default: the program only.
//   - Client.PreviousSignature: after an application renamed its signature namespace and file, names the old
//     set and the newest release signed only with it. Releases up to and including that version are
//     verified with the old set alone, every later release with the current set alone, under the same
//     trusted keys and the same archive checks. The old set may also name the previous program and
//     companion entries, with which the archives of those releases are read and installed. Which archive
//     name a version has stays with ArchiveName. The installers of the release package always use the
//     current set. Default: one set for every release.
//   - Client.ValidateRollback: checks the prepared program of an older release, for example with
//     Prepared.ReadsConfig against an isolated copy of a configuration. Default: installing an older
//     release is refused.
//   - Client.BeforeReplace: receives the verified release files right before the first installed file is
//     replaced, for example to hand a running process over; an error ends the installation with nothing
//     replaced. Default: nothing is called.
//   - Client.AfterReplace: receives the verified release files once the program is replaced and its
//     transition step succeeded. Default: nothing is called.
//   - Client.TransitionArgs: the arguments of the transition step, which the application chooses. They are
//     required and have no default.
//   - Client.TransitionStdout and Client.TransitionStderr: receive the output of the transition step.
//     Default: the output is discarded.
//   - Client.Progress: reports the bytes received and the announced size, or -1, while the archive
//     downloads. Default: no report.
package selfupdate

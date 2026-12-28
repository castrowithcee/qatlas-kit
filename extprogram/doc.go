// Package extprogram fetches a foreign program in a fixed version as an archive, checks it against its SHA-256 and lays
// it unpacked into a folder of the user, without root and without any change to the system.
//
// The application describes the program: name, version and for each platform the address, checksum, size limit and
// path of the program in the archive. The package brings no addresses, versions or checksums and no texts for a user
// interface. It asks nobody; that is the task of the application.
//
//	path, err := extprogram.Ensure(ctx, dir, program, extprogram.Options{RedirectHosts: hosts})
//	path, found, err := extprogram.Find(dir, program)
//	err = extprogram.RemoveOthers(ctx, dir, program)
//
// A version lies in dir/<name>/<version>-<first 16 hex digits of the checksum>, so another checksum or platform never
// gets the program of an earlier one. It gets that name in one step, only when it is complete and checked. dir/<name>
// also holds the lock file ".lock", which stays, also after a failure, and temporary folders whose names begin with
// ".extprogram-tmp-". Those that a crashed run left are removed by the next call that takes the lock.
//
// Errors are told apart with errors.Is: ErrPlatform (also errors.ErrUnsupported), ErrNetwork, ErrChecksum,
// ErrArchive and ErrStorage. The end of ctx is context.Canceled or context.DeadlineExceeded and none of these. An
// invalid description is an error of none of these kinds, except that a missing or malformed checksum is ErrChecksum.
//
// ErrNetwork covers everything that keeps the download from arriving: no connection, an answer other than 200, a
// redirect that is not allowed and a download that stalls. ErrArchive includes an archive larger than the limit of the
// description and one that unpacks to more than the limits of package archive. A full disk is ErrStorage.
//
// Waiting for the lock of another process ends with ctx. The goroutine that waits stays until the lock is free and
// releases it at once.
//
// # Always enforced
//
// The whole description is checked before anything happens: name and version are at most 64 ASCII letters, digits,
// ".", "_", "+" and "-", begin with a letter or digit and are names Windows allows; the address is https without user
// name and password; the checksum has 64 hex digits; the size limit is above 0; the path of the program is relative
// and canonical.
//
// The download uses https only. A redirect is followed only to https and to a host of Options.RedirectHosts, at most
// 10 times. The download ends after 30 seconds without data, and it never goes beyond the size limit. The checksum is
// compared before anything is unpacked, and the archive is read through the same open file that was checked.
//
// Only .tar.gz and .zip are unpacked, told by their content. The whole archive is refused for an entry with an
// absolute name, "..", a backslash or a name that is not canonical (one leading "./" is accepted), for two entries of
// one name, for a device, pipe or socket, and for anything else that package archive leaves out, such as a link that
// leads out of the folder or a name Windows does not allow on Windows. Relative links within the folder are made.
// Where the system lets the user make no links, an archive with links is ErrStorage.
//
// The path of the program has to be a regular file, on Linux and macOS one with an execute permission.
//
// RemoveOthers removes only folders of the form <version>-<16 hex digits> and temporary folders of this package, never
// the folder of the given description. A folder is renamed before it is deleted, so a half deleted one never counts as
// a version.
//
// # Options
//
//   - Options.RedirectHosts: the host names a redirect may lead to, without port. Default: no redirect is followed.
//   - Options.HTTPClient: the client that downloads; it is copied, and its redirect rule and total timeout are not
//     used. Default: a client with the default transport.
//   - Options.Progress: takes how many bytes of the archive have arrived and how many there are, -1 where unknown.
//     Default: nobody is told.
package extprogram

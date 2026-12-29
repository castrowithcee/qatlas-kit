// Package checksum computes the SHA-256 checksums of files on any host. The first that can does it: the way itself
// where it is an fsys.Summer, then, on a remote host, sha256sum or shasum there, so that the files stay where they
// are, and else the file is read through the way.
//
// Sum works through an fsys.FS and reports to a jobs.Progress. What a Summer or a program answers comes from the host
// and is checked for its form only: a host that lies about its content is not noticed. The paths are not confined, and
// the programs run with the rights of the user.
//
// A result of a Summer counts only if it is exactly one for a path that was asked for and holds 64 lower-case
// hexadecimal digits. A file without such a result fails with ErrAnswer, or with the error of the Summer, and is not
// read instead. Only fsys.ErrUnsupported leads on to the other ways. What a program does not answer is read.
//
// # Always enforced
//
// Only regular files are summed. A file whose size or time differs afterwards has fsys.ErrChanged and no checksum.
// Answers are checked as described above. Once the context ends there are no results. At most 4 files are looked at or
// read at once, and one call of a Summer or a program takes at most 16 files.
//
// # Options
//
// The package has no options.
package checksum

package fsys

import "context"

// Archiver is a way that also leads into archives. What an archive says about the owner of an entry proves nothing.
type Archiver interface {
	// ArchiveOf is the archive that holds the entry at path, or "". An archive does not hold itself.
	ArchiveOf(ctx context.Context, path string) string
	// Sequence puts entries of one archive into the order in which reading one after the other reads it only once. It
	// returns nil where the order does not matter.
	Sequence(ctx context.Context, archive string, paths []string) []string
}

// ArchiveOf is the archive that holds the entry at path, or "" also where files leads into none.
func ArchiveOf(ctx context.Context, files FS, path string) string {
	if a, ok := files.(Archiver); ok {
		return a.ArchiveOf(ctx, path)
	}
	return ""
}

// Sequence is Archiver.Sequence, nil where files leads into no archive.
func Sequence(ctx context.Context, files FS, archive string, paths []string) []string {
	if a, ok := files.(Archiver); ok {
		return a.Sequence(ctx, archive, paths)
	}
	return nil
}

package fsys

import "context"

// Summer is a way that computes the SHA-256 checksums of files on its host itself, so that their content is not
// transferred. It is optional: package checksum asks a Summer before it runs a program of the host or reads a file.
type Summer interface {
	// Sums returns one Sum for each of the absolute paths, in any order, each named by the Path asked for. It follows
	// links. An error stands for all paths and makes the results worthless. ErrUnsupported, for the call or for one
	// file, means that the way cannot compute it after all, so the checksum is computed like for any other way.
	Sums(ctx context.Context, paths []string) ([]Sum, error)
}

// Sum is the checksum of one file, or why there is none.
type Sum struct {
	Path string
	// SHA256 is 64 lower-case hexadecimal digits.
	SHA256 string
	// Err is an *Error. SHA256 beside it means nothing.
	Err error
}

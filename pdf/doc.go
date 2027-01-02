// Package pdf opens a PDF, tells how many pages it has and how large each is, and renders a page as an image in a
// size the caller asks for.
//
// New makes a Renderer, which loads and compiles nothing. The first Open compiles PDFium, which runs as
// WebAssembly inside the program, without cgo and without a program of the host. Open reads a document from any
// reader, so that a file of another host works as well. A Document gives PageCount, PageSize and Render; Close
// frees its memory, and Renderer.Close frees the compiled module. A Renderer and its documents may be used from
// several goroutines; the calls on one document run one after another.
//
// A failure is ErrDamaged, ErrPassword, ErrTooLarge, ErrTooManyOpen, ErrPage or ErrClosed, tested with errors.Is,
// an error of the reader, or the error of the context. A failed or cancelled call leaves the Renderer and the
// Document usable; the next call on the Document loads it again.
//
// The limits hold for each document, so all open documents together may use MaxOpen times MaxMemoryBytes. The
// compiled module stays in memory until Renderer.Close.
//
// Render draws the page on white with its annotations and form field values. The picture is fully opaque.
//
// The package adds about 11 MB to a program that imports it, and nothing to one that does not. Such a program contains
// PDFium and the libraries compiled into it; PDFIUM_LICENSES.txt beside this package holds their license texts, which
// have to be passed on with the program. THIRD_PARTY_NOTICES.md of the kit lists all components.
//
// # Always enforced
//
// The content is treated as untrusted. PDFium runs in a WebAssembly sandbox with no directory of the host mounted,
// no environment, no socket and no output stream. Scripts, links and form actions of a document are not run, and
// nothing is fetched from the network. A panic or a trap of the module becomes an error. A file larger than the
// limit is refused before it is read completely, a picture with more pixels than the limit before it is drawn, and
// the memory of one document cannot grow beyond its limit. A cancelled context also stops a running render.
//
// # Options
//
//   - Options.MaxFileBytes: the largest file that is opened. Default: 64 MiB.
//   - Options.MaxPixels: the most pixels of one rendered picture. Default: 16,000,000.
//   - Options.MaxMemoryBytes: the most memory the module may use for one open document, between 32 MiB and 2 GiB,
//     rounded down to 64 KiB. Default: 256 MiB.
//   - Options.MaxOpen: how many documents of a Renderer may be open at once. Default: 4.
package pdf

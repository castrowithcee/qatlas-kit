package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"runtime"
	"strings"
	"sync"

	"github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// Sentinel errors of the package, tested with errors.Is.
var (
	ErrDamaged     = errors.New("pdf: damaged or unreadable document")
	ErrPassword    = errors.New("pdf: document is protected and the password does not open it")
	ErrTooLarge    = errors.New("pdf: over a size limit")
	ErrTooManyOpen = errors.New("pdf: too many open documents")
	ErrPage        = errors.New("pdf: no such page")
	ErrClosed      = errors.New("pdf: closed")
)

// testCache lets the tests compile the module once; it is nil outside them.
var testCache wazero.CompilationCache

const (
	defaultMaxFileBytes   = 64 << 20
	defaultMaxPixels      = 16_000_000
	defaultMaxMemoryBytes = 256 << 20
	defaultMaxOpen        = 4
	minMemoryBytes        = 32 << 20
	maxMemoryBytes        = 2 << 30
	wasmPageBytes         = 64 << 10
)

// Options holds the limits of a Renderer. The zero value of each field is its safe default.
type Options struct {
	MaxFileBytes   int64
	MaxPixels      int
	MaxMemoryBytes int64
	MaxOpen        int
}

// Size is the size of a page in points of 1/72 inch, as it is shown, that is with its rotation applied.
type Size struct {
	Width, Height float64
}

// Renderer opens documents and holds the compiled PDFium module they share.
type Renderer struct {
	opt    Options
	ctx    context.Context // ends when the Renderer is closed
	cancel context.CancelFunc
	busy   sync.WaitGroup // opens and closes of documents in progress

	mu     sync.Mutex
	load   *load // nil until the first Open, and again after a failed load
	docs   map[*Document]struct{}
	open   int // documents open or being opened
	closed bool
}

type load struct {
	done chan struct{}
	pool pdfium.Pool
	err  error
}

// New checks the options. It loads nothing.
func New(opt Options) (*Renderer, error) {
	if opt.MaxFileBytes < 0 || opt.MaxPixels < 0 || opt.MaxMemoryBytes < 0 || opt.MaxOpen < 0 {
		return nil, errors.New("pdf: a limit is negative")
	}
	if opt.MaxFileBytes == 0 {
		opt.MaxFileBytes = defaultMaxFileBytes
	}
	if opt.MaxPixels == 0 {
		opt.MaxPixels = defaultMaxPixels
	}
	if opt.MaxMemoryBytes == 0 {
		opt.MaxMemoryBytes = defaultMaxMemoryBytes
	}
	if opt.MaxOpen == 0 {
		opt.MaxOpen = defaultMaxOpen
	}
	if opt.MaxMemoryBytes < minMemoryBytes || opt.MaxMemoryBytes > maxMemoryBytes {
		return nil, fmt.Errorf("pdf: MaxMemoryBytes must be between %d and %d", minMemoryBytes, int64(maxMemoryBytes))
	}
	r := &Renderer{opt: opt, docs: map[*Document]struct{}{}}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	return r, nil
}

// pool compiles the module on first use. Compiling cannot be interrupted, so it runs on its own and a cancelled
// caller only stops waiting for it.
func (r *Renderer) pool(ctx context.Context) (pdfium.Pool, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	l := r.load
	if l == nil {
		l = &load{done: make(chan struct{})}
		r.load = l
		go func() {
			l.pool, l.err = newPool(r.opt)
			r.mu.Lock()
			if l.err != nil && r.load == l {
				r.load = nil
			}
			r.mu.Unlock()
			close(l.done)
		}()
	}
	r.mu.Unlock()
	select {
	case <-l.done:
		return l.pool, l.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func newPool(opt Options) (pool pdfium.Pool, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pdf: load PDFium: %v", p)
		}
	}()
	config := wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(uint32(opt.MaxMemoryBytes / wasmPageBytes))
	if testCache != nil {
		config = config.WithCompilationCache(testCache)
	}
	pool, err = webassembly.Init(webassembly.Config{
		// Compiling on one core takes several seconds.
		Context:  experimental.WithCompilationWorkers(context.Background(), runtime.GOMAXPROCS(0)),
		MaxIdle:  opt.MaxOpen,
		MaxTotal: opt.MaxOpen,
		// Without a config the library mounts the whole file system of the host.
		FSConfig:      wazero.NewFSConfig(),
		RuntimeConfig: config,
		Stdout:        io.Discard,
		Stderr:        io.Discard,
	})
	if err != nil {
		return nil, fmt.Errorf("pdf: load PDFium: %w", err)
	}
	return pool, nil
}

// Open reads a document from src and checks that PDFium can load it. password is empty for a document without
// one. A Read of src that blocks is not interrupted by ctx; close the source for that.
func (r *Renderer) Open(ctx context.Context, src io.Reader, password string) (*Document, error) {
	r.mu.Lock()
	switch {
	case r.closed:
		r.mu.Unlock()
		return nil, ErrClosed
	case r.open >= r.opt.MaxOpen:
		r.mu.Unlock()
		return nil, ErrTooManyOpen
	}
	r.open++
	r.busy.Add(1)
	r.mu.Unlock()
	defer r.busy.Done()

	d, err := r.openDocument(ctx, src, password)
	r.mu.Lock()
	if err == nil && !r.closed {
		r.docs[d] = struct{}{}
		r.mu.Unlock()
		return d, nil
	}
	r.open--
	r.mu.Unlock()
	if err == nil {
		d.drop()
		err = ErrClosed
	}
	return nil, err
}

func (r *Renderer) openDocument(ctx context.Context, src io.Reader, password string) (*Document, error) {
	data, err := readLimited(ctx, src, r.opt.MaxFileBytes)
	if err != nil {
		return nil, err
	}
	d := &Document{r: r, data: data, password: password, sem: make(chan struct{}, 1)}
	d.ctx, d.cancel = context.WithCancel(r.ctx)
	err = d.run(ctx, func(in pdfium.Pdfium, ref references.FPDF_DOCUMENT) error {
		res, err := in.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: ref})
		if err != nil {
			return err
		}
		if res.PageCount < 1 {
			return fmt.Errorf("%w: no pages", ErrDamaged)
		}
		d.pages = res.PageCount
		return nil
	})
	if err != nil {
		d.drop()
		return nil, err
	}
	return d, nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func readLimited(ctx context.Context, src io.Reader, limit int64) ([]byte, error) {
	if limit < math.MaxInt64 {
		src = io.LimitReader(src, limit+1)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(contextReader{ctx, src}); err != nil {
		return nil, fmt.Errorf("pdf: read document: %w", err)
	}
	if int64(buf.Len()) > limit {
		return nil, fmt.Errorf("%w: file larger than %d bytes", ErrTooLarge, limit)
	}
	return buf.Bytes(), nil
}

// Close closes all documents, which stops running calls, and frees the compiled module.
func (r *Renderer) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	docs, l := r.docs, r.load
	r.docs = map[*Document]struct{}{}
	r.mu.Unlock()
	r.cancel()
	for d := range docs {
		d.drop()
	}
	// The module is freed only once no call runs in it any more.
	r.busy.Wait()
	if l == nil {
		return nil
	}
	<-l.done
	if l.pool == nil {
		return nil
	}
	return l.pool.Close()
}

// Document is one open PDF.
type Document struct {
	r        *Renderer
	password string
	pages    int

	ctx    context.Context // ends when the document is closed
	cancel context.CancelFunc

	sem  chan struct{} // held by the one running call; guards the fields below
	data []byte
	in   pdfium.Pdfium // nil after a failure, until the next call
	ref  references.FPDF_DOCUMENT
}

// PageCount gives the number of pages.
func (d *Document) PageCount() int { return d.pages }

// PageSize gives the size of the page with the index page, counted from 0.
func (d *Document) PageSize(ctx context.Context, page int) (Size, error) {
	var size Size
	if page < 0 || page >= d.pages {
		return size, ErrPage
	}
	err := d.run(ctx, func(in pdfium.Pdfium, ref references.FPDF_DOCUMENT) (err error) {
		size, err = pageSize(in, ref, page)
		return err
	})
	return size, err
}

func pageSize(in pdfium.Pdfium, ref references.FPDF_DOCUMENT, page int) (Size, error) {
	res, err := in.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: ref, Index: page})
	if err != nil {
		return Size{}, err
	}
	if !(res.Width > 0 && res.Height > 0) || math.IsInf(res.Width, 0) || math.IsInf(res.Height, 0) {
		return Size{}, fmt.Errorf("%w: page without a size", ErrDamaged)
	}
	return Size{res.Width, res.Height}, nil
}

// Render draws the page with the index page, counted from 0, as large as fits into width times height pixels with
// the proportions of the page kept. A side of 0 follows from the other one; one side must be set.
func (d *Document) Render(ctx context.Context, page, width, height int) (image.Image, error) {
	if page < 0 || page >= d.pages {
		return nil, ErrPage
	}
	if width < 0 || height < 0 || width == 0 && height == 0 {
		return nil, errors.New("pdf: width or height must be positive")
	}
	maxPixels := d.r.opt.MaxPixels
	if width > maxPixels || height > maxPixels {
		return nil, fmt.Errorf("%w: more than %d pixels", ErrTooLarge, maxPixels)
	}
	var img *image.RGBA
	err := d.run(ctx, func(in pdfium.Pdfium, ref references.FPDF_DOCUMENT) error {
		size, err := pageSize(in, ref, page)
		if err != nil {
			return err
		}
		w, h := fit(size, width, height)
		// In floating point, so that no size of a page overflows.
		if w*h > float64(maxPixels) {
			return fmt.Errorf("%w: more than %d pixels", ErrTooLarge, maxPixels)
		}
		res, err := in.RenderPageInPixels(&requests.RenderPageInPixels{
			Page:       requests.Page{ByIndex: &requests.PageByIndex{Document: ref, Index: page}},
			Width:      width,
			Height:     height,
			RenderForm: true,
			// FPDF_ANNOT; form fields are drawn by RenderForm.
			RenderFlags: 0x01,
		})
		if err != nil {
			return err
		}
		defer res.Cleanup()
		// The pixels lie in the memory of the module, which the next call reuses or frees.
		img = onWhite(res.Result.Image)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return img, nil
}

// fit computes the size of the picture as the library does.
func fit(page Size, width, height int) (float64, float64) {
	w, h := float64(width), float64(height)
	switch {
	case height == 0:
		h = w * (page.Height / page.Width)
	case width == 0:
		w = h * (page.Width / page.Height)
	case w*(page.Height/page.Width) < h:
		h = w * (page.Height / page.Width)
	case h*(page.Width/page.Height) < w:
		w = h * (page.Width / page.Height)
	}
	return math.Ceil(w), math.Ceil(h)
}

// onWhite copies the picture. PDFium leaves the background of a page with transparency transparent.
func onWhite(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		from := src.Pix[src.PixOffset(src.Rect.Min.X, y):][:4*src.Rect.Dx()]
		to := dst.Pix[dst.PixOffset(dst.Rect.Min.X, y):][:4*dst.Rect.Dx()]
		for i := 0; i < len(from); i += 4 {
			a := uint32(from[i+3])
			for c := range 3 {
				to[i+c] = uint8((uint32(from[i+c])*a + 255*(255-a) + 127) / 255)
			}
			to[i+3] = 255
		}
	}
	return dst
}

// Close stops a running call and frees the memory of the document. It may be called more than once.
func (d *Document) Close() error {
	d.r.mu.Lock()
	if _, ok := d.r.docs[d]; ok {
		delete(d.r.docs, d)
		d.r.open--
		d.r.busy.Add(1)
		defer d.r.busy.Done()
	}
	d.r.mu.Unlock()
	d.drop()
	return nil
}

func (d *Document) drop() {
	d.cancel()
	d.sem <- struct{}{}
	d.discard()
	d.data = nil
	<-d.sem
}

// discard frees the instance with all its memory. Closing it instead would run the module once more, which may be
// in a broken state.
func (d *Document) discard() {
	if d.in != nil {
		_ = d.in.Kill() // fails only for an instance that is already gone
		d.in = nil
	}
}

// run calls fn with a loaded document. Any failure discards the instance, so that the next call starts from a clean
// one. When ctx or the document ends, the instance is killed, which interrupts the module.
func (d *Document) run(ctx context.Context, fn func(pdfium.Pdfium, references.FPDF_DOCUMENT) error) (err error) {
	if d.ctx.Err() != nil {
		return ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case d.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	case <-d.ctx.Done():
		return ErrClosed
	}
	defer func() { <-d.sem }()
	if d.ctx.Err() != nil {
		return ErrClosed
	}

	pool, err := d.r.pool(ctx)
	if err != nil {
		return err
	}

	call, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(d.ctx, cancel)()

	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: %v", ErrDamaged, p)
		}
		switch {
		case d.ctx.Err() != nil:
			err = ErrClosed
		case ctx.Err() != nil:
			err = ctx.Err()
		}
		if err != nil {
			d.discard()
		}
	}()

	if d.in == nil {
		if d.in, err = pool.GetInstanceWithContext(call); err != nil {
			d.in = nil
			return fmt.Errorf("pdf: start PDFium: %w", err)
		}
		d.ref = ""
	}
	in := d.in

	killed := make(chan struct{})
	stop := context.AfterFunc(call, func() {
		defer close(killed)
		_ = in.Kill()
	})
	defer func() {
		if !stop() {
			<-killed
			d.in = nil
		}
	}()

	if d.ref == "" {
		var pw *string
		if d.password != "" {
			pw = &d.password
		}
		res, err := in.OpenDocument(&requests.OpenDocument{File: &d.data, Password: pw})
		if err != nil {
			return classify(err)
		}
		d.ref = res.Document
	}
	if err := fn(in, d.ref); err != nil {
		return classify(err)
	}
	return nil
}

// classify gives every failure of the module one of the errors of this package.
func classify(err error) error {
	switch {
	case errors.Is(err, ErrDamaged), errors.Is(err, ErrTooLarge):
		return err
	case errors.Is(err, pdfiumerrors.ErrPassword), errors.Is(err, pdfiumerrors.ErrSecurity):
		return ErrPassword
	// The library has no error value for a module that is out of memory.
	case strings.Contains(err.Error(), "could not allocate memory"),
		strings.Contains(err.Error(), "could not create bitmap"):
		return fmt.Errorf("%w: memory limit reached: %w", ErrTooLarge, err)
	}
	return fmt.Errorf("%w: %w", ErrDamaged, err)
}

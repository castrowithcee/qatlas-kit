package pdf

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rc4"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/tetratelabs/wazero"
)

func TestMain(m *testing.M) {
	testCache = wazero.NewCompilationCache()
	code := m.Run()
	_ = testCache.Close(context.Background())
	os.Exit(code)
}

type testPage struct {
	width, height float64
	content       string
	extra         string // further entries of the page dictionary
}

// buildPDF writes a minimal document. A password encrypts it with the 40 bit standard security handler, which is
// weak but all a test needs.
func buildPDF(password string, pages ...testPage) []byte {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", ""}
	var kids []string
	var streams = map[int]string{}
	for _, p := range pages {
		id := len(objects) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", id))
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %g %g] /Contents %d 0 R %s>>",
			p.width, p.height, id+1, p.extra), "")
		streams[id+1] = p.content
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))

	var key []byte
	trailer := ""
	if password != "" {
		pad := []byte("\x28\xbf\x4e\x5e\x4e\x75\x8a\x41\x64\x00\x4e\x56\xff\xfa\x01\x08\x2e\x2e\x00\xb6\xd0\x68\x3e\x80\x2f\x0c\xa9\xfe\x64\x53\x69\x7a")
		padded := append([]byte(password), pad...)[:32]
		crypt := func(key, data []byte) []byte {
			c, err := rc4.NewCipher(key)
			if err != nil {
				panic(err)
			}
			out := make([]byte, len(data))
			c.XORKeyStream(out, data)
			return out
		}
		sum := md5.Sum(padded)
		o := crypt(sum[:5], padded)
		id := md5.Sum([]byte("invented id"))
		h := md5.New()
		h.Write(padded)
		h.Write(o)
		h.Write([]byte{0xfc, 0xff, 0xff, 0xff}) // permissions -4
		h.Write(id[:])
		key = h.Sum(nil)[:5]
		objects = append(objects, fmt.Sprintf("<< /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>",
			hex.EncodeToString(o), hex.EncodeToString(crypt(key, pad))))
		trailer = fmt.Sprintf("/Encrypt %d 0 R /ID [<%x> <%x>] ", len(objects), id, id)
		for n, s := range streams {
			objKey := md5.Sum(append(append([]byte{}, key...), byte(n), byte(n>>8), byte(n>>16), 0, 0))
			streams[n] = string(crypt(objKey[:10], []byte(s)))
		}
	}

	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		if s, ok := streams[i+1]; ok {
			o = fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(s), s)
		}
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R %s>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, trailer, xref)
	return b.Bytes()
}

// A black square in the lower left corner.
const square = "0 0 0 rg 0 0 50 50 re f"

func newRenderer(t *testing.T, opt Options) *Renderer {
	t.Helper()
	r, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	return r
}

func open(t *testing.T, r *Renderer, data []byte) *Document {
	t.Helper()
	d, err := r.Open(context.Background(), bytes.NewReader(data), "")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func checkPicture(t *testing.T, img image.Image, width, height int) {
	t.Helper()
	if got := img.Bounds().Size(); got != (image.Point{width, height}) {
		t.Fatalf("size %v, want %dx%d", got, width, height)
	}
	black := color.RGBA{0, 0, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	if got := img.At(2, height-3); got != black {
		t.Errorf("lower left is %v, want black", got)
	}
	if got := img.At(width-3, 2); got != white {
		t.Errorf("upper right is %v, want white", got)
	}
}

func TestRenderPages(t *testing.T) {
	ctx := context.Background()
	r := newRenderer(t, Options{})
	d := open(t, r, buildPDF("",
		testPage{200, 400, square, ""},
		testPage{400, 200, square, ""},
		testPage{200, 400, square, "/Rotate 90 "},
	))
	if d.PageCount() != 3 {
		t.Fatalf("pages = %d", d.PageCount())
	}
	for i, want := range []Size{{200, 400}, {400, 200}, {400, 200}} {
		got, err := d.PageSize(ctx, i)
		if err != nil || got != want {
			t.Errorf("page %d: size %v %v, want %v", i, got, err, want)
		}
	}
	for _, c := range []struct{ page, width, height, wantW, wantH int }{
		{0, 100, 0, 100, 200},
		{1, 0, 100, 200, 100},
		{1, 100, 100, 100, 50},
		{0, 100, 100, 50, 100},
		{0, 300, 600, 300, 600},
	} {
		img, err := d.Render(ctx, c.page, c.width, c.height)
		if err != nil {
			t.Fatal(err)
		}
		checkPicture(t, img, c.wantW, c.wantH)
	}
	for _, page := range []int{-1, 3} {
		if _, err := d.Render(ctx, page, 10, 10); !errors.Is(err, ErrPage) {
			t.Errorf("Render(%d): %v", page, err)
		}
		if _, err := d.PageSize(ctx, page); !errors.Is(err, ErrPage) {
			t.Errorf("PageSize(%d): %v", page, err)
		}
	}
	for _, size := range [][2]int{{0, 0}, {-1, 10}, {10, -1}} {
		if _, err := d.Render(ctx, 0, size[0], size[1]); err == nil {
			t.Errorf("Render(%v) succeeded", size)
		}
	}
}

func TestTransparencyIsDrawnOnWhite(t *testing.T) {
	r := newRenderer(t, Options{})
	d := open(t, r, buildPDF("", testPage{100, 100, "/G gs " + square,
		"/Resources << /ExtGState << /G << /ca 0.5 >> >> >> "}))
	img, err := d.Render(context.Background(), 0, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(90, 5); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("background %v", got)
	}
	if c := img.At(10, 90).(color.RGBA); c.R < 100 || c.R > 155 || c.A != 255 {
		t.Errorf("half transparent black is %v", c)
	}
}

func TestPassword(t *testing.T) {
	ctx := context.Background()
	r := newRenderer(t, Options{})
	data := buildPDF("invented", testPage{200, 400, square, ""})
	for _, password := range []string{"", "wrong"} {
		if _, err := r.Open(ctx, bytes.NewReader(data), password); !errors.Is(err, ErrPassword) {
			t.Errorf("password %q: %v", password, err)
		}
	}
	d, err := r.Open(ctx, bytes.NewReader(data), "invented")
	if err != nil {
		t.Fatal(err)
	}
	img, err := d.Render(ctx, 0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	checkPicture(t, img, 100, 200)
}

func TestDamaged(t *testing.T) {
	ctx := context.Background()
	r := newRenderer(t, Options{MaxOpen: 1})
	good := buildPDF("", testPage{200, 400, square, ""})
	for name, data := range map[string][]byte{
		"empty":     nil,
		"text":      []byte("not a document"),
		"header":    []byte("%PDF-1.7\n"),
		"truncated": good[:40],
		"no pages":  buildPDF(""),
		"garbage":   append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{0, 0xff, '<'}, 5000)...),
	} {
		if _, err := r.Open(ctx, bytes.NewReader(data), ""); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The one slot is free again and the module still works.
	open(t, r, good)
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

type endless struct{ read int }

func (e *endless) Read(p []byte) (int, error) {
	e.read += len(p)
	return len(p), nil
}

func TestLimits(t *testing.T) {
	ctx := context.Background()
	good := buildPDF("", testPage{200, 400, square, ""})

	t.Run("options", func(t *testing.T) {
		for _, opt := range []Options{
			{MaxFileBytes: -1}, {MaxPixels: -1}, {MaxMemoryBytes: -1}, {MaxOpen: -1},
			{MaxMemoryBytes: 1 << 20}, {MaxMemoryBytes: 3 << 30},
		} {
			if _, err := New(opt); err == nil {
				t.Errorf("New(%+v) succeeded", opt)
			}
		}
	})
	t.Run("file", func(t *testing.T) {
		r := newRenderer(t, Options{MaxFileBytes: int64(len(good))})
		open(t, r, good)
		src := &endless{}
		if _, err := r.Open(ctx, src, ""); !errors.Is(err, ErrTooLarge) {
			t.Fatal(err)
		}
		if src.read > 1<<20 {
			t.Errorf("read %d bytes of an endless source", src.read)
		}
		broken := errors.New("broken source")
		if _, err := r.Open(ctx, failingReader{broken}, ""); !errors.Is(err, broken) {
			t.Error(err)
		}
	})
	t.Run("pixels", func(t *testing.T) {
		r := newRenderer(t, Options{MaxPixels: 20_000})
		d := open(t, r, good)
		if _, err := d.Render(ctx, 0, 100, 0); err != nil {
			t.Fatal(err)
		}
		huge := int(^uint(0) >> 1)
		for _, size := range [][2]int{{101, 0}, {0, 201}, {huge, huge}, {huge, 0}, {20_000, 0}} {
			if _, err := d.Render(ctx, 0, size[0], size[1]); !errors.Is(err, ErrTooLarge) {
				t.Errorf("Render(%v): %v", size, err)
			}
		}
		// The proportions of a page must not overflow either.
		thin := open(t, r, buildPDF("", testPage{3, 14400, "", ""}))
		if _, err := thin.Render(ctx, 0, 100, 0); !errors.Is(err, ErrTooLarge) {
			t.Error(err)
		}
		if _, err := d.Render(ctx, 0, 100, 0); err != nil {
			t.Error(err)
		}
	})
	t.Run("memory", func(t *testing.T) {
		r := newRenderer(t, Options{MaxMemoryBytes: 32 << 20})
		d := open(t, r, good)
		if _, err := d.Render(ctx, 0, 2000, 4000); !errors.Is(err, ErrTooLarge) {
			t.Fatal(err)
		}
		img, err := d.Render(ctx, 0, 100, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkPicture(t, img, 100, 200)
		big := append(append([]byte{}, good...), make([]byte, 30<<20)...)
		if _, err := r.Open(ctx, bytes.NewReader(big), ""); !errors.Is(err, ErrTooLarge) {
			t.Error(err)
		}
	})
	t.Run("open documents", func(t *testing.T) {
		r := newRenderer(t, Options{MaxOpen: 1})
		d := open(t, r, good)
		if _, err := r.Open(ctx, bytes.NewReader(good), ""); !errors.Is(err, ErrTooManyOpen) {
			t.Fatal(err)
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		open(t, r, good)
	})
}

// slowPDF has a page that takes far longer to draw than any test waits.
func slowPDF() []byte {
	var b strings.Builder
	for range 100_000 {
		b.WriteString("0 0 m 500 900 900 100 1000 1000 c 0 500 500 0 0 0 c f ")
	}
	return buildPDF("", testPage{1000, 1000, b.String(), ""}, testPage{200, 400, square, ""})
}

func TestCancelAndClose(t *testing.T) {
	ctx := context.Background()
	r := newRenderer(t, Options{MaxOpen: 2})
	d := open(t, r, slowPDF())

	done, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Open(done, bytes.NewReader(nil), ""); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := d.Render(done, 1, 100, 0); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}

	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err := d.Render(short, 0, 2000, 2000); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	img, err := d.Render(ctx, 1, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	checkPicture(t, img, 100, 200)

	// Closing stops a running render.
	result := make(chan error, 1)
	go func() {
		_, err := d.Render(ctx, 0, 2000, 2000)
		result <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := d.Render(ctx, 1, 100, 0); !errors.Is(err, ErrClosed) {
		t.Error(err)
	}

	// So does closing the renderer.
	d = open(t, r, slowPDF())
	go func() {
		_, err := d.Render(ctx, 0, 2000, 2000)
		result <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
	if _, err := r.Open(ctx, bytes.NewReader(nil), ""); !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
}

func TestRepeatedOpenFreesMemory(t *testing.T) {
	ctx := context.Background()
	r := newRenderer(t, Options{})
	data := buildPDF("", testPage{200, 400, square, ""})
	cycle := func(n int) uint64 {
		for range n {
			d := open(t, r, data)
			if _, err := d.Render(ctx, 0, 500, 0); err != nil {
				t.Fatal(err)
			}
			d.Close()
		}
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	before := cycle(5)
	// A module that stayed behind would keep at least 18 MiB for each cycle.
	if after := cycle(30); after > before+64<<20 {
		t.Errorf("heap grew from %d to %d", before, after)
	}
}

// The module must not reach the files of the host, which the library mounts unless told otherwise.
func TestNoHostFiles(t *testing.T) {
	name := filepath.Join(t.TempDir(), "host.pdf")
	if err := os.WriteFile(name, buildPDF("", testPage{200, 400, square, ""}), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newRenderer(t, Options{})
	pool, err := r.pool(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	in, err := pool.GetInstanceWithContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer in.Kill()
	path := filepath.ToSlash(strings.TrimPrefix(name, filepath.VolumeName(name)))
	if _, err := in.OpenDocument(&requests.OpenDocument{FilePath: &path}); err == nil {
		t.Fatal("the module opened a file of the host")
	}
}

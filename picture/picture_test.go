package picture

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// The library cannot write WebP: a lossless and a lossy image of one pixel.
const (
	losslessWebP = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="
	lossyWebP    = "UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"
)

func webpData(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// samples are one small image of each format with its size.
func samples(t *testing.T) map[string]struct {
	data []byte
	info Info
} {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 6, 4), color.Palette{color.Black, color.White})
	encode := func(write func(io.Writer) error) []byte {
		var buf bytes.Buffer
		if err := write(&buf); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	type sample = struct {
		data []byte
		info Info
	}
	return map[string]sample{
		"png":  {encode(func(w io.Writer) error { return png.Encode(w, img) }), Info{PNG, 6, 4}},
		"jpeg": {encode(func(w io.Writer) error { return jpeg.Encode(w, img, nil) }), Info{JPEG, 6, 4}},
		"gif": {encode(func(w io.Writer) error {
			return gif.EncodeAll(w, &gif.GIF{Image: []*image.Paletted{img, img}, Delay: []int{1, 1}})
		}), Info{GIF, 6, 4}},
		"webp lossless": {webpData(t, losslessWebP), Info{WebP, 1, 1}},
		"webp lossy":    {webpData(t, lossyWebP), Info{WebP, 1, 1}},
	}
}

func TestFormats(t *testing.T) {
	for name, s := range samples(t) {
		t.Run(name, func(t *testing.T) {
			if info, err := Peek(s.data, Limits{}); err != nil || info != s.info {
				t.Errorf("Peek = %v, %v, want %v", info, err, s.info)
			}
			img, info, err := Decode(context.Background(), bytes.NewReader(s.data), Limits{})
			if err != nil || info != s.info {
				t.Fatalf("Decode = %v, %v, want %v", info, err, s.info)
			}
			if got := img.Bounds().Size(); got != image.Pt(s.info.Width, s.info.Height) {
				t.Errorf("bounds = %v", got)
			}
		})
	}
}

// Only the first frame counts, so what follows it is never read.
func TestGIFFirstFrameOnly(t *testing.T) {
	data := samples(t)["gif"].data
	cut := data[:bytes.LastIndex(data, []byte{0x21, 0xf9})]
	if _, _, err := Decode(context.Background(), bytes.NewReader(append(slices.Clone(cut), 0x99)), Limits{}); err != nil {
		t.Fatal(err)
	}
}

func TestNotImage(t *testing.T) {
	for _, data := range []string{"", "plain text", "RIFF1234WAVEfmt ", "\x89PN", "BM123456"} {
		if _, err := Peek([]byte(data), Limits{}); !errors.Is(err, ErrNotImage) {
			t.Errorf("Peek(%q) = %v", data, err)
		}
		if _, _, err := Decode(context.Background(), strings.NewReader(data), Limits{}); !errors.Is(err, ErrNotImage) {
			t.Errorf("Decode(%q) = %v", data, err)
		}
	}
}

func TestDamaged(t *testing.T) {
	for name, s := range samples(t) {
		for part, data := range map[string][]byte{
			"header only": s.data[:16],
			"truncated":   s.data[:len(s.data)-12],
			"garbage":     append(slices.Clone(s.data[:16]), bytes.Repeat([]byte{0x5a}, 200)...),
		} {
			// The first frame of the GIF is whole without the end of the file.
			if name == "gif" && part == "truncated" {
				data = s.data[:bytes.Index(s.data, []byte{0x2c})+12]
			}
			if _, _, err := Decode(context.Background(), bytes.NewReader(data), Limits{}); !errors.Is(err, ErrDamaged) {
				t.Errorf("%s %s: %v", name, part, err)
			}
		}
	}
}

// huge returns images whose headers claim far more pixels than their few bytes hold.
func huge(t *testing.T) map[string][]byte {
	t.Helper()
	s := samples(t)
	pngData := slices.Clone(s["png"].data)
	binary.BigEndian.PutUint32(pngData[16:], 100_000)
	binary.BigEndian.PutUint32(pngData[20:], 100_000)
	binary.BigEndian.PutUint32(pngData[29:], crc32.ChecksumIEEE(pngData[12:29]))
	gifData := slices.Clone(s["gif"].data)
	copy(gifData[6:], "\xff\xff\xff\xff")
	jpegData := slices.Clone(s["jpeg"].data)
	sof := bytes.Index(jpegData, []byte{0xff, 0xc0})
	copy(jpegData[sof+5:], "\xff\xff\xff\xff")
	// An extended WebP with a canvas of 30000 by 30000.
	webpData := []byte("RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x10\x00\x00\x00\x2f\x75\x00\x2f\x75\x00")
	return map[string][]byte{"png": pngData, "gif": gifData, "jpeg": jpegData, "webp": webpData}
}

func TestTooManyPixels(t *testing.T) {
	for name, data := range huge(t) {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, info, err := Decode(context.Background(), bytes.NewReader(data), Limits{})
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrTooLarge) || info.Width < 30000 {
			t.Errorf("%s: %v, %v", name, info, err)
		}
		if used := after.TotalAlloc - before.TotalAlloc; used > 1<<20 {
			t.Errorf("%s: allocated %d bytes", name, used)
		}
		if _, err := Peek(data, Limits{}); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: Peek = %v", name, err)
		}
	}
}

func TestTooManyBytes(t *testing.T) {
	data := append(slices.Clone(samples(t)["png"].data), make([]byte, DefaultMaxBytes)...)
	_, info, err := Decode(context.Background(), bytes.NewReader(data), Limits{})
	if !errors.Is(err, ErrTooLarge) || info.Format != PNG {
		t.Errorf("Decode = %v, %v", info, err)
	}
}

func TestLimits(t *testing.T) {
	for name, s := range samples(t) {
		pixels, size := s.info.Width*s.info.Height, int64(len(s.data))
		for _, c := range []struct {
			limits Limits
			want   error
		}{
			{Limits{MaxPixels: pixels, MaxBytes: size}, nil},
			{Limits{MaxPixels: -1, MaxBytes: -1}, nil},
			{Limits{MaxPixels: math.MaxInt, MaxBytes: math.MaxInt64}, nil},
			{Limits{MaxBytes: size - 1}, ErrTooLarge},
		} {
			if _, _, err := Decode(context.Background(), bytes.NewReader(s.data), c.limits); !errors.Is(err, c.want) {
				t.Errorf("%s with %+v: %v, want %v", name, c.limits, err, c.want)
			}
		}
		if pixels == 1 {
			continue
		}
		fewer := Limits{MaxPixels: pixels - 1}
		if _, info, err := Decode(context.Background(), bytes.NewReader(s.data), fewer); !errors.Is(err, ErrTooLarge) || info != s.info {
			t.Errorf("%s with %+v: %v, %v", name, fewer, info, err)
		}
		if info, err := Peek(s.data, fewer); !errors.Is(err, ErrTooLarge) || info != s.info {
			t.Errorf("%s: Peek with %+v: %v, %v", name, fewer, info, err)
		}
	}
	if info, err := Peek(huge(t)["png"], Limits{MaxPixels: math.MaxInt}); err != nil || info.Width != 100_000 {
		t.Errorf("Peek with a raised limit = %v, %v", info, err)
	}
}

// exif puts an EXIF segment with one directory entry behind the start of a JPEG.
func exif(data []byte, order binary.AppendByteOrder, value uint16) []byte {
	tiff := []byte("II*\x00")
	if order == binary.AppendByteOrder(binary.BigEndian) {
		tiff = []byte("MM\x00*")
	}
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 1)
	tiff = order.AppendUint16(tiff, 0x0112)
	tiff = order.AppendUint16(tiff, 3)
	tiff = order.AppendUint32(tiff, 1)
	tiff = order.AppendUint16(tiff, value)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	return segment(data, append([]byte("Exif\x00\x00"), tiff...))
}

func segment(data, payload []byte) []byte {
	out := append(slices.Clone(data[:2]), 0xff, 0xe1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(payload)+2))
	return append(append(out, payload...), data[2:]...)
}

func TestOrientation(t *testing.T) {
	red, green := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}
	stored := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			switch {
			case y < 8 && x < 16:
				stored.Set(x, y, red)
			case y < 8:
				stored.Set(x, y, green)
			default:
				stored.Set(x, y, color.Black)
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, stored, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	// The corner, as a unit point, where the stored top left and top right show.
	tl, tr, bl, br := image.Pt(0, 0), image.Pt(1, 0), image.Pt(0, 1), image.Pt(1, 1)
	corners := [8][2]image.Point{{tl, tr}, {tr, tl}, {br, bl}, {bl, br}, {tl, bl}, {tr, br}, {br, tr}, {bl, tl}}
	for i, want := range corners {
		order := []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian}[i%2]
		data := exif(buf.Bytes(), order, uint16(i+1))
		size := image.Pt(32, 16)
		if i >= 4 {
			size = image.Pt(16, 32)
		}
		checkTurned(t, i+1, data, size, want)
	}
}

// checkTurned decodes data and looks for red and green near the wanted corners.
func checkTurned(t *testing.T, turn int, data []byte, size image.Point, corners [2]image.Point) {
	t.Helper()
	img, info, err := Decode(context.Background(), bytes.NewReader(data), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if peek, err := Peek(data, Limits{}); err != nil || peek != info || image.Pt(info.Width, info.Height) != size {
		t.Errorf("%d: info %v, peek %v %v", turn, info, peek, err)
	}
	if img.Bounds().Size() != size {
		t.Errorf("%d: size %v", turn, img.Bounds().Size())
	}
	for k, c := range []color.RGBA{{R: 255}, {G: 255}} {
		at := image.Pt(2+corners[k].X*(size.X-5), 2+corners[k].Y*(size.Y-5))
		r, g, _, _ := img.At(at.X, at.Y).RGBA()
		if (r > 0x8000) != (c.R > 0) || (g > 0x8000) != (c.G > 0) {
			t.Errorf("%d: at %v r=%x g=%x, want %v", turn, at, r, g, c)
		}
	}
}

func TestBrokenEXIF(t *testing.T) {
	base := samples(t)["jpeg"].data
	tiff := func(s string) []byte { return segment(base, []byte("Exif\x00\x00"+s)) }
	for name, data := range map[string][]byte{
		"short":           tiff("II"),
		"directory far":   tiff("II*\x00\xff\xff\xff\xff"),
		"too many":        tiff("MM\x00*\x00\x00\x00\x08\xff\xff\x00\x01"),
		"bad value":       exif(base, binary.LittleEndian, 9),
		"length past end": append([]byte("\xff\xd8\xff\xe1\xff\xff"), "Exif\x00\x00II"...),
		"length zero":     []byte("\xff\xd8\xff\xe1\x00\x00\x00\x00"),
		"fill bytes":      []byte("\xff\xd8\xff\xff\xff\xff\xff"),
	} {
		if got := orientation(data); got != 1 {
			t.Errorf("%s: %d", name, got)
		}
	}
	for n := range len(exif(base, binary.BigEndian, 6)) {
		orientation(exif(base, binary.BigEndian, 6)[:n])
	}
}

// cancelAfter ends the context once the input has been read in full.
type cancelAfter struct {
	r      io.Reader
	cancel context.CancelFunc
}

func (c cancelAfter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil {
		c.cancel()
	}
	return n, err
}

func TestCancel(t *testing.T) {
	data := samples(t)["png"].data
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := Decode(ctx, bytes.NewReader(data), Limits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("before reading: %v", err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if _, _, err := Decode(ctx, cancelAfter{bytes.NewReader(data), cancel}, Limits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("before decoding: %v", err)
	}
}

func TestReadError(t *testing.T) {
	broken := errors.New("connection lost")
	if _, _, err := Decode(context.Background(), iotest.ErrReader(broken), Limits{}); !errors.Is(err, broken) {
		t.Errorf("Decode = %v", err)
	}
}

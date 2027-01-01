package picture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"

	"golang.org/x/image/webp"
)

// The limits that apply where Limits sets none.
const (
	DefaultMaxPixels = 40_000_000
	DefaultMaxBytes  = 32 << 20
)

// Limits are the bounds of what is decoded. The zero value holds the defaults.
type Limits struct {
	// MaxPixels is the most pixels an image may have. 0 or less means DefaultMaxPixels.
	MaxPixels int
	// MaxBytes is the largest file that is decoded. 0 or less means DefaultMaxBytes.
	MaxBytes int64
}

func (l Limits) orDefault() Limits {
	if l.MaxPixels <= 0 {
		l.MaxPixels = DefaultMaxPixels
	}
	if l.MaxBytes <= 0 {
		l.MaxBytes = DefaultMaxBytes
	}
	return l
}

var (
	// ErrNotImage means that the content is none of the known formats.
	ErrNotImage = errors.New("not an image")
	// ErrTooLarge means more than the Limits allow.
	ErrTooLarge = errors.New("image too large")
	// ErrDamaged means content of a known format that cannot be read.
	ErrDamaged = errors.New("damaged image")
)

// Format is the name of an image format.
type Format string

// The known formats.
const (
	PNG  Format = "PNG"
	JPEG Format = "JPEG"
	GIF  Format = "GIF"
	WebP Format = "WebP"
)

// Info is what the header of an image says. Width and Height are those of the image as shown, after the
// orientation of a JPEG.
type Info struct {
	Format        Format
	Width, Height int
}

type codec struct {
	format Format
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
}

// sniff tells the format by the content; a file name says nothing about it.
func sniff(data []byte) (codec, bool) {
	has := func(at int, magic string) bool {
		return len(data) >= at+len(magic) && string(data[at:at+len(magic)]) == magic
	}
	switch {
	case has(0, "\x89PNG\r\n\x1a\n"):
		return codec{PNG, png.DecodeConfig, png.Decode}, true
	case has(0, "\xff\xd8\xff"):
		return codec{JPEG, jpeg.DecodeConfig, jpeg.Decode}, true
	case has(0, "GIF87a"), has(0, "GIF89a"):
		// Decode stops after the first frame.
		return codec{GIF, gif.DecodeConfig, gif.Decode}, true
	case has(0, "RIFF") && has(8, "WEBPVP8"):
		return codec{WebP, webp.DecodeConfig, webp.Decode}, true
	}
	return codec{}, false
}

// Peek reads format and size from the start of a file without decoding the image. With ErrTooLarge the Info is
// complete, with any other error at most Format is set. ErrDamaged may also mean that head ends before the size.
func Peek(head []byte, limits Limits) (Info, error) {
	c, ok := sniff(head)
	if !ok {
		return Info{}, ErrNotImage
	}
	info, _, err := c.header(bytes.NewReader(head), head, limits.orDefault().MaxPixels)
	return info, err
}

// header checks the size against maxPixels and also returns the orientation.
func (c codec) header(r io.Reader, data []byte, maxPixels int) (info Info, turn int, err error) {
	info, turn = Info{Format: c.format}, 1
	defer recoverDamaged(&err)
	cfg, err := c.config(r)
	if err != nil {
		return info, turn, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return info, turn, ErrDamaged
	}
	if c.format == JPEG {
		turn = orientation(data)
	}
	info.Width, info.Height = cfg.Width, cfg.Height
	if turn >= 5 {
		info.Width, info.Height = cfg.Height, cfg.Width
	}
	// Division, because the product can overflow.
	if cfg.Width > maxPixels/cfg.Height {
		return info, turn, ErrTooLarge
	}
	return info, turn, nil
}

// Decode reads a whole image, of a GIF the first frame, and turns a JPEG as its orientation says. It returns a
// pointer type. It ends with the error of ctx when that ends; an error of r comes back as it is.
func Decode(ctx context.Context, r io.Reader, limits Limits) (image.Image, Info, error) {
	limits = limits.orDefault()
	var buf bytes.Buffer
	_, err := buf.ReadFrom(io.LimitReader(ctxReader{ctx, r}, min(limits.MaxBytes, math.MaxInt64-1)+1))
	if err != nil {
		return nil, Info{}, err
	}
	data := buf.Bytes()
	c, ok := sniff(data)
	if !ok {
		return nil, Info{}, ErrNotImage
	}
	if int64(len(data)) > limits.MaxBytes {
		return nil, Info{Format: c.format}, ErrTooLarge
	}
	info, turn, err := c.header(ctxReader{ctx, bytes.NewReader(data)}, data, limits.MaxPixels)
	var img image.Image
	if err == nil {
		img, err = c.pixels(ctxReader{ctx, bytes.NewReader(data)})
	}
	// Some decoders hide the error of the reader, so ask the context itself.
	if ended := ctx.Err(); ended != nil {
		return nil, info, ended
	}
	if err != nil {
		return nil, info, err
	}
	if turn != 1 {
		img = &turned{img, turn}
	}
	return img, info, nil
}

func (c codec) pixels(r io.Reader) (img image.Image, err error) {
	defer recoverDamaged(&err)
	img, err = c.decode(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return img, nil
}

// recoverDamaged keeps a fault of a decoder on crafted content from ending the program.
func recoverDamaged(err *error) {
	if p := recover(); p != nil {
		*err = fmt.Errorf("%w: %v", ErrDamaged, p)
	}
}

// ctxReader fails once its context has ended, which also stops a decoder that reads from it.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

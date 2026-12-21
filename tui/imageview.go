package tui

import (
	"errors"
	"image"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// An image area is marked in the drawn text like an icon, by a placeholder of one cell in each of its cells, so that
// whatever is drawn over any cell also hides the image, and Place finds where the area ended up. One code point of
// plane 16 stands for each ImageView.
const (
	imageMark = 0x10F000
	maxImages = 0x400
	defaultCW = 10 // the cell size Bubble Tea assumes until the terminal tells
	defaultCH = 20
)

func isImagePlaceholder(r rune) bool { return r >= imageMark && r < imageMark+maxImages }

// ImageView shows one decoded image in an area of cells: centred, whole, in its aspect ratio and never larger than its
// natural size. The application makes one for each area with Icons.NewImageView, sets the image, puts View into its
// drawn screen and lets Icons.Place finish that screen. Icons asks the terminal; where it draws no images, Available
// is false and the application shows something else. The values are not safe for concurrent use.
type ImageView struct {
	icons *Icons
	slot  int
	src   image.Image
	gen   int // changes with each image, so a late result is told
	// cols and rows are the area of the last View.
	cols, rows int
	// pending is what the command in flight scales; done is the last finished result.
	pending imageKey
	done    *imageScaled
}

// imageKey is everything a scaled image depends on.
type imageKey struct {
	gen, cols, rows, cellW, cellH int
}

// imageScaled is the message of a finished scaling; Icons.Update takes it.
type imageScaled struct {
	view *ImageView
	key  imageKey
	img  *image.NRGBA
	// cols and rows are the box of img in cells.
	cols, rows int
}

// NewImageView makes an image view of i. It refuses a view beyond the first 1024 of i, as each needs a code point of
// its own in the drawn text: an application makes one for each area, not for each image.
func (i *Icons) NewImageView() (*ImageView, error) {
	if len(i.views) >= maxImages {
		return nil, errors.New("too many image views")
	}
	v := &ImageView{icons: i, slot: len(i.views)}
	i.views = append(i.views, v)
	return v, nil
}

// Set shows img from the next View on; nil or an empty image shows nothing. A different value counts as a different
// image, so the application passes the same one for as long as it is the same.
func (v *ImageView) Set(img image.Image) {
	if img != nil && img.Bounds().Empty() {
		img = nil
	}
	if img == v.src {
		return
	}
	v.src, v.done, v.pending = img, nil, imageKey{}
	v.gen++
}

// Available reports whether the terminal draws images and the choice allows them, see Icons.Images. Where it is false
// the application shows something of its own in the area.
func (v *ImageView) Available() bool { return v.icons.Images() }

func (v *ImageView) key() imageKey {
	cw, ch := v.icons.cellW, v.icons.cellH
	if cw <= 0 || ch <= 0 {
		cw, ch = defaultCW, defaultCH
	}
	return imageKey{v.gen, v.cols, v.rows, cw, ch}
}

// View is the area of width by height cells for the drawn screen. The command it returns scales the image to the area
// off the event loop and is nil when nothing is to do: the application runs it and passes its message to
// Icons.Update, after which the next drawing shows the image. Until then, and where the terminal draws no images, the
// area stays blank.
func (v *ImageView) View(width, height int) (string, tea.Cmd) {
	v.cols, v.rows = max(width, 0), max(height, 0)
	line := strings.Repeat(string(rune(imageMark+v.slot)), v.cols)
	text := strings.TrimSuffix(strings.Repeat(line+"\n", v.rows), "\n")
	key := v.key()
	if v.src == nil || v.cols == 0 || v.rows == 0 || !v.Available() || v.pending == key || v.done != nil && v.done.key == key {
		return text, nil
	}
	v.pending = key
	src, scale := v.src, scaleImage
	return text, func() tea.Msg {
		msg := scale(src, key)
		msg.view = v
		return msg
	}
}

func (v *ImageView) take(msg imageScaled) {
	if msg.key == v.pending {
		v.done, v.pending = &msg, imageKey{}
	}
}

// imageCells are the cells of one area that are still on the screen.
type imageCells struct {
	n              int
	x0, y0, x1, y1 int // bounding box, x1 and y1 exclusive
}

func (c *imageCells) add(x, y int) {
	if c.n == 0 {
		c.x0, c.y0, c.x1, c.y1 = x, y, x+1, y+1
	}
	c.n++
	c.x0, c.y0, c.x1, c.y1 = min(c.x0, x), min(c.y0, y), max(c.x1, x+1), max(c.y1, y+1)
}

// placed is the image for the cells that are left of the area, if all of them are and the image is scaled for it.
func (v *ImageView) placed(c imageCells) (tea.Image, bool) {
	if c.n == 0 || c.n != v.cols*v.rows || c.x1-c.x0 != v.cols || c.y1-c.y0 != v.rows ||
		v.done == nil || v.done.key != v.key() || !v.Available() {
		return tea.Image{}, false
	}
	d := v.done
	return tea.Image{Image: d.img, X: c.x0 + (v.cols-d.cols)/2, Y: c.y0 + (v.rows-d.rows)/2, Width: d.cols, Height: d.rows}, true
}

// scaleImage fits src into the area of key at most at its natural size. The result is a canvas of whole cells with the
// image in its middle, so that the terminal draws it one to one and keeps the aspect ratio to the pixel.
func scaleImage(src image.Image, key imageKey) imageScaled {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	maxW, maxH := key.cols*key.cellW, key.rows*key.cellH
	dw, dh := w, h
	switch {
	case w <= maxW && h <= maxH:
	case w*maxH > h*maxW: // the width limits
		dw, dh = maxW, max(h*maxW/w, 1)
	default:
		dw, dh = max(w*maxH/h, 1), maxH
	}
	cols, rows := (dw+key.cellW-1)/key.cellW, (dh+key.cellH-1)/key.cellH
	canvas := image.NewNRGBA(image.Rect(0, 0, cols*key.cellW, rows*key.cellH))
	ox, oy := (canvas.Rect.Dx()-dw)/2, (canvas.Rect.Dy()-dh)/2
	for y := range dh {
		sy0, sy1 := b.Min.Y+y*h/dh, b.Min.Y+max((y+1)*h/dh, y*h/dh+1)
		for x := range dw {
			sx0, sx1 := b.Min.X+x*w/dw, b.Min.X+max((x+1)*w/dw, x*w/dw+1)
			var r, g, bl, a, n uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					pr, pg, pb, pa := src.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(pr), g+uint64(pg), bl+uint64(pb), a+uint64(pa), n+1
				}
			}
			// The mean of the premultiplied values, back to straight colour.
			if a /= n; a != 0 {
				canvas.SetNRGBA(ox+x, oy+y, color.NRGBA{R: uint8(r / n * 0xffff / a >> 8), G: uint8(g / n * 0xffff / a >> 8),
					B: uint8(bl / n * 0xffff / a >> 8), A: uint8(a >> 8)})
			}
		}
	}
	return imageScaled{key: key, img: canvas, cols: cols, rows: rows}
}

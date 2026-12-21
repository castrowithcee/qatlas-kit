package tui

import (
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

var cell10x20 = tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20}

// solid is a picture of w by h pixels that is opaque everywhere.
func solid(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, red)
		}
	}
	return img
}

// imageSet is a set the terminal answered for, with a view that shows img in an area of cols by rows.
func imageSet(t *testing.T, support tea.ImageSupportMsg, img image.Image, cols, rows int) (*Icons, *ImageView, string) {
	t.Helper()
	set := newIcons(t, IconsSpec{})
	set.Update(support)
	v, err := set.NewImageView()
	if err != nil {
		t.Fatal(err)
	}
	v.Set(img)
	return set, v, scaled(t, set, v, cols, rows)
}

// scaled draws the area and runs what View asks for, as the event loop would.
func scaled(t *testing.T, set *Icons, v *ImageView, cols, rows int) string {
	t.Helper()
	text, cmd := v.View(cols, rows)
	if cmd != nil {
		set.Update(cmd())
	}
	return text
}

// opaque is the box of the pixels of img that are not clear.
func opaque(img image.Image) image.Rectangle {
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func placeImage(t *testing.T, set *Icons, text string, cols, rows int) (string, []tea.Image) {
	t.Helper()
	return set.Place(looks(t)["dark"].WithIcons(set), text, cols, rows)
}

// The image keeps its aspect ratio, stands in the middle of its area and is not larger than it is.
func TestImageKeepsRatioAndNaturalSize(t *testing.T) {
	for name, tt := range map[string]struct {
		w, h             int // the picture
		cols, rows       int // the area
		wantW, wantH     int // the picture as shown, in pixels
		boxCols, boxRows int
	}{
		"wide and large": {400, 100, 20, 10, 200, 50, 20, 3},
		"tall and large": {100, 800, 20, 10, 25, 200, 3, 10},
		"small":          {20, 20, 20, 10, 20, 20, 2, 1},
		"exact":          {200, 200, 20, 10, 200, 200, 20, 10},
		"one pixel":      {1, 1, 20, 10, 1, 1, 1, 1},
		"thin and large": {1000, 1, 20, 10, 200, 1, 20, 1},
	} {
		set, _, text := imageSet(t, cell10x20, solid(tt.w, tt.h), tt.cols, tt.rows)
		out, images := placeImage(t, set, "ab\n"+text+"\ncd", tt.cols, tt.rows+2)
		if strings.ContainsFunc(out, isIconPlaceholder) {
			t.Errorf("%s: a placeholder is left", name)
		}
		if len(images) != 1 {
			t.Fatalf("%s: %d images, want 1", name, len(images))
		}
		im := images[0]
		if got := opaque(im.Image).Size(); got != image.Pt(tt.wantW, tt.wantH) {
			t.Errorf("%s: shown as %v pixels, want %d×%d", name, got, tt.wantW, tt.wantH)
		}
		if im.Width != tt.boxCols || im.Height != tt.boxRows {
			t.Errorf("%s: box %d×%d cells, want %d×%d", name, im.Width, im.Height, tt.boxCols, tt.boxRows)
		}
		if b := im.Image.Bounds(); b.Dx() != im.Width*10 || b.Dy() != im.Height*20 {
			t.Errorf("%s: the canvas is %v, not whole cells of the box", name, b)
		}
		if x, y := (tt.cols-im.Width)/2, 1+(tt.rows-im.Height)/2; im.X != x || im.Y != y {
			t.Errorf("%s: at %d,%d, want %d,%d", name, im.X, im.Y, x, y)
		}
	}
}

// Scaling down takes the mean, so a fine pattern does not turn into one of its colours.
func TestImageIsScaledByTheMean(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	for y := range 400 {
		for x := range 400 {
			if (x+y)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 200, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 100, A: 255})
			}
		}
	}
	set, _, text := imageSet(t, cell10x20, img, 10, 5) // 100×100 pixels
	_, images := placeImage(t, set, text, 10, 5)
	if c := images[0].Image.At(50, 50).(color.NRGBA); c.R < 145 || c.R > 155 || c.A != 255 {
		t.Errorf("the mean is %v", c)
	}
}

// Nothing a window, the command line or a menu draws is covered by the image, and the dimmed screen behind a dialog has
// none.
func TestNoImageCoversWhatStandsOverTheScreen(t *testing.T) {
	const width, height = 80, 24
	set, _, text := imageSet(t, cell10x20, solid(2000, 1000), width, height)
	st := looks(t)["dark"].WithIcons(set)
	room := Rect{Width: width, Height: height}
	commands, _ := sampleCommandLine(t, i18n.English, sampleCommands())
	menu := samplePathNav(t, i18n.English)
	if !menu.OpenOverview(pathSpec(width)) {
		t.Fatal("the menu did not open")
	}
	dialog := newSampleDialog(t, confirmSpec(), i18n.English)
	list := filledList(t, nil)
	if _, images := set.Place(st, text, width, height); len(images) != 1 {
		t.Fatalf("%d images without a window, want 1", len(images))
	}
	for name, draw := range map[string]func(screen string) (string, []Target, bool){
		"dialog":       func(s string) (string, []Target, bool) { return dialog.Overlay(st, s, width, height, room) },
		"command line": func(s string) (string, []Target, bool) { return commands.Overlay(st, s, width, height, room) },
		"menu":         func(s string) (string, []Target, bool) { return menu.Overlay(st, s, width, height, room) },
		"list":         func(s string) (string, []Target, bool) { return list.Overlay(st, s, width, height, room) },
	} {
		view, _, ok := draw(text)
		if !ok {
			t.Fatalf("%s: no room", name)
		}
		out, images := set.Place(st, view, width, height)
		if len(images) != 0 {
			t.Errorf("%s: the image stands under the window", name)
		}
		if strings.ContainsFunc(out, isIconPlaceholder) {
			t.Errorf("%s: a placeholder is left", name)
		}
	}
	// A window over a part of the area that is not in the screen takes no cell of it, so the image stays.
	small, _, text := imageSet(t, cell10x20, solid(2000, 1000), 20, 5)
	view := strings.Repeat(strings.Repeat("-", 40)+"\n", 3) + text
	if _, images := placeImage(t, small, view, 40, 8); len(images) != 1 {
		t.Errorf("%d images in a screen without a window, want 1", len(images))
	}
	// One cell taken, or the area cut off by the edge of the screen, hides it.
	for name, covered := range map[string]string{
		"cell":   strings.Replace(view, string(rune(imageMark)), "X", 1),
		"corner": strings.TrimSuffix(view, string(rune(imageMark))) + "X",
	} {
		if _, images := placeImage(t, small, covered, 40, 8); len(images) != 0 {
			t.Errorf("%s: the image shows with a cell of its area gone", name)
		}
	}
	if _, images := placeImage(t, small, view, 40, 6); len(images) != 0 {
		t.Error("the image shows in a screen that cuts off its area")
	}
}

// After the image left the screen, nothing of it is returned, whatever was drawn before.
func TestNoImageStaysAfterTheAreaLeavesTheScreen(t *testing.T) {
	set, v, text := imageSet(t, cell10x20, solid(100, 100), 10, 5)
	if _, images := placeImage(t, set, text, 10, 5); len(images) != 1 {
		t.Fatalf("%d images, want 1", len(images))
	}
	out, images := placeImage(t, set, "another page", 20, 1)
	if out != "another page" || images != nil {
		t.Errorf("%q, %d images", out, len(images))
	}
	v.Set(nil)
	if text := scaled(t, set, v, 10, 5); len(mustImages(placeImage(t, set, text, 10, 5))) != 0 {
		t.Error("an image shows after Set(nil)")
	}
}

func mustImages(_ string, images []tea.Image) []tea.Image { return images }

// The terminal says what it draws, tmux says what is behind it, and the choice of the user counts; the form of the
// icons does not.
func TestImagesForEveryTerminal(t *testing.T) {
	answers := map[string]func() (string, error){"outside": nil,
		"sixel":  func() (string, error) { return "256,RGB,sixel,title\n", nil },
		"plain":  func() (string, error) { return "256,RGB,nosixel,title\n", nil },
		"failed": func() (string, error) { return "sixel", errors.New("no server") }}
	for protocol := tea.ImageProtocolAuto; protocol <= tea.ImageProtocolITerm2; protocol++ {
		for mux, features := range answers {
			for _, choice := range []IconChoice{{}, {Form: IconNerdFont}, {Form: IconNone}, {NoPictures: true}} {
				set := newIcons(t, IconsSpec{})
				set.features = features
				choose(t, set, choice)
				v, err := set.NewImageView()
				if err != nil {
					t.Fatal(err)
				}
				v.Set(solid(30, 30))
				msg := tea.ImageSupportMsg{Protocol: protocol, CellWidth: 10, CellHeight: 20}
				if cmd := set.Update(msg); cmd != nil {
					if v.Available() {
						t.Errorf("%v in tmux: an image before tmux answered", protocol)
					}
					set.Update(cmd())
				}
				want := !choice.NoPictures && (protocol == tea.ImageProtocolKitty || protocol == tea.ImageProtocolITerm2 ||
					protocol == tea.ImageProtocolSixel && (mux == "outside" || mux == "sixel"))
				text := scaled(t, set, v, 5, 2)
				out, images := placeImage(t, set, text, 5, 2)
				if v.Available() != want || (len(images) == 1) != want {
					t.Errorf("%v, tmux %s, %+v: available %v, %d images, want %v", protocol, mux, choice, v.Available(), len(images), want)
				}
				if strings.ContainsFunc(out, isIconPlaceholder) || out != "     \n     " {
					t.Errorf("%v, tmux %s, %+v: area is %q", protocol, mux, choice, out)
				}
			}
		}
	}
}

// The pictures of the icons answer as they did, and the terminal is asked once for both.
func TestImagesShareTheAnswerOfTheIcons(t *testing.T) {
	set := newIcons(t, IconsSpec{Icons: gardenIcons(t)})
	set.Update(cell10x20)
	choose(t, set, IconChoice{Form: IconNone})
	if set.Pictures() || !set.Images() {
		t.Errorf("form none: pictures %v, images %v", set.Pictures(), set.Images())
	}
	if cmd := set.Update(tea.WindowSizeMsg{Width: 80, Height: 24}); cmd == nil {
		t.Fatal("the first size asks nothing")
	} else if batch := cmd().(tea.BatchMsg); len(batch) != 3 {
		t.Errorf("the first size asks %d things, so a view asks the terminal itself", len(batch))
	}
}

// The same image in the same area is scaled and sent once.
func TestSameImageIsNotSentAgain(t *testing.T) {
	set, v, text := imageSet(t, cell10x20, solid(500, 500), 10, 5)
	_, a := placeImage(t, set, text, 10, 5)
	for range 3 {
		text, cmd := v.View(10, 5)
		if cmd != nil {
			t.Fatal("the image is scaled again")
		}
		if _, b := placeImage(t, set, "x\n"+text, 10, 6); len(b) != 1 || b[0].Image != a[0].Image {
			t.Fatal("the image is another value")
		}
	}
	v.Set(v.src) // the same picture
	if _, cmd := v.View(10, 5); cmd != nil {
		t.Error("the same picture is scaled again")
	}
	if _, cmd := v.View(9, 5); cmd == nil {
		t.Error("another area is not scaled")
	}
	v.Set(solid(500, 500))
	if _, cmd := v.View(10, 5); cmd == nil {
		t.Error("another picture is not scaled")
	}
	// Until the answer comes, the old size shows nothing and the command is not made twice.
	v.View(10, 5)
	if _, cmd := v.View(10, 5); cmd != nil {
		t.Error("the same area is scaled twice at once")
	}
}

// An answer for an old picture or area, or for another set, is dropped; a new cell size scales again.
func TestLateScalingIsDropped(t *testing.T) {
	set, v, _ := imageSet(t, cell10x20, solid(500, 500), 10, 5)
	_, cmd := v.View(11, 5)
	late := cmd()
	text, current := v.View(12, 5)
	set.Update(late)
	if _, images := placeImage(t, set, text, 12, 5); len(images) != 0 {
		t.Fatalf("%d images for an old answer, want none", len(images))
	}
	set.Update(current())
	if _, images := placeImage(t, set, text, 12, 5); len(images) != 1 {
		t.Fatalf("%d images, want 1", len(images))
	}
	other := newIcons(t, IconsSpec{})
	other.Update(cell10x20)
	other.Update(late)
	if v.done == nil || v.done.key.cols != 12 {
		t.Error("an old answer replaced the new one")
	}
	set.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 20, CellHeight: 40})
	if _, cmd := v.View(12, 5); cmd == nil {
		t.Error("a new cell size is not scaled for")
	}
}

func TestImageViewsAreLimited(t *testing.T) {
	set := newIcons(t, IconsSpec{})
	for range maxImages {
		if _, err := set.NewImageView(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := set.NewImageView(); err == nil {
		t.Error("view beyond the limit")
	}
}

// Text from outside shows no image, and an area that is dimmed behind a window goes blank.
func TestImagePlaceholdersAreMasked(t *testing.T) {
	r := string(rune(imageMark))
	if got := EscapeTabs("a" + r); strings.ContainsFunc(got, isImagePlaceholder) {
		t.Errorf("not masked: %q", got)
	}
	if err := CheckIcon(r); err == nil {
		t.Error("the placeholder is an icon")
	}
	if got := fadeIcons("a" + r + string(rune(imageMark+maxImages-1))); got != "a  " {
		t.Errorf("faded: %q", got)
	}
	if isImagePlaceholder(imageMark+maxImages) || !isImagePlaceholder(imageMark+maxImages-1) {
		t.Error("the range of the placeholders")
	}
	// Every placeholder is one cell wide.
	for c := rune(imageMark); c < imageMark+maxImages; c++ {
		if g, w := ansi.StringWidth(string(c)), ansi.StringWidthWc(string(c)); g != 1 || w != 1 {
			t.Fatalf("U+%X is %d and %d cells wide", c, g, w)
		}
	}
}

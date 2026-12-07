package snap

import (
	"image"
	"image/color"
	"testing"

	"godraw/internal/geo"
)

// near reports whether two colors are within tol of each other in each
// channel, as a renderer's antialiasing and color space leave them.
func near(c color.RGBA, r, g, b uint8, tol int) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, r) <= tol && d(c.G, g) <= tol && d(c.B, b) <= tol
}

func TestRenderSelectionAndShapes(t *testing.T) {
	shot := shotOf(40, 40, color.RGBA{0, 0, 255, 255})
	l := NewLayer(shot, 1)
	l.Style.Color = Hex("#ff0000")
	l.Style.Width = 4
	rectAt(l, geo.V(10, 10), geo.V(30, 30))
	out := Render(l, geo.Box{X: 0, Y: 0, W: 40, H: 40})
	if out == nil {
		t.Fatal("no picture")
	}
	if got := out.Bounds().Dx(); got != 40 {
		t.Fatalf("picture is %d pixels wide, want 40", got)
	}
	// The rectangle's top edge crosses the middle of the picture.
	if c := out.RGBAAt(20, 10); !near(c, 255, 0, 0, 40) {
		t.Fatalf("the rectangle's edge is %v", c)
	}
	// It is not filled, so its inside keeps the screen's blue.
	if c := out.RGBAAt(20, 20); !near(c, 0, 0, 255, 40) {
		t.Fatalf("the inside of the rectangle is %v", c)
	}
}

func TestRenderCropsToSelection(t *testing.T) {
	shot := shotOf(40, 40, color.RGBA{0, 255, 0, 255})
	l := NewLayer(shot, 1)
	out := Render(l, geo.Box{X: 10, Y: 20, W: 20, H: 10})
	if out == nil {
		t.Fatal("no picture")
	}
	if b := out.Bounds(); b.Dx() != 20 || b.Dy() != 10 {
		t.Fatalf("picture is %dx%d, want 20x10", b.Dx(), b.Dy())
	}
	if c := out.RGBAAt(0, 0); !near(c, 0, 255, 0, 40) {
		t.Fatalf("the picture's corner is %v", c)
	}
	// A selection past the shot's edge takes what there is of it.
	if out = Render(l, geo.Box{X: 30, Y: 30, W: 40, H: 40}); out == nil || out.Bounds().Dx() != 10 {
		t.Fatalf("a selection past the edge made %v", out)
	}
}

func TestRenderAtDevicePixels(t *testing.T) {
	// A Retina shot: 80 pixels beside 40 DIPs.
	shot := shotOf(80, 80, color.RGBA{0, 0, 255, 255})
	l := NewLayer(shot, 2)
	l.Style.Color = Hex("#ff0000")
	l.Style.Width = 2
	rectAt(l, geo.V(10, 10), geo.V(20, 20))
	out := Render(l, geo.Box{X: 0, Y: 0, W: 40, H: 40})
	if out == nil {
		t.Fatal("no picture")
	}
	if got := out.Bounds().Dx(); got != 80 {
		t.Fatalf("picture is %d pixels wide, want 80", got)
	}
	// The edge of a rectangle at 10 DIPs is at 20 pixels, 4 of them wide.
	if c := out.RGBAAt(30, 20); !near(c, 255, 0, 0, 40) {
		t.Fatalf("the rectangle's edge is %v", c)
	}
	if c := out.RGBAAt(30, 30); !near(c, 0, 0, 255, 40) {
		t.Fatalf("the inside of the rectangle is %v", c)
	}
}

func TestRenderMosaicHidesWhatItCovers(t *testing.T) {
	// A checkerboard of black and white, which a mosaic of cells turns gray.
	shot := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			c := color.RGBA{0, 0, 0, 255}
			if (x/2+y/2)%2 == 0 {
				c = color.RGBA{255, 255, 255, 255}
			}
			shot.SetRGBA(x, y, c)
		}
	}
	l := NewLayer(shot, 1)
	l.Style.Tool = ToolMosaic
	l.Style.Mosaic = MosaicRect
	l.Begin(geo.V(10, 10))
	l.Extend(geo.V(30, 30))
	if !l.Commit() {
		t.Fatal("the mosaic was dropped")
	}
	bits := NewBitmaps()
	bits.Build(l)
	if bits.At(&l.Ats[0]) == nil {
		t.Fatal("the mosaic has no picture")
	}
	out := Render(l, geo.Box{X: 0, Y: 0, W: 40, H: 40})
	if out == nil {
		t.Fatal("no picture")
	}
	// A cell of the mosaic is one gray, where the screen had both tones.
	c := out.RGBAAt(20, 20)
	if !near(c, 128, 128, 128, 24) {
		t.Fatalf("a mosaic cell is %v, not a gray of both tones", c)
	}
	// Outside it, the checkerboard still shows.
	if c := out.RGBAAt(2, 2); !near(c, 255, 255, 255, 40) && !near(c, 0, 0, 0, 40) {
		t.Fatalf("outside the mosaic is %v", c)
	}
}

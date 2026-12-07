package capture

import (
	"image"
	"image/color"
	"testing"

	"godraw/internal/geo"
)

// shotAt returns a shot of a picture of one color.
func shotAt(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestShotFindsItsPixels(t *testing.T) {
	// A Retina display to the right of the main one.
	shot := newShot(7, geo.Box{X: 800, Y: 100, W: 400, H: 300}, 2, shotAt(800, 600, color.RGBA{9, 9, 9, 255}))
	if w, h := shot.Size(); w != 800 || h != 600 {
		t.Fatalf("the shot is %dx%d pixels", w, h)
	}
	if w, h := shot.DIP(); w != 400 || h != 300 {
		t.Fatalf("the shot is %vx%v DIPs", w, h)
	}
	// A point of the screen, at the display's corner and its middle.
	if x, y := shot.PixelOf(geo.V(800, 100)); x != 0 || y != 0 {
		t.Fatalf("the display's corner is pixel %d,%d", x, y)
	}
	if x, y := shot.PixelOf(geo.V(1000, 250)); x != 400 || y != 300 {
		t.Fatalf("the display's middle is pixel %d,%d", x, y)
	}
	if !shot.Contains(geo.V(900, 200)) {
		t.Fatal("a point of the display is not on the shot")
	}
	if shot.Contains(geo.V(700, 200)) {
		t.Fatal("a point of another display is on the shot")
	}
}

func TestAtFindsTheDisplayAPointIsOn(t *testing.T) {
	shots := []Shot{
		newShot(1, geo.Box{X: 0, Y: 0, W: 100, H: 100}, 1, shotAt(100, 100, color.RGBA{0, 0, 0, 255})),
		newShot(2, geo.Box{X: 100, Y: 0, W: 100, H: 100}, 1, shotAt(100, 100, color.RGBA{0, 0, 0, 255})),
	}
	if s, ok := At(shots, geo.V(150, 50)); !ok || s.ID != 2 {
		t.Fatalf("a point of the second display found %v %v", s, ok)
	}
	if _, ok := At(shots, geo.V(250, 50)); ok {
		t.Fatal("a point off every display found one")
	}
}

func TestFitScaleFollowsThePicture(t *testing.T) {
	// A picture of the display's own scale keeps it.
	if got := fitScale(800, 400, 2); got != 2 {
		t.Fatalf("a picture of twice the DIPs took scale %v", got)
	}
	// A picture a pixel short keeps the display's scale.
	if got := fitScale(799, 400, 2); got != 2 {
		t.Fatalf("a picture a pixel short took scale %v", got)
	}
	// A picture of another scale replaces it.
	if got := fitScale(400, 400, 2); got != 1 {
		t.Fatalf("a picture of one pixel a DIP took scale %v", got)
	}
}

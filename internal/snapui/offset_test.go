package snapui

import (
	"image/color"
	"testing"

	"godraw/internal/capture"
	"godraw/internal/geo"
)

// bandedShot returns a shot whose top band, in DIPs, is red and the rest gray:
// what the eye can tell the shot's rows apart by.
func bandedShot(w, h, band int) capture.Shot {
	shot := shotOf(w, h, 1, color.RGBA{100, 100, 100, 255})
	for y := 0; y < band && y < h; y++ {
		for x := 0; x < w; x++ {
			shot.Image.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	return shot
}

func TestPointerMapsIntoTheShot(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	// AppKit placed the window 30 DIPs down the display, as it does for the
	// menu bar's strip.
	o.SetFrame(geo.Box{X: 0, Y: 30, W: screenW, H: screenH - 30})
	tt.Move(10, 20)
	tt.Frame()
	want := geo.V(10, 50)
	if o.pt != want {
		t.Fatalf("the pointer is at %+v on the shot, want %+v", o.pt, want)
	}
}

func TestTheWindowOffsetKeepsThePictureUnderThePointer(t *testing.T) {
	shot := bandedShot(screenW, screenH, 30)
	o, tt, _ := newTest(t, shot)
	o.SetFrame(geo.Box{X: 0, Y: 30, W: screenW, H: screenH - 30})
	tt.Frame()
	// Window row 5 is shot row 35: past the red band, so gray, dimmed 45% to
	// about 55. A picture drawn from the window's own origin would show the
	// shot's row 5 there, red dimmed to about (140, 0, 0).
	if c := pixel(tt, 200, 5); !near(c, 55, 55, 55, 10) {
		t.Fatalf("the window's top row shows %v, not the shot's row 35", c)
	}
	// A drag in the window's DIPs picks the shot's DIPs under it.
	drag(tt, 100, 50, 200, 100)
	want := geo.Box{X: 100, Y: 80, W: 100, H: 50}
	if o.Sel != want {
		t.Fatalf("the drag took %+v, want %+v", o.Sel, want)
	}
}

func TestSelectionsStayInWhatTheWindowShows(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	o.SetFrame(geo.Box{X: 0, Y: 30, W: screenW, H: screenH - 30})
	drag(tt, 40, 40, screenW+200, screenH+200)
	if o.Sel.MaxX() > screenW {
		t.Fatalf("the region runs past the screen: %+v", o.Sel)
	}
	if o.Sel.Y < 30 {
		t.Fatalf("the region reaches the menu bar's strip: %+v", o.Sel)
	}
}

func TestTheToolsPanelSitsInTheWindow(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	o.SetFrame(geo.Box{X: 0, Y: 30, W: screenW, H: screenH - 30})
	drag(tt, 50, 60, 450, 300)
	x, y := o.hudAt()
	if x < 0 || y < 0 || y+hudHeight > screenH-30 {
		t.Fatalf("the panel at %v,%v is outside the window", x, y)
	}
	if err := tt.Click("矩形 — R"); err != nil {
		t.Fatalf("the rectangle's button: %v", err)
	}
}

package snapui

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"godraw/internal/capture"
	"godraw/internal/geo"
)

// twoWindows returns two overlapping windows, the first in front.
func twoWindows() []capture.Window {
	return []capture.Window{
		{ID: 1, Bounds: geo.Box{X: 100, Y: 100, W: 300, H: 200}, App: "Editor"},
		{ID: 2, Bounds: geo.Box{X: 250, Y: 150, W: 300, H: 200}, App: "Terminal"},
	}
}

// clipboardSize decodes the PNG the capture left in the clipboard.
func clipboardSize(t *testing.T, tt *ui.Tester) (w, h int) {
	t.Helper()
	raw, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil {
		t.Fatalf("the clipboard has no PNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decoding the clipboard's picture: %v", err)
	}
	b := img.Bounds()
	return b.Dx(), b.Dy()
}

func TestHoverTakesTheWindowUnderThePointer(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	o.SetTargets(twoWindows())
	tt.Move(150, 150)
	tt.Frame()

	if o.Phase != Aiming {
		t.Fatalf("phase %v while hovering, want the region still being chosen", o.Phase)
	}
	if o.pick != 0 {
		t.Fatalf("the pointer took window %d, want the frontmost", o.pick)
	}
	if o.Sel != o.targets[0].Bounds {
		t.Fatalf("region %+v, want the first window's %+v", o.Sel, o.targets[0].Bounds)
	}
	// The window shows, the rest of the screen is dimmed.
	if c := pixel(tt, 150, 150); !near(c, 100, 100, 100, 8) {
		t.Fatalf("the window shows %v, not the screen's own color", c)
	}
	if c := pixel(tt, 20, 20); !near(c, 55, 55, 55, 10) {
		t.Fatalf("beside the window shows %v, not a dimmed screen", c)
	}
	// Off the windows, the pointer takes nothing again.
	tt.Move(650, 520)
	tt.Frame()
	if o.pick != -1 || o.Sel.W != 0 {
		t.Fatalf("off the windows the overlay keeps %d, %+v", o.pick, o.Sel)
	}
}

func TestTabCyclesTheWindowsUnderThePointer(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	o.SetTargets(twoWindows())
	tt.Move(300, 200) // both windows are here
	tt.Frame()
	if o.pick != 0 {
		t.Fatalf("the pointer took window %d first", o.pick)
	}
	tt.Key(0, ui.KeyTab)
	if o.pick != 1 {
		t.Fatalf("Tab took window %d, want the one behind", o.pick)
	}
	if o.Sel != o.targets[1].Bounds {
		t.Fatalf("Tab left region %+v", o.Sel)
	}
	tt.Key(0, ui.KeyTab)
	if o.pick != 0 {
		t.Fatalf("Tab wrapped to window %d", o.pick)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if o.pick != 1 {
		t.Fatalf("Shift+Tab went to window %d", o.pick)
	}
}

func TestAClickTakesTheWholeWindow(t *testing.T) {
	o, tt, h := newTest(t, grey())
	o.SetTargets(twoWindows())
	tt.Move(300, 200)
	tt.Frame()
	tt.ClickAt(300, 200)
	tt.Frame()

	if o.Phase != Ready {
		t.Fatalf("phase %v after a click on a window", o.Phase)
	}
	if o.Sel != o.targets[0].Bounds {
		t.Fatalf("the click took %+v, want the window's %+v", o.Sel, o.targets[0].Bounds)
	}
	// Enter copies the window whole.
	tt.Key(0, ui.KeyEnter)
	if h.closed != 1 {
		t.Fatalf("the capture closed %d times", h.closed)
	}
	if w, hh := clipboardSize(t, tt); w != 300 || hh != 200 {
		t.Fatalf("the picture is %dx%d pixels, want the window's 300x200", w, hh)
	}
}

func TestADragDrawsItsOwnRegion(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	o.SetTargets(twoWindows())
	tt.Move(300, 200)
	tt.Frame()
	drag(tt, 300, 200, 350, 260)
	if o.Phase != Ready {
		t.Fatalf("phase %v after a drag", o.Phase)
	}
	want := geo.Box{X: 300, Y: 200, W: 50, H: 60}
	if o.Sel != want {
		t.Fatalf("the drag left %+v, want %+v", o.Sel, want)
	}
	if o.pick != -1 {
		t.Fatalf("the drag kept window %d", o.pick)
	}
}

func TestWindowsOffTheScreenAreClipped(t *testing.T) {
	o, _, _ := newTest(t, shotOf(400, 300, 1, color.RGBA{100, 100, 100, 255}))
	o.SetTargets([]capture.Window{
		{ID: 1, Bounds: geo.Box{X: 300, Y: 100, W: 200, H: 100}, App: "Half"},
		{ID: 2, Bounds: geo.Box{X: -350, Y: 10, W: 400, H: 100}, App: "Sliver"},
	})
	if len(o.targets) != 1 {
		t.Fatalf("%d windows kept, want only the one half on this display", len(o.targets))
	}
	want := geo.Box{X: 300, Y: 100, W: 100, H: 100}
	if o.targets[0].Bounds != want {
		t.Fatalf("the kept window is %+v, want %+v", o.targets[0].Bounds, want)
	}
}

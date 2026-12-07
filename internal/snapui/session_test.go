package snapui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo"

	"godraw/internal/capture"
	"godraw/internal/geo"
)

// fakeWindow counts what a session asks of it, in place of a real window.
type fakeWindow struct {
	closed  int
	focused int
}

func (w *fakeWindow) Update(fn func()) { fn() }
func (w *fakeWindow) Focus()           { w.focused++ }
func (w *fakeWindow) Close()           { w.closed++ }

func TestSessionClosesTheOtherDisplaysWhenOneIsUsed(t *testing.T) {
	shots := []capture.Shot{
		shotOf(120, 80, 1, color.RGBA{1, 2, 3, 255}),
		shotOf(120, 80, 1, color.RGBA{4, 5, 6, 255}),
	}
	var opened []*fakeWindow
	s := newSession(shots, func(*Overlay) window {
		w := &fakeWindow{}
		opened = append(opened, w)
		return w
	}, nil)
	if len(opened) != 2 || len(s.Overlays()) != 2 {
		t.Fatalf("%d windows for %d captures", len(opened), len(s.Overlays()))
	}
	// Working on one display closes the others, once.
	s.Solo(s.Overlays()[0])
	if opened[1].closed != 1 {
		t.Fatalf("the other display's window closed %d times", opened[1].closed)
	}
	if opened[0].closed != 0 {
		t.Fatal("the display in use closed")
	}
	// A second start changes nothing more.
	s.Solo(s.Overlays()[1])
	if opened[0].closed != 0 || opened[1].closed != 1 {
		t.Fatalf("a second start closed %d and %d windows", opened[0].closed, opened[1].closed)
	}
	// The finish closes what is left, and closing again closes nothing.
	s.Close()
	if opened[0].closed != 1 {
		t.Fatalf("the capture closed %d times", opened[0].closed)
	}
	s.Close()
	if opened[0].closed != 1 {
		t.Fatal("a second close closed a window twice")
	}
}

// settlingWindow stands in for a window AppKit places: it may refuse a frame
// that runs into the menu bar for the first sets, until the window's level
// arrives.
type settlingWindow struct {
	bounds mygo.Rectangle
	sets   []mygo.Rectangle
	clamps int
}

func (w *settlingWindow) Bounds() mygo.Rectangle { return w.bounds }

func (w *settlingWindow) SetBounds(r mygo.Rectangle) {
	w.sets = append(w.sets, r)
	if w.clamps > 0 {
		w.clamps--
		w.bounds = mygo.Rectangle{X: r.X, Y: r.Y + 30, Width: r.Width, Height: r.Height}
		return
	}
	w.bounds = r
}

func TestWindowFrameIsExactlyItsDisplay(t *testing.T) {
	// The primary display starts at the origin, where a window asked for
	// (0, 0) is centered rather than placed; the others start elsewhere.
	primary := shotOf(1920, 1080, 1, color.RGBA{})
	builtIn := shotOf(1728, 1117, 2, color.RGBA{})
	builtIn.Bounds = geo.Box{X: -874, Y: 1080, W: 1728, H: 1117}
	for _, shot := range []capture.Shot{primary, builtIn} {
		got := windowFrame(shot)
		want := mygo.Rectangle{
			X: int(shot.Bounds.X), Y: int(shot.Bounds.Y),
			Width: int(shot.Bounds.W), Height: int(shot.Bounds.H),
		}
		if got != want {
			t.Fatalf("the window frame for %+v is %+v, want %+v", shot.Bounds, got, want)
		}
	}
}

func TestPlaceWindowOutlivesTheMenuBarsClamp(t *testing.T) {
	w := &settlingWindow{clamps: 1}
	want := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	if !placeWindow(w, want) {
		t.Fatal("a window the system clamped once was not placed")
	}
	if w.Bounds() != want {
		t.Fatalf("the window sits at %+v, want %+v", w.Bounds(), want)
	}
	if len(w.sets) != 2 {
		t.Fatalf("the frame was set %d times, want a second try", len(w.sets))
	}
}

func TestPlaceWindowSaysWhenTheSystemRefuses(t *testing.T) {
	w := &settlingWindow{clamps: 99}
	want := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	if placeWindow(w, want) {
		t.Fatal("a window the system keeps clamping reported as placed")
	}
}

func TestFrameOfIsTheWindowOnItsDisplay(t *testing.T) {
	// A display up and to the left, and the window AppKit allowed on it.
	shot := shotOf(1728, 1117, 2, color.RGBA{})
	shot.Bounds = geo.Box{X: -874, Y: 1080, W: 1728, H: 1117}
	got := frameOf(shot, mygo.Rectangle{X: -874, Y: 1113, Width: 1728, Height: 1117})
	want := geo.Box{X: 0, Y: 33, W: 1728, H: 1117}
	if got != want {
		t.Fatalf("the window sits at %+v on the shot, want %+v", got, want)
	}
}

func TestSessionTellsOnCloseOnce(t *testing.T) {
	shots := []capture.Shot{
		shotOf(120, 80, 1, color.RGBA{1, 2, 3, 255}),
		shotOf(120, 80, 1, color.RGBA{4, 5, 6, 255}),
	}
	s := newSession(shots, func(*Overlay) window { return &fakeWindow{} }, nil)
	closed := 0
	s.OnClose(func() { closed++ })
	if closed != 0 {
		t.Fatal("a new capture reported itself closed")
	}
	// One display left still shows a capture: it is not closed yet.
	s.Solo(s.Overlays()[0])
	if closed != 0 {
		t.Fatal("closing one display reported the whole capture closed")
	}
	s.Close()
	s.Close()
	if closed != 1 {
		t.Fatalf("OnClose ran %d times", closed)
	}
	// Registering after the close still tells the caller, once.
	s.OnClose(func() { closed++ })
	if closed != 2 {
		t.Fatalf("a late OnClose left the count at %d", closed)
	}
}

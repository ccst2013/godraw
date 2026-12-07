package snapui

import (
	"math"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"godraw/internal/capture"
	"godraw/internal/geo"
)

// window is what a session asks of the window that shows an overlay.
type window interface {
	Update(fn func())
	Focus()
	Close()
}

// Session shows a capture over every display, and closes them together.
type Session struct {
	open    func(o *Overlay) window
	ovs     []*Overlay
	wins    []window
	alone   *Overlay
	closeMu sync.Mutex
	closed  bool
	onClose func()
}

// OnClose calls fn once, as the capture closes. A capture already closed calls
// it at once.
func (s *Session) OnClose(fn func()) {
	s.closeMu.Lock()
	closed := s.closed
	if !closed {
		s.onClose = fn
	}
	s.closeMu.Unlock()
	if closed {
		fn()
	}
}

// Open shows a capture over each of the shots, in a window of its own. It
// builds AppKit windows: call it on the window thread, never on a worker.
func Open(shots []capture.Shot) *Session {
	// One ask of the window server serves every display. Without it a
	// capture still draws its region by hand.
	windows, err := capture.Windows()
	if err != nil {
		windows = nil
	}
	return newSession(shots, openWindow, windows)
}

// newSession shows the shots, each in the window open makes of its capture,
// with the windows the pointer can take as its region.
func newSession(shots []capture.Shot, open func(o *Overlay) window, windows []capture.Window) *Session {
	s := &Session{open: open}
	for _, shot := range shots {
		o := New(shot, s)
		o.SetTargets(windows)
		s.ovs = append(s.ovs, o)
		s.wins = append(s.wins, s.open(o))
	}
	return s
}

// Overlays returns the captures the session shows, for tests.
func (s *Session) Overlays() []*Overlay { return s.ovs }

// Solo closes every capture but o's, the user having started on one display.
func (s *Session) Solo(o *Overlay) {
	if s.alone != nil {
		return
	}
	s.alone = o
	for i, ov := range s.ovs {
		if ov == o {
			continue
		}
		s.drop(i)
	}
}

// Close closes every capture, and tells OnClose once.
func (s *Session) Close() {
	for i := range s.wins {
		s.drop(i)
	}
	s.closeMu.Lock()
	first, fn := !s.closed, s.onClose
	s.closed, s.onClose = true, nil
	s.closeMu.Unlock()
	if first && fn != nil {
		fn()
	}
}

// drop closes the window of one capture, once, after the frame it was asked
// in: a capture closes from its own pointer or key handler, and a window
// doesn't go while it is drawing.
func (s *Session) drop(i int) {
	w := s.wins[i]
	if w == nil {
		return
	}
	s.wins[i] = nil
	w.Update(w.Close)
}

// openWindow shows an overlay in a window that covers its display, over
// every other window and the menu bar.
func openWindow(o *Overlay) window {
	win := mygo.NewWindow(windowOptions(o))
	raiseAboveMenuBar(win)
	placeWindow(win, windowFrame(o.Shot))
	// AppKit answers with the frame it allows, which may be the display's
	// visible frame rather than the whole of it: the overlay draws the shot
	// by that much.
	o.SetFrame(frameOf(o.Shot, win.Bounds()))
	win.Show()
	// A window can take its final frame as it shows, out of the Dock's strip
	// say: the frame is read again, once it is on screen.
	o.SetFrame(frameOf(o.Shot, win.Bounds()))
	win.Focus()
	return win
}

// windowOptions returns the window an overlay shows in.
//
// It asks for no position. mygo centers a window asked for at (0, 0), which
// is exactly where the primary display is, so its overlay would land half a
// screen away; the frame goes on in placeWindow, once the window is above the
// menu bar.
func windowOptions(o *Overlay) mygo.WindowOptions {
	w, h := o.Shot.DIP()
	return mygo.WindowOptions{
		Title:  "Screenshot",
		Width:  int(math.Round(w)),
		Height: int(math.Round(h)),

		Frameless:     true,
		Transparent:   true,
		Panel:         true,
		AlwaysOnTop:   true,
		DisableShadow: true,
		SkipTaskbar:   true,

		DisableResize:     true,
		DisableMove:       true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableClose:      true,
		DisableFullScreen: true,

		Hidden:  true,
		Content: ui.View(o.View),
	}
}

// frameOf returns where a window sits on a shot, in the shot's DIPs.
func frameOf(s capture.Shot, r mygo.Rectangle) geo.Box {
	return geo.Box{
		X: float64(r.X) - s.Bounds.X,
		Y: float64(r.Y) - s.Bounds.Y,
		W: float64(r.Width),
		H: float64(r.Height),
	}
}

// windowFrame returns where a shot's window goes: over its display exactly,
// the menu bar's strip included.
func windowFrame(s capture.Shot) mygo.Rectangle {
	w, h := s.DIP()
	return mygo.Rectangle{
		X:      int(math.Round(s.Bounds.X)),
		Y:      int(math.Round(s.Bounds.Y)),
		Width:  int(math.Round(w)),
		Height: int(math.Round(h)),
	}
}

// frameSetter is what placing a window takes: a window of any kind.
type frameSetter interface {
	SetBounds(mygo.Rectangle)
	Bounds() mygo.Rectangle
}

// placeWindow puts a window exactly where it belongs, and tells whether the
// system allowed it.
//
// AppKit keeps a window that is not above the menu bar's level out of the menu
// bar's strip, so the frame is set after the window has its level; setting it
// twice covers a level that was still on its way. A window the system still
// refuses leaves the overlay's picture off its screen, which the caller should
// hear about.
func placeWindow(w frameSetter, want mygo.Rectangle) bool {
	w.SetBounds(want)
	if w.Bounds() == want {
		return true
	}
	w.SetBounds(want)
	return w.Bounds() == want
}

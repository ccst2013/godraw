// Package snapui is the screenshot tool's window: a display's frozen screen,
// the region chosen of it, the magnifier that follows the pointer, the tools
// that draw over the region, and the picture that reaches the clipboard.
//
// One window covers each display. An Overlay holds one display's state and
// builds its view; a Session wires the overlays to their windows, and closes
// them together.
package snapui

import (
	"fmt"
	"image"
	"math"

	"github.com/egoist/mygo/ui"

	"godraw/internal/capture"
	"godraw/internal/geo"
	"godraw/internal/snap"
)

// The overlay's own sizes, in DIPs.
const (
	magSide  = 120.0 // the magnifier's side
	magZoom  = 8.0   // what it magnifies
	magGap   = 18.0  // between the pointer and the magnifier
	handleR  = 8.0   // how near a handle takes the pointer
	edgeBand = 5.0   // how near the region's edge resizes it
	handleS  = 7.0   // a handle's side
	dimAlpha = 0.45  // how dark what is not chosen goes
	hudWidth = 448.0 // the tools' panel
)

// Phase is what a capture is doing.
type Phase int

const (
	// Aiming is before a region is chosen.
	Aiming Phase = iota
	// Ready is with a region, and the tools at work on it.
	Ready
)

// Host is what an overlay asks of what shows it.
type Host interface {
	// Solo asks for every other display's capture to close, the user
	// having started on this one.
	Solo(o *Overlay)
	// Close closes every capture: this one's picture taken, or dropped.
	Close()
}

// Overlay is one display's capture: its frozen screen, the region chosen of
// it, and the shapes drawn over the region.
type Overlay struct {
	// Shot is the screen the overlay shows.
	Shot capture.Shot
	// Host is what it asks to close the capture.
	Host Host
	// Layer is the shapes over the shot, and their history.
	Layer *snap.Layer
	// Phase tells whether a region is chosen yet.
	Phase Phase
	// Sel is the region, in the window's DIPs, which are the shot's.
	Sel geo.Box
	// Toast tells the user what went wrong, empty for nothing.
	Toast string

	base *ui.Bitmap
	bits *snap.Bitmaps

	mag    *ui.Bitmap
	magImg *image.RGBA
	magAt  geo.Vec

	svc    ui.Services
	hasSvc bool
	canvas ui.Handle
	wants  bool // the canvas asks for the keyboard again

	pt     geo.Vec
	drag   dragKind
	handle int
	start  geo.Vec
	sel0   geo.Box
	fresh  bool // the region being drawn is another one's

	// off is where the window sits on the shot, in its DIPs, and shown is
	// the part of the shot it shows. AppKit keeps a window out of the menu
	// bar and the Dock, so the window is a display's visible frame, and the
	// picture is drawn that much up and to the left.
	off   geo.Vec
	shown geo.Box

	// The windows on this display, the frontmost first: what the pointer
	// takes as it moves, and which of them it is on.
	targets     []capture.Window
	pick        int // the window the pointer is on, -1 for none
	pressedPick int // the window the pointer went down on, -1 for none

	editing bool
	text    string
	textAt  geo.Vec
	editKey int
}

// New returns the capture of a display, shown by host.
func New(shot capture.Shot, host Host) *Overlay {
	return &Overlay{
		Shot:        shot,
		Host:        host,
		Layer:       snap.NewLayer(shot.Image, shot.Scale),
		Phase:       Aiming,
		bits:        snap.NewBitmaps(),
		magAt:       geo.V(-1e9, -1e9),
		pick:        -1,
		pressedPick: -1,
	}
}

// Window returns the region's size in the shot's pixels: what a copy takes.
func (o *Overlay) Window() (w, h int) {
	k := o.Layer.PixelScale()
	return int(math.Round(o.Sel.W * k)), int(math.Round(o.Sel.H * k))
}

// View builds the overlay's window.
func (o *Overlay) View(c *ui.Context) {
	o.svc = c.Services()
	o.hasSvc = true
	o.ensure()
	o.syncMagnifier()
	if o.wants {
		o.canvas.Focus(c)
		o.wants = false
	}
	o.shortcuts(c)
	cv := ui.Box(c.Key("canvas")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Focusable().FocusRing(false).Bind(&o.canvas).Cursor(o.cursor()).
		Label("Screenshot")
	cv.Draw(func(p *ui.Painter, r ui.Rect) { o.paint(p, r) })
	cv.HandleInput(func(ev ui.InputEvent) bool { return o.input(c, ev) })
	o.textInput(c)
	o.hud(c)
}

// ensure makes the pictures the overlay draws from, once.
func (o *Overlay) ensure() {
	if o.base == nil && o.Shot.Image != nil {
		o.base = ui.NewBitmap(o.Shot.Image)
	}
	if o.mag == nil {
		span := int(math.Round(magSide / magZoom * o.Layer.PixelScale()))
		if span < 1 {
			span = 1
		}
		o.magImg = image.NewRGBA(image.Rect(0, 0, span, span))
		o.mag = ui.NewBitmap(o.magImg).Pixelated()
	}
}

// paint draws the window: the shot, the dimming of what is not chosen, the
// region's shapes, and the magnifier over it all.
//
// Everything is in the shot's DIPs, moved by where the window sits on it: a
// window the size of a display is placed in the display's visible frame, and
// the picture has to lie under the pointer where the screen has it.
func (o *Overlay) paint(p *ui.Painter, r ui.Rect) {
	win := ui.Rect{X: float32(o.off.X), Y: float32(o.off.Y), W: r.W, H: r.H}
	p.Transform(ui.Translation(float32(-o.off.X), float32(-o.off.Y)), 0, 0, func() {
		o.paintShot(p, win)
	})
}

// paintShot draws the shot's own DIPs, the window covering win of them.
func (o *Overlay) paintShot(p *ui.Painter, win ui.Rect) {
	if o.base != nil {
		w, h := o.Shot.DIP()
		p.ImageRegion(o.base, ui.Rect{}, ui.Rect{W: float32(w), H: float32(h)}, ui.ImageOptions{})
	}
	shade := ui.RGBA(0, 0, 0, dimAlpha)
	if o.Sel.W < 1 || o.Sel.H < 1 {
		p.Fill(win, shade, 0)
		o.paintMagnifier(p, win)
		return
	}
	o.paintShade(p, win, shade)
	sel := ui.Rect{X: float32(o.Sel.X), Y: float32(o.Sel.Y), W: float32(o.Sel.W), H: float32(o.Sel.H)}
	p.Clip(sel, 0, func() {
		o.Layer.Paint(snap.View{P: p, M: geo.Identity, Unit: 1, Bits: o.bits})
	})
	o.paintRegion(p, sel, o.Phase == Ready)
	if o.Phase != Ready {
		o.paintTarget(p, sel)
	}
	o.paintMagnifier(p, win)
}

// paintShade darkens what is not in the region: four rectangles around it.
func (o *Overlay) paintShade(p *ui.Painter, r ui.Rect, shade ui.Color) {
	x0, y0 := float32(o.Sel.X), float32(o.Sel.Y)
	x1, y1 := float32(o.Sel.MaxX()), float32(o.Sel.MaxY())
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: y0 - r.Y}, shade, 0)
	p.Fill(ui.Rect{X: r.X, Y: y1, W: r.W, H: r.Y + r.H - y1}, shade, 0)
	p.Fill(ui.Rect{X: r.X, Y: y0, W: x0 - r.X, H: y1 - y0}, shade, 0)
	p.Fill(ui.Rect{X: x1, Y: y0, W: r.X + r.W - x1, H: y1 - y0}, shade, 0)
}

// paintRegion draws the region's edge, its size, and its handles while it can
// be pulled.
func (o *Overlay) paintRegion(p *ui.Painter, sel ui.Rect, handles bool) {
	p.Stroke(sel, ui.RGBA(255, 255, 255, 1), 0, 1)
	p.Stroke(ui.Rect{X: sel.X - 1, Y: sel.Y - 1, W: sel.W + 2, H: sel.H + 2}, ui.RGBA(0, 0, 0, 0.35), 0, 1)
	if handles {
		for _, h := range handlePoints(o.Sel) {
			box := ui.Rect{X: float32(h.X) - float32(handleS/2), Y: float32(h.Y) - float32(handleS/2), W: float32(handleS), H: float32(handleS)}
			p.Fill(box, ui.RGBA(255, 255, 255, 1), 1.5)
			p.Stroke(box, ui.RGBA(0, 0, 0, 0.45), 1.5, 1)
		}
	}
	// The size, in pixels, above the region or inside it at the top.
	w, h := o.Window()
	label := fmt.Sprintf("%d × %d", w, h)
	tw, th := p.MeasureText(0, ui.Span{Text: label, Size: 12, Weight: 600})
	pad := float32(5)
	bx, by := sel.X, sel.Y-th-pad*2-4
	if by < 2 {
		bx, by = sel.X+pad, sel.Y+pad
	}
	chip := ui.Rect{X: bx, Y: by, W: tw + pad*2, H: th + pad*1.2}
	p.Fill(chip, ui.RGBA(0, 0, 0, 0.62), 4)
	p.Text(chip.X+pad, chip.Y+pad*0.6, label, 12, ui.RGBA(255, 255, 255, 1))
}

// SetTargets tells the overlay which windows are on its display, in the
// screen's DIPs, the frontmost first: what the pointer takes as it moves.
func (o *Overlay) SetTargets(windows []capture.Window) {
	o.targets = nil
	o.pick = -1
	w, h := o.Shot.DIP()
	for _, win := range windows {
		b := win.Bounds
		x0 := math.Max(0, b.X-o.Shot.Bounds.X)
		y0 := math.Max(0, b.Y-o.Shot.Bounds.Y)
		x1 := math.Min(w, b.MaxX()-o.Shot.Bounds.X)
		y1 := math.Min(h, b.MaxY()-o.Shot.Bounds.Y)
		if x1-x0 < 2 || y1-y0 < 2 {
			continue
		}
		// A window mostly on another display leaves a sliver here, too
		// small to aim at.
		if (x1-x0)*(y1-y0) < 0.35*b.W*b.H {
			continue
		}
		o.targets = append(o.targets, capture.Window{
			ID:     win.ID,
			App:    win.App,
			Bounds: geo.Box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0},
		})
	}
}

// SetFrame tells the overlay where its window sits on the shot, in the shot's
// DIPs: the display's visible frame, as AppKit keeps windows out of the menu
// bar and the Dock.
func (o *Overlay) SetFrame(f geo.Box) {
	o.off = geo.V(f.X, f.Y)
	o.shown = f
}

// windowSize returns the overlay window's size, in DIPs.
func (o *Overlay) windowSize() (w, h float64) {
	if o.shown.W > 0 && o.shown.H > 0 {
		return o.shown.W, o.shown.H
	}
	return o.Shot.DIP()
}

// paintTarget outlines the window the pointer is on, and says whose it is.
func (o *Overlay) paintTarget(p *ui.Painter, sel ui.Rect) {
	if o.pick < 0 || o.pick >= len(o.targets) {
		return
	}
	t := p.Theme()
	p.Stroke(sel, t.Accent, 0, 2)
	name := o.targets[o.pick].App
	if name == "" {
		name = "窗口"
	}
	tw, th := p.MeasureText(0, ui.Span{Text: name, Size: 12, Weight: 600})
	pad := float32(6)
	chip := ui.Rect{X: sel.X + pad, Y: sel.Y + pad, W: tw + pad*2, H: th + pad}
	if chip.W > sel.W-2*pad {
		chip.W = sel.W - 2*pad
	}
	p.Fill(chip, t.Accent, 4)
	p.Text(chip.X+pad, chip.Y+pad*0.5, name, 12, t.AccentText)
}

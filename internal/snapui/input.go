package snapui

import (
	"math"

	"github.com/egoist/mygo/ui"

	"godraw/internal/geo"
	"godraw/internal/snap"
)

// dragKind is what the pointer is doing between its press and its release.
type dragKind int

const (
	dragNone dragKind = iota
	// dragSelect takes the region.
	dragSelect
	// dragMove moves the region.
	dragMove
	// dragResize pulls one of the region's handles.
	dragResize
	// dragDraw draws a shape.
	dragDraw
)

// input takes the canvas's pointer.
func (o *Overlay) input(c *ui.Context, ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		o.canvas.Focus(c)
		o.press(ev)
		return true
	case ui.InputPointerMove:
		o.pt = o.point(ev)
		o.dragged()
		o.hover(o.pt)
		return true
	case ui.InputPointerUp:
		o.release()
		return true
	}
	return false
}

// press starts what the pointer does from where it went down.
func (o *Overlay) press(ev ui.InputEvent) {
	p := o.point(ev)
	o.pt = p
	if o.editing {
		o.commitText()
		return
	}
	if o.Phase == Ready && ev.Clicks >= 2 && o.Sel.Contains(p) {
		o.finish()
		return
	}
	o.start, o.sel0 = p, o.Sel
	o.pressedPick = -1
	if o.Phase != Ready {
		if o.Host != nil {
			o.Host.Solo(o)
		}
		o.drag = dragSelect
		// The window under the pointer is taken whole when the click ends
		// there, and a drag of its own draws a region instead.
		o.pressedPick = o.pick
		return
	}
	if h, ok := o.handleAt(p); ok {
		o.drag, o.handle = dragResize, h
		return
	}
	if o.Sel.Contains(p) {
		switch o.Layer.Style.Tool {
		case snap.ToolNone:
			o.drag = dragMove
		case snap.ToolText:
			o.beginText(p)
		default:
			o.drag = dragDraw
			o.Layer.Begin(p)
		}
		return
	}
	// Outside the region: another one starts here, with shapes of its own.
	o.drag = dragSelect
	o.Phase = Aiming
	o.Sel = geo.Box{X: p.X, Y: p.Y}
	o.fresh = true
}

// dragged moves what the pointer holds to where it is.
func (o *Overlay) dragged() {
	p := o.pt
	switch o.drag {
	case dragSelect:
		if o.pressedPick >= 0 {
			if o.start.Dist(p) < 3 {
				return
			}
			o.pressedPick = -1
			o.take(-1)
		}
		o.Sel = geo.BoxFrom(o.start, o.clampPoint(p))
	case dragMove:
		d := p.Sub(o.start)
		o.Sel = o.slide(geo.Box{X: o.sel0.X + d.X, Y: o.sel0.Y + d.Y, W: o.sel0.W, H: o.sel0.H})
	case dragResize:
		o.Sel = o.slide(resized(o.sel0, o.handle, p))
	case dragDraw:
		o.Layer.Extend(p)
	}
}

// release ends what the pointer did.
func (o *Overlay) release() {
	switch o.drag {
	case dragSelect:
		if pick := o.pressedPick; pick >= 0 {
			o.pressedPick = -1
			o.take(pick)
			o.Phase = Ready
			break
		}
		o.settle()
	case dragMove:
		if o.Sel.W < 3 || o.Sel.H < 3 {
			o.Sel = o.sel0
		}
	case dragResize:
		if o.Sel.W < 3 || o.Sel.H < 3 {
			o.Sel = o.sel0
			o.settle()
		}
	case dragDraw:
		o.Layer.Commit()
		o.bits.Build(o.Layer)
	}
	o.drag = dragNone
}

// settle keeps a region the drag made, or goes back to aiming for a click.
// A region drawn over another one's starts its shapes afresh.
func (o *Overlay) settle() {
	if o.Sel.W < 3 || o.Sel.H < 3 {
		o.Sel = geo.Box{}
		o.Phase = Aiming
		o.fresh = false
		return
	}
	if o.fresh {
		o.fresh = false
		o.Layer.Clear()
		o.bits.Clear()
	}
	o.Phase = Ready
}

// point returns where a pointer event is on the shot, in its DIPs.
func (o *Overlay) point(ev ui.InputEvent) geo.Vec {
	return geo.V(float64(ev.X)+o.off.X, float64(ev.Y)+o.off.Y)
}

// visible returns the part of the shot the window shows: the whole of it, for
// a window the size of its display.
func (o *Overlay) visible() geo.Box {
	if o.shown.W > 0 && o.shown.H > 0 {
		return o.shown
	}
	w, h := o.Shot.DIP()
	return geo.Box{W: w, H: h}
}

// clampPoint keeps a point of the screen on what the window shows.
func (o *Overlay) clampPoint(p geo.Vec) geo.Vec {
	b := o.visible()
	return geo.V(math.Max(b.X, math.Min(b.MaxX(), p.X)), math.Max(b.Y, math.Min(b.MaxY(), p.Y)))
}

// slide keeps a box of its size inside what the window shows.
func (o *Overlay) slide(b geo.Box) geo.Box {
	a := o.visible()
	b.W = math.Min(b.W, a.W)
	b.H = math.Min(b.H, a.H)
	b.X = math.Max(a.X, math.Min(a.MaxX()-b.W, b.X))
	b.Y = math.Max(a.Y, math.Min(a.MaxY()-b.H, b.Y))
	return b
}

// nudge moves the region by d.
func (o *Overlay) nudge(d geo.Vec) {
	if o.Phase != Ready || o.drag != dragNone {
		return
	}
	o.Sel = o.slide(geo.Box{X: o.Sel.X + d.X, Y: o.Sel.Y + d.Y, W: o.Sel.W, H: o.Sel.H})
}

// handlePoints returns a region's eight handles: the corners clockwise from
// the top left, then the edges.
func handlePoints(b geo.Box) [8]geo.Vec {
	return [8]geo.Vec{
		{X: b.X, Y: b.Y}, {X: b.MaxX(), Y: b.Y}, {X: b.MaxX(), Y: b.MaxY()}, {X: b.X, Y: b.MaxY()},
		{X: b.X + b.W/2, Y: b.Y}, {X: b.MaxX(), Y: b.Y + b.H/2}, {X: b.X + b.W/2, Y: b.MaxY()}, {X: b.X, Y: b.Y + b.H/2},
	}
}

// handleAt returns the handle a point takes, and whether it takes one.
func (o *Overlay) handleAt(p geo.Vec) (int, bool) {
	if o.Phase != Ready {
		return 0, false
	}
	for i, h := range handlePoints(o.Sel) {
		if math.Abs(p.X-h.X) <= handleR && math.Abs(p.Y-h.Y) <= handleR {
			return i, true
		}
	}
	return 0, false
}

// resized returns a region with one handle pulled to p.
func resized(b geo.Box, handle int, p geo.Vec) geo.Box {
	x0, y0, x1, y1 := b.X, b.Y, b.MaxX(), b.MaxY()
	switch handle {
	case 0:
		x0, y0 = p.X, p.Y
	case 1:
		x1, y0 = p.X, p.Y
	case 2:
		x1, y1 = p.X, p.Y
	case 3:
		x0, y1 = p.X, p.Y
	case 4:
		y0 = p.Y
	case 5:
		x1 = p.X
	case 6:
		y1 = p.Y
	case 7:
		x0 = p.X
	}
	return geo.BoxFrom(geo.V(x0, y0), geo.V(x1, y1))
}

// cursor returns the pointer a point of the region takes.
func (o *Overlay) cursor() ui.Cursor {
	if o.Phase != Ready {
		return ui.CursorCrosshair
	}
	if h, ok := o.handleAt(o.pt); ok {
		switch h {
		case 0, 2:
			return ui.CursorResizeNWSE
		case 1, 3:
			return ui.CursorResizeNESW
		case 4, 6:
			return ui.CursorResizeNS
		default:
			return ui.CursorResizeEW
		}
	}
	if o.Sel.Contains(o.pt) && o.Layer.Style.Tool == snap.ToolNone {
		return ui.CursorMove
	}
	return ui.CursorCrosshair
}

// shortcuts takes the keyboard. The tools stand down while text takes keys.
func (o *Overlay) shortcuts(c *ui.Context) {
	if o.editing {
		c.OnWindowShortcut(0, ui.KeyEscape, o.cancelText)
		return
	}
	cmd, shift := ui.Cmd, ui.Shift
	c.OnWindowShortcut(0, ui.KeyEscape, o.escape)
	c.OnWindowShortcut(0, ui.KeyEnter, o.finish)
	c.OnWindowShortcut(cmd, ui.KeyC, o.finish)
	c.OnWindowShortcut(0, ui.KeyTab, func() { o.cycle(1) })
	c.OnWindowShortcut(shift, ui.KeyTab, func() { o.cycle(-1) })
	c.OnWindowShortcut(cmd, ui.KeyZ, o.undo)
	c.OnWindowShortcut(cmd|shift, ui.KeyZ, o.redo)
	c.OnWindowShortcut(cmd, ui.KeyY, o.redo)
	for _, t := range []struct {
		key  ui.Key
		tool snap.Tool
	}{
		{ui.KeyR, snap.ToolRect}, {ui.KeyO, snap.ToolEllipse}, {ui.KeyA, snap.ToolArrow},
		{ui.KeyP, snap.ToolPen}, {ui.KeyT, snap.ToolText}, {ui.KeyM, snap.ToolMosaic},
		{ui.KeyV, snap.ToolNone},
	} {
		tool := t.tool
		c.OnWindowShortcut(0, t.key, func() { o.pickTool(tool) })
	}
	numbers := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4}
	for i, key := range numbers {
		if i >= len(snap.Widths) {
			break
		}
		width := snap.Widths[i]
		c.OnWindowShortcut(0, key, func() { o.Layer.Style.Width = width })
	}
	for _, n := range []struct {
		key ui.Key
		d   geo.Vec
	}{
		{ui.KeyLeft, geo.V(-1, 0)}, {ui.KeyRight, geo.V(1, 0)},
		{ui.KeyUp, geo.V(0, -1)}, {ui.KeyDown, geo.V(0, 1)},
	} {
		d := n.d
		c.OnWindowShortcut(0, n.key, func() { o.nudge(d) })
		c.OnWindowShortcut(shift, n.key, func() { o.nudge(d.Mul(10)) })
	}
}

// pickTool chooses what a drag draws.
func (o *Overlay) pickTool(t snap.Tool) {
	o.Layer.Style.Tool = t
}

// undo takes the last shape away.
func (o *Overlay) undo() {
	if o.Layer.Undo() {
		o.bits.Clear()
		o.bits.Build(o.Layer)
	}
}

// redo puts the last undone shape back.
func (o *Overlay) redo() {
	if o.Layer.Redo() {
		o.bits.Build(o.Layer)
	}
}

// escape backs out one step: the shape being drawn, the region and its
// shapes, then the capture itself.
func (o *Overlay) escape() {
	if o.Layer.Live() != nil {
		o.Layer.Cancel()
		return
	}
	if o.Phase == Ready {
		o.Phase = Aiming
		o.Sel = geo.Box{}
		o.Layer.Clear()
		o.bits.Clear()
		return
	}
	o.close()
}

// close drops the capture, no picture taken.
func (o *Overlay) close() {
	if o.Host != nil {
		o.Host.Close()
	}
}

// hover takes the window under the pointer while the region is being chosen.
func (o *Overlay) hover(p geo.Vec) {
	if o.Phase == Ready || o.drag != dragNone {
		return
	}
	o.take(o.pickAt(p))
}

// pickAt returns the frontmost window a point is on, -1 for none.
func (o *Overlay) pickAt(p geo.Vec) int {
	for i := range o.targets {
		if o.targets[i].Bounds.Contains(p) {
			return i
		}
	}
	return -1
}

// take makes a window the region, or leaves the pointer free for -1.
func (o *Overlay) take(i int) {
	if i < 0 || i >= len(o.targets) {
		i = -1
	}
	o.pick = i
	if i < 0 {
		o.Sel = geo.Box{}
		return
	}
	o.Sel = o.targets[i].Bounds
}

// cycle takes the next window under the pointer, step windows on: the Tab key
// tells the windows that overlap there apart.
func (o *Overlay) cycle(step int) {
	if o.Phase == Ready || len(o.targets) == 0 {
		return
	}
	var here []int
	for i := range o.targets {
		if o.targets[i].Bounds.Contains(o.pt) {
			here = append(here, i)
		}
	}
	if len(here) == 0 {
		return
	}
	at := -1
	for k, i := range here {
		if i == o.pick {
			at = k
			break
		}
	}
	next := 0
	if at >= 0 {
		next = (at + step + len(here)) % len(here)
	}
	o.take(here[next])
}

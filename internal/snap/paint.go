package snap

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/geo"
)

// Bitmaps are the pictures a layer's mosaics draw, made once for its scale
// and kept by the shape's ID. Build them before painting: a frame's drawing
// only draws.
type Bitmaps struct{ byID map[int64]*ui.Bitmap }

// NewBitmaps returns an empty set of mosaic pictures.
func NewBitmaps() *Bitmaps { return &Bitmaps{byID: map[int64]*ui.Bitmap{}} }

// Build makes the picture of every mosaic of the layer that has none.
func (b *Bitmaps) Build(l *Layer) {
	if b.byID == nil {
		b.byID = map[int64]*ui.Bitmap{}
	}
	for i := range l.Ats {
		a := &l.Ats[i]
		if a.Tool != ToolMosaic {
			continue
		}
		if _, ok := b.byID[a.ID]; ok {
			continue
		}
		if img := MosaicImage(l.Shot, a, l.PixelScale()); img != nil {
			b.byID[a.ID] = ui.NewBitmap(img)
		}
	}
}

// At returns the picture of a mosaic, nil when it covers nothing.
func (b *Bitmaps) At(a *Annotation) *ui.Bitmap {
	if b == nil {
		return nil
	}
	return b.byID[a.ID]
}

// Clear drops every picture, for a layer whose shapes changed.
func (b *Bitmaps) Clear() { b.byID = map[int64]*ui.Bitmap{} }

// View is how a layer draws: the painter, the transform from the layer's DIPs
// to it, the painter units a DIP takes, and the pictures of its mosaics.
type View struct {
	P    *ui.Painter
	M    geo.Mat
	Unit float64
	Bits *Bitmaps
}

// Paint draws the layer's shapes, then the one being drawn.
func (l *Layer) Paint(v View) {
	if v.Unit <= 0 {
		v.Unit = 1
	}
	for i := range l.Ats {
		l.paint(v, &l.Ats[i])
	}
	if l.live != nil {
		l.paintLive(v)
	}
}

// paint draws one committed shape.
func (l *Layer) paint(v View, a *Annotation) {
	p := v.P
	col := ui.RGBA(a.Color.R, a.Color.G, a.Color.B, float32(a.Color.A))
	switch a.Tool {
	case ToolRect, ToolEllipse:
		g := rectPath(a.Box)
		if a.Tool == ToolEllipse {
			g = ellipsePath(a.Box)
		}
		if a.Box.W > 0 && a.Box.H > 0 {
			p.StrokePath(v.path(g), float32(a.Width*v.Unit), col)
		}
	case ToolPen:
		p.StrokePath(v.path(penPath(a.Pts)), float32(a.Width*v.Unit), col)
	case ToolArrow:
		parts := arrowOf(*a)
		if parts.Shaft == nil {
			return
		}
		if parts.FillShaft {
			p.FillPath(v.path(parts.Shaft), col)
		} else {
			p.StrokePath(v.path(parts.Shaft), float32(parts.Width*v.Unit), col)
		}
		if parts.Head == nil {
			return
		}
		if parts.FillHead {
			p.FillPath(v.path(parts.Head), col)
		} else {
			p.StrokePath(v.path(parts.Head), float32(parts.Width*v.Unit), col)
		}
	case ToolText:
		l.paintText(v, a)
	case ToolMosaic:
		bm := v.Bits.At(a)
		sw, sh := l.shotSize()
		px := MosaicPixels(a, l.PixelScale(), sw, sh)
		if bm == nil || px.Empty() {
			return
		}
		k := l.PixelScale()
		box := geo.Box{
			X: float64(px.Min.X) / k, Y: float64(px.Min.Y) / k,
			W: float64(px.Dx()) / k, H: float64(px.Dy()) / k,
		}
		p.ImageRegion(bm, ui.Rect{}, v.rectOf(box), ui.ImageOptions{})
	}
}

// paintText draws a text, over a chip when it asks for one.
func (l *Layer) paintText(v View, a *Annotation) {
	if a.Text == "" {
		return
	}
	size := float32(a.Font * v.Unit)
	lineH := float32(a.Font * 1.32 * v.Unit)
	lines := strings.Split(a.Text, "\n")
	var width float32
	for _, ln := range lines {
		w, _ := v.P.MeasureText(0, ui.Span{Text: ln, Size: size})
		if w > width {
			width = w
		}
	}
	at := v.M.Apply(geo.V(a.Box.X, a.Box.Y))
	x, y := float32(at.X), float32(at.Y)
	height := float32(len(lines)) * lineH
	col := ui.RGBA(a.Color.R, a.Color.G, a.Color.B, float32(a.Color.A))
	if a.Fill {
		pad := size * 0.32
		v.P.Fill(ui.Rect{X: x - pad, Y: y - pad*0.6, W: width + pad*2, H: height + pad*1.1}, col, float32(a.Font*0.22*v.Unit))
		col = ui.RGBA(255, 255, 255, 1)
	} else {
		// A shadow keeps text legible over light and dark alike.
		shadow := ui.RGBA(0, 0, 0, 0.38)
		for i, ln := range lines {
			v.P.Text(x+size*0.045, y+float32(i)*lineH+size*0.055, ln, size, shadow)
		}
	}
	for i, ln := range lines {
		v.P.Text(x, y+float32(i)*lineH, ln, size, col)
	}
}

// paintLive draws the shape being drawn: a mosaic only as a wash of what is
// to come, since its cells are made when the shape is done.
func (l *Layer) paintLive(v View) {
	a := l.live
	if a.Tool != ToolMosaic {
		l.paint(v, a)
		return
	}
	wash := ui.RGBA(18, 20, 24, 0.42)
	if a.Mosaic == MosaicBrush {
		if len(a.Pts) == 1 {
			at := v.M.Apply(a.Pts[0])
			v.P.FillPath((&ui.Path{}).Circle(float32(at.X), float32(at.Y), float32(a.Width*v.Unit/2)), wash)
			return
		}
		v.P.StrokePath(v.path((&geo.Path{}).Poly(a.Pts, false)), float32(a.Width*v.Unit), wash)
		return
	}
	r := v.rectOf(a.Box)
	v.P.Fill(r, wash, 0)
	if a.Pattern {
		// The cells the pattern will keep once it is made.
		line := ui.RGBA(255, 255, 255, 0.45)
		step := float32(Block * v.Unit)
		for x := r.X + step; x < r.X+r.W; x += step {
			v.P.Line(x, r.Y, x, r.Y+r.H, 1, line)
		}
		for y := r.Y + step; y < r.Y+r.H; y += step {
			v.P.Line(r.X, y, r.X+r.W, y, 1, line)
		}
	}
}

// rectOf returns the painter's rectangle for a box of the layer's DIPs.
func (v View) rectOf(b geo.Box) ui.Rect {
	at := v.M.Apply(geo.V(b.X, b.Y))
	return ui.Rect{X: float32(at.X), Y: float32(at.Y), W: float32(b.W * v.Unit), H: float32(b.H * v.Unit)}
}

// path returns the painter's path for a layer's path.
func (v View) path(g *geo.Path) *ui.Path {
	p := &ui.Path{}
	for _, s := range g.Segs {
		switch s.Op {
		case geo.OpMove:
			at := v.M.Apply(s.P[0])
			p.MoveTo(float32(at.X), float32(at.Y))
		case geo.OpLine:
			at := v.M.Apply(s.P[0])
			p.LineTo(float32(at.X), float32(at.Y))
		case geo.OpQuad:
			c, at := v.M.Apply(s.P[0]), v.M.Apply(s.P[1])
			p.QuadTo(float32(c.X), float32(c.Y), float32(at.X), float32(at.Y))
		case geo.OpCube:
			a, b, at := v.M.Apply(s.P[0]), v.M.Apply(s.P[1]), v.M.Apply(s.P[2])
			p.CubeTo(float32(a.X), float32(a.Y), float32(b.X), float32(b.Y), float32(at.X), float32(at.Y))
		case geo.OpClose:
			p.Close()
		}
	}
	return p
}

// shotSize returns the shot's size in pixels.
func (l *Layer) shotSize() (w, h int) {
	if l.Shot == nil {
		return 0, 0
	}
	b := l.Shot.Bounds()
	return b.Dx(), b.Dy()
}

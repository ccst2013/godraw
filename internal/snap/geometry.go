package snap

import (
	"math"

	"godraw/internal/geo"
)

// Block is the size of a mosaic's cells, in DIPs.
const Block = 8.0

// Bow is how far a curved arrow bows, as a share of its length.
const Bow = 0.18

// arrowParts is what drawing an arrow takes: a shaft to stroke or to fill,
// and a head to stroke (open) or to fill (closed).
type arrowParts struct {
	Shaft     *geo.Path
	Head      *geo.Path
	Width     float64
	FillShaft bool
	FillHead  bool
}

// arrowOf returns the parts of an arrow, in the layer's DIPs.
func arrowOf(a Annotation) arrowParts {
	if len(a.Pts) < 2 {
		return arrowParts{}
	}
	start, end := a.Pts[0], a.Pts[1]
	d := end.Sub(start)
	l := d.Len()
	if l < 0.01 {
		return arrowParts{}
	}
	dir := d.Uni()
	n := dir.Per()
	w := a.Width
	headLen := 8 + 3*w
	headHalf := 4 + 2*w
	p := arrowParts{Width: w}
	switch a.Arrow {
	case ArrowTaper:
		headLen, headHalf = 11+4*w, 5.5+2.6*w
		base := end.Sub(dir.Mul(headLen))
		tail := math.Max(0.7, w*0.2)
		body := &geo.Path{}
		body.Move(start.Add(n.Mul(tail)))
		body.Line(base.Add(n.Mul(headHalf * 0.5)))
		body.Line(base.Sub(n.Mul(headHalf * 0.5)))
		body.Line(start.Sub(n.Mul(tail)))
		body.Close()
		head := &geo.Path{}
		head.Move(base.Add(n.Mul(headHalf)))
		head.Line(end)
		head.Line(base.Sub(n.Mul(headHalf)))
		head.Close()
		p.Shaft, p.Head = body, head
		p.FillShaft, p.FillHead = true, true
	case ArrowBold:
		p.Shaft = (&geo.Path{}).Move(start).Line(end)
		p.Width = w * 2.2
		p.Head = headTriangle(end, dir, n, headLen+2, headHalf+1.5)
		p.FillHead = true
	default: // ArrowLine, ArrowCurve
		if a.Arrow == ArrowCurve {
			c := geo.Med(start, end).Add(n.Mul(l * Bow))
			p.Shaft = (&geo.Path{}).Move(start).Quad(c, end)
			dir = end.Sub(c).Uni()
			n = dir.Per()
		} else {
			p.Shaft = (&geo.Path{}).Move(start).Line(end)
		}
		base := end.Sub(dir.Mul(headLen))
		p.Head = (&geo.Path{}).Move(base.Add(n.Mul(headHalf))).Line(end).Line(base.Sub(n.Mul(headHalf)))
	}
	return p
}

// headTriangle returns the closed triangle of a filled head.
func headTriangle(end, dir, n geo.Vec, length, half float64) *geo.Path {
	base := end.Sub(dir.Mul(length))
	p := &geo.Path{}
	p.Move(base.Add(n.Mul(half)))
	p.Line(end)
	p.Line(base.Sub(n.Mul(half)))
	return p.Close()
}

// penPath returns the smoothed path of a pen stroke.
func penPath(pts []geo.Vec) *geo.Path {
	p := &geo.Path{}
	switch len(pts) {
	case 0:
		return p
	case 1:
		return p.Move(pts[0]).Line(pts[0].Add(geo.V(0.01, 0)))
	}
	return p.Smooth(geo.Simplify(pts, 0.35), false)
}

// rectPath returns the closed path of a box.
func rectPath(b geo.Box) *geo.Path {
	c := b.Corners()
	return (&geo.Path{}).Poly(c[:], true)
}

// ellipsePath returns the closed path of the ellipse in a box.
func ellipsePath(b geo.Box) *geo.Path { return geo.EllipsePath(b) }

// clampBox returns b inside a shot of w by h DIPs, or a zero box when it is
// outside it.
func clampBox(b geo.Box, w, h float64) geo.Box {
	x0, y0 := math.Max(0, b.X), math.Max(0, b.Y)
	x1, y1 := math.Min(w, b.MaxX()), math.Min(h, b.MaxY())
	if x1 <= x0 || y1 <= y0 {
		return geo.Box{}
	}
	return geo.Box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// squareBox returns the box a drag takes, made square around its start when
// constrained: the corner the drag holds still is its start.
func squareBox(a, b geo.Vec, constrain bool) geo.Box {
	if !constrain {
		return geo.BoxFrom(a, b)
	}
	d := math.Max(math.Abs(b.X-a.X), math.Abs(b.Y-a.Y))
	bx := a.X + math.Copysign(d, b.X-a.X)
	by := a.Y + math.Copysign(d, b.Y-a.Y)
	if b.X == a.X {
		bx = a.X + d
	}
	if b.Y == a.Y {
		by = a.Y + d
	}
	return geo.BoxFrom(a, geo.V(bx, by))
}

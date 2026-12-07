package snapui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"godraw/internal/geo"
)

// magnifierWanted reports whether the magnifier helps now.
//
// It helps where a pixel is picked: choosing the region, moving it, pulling
// its handles. It gets in the way everywhere else — over a shape being drawn
// it covers what is being drawn, and over text it covers what is being
// written — so it steps aside then, and between them.
func (o *Overlay) magnifierWanted() bool {
	if o.editing {
		return false
	}
	switch o.drag {
	case dragSelect, dragMove, dragResize:
		return true
	case dragDraw:
		return false
	}
	return o.Phase != Ready
}

// syncMagnifier copies what is around the pointer into the magnifier's
// picture, when the pointer moved since the last time.
func (o *Overlay) syncMagnifier() {
	if o.mag == nil || o.magImg == nil || o.Shot.Image == nil {
		return
	}
	if !o.magnifierWanted() {
		// The pointer may move while the magnifier is away; it takes the
		// picture again when it comes back.
		o.magAt = geo.V(-1e9, -1e9)
		return
	}
	if o.pt == o.magAt {
		return
	}
	o.magAt = o.pt
	k := o.Layer.PixelScale()
	span := o.magImg.Bounds().Dx()
	cx := int(math.Round(o.pt.X * k))
	cy := int(math.Round(o.pt.Y * k))
	x0, y0 := cx-span/2, cy-span/2
	b := o.Shot.Image.Bounds()
	for y := 0; y < span; y++ {
		sy := clampInt(y0+y, b.Min.Y, b.Max.Y-1)
		for x := 0; x < span; x++ {
			sx := clampInt(x0+x, b.Min.X, b.Max.X-1)
			i := o.Shot.Image.PixOffset(sx, sy)
			j := o.magImg.PixOffset(x, y)
			copy(o.magImg.Pix[j:j+4], o.Shot.Image.Pix[i:i+4])
		}
	}
	o.mag.Update(o.magImg)
}

// paintMagnifier draws the magnifier at the pointer, under and to its right
// unless the screen ends there: one panel, a hairline round it, the pixel's
// cross, and which pixel it is, inside it.
func (o *Overlay) paintMagnifier(p *ui.Painter, r ui.Rect) {
	if o.mag == nil || !o.magnifierWanted() {
		return
	}
	size := float32(magSide)
	x := float32(o.pt.X) + magGap
	y := float32(o.pt.Y) + magGap
	if x+size > r.X+r.W {
		x = float32(o.pt.X) - magGap - size
	}
	if y+size > r.Y+r.H {
		y = float32(o.pt.Y) - magGap - size
	}
	x = float32(math.Max(float64(x), float64(r.X)))
	y = float32(math.Max(float64(y), float64(r.Y)))
	dst := ui.Rect{X: x, Y: y, W: size, H: size}
	p.ImageRegion(o.mag, ui.Rect{}, dst, ui.ImageOptions{})
	// A hairline on each side of the edge: dark on light pictures, light on
	// dark ones, and no frame that draws the eye off the pixels.
	p.Stroke(dst, ui.RGBA(255, 255, 255, 0.85), 0, 1)
	p.Stroke(ui.Rect{X: x - 1, Y: y - 1, W: size + 2, H: size + 2}, ui.RGBA(0, 0, 0, 0.45), 0, 1)
	// The cross of what is in the middle, and which pixel it is.
	cx, cy := x+size/2, y+size/2
	cross := ui.RGBA(255, 255, 255, 0.55)
	p.Line(cx, y+1, cx, y+size-1, 1, cross)
	p.Line(x+1, cy, x+size-1, cy, 1, cross)
	px, py := o.Shot.PixelOf(geo.V(o.Shot.Bounds.X+o.pt.X, o.Shot.Bounds.Y+o.pt.Y))
	label := fmt.Sprintf("%d, %d", px, py)
	tw, th := p.MeasureText(0, ui.Span{Text: label, Size: 11, Weight: 600})
	chip := ui.Rect{X: x + 4, Y: y + size - th - 8, W: tw + 8, H: th + 4}
	p.Fill(chip, ui.RGBA(0, 0, 0, 0.55), 3)
	p.Text(chip.X+4, chip.Y+2, label, 11, ui.RGBA(255, 255, 255, 1))
}

// clampInt returns v between lo and hi.
func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

package snap

import (
	"image"
	"image/draw"
	"math"

	"github.com/egoist/mygo/ui"

	"godraw/internal/geo"
)

// Render draws the part of the shot a selection takes, with the layer's
// shapes over it, at the shot's own pixels: a Retina screen comes out at its
// device pixels, as clear as it looks.
//
// The selection is rounded out to whole pixels, so that the picture's edge
// falls where a pixel does.
func Render(l *Layer, sel geo.Box) *image.RGBA {
	if l == nil || l.Shot == nil {
		return nil
	}
	k := l.PixelScale()
	w, h := l.shotSize()
	shot := image.Rect(0, 0, w, h)
	px := image.Rect(
		int(math.Round(sel.X*k)), int(math.Round(sel.Y*k)),
		int(math.Round(sel.MaxX()*k)), int(math.Round(sel.MaxY()*k)),
	).Intersect(shot)
	if px.Empty() {
		return nil
	}
	// A copy, since a bitmap takes the pixels it is given as they are.
	crop := image.NewRGBA(image.Rect(0, 0, px.Dx(), px.Dy()))
	draw.Draw(crop, crop.Bounds(), l.Shot, px.Min, draw.Src)
	base := ui.NewBitmap(crop)
	bits := NewBitmaps()
	bits.Build(l)
	// The layers' DIPs to the picture's pixels: pixel (px.Min) is the
	// origin, so that the selection's rounding never moves a shape.
	origin := geo.V(float64(px.Min.X)/k, float64(px.Min.Y)/k)
	m := geo.Scale(k, k).Mul(geo.Translate(-origin.X, -origin.Y))
	out := ui.Render(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			p.ImageRegion(base, ui.Rect{}, r, ui.ImageOptions{})
			l.Paint(View{P: p, M: m, Unit: k, Bits: bits})
		})
	}, px.Dx(), px.Dy(), 1)
	return out
}

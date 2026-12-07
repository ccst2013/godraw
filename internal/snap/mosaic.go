package snap

import (
	"image"
	"image/color"
	"math"

	"godraw/internal/geo"
)

// MosaicPixels returns the device pixels a mosaic covers of a shot of w by h
// pixels, which is its box rounded out to whole pixels and clamped to the
// shot.
func MosaicPixels(a *Annotation, scale float64, w, h int) image.Rectangle {
	if scale <= 0 {
		scale = 1
	}
	b := a.Box
	r := image.Rect(
		int(math.Round(b.X*scale)), int(math.Round(b.Y*scale)),
		int(math.Round((b.X+b.W)*scale)), int(math.Round((b.Y+b.H)*scale)),
	)
	return r.Intersect(image.Rect(0, 0, w, h))
}

// MosaicImage returns what a mosaic draws, at the shot's pixels, or nil when
// it covers none of it.
//
// A mosaic of blocks is the average of each cell of what it covers; a mosaic
// of a pattern is two tones of it, in stripes. A brush's mosaic keeps only
// what its stroke passes over, and a rectangle's keeps all of it.
func MosaicImage(shot *image.RGBA, a *Annotation, scale float64) *image.NRGBA {
	if shot == nil {
		return nil
	}
	bounds := shot.Bounds()
	box := MosaicPixels(a, scale, bounds.Dx(), bounds.Dy())
	if box.Empty() {
		return nil
	}
	cell := int(math.Round(Block * scale))
	if cell < 1 {
		cell = 1
	}
	out := image.NewNRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	if a.Pattern {
		fillPattern(out, shot, box, cell)
	} else {
		fillBlocks(out, shot, box, cell)
	}
	if a.Mosaic == MosaicBrush {
		maskStroke(out, a.Pts, a.Width/2, scale, box.Min)
	}
	return out
}

// averageOf returns the average color of a box of a shot's pixels.
func averageOf(shot *image.RGBA, x0, y0, x1, y1 int) (r, g, b uint32) {
	bounds := shot.Bounds()
	x0, y0 = max(x0, bounds.Min.X), max(y0, bounds.Min.Y)
	x1, y1 = min(x1, bounds.Max.X), min(y1, bounds.Max.Y)
	if x1 <= x0 || y1 <= y0 {
		return 0, 0, 0
	}
	var n uint32
	for y := y0; y < y1; y++ {
		row := shot.Pix[shot.PixOffset(x0, y) : shot.PixOffset(x1-1, y)+4]
		for i := 0; i+3 < len(row); i += 4 {
			r += uint32(row[i])
			g += uint32(row[i+1])
			b += uint32(row[i+2])
			n++
		}
	}
	if n == 0 {
		return 0, 0, 0
	}
	return r / n, g / n, b / n
}

// fillBlocks writes each cell of out as the average of what it covers.
func fillBlocks(out *image.NRGBA, shot *image.RGBA, box image.Rectangle, cell int) {
	for y := box.Min.Y; y < box.Max.Y; y += cell {
		y1 := min(y+cell, box.Max.Y)
		for x := box.Min.X; x < box.Max.X; x += cell {
			x1 := min(x+cell, box.Max.X)
			r, g, b := averageOf(shot, x, y, x1, y1)
			fillCell(out, x-box.Min.X, y-box.Min.Y, x1-box.Min.X, y1-box.Min.Y, color.NRGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}
}

// fillPattern writes out as two tones of what it covers, in 45° stripes.
func fillPattern(out *image.NRGBA, shot *image.RGBA, box image.Rectangle, cell int) {
	r, g, b := averageOf(shot, box.Min.X, box.Min.Y, box.Max.X, box.Max.Y)
	light := color.NRGBA{tint(r, 0.62), tint(g, 0.62), tint(b, 0.62), 255}
	dark := color.NRGBA{shade(r, 0.45), shade(g, 0.45), shade(b, 0.45), 255}
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	for y := 0; y < h; y++ {
		band := y / cell
		for x := 0; x < w; x++ {
			c := dark
			if (band+x/cell)%2 == 0 {
				c = light
			}
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
}

// tint returns a color moved a share of the way to white.
func tint(c uint32, k float64) uint8 {
	return uint8(float64(c) + (255-float64(c))*k)
}

// shade returns a color moved a share of the way to black.
func shade(c uint32, k float64) uint8 {
	return uint8(float64(c) * (1 - k))
}

// fillCell writes a block of out in a color.
func fillCell(out *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA) {
	for y := y0; y < y1; y++ {
		row := out.Pix[out.PixOffset(x0, y) : out.PixOffset(x1-1, y)+4]
		for i := 0; i+3 < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, c.A
		}
	}
}

// maskStroke clears out everywhere the stroke of pts, of a radius in DIPs,
// doesn't reach. The stroke is stamped along the polyline, so a long one
// costs what it covers rather than what its box does.
func maskStroke(out *image.NRGBA, pts []geo.Vec, radius, scale float64, origin image.Point) {
	if len(pts) == 0 {
		return
	}
	r := radius * scale
	if r < 0.75 {
		r = 0.75
	}
	// Only what the stroke passes over keeps its alpha.
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	for y := 0; y < h; y++ {
		row := out.Pix[y*out.Stride : y*out.Stride+w*4]
		for i := 3; i < len(row); i += 4 {
			row[i] = 0
		}
	}
	at := func(p geo.Vec) (float64, float64) {
		return p.X*scale - float64(origin.X), p.Y*scale - float64(origin.Y)
	}
	x, y := at(pts[0])
	stampDisc(out, x, y, r)
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		steps := int(math.Ceil(a.Dist(b) * scale / math.Max(r/2, 0.5)))
		if steps < 1 {
			steps = 1
		}
		for k := 1; k <= steps; k++ {
			sx, sy := at(a.Lerp(b, float64(k)/float64(steps)))
			stampDisc(out, sx, sy, r)
		}
	}
}

// stampDisc writes a disc of alpha into out, keeping the strongest coverage
// where discs overlap, and smoothing its edge by a pixel.
func stampDisc(out *image.NRGBA, cx, cy, r float64) {
	b := out.Bounds()
	x0, x1 := int(math.Floor(cx-r)), int(math.Ceil(cx+r))
	y0, y1 := int(math.Floor(cy-r)), int(math.Ceil(cy+r))
	x0, y0 = max(x0, b.Min.X), max(y0, b.Min.Y)
	x1, y1 = min(x1, b.Max.X-1), min(y1, b.Max.Y-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy)
			if d > r {
				continue
			}
			cover := 1.0
			if d > r-1 {
				cover = r - d
			}
			if v := uint8(math.Round(cover * 255)); v > out.Pix[out.PixOffset(x, y)+3] {
				out.Pix[out.PixOffset(x, y)+3] = v
			}
		}
	}
}

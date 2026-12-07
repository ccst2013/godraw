package snap

import (
	"image"
	"image/color"
	"math"
	"testing"

	"godraw/internal/geo"
)

// shotOf returns a shot of one color.
func shotOf(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// rectAt returns the shape a drag of a rectangle makes.
func rectAt(l *Layer, a, b geo.Vec) {
	l.Style.Tool = ToolRect
	l.Begin(a)
	l.Extend(b)
	l.Commit()
}

func TestUndoRedo(t *testing.T) {
	l := NewLayer(shotOf(100, 100, color.RGBA{0, 0, 255, 255}), 1)
	rectAt(l, geo.V(10, 10), geo.V(30, 30))
	rectAt(l, geo.V(40, 40), geo.V(60, 60))
	if got := len(l.Ats); got != 2 {
		t.Fatalf("after two shapes, %d shapes", got)
	}
	if !l.Undo() || len(l.Ats) != 1 {
		t.Fatalf("undo left %d shapes", len(l.Ats))
	}
	if !l.CanRedo() {
		t.Fatal("undo left nothing to redo")
	}
	if !l.Redo() || len(l.Ats) != 2 {
		t.Fatalf("redo left %d shapes", len(l.Ats))
	}
	// Drawing after an undo drops what was undone.
	l.Undo()
	rectAt(l, geo.V(70, 70), geo.V(90, 90))
	if l.CanRedo() {
		t.Fatal("a new shape left the redo list")
	}
	if len(l.Ats) != 2 {
		t.Fatalf("after undo and a shape, %d shapes", len(l.Ats))
	}
}

func TestClickDrawsNothing(t *testing.T) {
	l := NewLayer(shotOf(50, 50, color.RGBA{0, 0, 0, 255}), 1)
	for _, tool := range []Tool{ToolRect, ToolEllipse, ToolArrow, ToolPen, ToolMosaic} {
		l.Style.Tool = tool
		l.Begin(geo.V(10, 10))
		l.Extend(geo.V(10.2, 10.2))
		if l.Commit() {
			t.Fatalf("%v kept a click", tool)
		}
	}
	if !l.Empty() {
		t.Fatalf("a click left shapes: %d", len(l.Ats))
	}
}

func TestTextShape(t *testing.T) {
	l := NewLayer(shotOf(50, 50, color.RGBA{0, 0, 0, 255}), 1)
	l.Style.Width = Widths[3]
	l.Style.Fill = true
	a := l.AddText(geo.V(4, 6), "hello\nworld")
	if a == nil {
		t.Fatal("text of two lines was dropped")
	}
	if a.Font != 34 || !a.Fill {
		t.Fatalf("text of width %v took font %v, fill %v", l.Style.Width, a.Font, a.Fill)
	}
	if l.AddText(geo.V(1, 1), "   ") != nil {
		t.Fatal("blank text was kept")
	}
	if l.Undo() && len(l.Ats) != 0 {
		t.Fatalf("undo of one text left %d", len(l.Ats))
	}
}

func TestMosaicBlocks(t *testing.T) {
	// Four pixels of two colors, averaged into one cell.
	shot := shotOf(4, 4, color.RGBA{0, 0, 0, 255})
	for y := 0; y < 4; y++ {
		for x := 0; x < 2; x++ {
			shot.SetRGBA(x, y, color.RGBA{200, 100, 0, 255})
		}
	}
	a := &Annotation{
		Tool: ToolMosaic, Mosaic: MosaicRect, Width: Widths[1],
		Box: geo.Box{X: 0, Y: 0, W: 8, H: 8},
	}
	img := MosaicImage(shot, a, 0.5) // cells of 4 pixels: the whole shot
	if img == nil {
		t.Fatal("no mosaic")
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 4 || h != 4 {
		t.Fatalf("mosaic of %dx%d pixels", w, h)
	}
	got := img.NRGBAAt(1, 1)
	want := color.NRGBA{100, 50, 0, 255}
	if got != want {
		t.Fatalf("cell is %v, want %v", got, want)
	}
}

func TestMosaicPatternIsTwoTones(t *testing.T) {
	shot := shotOf(16, 16, color.RGBA{120, 160, 200, 255})
	a := &Annotation{
		Tool: ToolMosaic, Mosaic: MosaicRect, Pattern: true, Width: Widths[1],
		Box: geo.Box{X: 0, Y: 0, W: 16, H: 16},
	}
	img := MosaicImage(shot, a, 1)
	if img == nil {
		t.Fatal("no pattern mosaic")
	}
	seen := map[color.NRGBA]bool{}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			seen[img.NRGBAAt(x, y)] = true
		}
	}
	if len(seen) < 2 {
		t.Fatalf("a pattern of %d tones", len(seen))
	}
	// The pattern hides what was there: no pixel keeps the shot's color.
	if seen[color.NRGBA{120, 160, 200, 255}] {
		t.Fatal("the pattern kept the picture's own color")
	}
}

func TestMosaicBrushKeepsItsStrokeOnly(t *testing.T) {
	shot := shotOf(80, 80, color.RGBA{20, 20, 20, 255})
	a := &Annotation{
		Tool: ToolMosaic, Mosaic: MosaicBrush, Width: 12,
		Pts: []geo.Vec{geo.V(10, 40), geo.V(70, 40)},
		Box: geo.Box{X: 10 - 7, Y: 40 - 7, W: 60 + 14, H: 14},
	}
	img := MosaicImage(shot, a, 1)
	if img == nil {
		t.Fatal("no brush mosaic")
	}
	// The middle of the stroke is covered, its corners are not.
	if got := img.NRGBAAt(30, 7); got.A < 200 {
		t.Fatalf("the stroke's own pixel has alpha %d", got.A)
	}
	if got := img.NRGBAAt(0, 0); got.A != 0 {
		t.Fatalf("a corner outside the stroke has alpha %d", got.A)
	}
}

func TestMosaicClampsToShot(t *testing.T) {
	shot := shotOf(20, 20, color.RGBA{9, 9, 9, 255})
	a := &Annotation{
		Tool: ToolMosaic, Mosaic: MosaicRect, Width: Widths[0],
		Box: geo.Box{X: -10, Y: 10, W: 60, H: 60},
	}
	img := MosaicImage(shot, a, 1)
	if img == nil {
		t.Fatal("a mosaic past the shot's edge made nothing")
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 20 || h != 10 {
		t.Fatalf("mosaic of %dx%d pixels, want 20x10", w, h)
	}
}

func TestArrowKinds(t *testing.T) {
	for _, kind := range []ArrowKind{ArrowLine, ArrowCurve, ArrowBold, ArrowTaper} {
		a := Annotation{
			Tool: ToolArrow, Arrow: kind, Width: Widths[1],
			Pts: []geo.Vec{geo.V(0, 0), geo.V(100, 0)},
			Box: geo.Box{X: 0, Y: 0, W: 100, H: 0},
		}
		parts := arrowOf(a)
		if parts.Shaft == nil || len(parts.Shaft.Segs) == 0 {
			t.Fatalf("%v has no shaft", kind)
		}
		if parts.Head == nil || len(parts.Head.Segs) < 3 {
			t.Fatalf("%v has no head", kind)
		}
		if parts.Width <= 0 {
			t.Fatalf("%v draws %v wide", kind, parts.Width)
		}
		if kind == ArrowTaper && !parts.FillShaft {
			t.Fatal("a tapered arrow's shaft is not filled")
		}
		if kind == ArrowBold && parts.Width <= a.Width {
			t.Fatalf("a bold arrow draws %v wide, no more than %v", parts.Width, a.Width)
		}
	}
	// A curved arrow bends off its line.
	curve := arrowOf(Annotation{
		Tool: ToolArrow, Arrow: ArrowCurve, Width: Widths[1],
		Pts: []geo.Vec{geo.V(0, 0), geo.V(100, 0)},
	})
	quad := curve.Shaft.Segs[1]
	if quad.Op != geo.OpQuad {
		t.Fatalf("a curved arrow's shaft is %v, not a curve", quad.Op)
	}
	if math.Abs(quad.P[0].Y) < 1 {
		t.Fatalf("a curved arrow's control point sits on its line: %v", quad.P[0])
	}
}

func TestSquareBox(t *testing.T) {
	b := squareBox(geo.V(10, 10), geo.V(40, 20), true)
	if b.W != 30 || b.H != 30 {
		t.Fatalf("a square drag is %vx%v", b.W, b.H)
	}
	b = squareBox(geo.V(10, 10), geo.V(40, 20), false)
	if b.W != 30 || b.H != 10 {
		t.Fatalf("a free drag is %vx%v", b.W, b.H)
	}
}

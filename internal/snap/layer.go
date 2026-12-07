// Package snap is a screenshot's annotations: the shapes drawn over a frozen
// screen, how they look, the history undo and redo walk, and the pixels they
// make.
//
// A Layer holds the shot it draws on, whose top left corner is (0, 0) of the
// layer's own DIPs, and the shapes over it. Committed shapes never change:
// undoing one takes it to the redo list, and drawing a new one empties that
// list, as an editor's history does.
package snap

import (
	"image"
	"math"
	"strconv"
	"strings"

	"godraw/internal/geo"
)

// Tool is what a drag draws.
type Tool int

const (
	// ToolNone draws nothing: the pointer moves the selection.
	ToolNone Tool = iota
	// ToolRect draws rectangles.
	ToolRect
	// ToolEllipse draws ellipses.
	ToolEllipse
	// ToolArrow draws arrows.
	ToolArrow
	// ToolPen draws freehand strokes.
	ToolPen
	// ToolText writes text.
	ToolText
	// ToolMosaic hides what is under it.
	ToolMosaic
)

// String returns the tool's name, for tests and keys.
func (t Tool) String() string {
	switch t {
	case ToolRect:
		return "rect"
	case ToolEllipse:
		return "ellipse"
	case ToolArrow:
		return "arrow"
	case ToolPen:
		return "pen"
	case ToolText:
		return "text"
	case ToolMosaic:
		return "mosaic"
	}
	return "none"
}

// ArrowKind is how an arrow is drawn.
type ArrowKind int

const (
	// ArrowLine is a straight shaft with a small open head.
	ArrowLine ArrowKind = iota
	// ArrowCurve is a bowed shaft with the same head.
	ArrowCurve
	// ArrowBold is a thick shaft with a filled head.
	ArrowBold
	// ArrowTaper is a filled shape, sharp at its tail.
	ArrowTaper
)

// MosaicShape is where a mosaic takes its area from.
type MosaicShape int

const (
	// MosaicBrush mosaics the area a drag paints over.
	MosaicBrush MosaicShape = iota
	// MosaicRect mosaics the box a drag takes.
	MosaicRect
)

// Color is a color, with its alpha from 0 to 1.
type Color struct {
	R, G, B uint8
	A       float64
}

// Hex returns the color of a "#rrggbb" string.
func Hex(s string) Color {
	if len(s) != 7 || s[0] != '#' {
		return Color{A: 1}
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return Color{A: 1}
	}
	return Color{uint8(v >> 16), uint8(v >> 8), uint8(v), 1}
}

// Alpha returns c with its alpha multiplied by a.
func (c Color) Alpha(a float64) Color {
	c.A *= a
	return c
}

// Swatches are the colors a screenshot's shapes take, in the order the
// palette offers them.
var Swatches = []Color{
	Hex("#ef4444"), Hex("#f97316"), Hex("#eab308"), Hex("#22c55e"),
	Hex("#3b82f6"), Hex("#8b5cf6"), Hex("#ffffff"), Hex("#111827"),
}

// Widths are the widths a stroke takes, in DIPs.
var Widths = []float64{2, 3.5, 5.5, 8}

// fonts are the font sizes text takes at those widths.
var fonts = []float64{16, 21, 27, 34}

// FontOf returns the size text draws at, beside a stroke of a width.
func FontOf(width float64) float64 {
	best, at := math.Inf(1), 0
	for i, w := range Widths {
		if d := math.Abs(w - width); d < best {
			best, at = d, i
		}
	}
	return fonts[at]
}

// Style is how the shapes after it draw.
type Style struct {
	// Tool is what a drag draws.
	Tool Tool
	// Color is the color of strokes, of text, and of a mosaic's pattern.
	Color Color
	// Width is a stroke's width, in DIPs.
	Width float64
	// Arrow is how arrows draw.
	Arrow ArrowKind
	// Mosaic is where a mosaic takes its area from.
	Mosaic MosaicShape
	// Pattern draws a mosaic as a two-tone pattern rather than blocks.
	Pattern bool
	// Fill draws a chip behind text, which then shows in white.
	Fill bool
}

// DefaultStyle returns the style the screenshot tool starts with.
func DefaultStyle() Style {
	return Style{Tool: ToolNone, Color: Swatches[0], Width: Widths[1]}
}

// Annotation is one shape drawn over the shot.
type Annotation struct {
	// ID tells a shape from its neighbors, for the bitmaps a mosaic keeps.
	ID int64
	// Tool is the shape's kind.
	Tool Tool
	// Color is its color, and the color of a mosaic's pattern.
	Color Color
	// Width is its stroke's width, in DIPs.
	Width float64
	// Box is its bounds, or for text the anchor its first line starts at.
	Box geo.Box
	// Pts are the points of a pen stroke, of a mosaic brush, or the two
	// ends of an arrow.
	Pts []geo.Vec
	// Arrow is how an arrow draws.
	Arrow ArrowKind
	// Text is what a text shape says.
	Text string
	// Font is a text's size, in DIPs.
	Font float64
	// Fill draws a chip behind text.
	Fill bool
	// Mosaic is where a mosaic takes its area from.
	Mosaic MosaicShape
	// Pattern draws a mosaic as a pattern rather than blocks.
	Pattern bool
}

// Layer is the shapes over a shot, and the history of them.
type Layer struct {
	// Shot is the screen the shapes draw on, in its device pixels, its top
	// left corner at (0, 0) of the layer's DIPs.
	Shot *image.RGBA
	// Scale is the shot's device pixels for a DIP.
	Scale float64
	// Style is how the next shape draws.
	Style Style
	// Ats are the shapes, the first drawn first.
	Ats []Annotation
	// Undone are the shapes undo took away, the last undone last.
	Undone []Annotation
	next   int64
	live   *Annotation
	start  geo.Vec
}

// NewLayer returns a layer over a shot, with the default style.
func NewLayer(shot *image.RGBA, scale float64) *Layer {
	if scale <= 0 {
		scale = 1
	}
	return &Layer{Shot: shot, Scale: scale, Style: DefaultStyle()}
}

// PixelScale returns the layer's device pixels for a DIP.
func (l *Layer) PixelScale() float64 {
	if l.Scale <= 0 {
		return 1
	}
	return l.Scale
}

// Live returns the shape being drawn, nil between shapes.
func (l *Layer) Live() *Annotation { return l.live }

// Empty reports whether the layer has no shapes and none being drawn.
func (l *Layer) Empty() bool { return len(l.Ats) == 0 && l.live == nil }

// Clear drops every shape, and the history of them: another region takes the
// layer, and what was drawn for the first is not for it.
func (l *Layer) Clear() {
	l.Ats = nil
	l.Undone = nil
	l.live = nil
}

// CanUndo reports whether there is a shape to undo.
func (l *Layer) CanUndo() bool { return len(l.Ats) > 0 }

// CanRedo reports whether there is an undone shape to redo.
func (l *Layer) CanRedo() bool { return len(l.Undone) > 0 }

// Begin starts a shape of the current style at p. The tools that write text
// don't start this way: they add their shape when their text is done.
func (l *Layer) Begin(p geo.Vec) {
	tool := l.Style.Tool
	if tool == ToolNone || tool == ToolText {
		return
	}
	l.start = p
	a := &Annotation{
		Tool: tool, Color: l.Style.Color, Width: l.Style.Width,
		Arrow: l.Style.Arrow, Mosaic: l.Style.Mosaic,
		Pattern: l.Style.Pattern, Font: FontOf(l.Style.Width),
	}
	switch tool {
	case ToolPen:
		a.Pts = []geo.Vec{p}
		a.Box = geo.BoxFrom(p, p).Expand(a.Width / 2)
	case ToolMosaic:
		if a.Mosaic == MosaicBrush {
			a.Pts = []geo.Vec{p}
			a.Box = geo.BoxFrom(p, p).Expand(a.Width / 2)
		} else {
			a.Box = geo.BoxFrom(p, p)
		}
	case ToolArrow:
		a.Pts = []geo.Vec{p, p}
		a.Box = geo.BoxFrom(p, p)
	default:
		a.Box = geo.BoxFrom(p, p)
	}
	l.live = a
}

// Extend moves the shape being drawn to p.
func (l *Layer) Extend(p geo.Vec) {
	a := l.live
	if a == nil {
		return
	}
	switch a.Tool {
	case ToolPen:
		if last := a.Pts[len(a.Pts)-1]; last.Dist(p) < 0.75 {
			return
		}
		a.Pts = append(a.Pts, p)
		a.Box = geo.BoxOf(a.Pts).Expand(a.Width/2 + 1)
	case ToolMosaic:
		if a.Mosaic == MosaicBrush {
			if last := a.Pts[len(a.Pts)-1]; last.Dist(p) < 1.5 {
				return
			}
			a.Pts = append(a.Pts, p)
			// The cells a brush covers hang past the stroke's end.
			a.Box = geo.BoxOf(a.Pts).Expand(a.Width/2 + Block)
			return
		}
		a.Box = geo.BoxFrom(l.start, p)
	case ToolArrow:
		a.Pts = []geo.Vec{l.start, p}
		a.Box = geo.BoxFrom(l.start, p)
		if a.Arrow == ArrowCurve {
			a.Box = a.Box.Expand(a.Pts[0].Dist(p) * Bow * 0.5)
		}
	default:
		a.Box = geo.BoxFrom(l.start, p)
	}
}

// Commit ends the shape being drawn, and tells whether it was worth keeping:
// a click of no extent draws nothing. The redo list empties.
func (l *Layer) Commit() bool {
	a := l.live
	l.live = nil
	if a == nil || !keeper(a) {
		return false
	}
	l.push(*a)
	return true
}

// Cancel drops the shape being drawn.
func (l *Layer) Cancel() { l.live = nil }

// AddText adds the text at p, in the layer's style, and returns it, or nil
// for text of nothing but spaces.
func (l *Layer) AddText(p geo.Vec, text string) *Annotation {
	text = strings.TrimRight(text, " \t\r\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	a := Annotation{
		Tool: ToolText, Color: l.Style.Color, Width: l.Style.Width,
		Box: geo.Box{X: p.X, Y: p.Y}, Text: text,
		Font: FontOf(l.Style.Width), Fill: l.Style.Fill,
	}
	l.push(a)
	return &l.Ats[len(l.Ats)-1]
}

// Undo takes the last shape away, and tells whether there was one.
func (l *Layer) Undo() bool {
	if len(l.Ats) == 0 {
		return false
	}
	n := len(l.Ats) - 1
	l.Undone = append(l.Undone, l.Ats[n])
	l.Ats = l.Ats[:n]
	return true
}

// Redo puts the last undone shape back, and tells whether there was one.
func (l *Layer) Redo() bool {
	if len(l.Undone) == 0 {
		return false
	}
	a := l.Undone[len(l.Undone)-1]
	l.Undone = l.Undone[:len(l.Undone)-1]
	l.Ats = append(l.Ats, a)
	return true
}

// push adds a committed shape, which the redo list can no longer bring back.
func (l *Layer) push(a Annotation) {
	l.next++
	a.ID = l.next
	l.Ats = append(l.Ats, a)
	l.Undone = nil
}

// keeper reports whether a shape is worth keeping.
func keeper(a *Annotation) bool {
	switch a.Tool {
	case ToolRect, ToolEllipse:
		return a.Box.W >= 2 && a.Box.H >= 2
	case ToolArrow:
		return len(a.Pts) == 2 && a.Pts[0].Dist(a.Pts[1]) >= 6
	case ToolPen:
		return len(a.Pts) >= 2 && geo.PolyLength(a.Pts) >= 3
	case ToolMosaic:
		if a.Mosaic == MosaicBrush {
			return len(a.Pts) >= 2
		}
		return a.Box.W >= 3 && a.Box.H >= 3
	}
	return false
}

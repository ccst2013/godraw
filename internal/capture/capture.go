// Package capture takes the screens' pictures: what each display shows, as
// pixels, frozen when the shot is taken.
//
// A Shot is a display's picture and where the display is, so that a point of
// the screen finds its pixel. The platforms' own ways of taking it live in
// the grab_* files; Grab is the only caller of them.
package capture

import (
	"errors"
	"image"
	"image/draw"
	"math"

	"godraw/internal/geo"
)

var (
	// ErrUnsupported means that the platform has no screen capture yet.
	ErrUnsupported = errors.New("capture: this platform can't capture the screen")
	// ErrDenied means that the user, or the system, doesn't let the app
	// capture the screen.
	ErrDenied = errors.New("capture: screen recording is not allowed")
)

// Shot is one display's screen, frozen when it was taken.
type Shot struct {
	// ID is the display's ID, as mygo's Screen reports it.
	ID int64
	// Bounds is where the display is in the screen, in DIPs.
	Bounds geo.Box
	// Scale is the display's device pixels for a DIP.
	Scale float64
	// Image is what the display showed, from its top left corner, in its
	// device pixels.
	Image *image.RGBA
}

// Grab takes every display's picture. It returns the shots it took, in the
// order of the displays, and the error of the first display that failed; a
// shot of no display at all is an error.
func Grab() ([]Shot, error) { return grab() }

// Scale returns the shot's scale, or 1 for a shot that doesn't say.
func (s Shot) scale() float64 {
	if s.Scale <= 0 {
		return 1
	}
	return s.Scale
}

// Size returns the shot's size, in device pixels.
func (s Shot) Size() (w, h int) {
	if s.Image == nil {
		return 0, 0
	}
	b := s.Image.Bounds()
	return b.Dx(), b.Dy()
}

// DIP returns the shot's size, in DIPs.
func (s Shot) DIP() (w, h float64) {
	pw, ph := s.Size()
	return float64(pw) / s.scale(), float64(ph) / s.scale()
}

// PixelOf returns the shot pixel a point of the screen, in DIPs, is at.
func (s Shot) PixelOf(p geo.Vec) (x, y int) {
	k := s.scale()
	return int(math.Round((p.X - s.Bounds.X) * k)), int(math.Round((p.Y - s.Bounds.Y) * k))
}

// Contains reports whether a point of the screen, in DIPs, is on the shot.
func (s Shot) Contains(p geo.Vec) bool {
	w, h := s.DIP()
	return p.X >= s.Bounds.X && p.X <= s.Bounds.X+w && p.Y >= s.Bounds.Y && p.Y <= s.Bounds.Y+h
}

// At returns the shot of the display a point of the screen, in DIPs, is on,
// and false when it is on none.
func At(shots []Shot, p geo.Vec) (*Shot, bool) {
	for i := range shots {
		if shots[i].Contains(p) {
			return &shots[i], true
		}
	}
	return nil, false
}

// newShot makes a shot of a picture, its pixels taken as they are, or as the
// smallest RGBA image that holds them.
func newShot(id int64, bounds geo.Box, scale float64, img image.Image) Shot {
	return Shot{ID: id, Bounds: bounds, Scale: scale, Image: rgbaOf(img)}
}

// rgbaOf returns img as RGBA pixels, without copying ones that are already.
func rgbaOf(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Stride == r.Bounds().Dx()*4 {
		return r
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// fitScale returns the scale a picture of px pixels beside a display of dip
// DIPs has, when the display's own scale is off: the pictures some systems
// take are a pixel short or long.
func fitScale(px int, dip float64, scale float64) float64 {
	if dip <= 0 {
		return scale
	}
	got := float64(px) / dip
	if math.Abs(got-scale) <= 2/dip {
		return scale
	}
	return got
}

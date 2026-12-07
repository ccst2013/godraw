package snapui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"godraw/internal/capture"
	"godraw/internal/geo"
	"godraw/internal/snap"
)

// The displays the tests work on, in DIPs: big enough for the tools' panel
// to sit beside a region, as it does on a real screen.
const (
	screenW = 800
	screenH = 600
)

// host stands in for the session: it counts the closes a capture asks for.
type host struct{ closed int }

func (h *host) Solo(*Overlay) {}
func (h *host) Close()        { h.closed++ }

// shotOf returns a display's shot, of one color.
func shotOf(w, h int, scale float64, c color.RGBA) capture.Shot {
	img := image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale))))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return capture.Shot{ID: 1, Bounds: geo.Box{W: float64(w), H: float64(h)}, Scale: scale, Image: img}
}

// checkers returns a shot of black and white cells, whose blocks a mosaic
// turns gray.
func checkers(w, h int, scale float64, cell int) capture.Shot {
	img := image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale))))
	step := int(math.Round(float64(cell) * scale))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := color.RGBA{0, 0, 0, 255}
			if (x/step+y/step)%2 == 0 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return capture.Shot{ID: 1, Bounds: geo.Box{W: float64(w), H: float64(h)}, Scale: scale, Image: img}
}

// newTest shows a shot in a window the size of its display.
func newTest(t *testing.T, shot capture.Shot) (*Overlay, *ui.Tester, *host) {
	t.Helper()
	h := &host{}
	o := New(shot, h)
	tt := ui.NewTester(o.View, int(shot.Bounds.W), int(shot.Bounds.H))
	tt.Frame()
	return o, tt, h
}

// grey returns the screen most tests work on.
func grey() capture.Shot { return shotOf(screenW, screenH, 1, color.RGBA{100, 100, 100, 255}) }

// drag drags the pointer across a window.
func drag(tt *ui.Tester, x0, y0, x1, y1 float32) {
	tt.Press(x0, y0)
	const n = 8
	for i := 1; i <= n; i++ {
		f := float32(i) / n
		tt.Move(x0+(x1-x0)*f, y0+(y1-y0)*f)
	}
	tt.Release(x1, y1)
	tt.Frame()
}

// pixel returns a pixel of the frame drawn last.
func pixel(tt *ui.Tester, x, y int) color.RGBA {
	img := tt.Image()
	if !image.Pt(x, y).In(img.Bounds()) {
		return color.RGBA{}
	}
	return img.RGBAAt(x, y)
}

// near reports whether c is within tol of (r, g, b).
func near(c color.RGBA, r, g, b uint8, tol int) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, r) <= tol && d(c.G, g) <= tol && d(c.B, b) <= tol
}

func TestRegionDimsWhatIsNotChosen(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 50, 50, 250, 200)

	if o.Phase != Ready {
		t.Fatalf("phase %v after a drag", o.Phase)
	}
	if o.Sel.X != 50 || o.Sel.Y != 50 || o.Sel.W != 200 || o.Sel.H != 150 {
		t.Fatalf("region %+v, want 50,50 200x150", o.Sel)
	}
	if c := pixel(tt, 100, 100); !near(c, 100, 100, 100, 8) {
		t.Fatalf("the region shows %v, not the screen's own color", c)
	}
	// 45% of black over 100 leaves about 55.
	if c := pixel(tt, 20, 20); !near(c, 55, 55, 55, 10) {
		t.Fatalf("what is not chosen shows %v, not a dimmed screen", c)
	}
}

func TestTheToolsPanelStaysOffTheRegion(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 50, 50, 450, 300)
	x, y := o.hudAt()
	panel := ui.Rect{X: x, Y: y, W: hudWidth, H: hudHeight}
	sel := ui.Rect{X: float32(o.Sel.X), Y: float32(o.Sel.Y), W: float32(o.Sel.W), H: float32(o.Sel.H)}
	if panel.Y < sel.Y+sel.H && panel.Y+panel.H > sel.Y && panel.X < sel.X+sel.W && panel.X+panel.W > sel.X {
		t.Fatalf("the panel at %v covers the region %v", panel, sel)
	}
	// A drag inside the region draws, rather than pressing the panel.
	if err := tt.Click("矩形 — R"); err != nil {
		t.Fatalf("the rectangle's button: %v", err)
	}
	drag(tt, 100, 100, 200, 180)
	if got := len(o.Layer.Ats); got != 1 {
		t.Fatalf("%d shapes after a drag inside the region", got)
	}
}

func TestMagnifierShowsThePixelsAroundThePointer(t *testing.T) {
	shot := checkers(screenW, screenH, 2, 20)
	o, tt, _ := newTest(t, shot)
	tt.Move(200, 150)
	tt.Frame()

	span := int(math.Round(magSide / magZoom * shot.Scale))
	if o.magImg == nil || o.magImg.Bounds().Dx() != span {
		t.Fatalf("the magnifier holds %v, want %d pixels", o.magImg, span)
	}
	// Its middle is the screen under the pointer.
	want := shot.Image.RGBAAt(400, 300)
	got := o.magImg.RGBAAt(span/2, span/2)
	if !near(got, want.R, want.G, want.B, 2) {
		t.Fatalf("the magnifier's middle is %v, the screen's is %v", got, want)
	}
}

func TestTheMagnifierDrawsWhatItMagnifies(t *testing.T) {
	// A screen of white, black from 210 DIPs right on.
	shot := shotOf(screenW, screenH, 1, color.RGBA{255, 255, 255, 255})
	for y := 0; y < screenH; y++ {
		for x := 210; x < screenW; x++ {
			shot.Image.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}
	_, tt, _ := newTest(t, shot)
	tt.Move(200, 150)
	tt.Frame()
	// Inside the magnifier, a spot right of its middle is magnified from a
	// spot right of the pointer, which is still white there — where the
	// canvas itself is black, and dimmed.
	mx := int(float32(200+magGap+magSide/2) + 22)
	my := int(float32(150+magGap+magSide/2) + 8)
	if c := pixel(tt, mx, my); !near(c, 255, 255, 255, 30) {
		t.Fatalf("the magnifier shows %v, not the white it magnifies", c)
	}
}

func TestTheMagnifierStepsAside(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	if !o.magnifierWanted() {
		t.Fatal("the magnifier is away while the region is being chosen")
	}
	drag(tt, 50, 50, 450, 300)
	if o.magnifierWanted() {
		t.Fatal("the magnifier stays once the region is chosen")
	}
	// Over a shape being drawn, and over text being written, it would cover
	// what the pointer is placing.
	tt.Key(0, ui.KeyR)
	tt.Press(100, 100)
	tt.Move(150, 140)
	if o.magnifierWanted() {
		t.Fatal("the magnifier covers the shape being drawn")
	}
	tt.Release(200, 160)
	tt.Key(0, ui.KeyT)
	tt.ClickAt(120, 120)
	tt.Frame()
	if !o.editing {
		t.Fatal("a click with the text tool started no writing")
	}
	if o.magnifierWanted() {
		t.Fatal("the magnifier covers the text being written")
	}
	// Pulling a handle is picking pixels again.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyV)
	tt.Press(450, 300)
	tt.Move(470, 320)
	if !o.magnifierWanted() {
		t.Fatal("the magnifier is away while a handle is pulled")
	}
}

func TestRectAndUndoRedo(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 40, 40, 460, 340)
	if err := tt.Click("矩形 — R"); err != nil {
		t.Fatalf("the rectangle's button: %v", err)
	}
	tt.Frame()
	if o.Layer.Style.Tool != snap.ToolRect {
		t.Fatalf("tool %v after the rectangle's button", o.Layer.Style.Tool)
	}
	drag(tt, 80, 80, 180, 160)
	if got := len(o.Layer.Ats); got != 1 {
		t.Fatalf("%d shapes after a drag", got)
	}
	if c := pixel(tt, 130, 80); !near(c, 239, 68, 68, 24) {
		t.Fatalf("the rectangle's edge is %v, not the first color", c)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := len(o.Layer.Ats); got != 0 {
		t.Fatalf("%d shapes after undo", got)
	}
	if c := pixel(tt, 130, 80); !near(c, 100, 100, 100, 8) {
		t.Fatalf("the undone rectangle left %v", c)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := len(o.Layer.Ats); got != 1 {
		t.Fatalf("%d shapes after redo", got)
	}
	if c := pixel(tt, 130, 80); !near(c, 239, 68, 68, 24) {
		t.Fatalf("the redone rectangle is %v", c)
	}
}

func TestMosaicHidesWhatItCovers(t *testing.T) {
	o, tt, _ := newTest(t, checkers(screenW, screenH, 2, 4))
	drag(tt, 0, 0, 500, 450)
	if err := tt.Click("马赛克 — M"); err != nil {
		t.Fatalf("the mosaic's button: %v", err)
	}
	tt.Frame()
	if err := tt.Click("矩形马赛克"); err != nil {
		t.Fatalf("the mosaic's rectangle button: %v", err)
	}
	drag(tt, 40, 40, 160, 160)
	if got := len(o.Layer.Ats); got != 1 {
		t.Fatalf("%d shapes after a mosaic", got)
	}
	if a := o.Layer.Ats[0]; a.Tool != snap.ToolMosaic || a.Mosaic != snap.MosaicRect {
		t.Fatalf("the shape is %v %v", a.Tool, a.Mosaic)
	}
	// Black and white cells average to a gray.
	if c := pixel(tt, 100, 100); !near(c, 128, 128, 128, 26) {
		t.Fatalf("a mosaic cell is %v, not a gray of both tones", c)
	}
	// A pattern on top of it hides the picture in two more tones.
	if err := tt.Click("图案打码（可与涂抹 / 矩形叠加）"); err != nil {
		t.Fatalf("the pattern's button: %v", err)
	}
	drag(tt, 220, 40, 320, 140)
	if got := len(o.Layer.Ats); got != 2 {
		t.Fatalf("%d shapes after a pattern mosaic", got)
	}
	if !o.Layer.Ats[1].Pattern {
		t.Fatal("the second mosaic is no pattern")
	}
}

func TestTextAndItsFill(t *testing.T) {
	o, tt, _ := newTest(t, shotOf(screenW, screenH, 1, color.RGBA{255, 255, 255, 255}))
	drag(tt, 20, 20, 520, 420)
	if err := tt.Click("文字 — T"); err != nil {
		t.Fatalf("the text's button: %v", err)
	}
	if err := tt.Click("文字填充样式（底色 + 反白）"); err != nil {
		t.Fatalf("the fill's button: %v", err)
	}
	tt.Frame()
	tt.ClickAt(60, 60)
	tt.Frame()
	if !o.editing {
		t.Fatal("a click with the text tool started no writing")
	}
	tt.Type("Hi")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if o.editing {
		t.Fatal("Enter left the text being written")
	}
	if got := len(o.Layer.Ats); got != 1 {
		t.Fatalf("%d shapes after writing", got)
	}
	a := o.Layer.Ats[0]
	if a.Tool != snap.ToolText || a.Text != "Hi" || !a.Fill {
		t.Fatalf("the text is %v %q, fill %v", a.Tool, a.Text, a.Fill)
	}
	// The chip is the color, a little left of where the text starts.
	if c := pixel(tt, 56, 64); !near(c, 239, 68, 68, 30) {
		t.Fatalf("the text's chip is %v, not the first color", c)
	}
}

func TestEnterCopiesTheRegionAndCloses(t *testing.T) {
	shot := shotOf(screenW, screenH, 2, color.RGBA{30, 40, 50, 255})
	_, tt, h := newTest(t, shot)
	drag(tt, 50, 50, 250, 200)
	tt.Key(0, ui.KeyEnter)

	if h.closed != 1 {
		t.Fatalf("the capture closed %d times", h.closed)
	}
	data := tt.ClipboardData()
	there, ok := data.Preferred(transfer.PNG)
	if !ok || there != transfer.PNG {
		t.Fatalf("the clipboard holds %v, no PNG", data.Formats())
	}
	raw, err := data.Read(transfer.PNG)
	if err != nil {
		t.Fatalf("reading the clipboard's picture: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decoding the clipboard's picture: %v", err)
	}
	// The region is its DIPs at the screen's pixels: a Retina shot.
	if w, hh := img.Bounds().Dx(), img.Bounds().Dy(); w != 400 || hh != 300 {
		t.Fatalf("the picture is %dx%d pixels, want 400x300", w, hh)
	}
	if c := img.At(0, 0).(color.RGBA); !near(c, 30, 40, 50, 8) {
		t.Fatalf("the picture's corner is %v", c)
	}
}

func TestEscapeBacksOutAndThenCloses(t *testing.T) {
	o, tt, h := newTest(t, grey())
	drag(tt, 50, 50, 250, 200)
	tt.Key(0, ui.KeyEscape)
	if o.Phase != Aiming {
		t.Fatalf("phase %v after an escape", o.Phase)
	}
	if h.closed != 0 {
		t.Fatal("an escape with a region closed the capture")
	}
	tt.Key(0, ui.KeyEscape)
	if h.closed != 1 {
		t.Fatalf("the second escape closed the capture %d times", h.closed)
	}
	if got := tt.ClipboardData().Formats(); len(got) != 0 {
		t.Fatalf("a dropped capture left %v in the clipboard", got)
	}
}

func TestSwatchColorsTheNextShape(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 20, 20, 480, 400)
	if err := tt.Click("颜色 5"); err != nil {
		t.Fatalf("the palette's button: %v", err)
	}
	if err := tt.Click("矩形 — R"); err != nil {
		t.Fatalf("the rectangle's button: %v", err)
	}
	drag(tt, 80, 80, 200, 160)
	if got := o.Layer.Style.Color; got != snap.Swatches[4] {
		t.Fatalf("the palette holds %v, not the fifth color", got)
	}
	if c := pixel(tt, 140, 80); !near(c, 59, 130, 246, 26) {
		t.Fatalf("the rectangle's edge is %v, not the fifth color", c)
	}
}

func TestTheRegionMovesAndResizes(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 50, 50, 250, 200)
	// From its inside, the pointer moves it.
	drag(tt, 150, 120, 170, 130)
	if o.Sel.X != 70 || o.Sel.Y != 60 {
		t.Fatalf("the region is at %v,%v after a move", o.Sel.X, o.Sel.Y)
	}
	if o.Sel.W != 200 || o.Sel.H != 150 {
		t.Fatalf("the moved region is %vx%v", o.Sel.W, o.Sel.H)
	}
	// Its bottom right corner grows it.
	drag(tt, 270, 210, 300, 240)
	if o.Sel.W != 230 || o.Sel.H != 180 {
		t.Fatalf("the region is %vx%v after pulling its corner", o.Sel.W, o.Sel.H)
	}
}

func TestKeysChooseToolsAndWidths(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 20, 20, 480, 400)
	for _, k := range []struct {
		key  ui.Key
		tool snap.Tool
	}{
		{ui.KeyR, snap.ToolRect}, {ui.KeyO, snap.ToolEllipse}, {ui.KeyA, snap.ToolArrow},
		{ui.KeyP, snap.ToolPen}, {ui.KeyT, snap.ToolText}, {ui.KeyM, snap.ToolMosaic},
		{ui.KeyV, snap.ToolNone},
	} {
		tt.Key(0, k.key)
		if o.Layer.Style.Tool != k.tool {
			t.Fatalf("%v chose %v", k.key, o.Layer.Style.Tool)
		}
	}
	tt.Key(0, ui.Key1)
	if o.Layer.Style.Width != snap.Widths[0] {
		t.Fatalf("1 chose width %v", o.Layer.Style.Width)
	}
	tt.Key(0, ui.Key4)
	if o.Layer.Style.Width != snap.Widths[3] {
		t.Fatalf("4 chose width %v", o.Layer.Style.Width)
	}
}

func TestPenStrokeAndArrow(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 20, 20, 480, 400)
	tt.Key(0, ui.KeyP)
	tt.Press(60, 60)
	for i := 1; i <= 20; i++ {
		tt.Move(60+float32(i)*8, 60+float32(i)*4)
	}
	tt.Release(220, 140)
	if got := len(o.Layer.Ats); got != 1 || o.Layer.Ats[0].Tool != snap.ToolPen {
		t.Fatalf("%d shapes after a pen stroke", got)
	}
	tt.Key(0, ui.KeyA)
	drag(tt, 100, 260, 260, 180)
	if got := len(o.Layer.Ats); got != 2 || o.Layer.Ats[1].Tool != snap.ToolArrow {
		t.Fatalf("%d shapes after an arrow", got)
	}
	// The arrow's head is at its end, drawn in the first color.
	if c := pixel(tt, 260, 180); !near(c, 239, 68, 68, 40) {
		t.Fatalf("the arrow's head is %v", c)
	}
}

func TestSelectionStaysInsideTheScreen(t *testing.T) {
	o, tt, _ := newTest(t, shotOf(300, 200, 1, color.RGBA{100, 100, 100, 255}))
	drag(tt, 280, 180, 380, 280)
	if o.Sel.MaxX() > 300 || o.Sel.MaxY() > 200 {
		t.Fatalf("the region %+v runs off the screen", o.Sel)
	}
	if o.Phase != Ready {
		t.Fatalf("phase %v after a drag past the edge", o.Phase)
	}
}

func TestANewRegionStartsItsShapesAfresh(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 50, 50, 250, 200)
	tt.Key(0, ui.KeyR)
	drag(tt, 80, 80, 180, 160)
	if len(o.Layer.Ats) != 1 {
		t.Fatalf("%d shapes in the first region", len(o.Layer.Ats))
	}
	// A region drawn outside the first takes its shapes with it.
	drag(tt, 400, 300, 600, 500)
	if o.Phase != Ready {
		t.Fatalf("phase %v after a second region", o.Phase)
	}
	if len(o.Layer.Ats) != 0 {
		t.Fatalf("the second region kept %d shapes", len(o.Layer.Ats))
	}
}

func TestEscapeDropsTheRegionsShapes(t *testing.T) {
	o, tt, _ := newTest(t, grey())
	drag(tt, 50, 50, 250, 200)
	tt.Key(0, ui.KeyR)
	drag(tt, 80, 80, 180, 160)
	tt.Key(0, ui.KeyEscape)
	if o.Phase != Aiming || o.Sel.W != 0 {
		t.Fatalf("the region stayed: %v %+v", o.Phase, o.Sel)
	}
	if len(o.Layer.Ats) != 0 {
		t.Fatalf("%d shapes outlived their region", len(o.Layer.Ats))
	}
}

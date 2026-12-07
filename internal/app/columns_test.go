package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"godraw/internal/doc"
	"godraw/internal/geo"
)

// newColumnsTest builds direction one's three-column workspace: the App's
// middle and right columns, without the board host's document column.
func newColumnsTest(t *testing.T) (*App, *ui.Tester, *testHost) {
	t.Helper()
	h := &testHost{}
	a := New(doc.New(), h)
	a.Columns = true
	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	return a, tt, h
}

func columnsBox(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok || box.W <= 0 || box.H <= 0 {
		t.Fatalf("%q has no visible geometry: %+v (found=%t)", label, box, ok)
	}
	return box
}

func near(t *testing.T, label string, got, want float32) {
	t.Helper()
	if d := got - want; d > 1 || d < -1 {
		t.Errorf("%s = %.2f, want %.2f DIPs", label, got, want)
	}
}

func TestColumnsLayoutGeometry(t *testing.T) {
	_, tt, _ := newColumnsTest(t)
	tools := columnsBox(t, tt, "白板工具行")
	near(t, "tools X", tools.X, 0)
	near(t, "tools Y", tools.Y, 0)
	near(t, "tools H", tools.H, 44)
	near(t, "tools W", tools.W, 1440-260)
	canvas := columnsBox(t, tt, "画布区")
	near(t, "canvas Y", canvas.Y, 44)
	near(t, "canvas H", canvas.H, 900-44-32)
	status := columnsBox(t, tt, "白板状态条")
	near(t, "status H", status.H, 32)
	near(t, "status Y", status.Y, 900-32)
	style := columnsBox(t, tt, "样式面板列")
	near(t, "style X", style.X, 1440-260)
	near(t, "style W", style.W, 260)
	near(t, "style H", style.H, 900)
	// The tool buttons sit in the top row, not the floating bottom toolbar.
	sel := columnsBox(t, tt, "Select — V")
	if sel.Y > 44 {
		t.Errorf("the select button is not in the tool row: %+v", sel)
	}
	undo := columnsBox(t, tt, "Undo — ⌘Z")
	if undo.Y < tools.Y || undo.Y+undo.H > tools.Y+tools.H {
		t.Errorf("undo is outside the tool row: %+v", undo)
	}
	// The original floating toolbars stay out of the columns.
	for _, label := range []string{"Minimap", "More", "Zoom out — ⌘-", "Keyboard shortcuts — ?"} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("the floating panel control %q still shows in Columns", label)
		}
	}
	for _, label := range []string{"描边", "线宽", "不透明度", "虚线", "填充"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the style column is missing %q", label)
		}
	}
	for _, label := range []string{"缩小", "放大", "适应", "0 形状", "100%", "Pages", "样式面板"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the status bar is missing %q", label)
		}
	}
	if tt.FramePending() {
		t.Error("the columns do not settle")
	}
}

// A narrow tool row expands; wrapped controls must keep their whole hit box.
func TestColumnsToolRowFlows(t *testing.T) {
	a := New(doc.New(), &testHost{})
	a.Columns = true
	tt := ui.NewTester(a.View, 700, 900)
	tt.Frame()
	tools := columnsBox(t, tt, "白板工具行")
	lock := columnsBox(t, tt, "Keep tool selected — Q")
	if tools.H <= 44 || lock.Y <= tools.Y+28 || lock.Y+lock.H > tools.Y+tools.H {
		t.Fatalf("the wrapped tool is not fully inside its row: %+v in %+v", lock, tools)
	}
	near(t, "canvas starts after the expanded row", columnsBox(t, tt, "画布区").Y, tools.Y+tools.H)
	tt.ClickAt(lock.X+lock.W/2, lock.Y+lock.H/2)
	if !a.ed.ToolLocked {
		t.Fatal("the wrapped tool cannot be clicked")
	}
}

func TestColumnsStyleColumnCollapses(t *testing.T) {
	a, tt, _ := newColumnsTest(t)
	toggle := columnsBox(t, tt, "样式面板")
	tt.ClickAt(toggle.X+toggle.W/2, toggle.Y+toggle.H/2)
	tt.Frame()
	if a.styleOpen {
		t.Fatal("the toggle did not close the style column")
	}
	if _, ok := tt.Find("样式面板列"); ok {
		t.Error("the style column still shows after the toggle")
	}
	canvas := columnsBox(t, tt, "画布区")
	near(t, "canvas takes the style column's room", canvas.W, 1440)
	toggle = columnsBox(t, tt, "样式面板")
	tt.ClickAt(toggle.X+toggle.W/2, toggle.Y+toggle.H/2)
	tt.Frame()
	if !a.styleOpen {
		t.Fatal("the toggle did not bring the style column back")
	}
	near(t, "style W back", columnsBox(t, tt, "样式面板列").W, 260)
}

func TestColumnsCanvasTakesTheInset(t *testing.T) {
	a, tt, _ := newColumnsTest(t)
	e := a.Editor()
	tt.Key(0, ui.KeyR)
	drag(tt, 200, 200, 400, 320)
	if len(e.Doc.Shapes) != 1 {
		t.Fatalf("%d shapes after the drag", len(e.Doc.Shapes))
	}
	s := e.Doc.Shapes[e.Selection()[0]]
	// The canvas starts 44 DIPs down, under the tool row.
	if s.X != 200 || s.Y != 156 || s.W != 200 || s.H != 120 {
		t.Errorf("rectangle at %v,%v %vx%v, want 200,156 200x120", s.X, s.Y, s.W, s.H)
	}
	if _, ok := tt.Find("1 形状"); !ok {
		t.Error("the status bar's shape count did not update")
	}
}

func TestColumnsDropTakesTheCanvasOrigin(t *testing.T) {
	a, tt, h := newColumnsTest(t)
	e := a.Editor()
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	img.Set(5, 5, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "x.png")
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	a.DropFiles([]string{path}, 400, 300)
	deadline := time.Now().Add(2 * time.Second)
	for len(e.Doc.Assets) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		h.pump()
		tt.Frame()
	}
	if len(e.Doc.Shapes) != 1 {
		t.Fatalf("%d shapes after the drop", len(e.Doc.Shapes))
	}
	var s *doc.Shape
	for _, v := range e.Doc.Shapes {
		s = v
	}
	// The window point (400,300) is the canvas point (400,256).
	want := e.ToPage(geo.V(400, 256))
	if d := s.X + s.W/2 - want.X; d > 1 || d < -1 {
		t.Errorf("image X center %v, want %v", s.X+s.W/2, want.X)
	}
	if d := s.Y + s.H/2 - want.Y; d > 1 || d < -1 {
		t.Errorf("image Y center %v, want %v", s.Y+s.H/2, want.Y)
	}
}

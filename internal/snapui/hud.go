package snapui

import (
	"fmt"
	"math"
	"sync"

	"github.com/egoist/mygo/ui"

	"godraw/internal/assets"
	"godraw/internal/geo"
	"godraw/internal/snap"
)

// hudHeight is the height of the tools' panel, in DIPs.
const hudHeight = 76.0

// hudAt returns where the tools' panel goes: under the region when it fits
// there, else over it, and never off the screen.
func (o *Overlay) hudAt() (x, y float32) {
	w, h := o.windowSize()
	// The region is in the shot's DIPs, the panel in the window's.
	sel := geo.Box{X: o.Sel.X - o.off.X, Y: o.Sel.Y - o.off.Y, W: o.Sel.W, H: o.Sel.H}
	x = float32(sel.X + (sel.W-hudWidth)/2)
	y = float32(sel.MaxY() + 10)
	if float64(y)+hudHeight > h {
		y = float32(sel.Y - hudHeight - 10)
	}
	if y < 8 {
		y = float32(math.Min(h-hudHeight-8, sel.MaxY()-hudHeight-10))
	}
	if y < 8 {
		y = 8
	}
	if x < 8 {
		x = 8
	}
	if maxX := float32(w) - hudWidth - 8; x > maxX {
		x = maxX
	}
	return x, y
}

// hud builds the tools' panel: what draws, how, and what ends the capture.
func (o *Overlay) hud(c *ui.Context) {
	if o.Phase != Ready {
		o.hint(c)
		return
	}
	x, y := o.hudAt()
	panel := ui.Column(c.Key("hud")).Absolute().Left(x).Top(y).Width(hudWidth).Padding(6).Gap(5)
	panel = panelStyle(c, panel)
	panel.Children(func() {
		ui.Row(c.Key("hud-tools")).Gap(2).AlignItems(ui.Center).Children(func() { o.toolRow(c) })
		ui.Row(c.Key("hud-styles")).Gap(2).AlignItems(ui.Center).Children(func() { o.styleRow(c) })
	})
	o.toast(c)
}

// hint tells what to do before a region is chosen.
func (o *Overlay) hint(c *ui.Context) {
	w, h := o.Shot.DIP()
	ui.Box(c.Key("hint")).Absolute().Left(float32(w)/2 - 200).Top(float32(h) - 96).Width(400).Height(30).
		Center().Radius(8).Background(ui.RGBA(0, 0, 0, 0.55)).Children(func() {
		ui.Text(c, "拖动选择区域 · Enter 复制全屏 · Esc 取消").FontSize(13).TextColor(ui.RGBA(255, 255, 255, 0.92))
	})
	o.toast(c)
}

// toast shows what went wrong, over everything else.
func (o *Overlay) toast(c *ui.Context) {
	if o.Toast == "" {
		return
	}
	ui.Box(c.Key("toast")).Absolute().Left(24).Top(24).Height(32).Padding(0, 12).Radius(8).
		Center().Background(c.Theme().Danger).Children(func() {
		ui.Text(c, o.Toast).FontSize(13).TextColor(c.Theme().AccentText)
	})
}

// toolRow is the row of tools, of undo and redo, and of what ends the capture.
func (o *Overlay) toolRow(c *ui.Context) {
	tools := []struct {
		tool snap.Tool
		icon string
		tip  string
	}{
		{snap.ToolNone, "mouse-pointer-2", "选择 / 移动选区 — V"},
		{snap.ToolRect, "square", "矩形 — R"},
		{snap.ToolEllipse, "circle", "圆形 — O"},
		{snap.ToolArrow, "arrow-up-right", "箭头 — A"},
		{snap.ToolPen, "pencil", "画笔 — P"},
		{snap.ToolText, "type", "文字 — T"},
		{snap.ToolMosaic, "grid-3x3", "马赛克 — M"},
	}
	for _, tool := range tools {
		name := tool.icon
		b := hudButton(c, "tool-"+tool.tool.String(), tool.tip, o.Layer.Style.Tool == tool.tool, func() {
			iconIn(c, name)
		})
		chosen := tool.tool
		b.OnClick(func() { o.pickTool(chosen) })
	}
	separator(c)
	if b := hudButton(c, "undo", "撤回 — ⌘Z", false, func() { iconIn(c, "undo-2") }); true {
		b.Disabled(!o.Layer.CanUndo())
		b.OnClick(o.undo)
	}
	if b := hudButton(c, "redo", "重做 — ⇧⌘Z", false, func() { iconIn(c, "redo-2") }); true {
		b.Disabled(!o.Layer.CanRedo())
		b.OnClick(o.redo)
	}
	ui.Box(c).Grow(1).Basis(0)
	if b := hudButton(c, "cancel", "取消 — Esc", false, func() { iconIn(c, "x") }); true {
		b.OnClick(o.close)
	}
	if b := hudButton(c, "done", "复制到剪贴板 — Enter", true, func() { iconIn(c, "check") }); true {
		b.OnClick(o.finish)
	}
}

// styleRow is the row of colors, widths, and the choices the tool takes.
func (o *Overlay) styleRow(c *ui.Context) {
	style := &o.Layer.Style
	for i, col := range snap.Swatches {
		chosen := col
		dot := ui.RGBA(col.R, col.G, col.B, 1)
		white := col.R == 255 && col.G == 255 && col.B == 255
		tip := fmt.Sprintf("颜色 %d", i+1)
		swatch := ui.ButtonBase(c.Key(fmt.Sprint("swatch", i))).Size(22, 22).Radius(11).Center().Label(tip).Tooltip(tip)
		if style.Color == col {
			swatch.Border(2, c.Theme().Text)
		}
		swatch.Children(func() {
			box := ui.Box(c).Size(14, 14).Radius(7).Background(dot)
			if white {
				box.Border(1, c.Theme().Border)
			}
		})
		swatch.OnClick(func() { style.Color = chosen })
	}
	separator(c)
	for i, width := range snap.Widths {
		size := float32(4) + float32(i)*2.6
		w := width
		tip := fmt.Sprintf("笔触宽度 %d", i+1)
		b := ui.ButtonBase(c.Key(fmt.Sprint("width", i))).Size(24, 24).Radius(6).Center().Label(tip).Tooltip(tip)
		if style.Width == width {
			b.Background(c.Theme().SurfacePressed)
		}
		b.Children(func() {
			ui.Box(c).Size(size, size).Radius(size / 2).Background(c.Theme().Text)
		})
		b.OnClick(func() { style.Width = w })
	}
	switch style.Tool {
	case snap.ToolArrow:
		separator(c)
		tips := []string{"直线箭头", "曲线箭头", "粗线箭头", "尖尾箭头"}
		for kind := snap.ArrowLine; kind <= snap.ArrowTaper; kind++ {
			k := kind
			b := hudButton(c, fmt.Sprint("arrow", int(k)), tips[int(k)], style.Arrow == k, func() {
				ui.Box(c).Size(17, 17).Draw(func(p *ui.Painter, r ui.Rect) {
					drawArrowGlyph(p, k, r, c.Theme().Text)
				})
			})
			b.OnClick(func() { style.Arrow = k })
		}
	case snap.ToolMosaic:
		separator(c)
		tips := []string{"涂抹马赛克", "矩形马赛克"}
		for _, shape := range []snap.MosaicShape{snap.MosaicBrush, snap.MosaicRect} {
			s := shape
			b := hudButton(c, fmt.Sprint("mosaic", int(s)), tips[int(s)], style.Mosaic == s, func() {
				ui.Box(c).Size(17, 17).Draw(func(p *ui.Painter, r ui.Rect) {
					drawMosaicGlyph(p, s == snap.MosaicBrush, r, c.Theme().Text)
				})
			})
			b.OnClick(func() { style.Mosaic = s })
		}
		if b := hudButton(c, "pattern", "图案打码（可与涂抹 / 矩形叠加）", style.Pattern, func() {
			ui.Box(c).Size(17, 17).Draw(func(p *ui.Painter, r ui.Rect) {
				drawPatternGlyph(p, r, c.Theme().Text)
			})
		}); true {
			b.OnClick(func() { style.Pattern = !style.Pattern })
		}
	case snap.ToolText:
		separator(c)
		if b := hudButton(c, "text-fill", "文字填充样式（底色 + 反白）", style.Fill, func() {
			ui.Box(c).Size(17, 17).Draw(func(p *ui.Painter, r ui.Rect) {
				drawTextFillGlyph(p, style.Fill, r, c.Theme().Text)
			})
		}); true {
			b.OnClick(func() { style.Fill = !style.Fill })
		}
	}
}

// hudButton builds a square button of the tools' panel, its content added
// inside it.
func hudButton(c *ui.Context, key, tip string, active bool, content func()) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Size(30, 30).Radius(7).Center().Label(tip).Tooltip(tip)
	switch {
	case active:
		b.Background(t.Accent).TextColor(t.AccentText)
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	if content != nil {
		b.Children(content)
	}
	return b
}

// separator puts a line between groups of buttons.
func separator(c *ui.Context) {
	ui.Box(c).Size(1, 20).Margin(3, 4).Background(c.Theme().Border)
}

// panelStyle gives an element the look of a floating panel.
func panelStyle(c *ui.Context, e ui.Element) ui.Element {
	t := c.Theme()
	shadow := ui.RGBA(0, 0, 0, 0.16)
	if t.Dark {
		shadow = ui.RGBA(0, 0, 0, 0.55)
	}
	return e.Radius(10).Background(t.Surface).Border(1, t.Border.Alpha(0.5)).Shadow(0, 2, 12, 0, shadow)
}

var (
	iconMu    sync.Mutex
	iconCache = map[string]*ui.SVG{}
)

// iconOf returns an icon of the app's set, nil when there is none.
func iconOf(name string) *ui.SVG {
	iconMu.Lock()
	defer iconMu.Unlock()
	if s, ok := iconCache[name]; ok {
		return s
	}
	data, err := assets.Icons.ReadFile("icons/" + name + ".svg")
	if err != nil {
		return nil
	}
	s := ui.MustParseSVG(data)
	iconCache[name] = s
	return s
}

// iconIn adds an icon of the app's set to the element being built.
func iconIn(c *ui.Context, name string) {
	if s := iconOf(name); s != nil {
		ui.Icon(c, s).Size(17, 17)
	}
}

// drawArrowGlyph draws the four arrows a screenshot's arrows take.
func drawArrowGlyph(p *ui.Painter, kind snap.ArrowKind, r ui.Rect, col ui.Color) {
	x0, y0 := r.X+2, r.Y+r.H-4
	x1, y1 := r.X+r.W-2, r.Y+4
	switch kind {
	case snap.ArrowCurve:
		p.StrokePath((&ui.Path{}).MoveTo(x0, y0).QuadTo(x0+r.W*0.12, r.Y+1, x1, y1), 2, col)
	case snap.ArrowBold:
		p.StrokePath((&ui.Path{}).MoveTo(x0, y0).LineTo(x1, y1), 3.6, col)
	case snap.ArrowTaper:
		p.FillPath((&ui.Path{}).MoveTo(x0, y0).LineTo(r.X+r.W*0.55, r.Y+r.H*0.38).
			LineTo(r.X+r.W*0.45, r.Y+r.H*0.48).LineTo(r.X+2.5, r.Y+r.H-5).Close(), col)
		p.FillPath((&ui.Path{}).MoveTo(x1, y1).LineTo(r.X+r.W*0.42, r.Y+r.H*0.72).
			LineTo(r.X+r.W*0.6, r.Y+r.H*0.52).Close(), col)
		return
	default:
		p.StrokePath((&ui.Path{}).MoveTo(x0, y0).LineTo(x1, y1), 2, col)
	}
	p.StrokePath((&ui.Path{}).MoveTo(r.X+r.W-7, y1).LineTo(x1, y1).LineTo(x1, y1+7), 2, col)
}

// drawMosaicGlyph draws a mosaic's brush or its rectangle.
func drawMosaicGlyph(p *ui.Painter, brush bool, r ui.Rect, col ui.Color) {
	if brush {
		for i := 0; i < 3; i++ {
			box := ui.Rect{X: r.X + float32(i)*5, Y: r.Y + float32(i)*5, W: 6, H: 6}
			p.Fill(box, col.Alpha(1-float32(i)*0.22), 1)
		}
		return
	}
	p.StrokePath((&ui.Path{}).MoveTo(r.X+2, r.Y+2).LineTo(r.X+r.W-2, r.Y+2).
		LineTo(r.X+r.W-2, r.Y+r.H-2).LineTo(r.X+2, r.Y+r.H-2).Close(), 1.6, col)
	for _, q := range [2][2]float32{{0.3, 0.3}, {0.64, 0.64}} {
		p.Fill(ui.Rect{X: r.X + r.W*q[0], Y: r.Y + r.H*q[1], W: 4, H: 4}, col, 1)
	}
}

// drawPatternGlyph draws a mosaic's pattern: stripes of two tones.
func drawPatternGlyph(p *ui.Painter, r ui.Rect, col ui.Color) {
	for i := 0; i < 4; i++ {
		x := r.X + float32(i)*4
		p.StrokePath((&ui.Path{}).MoveTo(x, r.Y+r.H-1).LineTo(x+float32(11), r.Y+3), 1.6, col)
	}
}

// drawTextFillGlyph draws text with the chip that makes it stand out.
func drawTextFillGlyph(p *ui.Painter, fill bool, r ui.Rect, col ui.Color) {
	box := ui.Rect{X: r.X + 1, Y: r.Y + 3, W: r.W - 2, H: r.H - 6}
	if fill {
		p.Fill(box, col, 2)
		p.Text(box.X+3, box.Y+2, "A", 11, ui.RGBA(255, 255, 255, 1))
		return
	}
	p.Stroke(box, col.Alpha(0.65), 2, 1)
	p.Text(box.X+3, box.Y+2, "A", 11, col)
}

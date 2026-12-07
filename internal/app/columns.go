package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// Direction one · three-column workspace, the layout the user approved in
// docs/design/whiteboard-embed/direction-approved.md (design-demos/dir-1.html):
// the board host draws the 220 document column, and the App draws the middle
// column (tool row, canvas, 32 status bar) and the collapsible 260 style column.
// The floating panels of the plain window stay out of it.

// columnPalette holds the product tokens direction one shares with the
// workbench: white paper, #eaecf0 lines, #f9fafb heads, 11–12 point labels.
type columnPalette struct {
	paper, side, head, line ui.Color
	muted, hover            ui.Color
}

func columnColors(t *ui.Theme) columnPalette {
	if t.Dark {
		return columnPalette{
			paper: t.Background, side: t.Surface, head: t.Surface, line: t.Border,
			muted: t.TextMuted, hover: t.SurfaceHover,
		}
	}
	return columnPalette{
		paper: ui.RGB(255, 255, 255), side: ui.RGB(252, 252, 253), head: ui.RGB(249, 250, 251),
		line: ui.RGB(234, 236, 240), muted: ui.RGB(102, 112, 133), hover: ui.RGB(242, 244, 247),
	}
}

// columnsView builds the middle and right columns of direction one.
func (a *App) columnsView(c *ui.Context) {
	e := a.ed
	ui.Row(c).Grow(1).FillHeight().MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).Label("白板三栏工作区").Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Label("白板中栏").Children(func() {
			if !e.FocusMode {
				a.toolsRow(c)
			}
			ui.Box(c.Key("canvas-box")).Grow(1).MinHeight(0).Clip().Label("画布区").Children(func() {
				a.canvas(c)
				a.textEditor(c)
				if !e.FocusMode && a.minimap {
					ui.Box(c).Absolute().Left(12).Bottom(12).Children(func() { a.minimapView(c) })
				}
			})
			if !e.FocusMode {
				a.statusBar(c)
			}
		})
		if a.styleOpen && !e.FocusMode {
			a.stylePanel(c)
		}
	})
}

// The tools stay in flow so a wrapped row expands rather than hiding buttons.
func (a *App) toolsRow(c *ui.Context) {
	p := columnColors(c.Theme())
	e := a.ed
	ui.Row(c.Key("tools-row")).MinHeight(44).Shrink(0).Wrap().Label("白板工具行").
		Padding(4, 10).Gap(3).AlignItems(ui.Center).AlignContent(ui.Center).
		Background(p.paper).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		a.toolButton(c, "undo", "undo-2", "Undo — ⌘Z", false).Disabled(!e.CanUndo()).OnClick(func() { e.Undo(); a.refocus(c) })
		a.toolButton(c, "redo", "redo-2", "Redo — ⇧⌘Z", false).Disabled(!e.CanRedo()).OnClick(func() { e.Redo(); a.refocus(c) })
		ui.Box(c).Size(1, 20).Margin(0, 3).Background(p.line)
		a.toolButtons(c)
	})
}

// statusBar is the 32 DIP strip under the canvas: zoom, the shape count,
// the pages popover and the style column's toggle.
func (a *App) statusBar(c *ui.Context) {
	e := a.ed
	p := columnColors(c.Theme())
	ui.Row(c.Key("status-bar")).Height(32).Shrink(0).Label("白板状态条").
		Padding(0, 12).Gap(10).AlignItems(ui.Center).
		Background(p.head).BorderWidth(1, 0, 0, 0).BorderColor(p.line).Children(func() {
		a.statusZoom(c, "status-zoom-out", "minus", "缩小", func() { e.ZoomOut(); a.refocus(c) })
		reset := ui.ButtonBase(c.Key("status-zoom-reset")).Height(22).Padding(0, 5).Radius(5).Center().
			Label("重置缩放").Tooltip("重置为 100%")
		if reset.Hovered() {
			reset.Background(p.hover)
		}
		reset.Children(func() {
			ui.Text(c, fmt.Sprintf("%d%%", int(math.Round(e.Cam().Z*100)))).FontSize(11).TextColor(p.muted).SingleLine()
		})
		reset.OnClick(func() { e.ResetZoom(); a.refocus(c) })
		a.statusZoom(c, "status-zoom-in", "plus", "放大", func() { e.ZoomIn(); a.refocus(c) })
		fit := ui.ButtonBase(c.Key("status-zoom-fit")).Height(22).Padding(0, 8).Radius(5).Center().
			Label("适应").Tooltip("Zoom to fit — ⇧1").Background(p.paper).Border(1, p.line)
		if fit.Hovered() {
			fit.Background(p.hover)
		}
		fit.Children(func() { ui.Text(c, "适应").FontSize(11).TextColor(p.muted) })
		fit.OnClick(func() { e.ZoomToFit(); a.refocus(c) })
		ui.Spacer(c).Grow(1)
		ui.Text(c, fmt.Sprintf("%d 形状", len(e.Doc.Shapes))).FontSize(11).TextColor(p.muted).SingleLine()
		a.pagesButton(c, 24)
		toggle := ui.ButtonBase(c.Key("style-toggle")).Height(22).Padding(0, 8).Radius(5).Center().
			Label("样式面板").Tooltip("收起或展开样式面板").Background(p.paper).Border(1, p.line)
		if toggle.Hovered() {
			toggle.Background(p.hover)
		}
		toggle.Children(func() { ui.Text(c, "样式面板").FontSize(11).TextColor(p.muted) })
		toggle.OnClick(func() { a.styleOpen = !a.styleOpen })
		a.toolButton(c, "board-more", "ellipsis", "更多白板操作", false).Size(24, 24).PopoverMenuButton(a.moreMenu)
	})
}

// statusZoom is one 22 DIP zoom button of the status bar.
func (a *App) statusZoom(c *ui.Context, key, glyph, label string, fn func()) {
	p := columnColors(c.Theme())
	b := ui.ButtonBase(c.Key(key)).Size(22, 22).Radius(5).Center().Label(label).Tooltip(label).
		Background(p.paper).Border(1, p.line)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() { ui.Icon(c, icon(glyph)).Size(12, 12).TextColor(p.muted) })
	b.OnClick(fn)
}

// styleColumn hosts the same context-sensitive controls as the plain editor.
func (a *App) styleColumn(c *ui.Context, body func()) {
	p := columnColors(c.Theme())
	ui.Column(c.Key("style-column")).Width(260).Shrink(0).Label("样式面板列").
		Background(p.side).BorderWidth(0, 0, 0, 1).BorderColor(p.line).Children(func() {
		ui.Row(c).Height(44).Shrink(0).Padding(0, 12).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			ui.Text(c, "样式").FontSize(12).FontWeight(500).TextColor(p.muted)
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Padding(12).Gap(12).Children(body)
		})
	})
}

// styleSection is one heading and its rows in the style column.
func (a *App) styleSection(c *ui.Context, title string, body func()) {
	p := columnColors(c.Theme())
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(p.muted)
		body()
	})
}

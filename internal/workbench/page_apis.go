package workbench

import "github.com/egoist/mygo/ui"

const folderPaneWidth = apiSidebarWidth
const apiSeparatorLabel = "调整请求与响应高度，方向键调整"

func (a *App) apisPage(c *ui.Context) {
	p := apiColors(c.Theme())
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Label("接口页面").Children(func() {
		ui.Row(c).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Label("接口工作区").Children(func() {
			a.apiSidebar(c, p)
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Background(p.paper).TextColor(p.ink).
				FontSize(apiFontBody).Label("接口编辑区").Children(func() {
				tab := a.ActiveTab()
				if tab == nil {
					a.apiEmptyState(c)
					return
				}
				a.tabStrip(c)
				// Breadcrumb and address are fixed siblings, never part of the split.
				ui.Column(c.Key(tab)).FillWidth().Shrink(0).Children(func() {
					a.requestMeta(c, tab)
					a.requestLine(c, tab)
					if tab.err != "" {
						ui.Text(c.Key("request-error"), tab.err).Label("请求错误").Role(ui.RoleAlert).
							FontSize(apiFontSmall).TextColor(p.danger).Padding(6, apiContentX(c)).Shrink(0)
					}
				})
				a.requestResponseSplit(c, tab)
			})
		})
		a.apiStatusBar(c, p)
	})
	a.folderDialogs(c)
	a.requestDialogs(c)
	a.closeTabDialogs(c)
	a.commandDialog(c)
}

func apiContentX(c *ui.Context) float32 {
	w, _ := c.Size()
	if w <= 1180 {
		return 14
	}
	return 20
}

// apiSidebar mirrors .api-sidebar: 44 header, 32 search, 32 rows, 26 footer.
func (a *App) apiSidebar(c *ui.Context, p apiPalette) {
	ui.Column(c).Width(apiSidebarWidth).Shrink(0).MinHeight(0).Label("接口目录栏").
		Background(p.sidebar).TextColor(p.ink).BorderEndWidth(1).BorderColor(p.line).Children(func() {
		ui.Row(c).Height(apiHeaderHeight).Shrink(0).Padding(0, 12, 0, 16).Gap(2).
			AlignItems(ui.Center).Children(func() {
			ui.Text(c, "接口管理").SingleLine().FontSize(apiFontBody).FontWeight(600).Grow(1)
			a.apiIconButton(c, "api-collapse", "折叠全部目录", iconCollapse, a.collapseAll)
			a.apiIconButton(c, "api-new-folder", "新建目录", iconPlus, func() {
				a.folderOpen, a.folderID, a.folderName, a.dialogErr = true, "", "", ""
				// The header entry always starts at the root; selecting a
				// folder must not change where a new one lands.
				a.folderParent, a.folderScope = "", ""
				a.folderParentOpen = false
			})
		})
		ui.Row(c).Shrink(0).Padding(0, 12, 8).Children(func() {
			ui.SearchField(c, &a.treeSearch).Height(apiControl).FillWidth().
				Placeholder("搜索接口、目录或 URL").Label("搜索接口、方法或路径")
		})
		a.rootDropTarget(c, p)
		a.folderTree(c)
		ui.Row(c).Height(apiStatusHeight).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(p.line).Children(func() {
			ui.Textf(c, "%d 个接口", a.requestCount()).FontSize(apiFontSmall).TextColor(p.faint).Grow(1)
		})
	})
}

// apiEmptyState invites the first request when no tab is open.
func (a *App) apiEmptyState(c *ui.Context) {
	p := apiColors(c.Theme())
	ui.Column(c.Key("api-empty")).Fill().MinHeight(0).Center().Gap(14).Children(func() {
		ui.Box(c).Size(64, 64).Radius(16).Background(ui.RGB(238, 242, 255)).Center().Children(func() {
			ui.Icon(c, iconPlug).Size(28, 28).TextColor(p.primary)
		})
		ui.Text(c, "开始调试你的 API").FontSize(17).FontWeight(600).TextColor(p.ink)
		ui.Text(c, "从左侧目录打开接口，或创建一个新的请求").FontSize(apiFontBody).TextColor(p.faint)
		apiPrimary(c, "api-empty-new", "新建接口", p).Width(120).Children(func() {
			ui.Icon(c, iconPlus).Size(14, 14).TextColor(ui.RGB(255, 255, 255))
			ui.Text(c, "新建接口").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
		}).OnClick(func() { a.addRequest() })
	})
}

// rootDropTarget is the virtual root above the tree: a folder dropped here
// moves back to the top level.
func (a *App) rootDropTarget(c *ui.Context, p apiPalette) {
	ui.Row(c).Shrink(0).Padding(0, 12, 8).Children(func() {
		row := ui.Row(c.Key("root-drop")).FillWidth().Height(32).Padding(2, 8).Gap(6).
			AlignItems(ui.Center).Radius(6).Label("根目录拖放区")
		dash := p.line
		if _, ok := ui.DragOver[treeDrag](row); ok {
			row.Background(p.selected)
			dash = p.primary
		}
		row.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			// A dashed frame marks the drop area, as the original product does.
			for x := r.X + 4; x < r.X+r.W-4; x += 8 {
				painter.Fill(ui.Rect{X: x, Y: r.Y, W: 4, H: 1}, dash, 0)
				painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - 1, W: 4, H: 1}, dash, 0)
			}
			for y := r.Y + 4; y < r.Y+r.H-4; y += 8 {
				painter.Fill(ui.Rect{X: r.X, Y: y, W: 1, H: 4}, dash, 0)
				painter.Fill(ui.Rect{X: r.X + r.W - 1, Y: y, W: 1, H: 4}, dash, 0)
			}
		})
		row.Children(func() {
			ui.Icon(c, iconFolder).Size(14, 14).TextColor(p.faint).Shrink(0)
			ui.Text(c, "根目录").SingleLine().FontSize(apiFontBody).TextColor(p.muted).Shrink(0)
			ui.Spacer(c).Grow(1)
			ui.Text(c, "接口 / 目录可拖到此处").SingleLine().FontSize(apiFontSmall).TextColor(p.faint).Shrink(0)
		})
		if drag, ok := ui.Drop[treeDrag](row); ok {
			a.moveDrag, a.moveTarget = drag.Key, "root"
		}
	})
}

func (a *App) apiIconButton(c *ui.Context, key, label string, icon *ui.SVG, action func()) {
	p := apiColors(c.Theme())
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Width(26).Height(26).Radius(4).
		Background(ui.Transparent).Border(1, ui.Transparent).TextColor(p.muted)
	if b.Pressed() {
		b.Background(blendColor(p.selected, ui.RGB(0, 0, 0), .12)).TextColor(p.primary)
	} else if b.Hovered() {
		b.Background(p.selected).TextColor(p.primary)
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14).TextColor(p.muted) })
	b.OnClick(action)
}

// apiStatusBar mirrors .connection-status: 26 DIP, 11 point text, true state only.
func (a *App) apiStatusBar(c *ui.Context, p apiPalette) {
	state := "已保存"
	if a.saveErr != "" {
		state = "保存失败"
	} else if a.dirty {
		state = "未保存"
	}
	ui.Row(c).Height(apiStatusHeight).Shrink(0).FillWidth().Padding(0, 12).Gap(20).
		AlignItems(ui.Center).Background(p.sidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.line).
		Label("工作区状态栏").Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
			dot := p.success
			if a.saveErr != "" {
				dot = p.danger
			} else if a.dirty {
				dot = p.warn
			}
			ui.Box(c).Size(6, 6).Radius(3).Background(dot)
			ui.Text(c, "本地工作区 · "+state).SingleLine().FontSize(apiFontSmall).TextColor(p.faint)
		})
		ui.Text(c, "UTF-8").FontSize(apiFontSmall).TextColor(p.faint)
		ui.Text(c, "⌘S 保存").FontSize(apiFontSmall).TextColor(p.faint)
	})
}

// The separator is a 44 DIP hit area that draws only a hairline and a small grip,
// as the original product does. The App keeps Handles, a percentage and a flag.
func (a *App) requestResponseSplit(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	ui.Column(c.Key("api-request-response-split")).Grow(1).MinWidth(0).MinHeight(0).
		Bind(&a.editorSplit).Label("请求响应分隔区").Children(func() {
		share := min(max(a.editorPercent, 20), 80) / 100
		ui.Column(c.Key("request-pane")).Basis(0).Grow(share).Shrink(1).MinHeight(0).MinWidth(0).Clip().
			Children(func() { a.requestEditor(c, tab) })
		grip := ui.Row(c.Key("api-request-response-separator")).Height(44).Shrink(0).FillWidth().
			Focusable().Role(ui.RoleSplitter).Orientation(ui.Horizontal).Bind(&a.editorGrip).
			Label(apiSeparatorLabel).Range(20, 80, float64(a.editorPercent)).Step(4).
			Cursor(ui.CursorResizeNS).Center()
		_, dy, held := grip.Dragged()
		a.editorDragging = held
		set := func(value float32) {
			value = min(max(value, 20), 80)
			if value != a.editorPercent {
				a.editorPercent = value
				grip.SetChanged()
			}
		}
		if held {
			grip.Focus()
			if room := a.editorSplit.Bounds(c).H - 44; room > 0 && dy != 0 {
				set(a.editorPercent + dy*100/room)
			}
		}
		if grip.Shortcut(0, ui.KeyUp) {
			set(a.editorPercent - 4)
		}
		if grip.Shortcut(0, ui.KeyDown) {
			set(a.editorPercent + 4)
		}
		if grip.Shortcut(0, ui.KeyHome) {
			set(20)
		}
		if grip.Shortcut(0, ui.KeyEnd) {
			set(80)
		}
		color := p.line
		if held || grip.Hovered() {
			color = p.primary
		}
		grip.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H/2, W: r.W, H: 1}, p.line, 0)
			painter.Fill(ui.Rect{X: r.X + r.W/2 - 12, Y: r.Y + r.H/2 - 2, W: 24, H: 4}, color, 2)
		})
		ui.Column(c.Key("response-pane")).Basis(0).Grow(1 - share).Shrink(1).MinHeight(0).MinWidth(0).Clip().
			Children(func() { a.responsePanel(c, tab) })
	})
}

func (a *App) requestCount() int {
	count := len(a.project.Requests)
	for _, folder := range a.project.Folders {
		count += len(folder.Requests)
	}
	return count
}

// tabStrip mirrors .request-tabs: 38 DIP, 10 point method, 13 point name.
func (a *App) tabStrip(c *ui.Context) {
	p := apiColors(c.Theme())
	// A click lands after the strip is built, so the choice outlives the frame.
	if a.closeRequest > 0 {
		index := a.closeRequest - 1
		a.closeRequest = 0
		a.closeTab(index)
	}
	ui.ScrollHorizontal(c.Key("open-request-scroll")).Height(apiTabHeight).Shrink(0).FillWidth().MinWidth(0).
		Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		if len(a.tabs) == 0 {
			ui.Text(c, "没有打开的接口").FontSize(apiFontSmall).TextColor(p.faint).Padding(10, 20)
			return
		}
		parts := ui.TabsBase(c.Key("open-request-tabs"), &a.activeTab, len(a.tabs))
		parts.List.Height(apiTabHeight).Shrink(0).Label("打开的接口").Children(func() {
			for i, tab := range a.tabs {
				label := tab.request.Name
				if label == "" {
					label = "未命名接口"
				}
				// AntD's editable card: the close icon lives inside the card, right
				// after the label, and the card hugs its content.
				active := i == a.activeTab
				card := ui.Row(c.Key(tab)).Shrink(0).Height(apiTabHeight).Padding(0, 6).Gap(6).
					AlignItems(ui.Center).BorderEndWidth(1).BorderColor(p.line)
				if active {
					card.Background(p.paper)
				} else {
					card.Background(p.head)
				}
				card.DrawOver(func(painter *ui.Painter, r ui.Rect) {
					if active {
						painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 2}, p.primary, 0)
					}
				})
				card.Children(func() {
					item := parts.Tab(i).Label(label).Height(apiTabHeight).Shrink(0).PaddingX(4).
						Gap(6).AlignItems(ui.Center).Background(ui.Transparent).BorderWidth(0)
					item.Children(func() {
						apiMethodBadge(c, tab.request.Method, active)
						name := ui.Text(c, label).SingleLine().FontSize(apiFontBody).MaxWidth(180)
						if tab.dirty {
							// Unsaved drafts turn their tab red until saved.
							name.TextColor(p.danger)
						}
					})
					// A Tab is an accessibility leaf: the close action is its sibling,
					// still inside the same card.
					close := ui.ButtonBase(c.Key("close-request")).Label("关闭 "+label).
						Width(24).Height(24).Radius(4).Background(ui.Transparent).
						Border(1, ui.Transparent).TextColor(p.faint)
					if close.Hovered() {
						close.Background(p.badge).TextColor(p.ink)
					}
					close.Children(func() { ui.Text(c, "×").FontSize(12).TextAlign(ui.Center) })
					close.OnClick(func() {
						if tab.dirty {
							a.confirmCloseTab = i + 1
							return
						}
						a.closeRequest = i + 1
					})
				})
			}
		})
	})
}

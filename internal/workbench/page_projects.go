package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// GridView has fixed-height rows. Long names are ellipsized with their full
// value in a tooltip so the metrics and 44 DIP actions never collapse.
const projectCardHeight = 184

// projectsPage is the approved project library inside direction A's shell.
func (a *App) projectsPage(c *ui.Context) {
	width, _ := c.Size()
	padding, top, gap := float32(32), float32(28), float32(24)
	if width <= 1100 {
		padding, top, gap = 24, 24, 20
	}
	ui.Column(c.Key("project-library")).Grow(1).FillWidth().MinHeight(0).
		Label("项目管理页面").Padding(top, padding).Gap(gap).Children(func() {
		a.projectsHeader(c)
		a.projectsSearch(c)
		a.projectsNotices(c)
		a.projectsList(c)
	})

	wasOpen := a.newOpen || a.renameOpen || a.deleteOpen
	a.projectDialogs(c)
	if wasOpen && !a.newOpen && !a.renameOpen && !a.deleteOpen {
		a.dialogErr = ""
		a.projectRestore = true
	}
	a.restoreProjectFocus(c)
}

func (a *App) projectsHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Shrink(0).Label("项目操作栏").AlignItems(ui.Center).Gap(20).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "项目管理").FontSize(27).Bold()
			ui.Text(c, "选择一个项目，继续你的 API 工作。").FontSize(14).
				TextColor(projectMuted(t))
		})
		ui.Spacer(c).Grow(1)
		projectPrimaryButton(c.Key("project-new"), "新建项目").Label("新建项目按钮").
			Bind(&a.projectNew).Disabled(a.projectBusy || a.loadErr != "").OnClick(func() {
			a.projectReturn, a.projectRestore = "new", false
			a.newOpen, a.newName, a.dialogErr = true, "", ""
		})
	})
}

func (a *App) projectsSearch(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Shrink(0).Label("项目搜索栏").AlignItems(ui.Center).Gap(14).Children(func() {
		// SearchField's internal editor stays line-height in v0.10.0. The
		// native Search input gives the actual editable surface a 44 DIP target.
		ui.TextInput(c.Key("project-search"), &a.search).Search().Width(320).Height(44).
			Label("搜索项目").Placeholder("搜索项目名称").Bind(&a.projectSearch)
		if strings.TrimSpace(a.search) != "" {
			ui.Button(c.Key("project-clear"), "清除搜索").Height(44).OnClick(func() {
				a.search = ""
				a.projectSearch.Focus(c)
			})
		}
		ui.Textf(c, "%d 个项目", len(a.visibleProjects())).FontSize(13).TextColor(projectMuted(t))
		ui.Spacer(c).Grow(1)
		ui.Text(c, "本地工作区").FontSize(13).TextColor(projectMuted(t))
	})
	if !a.newOpen && !a.renameOpen && !a.deleteOpen {
		a.projectSearch.OnShortcut(c, ui.Cmd, ui.KeyK, func() { a.projectSearch.Focus(c) })
		if strings.TrimSpace(a.search) != "" {
			a.projectSearch.OnShortcut(c, 0, ui.KeyEscape, func() {
				a.search = ""
				a.projectSearch.Focus(c)
			})
		}
	}
}

func (a *App) projectsNotices(c *ui.Context) {
	if a.catalogErr != "" && a.loadErr == "" {
		a.projectNotice(c, "项目列表刷新失败", a.catalogErr+"；已加载的项目和草稿仍保留。", "重试加载", func() {
			a.reloadCatalog()
		})
	}
	if a.saveErr != "" {
		a.projectNotice(c, "保存失败", a.saveErr+"；草稿已保留，项目尚未切换。", "重试保存", func() {
			if !a.saving {
				_ = a.flushNow()
			}
		})
	}
	if a.projectErr != "" {
		a.projectNotice(c, "打开项目失败", a.projectErr, "关闭提示", func() { a.projectErr = "" })
	}
	if a.projectBusy {
		ui.Text(c, "正在保存并打开项目…").FontSize(14).TextColor(projectMuted(c.Theme()))
	}
}

func (a *App) projectNotice(c *ui.Context, title, message, action string, fn func()) {
	t := c.Theme()
	ui.Row(c.Key("project-notice:"+title)).Shrink(0).FillWidth().Padding(14, 18).Gap(14).
		AlignItems(ui.Center).Background(t.Background.Mix(t.Danger, 0.05)).
		Radius(10).Border(1, t.Danger.Alpha(0.3)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, title).FontSize(16).Bold()
			ui.Text(c, message).FontSize(14).MaxLines(3).TextColor(t.Text)
		})
		ui.Button(c, action).Height(44).Disabled(a.projectBusy || a.saving).OnClick(fn)
	})
}

// projectMuted stays readable on both the neutral and current-card surfaces.
func projectMuted(t *ui.Theme) ui.Color { return t.TextMuted.Mix(t.Text, 0.18) }

// Base widgets keep native input/focus semantics while the page controls its
// primary-action contrast; the default dark Accent with white text is 3.68:1.
func projectPrimaryButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	base, hover, pressed := t.Accent, t.AccentHover, t.AccentPressed
	if t.Dark {
		base, hover = t.AccentPressed, t.AccentPressed.Mix(t.Text, 0.04)
		pressed = t.AccentPressed.Mix(t.Background, 0.1)
	}
	b := ui.ButtonBase(c).Height(44).Padding(0, 16).Radius(8).Background(base).TextColor(t.AccentText)
	if b.Pressed() {
		b.Background(pressed)
	} else if b.Hovered() {
		b.Background(hover)
	}
	b.Children(func() { ui.Text(c, label).FontSize(14).SingleLine() })
	return b
}

func (a *App) projectsList(c *ui.Context) {
	if a.loadErr != "" {
		a.projectEmpty(c, "项目列表读取失败", "现有数据没有被覆盖。"+a.loadErr, "重试加载", func() {
			if a.project.ID == "" {
				a.loadProject()
			} else {
				a.reloadCatalog()
			}
		})
		return
	}
	a.prepareProjectGrid()
	projects := a.projectItems
	if len(projects) == 0 {
		if strings.TrimSpace(a.search) != "" {
			a.projectEmpty(c, "没有匹配的项目", "换一个搜索词，或清除搜索查看全部项目。", "清除搜索", func() {
				a.search = ""
				a.projectSearch.Focus(c)
			})
		} else {
			a.projectEmpty(c, "没有可用项目", "可以创建一个空白项目，接口、环境和场景从零开始。", "新建项目", func() {
				a.projectReturn, a.newOpen, a.newName, a.dialogErr = "new", true, "", ""
			})
		}
		return
	}
	width, _ := c.Size()
	minWidth, padding := float32(252), float32(14)
	if width <= 1100 {
		minWidth, padding = 244, 14
	}
	a.projectGrid.Selected = &a.projectIndex
	// GridView registers navigation keys for its whole focus subtree in
	// v0.10.0. Let focused child buttons/menus keep their native keys.
	if a.projectGrid.FocusWithin(c) && !a.projectGrid.Focused(c) {
		a.projectGrid.Selected = nil
	}
	a.projectGrid.Key = func(i int) any { return a.projectItems[i].ID }
	a.projectGrid.Label = func(i int) string { return a.projectItems[i].Name }
	base := c.Theme()
	gridTheme := *base
	gridTheme.Spacing = 8 // GridView's built-in gap is two theme spacing units.
	if width <= 1100 {
		gridTheme.Spacing = 6
	}
	ui.Themed(c.Key("project-grid-spacing"), &gridTheme).Grow(1).FillWidth().MinHeight(0).
		Background(ui.Transparent).Children(func() {
		grid := ui.GridView(c.Key("project-grid"), &a.projectGrid, len(projects), minWidth, projectCardHeight, func(i int) {
			ui.Themed(c, base).Fill().Background(ui.Transparent).Children(func() {
				a.projectCard(c, projects[i], padding)
			})
		}).Grow(1).MinHeight(0).Focusable().Label("项目列表")
		if len(a.catalog.Projects) == 1 {
			grid.Width(360).MaxWidth(360)
		} else {
			grid.FillWidth()
		}
		grid.OnChange(func() {
			if a.projectIndex >= 0 && a.projectIndex < len(a.projectItems) {
				a.projectSelectedID = a.projectItems[a.projectIndex].ID
			}
		}).OnSubmit(func() {
			if a.projectGrid.Focused(c) && a.projectIndex >= 0 && a.projectIndex < len(a.projectItems) {
				a.enterProject(a.projectItems[a.projectIndex].ID)
			}
		})
	})
}

// Maintain choice by ID, never by a filtered list's old numeric index.
func (a *App) prepareProjectGrid() {
	projects := a.visibleProjects()
	unchanged := a.projectItems != nil && a.projectQuery == a.search && len(projects) == len(a.projectItems)
	if unchanged {
		for i, p := range projects {
			if p.ID != a.projectItems[i].ID {
				unchanged = false
				break
			}
		}
	}
	if unchanged {
		a.projectItems = projects
		return
	}
	chosen := a.projectSelectedID
	if chosen == "" {
		chosen = a.project.ID
	}
	a.projectIndex = -1
	for i, p := range projects {
		if p.ID == chosen {
			a.projectIndex = i
			break
		}
	}
	if a.projectIndex < 0 && len(projects) > 0 {
		a.projectIndex = 0
		chosen = projects[0].ID
	}
	a.projectSelectedID = chosen
	a.projectItems = projects
	if a.projectQuery != a.search {
		a.projectGrid.ScrollTo(0, ui.Start)
		a.projectQuery = a.search
	}
}

func (a *App) projectEmpty(c *ui.Context, title, message, action string, fn func()) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Label("项目列表").Children(func() {
		ui.Column(c).FillWidth().MinHeight(290).Padding(28).Gap(14).Center().
			Background(t.Background).Radius(12).Border(1, t.Border).Children(func() {
			ui.Icon(c, iconBullet).Size(32, 32).TextColor(projectMuted(t))
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, message).FontSize(14).MaxWidth(560).MaxLines(4).TextColor(projectMuted(t))
			ui.Button(c, action).Height(44).OnClick(fn)
		})
	})
}

func (a *App) projectCard(c *ui.Context, p apifox.ProjectSummary, padding float32) {
	t := c.Theme()
	active := p.ID == a.project.ID
	background, border := t.Background, t.Border
	if active {
		background = t.Background.Mix(t.Accent, 0.09)
		border = t.Border.Mix(t.Accent, 0.35)
	}
	card := ui.Column(c.Key("project-card:"+p.ID)).Fill().MinWidth(0).Padding(padding).Gap(10).
		Label("项目卡片:"+p.ID).Background(background).Radius(10).Border(1, border).Children(func() {
		ui.Row(c).Height(32).Shrink(0).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(28, 28).Radius(8).Background(t.Surface.Mix(t.Accent, 0.06)).Center().Children(func() {
				ui.Icon(c, iconServer).Size(16, 16).TextColor(projectMuted(t))
			})
			if active {
				ui.Text(c, "当前项目").FontSize(11).Bold().TextColor(t.Text.Mix(t.Accent, 0.35))
			} else {
				ui.Text(c, "本地项目").FontSize(11).TextColor(projectMuted(t))
			}
			ui.Spacer(c).Grow(1)
			a.projectMenu(c, p)
		})
		ui.Text(c, p.Name).FontSize(16).Bold().SingleLine().Ellipsis("…").Tooltip(p.Name).
			FillWidth().Height(22).Shrink(0).Label("项目名称:" + p.ID)
		ui.Row(c).FillWidth().Height(34).Shrink(0).AlignItems(ui.Stretch).Gap(10).
			Label("项目规模:" + p.ID).Children(func() {
			projectMetric(c, p.ID, "接口", p.RequestCount)
			ui.Divider(c)
			projectMetric(c, p.ID, "环境", p.EnvironmentCount)
			ui.Divider(c)
			projectMetric(c, p.ID, "场景", p.ScenarioCount)
		})
		ui.Spacer(c).Grow(1)
		ui.Row(c).FillWidth().Height(32).Shrink(0).AlignItems(ui.Center).Gap(10).
			Label("项目页脚:" + p.ID).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, "更新于 "+shortTime(p.UpdatedAt)).FontSize(11).SingleLine().TextColor(projectMuted(t))
			})
			label := "打开项目"
			if active {
				label = "进入工作区"
			}
			ui.Button(c.Key("project-open:"+p.ID), label).Height(32).Label(label + "：" + p.Name).
				Disabled(a.projectBusy || a.saving).OnClick(func() { a.enterProject(p.ID) })
		})
	})
	if a.projectGrid.Selected == nil {
		card.OnClick(func() {
			a.projectSelectedID = p.ID
			a.projectItems = nil
			a.projectGrid.Focus(c)
		})
	}
}

func projectMetric(c *ui.Context, id, label string, count int) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(2).Label("项目" + label + ":" + id).Children(func() {
		ui.Text(c, fmt.Sprint(count)).FontSize(16).Bold().SingleLine()
		ui.Text(c, label).FontSize(11).TextColor(projectMuted(c.Theme()))
	})
}

func (a *App) projectMenu(c *ui.Context, p apifox.ProjectSummary) {
	if a.projectMenus == nil {
		a.projectMenus = make(map[string]*ui.Handle)
	}
	handle := a.projectMenus[p.ID]
	if handle == nil {
		handle = &ui.Handle{}
		a.projectMenus[p.ID] = handle
	}
	button := ui.ButtonBase(c.Key("project-menu:"+p.ID)).Size(32, 32).Radius(6).Center().
		Label("管理 " + p.Name).Tooltip("管理 " + p.Name).Bind(handle).Disabled(a.projectBusy)
	button.Children(func() { ui.Icon(c, iconDots).Size(16, 16).TextColor(projectMuted(c.Theme())) })
	button.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("重命名").ID("rename").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconPencil, "重命名", "", false)
		}).Chosen() {
			a.projectReturn, a.projectRestore = p.ID, false
			a.renameOpen, a.renameID, a.renameName, a.dialogErr = true, p.ID, p.Name, ""
		}
		reason := ""
		if p.ID == a.project.ID {
			reason = "当前项目不能删除"
		} else if len(a.catalog.Projects) <= 1 {
			reason = "至少保留一个项目"
		}
		if m.Item("删除项目").ID("delete").Danger().Disabled(reason != "").Subtitle(reason).Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconTrash, "删除项目", reason, true)
		}).Chosen() {
			a.projectReturn, a.projectRestore = p.ID, false
			a.deleteOpen, a.deleteID, a.dialogErr = true, p.ID, ""
		}
	}, ui.PopoverMenuButtonOptions{
		At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd,
		Panel: func(panel ui.Element) { panel.Padding(4).Radius(8) },
		Item:  func(item ui.Element) { item.MinHeight(30).MinWidth(168).Padding(4, 10).Radius(6) },
	})
}

func (a *App) projectDialogs(c *ui.Context) {
	if a.newOpen {
		a.projectNameDialog(c, &a.newOpen, "新建项目", "创建空白项目，不改变当前项目。", &a.newName, "创建", a.createProject)
	}
	if a.renameOpen {
		a.projectNameDialog(c, &a.renameOpen, "重命名项目", "只修改项目名称，项目内容保持不变。", &a.renameName, "保存", a.renameProject)
	}
	if a.deleteOpen {
		ui.Modal(c.Key("project-delete-dialog"), &a.deleteOpen, func() {
			ui.Column(c).Width(440).Gap(18).Children(func() {
				ui.Text(c, "删除项目").FontSize(20).Bold()
				ui.Textf(c, "删除「%s」？项目会从列表移除，归档数据保留，界面暂不提供恢复。", a.projectName(a.deleteID)).
					FontSize(14).MaxLines(5)
				a.projectFormError(c)
				ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
					ui.Button(c.Key("project-delete-cancel"), "取消").Height(44).AutoFocus().Bind(&a.projectCancel).
						OnClick(func() { a.deleteOpen, a.projectRestore = false, true })
					ui.Button(c, "确认删除").Height(44).TextColor(c.Theme().Danger.Mix(c.Theme().Text, 0.18)).
						OnClick(a.deleteProject)
				})
			})
		})
	}
}

func (a *App) projectNameDialog(c *ui.Context, open *bool, title, description string, name *string, submit string, fn func()) {
	ui.Modal(c.Key("project-dialog:"+title), open, func() {
		ui.Column(c).Width(440).Gap(18).Children(func() {
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, description).FontSize(14).TextColor(projectMuted(c.Theme()))
			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, "项目名称").FontSize(14).Bold()
				ui.TextInput(c.Key("project-name:"+title), name).Placeholder("项目名称").Height(44).
					AutoFocus().Bind(&a.projectInput).Label("项目名称").OnSubmit(fn)
				ui.Text(c, "名称 1–80 个字符，不能与已有项目重名。").FontSize(12).TextColor(projectMuted(c.Theme()))
			})
			a.projectFormError(c)
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				ui.Button(c.Key("project-cancel:"+title), "取消").Height(44).
					OnClick(func() { *open = false; a.projectRestore = true })
				projectPrimaryButton(c.Key("project-submit:"+title), submit).OnClick(fn)
			})
		})
	})
}

func (a *App) restoreProjectFocus(c *ui.Context) {
	if !a.projectRestore {
		return
	}
	a.projectRestore = false
	if a.projectReturn == "new" {
		a.projectNew.Focus(c)
	} else if handle := a.projectMenus[a.projectReturn]; handle != nil && a.projectTriggerVisible(a.projectReturn) {
		handle.Focus(c)
	} else {
		a.projectSearch.Focus(c)
	}
}

func (a *App) projectTriggerVisible(id string) bool {
	for _, p := range a.visibleProjects() {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (a *App) projectFormError(c *ui.Context) {
	if a.dialogErr != "" {
		ui.Text(c, a.dialogErr).FontSize(14).MaxLines(4).TextColor(c.Theme().Danger)
	}
}

func (a *App) dialogError(c *ui.Context) {
	if a.dialogErr != "" {
		ui.Text(c, a.dialogErr).FontSize(12).TextColor(c.Theme().Danger)
	}
}

func (a *App) projectName(id string) string {
	for _, p := range a.catalog.Projects {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}

// On a successful mutation, only a failed catalog read is retried, never the
// mutation itself. This avoids creating another project after a refresh error.
func (a *App) createProject() {
	if !a.newOpen || a.loadErr != "" {
		return
	}
	if _, err := a.svc.CreateProject(strings.TrimSpace(a.newName)); err != nil {
		a.dialogErr = err.Error()
		return
	}
	a.newOpen, a.newName, a.dialogErr = false, "", ""
	a.projectRestore = true
	a.reloadCatalog()
}

func (a *App) renameProject() {
	if !a.renameOpen || a.loadErr != "" {
		return
	}
	name := strings.TrimSpace(a.renameName)
	catalog, err := a.svc.RenameProject(a.renameID, name)
	if err != nil {
		a.dialogErr = err.Error()
		return
	}
	a.catalog, a.catalogErr = catalog, ""
	if a.project.ID == a.renameID {
		a.project.Name = name
	}
	a.renameOpen, a.dialogErr, a.projectRestore = false, "", true
}

func (a *App) deleteProject() {
	if !a.deleteOpen || a.loadErr != "" {
		return
	}
	catalog, err := a.svc.DeleteProject(a.deleteID)
	if err != nil {
		a.dialogErr = err.Error()
		return
	}
	a.catalog, a.catalogErr = catalog, ""
	delete(a.projectMenus, a.deleteID)
	a.deleteOpen, a.dialogErr, a.projectRestore = false, "", true
}

// Entering the active project preserves its open request tabs. Switching to
// another project first flushes drafts and does not leave this page on failure.
func (a *App) enterProject(id string) {
	if a.projectBusy || a.saving || a.loadErr != "" || a.projectName(id) == "" {
		return
	}
	if id == a.project.ID {
		a.page, a.projectErr = PageAPIs, ""
		return
	}
	a.projectBusy = true
	if a.win == nil {
		if a.switchProject(id) {
			a.page = PageAPIs
		}
		a.projectBusy = false
		a.openQueuedBoards()
		return
	}
	a.saveMu.Lock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
	}
	a.saveMu.Unlock()
	a.savePending = false
	// Take the immutable draft snapshot on the UI thread. Only this action,
	// not a rebuild, starts the disk work; publish all model changes via Update.
	snapshot := a.snapshot()
	go func() {
		// An older autosave may have cleared dirty after a newer edit. Always
		// persist the current snapshot before replacing the project and tabs.
		if err := a.svc.SaveProject(snapshot); err != nil {
			a.Update(func() {
				a.saveErr, a.dirty, a.projectBusy = err.Error(), true, false
				a.openQueuedBoards()
			})
			return
		}
		project, err := a.svc.SwitchProject(id)
		if err != nil {
			a.Update(func() {
				a.projectErr, a.projectBusy = err.Error(), false
				a.saveErr, a.dirty = "", false
				a.openQueuedBoards()
			})
			return
		}
		catalog, catalogErr := a.svc.ListProjects()
		a.Update(func() {
			a.finishProjectSwitch(project)
			if catalogErr != nil {
				a.catalogErr = catalogErr.Error()
			} else {
				a.catalog, a.catalogErr = catalog, ""
			}
			a.projectBusy, a.page = false, PageAPIs
			a.openQueuedBoards()
		})
	}()
}

func (a *App) switchProject(id string) bool {
	if id == a.project.ID {
		return true
	}
	if a.flushNow() != nil {
		return false
	}
	project, err := a.svc.SwitchProject(id)
	if err != nil {
		a.projectErr = err.Error()
		return false
	}
	a.finishProjectSwitch(project)
	a.reloadCatalog()
	return true
}

func (a *App) finishProjectSwitch(project apifox.Project) {
	a.project = project
	a.loadErr, a.projectErr, a.saveErr, a.search = "", "", "", ""
	a.dirty = false
	a.tabs, a.activeTab, a.folder, a.treeRow = nil, 0, "", 0
	a.projectSelectedID = project.ID
	a.projectItems = nil // Re-map selection to the new current ID on return.
}

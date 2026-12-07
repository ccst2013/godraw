package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// treeMatch keeps the folders a search shows: a folder whose name matches, its
// descendants, and the ancestors of anything that matches.
func (a *App) treeMatch() map[string]bool {
	query := strings.ToLower(strings.TrimSpace(a.treeSearch))
	if query == "" {
		return nil
	}
	keep := map[string]bool{}
	for _, f := range a.project.Folders {
		hit := strings.Contains(strings.ToLower(f.Name), query)
		requestHit := false
		for _, r := range f.Requests {
			if strings.Contains(strings.ToLower(r.Name), query) {
				requestHit = true
				break
			}
		}
		if !hit && !requestHit {
			continue
		}
		for _, ancestor := range apifox.FolderAncestors(a.project.Folders, f.ID) {
			keep[ancestor.ID] = true
		}
		if hit {
			for id := range apifox.FolderSubtreeIDs(a.project.Folders, f.ID) {
				keep[id] = true
			}
		}
	}
	return keep
}

// treeRoots returns the top-level folders the tree shows.
func (a *App) treeRoots() []string {
	keep := a.treeMatch()
	roots := make([]string, 0, len(a.project.Folders))
	for _, f := range a.project.Folders {
		if f.ParentID != "" {
			continue
		}
		if keep != nil && !keep[f.ID] {
			continue
		}
		roots = append(roots, "folder:"+f.ID)
	}
	return roots
}

// treeChildren returns a folder's children in their mixed order, filtered by
// the search: an interface shows only when its name matches.
func (a *App) treeChildren(key string) []string {
	if !strings.HasPrefix(key, "folder:") {
		return nil
	}
	id := strings.TrimPrefix(key, "folder:")
	keep := a.treeMatch()
	query := strings.ToLower(strings.TrimSpace(a.treeSearch))
	var out []string
	var folder *apifox.Folder
	for i := range a.project.Folders {
		if a.project.Folders[i].ID == id {
			folder = &a.project.Folders[i]
			break
		}
	}
	if folder == nil {
		return nil
	}
	for _, f := range a.project.Folders {
		if f.ParentID != id {
			continue
		}
		if keep != nil && !keep[f.ID] {
			continue
		}
		out = append(out, "folder:"+f.ID)
	}
	showAll := keep != nil && keep[id]
	for _, r := range folder.Requests {
		if query != "" && !showAll && !strings.Contains(strings.ToLower(r.Name), query) {
			continue
		}
		out = append(out, "request:"+r.ID)
	}
	return out
}

// treeCell draws one row of the folder tree.
func (a *App) treeCell(c *ui.Context, key string, col int) {
	if strings.HasPrefix(key, "folder:") {
		id := strings.TrimPrefix(key, "folder:")
		var folder *apifox.Folder
		for i := range a.project.Folders {
			if a.project.Folders[i].ID == id {
				folder = &a.project.Folders[i]
				break
			}
		}
		if folder == nil {
			return
		}
		if col == 0 {
			ui.Text(c, folder.Name).SingleLine().FontSize(apiFontBody).TextColor(apiColors(c.Theme()).ink)
			return
		}
		ui.Textf(c, "%d", len(folder.Requests)).FontSize(apiFontSmall).TextColor(apiColors(c.Theme()).faint)
		return
	}
	id := strings.TrimPrefix(key, "request:")
	if r, _, ok := a.requestLocation(id); ok {
		if col == 0 {
			for _, draft := range a.tabs {
				if draft.request.ID == r.ID {
					r = draft.request
					break
				}
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				apiMethodBadge(c, r.Method, false)
				ui.Text(c, r.Name).SingleLine().FontSize(apiFontBody).TextColor(apiColors(c.Theme()).ink).Grow(1).MinWidth(0)
			})
		}
	}
}

// folderTree draws the tree and reports the choice it changed.
func (a *App) folderTree(c *ui.Context) {
	p := apiColors(c.Theme())
	roots := a.treeRoots()
	if len(roots) == 0 && len(a.project.Requests) == 0 {
		ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
			ui.Text(c, "还没有目录").FontSize(apiFontBody).TextColor(p.faint)
			ui.Text(c, "用上方的「+」建一个。").FontSize(apiFontSmall).TextColor(p.faint)
		})
		return
	}
	ui.Scroll(c.Key("api-directory-scroll")).Grow(1).MinHeight(0).Padding(4, 6, 8).Label("接口目录树").Children(func() {
		treeColumn := ui.Column(c.Key("api-directory-tree")).FillWidth().Shrink(0)
		treeColumn.Children(func() {
			var draw func(key string, depth int)
			draw = func(key string, depth int) {
				branch := strings.HasPrefix(key, "folder:")
				folder, isFolder := a.folderByID(strings.TrimPrefix(key, "folder:"))
				open := isFolder && a.tree.Open.Has(key)
				selected := key == "folder:"+a.folder && a.ActiveTab() == nil
				if active := a.ActiveTab(); active != nil {
					selected = key == "request:"+active.request.ID
				}
				// Leaves indent under the folder's name, past arrow and folder icon.
				indent := 8 + 12*float32(depth)
				if !branch {
					indent += 34
				}
				row := ui.Row(c.Key(key)).FillWidth().Shrink(0).Height(apiTreeRow).Padding(2, 6).
					PaddingStart(indent).Gap(6).AlignItems(ui.Center).Radius(4)
				if selected {
					row.Background(p.selected)
				} else if row.Hovered() {
					row.Background(p.head)
				}
				row.Children(func() {
					if branch {
						// A real button: the arrow itself toggles, and its box keeps
						// the folder icon at one place open or closed.
						toggle := ui.ButtonBase(c.Key("toggle:"+key)).Label("展开或折叠 "+a.treeRowName(key)).
							Size(20, 20).Radius(4).Padding(0).Background(ui.Transparent).BorderWidth(0)
						if toggle.Hovered() {
							toggle.Background(p.badge)
						}
						toggle.Children(func() {
							icon := iconChevronRight
							if open {
								icon = iconChevronDown
							}
							ui.Icon(c, icon).Size(12, 12).TextColor(p.muted)
						})
						toggle.OnClick(func() { a.setFolderOpen(key, !open) })
						ui.Icon(c, iconFolder).Size(14, 14).TextColor(p.faint).Shrink(0)
					}
					// A plain button keeps the row's own background; the system's
					// selected look would paint an accent block over it.
					label := ui.ButtonBase(c.Key("row:" + key)).Label(a.treeRowName(key)).
						Height(apiTreeRow).Grow(1).MinWidth(0).Padding(0).Radius(4).Justify(ui.Start).
						Background(ui.Transparent).BorderWidth(0).TextColor(p.ink).
						FontSize(apiFontBody).Role(ui.RoleTreeItem)
					if branch {
						label.FontWeight(600)
					}
					label.Children(func() { a.treeCell(c, key, 0) })
					label.Drag(treeDrag{Key: key})
					// The name selects and toggles too, as the arrow does.
					if label.Clicked() {
						a.selectTreeNode(key)
						if isFolder {
							a.setFolderOpen(key, !open)
						}
					}
					if !isFolder {
						// Requests get their own ⋮, as the original product does.
						id := strings.TrimPrefix(key, "request:")
						active := a.ActiveTab()
						current := active != nil && active.request.ID == id
						state := a.treeMenuState(key)
						if treeMenuVisible(current, row.Hovered(), *state) {
							a.requestRowMenu(c, a.folderOfRequest(id), id, state)
						}
						return
					}
					a.treeCell(c, key, 1)
					// The original shows ⋮ on the hovered or current folder.
					// Keep the trigger mounted while its menu is open: moving the
					// pointer to the menu leaves the row, which would drop it.
					state := a.treeMenuState(folder.ID)
					if treeMenuVisible(key == "folder:"+a.folder, row.Hovered(), *state) {
						a.folderRowMenu(c, folder, state)
					} else {
						// Reserve the trigger's slot, so the count never jumps
						// left when the pointer reveals ⋮.
						ui.Box(c).Width(24).Shrink(0)
					}
				})
				if drag, ok := ui.DragOver[treeDrag](row); ok && drag.Key != key {
					row.Background(p.selected)
				}
				if drag, ok := ui.Drop[treeDrag](row); ok {
					a.moveDrag, a.moveTarget = drag.Key, key
				}
				if open {
					for _, child := range a.treeChildren(key) {
						draw(child, depth+1)
					}
				}
			}
			for _, root := range roots {
				draw(root, 0)
			}
			// Requests dragged out of every folder sit at the root.
			for _, request := range a.project.Requests {
				draw("request:"+request.ID, 0)
			}
			if drag, ok := ui.Drop[treeDrag](treeColumn); ok && strings.HasPrefix(drag.Key, "folder:") {
				a.moveDrag, a.moveTarget = drag.Key, "root"
			}
		})
		a.applyPendingMove()
	})
}

// collapseAll folds every folder, the sidebar header's one action.
func (a *App) collapseAll() { a.tree.Open.Clear() }

// treeMenuVisible keeps a folder's trigger mounted while its menu is open,
// so moving the pointer from the row to the menu does not close it.
func treeMenuVisible(current, hovered, open bool) bool { return current || hovered || open }

// treeMenuState is the per-folder menu open flag MyGo keeps in sync.
func (a *App) treeMenuState(id string) *bool {
	if a.treeMenus == nil {
		a.treeMenus = map[string]*bool{}
	}
	state, ok := a.treeMenus[id]
	if !ok {
		state = new(bool)
		a.treeMenus[id] = state
	}
	return state
}

// setFolderOpen records whether a folder shows its children.
func (a *App) setFolderOpen(key string, open bool) {
	if open {
		a.tree.Open.Add(key)
		return
	}
	a.tree.Open.Remove(key)
}

// requestLocation finds a request anywhere: its folder, or the root ("").
func (a *App) requestLocation(id string) (apifox.Request, string, bool) {
	for _, f := range a.project.Folders {
		for _, r := range f.Requests {
			if r.ID == id {
				return r, f.ID, true
			}
		}
	}
	for _, r := range a.project.Requests {
		if r.ID == id {
			return r, "", true
		}
	}
	return apifox.Request{}, "", false
}

// treeRowName is the accessible name of a tree row: the folder or request it shows.
func (a *App) treeRowName(key string) string {
	if strings.HasPrefix(key, "folder:") {
		id := strings.TrimPrefix(key, "folder:")
		for _, f := range a.project.Folders {
			if f.ID == id {
				return f.Name
			}
		}
		return ""
	}
	id := strings.TrimPrefix(key, "request:")
	// The tree shows an open draft's name, so its accessible name follows it.
	for _, t := range a.tabs {
		if t.request.ID == id {
			return t.request.Name
		}
	}
	if r, _, ok := a.requestLocation(id); ok {
		return r.Name
	}
	return ""
}

// selectTreeNode follows a click in the tree.
func (a *App) selectTreeNode(key string) {
	if strings.HasPrefix(key, "folder:") {
		a.folder = strings.TrimPrefix(key, "folder:")
		return
	}
	id := strings.TrimPrefix(key, "request:")
	// The request's home may be the root (folderID ""), so ask for it directly
	// instead of treating "" as "not found".
	if _, folderID, ok := a.requestLocation(id); ok {
		a.openRequest(folderID, id)
	}
}

// folderOfRequest finds the folder holding an interface.
func (a *App) folderOfRequest(id string) string {
	for _, f := range a.project.Folders {
		for _, r := range f.Requests {
			if r.ID == id {
				return f.ID
			}
		}
	}
	return ""
}

// selectedFolder returns the folder the tree has chosen, nil when none is.
func (a *App) selectedFolder() *apifox.Folder {
	for i := range a.project.Folders {
		if a.project.Folders[i].ID == a.folder {
			return &a.project.Folders[i]
		}
	}
	return nil
}

// folderRowMenu is the ⋮ action on a folder row: 添加接口 / 导入命令 / 新增目录 /
// 重命名 / 复制目录 / 移动到 / 删除目录…, matching the original product's sidebar.
func (a *App) folderRowMenu(c *ui.Context, folder *apifox.Folder, open *bool) {
	p := apiColors(c.Theme())
	pending := ""
	button := ui.ButtonBase(c.Key("folder-menu:"+folder.ID)).Label(folder.Name+"目录操作").
		Size(24, 24).Radius(4).Padding(0).Background(ui.Transparent).BorderWidth(0)
	if button.Hovered() {
		button.Background(p.badge)
	}
	button.Children(func() { ui.Icon(c, iconDots).Size(14, 14).TextColor(p.faint) })
	button.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("添加接口").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconPlus, "添加接口", "", false)
		}).Chosen() {
			pending = "add"
		}
		if m.Item("导入 curl/wget 命令…").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconImport, "导入 curl/wget 命令…", "", false)
		}).Chosen() {
			pending = "command"
		}
		if m.Item("新增目录").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconFolder, "新增目录", "", false)
		}).Chosen() {
			pending = "folder"
		}
		if m.Item("重命名").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconPencil, "重命名", "", false)
		}).Chosen() {
			pending = "rename"
		}
		if m.Item("复制目录").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconCopy, "复制目录", "", false)
		}).Chosen() {
			pending = "copy"
		}
		if m.Item("移动到…").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconMove, "移动到…", "", false)
		}).Chosen() {
			pending = "move"
		}
		m.Separator()
		if m.Item("删除目录…").Danger().Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconTrash, "删除目录…", "", true)
		}).Chosen() {
			pending = "delete"
		}
	}, ui.PopoverMenuButtonOptions{
		Open:  open,
		Panel: func(panel ui.Element) { panel.Padding(4).Radius(8) },
		Item:  func(item ui.Element) { item.MinHeight(30).MinWidth(168).Padding(4, 10).Radius(6) },
	})
	switch pending {
	case "add":
		a.addRequestTo(folder.ID)
	case "command":
		a.openCommandImportFor(folder.ID)
	case "folder":
		a.folderOpen, a.folderID, a.folderName, a.dialogErr = true, "", "", ""
		a.folderParent, a.folderScope = folder.ID, folder.ID
		a.folderParentOpen = false
	case "rename":
		a.folderOpen, a.folderID, a.folderName, a.dialogErr = true, folder.ID, folder.Name, ""
		a.folderParent = folder.ParentID
	case "copy":
		a.copyFolder(folder.ID)
	case "move":
		a.moveOpen, a.moveID, a.dialogErr = true, folder.ID, ""
		a.moveParent = folder.ParentID
	case "delete":
		a.confirmFolder = folder.ID
	}
}

// folderByID finds a folder of the open project.
func (a *App) folderByID(id string) (*apifox.Folder, bool) {
	for i := range a.project.Folders {
		if a.project.Folders[i].ID == id {
			return &a.project.Folders[i], true
		}
	}
	return nil, false
}

// addRequest appends a request to the chosen folder and opens it.
func (a *App) addRequest() {
	folder := a.selectedFolder()
	if folder == nil {
		// No folder chosen: the request lands at the root, beside the folders.
		a.addRootRequest()
		return
	}
	a.addRequestTo(folder.ID)
}

// addRootRequest appends a request at the top level and opens it.
func (a *App) addRootRequest() {
	id, err := apifox.NewID()
	if err != nil {
		a.showToast("无法生成接口标识")
		return
	}
	a.project.Requests = append(a.project.Requests, apifox.Request{
		ID:               id,
		Name:             requestNameIn(a.project.Requests, "新接口"),
		Method:           "GET",
		URL:              "https://",
		ParameterVersion: 2,
	})
	a.requestSave()
	a.openRequest("", id)
}

// ensureRootFolder returns a folder at the root for a first request, creating
// 「默认目录」 when the project has none.
func (a *App) ensureRootFolder() *apifox.Folder {
	for i := range a.project.Folders {
		if a.project.Folders[i].ParentID == "" {
			return &a.project.Folders[i]
		}
	}
	name := "默认目录"
	taken := map[string]bool{}
	for _, f := range a.project.Folders {
		taken[f.Name] = true
	}
	for n := 2; taken[name]; n++ {
		name = fmt.Sprintf("默认目录 %d", n)
	}
	id, err := apifox.NewID()
	if err != nil {
		a.showToast("无法生成目录标识")
		return nil
	}
	a.project.Folders = append(a.project.Folders, apifox.Folder{ID: id, Name: name})
	folder, ok := a.folderByID(id)
	if !ok {
		return nil
	}
	return folder
}

// addRequestTo appends a request to one folder, for that folder's own menu.
func (a *App) addRequestTo(folderID string) {
	folder, ok := a.folderByID(folderID)
	if !ok {
		a.showToast("目录已不存在")
		return
	}
	a.folder = folder.ID
	a.setFolderOpen("folder:"+folder.ID, true)
	id, err := apifox.NewID()
	if err != nil {
		a.showToast("无法生成接口标识")
		return
	}
	folder.Requests = append(folder.Requests, apifox.Request{
		ID:               id,
		Name:             requestName(*folder, "新接口"),
		Method:           "GET",
		URL:              "https://",
		ParameterVersion: 2,
	})
	a.requestSave()
	a.openRequest(folder.ID, id)
}

// copyFolder copies a folder subtree beside it, keeping open drafts.
func (a *App) copyFolder(id string) {
	drafts := make(map[string]apifox.Request, len(a.tabs))
	for _, t := range a.tabs {
		drafts[apifox.RequestDraftKey(t.folderID, t.request.ID)] = t.request
	}
	project, result, err := apifox.CopyFolderSubtree(a.project, id, drafts)
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.project = project
	a.folder = result.FolderID
	a.requestSave()
}

// saveFolder creates the folder the dialog names, or renames the chosen one.
func (a *App) saveFolder() {
	if a.folderID == "" {
		name, err := apifox.ValidateFolderName(a.project.Folders, a.folderName, a.folderParent, "")
		if err != nil {
			a.dialogErr = err.Error()
			return
		}
		id, err := apifox.NewID()
		if err != nil {
			a.dialogErr = "无法生成目录标识"
			return
		}
		a.project.Folders = append(a.project.Folders, apifox.Folder{ID: id, Name: name, ParentID: a.folderParent})
		a.folder = id
		// Show the new folder where it landed.
		if a.folderParent != "" {
			a.setFolderOpen("folder:"+a.folderParent, true)
		}
	} else {
		name, err := apifox.ValidateFolderName(a.project.Folders, a.folderName, a.folderParent, a.folderID)
		if err != nil {
			a.dialogErr = err.Error()
			return
		}
		for i := range a.project.Folders {
			if a.project.Folders[i].ID == a.folderID {
				a.project.Folders[i].Name = name
			}
		}
	}
	a.requestSave()
	a.folderOpen, a.folderName, a.folderID, a.dialogErr = false, "", "", ""
}

// deleteFolder removes the subtree the user confirmed and closes its tabs.
func (a *App) deleteFolder() {
	if a.confirmFolder == "" {
		return
	}
	subtree := apifox.FolderSubtreeIDs(a.project.Folders, a.confirmFolder)
	folders := make([]apifox.Folder, 0, len(a.project.Folders))
	for _, f := range a.project.Folders {
		if !subtree[f.ID] {
			folders = append(folders, f)
		}
	}
	a.project.Folders = folders
	a.closeTabsOf(func(folderID, _ string) bool { return !subtree[folderID] })
	if subtree[a.folder] {
		a.folder = ""
	}
	a.confirmFolder = ""
	a.requestSave()
}

// moveFolder moves the chosen folder under the dialog's parent.
func (a *App) moveFolder() {
	target := "root"
	if a.moveParent != "" {
		target = "folder:" + a.moveParent
	}
	folders, _, _, err := apifox.MoveNode(a.project.Folders, "folder:"+a.moveID, target, apifox.MoveInside)
	if err != nil {
		a.dialogErr = err.Error()
		return
	}
	a.project.Folders = folders
	a.requestSave()
	a.moveOpen, a.dialogErr = false, ""
}

// folderDialogs draws the create, rename, move and delete dialogs.
func (a *App) folderDialogs(c *ui.Context) {
	theme := c.Theme()
	if a.folderOpen {
		p := apiColors(c.Theme())
		renaming := a.folderID != ""
		title, okText := "新建目录", "创建"
		helper := "新目录将创建在：" + a.folderParentPath()
		if a.folderParent != "" {
			helper += fmt.Sprintf("（第 %d 层）", len(apifox.FolderAncestors(a.project.Folders, a.folderParent))+1)
		}
		if renaming {
			title, okText = "重命名目录", "保存"
			helper = "所在目录：" + a.folderParentPath() + "。重命名不会改变接口或子目录。"
		}
		ui.Modal(c, &a.folderOpen, func() {
			ui.Column(c).Width(460).Gap(14).Padding(2, 2).Children(func() {
				ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(p.ink)
				// AntD's vertical form: label above the field.
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, "目录名称").FontSize(apiFontBody).TextColor(p.ink)
					name := apiInput(ui.TextInputBase(c.Key("folder-name"), &a.folderName), p).FillWidth().
						Placeholder("请输入目录名称").Label("目录名称").OnChange(func() { a.dialogErr = "" })
					name.AutoFocus()
				})
				if !renaming {
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, "父目录").FontSize(apiFontBody).TextColor(p.ink)
						anchor := ui.ButtonBase(c.Key("folder-parent")).Label(a.folderParentPath()).
							FillWidth().Height(apiControl).Radius(6).Padding(4, 10).Justify(ui.Start).
							AlignItems(ui.Center).
							Background(p.paper).Border(1, ui.RGB(208, 213, 221)).TextColor(p.ink).
							FontSize(apiFontBody)
						if anchor.Hovered() || a.folderParentOpen {
							anchor.BorderColor(p.primary)
						}
						anchor.Children(func() {
							ui.Text(c, a.folderParentPath()).SingleLine().Grow(1).MinWidth(0).FontSize(apiFontBody)
							ui.Icon(c, iconChevronDown).Size(12, 12).TextColor(p.faint).Shrink(0)
						})
						anchor.OnClick(func() {
							a.folderParentOpen = !a.folderParentOpen
							a.folderParentQuery = ""
							// Reveal the current parent and the top level.
							if a.folderParentExpanded == nil {
								a.folderParentExpanded = map[string]bool{}
							}
							a.folderParentExpanded[""] = true
							if a.folderParent != "" {
								for _, ancestor := range apifox.FolderAncestors(a.project.Folders, a.folderParent) {
									a.folderParentExpanded[ancestor.ID] = true
								}
								a.folderParentExpanded[a.folderParent] = true
							}
						})
						ui.PopoverBase(c, anchor, &a.folderParentOpen, func(panel ui.Element) {
							a.folderParentTree(c, panel, p)
						})
					})
				}
				ui.Text(c, helper).FontSize(apiFontSmall).TextColor(p.faint).LineHeight(1.6)
				if a.dialogErr != "" {
					ui.Row(c).FillWidth().Padding(8, 10).Radius(6).Background(ui.RGB(254, 242, 242)).
						Border(1, ui.RGB(254, 205, 210)).Children(func() {
						ui.Text(c, a.dialogErr).FontSize(apiFontTable).TextColor(ui.RGB(180, 35, 24))
					})
				}
				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Padding(4, 0).Children(func() {
					apiButton(c, "folder-cancel", "取消", p).Width(76).Children(func() {
						ui.Text(c, "取消").FontSize(apiFontBody)
					}).OnClick(func() { a.folderOpen, a.dialogErr = false, "" })
					apiPrimary(c, "folder-ok", okText, p).Width(92).Children(func() {
						ui.Text(c, okText).FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
					}).OnClick(a.saveFolder)
				})
			})
		})
	}
	if a.moveOpen {
		ui.Modal(c, &a.moveOpen, func() {
			ui.Column(c).Width(460).Gap(theme.Space(2)).Children(func() {
				ui.Text(c, "移动目录").Bold()
				ui.Text(c, "选择新的父目录，根目录表示移到最外层。").FontSize(12).TextColor(theme.TextMuted)
				choices, ids := a.parentChoices()
				index := 0
				for i, id := range ids {
					if id == a.moveParent {
						index = i
					}
				}
				current := choices[index]
				ui.Select(c.Key("move-parent"), &current, choices)
				for i, choice := range choices {
					if choice == current {
						a.moveParent = ids[i]
					}
				}
				a.dialogError(c)
				ui.Row(c).Gap(theme.Space(2)).Justify(ui.End).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.moveOpen, a.dialogErr = false, ""
					}
					if ui.PrimaryButton(c, "移动").Clicked() {
						a.moveFolder()
					}
				})
			})
		})
	}
	if a.confirmFolder != "" {
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(460).Gap(theme.Space(2)).Children(func() {
				ui.Text(c, "删除目录").Bold()
				ui.Textf(c, "删除「%s」及其全部子目录与接口？打开的标签会关闭，附件保留。", a.projectNameOfFolder(a.confirmFolder)).
					FontSize(12).TextColor(theme.TextMuted)
				ui.Row(c).Gap(theme.Space(2)).Justify(ui.End).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.confirmFolder = ""
					}
					if ui.PrimaryButton(c, "确认删除").Clicked() {
						a.deleteFolder()
					}
				})
			})
		})
		if !open {
			a.confirmFolder = ""
		}
	}
}

// folderParentPath names the folder a new or renamed folder sits in.
func (a *App) folderParentPath() string {
	if a.folderParent == "" {
		return "根目录"
	}
	return apifox.FolderPath(a.project.Folders, a.folderParent)
}

// parentRow is one line of the dialog's parent tree.
type parentRow struct {
	id, name    string
	depth       int
	hasChildren bool
}

// parentRows walks the folder tree for the parent picker: matches and their
// ancestors while searching, the expanded branches otherwise.
func (a *App) parentRows() []parentRow {
	byParent := map[string][]apifox.Folder{}
	for _, f := range a.project.Folders {
		byParent[f.ParentID] = append(byParent[f.ParentID], f)
	}
	query := strings.ToLower(strings.TrimSpace(a.folderParentQuery))
	var scope map[string]bool
	if a.folderScope != "" {
		scope = apifox.FolderSubtreeIDs(a.project.Folders, a.folderScope)
	}
	keep := map[string]bool{}
	if query != "" {
		for _, f := range a.project.Folders {
			if scope != nil && !scope[f.ID] {
				continue
			}
			if !strings.Contains(strings.ToLower(f.Name), query) {
				continue
			}
			keep[f.ID] = true
			for _, ancestor := range apifox.FolderAncestors(a.project.Folders, f.ID) {
				if scope == nil || scope[ancestor.ID] {
					keep[ancestor.ID] = true
				}
			}
		}
	}
	expanded := func(id string) bool { return query != "" || a.folderParentExpanded[id] }
	var rows []parentRow
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, f := range byParent[parent] {
			if query != "" && !keep[f.ID] {
				continue
			}
			children := byParent[f.ID]
			rows = append(rows, parentRow{id: f.ID, name: f.Name, depth: depth, hasChildren: len(children) > 0})
			if len(children) > 0 && expanded(f.ID) {
				walk(f.ID, depth+1)
			}
		}
	}
	// A folder's own dialog can only create inside it, so the tree starts there.
	if scope != nil {
		if root, ok := a.folderByID(a.folderScope); ok {
			rows = append(rows, parentRow{id: root.ID, name: root.Name, depth: 0, hasChildren: len(byParent[root.ID]) > 0})
			if len(byParent[root.ID]) > 0 && expanded(root.ID) {
				walk(root.ID, 1)
			}
		}
		return rows
	}
	rows = append(rows, parentRow{id: "", name: "根目录", depth: 0, hasChildren: len(byParent[""]) > 0})
	if len(byParent[""]) > 0 && expanded("") {
		walk("", 1)
	}
	return rows
}

// folderParentTree is the searchable, collapsible tree inside the picker.
func (a *App) folderParentTree(c *ui.Context, panel ui.Element, p apiPalette) {
	panel.Width(456).Padding(8).Radius(6).Background(p.paper).Border(1, p.line)
	panel.Children(func() {
		ui.SearchField(c.Key("parent-search"), &a.folderParentQuery).Height(apiControl).FillWidth().
			Placeholder("搜索目录").Label("搜索目录")
		ui.Scroll(c.Key("parent-list")).MaxHeight(260).FillWidth().Shrink(0).Padding(4, 0, 0).Children(func() {
			for _, row := range a.parentRows() {
				line := ui.Row(c.Key("parent:"+row.id)).FillWidth().Shrink(0).Height(apiTreeRow).Padding(2, 6).
					PaddingStart(6 + 12*float32(row.depth)).Gap(4).AlignItems(ui.Center).Radius(4)
				if row.id == a.folderParent {
					line.Background(p.selected)
				}
				line.Children(func() {
					if row.hasChildren {
						toggle := ui.ButtonBase(c.Key("parent-toggle:"+row.id)).
							Label("展开或折叠 "+row.name).Size(16, 16).Padding(0).Radius(4).
							Background(ui.Transparent).BorderWidth(0)
						toggle.Children(func() {
							icon := iconChevronRight
							if a.folderParentExpanded[row.id] || strings.TrimSpace(a.folderParentQuery) != "" {
								icon = iconChevronDown
							}
							ui.Icon(c, icon).Size(10, 10).TextColor(p.faint)
						})
						toggle.OnClick(func() {
							a.folderParentExpanded[row.id] = !a.folderParentExpanded[row.id]
						})
					} else {
						ui.Box(c).Width(16)
					}
					pick := ui.ButtonBase(c.Key("parent-pick:" + row.id)).Label("选择父目录 " + row.name).
						Height(apiTreeRow - 2).Grow(1).MinWidth(0).Padding(0).Justify(ui.Start).
						Background(ui.Transparent).BorderWidth(0).TextColor(p.ink).FontSize(apiFontBody)
					pick.Children(func() { ui.Text(c, row.name).SingleLine().FontSize(apiFontBody) })
					if pick.Clicked() {
						a.folderParent = row.id
						a.folderParentOpen = false
						a.folderParentQuery = ""
					}
				})
			}
		})
	})
}

// folderParentChoices lists valid parents, leaving out the folder being
// renamed and its subtree so a folder cannot move inside itself.
func (a *App) folderParentChoices(excludeID string) ([]string, []string) {
	choices := []string{"根目录"}
	ids := []string{""}
	var excluded map[string]bool
	if excludeID != "" {
		excluded = apifox.FolderSubtreeIDs(a.project.Folders, excludeID)
	}
	for _, f := range a.project.Folders {
		if excluded[f.ID] {
			continue
		}
		choices = append(choices, apifox.FolderPath(a.project.Folders, f.ID))
		ids = append(ids, f.ID)
	}
	return choices, ids
}

// parentChoices lists every folder as a possible parent, plus the root.
func (a *App) parentChoices() ([]string, []string) {
	choices := []string{"根目录"}
	ids := []string{""}
	for _, f := range a.project.Folders {
		path := apifox.FolderPath(a.project.Folders, f.ID)
		choices = append(choices, path)
		ids = append(ids, f.ID)
	}
	return choices, ids
}

// projectNameOfFolder names a folder by its path.
func (a *App) projectNameOfFolder(id string) string {
	return apifox.FolderPath(a.project.Folders, id)
}

// compactMenuRow draws a compact popover menu row: 14 DIP glyph + 13px label,
// optional 11px subtitle. Danger keeps the theme's red until highlighted.
func compactMenuRow(mc ui.MenuItemContent, icon *ui.SVG, label, subtitle string, danger bool) {
	c := mc.Context
	color := mc.Text
	if danger && !mc.Disabled && !mc.Highlighted {
		color = c.Theme().Danger
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(color)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, label).FontSize(13).SingleLine().TextColor(color)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11).SingleLine().TextColor(mc.Muted)
			}
		})
	})
}

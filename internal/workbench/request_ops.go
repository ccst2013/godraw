package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// requestDisplayName prefers an open draft's name, as the tree shows it.
func (a *App) requestDisplayName(folderID, requestID string) string {
	for _, t := range a.tabs {
		if t.folderID == folderID && t.request.ID == requestID {
			return t.request.Name
		}
	}
	if r, _, ok := a.requestLocation(requestID); ok {
		return r.Name
	}
	return ""
}

// requestCopyName gives the copy a free name: "<name> 副本", then " 2", "3"…
func (a *App) requestCopyName(requests []apifox.Request, folderID, name string) string {
	if strings.TrimSpace(name) == "" {
		name = "未命名接口"
	}
	taken := make(map[string]bool, len(requests))
	for _, r := range requests {
		taken[strings.ToLower(strings.TrimSpace(a.requestDisplayName(folderID, r.ID)))] = true
	}
	base := name + " 副本"
	candidate := base
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		candidate = fmt.Sprintf("%s %d", base, n)
	}
	return candidate
}

// cloneRequest copies every parameter slice; attachments stay shared, as the
// original product keeps them.
func cloneRequest(source apifox.Request, id, name string) apifox.Request {
	out := source
	out.ID, out.Name = id, name
	out.Params = append([]apifox.KV(nil), source.Params...)
	out.QueryParams = append([]apifox.KV(nil), source.QueryParams...)
	out.PathParams = append([]apifox.KV(nil), source.PathParams...)
	out.Cookies = append([]apifox.KV(nil), source.Cookies...)
	out.FormFields = append([]apifox.KV(nil), source.FormFields...)
	out.Headers = append([]apifox.KV(nil), source.Headers...)
	return out
}

// copyRequest duplicates a request right after itself, drafting state excluded,
// and opens the copy.
func (a *App) copyRequest(folderID, requestID string) {
	if folderID == "" {
		a.copyRootRequest(requestID)
		return
	}
	folder, ok := a.folderByID(folderID)
	if !ok {
		a.showToast("目录已不存在")
		return
	}
	index := -1
	var source apifox.Request
	for i, r := range folder.Requests {
		if r.ID == requestID {
			index, source = i, r
			break
		}
	}
	if index < 0 {
		a.showToast("接口已不存在")
		return
	}
	// An open draft is what the user sees, so it is what gets copied.
	for _, t := range a.tabs {
		if t.folderID == folderID && t.request.ID == requestID {
			source = t.request
			break
		}
	}
	id, err := apifox.NewID()
	if err != nil {
		a.showToast("无法生成接口标识")
		return
	}
	copied := cloneRequest(source, id, a.requestCopyName(folder.Requests, folder.ID, source.Name))
	folder.Requests = append(folder.Requests, apifox.Request{})
	copy(folder.Requests[index+2:], folder.Requests[index+1:])
	folder.Requests[index+1] = copied
	a.setFolderOpen("folder:"+folderID, true)
	a.requestSave()
	a.openRequest(folderID, id)
}

// copyRootRequest duplicates a root request right after itself.
func (a *App) copyRootRequest(requestID string) {
	index := -1
	var source apifox.Request
	for i, r := range a.project.Requests {
		if r.ID == requestID {
			index, source = i, r
			break
		}
	}
	if index < 0 {
		a.showToast("接口已不存在")
		return
	}
	for _, t := range a.tabs {
		if t.folderID == "" && t.request.ID == requestID {
			source = t.request
			break
		}
	}
	id, err := apifox.NewID()
	if err != nil {
		a.showToast("无法生成接口标识")
		return
	}
	copied := cloneRequest(source, id, a.requestCopyName(a.project.Requests, "", source.Name))
	a.project.Requests = append(a.project.Requests, apifox.Request{})
	copy(a.project.Requests[index+2:], a.project.Requests[index+1:])
	a.project.Requests[index+1] = copied
	a.requestSave()
	a.openRequest("", id)
}

// deleteRequestNow removes the confirmed request, its draft and its tab.
func (a *App) deleteRequestNow() {
	folderID, requestID := a.confirmRequestFolder, a.confirmRequestID
	a.confirmRequestFolder, a.confirmRequestID = "", ""
	if folderID == "" {
		a.deleteRootRequest(requestID)
		return
	}
	folder, ok := a.folderByID(folderID)
	if !ok {
		return
	}
	for i := 0; i < len(a.tabs); i++ {
		t := a.tabs[i]
		if t.folderID != folderID || t.request.ID != requestID {
			continue
		}
		if t.cancel != nil {
			t.cancel()
		}
		// Unlike closing, deleting drops the draft instead of merging it back.
		a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
		if i < a.activeTab {
			a.activeTab--
		}
		i--
	}
	kept := folder.Requests[:0]
	for _, r := range folder.Requests {
		if r.ID != requestID {
			kept = append(kept, r)
		}
	}
	folder.Requests = kept
	if a.activeTab >= len(a.tabs) {
		a.activeTab = len(a.tabs) - 1
	}
	if a.activeTab < 0 {
		a.activeTab = 0
	}
	a.requestSave()
}

// deleteRootRequest drops a root request, its tab and its draft.
func (a *App) deleteRootRequest(requestID string) {
	for i := 0; i < len(a.tabs); i++ {
		t := a.tabs[i]
		if t.folderID != "" || t.request.ID != requestID {
			continue
		}
		if t.cancel != nil {
			t.cancel()
		}
		a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
		if i < a.activeTab {
			a.activeTab--
		}
		i--
	}
	kept := a.project.Requests[:0]
	for _, r := range a.project.Requests {
		if r.ID != requestID {
			kept = append(kept, r)
		}
	}
	a.project.Requests = kept
	if a.activeTab >= len(a.tabs) {
		a.activeTab = len(a.tabs) - 1
	}
	if a.activeTab < 0 {
		a.activeTab = 0
	}
	a.requestSave()
}

// requestRowMenu is the ⋮ action on a request row, as the original product:
// 复制接口 / 删除接口…, acting on that row's own request.
func (a *App) requestRowMenu(c *ui.Context, folderID, requestID string, open *bool) {
	p := apiColors(c.Theme())
	name := a.requestDisplayName(folderID, requestID)
	if name == "" {
		name = "未命名接口"
	}
	pending := ""
	button := ui.ButtonBase(c.Key("request-menu:"+requestID)).Label(name+"接口操作").
		Size(24, 24).Radius(4).Padding(0).Background(ui.Transparent).BorderWidth(0)
	if button.Hovered() {
		button.Background(p.badge)
	}
	button.Children(func() { ui.Icon(c, iconDots).Size(14, 14).TextColor(p.faint) })
	button.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("复制接口").Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconCopy, "复制接口", "", false)
		}).Chosen() {
			pending = "copy"
		}
		m.Separator()
		if m.Item("删除接口…").Danger().Content(func(mc ui.MenuItemContent) {
			compactMenuRow(mc, iconTrash, "删除接口…", "", true)
		}).Chosen() {
			pending = "delete"
		}
	}, ui.PopoverMenuButtonOptions{
		Open:  open,
		Panel: func(panel ui.Element) { panel.Padding(4).Radius(8) },
		Item:  func(item ui.Element) { item.MinHeight(30).MinWidth(168).Padding(4, 10).Radius(6) },
	})
	switch pending {
	case "copy":
		a.copyRequest(folderID, requestID)
	case "delete":
		a.confirmRequestFolder, a.confirmRequestID = folderID, requestID
	}
}

// requestDialogs draws the delete-request confirmation.
func (a *App) requestDialogs(c *ui.Context) {
	if a.confirmRequestID == "" {
		return
	}
	theme := c.Theme()
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(460).Gap(theme.Space(2)).Children(func() {
			ui.Textf(c, "删除接口「%s」？", a.requestDisplayName(a.confirmRequestFolder, a.confirmRequestID))
			ui.Text(c, "将从当前目录删除此接口及其未保存草稿，关闭对应标签并取消正在发送的请求。已复制到测试场景的步骤和共享附件不会删除。").
				FontSize(12).TextColor(theme.TextMuted)
			ui.Row(c).Gap(theme.Space(2)).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.confirmRequestFolder, a.confirmRequestID = "", ""
				}
				if ui.PrimaryButton(c, "删除接口").Clicked() {
					a.deleteRequestNow()
				}
			})
		})
	})
	if !open {
		a.confirmRequestFolder, a.confirmRequestID = "", ""
	}
}

// closeTabDialogs asks before dropping a draft with unsaved changes.
func (a *App) closeTabDialogs(c *ui.Context) {
	if a.confirmCloseTab <= 0 {
		return
	}
	index := a.confirmCloseTab - 1
	if index >= len(a.tabs) {
		a.confirmCloseTab = 0
		return
	}
	p := apiColors(c.Theme())
	name := a.tabs[index].request.Name
	if name == "" {
		name = "未命名接口"
	}
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(420).Gap(12).Padding(2, 2).Children(func() {
			ui.Text(c, "接口未保存").FontSize(16).FontWeight(600).TextColor(p.ink)
			ui.Textf(c, "「%s」有未保存的变更，关闭标签会丢弃这些变更。", name).
				FontSize(apiFontBody).TextColor(p.muted).LineHeight(1.6)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Padding(4, 0).Children(func() {
				apiButton(c, "close-tab-cancel", "取消", p).Width(76).Children(func() {
					ui.Text(c, "取消").FontSize(apiFontBody)
				}).OnClick(func() { a.confirmCloseTab = 0 })
				apiPrimary(c, "close-tab-discard", "丢弃变更", p).Width(104).Children(func() {
					ui.Text(c, "丢弃变更").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
				}).OnClick(func() {
					closing := a.confirmCloseTab - 1
					a.confirmCloseTab = 0
					a.discardTab(closing)
				})
			})
		})
	})
	if !open {
		a.confirmCloseTab = 0
	}
}

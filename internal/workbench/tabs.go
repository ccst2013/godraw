package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// Editor pages of one open request.
const (
	PageParams = iota
	PageHeaders
	PageCookies
	PageBody
	PageAuth
)

// requestTab is one open request and what its editor holds. The draft lives
// here, not in the project, until a save merges it in.
type requestTab struct {
	folderID    string
	request     apifox.Request
	page        int
	paramPage   int // Query/Path visibility only; never serialized
	respPage    int
	response    responseViewState // response viewer state, not part of the draft
	formatErr   string
	bodyInput   ui.Handle
	timeoutText string
	dirty       bool // the draft differs from what is stored

	result  *apifox.RequestResult
	sending bool
	cancel  context.CancelFunc
	err     string
}

// tabs returns the open requests.
func (a *App) Tabs() []*requestTab { return a.tabs }

// ActiveTab returns the request on screen, nil when none is open.
func (a *App) ActiveTab() *requestTab {
	if a.activeTab < 0 || a.activeTab >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.activeTab]
}

// openRequest opens a request in a tab, or brings the open one forward.
func (a *App) openRequest(folderID, requestID string) {
	// Opening a request reveals its folder, as the original product does.
	if folderID != "" {
		a.setFolderOpen("folder:"+folderID, true)
	}
	for i, t := range a.tabs {
		if t.folderID == folderID && t.request.ID == requestID {
			a.activeTab = i
			return
		}
	}
	if folderID == "" {
		for _, r := range a.project.Requests {
			if r.ID != requestID {
				continue
			}
			a.tabs = append(a.tabs, &requestTab{request: r, timeoutText: fmt.Sprint(r.TimeoutMs)})
			a.activeTab = len(a.tabs) - 1
			return
		}
		return
	}
	for _, f := range a.project.Folders {
		if f.ID != folderID {
			continue
		}
		for _, r := range f.Requests {
			if r.ID != requestID {
				continue
			}
			a.tabs = append(a.tabs, &requestTab{
				folderID:    folderID,
				request:     r,
				timeoutText: fmt.Sprint(r.TimeoutMs),
			})
			a.activeTab = len(a.tabs) - 1
			a.folder = folderID
			return
		}
	}
}

// mergeTab writes a draft into the in-memory project.
func (a *App) mergeTab(tab *requestTab) {
	if tab == nil {
		return
	}
	if tab.folderID == "" {
		for i := range a.project.Requests {
			if a.project.Requests[i].ID == tab.request.ID {
				a.project.Requests[i] = tab.request
			}
		}
		return
	}
	for i := range a.project.Folders {
		if a.project.Folders[i].ID != tab.folderID {
			continue
		}
		for j := range a.project.Folders[i].Requests {
			if a.project.Folders[i].Requests[j].ID == tab.request.ID {
				a.project.Folders[i].Requests[j] = tab.request
			}
		}
	}
}

// closeTab closes one request's tab, cancelling its request. A draft without
// unsaved changes is merged back; a dirty one is discarded by discardTab.
func (a *App) closeTab(index int) {
	if index < 0 || index >= len(a.tabs) {
		return
	}
	closed := a.tabs[index]
	if cancel := closed.cancel; cancel != nil {
		cancel()
	}
	// A closed draft must remain in the in-memory project, even after a save failure.
	a.mergeTab(closed)
	a.tabs = append(a.tabs[:index], a.tabs[index+1:]...)
	if index < a.activeTab {
		a.activeTab--
	}
	if a.activeTab >= len(a.tabs) {
		a.activeTab = len(a.tabs) - 1
	}
	if a.activeTab < 0 {
		a.activeTab = 0
	}
}

// discardTab closes a tab without writing its draft into the project.
func (a *App) discardTab(index int) {
	if index < 0 || index >= len(a.tabs) {
		return
	}
	if cancel := a.tabs[index].cancel; cancel != nil {
		cancel()
	}
	a.tabs = append(a.tabs[:index], a.tabs[index+1:]...)
	if index < a.activeTab {
		a.activeTab--
	}
	if a.activeTab >= len(a.tabs) {
		a.activeTab = len(a.tabs) - 1
	}
	if a.activeTab < 0 {
		a.activeTab = 0
	}
	a.refreshDirty()
}

// refreshDirty clears the edited flag once no draft has unsaved changes.
func (a *App) refreshDirty() {
	for _, t := range a.tabs {
		if t.dirty {
			a.dirty = true
			return
		}
	}
	if !a.saving {
		a.dirty = false
	}
}

// saveTab writes one draft into the project and to disk.
func (a *App) saveTab(tab *requestTab) {
	if tab == nil {
		return
	}
	if !tab.dirty {
		a.showToast("配置无变化")
		return
	}
	a.mergeTab(tab)
	tab.dirty = false
	if err := a.flushNow(); err != nil {
		tab.dirty = true
		a.dirty = true
		tab.err = "保存失败：" + err.Error()
		return
	}
	if strings.HasPrefix(tab.err, "保存失败：") {
		tab.err = ""
	}
	a.flashSaved()
	a.refreshDirty()
}

// SaveCurrent routes the window's Save command without touching the other mode.
func (a *App) SaveCurrent() {
	if a.projectBusy || a.boardBusy {
		return
	}
	if a.page == PageBoard {
		a.BoardSave()
	} else {
		a.saveTab(a.ActiveTab())
	}
}

// closeTabsOf closes the tabs of requests a change removed.
func (a *App) closeTabsOf(keep func(folderID, requestID string) bool) {
	kept := a.tabs[:0]
	for _, t := range a.tabs {
		if keep(t.folderID, t.request.ID) {
			kept = append(kept, t)
			continue
		}
		if t.cancel != nil {
			t.cancel()
		}
	}
	a.tabs = kept
	if a.activeTab >= len(a.tabs) {
		a.activeTab = len(a.tabs) - 1
	}
	if a.activeTab < 0 {
		a.activeTab = 0
	}
}

// send runs the open request's draft on a worker, after saving it.
func (a *App) send(t *requestTab) {
	if t == nil || t.sending {
		return
	}
	// Sending never writes: the draft is what the user asked to send.
	request := t.request
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.sending = true
	t.err = ""
	t.result = nil
	t.response.clearPreview()
	go func() {
		result := a.svc.SendRequestContext(ctx, request)
		a.Update(func() {
			t.sending = false
			t.cancel = nil
			t.result = &result
			if result.Error != "" && !result.Cancelled {
				t.err = result.Error
				t.revealError(result.Error)
			}
		})
	}()
}

// cancelSend stops the request a tab is running.
func (a *App) cancelSend(t *requestTab) {
	if t != nil && t.cancel != nil {
		t.cancel()
	}
}

// revealError changes visibility only; validation remains in the request builder.
func (t *requestTab) revealError(message string) {
	switch {
	case strings.Contains(message, "Path"), strings.Contains(message, "路径"):
		t.page, t.paramPage = PageParams, 1
	case strings.Contains(message, "Query"):
		t.page, t.paramPage = PageParams, 0
	case strings.Contains(message, "Cookie"):
		t.page = PageCookies
	case strings.Contains(message, "鉴权"), strings.Contains(message, "API Key"):
		t.page = PageAuth
	case strings.Contains(message, "Body"), strings.Contains(message, "表单"), strings.Contains(message, "附件"), strings.Contains(message, "文件字段"):
		t.page = PageBody
	case strings.Contains(message, "请求头"):
		t.page = PageHeaders
	}
}

// requestStatus is a request's result in one line.
func requestStatus(result *apifox.RequestResult) string {
	switch {
	case result == nil:
		return ""
	case result.Cancelled:
		return "已取消"
	case result.Error != "":
		return result.Error
	}
	return fmt.Sprintf("%d %s · %d ms · %s", result.StatusCode, result.StatusText,
		result.DurationMs, humanBytes(result.SizeBytes))
}

// humanBytes writes a size the way a request panel does.
func humanBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
}

// requestName makes a name no other request in its folder has.
func requestName(folder apifox.Folder, base string) string {
	return requestNameIn(folder.Requests, base)
}

// requestNameIn gives a free name among one list of requests.
func requestNameIn(requests []apifox.Request, base string) string {
	names := make(map[string]bool, len(requests))
	for _, r := range requests {
		names[strings.ToLower(strings.TrimSpace(r.Name))] = true
	}
	name := base
	for n := 2; names[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	return name
}

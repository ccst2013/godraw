package workbench

import (
	"errors"
	"strings"
	"time"

	"godraw/internal/apifox"
)

// saveDelay is how long the workbench waits after the last edit before it
// writes the project to disk, as the React workbench debounced its saves.
const saveDelay = 400 * time.Millisecond

// loadProject reads the active project and the workspace's project list.
func (a *App) loadProject() {
	project, err := a.svc.GetProject()
	if err != nil {
		a.loadErr = err.Error()
		return
	}
	catalog, err := a.svc.ListProjects()
	if err != nil {
		a.loadErr = err.Error()
		return
	}
	a.loadErr = ""
	a.project = project
	a.catalog = catalog
	a.search = ""
}

// requestSave marks the project edited and schedules a write after the last
// edit settles. It runs on the UI thread.
func (a *App) requestSave() {
	a.dirty = true
	a.saveMu.Lock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(saveDelay, func() { a.Update(a.startSave) })
	a.saveMu.Unlock()
}

// tabEdited marks a draft as changed. Editing never writes by itself: the
// save button, ⌘S or closing without discarding does.
func (a *App) tabEdited(tab *requestTab) {
	if tab == nil {
		return
	}
	tab.dirty = true
	a.dirty = true
}

// startSave hands the project to a worker. It runs on the UI thread, so the
// flags it reads and writes need no lock.
func (a *App) startSave() {
	if a.projectBusy {
		return // A project switch owns the current immutable draft snapshot.
	}
	if a.saving {
		a.savePending = true
		return
	}
	a.saving = true
	a.saveErr = ""
	snapshot := a.snapshot()
	go func() {
		err := a.svc.SaveProject(snapshot)
		a.Update(func() {
			a.saving = false
			if err != nil {
				a.saveErr = err.Error()
				a.dirty = true
			} else {
				a.saveErr = ""
				a.dirty = false
			}
			if a.savePending {
				a.savePending = false
				a.startSave()
			}
		})
	}()
}

// flushNow writes the project on the calling goroutine and reports the error.
// The window calls it before closing, switching projects or sending a request.
func (a *App) flushNow() error {
	a.saveMu.Lock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
	}
	a.saveMu.Unlock()
	if err := a.svc.SaveProject(a.snapshot()); err != nil {
		a.saveErr = err.Error()
		a.dirty = true
		return err
	}
	a.dirty = false
	a.saveErr = ""
	return nil
}

// HasUnsaved reports whether the window must save before it closes.
func (a *App) HasUnsaved() bool { return a.dirty || a.saving }

// SaveState describes the save indicator.
func (a *App) SaveState() string {
	switch {
	case a.saveErr != "":
		return "保存失败：" + a.saveErr
	case a.saving:
		return "保存中…"
	case a.dirty:
		return "未保存"
	}
	return "已保存"
}

// visibleProjects filters the catalog by the search field's text.
func (a *App) visibleProjects() []apifox.ProjectSummary {
	query := strings.ToLower(strings.TrimSpace(a.search))
	if query == "" {
		return a.catalog.Projects
	}
	filtered := make([]apifox.ProjectSummary, 0, len(a.catalog.Projects))
	for _, p := range a.catalog.Projects {
		if strings.Contains(strings.ToLower(p.Name), query) {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

// reloadCatalog never discards the current draft or retries a mutation.
// Its error belongs to the page, not a dialog that may already have closed.
func (a *App) reloadCatalog() {
	catalog, err := a.svc.ListProjects()
	if err != nil {
		a.catalogErr = err.Error()
		return
	}
	a.catalog, a.catalogErr = catalog, ""
	if a.project.ID != "" {
		a.loadErr = ""
	}
}

// snapshot is what a save writes: the project with the open requests' drafts,
// as the React workbench's projectSnapshot did.
func (a *App) snapshot() apifox.Project {
	p := a.project
	folders := make([]apifox.Folder, len(p.Folders))
	copy(folders, p.Folders)
	for i := range folders {
		folders[i].Requests = append([]apifox.Request(nil), p.Folders[i].Requests...)
	}
	roots := append([]apifox.Request(nil), p.Requests...)
	for _, t := range a.tabs {
		if t.folderID == "" {
			for i := range roots {
				if roots[i].ID == t.request.ID {
					roots[i] = t.request
				}
			}
			continue
		}
		for i := range folders {
			if folders[i].ID != t.folderID {
				continue
			}
			for j := range folders[i].Requests {
				if folders[i].Requests[j].ID == t.request.ID {
					folders[i].Requests[j] = t.request
				}
			}
		}
	}
	p.Folders = folders
	p.Requests = roots
	return p
}

// shortTime trims an RFC 3339 timestamp to its date and time of day.
func shortTime(value string) string {
	if len(value) >= 16 {
		return value[:10] + " " + value[11:16]
	}
	return value
}

// Flush writes the project now: the window's close guard calls it.
func (a *App) Flush() error { return a.flushNow() }

// FlushForClose runs on the window thread. Never race a project write or a
// drawing operation, and keep the window open if either save fails.
func (a *App) FlushForClose() error {
	if a.projectBusy || a.saving {
		return errors.New("项目正在保存，请稍后重试")
	}
	if err := a.FlushBoard(); err != nil {
		return err
	}
	if a.HasUnsaved() {
		return a.Flush()
	}
	return nil
}

// Close closes the workbench window after a successful flush.
func (a *App) Close() {
	if a.win != nil {
		a.win.Close()
	}
}

// SaveError reports the last write's error, for the close guard.
func (a *App) SaveError() string { return a.saveErr }

// Toast shows a message in the window for a moment.
func (a *App) Toast(message string) { a.showToast(message) }

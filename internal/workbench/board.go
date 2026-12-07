package workbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"godraw/internal/app"
	"godraw/internal/doc"
)

// Direction one keeps a document list and a full editor for the current
// drawing. Each opened drawing owns its editor, including its undo history.
type boardDoc struct {
	path    string
	name    string
	drawing *doc.Drawing
	saved   *doc.Drawing
	info    os.FileInfo
	app     *app.App
	dirty   bool
	updated time.Time
	loadErr string
	saveErr string
}

// boardDir is also the directory MyGo's original Save dialog opened by default.
func boardDir() string {
	if dir, err := mygo.App.Path(mygo.PathDocuments); err == nil && dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Documents")
	}
	return ""
}

// runBoardIO serializes document operations. The worker reads or writes plain
// data; only its completion changes the editor, mode or document list.
func (a *App) runBoardIO(job func() func()) {
	a.boardBusy = true
	go func() {
		apply := job()
		a.Update(func() {
			a.boardBusy = false
			apply()
			a.openQueuedBoards()
		})
	}()
}

func (a *App) withBoardDocs(next func()) {
	if a.boardInit {
		next()
		return
	}
	dir := boardDir()
	a.runBoardIO(func() func() {
		var list []*boardDoc
		var err error
		if dir != "" {
			list, err = listBoardFiles(dir)
		}
		return func() {
			a.boardInit, a.boardDocs = true, list
			if err != nil && !os.IsNotExist(err) {
				a.showToast("读取文档目录失败：" + err.Error())
			}
			next()
		}
	})
}

func (a *App) newUntitledBoard() {
	name := "Untitled"
	for n := 2; ; n++ {
		taken := false
		for _, bd := range a.boardDocs {
			if strings.EqualFold(bd.name, name) {
				taken = true
				break
			}
		}
		if !taken {
			break
		}
		name = fmt.Sprintf("Untitled %d", n)
	}
	d := doc.New()
	bd := &boardDoc{name: name, drawing: d, saved: d}
	a.boardDocs = append(a.boardDocs, bd)
	a.boardIndex = len(a.boardDocs) - 1
	a.boardSearch = ""
	a.ensureBoardApp(bd)
}

func (a *App) currentBoard() *boardDoc {
	if a.boardIndex < 0 || a.boardIndex >= len(a.boardDocs) {
		return nil
	}
	return a.boardDocs[a.boardIndex]
}

// boardHost connects the drawing to the same native window as the API pages.
type boardHost struct {
	wb *App
	bd *boardDoc
}

func (h boardHost) Changed(d *doc.Drawing) {
	h.bd.drawing = d
	h.bd.dirty = !doc.Equal(d, h.bd.saved)
	h.bd.updated = time.Now()
}

func (h boardHost) Update(fn func()) { h.wb.Update(fn) }

func (h boardHost) Window() *mygo.Window { return h.wb.Window() }

func (a *App) ensureBoardApp(bd *boardDoc) {
	if bd != nil && bd.app == nil && bd.drawing != nil {
		bd.app = app.New(bd.drawing.Snapshot(), boardHost{wb: a, bd: bd})
		bd.app.Columns = true
		bd.app.Editor().Grid = true
	}
}

func (a *App) selectBoard(i int) {
	a.boardIndex = i
	bd := a.currentBoard()
	if bd == nil {
		a.newUntitledBoard()
		return
	}
	if bd.drawing != nil {
		a.ensureBoardApp(bd)
		return
	}
	path := bd.path
	a.runBoardIO(func() func() {
		file, err := readBoardFile(path)
		return func() {
			if err != nil {
				bd.loadErr = err.Error()
				return
			}
			bd.path, bd.info, bd.updated = file.path, file.info, file.info.ModTime()
			bd.drawing, bd.saved, bd.loadErr = file.drawing, file.drawing, ""
			a.ensureBoardApp(bd)
		}
	})
}

// Finish a live text or style edit before taking a snapshot for a transition.
func finishBoardEdit(bd *boardDoc) {
	if bd != nil && bd.app != nil {
		e := bd.app.Editor()
		e.StopEditing()
		e.CommitOpen()
	}
}

func (bd *boardDoc) file() boardFile {
	return boardFile{path: bd.path, drawing: bd.drawing, info: bd.info}
}

func (bd *boardDoc) didSave(file boardFile) {
	bd.path, bd.name, bd.info = file.path, boardFileName(file.path), file.info
	bd.saved = file.drawing
	// A background image insertion can finish while the file is being written.
	bd.dirty = !doc.Equal(bd.drawing, bd.saved)
	bd.updated, bd.saveErr = file.info.ModTime(), ""
}

func (a *App) saveBoardThen(bd *boardDoc, action string, next func()) {
	finishBoardEdit(bd)
	if bd == nil || !bd.dirty {
		next()
		return
	}
	file, dir, name := bd.file(), boardDir(), bd.name
	a.runBoardIO(func() func() {
		saved, err := writeBoardFile(dir, name, file)
		return func() {
			if err != nil {
				bd.saveErr = err.Error()
				a.showToast("保存失败" + action + "：" + bd.saveErr)
				return
			}
			bd.didSave(saved)
			if bd.dirty {
				a.showToast("保存期间有新改动，请重试")
				return
			}
			next()
		}
	})
}

// FlushBoard is the final close/quit barrier. It runs on the window thread,
// not concurrently with a frame or an in-flight file write.
func (a *App) FlushBoard() error {
	if a.boardBusy {
		return errors.New("白板正在读写文件，请稍后重试")
	}
	for _, bd := range a.boardDocs {
		finishBoardEdit(bd)
		if !bd.dirty {
			continue
		}
		saved, err := writeBoardFile(boardDir(), bd.name, bd.file())
		if err != nil {
			bd.saveErr = err.Error()
			return fmt.Errorf("%s：%w", bd.name, err)
		}
		bd.didSave(saved)
	}
	return nil
}

// BoardSave saves only the current drawing, not a hidden API draft.
func (a *App) BoardSave() {
	if a.page != PageBoard || a.boardBusy {
		return
	}
	bd := a.currentBoard()
	finishBoardEdit(bd)
	if bd == nil || bd.drawing == nil || !bd.dirty {
		a.showToast("文档无变化")
		return
	}
	a.saveBoardThen(bd, "", func() { a.showToast("画稿已保存") })
}

func (a *App) switchBoard(i int) {
	if a.boardBusy || i < 0 || i >= len(a.boardDocs) || i == a.boardIndex {
		return
	}
	a.saveBoardThen(a.currentBoard(), "，未切换", func() { a.selectBoard(i) })
}

func (a *App) closeBoard(i int) {
	if a.boardBusy || i < 0 || i >= len(a.boardDocs) {
		return
	}
	a.saveBoardThen(a.boardDocs[i], "，未关闭", func() {
		a.boardDocs = append(a.boardDocs[:i], a.boardDocs[i+1:]...)
		if len(a.boardDocs) == 0 {
			a.newUntitledBoard()
			return
		}
		if i < a.boardIndex {
			a.boardIndex--
		} else if i == a.boardIndex {
			a.selectBoard(min(i, len(a.boardDocs)-1))
		}
	})
}

// BoardNew is shared by the document list and the File menu.
func (a *App) BoardNew() {
	if a.boardBusy || a.projectBusy {
		return
	}
	a.withBoardDocs(func() {
		a.saveBoardThen(a.currentBoard(), "，未新建", func() {
			a.showBoard()
			a.newUntitledBoard()
		})
	})
}

func (a *App) openBoards(files []boardFile, readErr error) {
	if readErr != nil {
		a.showToast("打开失败：" + readErr.Error())
	}
	if len(files) == 0 || a.projectBusy {
		return
	}
	a.saveBoardThen(a.currentBoard(), "，未打开", func() {
		for _, file := range files {
			var chosen *boardDoc
			for i, bd := range a.boardDocs {
				if bd.path == file.path || (bd.info != nil && os.SameFile(bd.info, file.info)) {
					chosen, a.boardIndex = bd, i
					break
				}
			}
			if chosen == nil {
				chosen = &boardDoc{path: file.path, name: boardFileName(file.path)}
				a.boardDocs = append(a.boardDocs, chosen)
				a.boardIndex = len(a.boardDocs) - 1
			}
			if chosen.drawing == nil {
				chosen.path = file.path
				chosen.drawing, chosen.saved, chosen.info = file.drawing, file.drawing, file.info
				chosen.updated, chosen.loadErr = file.info.ModTime(), ""
			}
		}
		a.showBoard()
		a.boardSearch = ""
		a.ensureBoardApp(a.currentBoard())
	})
}

// BoardOpenPaths accepts drawing files from the CLI, Finder, a picker or drop.
// A second file-open event during a read is queued in this same window.
func (a *App) BoardOpenPaths(paths []string) {
	a.boardOpenQueue = append(a.boardOpenQueue, paths...)
	a.openQueuedBoards()
}

func (a *App) openQueuedBoards() {
	if a.boardBusy || a.projectBusy || len(a.boardOpenQueue) == 0 {
		return
	}
	paths := a.boardOpenQueue
	a.boardOpenQueue = nil
	a.withBoardDocs(func() {
		a.runBoardIO(func() func() {
			files, err := loadBoardFiles(paths)
			return func() { a.openBoards(files, err) }
		})
	})
}

func (a *App) BoardOpenDialog() {
	if a.boardBusy || a.projectBusy {
		return
	}
	win := a.Window()
	dir := boardDir()
	a.runBoardIO(func() func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: "打开白板", DefaultPath: dir, Multiple: true,
			Filters: []mygo.FileFilter{{Name: "tldraw Drawing", Extensions: []string{"tldr"}}},
		})
		return func() {
			if err != nil {
				a.showToast("打开失败：" + err.Error())
				return
			}
			a.BoardOpenPaths(paths)
		}
	})
}

// BoardSaveAsDialog can rescue a drawing whose original no longer matches
// the on-disk file. It cannot replace another open drawing.
func (a *App) BoardSaveAsDialog() {
	bd := a.currentBoard()
	if a.page != PageBoard || a.boardBusy || bd == nil || bd.drawing == nil {
		return
	}
	finishBoardEdit(bd)
	win, defaultPath := a.Window(), bd.path
	if defaultPath == "" {
		defaultPath = filepath.Join(boardDir(), bd.name+".tldr")
	}
	a.runBoardIO(func() func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: win, Title: "另存白板", DefaultPath: defaultPath,
			Filters: []mygo.FileFilter{{Name: "tldraw Drawing", Extensions: []string{"tldr"}}},
		})
		var target boardFile
		if err == nil && path != "" {
			target, err = boardSaveTarget(path)
		}
		return func() {
			if err != nil {
				a.showToast("另存失败：" + err.Error())
				return
			}
			if target.path != "" {
				a.saveBoardAs(bd, target)
			}
		}
	})
}

func (a *App) saveBoardAs(bd *boardDoc, target boardFile) {
	for _, other := range a.boardDocs {
		if other.path == target.path || (other.info != nil && target.info != nil && os.SameFile(other.info, target.info)) {
			if other == bd {
				a.BoardSave()
			} else {
				a.showToast("此文件已在白板打开，请选择另一位置")
			}
			return
		}
	}
	target.drawing = bd.drawing
	a.runBoardIO(func() func() {
		saved, err := writeBoardFile("", "", target)
		return func() {
			if err != nil {
				a.showToast("另存失败：" + err.Error())
				return
			}
			bd.didSave(saved)
			a.boardSearch = ""
			if bd.dirty {
				a.showToast("已另存画稿，仍有新改动未保存")
			} else {
				a.showToast("画稿已另存")
			}
		}
	})
}

// EnterBoard leaves the API page and its request drafts in memory.
func (a *App) EnterBoard() {
	if a.page == PageBoard || a.boardBusy || a.projectBusy {
		return
	}
	a.showBoard()
	a.withBoardDocs(func() { a.selectBoard(a.boardIndex) })
}

func (a *App) showBoard() {
	if a.page != PageBoard {
		a.boardReturn, a.page = a.page, PageBoard
	}
}

// EnterAPI returns to the same API page after the drawing has been saved.
func (a *App) EnterAPI() {
	if a.page != PageBoard || a.boardBusy {
		return
	}
	a.saveBoardThen(a.currentBoard(), "，未切换", func() {
		if a.boardReturn == "" {
			a.page = PageProjects
		} else {
			a.page = a.boardReturn
		}
	})
}

func (a *App) BoardApp() *app.App {
	if bd := a.currentBoard(); a.page == PageBoard && !a.boardBusy && bd != nil {
		return bd.app
	}
	return nil
}

func (a *App) BoardSaveState() string {
	if a.boardBusy {
		return "文件处理中…"
	}
	bd := a.currentBoard()
	switch {
	case bd == nil:
		return "无文档"
	case bd.loadErr != "":
		return "打开失败"
	case bd.saveErr != "":
		return "保存失败"
	case bd.dirty:
		return "未保存"
	case bd.path == "":
		return "新文档"
	default:
		return "已保存"
	}
}

func (a *App) DropBoardImages(paths []string, x, y float64) {
	ap := a.BoardApp()
	if ap == nil {
		a.showToast("白板未就绪，无法插入图片")
		return
	}
	ap.DropFiles(paths, x, y)
}

func (a *App) boardPage(c *ui.Context) {
	a.boardSidebar(c)
	bd := a.currentBoard()
	switch {
	case bd != nil && bd.app != nil:
		// Scope retained controls to the document, not its current list position.
		ui.Row(c.Key(bd)).Grow(1).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).
			Children(func() { bd.app.View(c) })
	case bd != nil && bd.loadErr != "" && !a.boardBusy:
		ui.Column(c).Grow(1).MinWidth(0).Center().Padding(24).Gap(8).Children(func() {
			p := apiColors(c.Theme())
			ui.Text(c, "打开文档失败").FontSize(16).Bold()
			ui.Text(c, bd.loadErr).FontSize(12).TextColor(p.muted)
			apiTextButton(c, "board-retry", "重试打开", p).OnClick(func() { a.selectBoard(a.boardIndex) })
		})
	default:
		ui.Column(c).Grow(1).MinWidth(0).Center().Children(func() {
			ui.Text(c, "正在读取文档…").FontSize(13).TextColor(apiColors(c.Theme()).muted)
		})
	}
}

const boardSidebarWidth = 220

func (a *App) boardSidebar(c *ui.Context) {
	p := apiColors(c.Theme())
	ui.Column(c.Key("board-docs")).Width(boardSidebarWidth).Shrink(0).Label("文档栏").
		Background(p.sidebar).BorderEndWidth(1).BorderColor(p.line).Children(func() {
		ui.Row(c).Height(44).Shrink(0).Padding(0, 12).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			ui.Text(c, fmt.Sprintf("文档 %d", len(a.boardDocs))).FontSize(12).TextColor(p.muted)
			ui.Spacer(c).Grow(1)
			a.apiIconButton(c, "board-open-file", "打开文档", iconFolder, a.BoardOpenDialog)
			a.apiIconButton(c, "board-new", "新建文档", iconPlus, a.BoardNew)
		})
		ui.TextInput(c.Key("board-search"), &a.boardSearch).Search().Height(30).Margin(8, 10).
			FontSize(12).Radius(6).Background(p.paper).Border(1, p.line).TextColor(p.ink).
			Label("搜索文档").Placeholder("搜索文档")
		ui.Scroll(c.Key("board-list")).Grow(1).MinHeight(0).Label("文档列表").Children(func() {
			ui.Column(c).Padding(4).Gap(2).Children(func() {
				query, count := strings.ToLower(strings.TrimSpace(a.boardSearch)), 0
				for i, bd := range a.boardDocs {
					if !strings.Contains(strings.ToLower(bd.name), query) {
						continue
					}
					count++
					a.boardItem(c, i, bd, p)
				}
				if count == 0 && query != "" {
					ui.Text(c, "没有匹配的文档").Padding(8).FontSize(12).TextColor(p.muted)
				}
			})
		})
	})
}

func (a *App) boardItem(c *ui.Context, i int, bd *boardDoc, p apiPalette) {
	row := ui.Row(c.Key(bd)).FillWidth().Padding(2).Radius(6).AlignItems(ui.Center)
	switch {
	case i == a.boardIndex:
		row.Background(p.selected)
	case row.Hovered():
		row.Background(p.badge)
	}
	row.Children(func() {
		b := ui.ButtonBase(c.Key("board-open")).Grow(1).MinWidth(0).Disabled(a.boardBusy).
			Padding(5, 8).Radius(4).Justify(ui.Start).Label(bd.name).Tooltip(bd.name)
		if b.Pressed() {
			b.Background(p.rowLine)
		}
		b.Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, bd.name).FontSize(13).FontWeight(500).SingleLine().Ellipsis("…").TextColor(p.ink)
				ui.Text(c, boardMeta(bd)).FontSize(11).SingleLine().Ellipsis("…").TextColor(p.muted)
			})
		})
		b.OnClick(func() { a.switchBoard(i) })
		a.apiIconButton(c, "board-close", "关闭文档 "+bd.name, iconX, func() { a.closeBoard(i) })
	})
}

func boardMeta(bd *boardDoc) string {
	if bd.loadErr != "" {
		return "打开失败"
	}
	if bd.saveErr != "" {
		return "保存失败"
	}
	var parts []string
	if bd.drawing != nil {
		parts = append(parts, fmt.Sprintf("%d 形状", len(bd.drawing.Shapes)))
	}
	if bd.dirty {
		parts = append(parts, "未保存")
	} else if !bd.updated.IsZero() {
		parts = append(parts, bd.updated.Format("01-02 15:04"))
	} else {
		parts = append(parts, "新文档")
	}
	return strings.Join(parts, " · ")
}

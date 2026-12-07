package workbench

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"godraw/internal/doc"
	"godraw/internal/geo"
)

// boardDocsDir points the board's documents at a temp dir, so tests never
// touch the user's real Documents folder.
func boardDocsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathDocuments, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathDocuments, "") })
	return dir
}

// newBoardTest starts the unified window's workbench in board mode, with an
// empty documents directory: one untitled drawing comes up.
func newBoardTest(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	dir := boardDocsDir(t)
	a, tt := newTest(t, 1440, 900)
	a.EnterBoard()
	waitBoardIO(t, a, tt)
	return a, tt, dir
}

func waitBoardIO(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	waitForFrame(t, tt, func() bool { return !a.boardBusy && len(a.boardOpenQueue) == 0 })
}

// makeBoardDirty edits the current document's snapshot directly, as a shape
// drawn on its canvas would.
func makeBoardDirty(a *App) *boardDoc {
	bd := a.currentBoard()
	d := bd.drawing.Snapshot()
	s := doc.NewShape(doc.NewID("shape"), doc.TypeGeo)
	s.Parent, s.Index = "page:page", doc.FirstIndex
	d.Shapes[s.ID] = s
	bd.drawing, bd.dirty = d, true
	return bd
}

func TestBoardModeHidesRailAndEnvironment(t *testing.T) {
	_, tt, _ := newBoardTest(t)
	for _, label := range []string{"项目管理", "接口", "环境", "场景", "Mock"} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("the rail item %q still shows in board mode", label)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleComboBox, "选择环境"); ok {
		t.Error("the environment picker still shows in board mode")
	}
	for _, label := range []string{"白板", "API 工作台", "文档栏", "搜索文档"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("board mode is missing %q", label)
		}
	}
	if _, ok := tt.Find("新文档"); !ok {
		t.Error("the top bar must not show a new drawing as saved")
	}
	if tt.FramePending() {
		t.Error("the board does not settle")
	}
}

func TestBoardModeTabsSwitchInPlace(t *testing.T) {
	a, tt, _ := newBoardTest(t)
	clickControl(t, tt, ui.RoleButton, "API 工作台")
	if a.Page() != PageProjects {
		t.Fatalf("page = %q after the API tab", a.Page())
	}
	if _, ok := tt.Find("项目管理"); !ok {
		t.Fatal("the rail did not come back")
	}
	clickControl(t, tt, ui.RoleButton, "白板")
	if a.Page() != PageBoard {
		t.Fatalf("page = %q after the board tab", a.Page())
	}
}

func TestBoardSidebarGeometry(t *testing.T) {
	_, tt, _ := newBoardTest(t)
	sidebar := layoutBox(t, tt, "文档栏")
	assertNear(t, "sidebar X", sidebar.X, 0)
	assertNear(t, "sidebar Y", sidebar.Y, topBarHeight+1)
	assertNear(t, "sidebar W", sidebar.W, boardSidebarWidth)
	assertNear(t, "sidebar H", sidebar.H, 900-topBarHeight-1)
	tools := layoutBox(t, tt, "白板工具行")
	assertNear(t, "tools X", tools.X, boardSidebarWidth)
	assertNear(t, "tools Y", tools.Y, topBarHeight+1)
	assertNear(t, "tools H", tools.H, 44)
	status := layoutBox(t, tt, "白板状态条")
	assertNear(t, "status H", status.H, 32)
	assertNear(t, "status bottom", status.Y+status.H, 900)
	style := layoutBox(t, tt, "样式面板列")
	assertNear(t, "style W", style.W, 260)
	assertNear(t, "style X", style.X, 1440-260)
	canvas := layoutBox(t, tt, "画布区")
	assertNear(t, "canvas Y", canvas.Y, topBarHeight+1+44)
	assertNear(t, "canvas bottom", canvas.Y+canvas.H, status.Y)
	search, ok := tt.AccessByRole(ui.RoleTextField, "搜索文档")
	if !ok {
		t.Fatal("the document search field is missing")
	}
	assertNear(t, "search H", search.Bounds.H, 30)
}

func TestBoardSearchFiltersDocuments(t *testing.T) {
	a, tt, _ := newBoardTest(t)
	a.currentBoard().name = "Alpha"
	a.BoardNew()
	tt.Frame()
	a.currentBoard().name = "beta"
	tt.Frame()
	a.boardSearch = "ALP"
	tt.Frame()
	if _, ok := tt.Find("Alpha"); !ok {
		t.Error("the search dropped the matching document")
	}
	if _, ok := tt.Find("beta"); ok {
		t.Error("the search kept a document that does not match")
	}
	a.boardSearch = ""
	tt.Frame()
	if _, ok := tt.Find("beta"); !ok {
		t.Error("clearing the search did not bring the document back")
	}
}

func TestBoardSwitchFlushesFirst(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	a.BoardNew()
	tt.Frame()
	a.switchBoard(0)
	tt.Frame()
	bd := makeBoardDirty(a)
	a.switchBoard(1)
	waitBoardIO(t, a, tt)
	if a.boardIndex != 1 {
		t.Fatalf("boardIndex = %d, the switch did not happen", a.boardIndex)
	}
	data, err := os.ReadFile(filepath.Join(dir, bd.name+".tldr"))
	if err != nil {
		t.Fatalf("the switch did not save the document: %v", err)
	}
	d, err := doc.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shapes) != 1 {
		t.Errorf("%d shapes in the saved file", len(d.Shapes))
	}
	if bd.dirty {
		t.Error("the document stayed dirty after the flush")
	}
}

func TestBoardCloseDocFlushesFirst(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	bd := makeBoardDirty(a)
	name := bd.name
	clickControl(t, tt, ui.RoleButton, "关闭文档 "+name)
	waitBoardIO(t, a, tt)
	if len(a.boardDocs) != 1 {
		t.Fatalf("%d documents after the close, want the untitled replacement", len(a.boardDocs))
	}
	if a.boardDocs[0] == bd {
		t.Error("the closed document is still in the set")
	}
	if _, err := os.Stat(filepath.Join(dir, name+".tldr")); err != nil {
		t.Errorf("the close did not save the document: %v", err)
	}
}

func TestBoardSaveShortcutWritesCurrent(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	bd := makeBoardDirty(a)
	tt.Key(ui.Cmd, ui.KeyS)
	waitBoardIO(t, a, tt)
	if bd.dirty {
		t.Error("⌘S left the document dirty")
	}
	if bd.path != filepath.Join(dir, bd.name+".tldr") {
		t.Errorf("path = %q, want the documents directory", bd.path)
	}
	if _, err := os.Stat(bd.path); err != nil {
		t.Errorf("⌘S wrote no file: %v", err)
	}
}

func TestBoardFlushFailureBlocksSwitch(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	a.BoardNew()
	tt.Frame()
	a.switchBoard(0)
	tt.Frame()
	bd := a.currentBoard()
	bd.path = filepath.Join(dir, "blocked")
	if err := os.Mkdir(bd.path, 0o755); err != nil {
		t.Fatal(err)
	}
	bd.dirty = true
	a.switchBoard(1)
	waitBoardIO(t, a, tt)
	if a.boardIndex != 0 {
		t.Fatalf("boardIndex = %d, the failed flush must block the switch", a.boardIndex)
	}
	if !tt.HasText("保存失败") {
		t.Error("the failed flush said nothing")
	}
}

func TestBoardEmptyUntitledStaysOffDisk(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	a.EnterAPI()
	tt.Frame()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the empty untitled drawing reached the disk: %d files", len(entries))
	}
}

func TestBoardWindowCloseFlushesAll(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	a.BoardNew()
	tt.Frame()
	for i := range a.boardDocs {
		bd := a.boardDocs[i]
		d := bd.drawing.Snapshot()
		s := doc.NewShape(doc.NewID("shape"), doc.TypeGeo)
		s.Parent, s.Index = "page:page", doc.FirstIndex
		d.Shapes[s.ID] = s
		bd.drawing, bd.dirty = d, true
	}
	if err := a.FlushForClose(); err != nil {
		t.Fatal(err)
	}
	for _, bd := range a.boardDocs {
		if bd.dirty {
			t.Errorf("the flush left %q unsaved", bd.name)
		}
	}
	for _, name := range []string{"Untitled.tldr", "Untitled 2.tldr"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
}

func TestBoardKeepsAPISelection(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	boardDocsDir(t)
	seedLayoutData(a)
	a.page = PageAPIs
	tt.Frame()
	tab := a.ActiveTab()
	if tab == nil {
		t.Fatal("no open request to keep")
	}
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	const draftURL = "https://example.invalid/draft"
	tab.request.URL = draftURL
	a.tabEdited(tab)
	a.EnterBoard()
	waitBoardIO(t, a, tt)
	if a.Page() != PageBoard {
		t.Fatalf("page = %q", a.Page())
	}
	makeBoardDirty(a)
	tt.Key(ui.Cmd, ui.KeyS)
	waitBoardIO(t, a, tt)
	disk, err := a.svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	if got := disk.Folders[0].Requests[0].URL; got != "https://example.invalid/users/me" {
		t.Fatalf("saving a drawing committed an API draft: %q", got)
	}
	a.EnterAPI()
	tt.Frame()
	if a.Page() != PageAPIs {
		t.Fatalf("page = %q, the API page was not kept", a.Page())
	}
	if a.ActiveTab() != tab {
		t.Error("the open request's tab was not kept")
	}
	if !tab.dirty || tab.request.URL != draftURL {
		t.Error("the API draft was not kept in memory")
	}
}

func TestBoardDrawingMarksDirtyAndSaves(t *testing.T) {
	a, tt, dir := newBoardTest(t)
	// A rectangle drawn on the inset canvas: the tools row sits at 47+44.
	tt.Key(0, ui.KeyR)
	tt.Press(300, 200)
	tt.Move(350, 240)
	tt.Move(400, 280)
	tt.Release(400, 280)
	tt.Frame()
	bd := a.currentBoard()
	if len(bd.drawing.Shapes) != 1 {
		t.Fatalf("%d shapes after the drag", len(bd.drawing.Shapes))
	}
	if !bd.dirty {
		t.Fatal("the drawn shape did not mark the document dirty")
	}
	if _, ok := tt.Find("未保存"); !ok {
		t.Error("the top bar does not show the dirty state")
	}
	tt.Key(ui.Cmd, ui.KeyS)
	waitBoardIO(t, a, tt)
	if _, err := os.Stat(filepath.Join(dir, bd.name+".tldr")); err != nil {
		t.Errorf("the drawn document was not saved: %v", err)
	}
	if _, ok := tt.Find("已保存"); !ok {
		t.Error("the top bar does not show the saved state")
	}
}

func writeBoardFixture(t *testing.T, path string, d *doc.Drawing) {
	t.Helper()
	var buf bytes.Buffer
	if err := doc.Write(&buf, d); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBoardOpensQueuedFilesInPlace(t *testing.T) {
	dir := boardDocsDir(t)
	first := filepath.Join(dir, "First.tldr")
	second := filepath.Join(t.TempDir(), "Second.tldr")
	writeBoardFixture(t, first, doc.New())
	writeBoardFixture(t, second, doc.New())
	a, tt := newTest(t, 1440, 900)
	a.page = PageAPIs
	a.BoardOpenPaths([]string{first})
	a.BoardOpenPaths([]string{second, second})
	waitBoardIO(t, a, tt)
	if a.Page() != PageBoard || len(a.boardDocs) != 2 || a.currentBoard().name != "Second" {
		t.Fatalf("mode %q, documents %d, current %v", a.Page(), len(a.boardDocs), a.currentBoard())
	}
	a.EnterAPI()
	tt.Frame()
	if a.Page() != PageAPIs {
		t.Fatalf("return mode = %q", a.Page())
	}
}

func TestBoardSaveConflictKeepsBothVersions(t *testing.T) {
	dir := boardDocsDir(t)
	path := filepath.Join(dir, "Original.tldr")
	writeBoardFixture(t, path, doc.New())
	a, tt := newTest(t, 1440, 900)
	a.EnterBoard()
	waitBoardIO(t, a, tt)
	bd := makeBoardDirty(a)
	external := doc.New()
	external.Pages[0].Name = "Externally changed"
	writeBoardFixture(t, path, external)

	clickControl(t, tt, ui.RoleButton, "API 工作台")
	waitBoardIO(t, a, tt)
	if a.Page() != PageBoard || a.currentBoard() != bd || !bd.dirty || bd.saveErr == "" {
		t.Fatal("a conflict must block leaving the modified drawing")
	}
	if err := a.FlushForClose(); err == nil {
		t.Fatal("a conflict must block closing the window")
	}
	file, err := readBoardFile(path)
	if err != nil || file.drawing.Pages[0].Name != "Externally changed" || len(file.drawing.Shapes) != 0 {
		t.Fatalf("the external version was changed: %v", err)
	}

	copyPath := filepath.Join(dir, "Saved copy.tldr")
	target, err := boardSaveTarget(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	a.saveBoardAs(bd, target)
	waitBoardIO(t, a, tt)
	file, err = readBoardFile(copyPath)
	if err != nil || len(file.drawing.Shapes) != 1 || bd.dirty || bd.saveErr != "" {
		t.Fatalf("Save As did not keep the in-memory version: %v", err)
	}
}

func TestBoardBadDrawingCanBeRetried(t *testing.T) {
	dir := boardDocsDir(t)
	path := filepath.Join(dir, "Broken.tldr")
	if err := os.WriteFile(path, []byte("not a drawing"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tt := newTest(t, 1440, 900)
	a.EnterBoard()
	waitBoardIO(t, a, tt)
	if a.BoardApp() != nil || !tt.HasText("打开文档失败") || a.BoardSaveState() != "打开失败" {
		t.Fatal("a damaged file was not shown as a load failure")
	}
	writeBoardFixture(t, path, doc.New())
	clickControl(t, tt, ui.RoleButton, "重试打开")
	waitBoardIO(t, a, tt)
	if a.BoardApp() == nil || a.BoardSaveState() != "已保存" {
		t.Fatal("retry did not load the repaired file")
	}
}

func TestBoardLayoutAtSupportedWindowSizes(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1440, 900}, {1024, 680}} {
		name := fmt.Sprintf("%dx%d", size.w, size.h)
		t.Run(name, func(t *testing.T) {
			dir := boardDocsDir(t)
			d := doc.New()
			index := doc.FirstIndex
			for _, spec := range []struct {
				x            float64
				label, color string
			}{{38, "接口请求", "blue"}, {300, "响应校验", "green"}} {
				s := doc.NewShape(doc.NewID("shape"), doc.TypeGeo)
				s.Parent, s.Index = d.Pages[0].ID, index
				s.X, s.Y, s.W, s.H = spec.x, 74, 166, 76
				s.Color, s.Dash, s.Fill = spec.color, "solid", "semi"
				s.SetText(spec.label)
				d.Shapes[s.ID] = s
				index = doc.IndexBetween(index, "")
			}
			arrow := doc.NewShape(doc.NewID("shape"), doc.TypeArrow)
			arrow.Parent, arrow.Index, arrow.X, arrow.Y = d.Pages[0].ID, index, 204, 112
			arrow.End, arrow.Dash = geo.V(96, 0), "solid"
			d.Shapes[arrow.ID] = arrow
			path := filepath.Join(dir, "接口联调草图.tldr")
			writeBoardFixture(t, path, d)
			writeBoardFixture(t, filepath.Join(dir, "随手记录.tldr"), doc.New())

			a, tt := newTest(t, size.w, size.h)
			a.BoardOpenPaths([]string{path})
			waitBoardIO(t, a, tt)
			if a.BoardApp() == nil || len(a.currentBoard().drawing.Shapes) != 3 {
				t.Fatal("the fixture drawing was not opened")
			}
			canvas := layoutBox(t, tt, "画布区")
			tools := layoutBox(t, tt, "白板工具行")
			status := layoutBox(t, tt, "白板状态条")
			style := layoutBox(t, tt, "样式面板列")
			assertNear(t, "canvas width", canvas.W, float32(size.w)-220-260)
			assertNear(t, "canvas starts below the tools", canvas.Y, tools.Y+tools.H)
			assertNear(t, "canvas ends above the status strip", canvas.Y+canvas.H, status.Y)
			assertNear(t, "style panel starts after the canvas", style.X, canvas.X+canvas.W)
			for _, label := range []string{"Select — V", "Undo — ⌘Z", "Geo shapes", "Keep tool selected — Q"} {
				assertInside(t, label, layoutBox(t, tt, label), tools)
			}
			assertInside(t, "more actions", layoutBox(t, tt, "更多白板操作"), status)
			layoutSnapshot(t, tt, "whiteboard-"+name)
			clickControl(t, tt, ui.RoleButton, "样式面板")
			assertNear(t, "canvas after hiding styles", layoutBox(t, tt, "画布区").W, float32(size.w)-220)
		})
	}
}

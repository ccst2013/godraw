package workbench

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// waitForFrame polls until cond holds, driving frames meanwhile.
func waitForFrame(t *testing.T, tt *ui.Tester, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition did not hold")
}

func TestAPIsPageCreatesFoldersAndRequests(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("用户")
	tt.Frame()
	clickFolderOK(t, tt)
	if len(a.project.Folders) != 1 || a.project.Folders[0].Name != "用户" {
		t.Fatalf("folders = %+v", a.project.Folders)
	}
	if _, ok := tt.Find("用户"); !ok {
		t.Fatal("the folder did not show in the tree")
	}
	addRequestHere(t, a, tt)
	if a.ActiveTab() == nil {
		t.Fatal("no request tab opened")
	}
	if got := a.ActiveTab().request.Name; got != "新接口" {
		t.Fatalf("request name = %q", got)
	}
	if _, ok := tt.Find("新接口"); !ok {
		t.Fatal("the request did not show")
	}
	// A second request in the same folder takes the next name.
	addRequestHere(t, a, tt)
	if got := a.ActiveTab().request.Name; got != "新接口 2" {
		t.Fatalf("second request name = %q", got)
	}
}

func TestAPIsPageSendsAndShowsResponse(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("账单")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"items":[1,2]}`))
	}))
	defer server.Close()

	tab := a.ActiveTab()
	tab.request.URL = server.URL + "/items"
	tt.Frame()
	click(t, tt, "发送")
	waitForFrame(t, tt, func() bool { return tab.result != nil })
	if tab.result.StatusCode != 200 || tab.result.Error != "" {
		t.Fatalf("result = %+v", tab.result)
	}
	if _, ok := tt.Find("响应"); !ok {
		t.Fatal("the response panel is missing")
	}
	if tab.result.Body != `{"ok":true,"items":[1,2]}` {
		t.Fatalf("body = %q", tab.result.Body)
	}
	for _, view := range []struct {
		label, field string
		page         int
	}{
		{"响应 Body 页签", "响应 Body 只读内容", 0}, {"响应头", "响应头表格", 1}, {"实际请求", "请求快照", 2},
	} {
		click(t, tt, view.label)
		if tab.respPage != view.page {
			t.Fatalf("response view = %d, want %d", tab.respPage, view.page)
		}
		if _, ok := tt.Find(view.field); !ok {
			t.Fatalf("read-only response view %q missing", view.label)
		}
	}
	// The draft reached the disk with the sent URL.
	if err := a.Flush(); err != nil {
		t.Fatal(err)
	}
	saved, err := a.svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	var savedURL string
	for _, f := range saved.Folders {
		for _, r := range f.Requests {
			if r.ID == tab.request.ID {
				savedURL = r.URL
			}
		}
	}
	if savedURL != tab.request.URL {
		t.Fatalf("saved url = %q, want %q", savedURL, tab.request.URL)
	}
}

func TestFolderSearchKeepsAncestors(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "父", "")
	createFolderInside(t, tt, "子", "父")
	a.treeSearch = "子"
	tt.Frame()
	if _, ok := tt.Find("父"); !ok {
		t.Fatal("the ancestor is not shown for a matching descendant")
	}
	a.treeSearch = "没有这个"
	tt.Frame()
	if _, ok := tt.Find("父"); ok {
		t.Fatal("the tree shows a folder that does not match")
	}
}

func TestDeletingAFolderClosesItsTabs(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("临时")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	if len(a.tabs) != 1 {
		t.Fatalf("tabs = %d", len(a.tabs))
	}
	clickControl(t, tt, ui.RoleMenuButton, "临时目录操作")
	if err := tt.ChooseMenuItem("删除目录…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForFrame(t, tt, func() bool {
		_, ok := tt.Find("确认删除")
		return ok
	})
	if a.confirmFolder == "" {
		t.Fatal("the delete dialog did not open")
	}
	click(t, tt, "确认删除")
	if len(a.project.Folders) != 0 {
		t.Fatalf("folders = %+v", a.project.Folders)
	}
	if len(a.tabs) != 0 {
		t.Fatalf("tabs = %d", len(a.tabs))
	}
}

func TestTabsOpenAndClose(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("标签")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	addRequestHere(t, a, tt)
	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %d", len(a.tabs))
	}
	box, ok := tt.Find("×")
	if !ok {
		t.Fatal("no close button")
	}
	tt.ClickAt(box.X, box.Y)
	tt.Frame()
	if len(a.tabs) != 1 {
		t.Fatalf("tabs = %d after closing", len(a.tabs))
	}
	// ⌘S writes the draft without waiting for the debounce.
	a.ActiveTab().request.URL = "https://example.com/saved"
	tt.Command("save")
	if err := a.Flush(); err != nil {
		t.Fatal(err)
	}
	saved, err := a.svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	var url string
	for _, f := range saved.Folders {
		for _, r := range f.Requests {
			if r.ID == a.ActiveTab().request.ID {
				url = r.URL
			}
		}
	}
	if url != "https://example.com/saved" {
		t.Fatalf("saved url = %q", url)
	}
}

func TestFolderRowMenuActsOnItsOwnFolder(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	for _, name := range []string{"订单", "账单"} {
		clickControl(t, tt, ui.RoleButton, "新建目录")
		tt.Type(name)
		tt.Frame()
		clickFolderOK(t, tt)
	}
	// Select the first folder: its row menu must act on it, not on the last one.
	click(t, tt, "订单")
	clickControl(t, tt, ui.RoleMenuButton, "订单目录操作")
	if err := tt.ChooseMenuItem("添加接口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.project.Folders) != 2 {
		t.Fatalf("folders = %d", len(a.project.Folders))
	}
	for _, folder := range a.project.Folders {
		if folder.Name == "订单" && len(folder.Requests) != 1 {
			t.Fatalf("添加接口 went to the wrong folder: %+v", a.project.Folders)
		}
		if folder.Name == "账单" && len(folder.Requests) != 0 {
			t.Fatalf("添加接口 went to the wrong folder: %+v", a.project.Folders)
		}
	}
	click(t, tt, "订单")
	clickControl(t, tt, ui.RoleMenuButton, "订单目录操作")
	if err := tt.ChooseMenuItem("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.folderOpen || a.folderName != "订单" {
		t.Fatalf("rename dialog = %t %q", a.folderOpen, a.folderName)
	}
}

func TestFolderArrowTogglesAndKeepsAlignment(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("开关")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	_ = a
	folder, ok := tt.AccessByRole(ui.RoleTreeItem, "开关")
	if !ok {
		t.Fatal("folder row missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口"); !ok {
		t.Fatal("new request is not shown")
	}
	arrow, ok := tt.AccessByRole(ui.RoleButton, "展开或折叠 开关")
	if !ok {
		t.Fatal("arrow is not a control")
	}
	if arrow.Bounds.W < 16 || arrow.Bounds.H < 16 {
		t.Fatalf("arrow too small: %+v", arrow.Bounds)
	}
	tt.ClickAt(arrow.Bounds.X+arrow.Bounds.W/2, arrow.Bounds.Y+arrow.Bounds.H/2)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口"); ok {
		t.Fatal("clicking the arrow did not collapse the folder")
	}
	closed, _ := tt.AccessByRole(ui.RoleTreeItem, "开关")
	if closed.Bounds.X != folder.Bounds.X {
		t.Fatalf("folder name moved on collapse: %.1f -> %.1f", folder.Bounds.X, closed.Bounds.X)
	}
	// The name selects and reveals again, and a second click collapses it.
	tt.ClickAt(closed.Bounds.X+8, closed.Bounds.Y+closed.Bounds.H/2)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口"); !ok {
		t.Fatal("clicking the name did not expand the folder")
	}
	reopened, _ := tt.AccessByRole(ui.RoleTreeItem, "开关")
	tt.ClickAt(reopened.Bounds.X+8, reopened.Bounds.Y+reopened.Bounds.H/2)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口"); ok {
		t.Fatal("clicking the name again did not collapse the folder")
	}
}

func TestFolderMenuSurvivesPointerLeavingTheRow(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("菜单")
	tt.Frame()
	clickFolderOK(t, tt)
	click(t, tt, "菜单")
	clickControl(t, tt, ui.RoleMenuButton, "菜单目录操作")
	tt.Frame()
	if a.folder == "" || !*a.treeMenuState(a.folder) {
		t.Fatal("the menu did not report itself open")
	}
	// A rebuild without hover must keep the trigger, or the menu closes as the
	// pointer travels from the row to the menu.
	tt.Frame()
	if err := tt.ChooseMenuItem("新增目录"); err != nil {
		t.Fatalf("menu closed without hover: %v", err)
	}
	if !a.folderOpen {
		t.Fatal("chosen item did not reach the dialog")
	}
}

func TestRequestRowMenuCopiesAndDeletes(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("目录")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	if _, ok := a.folderByID(a.folder); !ok {
		t.Fatal("folder missing")
	}
	clickControl(t, tt, ui.RoleMenuButton, "新接口接口操作")
	if err := tt.ChooseMenuItem("复制接口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	folder, _ := a.folderByID(a.folder)
	if len(folder.Requests) != 2 {
		t.Fatalf("requests after copy = %d", len(folder.Requests))
	}
	if got := folder.Requests[1].Name; got != "新接口 副本" {
		t.Fatalf("copy name = %q", got)
	}
	if active := a.ActiveTab(); active == nil || active.request.ID != folder.Requests[1].ID {
		t.Fatal("the copy did not open")
	}
	clickControl(t, tt, ui.RoleMenuButton, "新接口 副本接口操作")
	if err := tt.ChooseMenuItem("删除接口…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForFrame(t, tt, func() bool { return a.confirmRequestID != "" })
	click(t, tt, "删除接口")
	tt.Frame()
	if folder, _ := a.folderByID(a.folder); len(folder.Requests) != 1 {
		t.Fatalf("requests after delete = %d", len(folder.Requests))
	}
	if len(a.tabs) != 1 {
		t.Fatalf("tabs after delete = %d", len(a.tabs))
	}
	if a.ActiveTab() == nil {
		t.Fatal("no request left open after delete")
	}
}

func TestSidebarHeaderKeepsCollapseAndNewFolder(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("目录")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口"); !ok {
		t.Fatal("the new request is not shown")
	}
	clickControl(t, tt, ui.RoleButton, "折叠全部目录")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口"); ok {
		t.Fatal("collapse-all did not fold the folder")
	}
	// The header keeps only these two actions.
	if _, ok := tt.AccessByRole(ui.RoleButton, "新建接口"); ok {
		t.Fatal("the header still creates requests")
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多"); ok {
		t.Fatal("the header still shows its extra menu")
	}
}

func TestNewFolderChoosesItsParent(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "父甲", "")
	createFolderInside(t, tt, "父乙", "父甲")
	// Selecting another folder must not change the header's default.
	click(t, tt, "父乙")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "根目录"); !ok {
		t.Fatal("the header dialog does not default to the root")
	}
	clickControl(t, tt, ui.RoleButton, "根目录")
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "选择父目录 父甲")
	tt.Frame()
	clickControl(t, tt, ui.RoleTextField, "目录名称")
	tt.Type("子目录")
	tt.Frame()
	clickFolderOK(t, tt)
	child, _ := a.folderByID(a.folder)
	owner, _ := a.folderByID(child.ParentID)
	if child.Name != "子目录" || owner == nil || owner.Name != "父甲" {
		t.Fatalf("created %q under %q", child.Name, child.ParentID)
	}
}

func TestFolderParentChoicesExcludeOwnSubtree(t *testing.T) {
	a := &App{project: apifox.Project{Folders: []apifox.Folder{
		{ID: "a", Name: "A"},
		{ID: "b", Name: "B", ParentID: "a"},
		{ID: "c", Name: "C"},
	}}}
	choices, ids := a.folderParentChoices("a")
	if len(choices) != 2 || len(ids) != 2 {
		t.Fatalf("choices = %v %v", choices, ids)
	}
	for _, id := range ids {
		if id == "a" || id == "b" {
			t.Fatalf("a folder can be its own parent: %v", ids)
		}
	}
}

func TestRenamingKeepsTheParent(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "父甲", "")
	createFolderInside(t, tt, "父乙", "父甲")
	click(t, tt, "父乙")
	clickControl(t, tt, ui.RoleMenuButton, "父乙目录操作")
	if err := tt.ChooseMenuItem("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The original keeps renaming to the name only: no parent picker.
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "父甲"); ok {
		t.Fatal("the rename dialog still offers a parent picker")
	}
	replaceEditorText(t, tt, "目录名称", "父乙改")
	clickFolderOK(t, tt)
	folder, _ := a.folderByID(a.folder)
	if folder.Name != "父乙改" || folder.ParentID == "" {
		t.Fatalf("folder = %q parent %q", folder.Name, folder.ParentID)
	}
}

func TestFolderParentPickerSearchesAndFolds(t *testing.T) {
	_, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "父甲", "")
	createFolderInside(t, tt, "父乙", "父甲")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "根目录")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父甲"); !ok {
		t.Fatal("the parent tree does not show the top level")
	}
	// 父甲 starts folded: expanding reveals 父乙, folding hides it again.
	clickControl(t, tt, ui.RoleButton, "展开或折叠 父甲")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父乙"); !ok {
		t.Fatal("expanding did not reveal the child")
	}
	clickControl(t, tt, ui.RoleButton, "展开或折叠 父甲")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父乙"); ok {
		t.Fatal("folding did not hide the child")
	}
	clickControl(t, tt, ui.RoleTextField, "搜索目录")
	tt.Type("父甲")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父乙"); ok {
		t.Fatal("searching 父甲 still lists 父乙")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父甲"); !ok {
		t.Fatal("searching hid the match")
	}
}

func TestFolderScopedParentPickerStaysInside(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "父甲", "")
	createFolderInside(t, tt, "父乙", "父甲")
	// Opened from 父乙's own menu: the picker may only go deeper.
	clickControl(t, tt, ui.RoleMenuButton, "父乙目录操作")
	if err := tt.ChooseMenuItem("新增目录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "父甲 / 父乙")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父乙"); !ok {
		t.Fatal("the scoped folder is missing from the picker")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 根目录"); ok {
		t.Fatal("the picker offers the project root")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 父甲"); ok {
		t.Fatal("the picker offers the parent folder")
	}
	clickControl(t, tt, ui.RoleTextField, "目录名称")
	tt.Type("子目录")
	tt.Frame()
	clickFolderOK(t, tt)
	parent, _ := a.folderByID(a.folder)
	if parent.Name != "子目录" {
		t.Fatalf("created %q", parent.Name)
	}
	owner, _ := a.folderByID(parent.ParentID)
	if owner.Name != "父乙" {
		t.Fatalf("parent = %q, want 父乙", owner.Name)
	}
	// The header entry is not scoped, so the whole project stays reachable.
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "根目录")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "选择父目录 根目录"); !ok {
		t.Fatal("the header dialog lost the project root")
	}
}

// folderByName finds a folder of the open project in tests.
func folderByName(t *testing.T, a *App, name string) *apifox.Folder {
	t.Helper()
	for i := range a.project.Folders {
		if a.project.Folders[i].Name == name {
			return &a.project.Folders[i]
		}
	}
	t.Fatalf("no folder %q", name)
	return nil
}

// dragRow drags one row's centre onto another's, as a pointer would.
func dragRow(t *testing.T, tt *ui.Tester, from, to ui.Rect) {
	t.Helper()
	x, y := from.X+from.W/2, from.Y+from.H/2
	tx, ty := to.X+to.W/2, to.Y+to.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x, y+8)
	tt.Frame()
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()
}

func TestDraggingARequestIntoAnotherFolder(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	createFolderInside(t, tt, "乙", "")
	click(t, tt, "甲")
	addRequestHere(t, a, tt)
	from, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口")
	if !ok {
		t.Fatal("the request row is missing")
	}
	to, ok := tt.AccessByRole(ui.RoleTreeItem, "乙")
	if !ok {
		t.Fatal("the target folder is missing")
	}
	dragRow(t, tt, from.Bounds, to.Bounds)
	target := folderByName(t, a, "乙")
	if len(target.Requests) != 1 || target.Requests[0].Name != "新接口" {
		t.Fatalf("target requests = %+v", target.Requests)
	}
	source := folderByName(t, a, "甲")
	if len(source.Requests) != 0 {
		t.Fatalf("source still has %d requests", len(source.Requests))
	}
	if active := a.ActiveTab(); active == nil || active.folderID != target.ID {
		t.Fatal("the open tab did not follow the request")
	}
}

func TestDraggingAFolderIntoAnotherAndBlockingCycles(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	createFolderInside(t, tt, "乙", "")
	from, _ := tt.AccessByRole(ui.RoleTreeItem, "甲")
	to, _ := tt.AccessByRole(ui.RoleTreeItem, "乙")
	dragRow(t, tt, from.Bounds, to.Bounds)
	folder := folderByName(t, a, "甲")
	if folder.ParentID == "" {
		t.Fatal("the folder did not move inside 乙")
	}
	// 乙 now holds 甲, so moving 乙 under 甲 must be refused.
	from, ok := tt.AccessByRole(ui.RoleTreeItem, "乙")
	if !ok {
		t.Fatal("乙 is missing")
	}
	to, ok = tt.AccessByRole(ui.RoleTreeItem, "甲")
	if !ok {
		t.Fatal("甲 is missing after the move")
	}
	dragRow(t, tt, from.Bounds, to.Bounds)
	outer := folderByName(t, a, "乙")
	if outer.ParentID != "" {
		t.Fatal("a folder moved inside its own subtree")
	}
	if a.toast == "" {
		t.Fatal("the refused move was silent")
	}
}

func TestDraggingARequestBeforeAnotherReorders(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	click(t, tt, "甲")
	addRequestHere(t, a, tt)
	addRequestHere(t, a, tt)
	folder := folderByName(t, a, "甲")
	if len(folder.Requests) != 2 {
		t.Fatalf("requests = %d", len(folder.Requests))
	}
	first, second := folder.Requests[0], folder.Requests[1]
	from, ok := tt.AccessByRole(ui.RoleTreeItem, second.Name)
	if !ok {
		t.Fatalf("no row for %q", second.Name)
	}
	to, ok := tt.AccessByRole(ui.RoleTreeItem, first.Name)
	if !ok {
		t.Fatalf("no row for %q", first.Name)
	}
	dragRow(t, tt, from.Bounds, to.Bounds)
	folder = folderByName(t, a, "甲")
	if folder.Requests[0].ID != second.ID || folder.Requests[1].ID != first.ID {
		t.Fatalf("order = %q, %q", folder.Requests[0].Name, folder.Requests[1].Name)
	}
}

func TestRequestTimeoutAndSaveAction(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "超时", "")
	addRequestHere(t, a, tt)
	tab := a.ActiveTab()
	clickControl(t, tt, ui.RoleTextField, "超时时间（毫秒）")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("1500")
	tt.Frame()
	if tab.request.TimeoutMs != 1500 {
		t.Fatalf("timeout = %d", tab.request.TimeoutMs)
	}
	// Anything above 120 s is clamped to the model's limit.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("999999")
	tt.Frame()
	if tab.request.TimeoutMs != 120000 {
		t.Fatalf("clamped timeout = %d", tab.request.TimeoutMs)
	}
	// The breadcrumb no longer carries the save state; the status bar does.
	if _, ok := tt.Find("已保存"); ok {
		t.Fatal("the breadcrumb still shows the save state")
	}
	if _, ok := tt.Find("本地工作区 · 未保存"); !ok {
		t.Fatal("the status bar lost the save state")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "保存"); !ok {
		t.Fatal("the save action is missing")
	}
}

func TestEditingWaitsForTheSaveButton(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	addRequestHere(t, a, tt)
	tab := a.ActiveTab()
	// Persist the new request first, so "not saved" is about the edit alone.
	if err := a.Flush(); err != nil {
		t.Fatal(err)
	}
	replaceEditorText(t, tt, "请求 URL", "https://example.invalid/changed")
	if !tab.dirty {
		t.Fatal("an edit did not mark the draft dirty")
	}
	if got := folderByName(t, a, "甲").Requests[0].URL; got != "https://" {
		t.Fatalf("the project changed before saving: %q", got)
	}
	saved, err := a.svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Folders[0].Requests[0].URL != "https://" {
		t.Fatal("the file changed before saving")
	}
	clickControl(t, tt, ui.RoleButton, "保存")
	tt.Frame()
	if tab.dirty {
		t.Fatal("the save button left the draft dirty")
	}
	if got := folderByName(t, a, "甲").Requests[0].URL; got != "https://example.invalid/changed" {
		t.Fatalf("saved=%q", got)
	}
	saved, err = a.svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Folders[0].Requests[0].URL != "https://example.invalid/changed" {
		t.Fatal("the file did not take the save")
	}
}

func TestClosingADirtyTabAsksFirst(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	addRequestHere(t, a, tt)
	replaceEditorText(t, tt, "请求 URL", "https://example.invalid/dirty")
	clickControl(t, tt, ui.RoleButton, "关闭 新接口")
	tt.Frame()
	if _, ok := tt.Find("接口未保存"); !ok {
		t.Fatal("closing a dirty tab did not ask")
	}
	click(t, tt, "取消")
	if len(a.tabs) != 1 {
		t.Fatal("cancelling closed the tab")
	}
	clickControl(t, tt, ui.RoleButton, "关闭 新接口")
	tt.Frame()
	click(t, tt, "丢弃变更")
	if len(a.tabs) != 0 {
		t.Fatal("discarding did not close the tab")
	}
	if got := folderByName(t, a, "甲").Requests[0].URL; got != "https://" {
		t.Fatalf("the discarded change was kept: %q", got)
	}
}

func TestSavingShowsAToastAndFlashesTheButton(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	addRequestHere(t, a, tt)
	replaceEditorText(t, tt, "请求 URL", "https://example.invalid/saved")
	clickControl(t, tt, ui.RoleButton, "保存")
	tt.Frame()
	if _, ok := tt.Find("已保存到磁盘"); !ok {
		t.Fatal("the toast is missing")
	}
	if a.saveFlashUntil.Load() <= time.Now().UnixNano() {
		t.Fatal("the flash deadline is not set")
	}
	if _, ok := tt.Find("已保存"); ok {
		t.Fatal("the button swapped its label instead of only changing colour")
	}
	if _, ok := tt.Find("保存"); !ok {
		t.Fatal("the save label is missing")
	}
	// A second press without changes reports that there is nothing to save.
	clickControl(t, tt, ui.RoleButton, "保存")
	tt.Frame()
	if _, ok := tt.Find("配置无变化"); !ok {
		t.Fatal("saving an unchanged request did not report 配置无变化")
	}
	// The flash ends by itself and the button returns to 保存.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && a.saveFlashUntil.Load() > time.Now().UnixNano() {
		time.Sleep(50 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	if _, ok := tt.Find("已保存"); ok {
		t.Fatal("the button stayed in its saved state")
	}
}

func TestDraggingAFolderToTheVirtualRoot(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	createFolderInside(t, tt, "乙", "甲")
	from, ok := tt.AccessByRole(ui.RoleTreeItem, "乙")
	if !ok {
		t.Fatal("the nested folder row is missing")
	}
	to, ok := tt.Find("根目录拖放区")
	if !ok {
		t.Fatal("the virtual root is missing")
	}
	dragRow(t, tt, from.Bounds, to)
	folder := folderByName(t, a, "乙")
	if folder.ParentID != "" {
		t.Fatalf("乙 still sits under %q", folder.ParentID)
	}
}

func TestDraggingARequestToTheVirtualRoot(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	createFolderInside(t, tt, "乙", "甲")
	click(t, tt, "乙")
	addRequestHere(t, a, tt)
	from, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口")
	if !ok {
		t.Fatal("the request row is missing")
	}
	to, ok := tt.Find("根目录拖放区")
	if !ok {
		t.Fatal("the virtual root is missing")
	}
	dragRow(t, tt, from.Bounds, to)
	nested := folderByName(t, a, "乙")
	if len(nested.Requests) != 0 {
		t.Fatalf("乙 still holds %d requests", len(nested.Requests))
	}
	// The root is a real place: the request leaves every folder.
	if len(a.project.Requests) != 1 || a.project.Requests[0].Name != "新接口" {
		t.Fatalf("root holds %+v", a.project.Requests)
	}
	// The root request is saved with the project.
	if err := a.Flush(); err != nil {
		t.Fatal(err)
	}
	saved, err := a.svc.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Requests) != 1 || saved.Requests[0].Name != "新接口" {
		t.Fatalf("saved root = %+v", saved.Requests)
	}
	// And it can go back into a folder.
	back, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口")
	if !ok {
		t.Fatal("the root request row is missing")
	}
	into, ok := tt.AccessByRole(ui.RoleTreeItem, "甲")
	if !ok {
		t.Fatal("the folder row is missing")
	}
	dragRow(t, tt, back.Bounds, into.Bounds)
	if len(a.project.Requests) != 0 {
		t.Fatalf("root still holds %+v", a.project.Requests)
	}
	if len(folderByName(t, a, "甲").Requests) != 1 {
		t.Fatal("the request did not return to 甲")
	}
}

func TestRootRequestOpensInTheEditor(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建接口")
	if a.ActiveTab() == nil {
		t.Fatal("the root request did not open")
	}
	// Close it, then reopen from the tree row.
	clickControl(t, tt, ui.RoleButton, "关闭 新接口")
	tt.Frame()
	if a.ActiveTab() != nil {
		t.Fatal("the tab did not close")
	}
	row, ok := tt.AccessByRole(ui.RoleTreeItem, "新接口")
	if !ok {
		t.Fatal("the root request row is missing")
	}
	tt.ClickAt(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
	tt.Frame()
	tab := a.ActiveTab()
	if tab == nil {
		t.Fatal("clicking the root request did not open it")
	}
	if tab.folderID != "" || tab.request.Name != "新接口" {
		t.Fatalf("tab = folder %q name %q", tab.folderID, tab.request.Name)
	}
	if _, ok := tt.Find("请求 URL"); !ok {
		t.Fatal("the editor did not show the request")
	}
}

// The toast floats: showing it must not move the page, and what sits beside it
// keeps its clicks.
func TestTheToastFloatsWithoutMovingThePage(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "甲", "")
	addRequestHere(t, a, tt)
	before := layoutBox(t, tt, "请求操作栏")
	tab := layoutBox(t, tt, "请求响应分隔区")
	a.showToast("配置无变化")
	tt.Frame()
	toast, ok := tt.Find("配置无变化")
	if !ok {
		t.Fatal("the toast is missing")
	}
	if got := layoutBox(t, tt, "请求操作栏"); got.Y != before.Y || got.H != before.H {
		t.Fatalf("the toast moved the page: %+v -> %+v", before, got)
	}
	if got := layoutBox(t, tt, "请求响应分隔区"); got.Y != tab.Y {
		t.Fatalf("the split moved: %.1f -> %.1f", tab.Y, got.Y)
	}
	if toast.Y+toast.H > tab.Y {
		t.Fatalf("the toast sits over the editor: %+v", toast)
	}
	pill := layoutBox(t, tt, "提示")
	if pill.W > 340 {
		t.Fatalf("the toast layer spans the page: %+v", pill)
	}
	if pill.X < 300 || pill.X+pill.W > 1140 || pill.Y > before.Y {
		t.Fatalf("the toast is not the floating pill: %+v", pill)
	}
	// The layer is as small as the pill: a press beside it still lands.
	clickControl(t, tt, ui.RoleButton, "环境")
	if a.page != PageEnvironments {
		t.Fatalf("a press beside the toast did not reach the rail: page = %q", a.page)
	}
}

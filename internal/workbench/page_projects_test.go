package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q", label)
	}
	tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
}

// clickControl clicks an accessible control by role and name: header actions
// show only a glyph, so their visible text is not a stable target.
func clickControl(t *testing.T, tt *ui.Tester, role ui.Role, label string) {
	t.Helper()
	control, ok := tt.AccessByRole(role, label)
	if !ok {
		t.Fatalf("no control %q with role %v", label, role)
	}
	r := control.Bounds
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
}

// addRequestHere adds a request to the current folder through its row menu,
// which is the only "new request" entry now that the sidebar header is minimal.
func addRequestHere(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	folder, ok := a.folderByID(a.folder)
	if !ok {
		t.Fatal("no current folder")
	}
	clickControl(t, tt, ui.RoleMenuButton, folder.Name+"目录操作")
	if err := tt.ChooseMenuItem("添加接口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// clickFolderOK confirms the folder dialog, whose create action reads 创建 and
// whose rename action reads 保存.
func clickFolderOK(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, label := range []string{"创建", "保存"} {
		if box, ok := tt.Find(label); ok {
			tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
			tt.Frame()
			return
		}
	}
	t.Fatal("the dialog has no confirming action")
}

// createFolderInside creates a folder under parent (empty for the root) through
// the header dialog and its parent tree.
func createFolderInside(t *testing.T, tt *ui.Tester, name, parent string) {
	t.Helper()
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Frame()
	if parent != "" {
		clickControl(t, tt, ui.RoleButton, "根目录")
		tt.Frame()
		clickControl(t, tt, ui.RoleButton, "选择父目录 "+parent)
		tt.Frame()
	}
	clickControl(t, tt, ui.RoleTextField, "目录名称")
	tt.Type(name)
	tt.Frame()
	clickFolderOK(t, tt)
}

func TestProjectsPageListsTheWorkspace(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	if _, ok := tt.Find("示例项目"); !ok {
		t.Fatal("the default project is missing")
	}
	if _, ok := tt.Find("当前项目"); !ok {
		t.Fatal("the active project is not marked")
	}
	if a.SaveState() != "已保存" {
		t.Fatalf("state = %q, want 已保存", a.SaveState())
	}
}

func TestProjectsPageCreatesAndSearches(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "新建项目")
	tt.Type("账单服务")
	tt.Frame()
	click(t, tt, "创建")
	if len(a.catalog.Projects) != 2 {
		t.Fatalf("projects = %d", len(a.catalog.Projects))
	}
	if _, ok := tt.Find("账单服务"); !ok {
		t.Fatal("the new project is not listed")
	}
	// Search narrows the list without changing it.
	a.search = "账单"
	tt.Frame()
	if _, ok := tt.Find("示例项目"); ok {
		t.Fatal("search did not filter the list")
	}
	a.search = "不存在"
	tt.Frame()
	if _, ok := tt.Find("没有匹配的项目"); !ok {
		t.Fatal("empty state missing")
	}
}

func TestProjectsPageRenamesAndDeletes(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "新建项目")
	tt.Type("旧名字")
	tt.Frame()
	click(t, tt, "创建")

	// Management belongs to the selected card's menu, not a repeated row action.
	chooseProjectMenu(t, tt, "示例项目", "重命名")
	a.renameName = "新名字"
	tt.Frame()
	click(t, tt, "保存")
	if a.project.Name != "新名字" {
		t.Fatalf("open project = %q", a.project.Name)
	}
	if _, ok := tt.Find("新名字"); !ok {
		t.Fatal("rename did not show")
	}

	// Only a project other than the current one can be deleted.
	chooseProjectMenu(t, tt, "旧名字", "删除项目")
	click(t, tt, "确认删除")
	if len(a.catalog.Projects) != 1 {
		t.Fatalf("projects = %d", len(a.catalog.Projects))
	}
	if _, ok := tt.Find("旧名字"); ok {
		t.Fatal("the deleted project is still listed")
	}
	if a.project.ID == "" || a.project.Name != "新名字" {
		t.Fatalf("the open project changed on delete: %+v", a.project)
	}
}

func TestSaveStateAndFlush(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	if got := a.SaveState(); got != "已保存" {
		t.Fatalf("state = %q", got)
	}
	a.requestSave()
	if !a.HasUnsaved() {
		t.Fatal("an edit must mark the project unsaved")
	}
	// The shell no longer shows save state; the API page's status bar does.
	a.page = PageAPIs
	tt.Frame()
	if _, ok := tt.Find("本地工作区 · 未保存"); !ok {
		t.Fatal("the status bar did not show the edit")
	}
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	if a.HasUnsaved() || !strings.Contains(a.SaveState(), "已保存") {
		t.Fatalf("state = %q unsaved = %v", a.SaveState(), a.HasUnsaved())
	}
}

func chooseProjectMenu(t *testing.T, tt *ui.Tester, name, action string) {
	t.Helper()
	click(t, tt, "管理 "+name)
	if err := tt.ChooseMenuItem(action); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestProjectLibraryEnterAndKeyboardSelection(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	current := a.project.ID
	created, err := a.svc.CreateProject("账单服务")
	if err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	name := layoutBox(t, tt, "示例项目")
	tt.ClickAt(name.X+2, name.Y+2)
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.project.ID != current || a.page != PageProjects {
		t.Fatal("choosing a card must not enter or switch a project")
	}
	if a.projectSelectedID != created.ID {
		t.Fatalf("selected = %q, want %q", a.projectSelectedID, created.ID)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.project.ID != created.ID || a.page != PageAPIs {
		t.Fatalf("Enter did not enter selected project: %q / %q", a.project.ID, a.page)
	}
}

func TestProjectLibraryCurrentEntryPreservesDraft(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	a.dirty = true
	before := a.project.ID
	click(t, tt, "进入工作区")
	if a.page != PageAPIs || a.project.ID != before || !a.dirty {
		t.Fatal("entering current workspace must preserve its unsaved draft")
	}
}

func TestProjectLibraryNameValidationAndCreateOnce(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	current := a.project.ID
	if _, err := a.svc.CreateProject("Billing"); err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	for _, name := range []string{" ", "billing", strings.Repeat("名", 81), "bad\x00name", "bad\x7fname"} {
		click(t, tt, "新建项目")
		a.newName = name
		tt.Frame()
		click(t, tt, "创建")
		if !a.newOpen || a.dialogErr == "" || a.newName != name || len(a.catalog.Projects) != 2 {
			t.Fatalf("invalid name %q was not preserved/rejected", name)
		}
		click(t, tt, "取消")
	}
	click(t, tt, "新建项目")
	a.newName = "  " + strings.Repeat("名", 80) + "  "
	tt.Frame()
	click(t, tt, "创建")
	a.createProject() // A second handled pass must not create another item.
	if len(a.catalog.Projects) != 3 || a.project.ID != current {
		t.Fatal("create must occur once and not switch the active project")
	}
	for _, p := range a.catalog.Projects {
		if p.Name == strings.Repeat("名", 80) && (p.RequestCount != 0 || p.EnvironmentCount != 0 || p.ScenarioCount != 0) {
			t.Fatal("a new project must start with zero scale")
		}
	}
}

func TestProjectLibraryCreateSaveFailureKeepsInput(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	blocked := filepath.Join(os.Getenv("GODRAW_WORKBENCH_DATA_DIR"), "projects")
	if err := os.WriteFile(blocked, []byte("test-only blocker"), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "新建项目")
	tt.Type("输入保留")
	tt.Frame()
	click(t, tt, "创建")
	if a.dialogErr == "" || a.newName != "输入保留" || !a.newOpen || len(a.catalog.Projects) != 1 {
		t.Fatal("a save failure must preserve the form and catalog")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "创建")
	if a.newOpen || len(a.catalog.Projects) != 2 {
		t.Fatal("retry must create exactly one project")
	}
}

func TestProjectLibraryReloadFailurePreservesDraftAndRetriesOnlyRead(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	index := filepath.Join(os.Getenv("GODRAW_WORKBENCH_DATA_DIR"), "projects.json")
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	a.project.Name = "未保存的名称"
	a.dirty = true
	if err := os.WriteFile(index, []byte("broken index"), 0600); err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	if a.catalogErr == "" || len(a.catalog.Projects) != 1 || a.project.Name != "未保存的名称" || !a.dirty {
		t.Fatal("catalog failure replaced loaded data or the draft")
	}
	if err := os.WriteFile(index, data, 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "重试加载")
	if a.catalogErr != "" || len(a.catalog.Projects) != 1 || a.project.Name != "未保存的名称" || !a.dirty {
		t.Fatal("read retry must not save/reload the current draft or create data")
	}
}

func TestProjectLibrarySwitchFailureDoesNotLeavePage(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	created, err := a.svc.CreateProject("无法打开")
	if err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	before := a.project.ID
	projectFile := filepath.Join(os.Getenv("GODRAW_WORKBENCH_DATA_DIR"), "projects", created.ID, "project.json")
	if err := os.WriteFile(projectFile, []byte("broken project"), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "打开项目")
	if a.page != PageProjects || a.project.ID != before || (a.projectErr == "" && a.saveErr == "") {
		t.Fatal("a failed save/switch must retain the current project and page")
	}
	if !tt.HasText("保存失败") && !tt.HasText("打开项目失败") {
		t.Fatal("switch failure has no visible page feedback")
	}
}

func TestProjectLibraryMenuAndDialogFocus(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	click(t, tt, "管理 示例项目")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.Focused("管理 示例项目") {
		t.Fatal("Escape did not restore menu trigger focus")
	}
	chooseProjectMenu(t, tt, "示例项目", "重命名")
	if !tt.Focused("项目名称") {
		t.Fatal("rename input did not receive focus")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.renameOpen || !tt.Focused("管理 示例项目") {
		t.Fatal("Escape did not close/restore the rename dialog")
	}
	click(t, tt, "新建项目")
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("项目名称") {
		t.Fatal("dialog Tab must stay in the form")
	}
	click(t, tt, "取消")
	if !tt.Focused("新建项目") {
		t.Fatal("Cancel did not restore new-project focus")
	}
}

func TestProjectLibraryCannotDeleteCurrentOrLast(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	click(t, tt, "管理 示例项目")
	if err := tt.ChooseMenuItem("删除项目"); err == nil {
		t.Fatal("current/last project deletion menu must be disabled")
	}
	tt.Key(0, ui.KeyEscape)
	a.deleteOpen, a.deleteID = true, a.project.ID
	a.deleteProject()
	if a.dialogErr == "" || len(a.catalog.Projects) != 1 {
		t.Fatal("service delete protection must remain authoritative")
	}
}

func TestProjectLibraryFilterMaintainsIdentity(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	if _, err := a.svc.CreateProject("订单"); err != nil {
		t.Fatal(err)
	}
	created, err := a.svc.CreateProject("账单")
	if err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	a.projectSelectedID, a.projectItems = created.ID, nil
	tt.Frame()
	a.search = "账单"
	tt.Frame()
	if a.projectIndex != 0 || a.projectSelectedID != created.ID {
		t.Fatal("filter changed selected identity")
	}
	a.search = ""
	tt.Frame()
	if a.projectItems[a.projectIndex].ID != created.ID {
		t.Fatal("clearing filter selected an unrelated numeric index")
	}
}

func TestProjectLibrarySaveFailureBeforeSwitchRetainsDraft(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	created, err := a.svc.CreateProject("待打开")
	if err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	before := a.project.ID
	projectFile := a.svc.StoragePath()
	data, err := os.ReadFile(projectFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(projectFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(projectFile, 0700); err != nil {
		t.Fatal(err)
	}
	a.dirty = true
	a.project.Name = "仍在内存中的草稿"
	click(t, tt, "打开项目")
	if a.page != PageProjects || a.project.ID != before || !a.dirty || a.saveErr == "" {
		t.Fatal("save failure must block switch and keep the draft")
	}
	if a.project.Name != "仍在内存中的草稿" {
		t.Fatal("draft was replaced on failure")
	}
	if err := os.Remove(projectFile); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectFile, data, 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "重试保存")
	if a.saveErr != "" || a.dirty || a.project.ID != before {
		t.Fatal("save retry must not switch the project")
	}
	click(t, tt, "打开项目")
	if a.project.ID != created.ID || a.page != PageAPIs {
		t.Fatal("explicit retry did not enter the project")
	}
}

func TestProjectLibraryInitialReadFailureAndSafeRetry(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	a.loadErr = "测试读取失败"
	a.dirty = true
	tt.Frame()
	if _, ok := tt.Find("项目列表读取失败"); !ok {
		t.Fatal("initial read failure missing")
	}
	before := len(a.catalog.Projects)
	click(t, tt, "新建项目")
	if a.newOpen || len(a.catalog.Projects) != before {
		t.Fatal("failed load must disable mutation")
	}
	click(t, tt, "重试加载")
	if a.loadErr != "" || !a.dirty || len(a.catalog.Projects) != before {
		t.Fatal("read retry must preserve current draft")
	}
}

func TestProjectLibraryRenameFilteredItemRestoresSearchFocus(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	if _, err := a.svc.CreateProject("旧搜索名称"); err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	a.search = "旧搜索"
	tt.Frame()
	chooseProjectMenu(t, tt, "旧搜索名称", "重命名")
	a.renameName = "新的名称"
	tt.Frame()
	click(t, tt, "保存")
	if a.renameOpen || !tt.Focused("搜索项目") {
		t.Fatal("filtered-out rename target must restore a visible search control")
	}
}

func TestProjectLibraryMenuEnterDoesNotSubmitParentGrid(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	if _, err := a.svc.CreateProject("其他项目"); err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	menu := layoutBox(t, tt, "管理 示例项目")
	tt.ClickAt(menu.X+menu.W/2, menu.Y+menu.H/2)
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.page != PageProjects {
		t.Fatal("Enter on a child menu submitted the parent grid")
	}
	if _, ok := tt.Find("重命名"); !ok {
		t.Fatal("Enter on the child menu did not open its native menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
}

func TestProjectLibrarySwitchAlwaysSavesLatestSnapshot(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	created, err := a.svc.CreateProject("另一个项目")
	if err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	oldID := a.project.ID
	// Model an older autosave completion clearing dirty before the newest
	// edit's debounce timer starts. The in-memory snapshot is still newer.
	a.project.Name, a.dirty = "最新草稿", false
	a.enterProject(created.ID)
	if a.project.ID != created.ID {
		t.Fatal("project was not switched")
	}
	saved, err := a.svc.SwitchProject(oldID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "最新草稿" {
		t.Fatal("switch lost the newest in-memory snapshot")
	}
}

func TestProjectLibraryDirectOpenAndReturnKeepsSelection(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	created, err := a.svc.CreateProject("直接打开")
	if err != nil {
		t.Fatal(err)
	}
	a.reloadCatalog()
	tt.Frame()
	click(t, tt, "打开项目")
	a.page = PageProjects
	tt.Frame()
	if a.projectSelectedID != created.ID || a.projectItems[a.projectIndex].ID != created.ID {
		t.Fatal("returning to library kept the previous project's numeric choice")
	}
	card := layoutBox(t, tt, "项目名称:"+created.ID)
	tt.ClickAt(card.X+2, card.Y+2)
	tt.Key(0, ui.KeyEnter)
	if a.project.ID != created.ID || a.page != PageAPIs {
		t.Fatal("Enter switched back to old project")
	}
}

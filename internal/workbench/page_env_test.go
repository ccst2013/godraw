package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

func TestEnvironmentsPageAddsAndEdits(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "环境")
	if _, ok := tt.Find("环境变量"); !ok {
		t.Fatal("the environments page did not draw")
	}
	if a.activeEnvironment() == nil {
		t.Fatal("no active environment")
	}
	click(t, tt, "新建环境")
	if len(a.project.Environments) != 1 {
		t.Fatalf("environments = %d, the name must be asked before it exists", len(a.project.Environments))
	}
	tt.Frame()
	tt.Type("预发环境")
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "创建")
	if len(a.project.Environments) != 2 {
		t.Fatalf("environments = %d", len(a.project.Environments))
	}
	env := a.activeEnvironment()
	if env.Name != "预发环境" {
		t.Fatalf("active = %q", env.Name)
	}
	env.Variables = append(env.Variables, apifox.KV{Enabled: true, Key: "host", Value: "https://api.example.com"})
	tt.Frame()
	if !a.dirty {
		t.Fatal("editing the variables must mark the project dirty")
	}
	clickControl(t, tt, ui.RoleButton, "删除环境")
	if a.confirmEnvID == "" {
		t.Fatal("deleting an environment must ask for confirmation")
	}
	if len(a.project.Environments) != 2 {
		t.Fatalf("environments = %d, nothing may be deleted before the confirmation", len(a.project.Environments))
	}
	clickControl(t, tt, ui.RoleButton, "确认删除")
	if len(a.project.Environments) != 1 {
		t.Fatalf("environments = %d", len(a.project.Environments))
	}
}

func TestParameterPlaceholderBecomesARow(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("参数")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	tab := a.ActiveTab()
	box, ok := tt.Find("新参数名")
	if !ok {
		t.Fatal("the placeholder row is missing")
	}
	tt.ClickAt(box.X, box.Y)
	tt.Frame()
	tt.Type("page")
	tt.Frame()
	if len(tab.request.QueryParams) != 1 {
		t.Fatalf("query = %+v", tab.request.QueryParams)
	}
	if got := tab.request.QueryParams[0]; !got.Enabled || got.Key != "page" {
		t.Fatalf("row = %+v", got)
	}
	if !a.dirty {
		t.Fatal("adding a parameter must mark the project edited")
	}
	// A disabled row keeps its state while another row is edited.
	tab.request.QueryParams[0].Enabled = false
	tt.Frame()
	tab.request.QueryParams[0].Value = "1"
	tt.Frame()
	if tab.request.QueryParams[0].Enabled {
		t.Fatal("editing a disabled row re-enabled it")
	}
}

func TestParameterRowsCanBeDeleted(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("参数")
	tt.Frame()
	clickFolderOK(t, tt)
	addRequestHere(t, a, tt)
	tab := a.ActiveTab()
	add := func(name string) {
		box, ok := tt.Find("新参数名")
		if !ok {
			t.Fatal("the placeholder row is missing")
		}
		tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
		tt.Frame()
		tt.Type(name)
		tt.Frame()
	}
	add("page")
	add("size")
	if len(tab.request.QueryParams) != 2 {
		t.Fatalf("query = %+v", tab.request.QueryParams)
	}
	clickControl(t, tt, ui.RoleButton, "删除 query 第 1 行")
	tt.Frame()
	if len(tab.request.QueryParams) != 1 {
		t.Fatalf("after delete query = %+v", tab.request.QueryParams)
	}
	if got := tab.request.QueryParams[0].Key; got != "size" {
		t.Fatalf("remaining row = %q", got)
	}
	if !a.dirty {
		t.Fatal("deleting a row must mark the project edited")
	}
}

// Choosing an environment in the list switches requests to it as well.
func TestChoosingAnEnvironmentSwitchesToIt(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	a.project.Environments = append(a.project.Environments, apifox.Environment{ID: "env-prod", Name: "生产环境"})
	tt.Frame()
	click(t, tt, "环境")
	click(t, tt, "生产环境")
	if a.project.ActiveEnvID != "env-prod" {
		t.Fatalf("active = %q, choosing an environment must switch to it", a.project.ActiveEnvID)
	}
	if a.activeEnvironment() == nil || a.activeEnvironment().Name != "生产环境" {
		t.Fatalf("active environment = %+v", a.activeEnvironment())
	}
	// The switch turns the shown environment off without hiding its variables.
	clickControl(t, tt, ui.RoleSwitch, "启用此环境")
	if a.project.ActiveEnvID != "" {
		t.Fatalf("active = %q after switching off", a.project.ActiveEnvID)
	}
	if a.shownEnvironment() == nil || a.shownEnvironment().ID != "env-prod" {
		t.Fatal("switching off must keep the environment on screen")
	}
	clickControl(t, tt, ui.RoleSwitch, "启用此环境")
	if a.project.ActiveEnvID != "env-prod" {
		t.Fatalf("active = %q after switching back on", a.project.ActiveEnvID)
	}
}

func TestUnusedEnvironmentRowClearsTheActiveOne(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "环境")
	click(t, tt, "不使用环境")
	if a.project.ActiveEnvID != "" {
		t.Fatalf("active = %q", a.project.ActiveEnvID)
	}
	if _, ok := tt.Find("未启用环境"); !ok {
		t.Fatal("the empty environment hint is missing")
	}
	click(t, tt, "测试环境")
	if a.project.ActiveEnvID != "env-test" {
		t.Fatalf("active = %q, choosing an environment must switch back", a.project.ActiveEnvID)
	}
	if _, ok := tt.Find("env 参数表"); !ok {
		t.Fatal("choosing an environment must open its variables again")
	}
}

func TestLastEnvironmentCannotBeDeleted(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "环境")
	clickControl(t, tt, ui.RoleButton, "删除环境")
	if len(a.project.Environments) != 1 {
		t.Fatalf("environments = %d", len(a.project.Environments))
	}
	if a.toast != "至少保留一个环境" {
		t.Fatalf("toast = %q", a.toast)
	}
}

// 取消 keeps the environment: nothing is removed until 确认删除 is pressed.
func TestDeletingAnEnvironmentAsksFirst(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	a.project.Environments = append(a.project.Environments, apifox.Environment{ID: "env-prod", Name: "生产环境"})
	tt.Frame()
	click(t, tt, "环境")
	clickControl(t, tt, ui.RoleButton, "删除环境")
	if a.confirmEnvID == "" {
		t.Fatal("no confirmation was asked")
	}
	if len(a.project.Environments) != 2 {
		t.Fatalf("environments = %d", len(a.project.Environments))
	}
	clickControl(t, tt, ui.RoleButton, "取消")
	if a.confirmEnvID != "" {
		t.Fatalf("the dialog stayed open: %q", a.confirmEnvID)
	}
	if len(a.project.Environments) != 2 {
		t.Fatalf("取消 must keep the environment, got %d", len(a.project.Environments))
	}
}

// 新建环境 asks for a name first; a blank one creates nothing.
func TestNewEnvironmentAsksForAName(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "环境")
	clickControl(t, tt, ui.RoleButton, "新建环境")
	if _, ok := tt.Find("新建环境"); !ok {
		t.Fatal("the dialog did not open")
	}
	clickControl(t, tt, ui.RoleButton, "创建")
	if len(a.project.Environments) != 1 {
		t.Fatalf("environments = %d, a blank name must create nothing", len(a.project.Environments))
	}
	if a.envErr != "请输入环境名称" {
		t.Fatalf("err = %q", a.envErr)
	}
}

// A name another environment already has is refused, and the dialog stays open.
func TestNewEnvironmentRefusesATakenName(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "环境")
	clickControl(t, tt, ui.RoleButton, "新建环境")
	tt.Frame()
	tt.Type("测试环境")
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "创建")
	if len(a.project.Environments) != 1 {
		t.Fatalf("environments = %d", len(a.project.Environments))
	}
	if a.envErr != "已存在同名环境" {
		t.Fatalf("err = %q", a.envErr)
	}
	if !a.envOpen {
		t.Fatal("the dialog closed on a refused name")
	}
}

// The variables table takes the pane's width: it must never ask for a sideways
// scrollbar.
func TestEnvironmentVariablesTableFitsThePane(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1440, 900}, {1024, 680}} {
		a, tt := newTest(t, size.w, size.h)
		a.project.Environments[0].Variables = []apifox.KV{{Enabled: true, Key: "baseUrl", Value: "https://example.com"}}
		tt.Frame()
		click(t, tt, "环境")
		pane := layoutBox(t, tt, "环境编辑区")
		table := layoutBox(t, tt, "env 参数表")
		if table.X != pane.X+20 {
			t.Fatalf("%dx%d: table starts at %.1f, pane padding ends at %.1f", size.w, size.h, table.X, pane.X+20)
		}
		if right := table.X + table.W; right > pane.X+pane.W-20 {
			t.Fatalf("%dx%d: table overflows the pane: right %.1f, limit %.1f", size.w, size.h, right, pane.X+pane.W-20)
		}
	}
}

// The environment can be renamed from its title bar.
func TestEnvironmentsCanBeRenamed(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "环境")
	clickControl(t, tt, ui.RoleButton, "重命名环境")
	if !a.envOpen || a.envRenameID != "env-test" || a.envName != "测试环境" {
		t.Fatalf("dialog = %v %q %q", a.envOpen, a.envRenameID, a.envName)
	}
	a.envName = "预发环境"
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "确定")
	if len(a.project.Environments) != 1 {
		t.Fatalf("environments = %d, renaming must not add one", len(a.project.Environments))
	}
	if got := a.activeEnvironment().Name; got != "预发环境" {
		t.Fatalf("name = %q", got)
	}
	// A name another environment already has is refused.
	a.project.Environments = append(a.project.Environments, apifox.Environment{ID: "env-prod", Name: "生产环境"})
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "重命名环境")
	a.envName = "生产环境"
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "确定")
	if a.envErr != "已存在同名环境" {
		t.Fatalf("err = %q", a.envErr)
	}
	if !a.envOpen {
		t.Fatal("the dialog closed on a refused name")
	}
}

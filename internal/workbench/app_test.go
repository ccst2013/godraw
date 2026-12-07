package workbench

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

func newTest(t *testing.T, width, height int) (*App, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GODRAW_WORKBENCH_DATA_DIR", dir)
	svc, err := apifox.NewService()
	if err != nil {
		t.Fatal(err)
	}
	mock, err := apifox.NewMockService(filepath.Join(dir, "mock.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mock.Stop() })
	a := New(svc, mock)
	// Tests start from an empty project, so they do not depend on the sample.
	a.project.Folders = nil
	a.project.Scenarios = nil
	a.project.Environments = []apifox.Environment{{ID: "env-test", Name: "测试环境"}}
	a.project.ActiveEnvID = "env-test"
	a.search = ""
	// The empty project is what the disk holds too, so a service call that
	// reads the project (an import, a switch) sees the same workspace.
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, width, height)
	tt.Frame()
	return a, tt
}

func TestWorkbenchSidebarSwitchesPages(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	for _, label := range []string{"项目管理", "接口", "环境", "场景", "Mock"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("sidebar is missing %q", label)
		}
	}
	box, ok := tt.Find("接口")
	if !ok {
		t.Fatal("no apis item")
	}
	tt.ClickAt(box.X, box.Y)
	tt.Frame()
	if a.Page() != PageAPIs {
		t.Fatalf("page = %q", a.Page())
	}
	if _, ok := tt.Find("开始调试你的 API"); !ok {
		t.Fatal("apis page did not draw its empty state")
	}
}

func TestWorkbenchFitsItsMinimumWindow(t *testing.T) {
	_, tt := newTest(t, 1024, 680)
	for _, label := range []string{"项目管理", "接口", "环境", "场景", "Mock"} {
		box, ok := tt.Find(label)
		if !ok {
			t.Fatalf("sidebar is missing %q at the minimum size", label)
		}
		if box.X < 0 || box.X > 1024 || box.Y < 0 || box.Y > 680 {
			t.Fatalf("%q at %+v is outside the window", label, box)
		}
	}
	if tt.FramePending() {
		t.Fatal("the workbench does not settle")
	}
}

func TestEmptyStateCreatesARequest(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	if _, ok := tt.Find("开始调试你的 API"); !ok {
		t.Fatal("the empty state is missing")
	}
	// With no folder at all the first request brings a root folder with it.
	clickControl(t, tt, ui.RoleButton, "新建接口")
	tt.Frame()
	if a.ActiveTab() == nil {
		t.Fatal("the empty state did not create a request")
	}
	// The request lands at the root itself, with no folder invented for it.
	if len(a.project.Folders) != 0 {
		t.Fatalf("folders = %d", len(a.project.Folders))
	}
	if len(a.project.Requests) != 1 || a.project.Requests[0].ID != a.ActiveTab().request.ID {
		t.Fatalf("root requests = %+v", a.project.Requests)
	}
}

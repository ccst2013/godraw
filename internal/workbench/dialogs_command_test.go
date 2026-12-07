package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCommandImportCreatesARequest(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("命令")
	tt.Frame()
	clickFolderOK(t, tt)

	clickControl(t, tt, ui.RoleMenuButton, "命令目录操作")
	if err := tt.ChooseMenuItem("导入 curl/wget 命令…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.commandOpen || a.commandFolder != a.folder {
		t.Fatalf("open = %v folder = %q", a.commandOpen, a.commandFolder)
	}
	a.commandText = `curl 'https://api.example.com/users?page=1' -H 'Accept: application/json' -b 'sid=abc'`
	tt.Frame()
	click(t, tt, "解析预览")
	if a.commandPreview == nil {
		t.Fatalf("no preview: %q", a.commandErr)
	}
	clickFolderOK(t, tt)
	if a.commandOpen {
		t.Fatal("the dialog stayed open")
	}
	if len(a.project.Folders[0].Requests) != 1 {
		t.Fatalf("requests = %+v", a.project.Folders[0].Requests)
	}
	created := a.project.Folders[0].Requests[0]
	if created.Name != "GET /users" || created.Method != "GET" || created.URL != "https://api.example.com/users" {
		t.Fatalf("request = %+v", created)
	}
	if len(created.QueryParams) != 1 || len(created.Cookies) != 1 {
		t.Fatalf("params = %+v", created)
	}
	tab := a.ActiveTab()
	if tab == nil || tab.request.ID != created.ID {
		t.Fatalf("the imported request did not open: %+v", tab)
	}
}

func TestCommandImportRejectsWithoutCreating(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	clickControl(t, tt, ui.RoleButton, "新建目录")
	tt.Type("命令")
	tt.Frame()
	clickFolderOK(t, tt)
	clickControl(t, tt, ui.RoleMenuButton, "命令目录操作")
	if err := tt.ChooseMenuItem("导入 curl/wget 命令…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.commandText = `curl https://api.example.com/a | cat`
	tt.Frame()
	click(t, tt, "解析预览")
	if a.commandErr == "" || a.commandPreview != nil {
		t.Fatalf("err = %q preview = %+v", a.commandErr, a.commandPreview)
	}
	clickFolderOK(t, tt)
	if len(a.project.Folders[0].Requests) != 0 {
		t.Fatalf("requests = %+v", a.project.Folders[0].Requests)
	}
}

func TestCommandImportNeedsAFolder(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	a.folder = ""
	tt.Frame()
	// The toolbar button is disabled without a folder; the action itself
	// explains why nothing opened.
	a.openCommandImport()
	if a.commandOpen {
		t.Fatal("the dialog opened without a folder")
	}
	if a.toast == "" {
		t.Fatal("no explanation")
	}
}

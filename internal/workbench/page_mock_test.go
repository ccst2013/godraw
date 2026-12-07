package workbench

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// getMock asks the running local server for one path, as an external client
// does, and reports the status and body it answered with.
func getMock(t *testing.T, a *App, path string) (int, string) {
	t.Helper()
	response, err := http.Get(a.mockStatus.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func TestMockPageStartsAndServes(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	if _, ok := tt.Find("Mock 工作台"); !ok {
		t.Fatal("the mock page did not draw")
	}
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	if len(a.mockConfig.Routes) != 1 {
		t.Fatalf("routes = %d", len(a.mockConfig.Routes))
	}
	route := &a.mockConfig.Routes[0]
	route.Path = "/ping"
	route.Expectations[0].Body = `{"pong":true}`
	a.mockPort = "0"
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "保存配置"); !ok {
		t.Fatal("the toolbar save action is missing")
	}
	if !tt.HasText("已处理 0 个请求") {
		t.Fatal("the address strip must report the request count")
	}
	// The editor ends at the expectation table: the route-level schema helper
	// and the trial request are gone.
	for _, gone := range []string{
		"保存并试请求", "Go 客户端试请求", "生成示例到响应体",
		"使用 Go 客户端，路径参数以 1 代入", "Schema 为临时辅助输入",
	} {
		if tt.HasText(gone) {
			t.Fatalf("the editor still shows %q", gone)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "从 JSON Schema 生成响应示例"); ok {
		t.Fatal("the route-level schema toggle must be gone")
	}
	click(t, tt, "启动服务")
	if !a.mockStatus.Running || a.mockStatus.Port == 0 {
		t.Fatalf("status = %+v err = %q", a.mockStatus, a.mockErr)
	}
	code, body := getMock(t, a, "/ping")
	if code != 200 || !strings.Contains(body, "pong") {
		t.Fatalf("serve = %d %q", code, body)
	}
	click(t, tt, "停止服务")
	if a.mockStatus.Running {
		t.Fatalf("still running: %+v", a.mockStatus)
	}
}

func TestMockPageRejectsBadPort(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	a.mockPort = "70000"
	tt.Frame()
	click(t, tt, "启动服务")
	if a.mockErr == "" {
		t.Fatal("an out-of-range port must be reported")
	}
	if a.mockStatus.Running {
		t.Fatal("the server started with a bad port")
	}
}

// Deleting a route asks first; 取消 keeps it, 删除 removes it.
func TestMockDeleteAsksFirst(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	clickControl(t, tt, ui.RoleButton, "删除路由")
	if a.confirmMockRoute == "" {
		t.Fatal("deleting a route must ask for confirmation")
	}
	if len(a.mockConfig.Routes) != 2 {
		t.Fatalf("routes = %d before confirmation", len(a.mockConfig.Routes))
	}
	clickControl(t, tt, ui.RoleButton, "取消")
	if len(a.mockConfig.Routes) != 2 || a.confirmMockRoute != "" {
		t.Fatalf("取消 must keep the route: %d %q", len(a.mockConfig.Routes), a.confirmMockRoute)
	}
	clickControl(t, tt, ui.RoleButton, "删除路由")
	clickControl(t, tt, ui.RoleButton, "删除")
	if len(a.mockConfig.Routes) != 1 {
		t.Fatalf("routes = %d after confirmation", len(a.mockConfig.Routes))
	}
}

// The name field and the enable switch edit the selected route.
func TestMockRouteNameAndEnableSwitch(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	replaceEditorText(t, tt, "Mock 路由名称", "用户详情")
	if route.Name != "用户详情" {
		t.Fatalf("name = %q", route.Name)
	}
	if !a.mockDirty {
		t.Fatal("editing the name must mark the config dirty")
	}
	clickControl(t, tt, ui.RoleSwitch, "启用路由")
	if route.Enabled {
		t.Fatal("the switch must disable the route")
	}
	if !tt.HasText("停用") {
		t.Fatal("the list must show the disabled state")
	}
	clickControl(t, tt, ui.RoleSwitch, "启用路由")
	if !route.Enabled {
		t.Fatal("the switch must re-enable the route")
	}
}

// The body tools rewrite the dialog draft in place: format indents, compact
// minifies, and invalid JSON is refused without touching the draft.
func TestMockExpectDialogBodyTools(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	clickControl(t, tt, ui.RoleButton, "新建 Mock 期望")
	replaceEditorText(t, tt, "Mock 期望名称", "格式化期望")
	if _, ok := tt.Find("JSON Schema（临时辅助）"); ok {
		t.Fatal("the schema helper must be gone from the dialog")
	}
	if tt.HasText("按 Schema 生成") {
		t.Fatal("the schema generate button must be gone")
	}
	replaceEditorText(t, tt, "Mock 期望响应体", `{"id":1,"name":"Ada"}`)
	clickControl(t, tt, ui.RoleButton, "JSON 格式化")
	if !strings.Contains(a.mockExpectDraft.Body, "\n  \"id\": 1") {
		t.Fatalf("formatted = %q", a.mockExpectDraft.Body)
	}
	clickControl(t, tt, ui.RoleButton, "JSON 压缩")
	if a.mockExpectDraft.Body != `{"id":1,"name":"Ada"}` {
		t.Fatalf("compacted = %q", a.mockExpectDraft.Body)
	}
	replaceEditorText(t, tt, "Mock 期望响应体", `{oops`)
	clickControl(t, tt, ui.RoleButton, "JSON 格式化")
	if a.mockExpectDraft.Body != `{oops` || a.mockExpectErr == "" {
		t.Fatalf("invalid JSON must be refused: %q err=%q", a.mockExpectDraft.Body, a.mockExpectErr)
	}
	if len(route.Expectations) != 1 {
		t.Fatalf("the tools must not commit the draft: %d", len(route.Expectations))
	}
	replaceEditorText(t, tt, "Mock 期望响应体", `{"id":1}`)
	clickControl(t, tt, ui.RoleButton, "JSON 格式化")
	clickControl(t, tt, ui.RoleButton, "保存")
	if len(route.Expectations) != 2 || !strings.Contains(route.Expectations[1].Body, "\n") {
		t.Fatalf("saved = %+v", route.Expectations)
	}
}

// The address strip reports the listening URL and the served request count.
func TestMockAddressCountsRequests(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	if _, ok := tt.Find("127.0.0.1 · 尚未监听"); !ok {
		t.Fatal("the stopped address is missing")
	}
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	a.mockConfig.Routes[0].Path = "/ping"
	a.mockPort = "0"
	tt.Frame()
	click(t, tt, "启动服务")
	if !a.mockStatus.Running {
		t.Fatalf("status = %+v err = %q", a.mockStatus, a.mockErr)
	}
	if code, _ := getMock(t, a, "/ping"); code != 200 {
		t.Fatalf("serve = %d", code)
	}
	click(t, tt, "刷新状态")
	if _, ok := tt.Find("已处理 1 个请求"); !ok {
		t.Fatalf("requests = %d", a.mockStatus.Requests)
	}
	if _, ok := tt.Find(a.mockStatus.URL); !ok {
		t.Fatal("the listening URL is missing from the address strip")
	}
}

package workbench

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// Geometry is part of direction A's acceptance criteria. A control merely
// existing inside the window does not catch an entire page centered vertically.
func TestDirectionAStartsContentBelowToolbar(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1024, 680}, {1440, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			_, tt := newTest(t, size.w, size.h)
			brand := layoutBox(t, tt, "godraw")
			board := layoutBox(t, tt, "白板")
			rail := layoutBox(t, tt, "项目管理")
			create := layoutBox(t, tt, "新建项目")
			t.Logf("brand=%+v board=%+v rail=%+v create=%+v", brand, board, rail, create)
			if gap := board.X - (brand.X + brand.W); gap > 40 {
				t.Errorf("mode switch drifted away from the brand: gap %.1f DIPs", gap)
			}
			if rail.Y > 80 {
				t.Errorf("rail starts halfway down the window: Y %.1f, want <= 80 DIPs", rail.Y)
			}
			// The chosen library has a two-line heading and centered 44 DIP action.
			if create.Y > 110 {
				t.Errorf("project header drifted down: Y %.1f, want <= 110 DIPs", create.Y)
			}
		})
	}
}

func TestDirectionAAllPagesFillRemainingWindow(t *testing.T) {
	pages := []struct{ page, container, header string }{
		{PageProjects, "项目管理页面", "新建项目"},
		{PageAPIs, "接口页面", "接口目录栏"},
		{PageEnvironments, "环境页面", "新建环境"},
		{PageScenarios, "场景页面", "新建场景"},
		{PageMock, "Mock页面", "Mock页头"},
	}
	for _, size := range []struct{ w, h int }{{1024, 680}, {1440, 900}} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/dark=%t", size.w, size.h, dark), func(t *testing.T) {
				a, tt := newTest(t, size.w, size.h)
				tt.SetDark(dark)
				seedLayoutData(a)
				for _, page := range pages {
					a.page = page.page
					tt.Frame()
					assertShellGeometry(t, tt, size.w, size.h)
					box := layoutBox(t, tt, page.container)
					assertNear(t, page.container+" X", box.X, railWidth)
					assertNear(t, page.container+" Y", box.Y, topBarHeight+1)
					assertNear(t, page.container+" width", box.W, float32(size.w)-railWidth)
					assertNear(t, page.container+" height", box.H, float32(size.h)-topBarHeight-1)
					header := layoutBox(t, tt, page.header)
					if header.Y > 150 {
						t.Errorf("%s header drifted down to %.1f", page.page, header.Y)
					}
					assertInside(t, page.header, header, box)
					if page.page == PageAPIs {
						assertAPIPageGeometry(t, tt, box)
					}
					if page.page == PageScenarios {
						assertNear(t, "scenario sidebar width", layoutBox(t, tt, "场景列表栏").W, 240)
						step := layoutBox(t, tt, "场景步骤参数区")
						if step.W < 320 || step.H < 120 {
							t.Errorf("step editor collapsed: %+v", step)
						}
						assertInside(t, "step editor", step, box)
					}
					if page.page == PageMock {
						editor := layoutBox(t, tt, "Mock编辑区")
						if editor.H < box.H*0.6 {
							t.Errorf("Mock editor did not take remaining height: %+v", editor)
						}
						assertInside(t, "Mock editor", editor, box)
					}
					if tt.FramePending() {
						t.Errorf("%s layout does not settle", page.page)
					}
					layoutSnapshot(t, tt, fmt.Sprintf("%s-%dx%d-dark-%t", page.page, size.w, size.h, dark))
				}
			})
		}
	}
}

func TestDirectionAProjectListScrollKeepsHeaderPinned(t *testing.T) {
	a, tt := newTest(t, 1024, 680)
	for i := 0; i < 30; i++ {
		a.catalog.Projects = append(a.catalog.Projects, apifox.ProjectSummary{
			ID: fmt.Sprintf("layout-%d", i), Name: fmt.Sprintf("布局项目 %02d", i),
			UpdatedAt: "2026-11-30T10:00:00Z",
		})
	}
	tt.Frame()
	before := layoutBox(t, tt, "项目操作栏")
	list := layoutBox(t, tt, "项目列表")
	if list.H < 400 {
		t.Fatalf("project list collapsed: %+v", list)
	}
	tt.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 10000)
	tt.Frame()
	after := layoutBox(t, tt, "项目操作栏")
	assertNear(t, "pinned header Y", after.Y, before.Y)
	assertNear(t, "pinned header H", after.H, before.H)
	if last, ok := tt.Find("布局项目 29"); !ok || last.H == 0 {
		t.Error("long project list did not scroll to its final row")
	}
}

func assertShellGeometry(t *testing.T, tt *ui.Tester, width, height int) {
	t.Helper()
	toolbar := layoutBox(t, tt, "工作台顶栏")
	body := layoutBox(t, tt, "工作台主体")
	rail := layoutBox(t, tt, "工作台导航栏")
	content := layoutBox(t, tt, "工作台内容")
	assertNear(t, "toolbar X", toolbar.X, 0)
	assertNear(t, "toolbar Y", toolbar.Y, 0)
	assertNear(t, "toolbar H", toolbar.H, topBarHeight)
	assertNear(t, "toolbar W", toolbar.W, float32(width))
	assertNear(t, "body Y", body.Y, topBarHeight+1)
	assertNear(t, "body H", body.H, float32(height)-topBarHeight-1)
	assertNear(t, "rail X", rail.X, 0)
	assertNear(t, "rail Y", rail.Y, body.Y)
	assertNear(t, "rail W", rail.W, railWidth)
	assertNear(t, "rail H", rail.H, body.H)
	assertNear(t, "content X", content.X, railWidth)
	assertNear(t, "content Y", content.Y, body.Y)
	assertNear(t, "content H", content.H, body.H)
	assertNear(t, "content W", content.W, float32(width)-railWidth)
}

func assertAPIPageGeometry(t *testing.T, tt *ui.Tester, page ui.Rect) {
	t.Helper()
	directory := layoutBox(t, tt, "接口目录栏")
	editor := layoutBox(t, tt, "接口编辑区")
	request := layoutBox(t, tt, "请求面板")
	response := layoutBox(t, tt, "响应面板")
	assertNear(t, "directory X", directory.X, railWidth)
	assertNear(t, "directory W", directory.W, folderPaneWidth)
	assertNear(t, "directory Y", directory.Y, page.Y)
	assertNear(t, "directory H", directory.H, page.H-apiStatusHeight)
	assertNear(t, "editor X", editor.X, railWidth+folderPaneWidth)
	assertNear(t, "editor Y", editor.Y, page.Y)
	assertNear(t, "editor H", editor.H, page.H-apiStatusHeight)
	identity := layoutBox(t, tt, "接口名称路径状态")
	line := layoutBox(t, tt, "请求操作栏")
	split := layoutBox(t, tt, "请求响应分隔区")
	separator := layoutBox(t, tt, apiSeparatorLabel)
	config := layoutBox(t, tt, "请求参数区")
	assertNear(t, "fixed header Y", identity.Y, page.Y+38)
	assertNear(t, "fixed header height", identity.H, apiBreadcrumb)
	assertNear(t, "fixed URL bar Y", line.Y, identity.Y+apiBreadcrumb)
	assertNear(t, "fixed URL bar height", line.H, apiControl)
	assertNear(t, "split starts below fixed URL bar", split.Y, line.Y+apiControl+apiHint)
	assertNear(t, "request pane starts at split", request.Y, split.Y)
	assertNear(t, "separator physical height", separator.H, 44)
	assertNear(t, "separator follows configuration", separator.Y, request.Y+request.H)
	assertNear(t, "response follows separator", response.Y, separator.Y+44)
	assertNear(t, "configuration initial share", request.H, (split.H-44)*.48)
	assertNear(t, "response initial share", response.H, (split.H-44)*.52)
	assertNear(t, "equal pane widths", response.W, request.W)
	assertNear(t, "equal pane origins", response.X, request.X)
	assertNear(t, "configuration tabs height", config.Y-request.Y, apiTabHeight)
	assertNear(t, "response heading height", layoutBox(t, tt, "响应状态栏").H, apiTabHeight)
	assertInside(t, "fixed identity", identity, editor)
	assertInside(t, "fixed request line", line, editor)
	assertInside(t, "request panel", request, split)
	assertInside(t, "separator", separator, split)
	assertInside(t, "response panel", response, split)
	assertNear(t, "response bottom", response.Y+response.H, page.Y+page.H-apiStatusHeight)
	for _, label := range []string{"接口名称", "HTTP 方法", "请求 URL", "发送", "保存", "Params", "Body", "Headers", "Cookies", "Auth"} {
		box := editorControlBox(t, tt, label)
		// Product tokens set a 32 DIP control; 44 stays the shell's own target.
		if box.W < apiControl || box.H < apiControl {
			t.Errorf("%s is below its 32 DIP token: %+v", label, box)
		}
		parent := request
		switch label {
		case "接口名称":
			parent = identity
		case "HTTP 方法", "请求 URL", "发送", "保存":
			parent = line
		}
		assertInside(t, label, box, parent)
	}
}

// Prefer accessible controls: Find may match their inner text rather than the hit surface.
func editorControlBox(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	for _, role := range []ui.Role{ui.RoleButton, ui.RoleRadio, ui.RoleTab, ui.RoleTextField, ui.RoleComboBox, ui.RolePopUpButton} {
		if control, ok := tt.AccessByRole(role, label); ok {
			return control.Bounds
		}
	}
	t.Fatalf("%q has no accessible control", label)
	return ui.Rect{}
}

func layoutBox(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok || box.W <= 0 || box.H <= 0 {
		t.Fatalf("%q has no visible geometry: %+v (found=%t)", label, box, ok)
	}
	return box
}

func assertNear(t *testing.T, label string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 1 {
		t.Errorf("%s = %.2f, want %.2f DIPs", label, got, want)
	}
}

func assertInside(t *testing.T, label string, child, parent ui.Rect) {
	t.Helper()
	if child.X < parent.X-1 || child.Y < parent.Y-1 ||
		child.X+child.W > parent.X+parent.W+1 || child.Y+child.H > parent.Y+parent.H+1 {
		t.Errorf("%s outside its pane: child=%+v parent=%+v", label, child, parent)
	}
}

func seedLayoutData(a *App) {
	a.project.Name = "示例项目"
	a.project.Folders = []apifox.Folder{{ID: "layout-folder", Name: "用户模块", Requests: []apifox.Request{{
		ID: "layout-request", Name: "获取当前用户", Method: "GET", URL: "https://example.invalid/users/me",
		ParameterVersion: 2, BodyType: "none", AuthType: "none",
		QueryParams: []apifox.KV{{Enabled: true, Key: "include", Value: "profile,roles", Desc: "附加字段"}},
	}}}}
	a.openRequest("layout-folder", "layout-request")
	a.tree.Open.Add("folder:layout-folder")
	a.ActiveTab().result = &apifox.RequestResult{
		OK: true, StatusCode: 200, StatusText: "OK", DurationMs: 128, SizeBytes: 30,
		Body: `{"id":42,"name":"示例用户"}`, Headers: map[string]string{"Content-Type": "application/json"},
	}
	a.project.Scenarios = []apifox.TestScenario{{ID: "layout-scenario", Name: "用户流程", Steps: []apifox.TestStep{{
		Name: "查询用户", Request: apifox.Request{Method: "GET", URL: "https://example.invalid/users/me", BodyType: "none"},
	}}}}
	a.mockConfig.Routes = []apifox.MockRoute{{
		ID: "layout-route", Name: "用户 Mock", Enabled: true, Method: "GET", Path: "/users/{id}",
		StatusCode: 200, ContentType: "application/json", Body: `{"id":1}`,
	}}
}

// Optional local snapshots contain fixture data only and go to a caller-chosen
// scratch directory, not to the user's workspace or application storage.
func layoutSnapshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("GODRAW_LAYOUT_SNAPSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, tt.Image()); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestProjectLibraryGeometry(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1440, 900}, {1024, 680}} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/dark=%t", size.w, size.h, dark), func(t *testing.T) {
				a, tt := newTest(t, size.w, size.h)
				tt.SetDark(dark)
				tt.Frame()
				assertShellGeometry(t, tt, size.w, size.h)
				page := layoutBox(t, tt, "项目管理页面")
				card := layoutBox(t, tt, "项目卡片:"+a.project.ID)
				if card.W > 360 || card.W < 244 {
					t.Fatalf("single card not bounded: %+v", card)
				}
				assertInside(t, "single card", card, page)
				assertNear(t, "card height inside selection ring", card.H, projectCardHeight-4)
				for _, label := range []string{"新建项目按钮", "搜索项目"} {
					box := layoutBox(t, tt, label)
					if box.W < 44 || box.H < 44 {
						t.Errorf("%s has a small hit target: %+v", label, box)
					}
					assertInside(t, label, box, page)
				}
				// Compact cards use 32 DIP controls; page-level actions stay 44.
				for _, label := range []string{"管理 示例项目", "进入工作区：示例项目"} {
					box := layoutBox(t, tt, label)
					if box.W < 32 || box.H < 32 {
						t.Errorf("%s has a small hit target: %+v", label, box)
					}
					assertInside(t, label, box, page)
				}
				layoutSnapshot(t, tt, fmt.Sprintf("library-single-%dx%d-dark-%t", size.w, size.h, dark))
				for i := 1; i < 6; i++ {
					a.catalog.Projects = append(a.catalog.Projects, apifox.ProjectSummary{
						ID: fmt.Sprintf("fixture-%d", i), Name: fmt.Sprintf("演示项目 %d", i),
						RequestCount: i * 4, EnvironmentCount: 2, ScenarioCount: i, UpdatedAt: "2026-11-30T10:30:00Z",
					})
				}
				tt.Frame()
				first := layoutBox(t, tt, "项目卡片:"+a.project.ID)
				second := layoutBox(t, tt, "项目卡片:fixture-1")
				if second.X <= first.X+first.W {
					t.Errorf("projects did not form a grid: %+v / %+v", first, second)
				}
				assertNear(t, "first-row card Y", second.Y, first.Y)
				assertNear(t, "equal card widths", second.W, first.W)
				for _, id := range []string{a.project.ID, "fixture-1", "fixture-2"} {
					card := layoutBox(t, tt, "项目卡片:"+id)
					metrics := layoutBox(t, tt, "项目规模:"+id)
					footer := layoutBox(t, tt, "项目页脚:"+id)
					assertInside(t, "metrics", metrics, card)
					assertInside(t, "footer", footer, card)
					if footer.Y < metrics.Y+metrics.H {
						t.Error("footer overlaps metrics")
					}
				}
				layoutSnapshot(t, tt, fmt.Sprintf("library-multi-%dx%d-dark-%t", size.w, size.h, dark))
				a.catalog.Projects[1].Name = strings.Repeat("长", 80)
				tt.Frame()
				longCard := layoutBox(t, tt, "项目卡片:fixture-1")
				longTitle := layoutBox(t, tt, "项目名称:fixture-1")
				assertInside(t, "80-rune title", longTitle, longCard)
				assertNear(t, "long-name card height", longCard.H, projectCardHeight-4)
				a.search = "not-found"
				tt.Frame()
				assertInside(t, "empty result", layoutBox(t, tt, "没有匹配的项目"), page)
				layoutSnapshot(t, tt, fmt.Sprintf("library-empty-%dx%d-dark-%t", size.w, size.h, dark))
			})
		}
	}
}

func TestRequestWorkbenchGeometryAndPinnedLine(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1440, 900}, {1024, 680}} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/dark=%t", size.w, size.h, dark), func(t *testing.T) {
				a, tt := newTest(t, size.w, size.h)
				tt.SetDark(dark)
				seedLayoutData(a)
				a.page = PageAPIs
				tab := a.ActiveTab()
				tab.request.QueryParams = nil
				for i := 0; i < 120; i++ {
					tab.request.QueryParams = append(tab.request.QueryParams, apifox.KV{
						Enabled: i%2 == 0, Key: fmt.Sprintf("long-param-%02d", i), Value: strings.Repeat("内容", 30),
					})
				}
				tt.Frame()
				assertAPIPageGeometry(t, tt, layoutBox(t, tt, "接口页面"))
				line := layoutBox(t, tt, "请求操作栏")
				config := layoutBox(t, tt, "请求参数区")
				identity := layoutBox(t, tt, "接口名称路径状态")
				response := layoutBox(t, tt, "响应面板")
				separator := layoutBox(t, tt, apiSeparatorLabel)
				// The selected reference deliberately scrolls in the short desktop.
				// Reveal a row, rather than changing the initial 48% design proportion.
				tt.Scroll(config.X+config.W/2, config.Y+config.H/2, 0, 168)
				tt.Frame()
				row := editorControlBox(t, tt, "query-2-key")
				if visible := min(row.Y+row.H, config.Y+config.H) - max(row.Y, config.Y); visible < 30 {
					t.Errorf("parameter row not readable after scrolling: %.1f DIPs", visible)
				}
				tt.Scroll(config.X+config.W/2, config.Y+config.H/2, 0, 10000)
				tt.Frame()
				after := layoutBox(t, tt, "请求操作栏")
				assertNear(t, "pinned request line Y", after.Y, line.Y)
				assertNear(t, "pinned request line height", after.H, line.H)
				assertNear(t, "pinned identity Y", layoutBox(t, tt, "接口名称路径状态").Y, identity.Y)
				assertNear(t, "pinned response Y", layoutBox(t, tt, "响应面板").Y, response.Y)
				assertNear(t, "pinned separator Y", layoutBox(t, tt, apiSeparatorLabel).Y, separator.Y)
				// At absolute bottom the placeholder and note follow the last existing row.
				// Position that row in view instead of requiring it to align with scroll-end.
				if size.w == 1024 {
					tt.Scroll(config.X+config.W/2, config.Y+config.H/2, 0, -32)
					tt.Frame()
				}
				last := editorControlBox(t, tt, "query-119-key")
				if visible := min(last.Y+last.H, config.Y+config.H) - max(last.Y, config.Y); visible < 30 {
					t.Errorf("120-row parameter scroll cannot reach final row: %.1f DIPs", visible)
				}
				click(t, tt, "Body")
				for _, label := range []string{"none", "JSON", "Text", "x-www-form-urlencoded", "form-data"} {
					box := editorControlBox(t, tt, label)
					if box.W < apiControl || box.H < apiControl {
						t.Errorf("Body radio %s hit target too small: %+v", label, box)
					}
					assertInside(t, label, box, layoutBox(t, tt, "请求面板"))
				}
				click(t, tt, "JSON")
				format := editorControlBox(t, tt, "格式化 JSON")
				if format.W < apiControl || format.H < apiControl {
					t.Errorf("format action hit target too small: %+v", format)
				}
				body := editorControlBox(t, tt, "请求正文")
				config = layoutBox(t, tt, "请求参数区")
				if size.w == 1024 {
					tt.Scroll(config.X+config.W/2, config.Y+config.H/2, 0, 100)
					tt.Frame()
					body = editorControlBox(t, tt, "请求正文")
				}
				assertNear(t, "body editor height", body.H, 220)
				if visible := min(body.Y+body.H, config.Y+config.H) - max(body.Y, config.Y); visible < 44 {
					t.Errorf("Body draft is not readable in its scroll viewport: %.1f DIPs", visible)
				}
				layoutSnapshot(t, tt, fmt.Sprintf("request-workbench-body-%dx%d-dark-%t", size.w, size.h, dark))
			})
		}
	}
}

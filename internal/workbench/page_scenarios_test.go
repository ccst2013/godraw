package workbench

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// seedScenario gives the page one chosen scenario with two ordered steps.
func seedScenario(a *App) {
	a.project.Scenarios = []apifox.TestScenario{{ID: "scenario-test", Name: "用户流程", Steps: []apifox.TestStep{
		{Name: "查询用户", Request: apifox.Request{Method: "GET", URL: "https://example.invalid/users/me", BodyType: "none"}},
		{Name: "创建用户", Request: apifox.Request{Method: "POST", URL: "https://example.invalid/users", BodyType: "json"}},
	}}}
	a.scenarioIndex = 0
	a.stepIndex = 0
}

// TestScenarioPageGeometry checks dir-1's fixed sizes: the 240 sidebar, the 30
// table head, 32 rows, the 38 tab strip and the 168 report panel.
func TestScenarioPageGeometry(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "场景")
	seedScenario(a)
	tt.Frame()
	assertNear(t, "scenario sidebar width", layoutBox(t, tt, "场景列表栏").W, 240)
	assertNear(t, "step table head height", layoutBox(t, tt, "场景步骤表头").H, 30)
	assertNear(t, "step row height", layoutBox(t, tt, "场景步骤行:1").H, 32)
	assertNear(t, "edit tabs height", layoutBox(t, tt, "场景编辑标签").H, 38)
	assertNear(t, "report panel height", layoutBox(t, tt, "场景报告").H, 168)
	report := layoutBox(t, tt, "场景报告")
	page := layoutBox(t, tt, "场景页面")
	assertInside(t, "report panel", report, page)
}

func TestScenarioSearchFiltersList(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "场景")
	a.project.Scenarios = []apifox.TestScenario{
		{ID: "s1", Name: "登录冒烟"},
		{ID: "s2", Name: "下单主流程"},
		{ID: "s3", Name: "Alpha check"},
	}
	tt.Frame()
	a.scenarioSearch = "登录"
	tt.Frame()
	if _, ok := tt.Find("登录冒烟"); !ok {
		t.Fatal("the matching scenario disappeared")
	}
	if _, ok := tt.Find("下单主流程"); ok {
		t.Fatal("the search kept a non-matching scenario")
	}
	// contains, ignoring case.
	a.scenarioSearch = "ALPHA"
	tt.Frame()
	if _, ok := tt.Find("Alpha check"); !ok {
		t.Fatal("the search must ignore case")
	}
	a.scenarioSearch = "没有这个"
	tt.Frame()
	if _, ok := tt.Find("没有匹配的场景"); !ok {
		t.Fatal("an empty result needs its hint")
	}
	// Typing into the field drives the same filter.
	a.scenarioSearch = ""
	tt.Frame()
	clickControl(t, tt, ui.RoleTextField, "搜索场景")
	tt.Type("下单")
	tt.Frame()
	if a.scenarioSearch != "下单" {
		t.Fatalf("search field did not bind: %q", a.scenarioSearch)
	}
	if _, ok := tt.Find("登录冒烟"); ok {
		t.Fatal("typing did not filter the list")
	}
	if _, ok := tt.Find("下单主流程"); !ok {
		t.Fatal("typing dropped the matching scenario")
	}
}

func TestScenarioEditTabsSwitchPanes(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "场景")
	click(t, tt, "新建场景")
	click(t, tt, "+ 步骤")
	clickControl(t, tt, ui.RoleTab, "提取")
	if a.scenarioTab != 2 {
		t.Fatalf("tab = %d", a.scenarioTab)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "+ 提取器"); !ok {
		t.Fatal("the extract pane did not draw")
	}
	clickControl(t, tt, ui.RoleButton, "+ 提取器")
	if got := len(a.activeStep().Extractors); got != 1 {
		t.Fatalf("extractors = %d", got)
	}
	clickControl(t, tt, ui.RoleTab, "断言")
	if _, ok := tt.AccessByRole(ui.RoleButton, "+ 断言"); !ok {
		t.Fatal("the assert pane did not draw")
	}
	clickControl(t, tt, ui.RoleButton, "+ 断言")
	if got := len(a.activeStep().Assertions); got != 1 {
		t.Fatalf("assertions = %d", got)
	}
	clickControl(t, tt, ui.RoleTab, "Headers")
	if _, ok := tt.AccessByRole(ui.RoleTextField, "新参数名"); !ok {
		t.Fatal("the Headers pane did not draw its kv editor")
	}
	clickControl(t, tt, ui.RoleTab, "请求")
	if _, ok := tt.AccessByRole(ui.RoleTextField, "步骤 URL"); !ok {
		t.Fatal("the request pane did not draw")
	}
}

func TestScenarioStepAddMoveAndDelete(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "场景")
	click(t, tt, "新建场景")
	click(t, tt, "+ 步骤")
	click(t, tt, "+ 步骤")
	scenario := a.activeScenario()
	if len(scenario.Steps) != 2 {
		t.Fatalf("steps = %d", len(scenario.Steps))
	}
	first, second := scenario.Steps[0].Name, scenario.Steps[1].Name
	clickControl(t, tt, ui.RoleButton, "上移步骤 2")
	if scenario.Steps[0].Name != second || a.stepIndex != 0 {
		t.Fatalf("move up failed: %+v (stepIndex %d)", scenario.Steps, a.stepIndex)
	}
	clickControl(t, tt, ui.RoleButton, "下移步骤 1")
	if scenario.Steps[0].Name != first || a.stepIndex != 1 {
		t.Fatalf("move down failed: %+v (stepIndex %d)", scenario.Steps, a.stepIndex)
	}
	// Deleting a step asks first; 取消 keeps it.
	clickControl(t, tt, ui.RoleButton, "删除步骤 2")
	if a.confirmStep != 1 {
		t.Fatalf("confirmStep = %d", a.confirmStep)
	}
	if _, ok := tt.Find("删除步骤"); !ok {
		t.Fatal("the confirmation did not draw")
	}
	if len(a.activeScenario().Steps) != 2 {
		t.Fatal("the step was removed before confirmation")
	}
	clickControl(t, tt, ui.RoleButton, "取消")
	if a.confirmStep != -1 || len(a.activeScenario().Steps) != 2 {
		t.Fatal("取消 must keep the step")
	}
	clickControl(t, tt, ui.RoleButton, "删除步骤 2")
	clickControl(t, tt, ui.RoleButton, "确认删除")
	steps := a.activeScenario().Steps
	if len(steps) != 1 || steps[0].Name != first {
		t.Fatalf("confirmed delete left %+v", steps)
	}
}

func TestScenarioDeleteNeedsConfirmation(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "场景")
	click(t, tt, "新建场景")
	click(t, tt, "+ 步骤")
	clickControl(t, tt, ui.RoleButton, "删除场景")
	if !a.confirmScenario {
		t.Fatal("the confirmation did not open")
	}
	if len(a.project.Scenarios) != 1 {
		t.Fatal("the scenario was removed before confirmation")
	}
	clickControl(t, tt, ui.RoleButton, "取消")
	if a.confirmScenario || len(a.project.Scenarios) != 1 {
		t.Fatal("取消 must keep the scenario")
	}
	clickControl(t, tt, ui.RoleButton, "删除场景")
	clickControl(t, tt, ui.RoleButton, "确认删除")
	if len(a.project.Scenarios) != 0 {
		t.Fatalf("scenarios = %d", len(a.project.Scenarios))
	}
	if _, ok := tt.Find("还没有场景"); !ok {
		t.Fatal("the empty state did not draw")
	}
}

func TestScenarioEmptyStates(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "场景")
	if _, ok := tt.Find("还没有场景"); !ok {
		t.Fatal("the empty state is missing")
	}
	clickControl(t, tt, ui.RoleButton, "新建场景")
	if len(a.project.Scenarios) != 1 {
		t.Fatal("the empty state did not create a scenario")
	}
	if _, ok := tt.Find("还没有步骤，点「+ 步骤」添加。"); !ok {
		t.Fatal("the step table placeholder is missing")
	}
	if _, ok := tt.Find("运行场景后，这里显示每一步的结果。"); !ok {
		t.Fatal("the report placeholder is missing")
	}
}

func TestScenarioRunsStepsExtractsAndAsserts(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"token":"abc123"}`))
		default:
			if r.URL.Query().Get("t") == "abc123" {
				_, _ = w.Write([]byte(`{"user":"alice"}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer server.Close()

	click(t, tt, "场景")
	click(t, tt, "新建场景")
	click(t, tt, "+ 步骤")
	scenario := a.activeScenario()
	first := &scenario.Steps[0]
	first.Request.URL = server.URL + "/token"
	first.Extractors = []apifox.Extractor{{Var: "token", Source: "json", Expr: "token"}}

	click(t, tt, "+ 步骤")
	second := &scenario.Steps[1]
	second.Request.URL = server.URL + "/me?t={{token}}"
	second.Assertions = []apifox.Assertion{{Type: "status", Op: "equals", Expected: "200"}}
	tt.Frame()
	if _, ok := tt.Find("2 步骤 · 未运行"); !ok {
		t.Fatal("the list meta must read 未运行 before a run")
	}

	click(t, tt, "运行场景")
	waitForFrame(t, tt, func() bool { return a.scenarioResult != nil })
	report := a.scenarioResult
	if report.Error != "" {
		t.Fatalf("report error = %q", report.Error)
	}
	if !report.Passed || report.PassCount != 2 || report.FailCount != 0 {
		t.Fatalf("report = %+v", report)
	}
	if got := report.Steps[0].Extracted["token"]; got != "abc123" {
		t.Fatalf("extracted = %q", got)
	}
	if _, ok := tt.Find("执行报告"); !ok {
		t.Fatal("the report did not draw")
	}
	for _, chip := range []string{"2 通过", "0 失败", "0 跳过"} {
		if _, ok := tt.Find(chip); !ok {
			t.Fatalf("report chip %q missing", chip)
		}
	}
	for i := range report.Steps {
		if box := layoutBox(t, tt, fmt.Sprintf("报告步骤:%d", i+1)); box.H <= 0 {
			t.Fatalf("report step %d did not draw", i+1)
		}
	}
	if _, ok := tt.Find("2 步骤 · 通过"); !ok {
		t.Fatal("the list meta did not take the verdict")
	}
}

func TestScenarioStopsOnFailure(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	click(t, tt, "场景")
	click(t, tt, "新建场景")
	a.activeScenario().StopOnFailure = true
	for i := 0; i < 2; i++ {
		click(t, tt, "+ 步骤")
		step := &a.activeScenario().Steps[i]
		step.Request.URL = server.URL
		step.Assertions = []apifox.Assertion{{Type: "status", Op: "equals", Expected: "200"}}
	}
	tt.Frame()
	click(t, tt, "运行场景")
	waitForFrame(t, tt, func() bool { return a.scenarioResult != nil })
	if a.scenarioResult.Passed {
		t.Fatal("a failing scenario must not pass")
	}
	if a.scenarioResult.SkippedCount != 1 {
		t.Fatalf("skipped = %d (%s)", a.scenarioResult.SkippedCount, fmt.Sprint(a.scenarioResult.Steps))
	}
	if _, ok := tt.Find("1 跳过"); !ok {
		t.Fatal("the skipped chip missing")
	}
	if _, ok := tt.Find("跳过"); !ok {
		t.Fatal("the skipped step state missing")
	}
}

func TestScenarioCancel(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	click(t, tt, "场景")
	click(t, tt, "新建场景")
	click(t, tt, "+ 步骤")
	a.activeScenario().Steps[0].Request.URL = server.URL
	tt.Frame()
	click(t, tt, "运行场景")
	if _, ok := tt.Find("运行中…"); !ok {
		t.Fatal("the running chip missing")
	}
	click(t, tt, "取消运行")
	waitForFrame(t, tt, func() bool { return a.scenarioResult != nil })
	if !a.scenarioResult.Cancelled {
		t.Fatalf("report = %+v", a.scenarioResult)
	}
	if _, ok := tt.Find("已取消"); !ok {
		t.Fatal("the cancelled badge missing")
	}
}

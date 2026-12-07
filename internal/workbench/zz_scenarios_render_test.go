package workbench

import (
	"os"
	"testing"

	"godraw/internal/apifox"
)

func TestZZRenderScenarios(t *testing.T) {
	if os.Getenv("SCENARIO_RENDER") == "" {
		t.Skip("set SCENARIO_RENDER=1")
	}
	dir := os.Getenv("SCENARIO_RENDER_DIR")
	if dir == "" {
		dir = "/tmp"
	}
	a, tt := newTest(t, 1440, 900)
	a.project.Scenarios = []apifox.TestScenario{
		{ID: "sc-1", Name: "下单主流程", StopOnFailure: true, Steps: []apifox.TestStep{
			{Name: "创建订单", Request: apifox.Request{Method: "POST", URL: "{{baseUrl}}/orders"},
				Extractors: []apifox.Extractor{{Var: "orderId", Source: "body", Expr: "$.id"}},
				Assertions: []apifox.Assertion{{Type: "status", Op: "equals", Expected: "201"}}},
			{Name: "查询订单", Request: apifox.Request{Method: "GET", URL: "{{baseUrl}}/orders/{{orderId}}"},
				Assertions: []apifox.Assertion{{Type: "status", Op: "equals", Expected: "200"}}},
			{Name: "取消订单", Request: apifox.Request{Method: "DELETE", URL: "{{baseUrl}}/orders/{{orderId}}"},
				Assertions: []apifox.Assertion{{Type: "status", Op: "equals", Expected: "204"}}},
		}},
		{ID: "sc-2", Name: "登录冒烟", Steps: []apifox.TestStep{
			{Name: "登录", Request: apifox.Request{Method: "POST", URL: "{{baseUrl}}/login"}},
		}},
	}
	a.scenarioIndex = 0
	a.scenarioResult = &apifox.ScenarioReport{
		ScenarioName: "下单主流程", PassCount: 1, FailCount: 1, SkippedCount: 1, TotalMs: 63,
		Steps: []apifox.StepResult{
			{Name: "创建订单", State: "passed", StatusCode: 201, DurationMs: 27},
			{Name: "查询订单", State: "failed", StatusCode: 200, DurationMs: 36, Error: "断言 body.id 等于 {{orderId}} 不成立"},
			{Name: "取消订单", State: "skipped"},
		},
	}
	click(t, tt, "场景")
	tt.Frame()
	renderMockPNG(t, tt, dir+"/scenarios-page.png",
		[]string{"测试场景", "执行报告", "请求", "Headers", "提取", "断言", "运行场景", "失败即停"})
}

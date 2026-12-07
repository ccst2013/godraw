package workbench

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// addMockExpectViaDialog creates a non-default expectation through the dialog so
// the table has a Default row plus one editable row.
func addMockExpectViaDialog(t *testing.T, a *App, tt *ui.Tester, name string) {
	t.Helper()
	clickControl(t, tt, ui.RoleButton, "新建 Mock 期望")
	replaceEditorText(t, tt, "Mock 期望名称", name)
	clickControl(t, tt, ui.RoleButton, "保存")
	if a.mockExpectOpen {
		t.Fatal("the dialog must close after saving")
	}
}

// The table offers edit/delete/enable controls; the Default row is the fallback
// so it has no delete button and its enable switch is locked on.
func TestMockExpectationTableActions(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	if len(route.Expectations) != 1 || !route.Expectations[0].Default {
		t.Fatalf("default expectation missing: %+v", route.Expectations)
	}
	addMockExpectViaDialog(t, a, tt, "条件期望")
	if len(route.Expectations) != 2 {
		t.Fatalf("expectations = %d", len(route.Expectations))
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "编辑 Mock 期望 1"); !ok {
		t.Fatal("the Default row edit button is missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "编辑 Mock 期望 2"); !ok {
		t.Fatal("the second row edit button is missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "删除 Mock 期望 2"); !ok {
		t.Fatal("the second row delete button is missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "删除 Mock 期望 1"); ok {
		t.Fatal("the Default row must not render a delete button")
	}
	def, ok := tt.AccessByRole(ui.RoleSwitch, "启用期望 默认期望")
	if !ok || !def.Disabled {
		t.Fatalf("the Default switch must be disabled: %+v ok=%t", def, ok)
	}
	second, ok := tt.AccessByRole(ui.RoleSwitch, "启用期望 条件期望")
	if !ok || second.Disabled {
		t.Fatalf("the second switch must be editable: %+v ok=%t", second, ok)
	}
	// Toggling a non-default switch edits the model and marks the config dirty.
	clickControl(t, tt, ui.RoleSwitch, "启用期望 条件期望")
	if route.Expectations[1].Enabled {
		t.Fatal("the switch must disable the expectation")
	}
	if !a.mockDirty {
		t.Fatal("toggling the switch must mark the config dirty")
	}
}

// Creating an expectation asks for a name and conditions in a dialog; saving
// appends a row after the Default. A blank name is refused inline.
func TestMockExpectationAddDialog(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	clickControl(t, tt, ui.RoleButton, "新建 Mock 期望")
	if !a.mockExpectOpen || a.mockExpectEditID != "" {
		t.Fatalf("dialog = %v editID = %q", a.mockExpectOpen, a.mockExpectEditID)
	}
	if _, ok := tt.Find("新建期望"); !ok {
		t.Fatal("the create dialog title is missing")
	}
	clickControl(t, tt, ui.RoleButton, "保存")
	if a.mockExpectErr != "请输入期望名称" || len(route.Expectations) != 1 {
		t.Fatalf("err = %q expectations = %d", a.mockExpectErr, len(route.Expectations))
	}
	replaceEditorText(t, tt, "Mock 期望名称", "会员响应")
	clickControl(t, tt, ui.RoleButton, "添加条件")
	if len(a.mockExpectDraft.Conditions) != 1 {
		t.Fatalf("conditions = %d", len(a.mockExpectDraft.Conditions))
	}
	replaceEditorText(t, tt, "Mock 条件1参数名", "vip")
	replaceEditorText(t, tt, "Mock 条件1参数值", "1")
	clickControl(t, tt, ui.RoleButton, "保存")
	if a.mockExpectOpen {
		t.Fatal("the dialog must close on save")
	}
	if len(route.Expectations) != 2 {
		t.Fatalf("expectations = %d", len(route.Expectations))
	}
	added := route.Expectations[1]
	if added.Name != "会员响应" || added.Default || !added.Enabled || added.StatusCode != 200 {
		t.Fatalf("added expectation = %+v", added)
	}
	if len(added.Conditions) != 1 {
		t.Fatalf("conditions = %+v", added.Conditions)
	}
	cond := added.Conditions[0]
	if cond.Name != "vip" || cond.Value != "1" || cond.Source != "query" || cond.Op != "eq" {
		t.Fatalf("condition = %+v", cond)
	}
	if !a.mockDirty {
		t.Fatal("saving must mark the config dirty")
	}
	if !tt.HasText("会员响应") {
		t.Fatal("the new row is missing from the table")
	}
	if !tt.HasText("query.vip 等于 1") {
		t.Fatal("the table must show the condition itself, not a count")
	}
}

// Editing an expectation loads its values into the dialog; changing the status
// code and saving updates the table.
func TestMockExpectationEditDialog(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	addMockExpectViaDialog(t, a, tt, "错误响应")
	if len(route.Expectations) != 2 {
		t.Fatalf("expectations = %d", len(route.Expectations))
	}
	clickControl(t, tt, ui.RoleButton, "编辑 Mock 期望 2")
	if !a.mockExpectOpen || a.mockExpectEditID != route.Expectations[1].ID {
		t.Fatalf("dialog = %v editID = %q", a.mockExpectOpen, a.mockExpectEditID)
	}
	if _, ok := tt.Find("编辑期望"); !ok {
		t.Fatal("the edit dialog title is missing")
	}
	field, ok := tt.Access("Mock 期望状态码")
	if !ok || field.Value != "200" {
		t.Fatalf("status field = %+v ok=%t", field, ok)
	}
	replaceEditorText(t, tt, "Mock 期望状态码", "404")
	clickControl(t, tt, ui.RoleButton, "保存")
	if route.Expectations[1].StatusCode != 404 {
		t.Fatalf("status = %d", route.Expectations[1].StatusCode)
	}
	if len(route.Expectations) != 2 {
		t.Fatalf("editing must not add a row: %d", len(route.Expectations))
	}
	if !tt.HasText("404") {
		t.Fatal("the table must show the updated status code")
	}
}

// The −/+ steppers nudge the numeric fields within their clamped ranges.
func TestMockExpectationSteppers(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 期望")
	replaceEditorText(t, tt, "Mock 期望名称", "步进")
	clickControl(t, tt, ui.RoleButton, "增加状态码")
	if a.mockExpectStatus != "201" {
		t.Fatalf("status = %q", a.mockExpectStatus)
	}
	clickControl(t, tt, ui.RoleButton, "减少延迟")
	if a.mockExpectDelay != "0" {
		t.Fatalf("delay must clamp at 0: %q", a.mockExpectDelay)
	}
	clickControl(t, tt, ui.RoleButton, "增加延迟")
	if a.mockExpectDelay != "50" {
		t.Fatalf("delay = %q", a.mockExpectDelay)
	}
	clickControl(t, tt, ui.RoleButton, "保存")
	exp := a.mockConfig.Routes[0].Expectations[1]
	if exp.StatusCode != 201 || exp.DelayMs != 50 {
		t.Fatalf("saved expectation = %+v", exp)
	}
}

// Deleting a non-default expectation asks first; the Default always survives.
func TestMockExpectationDeleteAsksFirst(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	addMockExpectViaDialog(t, a, tt, "临时期望")
	if len(route.Expectations) != 2 {
		t.Fatalf("expectations = %d", len(route.Expectations))
	}
	clickControl(t, tt, ui.RoleButton, "删除 Mock 期望 2")
	if a.confirmMockExpect != 2 {
		t.Fatalf("confirm = %d, deleting must ask", a.confirmMockExpect)
	}
	if len(route.Expectations) != 2 {
		t.Fatalf("expectations = %d before confirmation", len(route.Expectations))
	}
	clickControl(t, tt, ui.RoleButton, "取消")
	if a.confirmMockExpect != 0 || len(route.Expectations) != 2 {
		t.Fatalf("取消 must keep the expectation: %d %d", a.confirmMockExpect, len(route.Expectations))
	}
	clickControl(t, tt, ui.RoleButton, "删除 Mock 期望 2")
	clickControl(t, tt, ui.RoleButton, "删除")
	if len(route.Expectations) != 1 || !route.Expectations[0].Default {
		t.Fatalf("after confirm: %+v", route.Expectations)
	}
	// The Default is guarded even when removal is asked directly.
	a.removeMockExpectation(0)
	if len(route.Expectations) != 1 {
		t.Fatalf("the Default must survive removal: %d", len(route.Expectations))
	}
}

// Editing the Default keeps it the enabled fallback; its dialog switch is locked.
func TestMockExpectationDefaultEditLocked(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	clickControl(t, tt, ui.RoleButton, "编辑 Mock 期望 1")
	if a.mockExpectEditID != route.Expectations[0].ID {
		t.Fatalf("editID = %q", a.mockExpectEditID)
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "启用期望")
	if !ok || !sw.Disabled {
		t.Fatalf("the Default dialog switch must be disabled: %+v ok=%t", sw, ok)
	}
	replaceEditorText(t, tt, "Mock 期望名称", "兜底响应")
	clickControl(t, tt, ui.RoleButton, "保存")
	if route.Expectations[0].Name != "兜底响应" || !route.Expectations[0].Default || !route.Expectations[0].Enabled {
		t.Fatalf("default after edit = %+v", route.Expectations[0])
	}
	if len(route.Expectations) != 1 {
		t.Fatalf("editing must not add a row: %d", len(route.Expectations))
	}
}

// The 条件 column renders each condition as 位置.参数名 比较 值, joins several
// with 且 and reads 无条件 for the fallback. It sits between the name and the
// status code, takes the flexible width and wraps with its row.
func TestMockExpectationConditionsColumn(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	route := &a.mockConfig.Routes[0]
	if _, ok := tt.Find("条件"); !ok {
		t.Fatal("the table must head the column 条件")
	}
	if tt.HasText("条件数") {
		t.Fatal("the count column must be gone")
	}
	if !tt.HasText("无条件") {
		t.Fatal("the Default row must read 无条件")
	}
	clickControl(t, tt, ui.RoleButton, "新建 Mock 期望")
	replaceEditorText(t, tt, "Mock 期望名称", "多条件")
	clickControl(t, tt, ui.RoleButton, "添加条件")
	replaceEditorText(t, tt, "Mock 条件1参数名", "id")
	replaceEditorText(t, tt, "Mock 条件1参数值", "1")
	clickControl(t, tt, ui.RoleButton, "添加条件")
	replaceEditorText(t, tt, "Mock 条件2参数名", "token")
	replaceEditorText(t, tt, "Mock 条件2参数值", "abc")
	// The second condition reads a header with a non-eq comparison.
	a.mockExpectDraft.Conditions[1].Source = "header"
	a.mockExpectDraft.Conditions[1].Op = "ne"
	tt.Frame()
	clickControl(t, tt, ui.RoleButton, "保存")
	if len(route.Expectations) != 2 {
		t.Fatalf("expectations = %d", len(route.Expectations))
	}
	if !tt.HasText("query.id 等于 1 且 header.token 不等于 abc") {
		t.Fatalf("the column must join both conditions: %v", tt.Texts())
	}
	if !tt.HasText("无条件") {
		t.Fatal("the Default row must still read 无条件")
	}
	name := layoutBox(t, tt, "期望名称")
	cond := layoutBox(t, tt, "条件")
	status := layoutBox(t, tt, "状态码")
	delay := layoutBox(t, tt, "延迟")
	enable := layoutBox(t, tt, "启用")
	action := layoutBox(t, tt, "操作")
	xs := []float32{name.X, cond.X, status.X, delay.X, enable.X, action.X}
	for i := 1; i < len(xs); i++ {
		if xs[i] <= xs[i-1] {
			t.Fatalf("column order drifted: %v", xs)
		}
	}
	// Find returns the header's own text box, so the flexible width shows as
	// the room between 条件 and the column that follows it.
	if status.X-cond.X < 100 {
		t.Fatalf("the 条件 column must take the flexible width: cond=%+v status=%+v", cond, status)
	}
	// A long value wraps, and the row grows with the text.
	long := strings.Repeat("很长的值", 12)
	route.Expectations[1].Conditions[1].Value = long
	tt.Frame()
	wrapped := layoutBox(t, tt, "query.id 等于 1 且 header.token 不等于 "+long)
	if wrapped.H <= 20 {
		t.Fatalf("the condition must wrap and grow its row: %+v", wrapped)
	}
}

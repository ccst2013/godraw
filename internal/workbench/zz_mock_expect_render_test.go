package workbench

import (
	"encoding/json"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func renderMockPNG(t *testing.T, tt *ui.Tester, path string, queries []string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	out := map[string]any{}
	for _, q := range queries {
		if r, ok := tt.Find(q); ok {
			out[q] = []float64{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}
		}
	}
	raw, _ := json.Marshal(out)
	_ = os.WriteFile(path+".json", raw, 0o644)
}

func TestZZRenderMockExpectDialog(t *testing.T) {
	if os.Getenv("MOCK_EXPECT_RENDER") == "" {
		t.Skip("set MOCK_EXPECT_RENDER=1")
	}
	dir := os.Getenv("MOCK_EXPECT_RENDER_DIR")
	if dir == "" {
		dir = "/tmp"
	}
	_, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 路由")
	clickControl(t, tt, ui.RoleButton, "新建 Mock 期望")
	replaceEditorText(t, tt, "Mock 期望名称", "条件期望")
	clickControl(t, tt, ui.RoleButton, "添加条件")
	replaceEditorText(t, tt, "Mock 条件1参数名", "id")
	replaceEditorText(t, tt, "Mock 条件1参数值", "1")
	clickControl(t, tt, ui.RoleButton, "保存")
	tt.Frame()
	renderMockPNG(t, tt, dir+"/mock-table-conditions.png",
		[]string{"条件", "query.id 等于 1", "无条件", "启用", "操作"})
	clickControl(t, tt, ui.RoleButton, "编辑 Mock 期望 2")
	tt.Frame()
	renderMockPNG(t, tt, dir+"/mock-expect-dialog.png",
		[]string{"期望名称", "启用期望", "参数条件", "返回数据", "JSON 格式化", "JSON 压缩", "响应体", "保存", "取消"})
	tt.Advance(100 * time.Millisecond)
}

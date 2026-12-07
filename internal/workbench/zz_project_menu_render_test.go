package workbench

import (
	"os"
	"testing"
)

func TestZZRenderProjectMenu(t *testing.T) {
	if os.Getenv("PROJECT_MENU_RENDER") == "" {
		t.Skip("set PROJECT_MENU_RENDER=1")
	}
	dir := os.Getenv("PROJECT_MENU_RENDER_DIR")
	if dir == "" {
		dir = "/tmp"
	}
	_, tt := newTest(t, 1440, 900)
	click(t, tt, "管理 示例项目")
	tt.Frame()
	renderMockPNG(t, tt, dir+"/project-menu.png",
		[]string{"重命名", "删除项目", "当前项目不能删除"})
}

func TestZZRenderFolderMenu(t *testing.T) {
	if os.Getenv("PROJECT_MENU_RENDER") == "" {
		t.Skip("set PROJECT_MENU_RENDER=1")
	}
	dir := os.Getenv("PROJECT_MENU_RENDER_DIR")
	if dir == "" {
		dir = "/tmp"
	}
	_, tt := newTest(t, 1440, 900)
	click(t, tt, "接口")
	createFolderInside(t, tt, "示例目录", "")
	click(t, tt, "示例目录目录操作")
	tt.Frame()
	if tt.HasText("导入 OpenAPI…") || tt.HasText("导出 OpenAPI…") {
		t.Fatal("the OpenAPI entries must be gone")
	}
	renderMockPNG(t, tt, dir+"/folder-menu.png",
		[]string{"添加接口", "导入 curl/wget 命令…", "新增目录", "重命名", "复制目录", "移动到…", "删除目录…"})
}

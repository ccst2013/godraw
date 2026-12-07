package workbench

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

func sampleAt(tt *ui.Tester, x, y float32) string {
	r, g, b, _ := tt.Image().At(int(x), int(y)).RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func TestButtonsDimWhilePressed(t *testing.T) {
	_, tt := newTest(t, 1440, 900)
	click(t, tt, "Mock")
	// primary button: 启动服务
	send, ok := tt.AccessByRole(ui.RoleButton, "启动服务")
	if !ok {
		t.Fatal("start button missing")
	}
	cx, cy := send.Bounds.X+send.Bounds.W/2, send.Bounds.Y+4
	normal := sampleAt(tt, cx, cy)
	tt.Move(cx, cy)
	tt.Frame()
	hover := sampleAt(tt, cx, cy)
	tt.Press(cx, cy)
	tt.Frame()
	pressed := sampleAt(tt, cx, cy)
	tt.Release(cx, cy)
	tt.Frame()
	after := sampleAt(tt, cx, cy)
	t.Logf("primary normal=%s hover=%s pressed=%s after=%s", normal, hover, pressed, after)
	if pressed == hover || pressed == normal {
		t.Fatalf("primary did not dim while pressed: %s vs %s/%s", pressed, hover, normal)
	}
	if after != hover {
		t.Fatalf("primary did not return to hover after release: %s vs %s", after, hover)
	}
	// secondary button: 保存配置
	save, ok := tt.AccessByRole(ui.RoleButton, "保存配置")
	if !ok {
		t.Fatal("save button missing")
	}
	sx, sy := save.Bounds.X+4, save.Bounds.Y+save.Bounds.H/2
	sNormal := sampleAt(tt, sx, sy)
	tt.Move(sx, sy)
	tt.Frame()
	sHover := sampleAt(tt, sx, sy)
	tt.Press(sx, sy)
	tt.Frame()
	sPressed := sampleAt(tt, sx, sy)
	tt.Release(sx, sy)
	tt.Frame()
	t.Logf("secondary normal=%s hover=%s pressed=%s", sNormal, sHover, sPressed)
	if sPressed == sHover || sPressed == sNormal {
		t.Fatalf("secondary did not dim while pressed: %s vs %s/%s", sPressed, sHover, sNormal)
	}
}

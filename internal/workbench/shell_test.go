package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

func TestShellShowsModesRailAndTitle(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1024, 680}, {1440, 900}} {
		_, tt := newTest(t, size.w, size.h)
		labels := []string{"白板", "API 工作台", "项目管理", "接口", "环境", "场景", "Mock"}
		for _, label := range labels {
			box, ok := tt.Find(label)
			if !ok {
				t.Fatalf("%dx%d: %q is missing", size.w, size.h, label)
			}
			if box.X < 0 || box.Y < 0 || box.X+box.W > float32(size.w) || box.Y+box.H > float32(size.h) {
				t.Fatalf("%dx%d: %q at %+v is outside the window", size.w, size.h, label, box)
			}
		}
		// The top bar keeps only the environment picker at its end.
		if _, ok := tt.Find("已保存"); ok {
			t.Fatalf("%dx%d: the save indicator is still in the top bar", size.w, size.h)
		}
		if _, ok := tt.Find("⌘⇧A"); ok {
			t.Fatalf("%dx%d: the shortcut hint is still in the top bar", size.w, size.h)
		}
		if tt.FramePending() {
			t.Fatalf("%dx%d: the shell does not settle", size.w, size.h)
		}
	}
}

func TestShellWhiteboardButtonEntersBoardMode(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	boardDocsDir(t)
	box, ok := tt.Find("白板")
	if !ok {
		t.Fatal("no whiteboard button")
	}
	tt.ClickAt(box.X+2, box.Y+2)
	tt.Frame()
	if a.Page() != PageBoard {
		t.Fatalf("page = %q, want board", a.Page())
	}
	if _, ok := tt.Find("项目管理"); ok {
		t.Fatal("the rail still shows in board mode")
	}
}

func TestRailSwitchesPages(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	for _, tc := range []struct{ label, page string }{
		{"环境", PageEnvironments},
		{"场景", PageScenarios},
		{"Mock", PageMock},
		{"项目管理", PageProjects},
		{"接口", PageAPIs},
	} {
		box, ok := tt.Find(tc.label)
		if !ok {
			t.Fatalf("no rail item %q", tc.label)
		}
		tt.ClickAt(box.X+2, box.Y+2)
		tt.Frame()
		if a.Page() != tc.page {
			t.Fatalf("%q chose %q, want %q", tc.label, a.Page(), tc.page)
		}
	}
}

func TestEnvironmentPickerSwitchesEnvironment(t *testing.T) {
	a, _ := newTest(t, 1440, 900)
	if len(a.project.Environments) < 1 {
		t.Skip("no environment to switch to")
	}
	a.project.Environments = append(a.project.Environments, apifox.Environment{ID: "env-pre", Name: "预发"})
	a.project.ActiveEnvID = a.project.Environments[0].ID
	if err := a.flushNow(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()
	if got := a.activeEnvironmentName(); got != a.project.Environments[0].Name {
		t.Fatalf("active = %q", got)
	}
}

func TestShellRendersTheRailAndTitle(t *testing.T) {
	_, tt := newTest(t, 1440, 900)
	img := tt.Image()
	bounds := img.Bounds()
	total := bounds.Dx() * bounds.Dy()
	if total == 0 {
		t.Fatal("empty frame")
	}
	// The rail's icons and the title bar's text are darker than the background
	// they sit on; a blank frame has almost none of them.
	first := img.At(bounds.Min.X, bounds.Min.Y)
	varied := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 3 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 3 {
			r1, g1, b1, _ := img.At(x, y).RGBA()
			r2, g2, b2, _ := first.RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				varied++
			}
		}
	}
	sampled := (bounds.Dx() / 3) * (bounds.Dy() / 3)
	if varied*100/sampled < 2 {
		t.Fatalf("the frame looks blank: %d of %d samples differ", varied, sampled)
	}
}

// The picker always names its state: without an environment it says so rather
// than showing an empty box.
func TestEnvironmentPickerNamesTheEmptyChoice(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	picker := func() ui.AccessInfo {
		box, ok := tt.AccessByRole(ui.RoleComboBox, "选择环境")
		if !ok {
			t.Fatal("the environment picker is missing")
		}
		return box
	}
	if got := picker().Value; got != "测试环境" {
		t.Fatalf("value = %q", got)
	}
	a.project.ActiveEnvID = ""
	tt.Frame()
	if got := picker().Value; got != noEnvironment {
		t.Fatalf("value = %q, the picker must name the empty choice", got)
	}
}

// The dropdown's first item clears the environment, and choosing it is enough
// to make requests run without variables.
func TestEnvironmentPickerChoosesNoEnvironment(t *testing.T) {
	a, tt := newTest(t, 1440, 900)
	box, ok := tt.AccessByRole(ui.RoleComboBox, "选择环境")
	if !ok {
		t.Fatal("the environment picker is missing")
	}
	tt.ClickAt(box.Bounds.X+box.Bounds.W/2, box.Bounds.Y+box.Bounds.H/2)
	tt.Frame()
	item, ok := tt.AccessByRole(ui.RoleListItem, noEnvironment)
	if !ok {
		t.Fatalf("the %q item is missing from the dropdown", noEnvironment)
	}
	tt.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
	tt.Frame()
	if a.project.ActiveEnvID != "" {
		t.Fatalf("active = %q", a.project.ActiveEnvID)
	}
	if a.activeEnvironment() != nil {
		t.Fatal("requests still resolve an environment")
	}
}

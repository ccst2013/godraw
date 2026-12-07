package workbench

import (
	"github.com/egoist/mygo/ui"
)

// topBarHeight is direction A's compact toolbar, independent of the native
// window title bar. It must not grow with the content below it.
const topBarHeight = 46

// topBar draws the window's title bar: the brand, the two modes, and what
// the mode shows at the end — the environment in API mode, the board's save
// state in whiteboard mode (direction one).
func (a *App) topBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(topBarHeight).Shrink(0).Label("工作台顶栏").PaddingX(t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconBoard).Size(18, 18).TextColor(t.TextMuted)
			ui.Text(c, "godraw").Bold()
		})
		ui.Spacer(c).Grow(0).Width(t.Space(1))
		a.modeSwitch(c)
		ui.Spacer(c).Grow(1)
		if a.page == PageBoard || a.boardBusy {
			p := apiColors(t)
			state := a.BoardSaveState()
			color := p.muted
			if state == "保存失败" || state == "打开失败" {
				color = p.danger
			}
			ui.Text(c, state).FontSize(12).TextColor(color).SingleLine()
		} else {
			a.environmentPicker(c)
		}
	})
}

// modeSwitch is the pair of modes the unified window offers; clicking the
// other one switches in place, saving what the current mode holds first.
func (a *App) modeSwitch(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(2).Radius(t.Radius).Background(t.Surface).Gap(2).Children(func() {
		a.modeTab(c, "mode-whiteboard", iconCanvas, "白板", a.page == PageBoard, func() { a.EnterBoard() })
		a.modeTab(c, "mode-api", iconBoard, "API 工作台", a.page != PageBoard, func() { a.EnterAPI() })
	})
}

// modeTab is one mode of the switch: the active one is a quiet badge, the
// other a button that switches.
func (a *App) modeTab(c *ui.Context, key string, glyph *ui.SVG, label string, active bool, fn func()) {
	t := c.Theme()
	if active {
		here := ui.Row(c).Padding(t.Space(0.75), t.Space(2)).Radius(t.Radius).
			Background(t.Background).Gap(t.Space(0.75)).AlignItems(ui.Center)
		here.Children(func() {
			ui.Icon(c, glyph).Size(15, 15)
			ui.Text(c, label).FontSize(12.5).Bold()
		})
		return
	}
	b := ui.ButtonBase(c.Key(key)).Padding(t.Space(0.75), t.Space(2)).Radius(t.Radius).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, glyph).Size(15, 15).TextColor(t.TextMuted)
		ui.Text(c, label).FontSize(12.5)
	})
	b.OnClick(fn)
}

// noEnvironment is the picker's own item: requests can run without variables,
// and the box says so instead of sitting empty.
const noEnvironment = "不使用环境"

// environmentPicker switches the environment the requests use.
func (a *App) environmentPicker(c *ui.Context) {
	names := []string{noEnvironment}
	ids := map[string]string{noEnvironment: ""}
	current := noEnvironment
	for _, env := range a.project.Environments {
		if _, taken := ids[env.Name]; taken {
			continue
		}
		names = append(names, env.Name)
		ids[env.Name] = env.ID
		if env.ID == a.project.ActiveEnvID {
			current = env.Name
		}
	}
	chosen := current
	ui.Combobox(c.Key("environment"), &chosen, names).Width(160).Label("选择环境")
	if chosen != current {
		id := ids[chosen]
		a.project.ActiveEnvID = id
		// The environments page edits what the picker just chose.
		a.envDetail = id
		a.requestSave()
	}
}

// saveColor is the save indicator's color.
func saveColor(t *ui.Theme, a *App) ui.Color {
	if a.saveErr != "" {
		return t.Danger
	}
	return t.TextMuted
}

// railWidth is fixed: it is the window's activity rail, and the panes beside
// it take the room the window has.
const railWidth = 56

// rail draws the activity rail: one glyph per page.
func (a *App) rail(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(railWidth).Shrink(0).Label("工作台导航栏").Padding(t.Space(2), t.Space(1)).Gap(t.Space(0.5)).
		AlignItems(ui.Center).Background(t.Surface).BorderEndWidth(1).BorderColor(t.Border).Children(func() {
		a.railItem(c, PageProjects, iconBullet, "项目管理")
		a.railItem(c, PageAPIs, iconBoard, "接口")
		a.railItem(c, PageEnvironments, iconGlobe, "环境")
		a.railItem(c, PageScenarios, iconPlay, "场景")
		a.railItem(c, PageMock, iconServer, "Mock")
	})
}

// railItem is one glyph of the rail, chosen or not.
func (a *App) railItem(c *ui.Context, page string, glyph *ui.SVG, label string) {
	t := c.Theme()
	active := a.page == page
	b := ui.ButtonBase(c.Key("rail:"+page)).Size(38, 38).Radius(t.Radius).Center().
		Label(label).Tooltip(label)
	switch {
	case active:
		b.Background(t.Accent)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		color := t.TextMuted
		if active {
			color = t.AccentText
		}
		ui.Icon(c, glyph).Size(18, 18).TextColor(color)
	})
	if b.Clicked() {
		a.page = page
	}
}

// environmentCount is how many variables the active environment holds, for a
// page that wants to say so.
func (a *App) environmentCount() int {
	for _, env := range a.project.Environments {
		if env.ID == a.project.ActiveEnvID {
			return len(env.Variables)
		}
	}
	return 0
}

// activeEnvironmentName names the environment requests use.
func (a *App) activeEnvironmentName() string {
	for _, env := range a.project.Environments {
		if env.ID == a.project.ActiveEnvID {
			return env.Name
		}
	}
	return ""
}

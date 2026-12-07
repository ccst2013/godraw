package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// The environments page follows the original 环境管理: the list on the left, the
// chosen environment's variables on the right. Choosing a row switches to it;
// the switch turns it off without hiding its variables.
func (a *App) environmentsPage(c *ui.Context) {
	p := apiColors(c.Theme())
	env := a.shownEnvironment()
	ui.Row(c).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Label("环境页面").Children(func() {
		a.environmentsSidebar(c, p, env)
		a.environmentDetail(c, p, env)
	})
	a.environmentDialogs(c)
}

// environmentsSidebar is the 240 DIP list: a header with 新建环境, then the rows.
func (a *App) environmentsSidebar(c *ui.Context, p apiPalette, shown *apifox.Environment) {
	ui.Column(c).Width(apiSidebarWidth).Shrink(0).MinHeight(0).Background(p.sidebar).
		TextColor(p.ink).BorderEndWidth(1).BorderColor(p.line).Label("环境目录栏").Children(func() {
		ui.Row(c).Height(apiHeaderHeight).Shrink(0).Padding(0, 12).Gap(2).
			AlignItems(ui.Center).Children(func() {
			ui.Text(c, "环境管理").SingleLine().FontSize(apiFontBody).FontWeight(600).Grow(1)
			a.apiIconButton(c, "env-new", "新建环境", iconPlus, a.openNewEnvironment)
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.line)
		ui.Scroll(c.Key("env-list")).Grow(1).MinHeight(0).Padding(6, 8).Label("环境列表").Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Gap(2).Children(func() {
				a.environmentRow(c, p, envRowSpec{
					Key: "none", Title: "不使用环境", Icon: iconGlobe,
					Selected: shown == nil, Active: a.project.ActiveEnvID == "",
					OnClick: func() {
						a.project.ActiveEnvID = ""
						a.envDetail = ""
						a.requestSave()
					},
				})
				for i := range a.project.Environments {
					env := &a.project.Environments[i]
					id, name := env.ID, env.Name
					a.environmentRow(c, p, envRowSpec{
						Key: id, Title: name, Count: enabledCount(env.Variables),
						Selected: shown != nil && shown.ID == id,
						Active:   a.project.ActiveEnvID == id,
						Dot:      envDotColor(i, p),
						OnClick: func() {
							// Choosing an environment is choosing it for requests.
							a.envDetail = id
							a.project.ActiveEnvID = id
							a.requestSave()
						},
					})
				}
			})
		})
	})
}

// envRowSpec is one list row: a globe for 不使用环境, a colored dot otherwise.
type envRowSpec struct {
	Key      string
	Title    string
	Count    int
	Selected bool
	Active   bool
	Icon     *ui.SVG
	Dot      ui.Color
	OnClick  func()
}

func (a *App) environmentRow(c *ui.Context, p apiPalette, spec envRowSpec) {
	row := ui.ButtonBase(c.Key("env-row:"+spec.Key)).Label(spec.Title).FillWidth().Height(34).
		Padding(0, 8).Gap(8).Radius(4).Justify(ui.Start).Background(ui.Transparent).
		Border(1, ui.Transparent).TextColor(p.ink).FontSize(apiFontBody)
	if spec.Selected {
		row.Background(p.selected)
	} else if row.Hovered() {
		row.Background(p.head)
	}
	row.Children(func() {
		if spec.Icon != nil {
			ui.Icon(c, spec.Icon).Size(15, 15).TextColor(p.muted).Shrink(0)
		} else {
			ui.Box(c).Size(7, 7).Radius(4).Background(spec.Dot).Shrink(0)
		}
		ui.Text(c, spec.Title).SingleLine().FontSize(apiFontBody).TextColor(p.ink).Grow(1).MinWidth(0)
		if spec.Count > 0 {
			ui.Textf(c, "%d", spec.Count).FontSize(apiFontSmall).TextColor(p.faint).Shrink(0)
		}
		if spec.Active {
			ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.primary).Shrink(0)
		}
	})
	row.OnClick(spec.OnClick)
}

// environmentDetail is the right side: the 44 DIP title bar and the variables.
func (a *App) environmentDetail(c *ui.Context, p apiPalette, env *apifox.Environment) {

	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Background(p.paper).TextColor(p.ink).
		FontSize(apiFontBody).Label("环境编辑区").Children(func() {
		a.environmentHeader(c, p, env)
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.line)
		if env == nil {
			a.environmentEmpty(c, p)
			return
		}
		ui.Scroll(c.Key("env-detail")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Padding(16, 20).Gap(12).Children(func() {
				a.environmentTitle(c, p, env)
				a.environmentHint(c, p)
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "环境变量").FontSize(apiFontTable).FontWeight(500).TextColor(p.muted)
					ui.Textf(c, "%d 项已启用", enabledCount(env.Variables)).FontSize(apiFontTable).TextColor(p.faint)
				})
				a.kvEditor(c, &env.Variables, kvOptions{
					Label: "env", Workbench: true, Fill: true, Changed: a.requestSave,
					ValueHint: "变量值", DescHint: "添加说明",
				})
				ui.Text(c, "仅勾选的变量参与替换；变量和凭据以明文保存在本地项目，请谨慎分享。").
					FontSize(apiFontSmall).TextColor(p.faint).Padding(2, 0, 0)
			})
		})
	})
}

// environmentHeader is the 44 DIP bar: icon, name, the active badge and actions.
func (a *App) environmentHeader(c *ui.Context, p apiPalette, env *apifox.Environment) {
	title := "不使用环境"
	if env != nil {
		title = env.Name
	}
	ui.Row(c).Height(apiHeaderHeight).Shrink(0).Padding(0, 20).Gap(8).
		AlignItems(ui.Center).Label("环境标题栏").Children(func() {
		ui.Icon(c, iconGlobe).Size(15, 15).TextColor(p.muted).Shrink(0)
		ui.Text(c, title).SingleLine().FontSize(apiFontBody).FontWeight(500).TextColor(p.ink)
		if env != nil {
			id, name := env.ID, env.Name
			a.apiIconButton(c, "env-rename", "重命名环境", iconPencil, func() {
				a.envOpen, a.envRenameID, a.envName, a.envErr = true, id, name, ""
			})
		}
		ui.Spacer(c).Grow(1)
		if env == nil {
			return
		}
		if a.project.ActiveEnvID == env.ID {
			ui.Row(c).Height(22).Padding(2, 8).Radius(4).Shrink(0).
				Background(ui.RGB(255, 247, 230)).Children(func() {
				ui.Text(c, env.Name).SingleLine().FontSize(apiFontSmall).TextColor(ui.RGB(178, 106, 0))
			})
		}
		apiButton(c, "env-save", "保存", p).Width(74).Gap(6).Children(func() {
			ui.Icon(c, iconSave).Size(14, 14).TextColor(p.muted)
			ui.Text(c, "保存").FontSize(apiFontBody).TextColor(p.ink)
		}).OnClick(func() {
			if err := a.flushNow(); err != nil {
				a.showToast("保存失败：" + err.Error())
				return
			}
			a.showToast("已保存到磁盘")
		})
		id := env.ID
		a.apiIconButton(c, "env-delete", "删除环境", iconTrash, func() {
			if len(a.project.Environments) <= 1 {
				a.showToast("至少保留一个环境")
				return
			}
			// Deleting drops every variable, so it asks first.
			a.confirmEnvID = id
		})
	})
}

// environmentTitle is the heading with the switch that makes the env active.
func (a *App) environmentTitle(c *ui.Context, p apiPalette, env *apifox.Environment) {
	active := a.project.ActiveEnvID == env.ID
	id := env.ID
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "环境变量").FontSize(15).FontWeight(600).TextColor(p.ink)
		ui.Spacer(c).Grow(1)
		apiSwitch(c, "env-active", "启用此环境", active, p).OnClick(func() {
			if active {
				a.project.ActiveEnvID = ""
			} else {
				a.project.ActiveEnvID = id
			}
			a.requestSave()
		})
		ui.Text(c, env.Name).SingleLine().FontSize(apiFontTable).TextColor(p.muted)
	})
}

func (a *App) environmentHint(c *ui.Context, p apiPalette) {
	ui.Row(c).Gap(0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "在 URL、参数、Body 或认证中使用 ").FontSize(apiFontTable).TextColor(p.muted)
		ui.Text(c, "{{变量名}}").FontSize(apiFontTable).TextColor(p.primary)
		ui.Text(c, " 引用；改动会自动保存。").FontSize(apiFontTable).TextColor(p.muted)
	})
}

// environmentEmpty explains what happens without an environment.
func (a *App) environmentEmpty(c *ui.Context, p apiPalette) {
	ui.Column(c).Grow(1).MinHeight(0).FillWidth().Center().Gap(10).Padding(40).
		Label("未启用环境").Children(func() {
		ui.Icon(c, iconGlobe).Size(28, 28).TextColor(p.faint)
		ui.Text(c, "不使用环境").FontSize(15).FontWeight(600).TextColor(p.ink)
		ui.Text(c, "请求里的 {{变量名}} 会原样发送，不会替换。").FontSize(apiFontBody).TextColor(p.muted)
		apiPrimary(c, "env-empty-new", "新建环境", p).Width(112).Children(func() {
			ui.Icon(c, iconPlus).Size(14, 14).TextColor(ui.RGB(255, 255, 255))
			ui.Text(c, "新建环境").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
		}).OnClick(a.openNewEnvironment)
	})
}

// enabledCount counts the variables that take part in substitution.
func enabledCount(rows []apifox.KV) int {
	n := 0
	for _, row := range rows {
		if row.Enabled {
			n++
		}
	}
	return n
}

// envDotColor cycles the list dots: green, amber, blue then purple.
func envDotColor(index int, p apiPalette) ui.Color {
	colors := []ui.Color{p.success, p.warn, p.put, p.patch}
	return colors[index%len(colors)]
}

// shownEnvironment is the row being edited: the chosen one, else the active one.
func (a *App) shownEnvironment() *apifox.Environment {
	if a.envDetail != "" {
		for i := range a.project.Environments {
			if a.project.Environments[i].ID == a.envDetail {
				return &a.project.Environments[i]
			}
		}
	}
	return a.activeEnvironment()
}

// activeEnvironment returns the environment requests use, nil when none is.
func (a *App) activeEnvironment() *apifox.Environment {
	for i := range a.project.Environments {
		if a.project.Environments[i].ID == a.project.ActiveEnvID {
			return &a.project.Environments[i]
		}
	}
	return nil
}

// openNewEnvironment asks for the name first; nothing is created yet.
func (a *App) openNewEnvironment() {
	a.envOpen, a.envRenameID, a.envName, a.envErr = true, "", "", ""
}

// saveEnvironment creates the named environment, or renames the one the dialog
// opened for. A blank or taken name keeps the dialog open with the reason.
func (a *App) saveEnvironment() {
	name := strings.TrimSpace(a.envName)
	if name == "" {
		a.envErr = "请输入环境名称"
		return
	}
	renaming := a.envRenameID
	for _, env := range a.project.Environments {
		if env.ID == renaming {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(env.Name), name) {
			a.envErr = "已存在同名环境"
			return
		}
	}
	if renaming != "" {
		if env, ok := a.environmentByID(renaming); ok {
			env.Name = name
		}
		a.envOpen, a.envRenameID, a.envName, a.envErr = false, "", "", ""
		a.requestSave()
		return
	}
	id, err := apifox.NewID()
	if err != nil {
		a.envErr = "无法生成环境标识"
		return
	}
	a.project.Environments = append(a.project.Environments, apifox.Environment{ID: id, Name: name})
	a.project.ActiveEnvID = id
	a.envDetail = id
	a.envOpen, a.envRenameID, a.envName, a.envErr = false, "", "", ""
	a.requestSave()
}

// removeEnvironment drops one environment; the last one has to stay.
func (a *App) removeEnvironment(id string) {
	if len(a.project.Environments) <= 1 {
		a.showToast("至少保留一个环境")
		return
	}
	envs := make([]apifox.Environment, 0, len(a.project.Environments)-1)
	for _, env := range a.project.Environments {
		if env.ID != id {
			envs = append(envs, env)
		}
	}
	a.project.Environments = envs
	if a.project.ActiveEnvID == id {
		a.project.ActiveEnvID = envs[0].ID
	}
	if a.envDetail == id {
		a.envDetail = envs[0].ID
	}
	a.requestSave()
}

// environmentByID finds an environment of the project.
func (a *App) environmentByID(id string) (*apifox.Environment, bool) {
	for i := range a.project.Environments {
		if a.project.Environments[i].ID == id {
			return &a.project.Environments[i], true
		}
	}
	return nil, false
}

// environmentDialogs owns the two environment dialogs: the name asked for a new
// one, and the confirmation before an existing one goes.
func (a *App) environmentDialogs(c *ui.Context) {
	a.newEnvironmentDialog(c)
	a.deleteEnvironmentDialog(c)
}

// newEnvironmentDialog asks for a name: for a new environment, or for the one
// being renamed. Nothing changes until 创建 or 确定.
func (a *App) newEnvironmentDialog(c *ui.Context) {
	if !a.envOpen {
		return
	}
	p := apiColors(c.Theme())
	renaming := a.envRenameID != ""
	title, okText := "新建环境", "创建"
	helper := "环境名会出现在顶栏的环境选择器里；变量在创建后填写。"
	if renaming {
		title, okText = "重命名环境", "确定"
		helper = "改名只影响显示与顶栏选择器，变量和当前环境都不变。"
	}
	ui.Modal(c, &a.envOpen, func() {
		ui.Column(c).Width(460).Gap(14).Padding(2, 2).Children(func() {
			ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(p.ink)
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "环境名称").FontSize(apiFontBody).TextColor(p.ink)
				apiInput(ui.TextInputBase(c.Key("env-name"), &a.envName), p).FillWidth().
					Placeholder("例如：测试环境").Label("环境名称").
					OnChange(func() { a.envErr = "" }).
					OnSubmit(a.saveEnvironment).AutoFocus()
			})
			ui.Text(c, helper).FontSize(apiFontSmall).TextColor(p.faint).LineHeight(1.6)
			if a.envErr != "" {
				ui.Row(c).FillWidth().Padding(8, 10).Radius(6).Background(ui.RGB(254, 242, 242)).
					Border(1, ui.RGB(254, 205, 210)).Children(func() {
					ui.Text(c, a.envErr).FontSize(apiFontTable).TextColor(ui.RGB(180, 35, 24))
				})
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Padding(4, 0).Children(func() {
				apiButton(c, "env-create-cancel", "取消", p).Width(76).Children(func() {
					ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
				}).OnClick(func() { a.envOpen, a.envRenameID, a.envErr = false, "", "" })
				apiPrimary(c, "env-create-ok", okText, p).Width(92).Children(func() {
					ui.Text(c, okText).FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
				}).OnClick(a.saveEnvironment)
			})
		})
	})
	if !a.envOpen {
		a.envErr, a.envRenameID = "", ""
	}
}

// deleteEnvironmentDialog asks before dropping an environment and its variables.
func (a *App) deleteEnvironmentDialog(c *ui.Context) {
	if a.confirmEnvID == "" {
		return
	}
	env, ok := a.environmentByID(a.confirmEnvID)
	if !ok {
		a.confirmEnvID = ""
		return
	}
	p := apiColors(c.Theme())
	name, count := env.Name, len(env.Variables)
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(460).Gap(10).Children(func() {
			ui.Text(c, "删除环境").FontSize(16).FontWeight(600).TextColor(p.ink)
			ui.Textf(c, "删除「%s」及其 %d 个变量？接口里的 {{变量名}} 将不再替换，此操作无法撤销。", name, count).
				FontSize(apiFontBody).TextColor(p.muted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if apiButton(c, "env-delete-cancel", "取消", p).Children(func() {
					ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
				}).Clicked() {
					a.confirmEnvID = ""
				}
				if apiDanger(c, "env-delete-confirm", "确认删除", p).Clicked() {
					id := a.confirmEnvID
					a.confirmEnvID = ""
					a.removeEnvironment(id)
				}
			})
		})
	})
	if !open {
		a.confirmEnvID = ""
	}
}

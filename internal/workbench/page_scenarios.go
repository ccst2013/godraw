package workbench

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// The scenarios page follows 方向一 · 原产品还原, the user-approved direction in
// docs/design/scenarios/direction-approved.md (design-demos/dir-1.html): a 240
// searchable list, a detail head, an ordered step table, four edit tabs and a
// fixed 168 DIP report panel, all drawn with the shared api tokens.

// scenarioExtractSources and scenarioAsserts are the choices a step offers.
var (
	scenarioExtractSources = []string{"status", "body", "header", "json"}
	scenarioAssertTypes    = []string{"status", "body_contains", "json", "header", "time"}
	scenarioOps            = []string{"equals", "contains", "not_contains", "gt", "lt", "exists"}
)

// scenarioTabLabels are the four edit tabs of the chosen step.
var scenarioTabLabels = []string{"请求", "Headers", "提取", "断言"}

// scenarioFail is dir-1's --del red, kept apart from the apiDanger button red.
var scenarioFail = ui.RGB(223, 101, 104)

// cellKey names one row's control in a step's tables.
type cellKey struct {
	Kind string
	Row  int
}

// scenariosPage runs ordered steps with extractors and assertions.
func (a *App) scenariosPage(c *ui.Context) {
	p := apiColors(c.Theme())
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Label("场景页面").Background(p.paper).
		TextColor(p.ink).FontSize(apiFontBody).Padding(18, 22).Gap(12).Children(func() {
		a.scenarioHead(c, p)
		if len(a.project.Scenarios) == 0 {
			a.scenarioEmpty(c, p)
			return
		}
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Gap(16).Children(func() {
			a.scenarioList(c, p)
			a.scenarioDetail(c, p)
		})
	})
	a.scenarioDialogs(c)
}

// scenarioHead is the page head: eyebrow, title, subtitle and 新建场景.
func (a *App) scenarioHead(c *ui.Context, p apiPalette) {
	ui.Row(c).Shrink(0).Gap(12).AlignItems(ui.Center).Label("场景页头").Children(func() {
		ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, "AUTOMATED TESTING").FontSize(apiFontMicro).TextColor(p.faint)
			ui.Text(c, "测试场景").FontSize(19).FontWeight(600).TextColor(p.ink)
			ui.Text(c, "把多个接口按顺序跑一遍，提取变量并断言。").FontSize(apiFontTable).TextColor(p.muted)
		})
		apiButton(c, "scenario-new", "新建场景", p).Shrink(0).Gap(6).Children(func() {
			ui.Icon(c, iconPlus).Size(13, 13).TextColor(p.muted)
			ui.Text(c, "新建场景").FontSize(apiFontBody).TextColor(p.ink)
		}).OnClick(a.addScenario)
	})
}

// scenarioEmpty invites the first scenario.
func (a *App) scenarioEmpty(c *ui.Context, p apiPalette) {
	ui.Column(c).Grow(1).MinHeight(0).FillWidth().Center().Gap(10).Label("场景空态").Children(func() {
		ui.Icon(c, iconBullet).Size(28, 28).TextColor(p.faint)
		ui.Text(c, "还没有场景").FontSize(15).FontWeight(600).TextColor(p.ink)
		ui.Text(c, "新建一个场景，把多个接口按顺序跑一遍。").FontSize(apiFontBody).TextColor(p.muted)
		apiPrimary(c, "scenario-empty-new", "新建场景", p).Gap(6).Children(func() {
			ui.Icon(c, iconPlus).Size(13, 13).TextColor(ui.RGB(255, 255, 255))
			ui.Text(c, "新建场景").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
		}).OnClick(a.addScenario)
	})
}

// scenarioList is the 240 DIP sidebar: a 44 header, a 30 search field and
// two-line rows. The search keeps the choice; it only filters what is shown.
func (a *App) scenarioList(c *ui.Context, p apiPalette) {
	ui.Column(c).Width(apiSidebarWidth).Shrink(0).MinHeight(0).Background(p.sidebar).
		Border(1, p.line).Radius(8).Label("场景列表栏").Children(func() {
		ui.Row(c).Height(apiHeaderHeight).Shrink(0).Padding(0, 12).Gap(4).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			ui.Text(c, "场景").FontSize(apiFontTable).TextColor(p.muted)
			ui.Textf(c, "%d", len(a.project.Scenarios)).FontSize(apiFontTable).TextColor(p.faint)
		})
		ui.Row(c).Shrink(0).Padding(8, 10).Children(func() {
			apiInput(ui.TextInputBase(c.Key("scenario-search"), &a.scenarioSearch), p).Height(30).
				FillWidth().FontSize(apiFontTable).Placeholder("搜索场景").Label("搜索场景")
		})
		ui.Scroll(c.Key("scenario-list")).Grow(1).MinHeight(0).Padding(4).Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Gap(2).Children(func() {
				query := strings.ToLower(strings.TrimSpace(a.scenarioSearch))
				shown := 0
				for i := range a.project.Scenarios {
					scenario := &a.project.Scenarios[i]
					if query != "" && !strings.Contains(strings.ToLower(scenario.Name), query) {
						continue
					}
					shown++
					index := i
					row := ui.ButtonBase(c.Key("scenario-row:"+scenario.ID)).Label(scenario.Name).FillWidth().
						Padding(7, 10).Radius(6).Justify(ui.Start).Background(ui.Transparent).BorderWidth(0).TextColor(p.ink)
					if index == a.scenarioIndex {
						row.Background(p.selected)
					} else if row.Hovered() {
						row.Background(p.badge)
					}
					row.Children(func() {
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							ui.Text(c, scenario.Name).SingleLine().FontSize(apiFontBody).FontWeight(500).TextColor(p.ink)
							ui.Text(c, a.scenarioMeta(index, scenario)).SingleLine().FontSize(apiFontSmall).TextColor(p.faint)
						})
					})
					row.OnClick(func() {
						a.scenarioIndex = index
						a.stepIndex = 0
						a.scenarioTab = 0
					})
				}
				if shown == 0 {
					ui.Text(c, "没有匹配的场景").FontSize(apiFontTable).TextColor(p.faint).Padding(7, 10)
				}
			})
		})
	})
}

// scenarioMeta is the list row's second line. Only the scenario the current
// report belongs to shows a verdict; every other row reads 未运行, because no
// per-scenario history is stored and nothing may be invented.
func (a *App) scenarioMeta(index int, scenario *apifox.TestScenario) string {
	state := "未运行"
	report := a.scenarioResult
	if index == a.scenarioIndex && report != nil && !report.Cancelled && report.ScenarioName == scenario.Name {
		state = "失败"
		if report.Passed {
			state = "通过"
		}
	}
	return fmt.Sprintf("%d 步骤 · %s", len(scenario.Steps), state)
}

// activeScenario returns the scenario on screen, nil when none is chosen.
func (a *App) activeScenario() *apifox.TestScenario {
	if a.scenarioIndex < 0 || a.scenarioIndex >= len(a.project.Scenarios) {
		return nil
	}
	return &a.project.Scenarios[a.scenarioIndex]
}

// activeStep returns the step on screen, nil when none is chosen.
func (a *App) activeStep() *apifox.TestStep {
	scenario := a.activeScenario()
	if scenario == nil || a.stepIndex < 0 || a.stepIndex >= len(scenario.Steps) {
		return nil
	}
	return &scenario.Steps[a.stepIndex]
}

// scenarioDetail is the right side: head, step table, edit tabs and report.
func (a *App) scenarioDetail(c *ui.Context, p apiPalette) {
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Gap(10).Label("场景编辑区").Children(func() {
		scenario := a.activeScenario()
		if scenario == nil {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, "选择一个场景。").FontSize(apiFontBody).TextColor(p.faint)
			})
			return
		}
		a.scenarioDetailHead(c, p, scenario)
		if a.scenarioErr != "" {
			ui.Text(c, a.scenarioErr).FontSize(apiFontTable).TextColor(p.danger)
		}
		a.stepTable(c, p, scenario)
		a.stepEditor(c, p)
		a.scenarioReport(c, p)
	})
}

// scenarioDetailHead carries the name, 失败即停, the step/run actions and delete.
func (a *App) scenarioDetailHead(c *ui.Context, p apiPalette, scenario *apifox.TestScenario) {
	ui.Row(c).Shrink(0).Gap(10).AlignItems(ui.Center).Label("场景明细头").Children(func() {
		name := scenario.Name
		apiInput(ui.TextInputBase(c.Key("scenario-name"), &name), p).Width(240).Label("场景名称")
		if name != scenario.Name && name != "" {
			scenario.Name = name
			a.requestSave()
		}
		apiSwitch(c, "scenario-stop", "失败即停", scenario.StopOnFailure, p).OnClick(func() {
			scenario.StopOnFailure = !scenario.StopOnFailure
			a.requestSave()
		})
		ui.Text(c, "失败即停").FontSize(apiFontTable).TextColor(p.muted)
		ui.Spacer(c).Grow(1)
		apiButton(c, "scenario-add-step", "+ 步骤", p).Shrink(0).Children(func() {
			ui.Text(c, "+ 步骤").FontSize(apiFontBody).TextColor(p.ink)
		}).OnClick(a.addStep)
		if a.scenarioRunning {
			apiButton(c, "scenario-cancel", "取消运行", p).Shrink(0).Gap(6).Children(func() {
				ui.Icon(c, iconStop).Size(13, 13).TextColor(p.muted)
				ui.Text(c, "取消运行").FontSize(apiFontBody).TextColor(p.ink)
			}).OnClick(a.cancelScenario)
			scenarioChip(c, "运行中…", p.badge, p.muted, false)
		} else {
			apiPrimary(c, "scenario-run", "运行场景", p).Shrink(0).Gap(6).Children(func() {
				ui.Icon(c, iconPlay).Size(13, 13).TextColor(ui.RGB(255, 255, 255))
				ui.Text(c, "运行场景").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
			}).OnClick(a.runScenario)
		}
		a.apiIconButton(c, "scenario-delete", "删除场景", iconTrash, func() { a.confirmScenario = true })
	})
}

// scenarioChip is the report's rounded pill; mono marks the timing chip.
func scenarioChip(c *ui.Context, text string, bg, fg ui.Color, mono bool) {
	ui.Row(c).Padding(2, 8).Radius(10).Background(bg).Shrink(0).Children(func() {
		chip := ui.Text(c, text).FontSize(apiFontSmall).TextColor(fg)
		if mono {
			chip.Font(apiMono())
		}
	})
}

// stepTable lists the scenario's steps in order, as dir-1's table: a 30 DIP
// head and 32 DIP rows with method color, state dot and row actions.
func (a *App) stepTable(c *ui.Context, p apiPalette, scenario *apifox.TestScenario) {
	ui.Scroll(c.Key("scenario-steps")).Shrink(1).MinHeight(62).MaxHeight(240).Label("场景步骤表").Children(func() {
		ui.Column(c).FillWidth().Shrink(0).Border(1, p.line).Radius(8).Children(func() {
			ui.Row(c).FillWidth().Height(apiTableHead).Shrink(0).Gap(6).Padding(0, 8).AlignItems(ui.Center).
				Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Label("场景步骤表头").Children(func() {
				scenarioHeadCell(c, p, "#", 36)
				scenarioHeadCell(c, p, "方法", 70)
				scenarioHeadCell(c, p, "名称", 180)
				scenarioHeadCell(c, p, "URL", 0)
				scenarioHeadCell(c, p, "状态", 70)
				scenarioHeadCell(c, p, "操作", 84)
			})
			if len(scenario.Steps) == 0 {
				ui.Row(c).FillWidth().MinHeight(32).Shrink(0).Padding(0, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "还没有步骤，点「+ 步骤」添加。").FontSize(apiFontTable).TextColor(p.faint)
				})
				return
			}
			for i := range scenario.Steps {
				a.stepRow(c, p, scenario, i)
			}
		})
	})
}

// scenarioHeadCell is one table-head label; width 0 takes the remaining room.
func scenarioHeadCell(c *ui.Context, p apiPalette, title string, width float32) {
	col := ui.Column(c).MinWidth(0).Justify(ui.Center)
	if width > 0 {
		col.Width(width).Shrink(0)
	} else {
		col.Grow(1)
	}
	col.Children(func() {
		ui.Text(c, title).SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
	})
}

// stepRow is one ordered step. The name picks the row; ↑ ↓ ✕ act on it.
func (a *App) stepRow(c *ui.Context, p apiPalette, scenario *apifox.TestScenario, index int) {
	step := &scenario.Steps[index]
	row := ui.Row(c.Key(fmt.Sprintf("scenario-step:%d", index))).FillWidth().Shrink(0).MinHeight(32).
		Gap(6).Padding(0, 8).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine).
		Label(fmt.Sprintf("场景步骤行:%d", index+1))
	if index == a.stepIndex {
		row.Background(p.selected)
	}
	row.Children(func() {
		ui.Column(c).Width(36).Shrink(0).Children(func() {
			ui.Textf(c, "%d", index+1).FontSize(apiFontTable).TextColor(p.faint)
		})
		ui.Column(c).Width(70).Shrink(0).Children(func() {
			method := step.Request.Method
			if method == "" {
				method = "GET"
			}
			ui.Text(c, method).SingleLine().FontSize(apiFontSmall).FontWeight(600).TextColor(apiMethodColor(method, p))
		})
		ui.Column(c).Width(180).Shrink(0).Children(func() {
			name := step.Name
			if name == "" {
				name = "未命名步骤"
			}
			pick := ui.ButtonBase(c.Key(fmt.Sprintf("scenario-step-pick:%d", index))).
				Label(fmt.Sprintf("选择步骤 %d %s", index+1, name)).FillWidth().Height(32).Padding(0).
				Justify(ui.Start).Background(ui.Transparent).BorderWidth(0).TextColor(p.ink)
			pick.Children(func() {
				ui.Text(c, name).SingleLine().FontSize(apiFontTable).TextColor(p.ink)
			})
			pick.OnClick(func() { a.stepIndex = index })
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, step.Request.URL).SingleLine().Font(apiMono()).FontSize(apiFontTable).TextColor(p.muted)
		})
		ui.Column(c).Width(70).Shrink(0).Children(func() {
			dot, label := scenarioStateLook(a.stepState(index), p)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(8, 8).Radius(4).Background(dot).Shrink(0)
				ui.Text(c, label).SingleLine().FontSize(apiFontSmall).TextColor(p.muted)
			})
		})
		ui.Column(c).Width(84).Shrink(0).Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				a.stepIconButton(c, p, fmt.Sprintf("step-up-%d", index), fmt.Sprintf("上移步骤 %d", index+1),
					iconArrowUp, index == 0, func() {
						a.stepIndex = index
						a.moveStep(-1)
					})
				a.stepIconButton(c, p, fmt.Sprintf("step-down-%d", index), fmt.Sprintf("下移步骤 %d", index+1),
					iconArrowDown, index == len(scenario.Steps)-1, func() {
						a.stepIndex = index
						a.moveStep(1)
					})
				a.stepIconButton(c, p, fmt.Sprintf("step-del-%d", index), fmt.Sprintf("删除步骤 %d", index+1),
					iconTrash, false, func() { a.confirmStep = index })
			})
		})
	})
}

// stepIconButton is a 24 DIP row action in the table's glyph style.
func (a *App) stepIconButton(c *ui.Context, p apiPalette, key, label string, icon *ui.SVG, disabled bool, action func()) {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(24, 24).Radius(4).Padding(0).
		Background(ui.Transparent).BorderWidth(0)
	if disabled {
		b.Disabled(true)
	} else if b.Hovered() {
		b.Background(p.badge)
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14).TextColor(p.faint) })
	b.OnClick(action)
}

// stepState maps the last report onto a row by index. Without a report — or
// while a run is in flight — every row reads idle; nothing is invented.
func (a *App) stepState(index int) string {
	scenario := a.activeScenario()
	report := a.scenarioResult
	if report == nil || scenario == nil || report.ScenarioName != scenario.Name || index >= len(report.Steps) {
		return "idle"
	}
	switch state := report.Steps[index].State; state {
	case "passed", "failed", "skipped":
		return state
	}
	return "idle"
}

// scenarioStateLook is dir-1's dot color and label for one step state.
func scenarioStateLook(state string, p apiPalette) (ui.Color, string) {
	switch state {
	case "passed":
		return p.success, "通过"
	case "failed":
		return scenarioFail, "失败"
	case "skipped":
		return p.warn, "跳过"
	}
	return ui.RGB(208, 213, 221), "待运行"
}

// stepEditor is the 38 DIP tab strip and its pane: 请求 / Headers / 提取 / 断言.
func (a *App) stepEditor(c *ui.Context, p apiPalette) {
	sectionTabs(c, "场景编辑标签", &a.scenarioTab, scenarioTabLabels, nil, nil)
	ui.Column(c).Grow(1).MinHeight(120).BorderWidth(0, 1, 1, 1).BorderColor(p.line).Radius(8).
		Label("场景编辑pane").Children(func() {
		ui.Scroll(c.Key("scenario-pane")).Fill().Padding(12).Label("场景步骤参数区").Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Gap(10).Children(func() {
				step := a.activeStep()
				if step == nil {
					ui.Text(c, "选择一个步骤，或添加一个。").FontSize(apiFontBody).TextColor(p.faint)
					return
				}
				switch a.scenarioTab {
				case 1:
					a.kvEditor(c, &step.Request.Headers, kvOptions{
						Label: "step-header", Workbench: true, Fill: true, Changed: a.requestSave,
					})
				case 2:
					a.extractorTable(c, p, step)
				case 3:
					a.assertionTable(c, p, step)
				default:
					a.stepRequestPane(c, p, step)
				}
			})
		})
	})
}

// stepRequestPane edits the step's request. Field edits land in the model at
// once, as the page always did; structural changes ask for a save.
func (a *App) stepRequestPane(c *ui.Context, p apiPalette, step *apifox.TestStep) {
	req := &step.Request
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		name := step.Name
		apiInput(ui.TextInputBase(c.Key("step-name"), &name), p).Width(240).Label("步骤名称")
		if name != step.Name {
			step.Name = name
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		method := req.Method
		if method == "" {
			method = "GET"
		}
		apiSelect(c, "step-method", &method, methods, "步骤 HTTP 方法", p).Width(104)
		if method != req.Method {
			req.Method = method
		}
		url := req.URL
		apiInput(ui.TextInputBase(c.Key("step-url"), &url), p).Grow(1).MinWidth(0).
			Font(apiMono()).FontSize(apiFontTable).Placeholder("{{baseUrl}}/users").Label("步骤 URL")
		if url != req.URL {
			req.URL = url
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Body").FontSize(apiFontSmall).TextColor(p.muted)
		kind := req.BodyType
		if kind == "" {
			kind = "none"
		}
		apiSelect(c, "step-body-kind", &kind, bodyKinds, "步骤 Body 类型", p).Width(170)
		if kind != req.BodyType {
			req.BodyType = kind
		}
	})
	if req.BodyType != "none" && req.BodyType != "" {
		body := req.Body
		ui.TextAreaBase(c.Key("step-body"), &body).FillWidth().MinHeight(120).
			Font(apiMono()).FontSize(apiFontTable).LineHeight(1.8).Radius(6).
			Border(1, ui.RGB(208, 213, 221)).Padding(8, 10).Label("步骤请求正文").Placeholder(`{"ok":true}`)
		if body != req.Body {
			req.Body = body
		}
	}
}

// extractorTable is the 提取 pane: 变量 / 来源 / 表达式, drawn as dir-1's table.
func (a *App) extractorTable(c *ui.Context, p apiPalette, step *apifox.TestStep) {
	ui.Column(c).FillWidth().Border(1, p.line).Radius(6).Label("提取器表").Children(func() {
		ui.Row(c).FillWidth().Height(apiTableHead).Shrink(0).Gap(6).Padding(0, 8).AlignItems(ui.Center).
			Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			scenarioHeadCell(c, p, "变量", 130)
			scenarioHeadCell(c, p, "来源", 100)
			scenarioHeadCell(c, p, "表达式", 0)
			scenarioHeadCell(c, p, "", 40)
		})
		for i := range step.Extractors {
			extractor := &step.Extractors[i]
			index := i
			ui.Row(c).FillWidth().MinHeight(32).Shrink(0).Gap(6).Padding(0, 8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine).Children(func() {
				ui.Column(c).Width(130).Shrink(0).Children(func() {
					apiCellInput(ui.TextInputBase(c.Key(cellKey{"extractor-var", index}), &extractor.Var), p).
						Height(32).FillWidth().Font(apiMono()).Label(fmt.Sprintf("提取器%d变量", index+1))
				})
				ui.Column(c).Width(100).Shrink(0).Children(func() {
					source := extractor.Source
					if source == "" {
						source = "status"
					}
					apiSelect(c, fmt.Sprintf("extractor-source-%d", index), &source, scenarioExtractSources,
						fmt.Sprintf("提取器%d来源", index+1), p).FillWidth()
					if source != extractor.Source {
						extractor.Source = source
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					apiCellInput(ui.TextInputBase(c.Key(cellKey{"extractor-expr", index}), &extractor.Expr), p).
						Height(32).FillWidth().Font(apiMono()).Label(fmt.Sprintf("提取器%d表达式", index+1))
				})
				ui.Column(c).Width(40).Shrink(0).Center().Children(func() {
					a.stepIconButton(c, p, fmt.Sprintf("extractor-del-%d", index), fmt.Sprintf("删除提取器 %d", index+1),
						iconTrash, false, func() {
							if index < len(step.Extractors) {
								step.Extractors = append(step.Extractors[:index], step.Extractors[index+1:]...)
								a.requestSave()
							}
						})
				})
			})
		}
		if len(step.Extractors) == 0 {
			ui.Row(c).FillWidth().MinHeight(32).Shrink(0).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "无提取器").FontSize(apiFontTable).TextColor(p.faint)
			})
		}
		ui.Row(c).FillWidth().Padding(4, 8).Children(func() {
			apiTextButton(c, "extractor-add", "+ 提取器", p).Children(func() {
				ui.Text(c, "+ 提取器").FontSize(apiFontTable).TextColor(p.primary)
			}).OnClick(func() {
				step.Extractors = append(step.Extractors, apifox.Extractor{Source: "status"})
				a.requestSave()
			})
		})
	})
}

// assertionTable is the 断言 pane: 类型 / 表达式 / 操作 / 期望值.
func (a *App) assertionTable(c *ui.Context, p apiPalette, step *apifox.TestStep) {
	ui.Column(c).FillWidth().Border(1, p.line).Radius(6).Label("断言表").Children(func() {
		ui.Row(c).FillWidth().Height(apiTableHead).Shrink(0).Gap(6).Padding(0, 8).AlignItems(ui.Center).
			Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			scenarioHeadCell(c, p, "类型", 120)
			scenarioHeadCell(c, p, "表达式", 0)
			scenarioHeadCell(c, p, "操作", 110)
			scenarioHeadCell(c, p, "期望值", 0)
			scenarioHeadCell(c, p, "", 40)
		})
		for i := range step.Assertions {
			assertion := &step.Assertions[i]
			index := i
			ui.Row(c).FillWidth().MinHeight(32).Shrink(0).Gap(6).Padding(0, 8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine).Children(func() {
				ui.Column(c).Width(120).Shrink(0).Children(func() {
					kind := assertion.Type
					if kind == "" {
						kind = "status"
					}
					apiSelect(c, fmt.Sprintf("assert-type-%d", index), &kind, scenarioAssertTypes,
						fmt.Sprintf("断言%d类型", index+1), p).FillWidth()
					if kind != assertion.Type {
						assertion.Type = kind
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					apiCellInput(ui.TextInputBase(c.Key(cellKey{"assert-expr", index}), &assertion.Expr), p).
						Height(32).FillWidth().Font(apiMono()).Label(fmt.Sprintf("断言%d表达式", index+1))
				})
				ui.Column(c).Width(110).Shrink(0).Children(func() {
					op := assertion.Op
					if op == "" {
						op = "equals"
					}
					apiSelect(c, fmt.Sprintf("assert-op-%d", index), &op, scenarioOps,
						fmt.Sprintf("断言%d操作", index+1), p).FillWidth()
					if op != assertion.Op {
						assertion.Op = op
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					apiCellInput(ui.TextInputBase(c.Key(cellKey{"assert-expected", index}), &assertion.Expected), p).
						Height(32).FillWidth().Font(apiMono()).Label(fmt.Sprintf("断言%d期望值", index+1))
				})
				ui.Column(c).Width(40).Shrink(0).Center().Children(func() {
					a.stepIconButton(c, p, fmt.Sprintf("assert-del-%d", index), fmt.Sprintf("删除断言 %d", index+1),
						iconTrash, false, func() {
							if index < len(step.Assertions) {
								step.Assertions = append(step.Assertions[:index], step.Assertions[index+1:]...)
								a.requestSave()
							}
						})
				})
			})
		}
		if len(step.Assertions) == 0 {
			ui.Row(c).FillWidth().MinHeight(32).Shrink(0).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "无断言").FontSize(apiFontTable).TextColor(p.faint)
			})
		}
		ui.Row(c).FillWidth().Padding(4, 8).Children(func() {
			apiTextButton(c, "assert-add", "+ 断言", p).Children(func() {
				ui.Text(c, "+ 断言").FontSize(apiFontTable).TextColor(p.primary)
			}).OnClick(func() {
				step.Assertions = append(step.Assertions, apifox.Assertion{Type: "status", Op: "equals"})
				a.requestSave()
			})
		})
	})
}

// addScenario appends an empty scenario and chooses it.
func (a *App) addScenario() {
	id, err := apifox.NewID()
	if err != nil {
		a.scenarioErr = "无法生成场景标识"
		return
	}
	a.project.Scenarios = append(a.project.Scenarios, apifox.TestScenario{ID: id, Name: "新场景"})
	a.scenarioIndex = len(a.project.Scenarios) - 1
	a.stepIndex = 0
	a.requestSave()
}

// removeScenario deletes the chosen scenario.
func (a *App) removeScenario() {
	if a.scenarioIndex < 0 || a.scenarioIndex >= len(a.project.Scenarios) {
		return
	}
	a.project.Scenarios = append(a.project.Scenarios[:a.scenarioIndex], a.project.Scenarios[a.scenarioIndex+1:]...)
	if a.scenarioIndex >= len(a.project.Scenarios) {
		a.scenarioIndex = len(a.project.Scenarios) - 1
	}
	if a.scenarioIndex < 0 {
		a.scenarioIndex = 0
	}
	a.stepIndex = 0
	a.scenarioResult = nil
	a.requestSave()
}

// addStep appends a step to the chosen scenario.
func (a *App) addStep() {
	scenario := a.activeScenario()
	if scenario == nil {
		return
	}
	id, err := apifox.NewID()
	if err != nil {
		a.scenarioErr = "无法生成步骤标识"
		return
	}
	scenario.Steps = append(scenario.Steps, apifox.TestStep{
		Name: fmt.Sprintf("步骤 %d", len(scenario.Steps)+1),
		Request: apifox.Request{
			ID: id, Name: fmt.Sprintf("步骤 %d", len(scenario.Steps)+1),
			Method: "GET", URL: "https://", ParameterVersion: 2,
		},
	})
	a.stepIndex = len(scenario.Steps) - 1
	a.requestSave()
}

// removeStep deletes the chosen step.
func (a *App) removeStep() {
	scenario := a.activeScenario()
	if scenario == nil || a.stepIndex < 0 || a.stepIndex >= len(scenario.Steps) {
		return
	}
	scenario.Steps = append(scenario.Steps[:a.stepIndex], scenario.Steps[a.stepIndex+1:]...)
	if a.stepIndex >= len(scenario.Steps) {
		a.stepIndex = len(scenario.Steps) - 1
	}
	if a.stepIndex < 0 {
		a.stepIndex = 0
	}
	a.requestSave()
}

// moveStep moves the chosen step by delta, keeping it chosen.
func (a *App) moveStep(delta int) {
	scenario := a.activeScenario()
	if scenario == nil {
		return
	}
	to := a.stepIndex + delta
	if a.stepIndex < 0 || a.stepIndex >= len(scenario.Steps) || to < 0 || to >= len(scenario.Steps) {
		return
	}
	scenario.Steps[a.stepIndex], scenario.Steps[to] = scenario.Steps[to], scenario.Steps[a.stepIndex]
	a.stepIndex = to
	a.requestSave()
}

// runScenario runs the chosen scenario on a worker.
func (a *App) runScenario() {
	scenario := a.activeScenario()
	if scenario == nil || a.scenarioRunning {
		return
	}
	if err := a.flushNow(); err != nil {
		a.scenarioErr = "保存失败：" + err.Error()
		return
	}
	running := *scenario
	ctx, cancel := context.WithCancel(context.Background())
	a.scenarioCancel = cancel
	a.scenarioRunning = true
	a.scenarioErr = ""
	a.scenarioResult = nil
	go func() {
		report := a.svc.RunScenarioContext(ctx, running)
		a.Update(func() {
			a.scenarioRunning = false
			a.scenarioCancel = nil
			a.scenarioResult = &report
			if report.Error != "" && !report.Cancelled {
				a.scenarioErr = report.Error
			}
		})
	}()
}

// cancelScenario stops the running scenario.
func (a *App) cancelScenario() {
	if a.scenarioCancel != nil {
		a.scenarioCancel()
	}
}

// scenarioReport is the fixed 168 DIP panel: a 34 head with verdict chips and
// a scrolling body of per-step rows, assertion sub-rows and errors.
func (a *App) scenarioReport(c *ui.Context, p apiPalette) {
	ui.Column(c).Height(168).Shrink(0).FillWidth().Border(1, p.line).Radius(8).Label("场景报告").Children(func() {
		ui.Row(c).Height(34).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).
			Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Label("场景报告头").Children(func() {
			ui.Text(c, "执行报告").FontSize(apiFontTable).FontWeight(600).TextColor(p.ink)
			if a.scenarioRunning {
				scenarioChip(c, "运行中…", p.badge, p.muted, false)
			} else if report := a.scenarioResult; report != nil {
				scenarioChip(c, fmt.Sprintf("%d 通过", report.PassCount), ui.RGB(232, 246, 240), p.success, false)
				scenarioChip(c, fmt.Sprintf("%d 失败", report.FailCount), ui.RGB(253, 236, 236), scenarioFail, false)
				scenarioChip(c, fmt.Sprintf("%d 跳过", report.SkippedCount), ui.RGB(255, 247, 230), p.warn, false)
				scenarioChip(c, fmt.Sprintf("%d ms", report.TotalMs), p.badge, p.muted, true)
				if report.Cancelled {
					ui.Badge(c, "已取消")
				}
			}
		})
		ui.Scroll(c.Key("scenario-report")).Grow(1).MinHeight(0).Padding(6, 12).Children(func() {
			report := a.scenarioResult
			if report == nil {
				ui.Column(c).FillWidth().MinHeight(120).Center().Children(func() {
					ui.Text(c, "运行场景后，这里显示每一步的结果。").FontSize(apiFontTable).TextColor(p.faint)
				})
				return
			}
			ui.Column(c).FillWidth().Shrink(0).Gap(2).Children(func() {
				for i, step := range report.Steps {
					ui.Row(c).FillWidth().MinHeight(28).Shrink(0).Gap(6).AlignItems(ui.Center).
						Label(fmt.Sprintf("报告步骤:%d", i+1)).Children(func() {
						ui.Column(c).Width(36).Shrink(0).Children(func() {
							ui.Textf(c, "%d", i+1).FontSize(apiFontSmall).TextColor(p.faint)
						})
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, step.Name).SingleLine().FontSize(apiFontSmall).TextColor(p.ink)
						})
						ui.Column(c).Width(70).Shrink(0).Children(func() {
							dot, label := scenarioStateLook(step.State, p)
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(8, 8).Radius(4).Background(dot).Shrink(0)
								ui.Text(c, label).SingleLine().FontSize(apiFontSmall).TextColor(p.muted)
							})
						})
						ui.Column(c).Width(70).Shrink(0).Children(func() {
							code := "—"
							if step.StatusCode > 0 {
								code = fmt.Sprintf("%d", step.StatusCode)
							}
							ui.Text(c, code).SingleLine().Font(apiMono()).FontSize(apiFontSmall).TextColor(p.muted)
						})
						ui.Column(c).Width(70).Shrink(0).Children(func() {
							took := "—"
							if step.DurationMs > 0 {
								took = fmt.Sprintf("%d ms", step.DurationMs)
							}
							ui.Text(c, took).SingleLine().Font(apiMono()).FontSize(apiFontSmall).TextColor(p.faint)
						})
					})
					for _, assertion := range step.Assertions {
						mark := "✗"
						if assertion.Passed {
							mark = "✓"
						}
						ui.Textf(c, "%s %s（实际 %s）", mark, assertion.Text, assertion.Actual).
							FontSize(apiFontSmall).TextColor(p.muted).Padding(0, 0, 0, 42)
					}
					if step.Error != "" {
						ui.Text(c, step.Error).FontSize(apiFontSmall).TextColor(scenarioFail).Padding(0, 0, 0, 42)
					}
				}
			})
		})
	})
}

// scenarioDialogs asks before a scenario or a step is dropped, as the
// environments page does for its rows.
func (a *App) scenarioDialogs(c *ui.Context) {
	a.deleteScenarioDialog(c)
	a.deleteStepDialog(c)
}

// deleteScenarioDialog confirms removeScenario; 取消 keeps everything.
func (a *App) deleteScenarioDialog(c *ui.Context) {
	if !a.confirmScenario {
		return
	}
	scenario := a.activeScenario()
	if scenario == nil {
		a.confirmScenario = false
		return
	}
	p := apiColors(c.Theme())
	name, count := scenario.Name, len(scenario.Steps)
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(460).Gap(10).Children(func() {
			ui.Text(c, "删除场景").FontSize(16).FontWeight(600).TextColor(p.ink)
			ui.Textf(c, "删除「%s」及其 %d 个步骤？此操作无法撤销。", name, count).
				FontSize(apiFontBody).TextColor(p.muted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				apiButton(c, "scenario-delete-cancel", "取消", p).Children(func() {
					ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
				}).OnClick(func() { a.confirmScenario = false })
				apiDanger(c, "scenario-delete-confirm", "确认删除", p).OnClick(func() {
					a.confirmScenario = false
					a.removeScenario()
				})
			})
		})
	})
	if !open {
		a.confirmScenario = false
	}
}

// deleteStepDialog confirms removeStep for the row whose ✕ was pressed.
func (a *App) deleteStepDialog(c *ui.Context) {
	if a.confirmStep < 0 {
		return
	}
	index := a.confirmStep
	scenario := a.activeScenario()
	if scenario == nil || index >= len(scenario.Steps) {
		a.confirmStep = -1
		return
	}
	p := apiColors(c.Theme())
	name := scenario.Steps[index].Name
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(460).Gap(10).Children(func() {
			ui.Text(c, "删除步骤").FontSize(16).FontWeight(600).TextColor(p.ink)
			ui.Textf(c, "删除「%s」？此操作无法撤销。", name).FontSize(apiFontBody).TextColor(p.muted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				apiButton(c, "scenario-step-delete-cancel", "取消", p).Children(func() {
					ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
				}).OnClick(func() { a.confirmStep = -1 })
				apiDanger(c, "scenario-step-delete-confirm", "确认删除", p).OnClick(func() {
					a.confirmStep = -1
					a.stepIndex = index
					a.removeStep()
				})
			})
		})
	})
	if !open {
		a.confirmStep = -1
	}
}

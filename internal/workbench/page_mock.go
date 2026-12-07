package workbench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// mockListWidth mirrors the original product's 230px route column.
const mockListWidth = 230

// mockPage configures and runs the local mock server, laid out as the original
// product's MockWorkspace: head, toolbar, address bar, route list, definition.
func (a *App) mockPage(c *ui.Context) {
	p := apiColors(c.Theme())
	if a.mock == nil {
		ui.Column(c).Grow(1).FillWidth().MinHeight(0).Center().Label("Mock页面").Children(func() {
			ui.Text(c, "Mock 服务不可用。").FontSize(apiFontBody).TextColor(p.faint)
		})
		return
	}
	// A copy asked for in a click handler lands on the next build, where the
	// Context is alive again.
	if a.mockCopyPending != "" {
		c.WriteClipboard(a.mockCopyPending)
		a.mockCopyPending = ""
		a.showToast("地址已复制")
	}
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Label("Mock页面").Background(p.paper).
		TextColor(p.ink).FontSize(apiFontBody).Children(func() {
		a.mockHead(c, p)
		a.mockToolbar(c, p)
		if msg := a.mockErr; msg != "" || a.mockStatus.LastError != "" {
			if msg == "" {
				msg = a.mockStatus.LastError
			}
			ui.Row(c).FillWidth().Shrink(0).Padding(8, 24).Background(ui.RGB(254, 242, 242)).
				BorderWidth(0, 0, 1, 0).BorderColor(ui.RGB(254, 205, 210)).Label("Mock错误").Children(func() {
				ui.Text(c, msg).FontSize(apiFontTable).TextColor(ui.RGB(180, 35, 24))
			})
		}
		a.mockAddress(c, p)
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Label("Mock工作区").Children(func() {
			a.mockRoutes(c, p)
			a.mockEditor(c, p)
		})
	})
	a.mockDialogs(c)
}

// mockHead is the page head: eyebrow, title, subtitle and the running badge.
func (a *App) mockHead(c *ui.Context, p apiPalette) {
	ui.Row(c).Shrink(0).Padding(20, 24, 16, 24).Gap(20).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.line).Label("Mock页头").Children(func() {
		ui.Column(c).Gap(5).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, "LOCAL DEVELOPMENT").FontSize(apiFontMicro).TextColor(p.faint)
			ui.Text(c, "Mock 工作台").FontSize(19).FontWeight(600).TextColor(p.ink)
			ui.Text(c, "不依赖外网，为接口返回可控的测试响应").FontSize(apiFontTable).TextColor(p.faint)
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			dot := p.success
			if !a.mockStatus.Running {
				dot = ui.RGB(208, 213, 221)
			}
			ui.Box(c).Size(6, 6).Radius(3).Background(dot)
			label := "服务已停止"
			if a.mockStatus.Running {
				label = "服务运行中"
			}
			ui.Text(c, label).FontSize(apiFontTable).TextColor(p.ink)
		})
	})
}

// mockToolbar carries the port, the run toggle, save and the save state.
func (a *App) mockToolbar(c *ui.Context, p apiPalette) {
	ui.Row(c).Shrink(0).Padding(14, 24).Gap(10).AlignItems(ui.Center).Label("Mock操作栏").Children(func() {
		ui.Text(c, "监听端口").FontSize(apiFontTable).TextColor(p.muted)
		apiInput(ui.TextInputBase(c.Key("mock-port"), &a.mockPort), p).Width(90).Label("Mock 监听端口")
		ui.Text(c, "0 = 自动").FontSize(apiFontTable).TextColor(p.faint)
		if a.mockStatus.Running {
			apiPrimary(c, "mock-toggle", "停止服务", p).Gap(6).Children(func() {
				ui.Icon(c, iconStop).Size(13, 13).TextColor(ui.RGB(255, 255, 255))
				ui.Text(c, "停止服务").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
			}).OnClick(a.stopMock)
		} else {
			apiPrimary(c, "mock-toggle", "启动服务", p).Gap(6).Children(func() {
				ui.Icon(c, iconPlay).Size(13, 13).TextColor(ui.RGB(255, 255, 255))
				ui.Text(c, "启动服务").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
			}).OnClick(a.startMock)
		}
		apiButton(c, "mock-save", "保存配置", p).Gap(6).Children(func() {
			ui.Icon(c, iconSave).Size(13, 13).TextColor(p.muted)
			ui.Text(c, "保存配置").FontSize(apiFontBody).TextColor(p.ink)
		}).OnClick(func() {
			a.saveMockConfig()
			if a.mockErr == "" {
				a.mockDirty = false
				a.showToast("Mock 配置已保存")
			}
		})
		apiButton(c, "mock-refresh", "刷新状态", p).Gap(6).Children(func() {
			ui.Icon(c, iconRefresh).Size(13, 13).TextColor(p.muted)
			ui.Text(c, "刷新状态").FontSize(apiFontBody).TextColor(p.ink)
		}).OnClick(func() { a.mockStatus = a.mock.Status() })
		ui.Spacer(c).Grow(1)
		state, color := "配置已同步", p.faint
		if a.mockDirty {
			state, color = "有未保存修改", ui.RGB(184, 130, 18)
		}
		ui.Text(c, state).FontSize(apiFontSmall).TextColor(color).Label("Mock保存状态")
	})
}

// mockAddress is the grey strip with the listening URL and the request count.
func (a *App) mockAddress(c *ui.Context, p apiPalette) {
	ui.Row(c).Shrink(0).Padding(8, 24).Gap(12).AlignItems(ui.Center).Background(p.head).
		BorderWidth(1, 0, 1, 0).BorderColor(p.line).Label("Mock地址条").Children(func() {
		url := "127.0.0.1 · 尚未监听"
		if a.mockStatus.Running {
			url = a.mockStatus.URL
		}
		ui.Text(c, url).SingleLine().Font(apiMono()).FontSize(apiFontTable).TextColor(p.primary)
		if a.mockStatus.Running {
			a.apiIconButton(c, "mock-copy", "复制 Mock 地址", iconCopy, func() {
				a.mockCopyPending = a.mockStatus.URL
			})
		}
		ui.Textf(c, "已处理 %d 个请求", a.mockStatus.Requests).FontSize(apiFontSmall).TextColor(p.muted)
		ui.Spacer(c).Grow(1)
		ui.Text(c, "保存会实时更新路由；更改端口需重启").FontSize(apiFontSmall).TextColor(p.faint)
	})
}

// mockRoutes is the 230 DIP list: method, name, status code, then the path.
func (a *App) mockRoutes(c *ui.Context, p apiPalette) {
	ui.Column(c).Width(mockListWidth).Shrink(0).MinHeight(0).Background(p.sidebar).
		BorderEndWidth(1).BorderColor(p.line).Label("Mock路由栏").Children(func() {
		ui.Row(c).Height(apiHeaderHeight).Shrink(0).Padding(0, 14).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "路由").FontSize(apiFontTable).FontWeight(500).TextColor(p.ink)
			ui.Textf(c, "%d", len(a.mockConfig.Routes)).FontSize(apiFontTable).TextColor(p.faint).Padding(0, 0, 0, 4)
			ui.Spacer(c).Grow(1)
			a.apiIconButton(c, "mock-add", "新建 Mock 路由", iconPlus, a.addMockRoute)
		})
		ui.Scroll(c.Key("mock-list")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Children(func() {
				for i := range a.mockConfig.Routes {
					route := &a.mockConfig.Routes[i]
					index := i
					name := route.Name
					if name == "" {
						name = "未命名路由"
					}
					row := ui.ButtonBase(c.Key("mock-route:"+route.ID)).Label(name).FillWidth().
						Padding(12, 14).Justify(ui.Start).Background(ui.Transparent).BorderWidth(0).TextColor(p.ink)
					if index == a.mockRoute {
						row.Background(p.selected)
					} else if row.Hovered() {
						row.Background(p.badge)
					}
					row.Children(func() {
						ui.Column(c).FillWidth().Gap(5).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								apiMethodBadge(c, route.Method, false)
								ui.Text(c, name).SingleLine().FontSize(apiFontTable).TextColor(p.ink).Grow(1).MinWidth(0)
								if route.Enabled {
									status := route.StatusCode
									if len(route.Expectations) > 0 {
										status = route.Expectations[0].StatusCode
									}
									ui.Textf(c, "%d", status).FontSize(apiFontMicro).TextColor(p.success).Shrink(0)
								} else {
									ui.Text(c, "停用").FontSize(apiFontMicro).TextColor(p.faint).Shrink(0)
								}
							})
							ui.Text(c, route.Path).SingleLine().Font(apiMono()).FontSize(apiFontSmall).
								TextColor(p.faint).Padding(0, 0, 0, 44)
						})
					})
					row.OnClick(func() { a.mockRoute = index })
				}
				if len(a.mockConfig.Routes) == 0 {
					ui.Text(c, "暂无路由").FontSize(apiFontTable).TextColor(p.faint).Padding(10, 16)
				}
			})
		})
	})
}

// mockField is one labelled control of the definition form.
func mockField(c *ui.Context, p apiPalette, label, hint string, grow float32, build func()) ui.Element {
	col := ui.Column(c).Gap(6).MinWidth(0)
	if grow > 0 {
		col.Grow(grow)
	} else {
		col.FillWidth()
	}
	col.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(apiFontTable).TextColor(p.muted)
			if hint != "" {
				ui.Text(c, hint).FontSize(apiFontSmall).TextColor(p.faint)
			}
		})
		build()
	})
	return col
}

// mockEditor is the response definition: the route form and its expectation
// table. The body tools format or minify the dialog draft in place.
func (a *App) mockEditor(c *ui.Context, p apiPalette) {
	ui.Scroll(c.Key("mock-editor")).Grow(1).MinWidth(0).MinHeight(0).Label("Mock编辑区").Children(func() {
		if a.mockRoute < 0 || a.mockRoute >= len(a.mockConfig.Routes) {
			ui.Column(c).FillWidth().MinHeight(260).Center().Gap(12).Children(func() {
				ui.Text(c, "创建第一个 Mock 路由").FontSize(apiFontBody).TextColor(p.faint)
				apiPrimary(c, "mock-empty-add", "新建路由", p).Gap(6).Children(func() {
					ui.Icon(c, iconPlus).Size(13, 13).TextColor(ui.RGB(255, 255, 255))
					ui.Text(c, "新建路由").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
				}).OnClick(a.addMockRoute)
			})
			return
		}
		route := &a.mockConfig.Routes[a.mockRoute]
		ui.Column(c).FillWidth().Shrink(0).Padding(20, 24).Children(func() {
			ui.Row(c).Gap(16).AlignItems(ui.Center).Padding(0, 0, 20, 0).Children(func() {
				ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "响应定义").FontSize(14).FontWeight(600).TextColor(p.ink)
					ui.Text(c, "配置固定响应，不执行脚本").FontSize(apiFontTable).TextColor(p.faint)
				})
				on := route.Enabled
				apiSwitch(c, "mock-enabled", "启用路由", on, p).OnClick(func() {
					route.Enabled = !route.Enabled
					a.markMockDirty()
				})
				ui.Text(c, "启用路由").FontSize(apiFontTable).TextColor(p.muted)
				del := ui.ButtonBase(c.Key("mock-delete")).Label("删除路由").Height(apiControl).
					Padding(4, 6).Radius(4).Background(ui.Transparent).Border(1, ui.Transparent).
					TextColor(p.danger).FontSize(apiFontTable)
				if del.Hovered() {
					del.Background(ui.RGB(254, 242, 242))
				}
				del.Children(func() { ui.Text(c, "删除").FontSize(apiFontTable).TextColor(p.danger) })
				del.OnClick(func() { a.confirmMockRoute = route.ID })
			})
			ui.Row(c).Gap(20).Children(func() {
				mockField(c, p, "路由名称", "", 1, func() {
					apiInput(ui.TextInputBase(c.Key("mock-name"), &route.Name), p).FillWidth().
						Label("Mock 路由名称").OnChange(a.markMockDirty)
				})
				mockField(c, p, "HTTP 方法", "", 1, func() {
					method := route.Method
					if method == "" {
						method = "GET"
					}
					apiSelect(c, "mock-method", &method, methods, "Mock HTTP 方法", p).FillWidth().
						OnChange(func() {
							route.Method = method
							a.markMockDirty()
						})
				})
			})
			ui.Row(c).Padding(16, 0, 0, 0).Children(func() {
				mockField(c, p, "路由路径", "支持 /users/{id}", 0, func() {
					apiInput(ui.TextInputBase(c.Key("mock-path"), &route.Path), p).FillWidth().
						Placeholder("/users/{id}").Label("Mock 路由路径").OnChange(a.markMockDirty)
				})
			})
			a.mockExpectSection(c, p, route)
		})
	})
}

// mockDialogs asks before dropping a route or replacing a non-empty body.
func (a *App) mockDialogs(c *ui.Context) {
	p := apiColors(c.Theme())
	a.mockExpectDialog(c, p)
	if a.confirmMockRoute != "" {
		id := a.confirmMockRoute
		name := id
		for _, r := range a.mockConfig.Routes {
			if r.ID == id {
				name = r.Name
				if name == "" {
					name = r.Path
				}
			}
		}
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(460).Gap(12).Children(func() {
				ui.Text(c, "删除 Mock 路由？").FontSize(16).FontWeight(600).TextColor(p.ink)
				ui.Textf(c, "「%s」将在保存配置后从服务移除。", name).FontSize(apiFontBody).TextColor(p.muted)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					apiButton(c, "mock-delete-cancel", "取消", p).Children(func() {
						ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
					}).OnClick(func() { a.confirmMockRoute = "" })
					apiDanger(c, "mock-delete-confirm", "删除", p).OnClick(func() {
						a.confirmMockRoute = ""
						a.removeMockRoute(id)
					})
				})
			})
		})
		if !open {
			a.confirmMockRoute = ""
		}
	}
	if a.confirmMockExpect > 0 {
		index := a.confirmMockExpect - 1
		name := fmt.Sprintf("期望 %d", index+1)
		if a.mockRoute >= 0 && a.mockRoute < len(a.mockConfig.Routes) {
			expectations := a.mockConfig.Routes[a.mockRoute].Expectations
			if index >= 0 && index < len(expectations) && expectations[index].Name != "" {
				name = expectations[index].Name
			}
		}
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(460).Gap(12).Children(func() {
				ui.Text(c, "删除 Mock 期望？").FontSize(16).FontWeight(600).TextColor(p.ink)
				ui.Textf(c, "「%s」将在保存配置后不再参与匹配。", name).FontSize(apiFontBody).TextColor(p.muted)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					apiButton(c, "mock-expect-delete-cancel", "取消", p).Children(func() {
						ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
					}).OnClick(func() { a.confirmMockExpect = 0 })
					apiDanger(c, "mock-expect-delete-confirm", "删除", p).OnClick(func() {
						a.confirmMockExpect = 0
						a.removeMockExpectation(index)
					})
				})
			})
		})
		if !open {
			a.confirmMockExpect = 0
		}
	}
}

// markMockDirty flags unsaved edits for the toolbar's save state.
func (a *App) markMockDirty() { a.mockDirty = true }

// addMockRoute appends a route and selects it.
func (a *App) addMockRoute() {
	id, err := apifox.NewID()
	if err != nil {
		a.mockErr = "无法生成路由标识"
		return
	}
	index := len(a.mockConfig.Routes) + 1
	for {
		taken := false
		path := fmt.Sprintf("/mock/route-%d", index)
		for _, r := range a.mockConfig.Routes {
			if r.Path == path {
				taken = true
			}
		}
		if !taken {
			break
		}
		index++
	}
	expectID, err := apifox.NewID()
	if err != nil {
		a.mockErr = "无法生成期望标识"
		return
	}
	a.mockConfig.Routes = append(a.mockConfig.Routes, apifox.MockRoute{
		ID: id, Name: "新建 Mock", Enabled: true, Method: "GET",
		Path: fmt.Sprintf("/mock/route-%d", index),
		Expectations: []apifox.MockExpectation{{
			ID: expectID, Name: "默认期望", Enabled: true, Default: true, StatusCode: 200,
			ContentType: "application/json", Body: "{\n  \"message\": \"Hello from Go Mock\"\n}",
		}},
	})
	a.mockRoute = len(a.mockConfig.Routes) - 1
	a.markMockDirty()
}

// removeMockRoute deletes one route by id, keeping the selection sane.
func (a *App) removeMockRoute(id string) {
	kept := make([]apifox.MockRoute, 0, len(a.mockConfig.Routes))
	for _, r := range a.mockConfig.Routes {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	a.mockConfig.Routes = kept
	if a.mockRoute >= len(kept) {
		a.mockRoute = len(kept) - 1
	}
	if a.mockRoute < 0 {
		a.mockRoute = 0
	}
	a.markMockDirty()
}

// openMockExpectDialog opens the create/edit dialog. An empty id starts a new
// expectation; otherwise the named expectation is deep-copied into a draft so
// cancelling leaves the route untouched.
func (a *App) openMockExpectDialog(id string) {
	if a.mockRoute < 0 || a.mockRoute >= len(a.mockConfig.Routes) {
		return
	}
	route := &a.mockConfig.Routes[a.mockRoute]
	var draft apifox.MockExpectation
	if id == "" {
		newID, err := apifox.NewID()
		if err != nil {
			a.mockErr = "无法生成期望标识"
			return
		}
		draft = apifox.MockExpectation{
			ID:          newID,
			Enabled:     true,
			StatusCode:  200,
			ContentType: "application/json",
			Body:        "{}",
			Conditions:  []apifox.MockCondition{},
			Headers:     []apifox.KV{},
		}
	} else {
		found := false
		for i := range route.Expectations {
			if route.Expectations[i].ID == id {
				draft = cloneMockExpectation(route.Expectations[i])
				found = true
				break
			}
		}
		if !found {
			return
		}
	}
	a.mockExpectEditID = id
	a.mockExpectDraft = &draft
	a.mockExpectStatus = strconv.Itoa(draft.StatusCode)
	a.mockExpectDelay = strconv.Itoa(draft.DelayMs)
	a.mockExpectErr = ""
	a.mockExpectOpen = true
}

// cloneMockExpectation deep-copies the slice fields so the draft never shares
// backing arrays with the saved route.
func cloneMockExpectation(exp apifox.MockExpectation) apifox.MockExpectation {
	exp.Conditions = append([]apifox.MockCondition{}, exp.Conditions...)
	exp.Headers = append([]apifox.KV{}, exp.Headers...)
	return exp
}

// saveMockExpectation validates the draft and commits it: replacing the edited
// expectation in place, or appending a new one after the Default.
func (a *App) saveMockExpectation() {
	if a.mockExpectDraft == nil || a.mockRoute < 0 || a.mockRoute >= len(a.mockConfig.Routes) {
		return
	}
	draft := a.mockExpectDraft
	name := strings.TrimSpace(draft.Name)
	if name == "" {
		a.mockExpectErr = "请输入期望名称"
		return
	}
	status, err := strconv.Atoi(strings.TrimSpace(a.mockExpectStatus))
	if err != nil || status < 200 || status > 599 {
		a.mockExpectErr = "状态码必须是 200–599 的整数"
		return
	}
	delay, err := strconv.Atoi(strings.TrimSpace(a.mockExpectDelay))
	if err != nil || delay < 0 || delay > 10000 {
		a.mockExpectErr = "延迟必须是 0–10000 的整数"
		return
	}
	draft.Name = name
	draft.StatusCode = status
	draft.DelayMs = delay
	if draft.Default {
		draft.Enabled = true
	}
	route := &a.mockConfig.Routes[a.mockRoute]
	replaced := false
	if a.mockExpectEditID != "" {
		for i := range route.Expectations {
			if route.Expectations[i].ID == a.mockExpectEditID {
				route.Expectations[i] = *draft
				replaced = true
				break
			}
		}
	}
	if !replaced {
		route.Expectations = append(route.Expectations, *draft)
	}
	a.mockExpectOpen = false
	a.mockExpectDraft = nil
	a.mockExpectEditID = ""
	a.mockExpectErr = ""
	a.markMockDirty()
}

// mockStep nudges a numeric text field by delta, clamped to [lo, hi].
func mockStep(text *string, delta, lo, hi int) {
	value, err := strconv.Atoi(strings.TrimSpace(*text))
	if err != nil {
		value = lo
	}
	value += delta
	if value < lo {
		value = lo
	}
	if value > hi {
		value = hi
	}
	*text = strconv.Itoa(value)
}

// mockStepButton is the small −/+ stepper beside a numeric field.
func (a *App) mockStepButton(c *ui.Context, p apiPalette, key, label, glyph string, step func()) {
	apiButton(c, key, label, p).Size(24, 24).MinWidth(0).Padding(0).Children(func() {
		ui.Text(c, glyph).FontSize(apiFontBody).TextColor(p.ink)
	}).OnClick(step)
}

// removeMockExpectation deletes one expectation by index. The Default
// expectation is the route's fallback and cannot be removed. Removing the last
// expectation also clears the legacy route response so normalization cannot
// resurrect it.
func (a *App) removeMockExpectation(index int) {
	if a.mockRoute < 0 || a.mockRoute >= len(a.mockConfig.Routes) {
		return
	}
	route := &a.mockConfig.Routes[a.mockRoute]
	if index < 0 || index >= len(route.Expectations) {
		return
	}
	if route.Expectations[index].Default {
		return
	}
	route.Expectations = append(route.Expectations[:index], route.Expectations[index+1:]...)
	if len(route.Expectations) == 0 {
		route.Body, route.StatusCode, route.ContentType, route.DelayMs, route.Headers = "", 0, "", 0, nil
	}
	a.markMockDirty()
}

// formatMockBody pretty-prints the dialog draft body with two-space indent.
// Only the draft changes; the route is committed when the dialog is saved.
func (a *App) formatMockBody() {
	draft := a.mockExpectDraft
	if draft == nil || strings.TrimSpace(draft.Body) == "" {
		return
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(draft.Body), "", "  "); err != nil {
		a.mockExpectErr = "响应体不是合法 JSON，无法格式化"
		return
	}
	draft.Body = buf.String()
	a.mockExpectErr = ""
}

// compactMockBody minifies the dialog draft body, refusing invalid JSON.
func (a *App) compactMockBody() {
	draft := a.mockExpectDraft
	if draft == nil || strings.TrimSpace(draft.Body) == "" {
		return
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(draft.Body)); err != nil {
		a.mockExpectErr = "响应体不是合法 JSON，无法压缩"
		return
	}
	draft.Body = buf.String()
	a.mockExpectErr = ""
}

// saveMockConfig writes the routes, reporting a validation failure.
func (a *App) saveMockConfig() {
	if a.mock == nil {
		return
	}
	if err := a.mock.SaveConfig(a.mockConfig); err != nil {
		a.mockErr = err.Error()
		return
	}
	a.mockErr = ""
	a.mockStatus = a.mock.Status()
}

// startMock saves the routes and binds the server, as the React page did.
func (a *App) startMock() {
	if a.mock == nil {
		return
	}
	port := 0
	if value := strings.TrimSpace(a.mockPort); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 || parsed > 65535 {
			a.mockErr = "端口必须是 0–65535 的整数（0 表示自动分配）"
			return
		}
		port = parsed
	}
	a.mockConfig.Port = port
	if err := a.mock.SaveConfig(a.mockConfig); err != nil {
		a.mockErr = err.Error()
		return
	}
	status, err := a.mock.Start(port)
	if err != nil {
		a.mockErr = err.Error()
		return
	}
	a.mockStatus = status
	a.mockPort = strconv.Itoa(status.Port)
	a.mockErr = ""
	a.mockDirty = false
}

// stopMock releases the port.
func (a *App) stopMock() {
	if a.mock == nil {
		return
	}
	if err := a.mock.Stop(); err != nil {
		a.mockErr = err.Error()
		return
	}
	a.mockStatus = a.mock.Status()
	a.mockErr = ""
}

// mockOpLabels lists the comparison operators in display order. The stored
// value is the op code; the dropdown shows the Chinese label.
var mockOpLabels = []string{"等于", "不等于", "大于", "大于或等于", "小于", "小于或等于", "包含", "不包含"}

var mockOpCodes = map[string]string{
	"等于": "eq", "不等于": "ne", "大于": "gt", "大于或等于": "gte",
	"小于": "lt", "小于或等于": "lte", "包含": "contains", "不包含": "notcontains",
}

func mockOpLabel(op string) string {
	for label, code := range mockOpCodes {
		if code == op {
			return label
		}
	}
	return "等于"
}

func mockOpCode(label string) string {
	if code, ok := mockOpCodes[label]; ok {
		return code
	}
	return "eq"
}

// mockConditionsText renders an expectation's conditions for the table: each
// one as "位置.参数名 比较 值", the position kept as its stored query/header/cookie
// code and the comparison as its Chinese label, several joined by " 且 ".
// An expectation without conditions reads 无条件.
func mockConditionsText(conditions []apifox.MockCondition) string {
	if len(conditions) == 0 {
		return "无条件"
	}
	parts := make([]string, 0, len(conditions))
	for _, cond := range conditions {
		parts = append(parts, fmt.Sprintf("%s.%s %s %s", cond.Source, cond.Name, mockOpLabel(cond.Op), cond.Value))
	}
	return strings.Join(parts, " 且 ")
}

// mockExpectSection lists the route's expectations. Rows are edited through the
// dialog; the Default row is the fallback and cannot be disabled or deleted.
func (a *App) mockExpectSection(c *ui.Context, p apiPalette, route *apifox.MockRoute) {
	ui.Column(c).FillWidth().Gap(8).Padding(18, 0, 0, 0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Mock 期望").FontSize(apiFontTable).FontWeight(600).TextColor(p.ink)
			ui.Textf(c, "%d", len(route.Expectations)).FontSize(apiFontTable).TextColor(p.faint)
			ui.Spacer(c).Grow(1)
			a.apiIconButton(c, "mock-expect-add", "新建 Mock 期望", iconPlus, func() { a.openMockExpectDialog("") })
		})
		if len(route.Expectations) == 0 {
			ui.Column(c).FillWidth().MinHeight(120).Center().Gap(12).Children(func() {
				ui.Text(c, "暂无 Mock 期望").FontSize(apiFontBody).TextColor(p.faint)
				apiPrimary(c, "mock-expect-empty-add", "新建期望", p).Gap(6).Children(func() {
					ui.Icon(c, iconPlus).Size(13, 13).TextColor(ui.RGB(255, 255, 255))
					ui.Text(c, "新建期望").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
				}).OnClick(func() { a.openMockExpectDialog("") })
			})
			return
		}
		ui.Column(c).FillWidth().Border(1, p.line).Radius(6).Children(func() {
			ui.Row(c).FillWidth().Height(apiTableHead).Gap(6).Padding(0, 8).AlignItems(ui.Center).
				Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "期望名称").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "条件").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Width(56).Shrink(0).Children(func() {
					ui.Text(c, "状态码").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Width(70).Shrink(0).Children(func() {
					ui.Text(c, "延迟").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Width(56).Shrink(0).Children(func() {
					ui.Text(c, "启用").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Width(96).Shrink(0).Children(func() {
					ui.Text(c, "操作").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
			})
			for i := range route.Expectations {
				exp := &route.Expectations[i]
				index := i
				name := exp.Name
				if name == "" {
					name = "未命名期望"
				}
				ui.Row(c).FillWidth().MinHeight(apiTableRow).Shrink(0).Gap(6).Padding(0, 8).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, name).SingleLine().FontSize(apiFontTable).TextColor(p.ink).Grow(1).MinWidth(0)
							if exp.Default {
								ui.Row(c).Padding(1, 6).Radius(4).Background(p.selected).Shrink(0).Children(func() {
									ui.Text(c, "默认").FontSize(apiFontMicro).TextColor(p.primary)
								})
							}
						})
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, mockConditionsText(exp.Conditions)).FontSize(apiFontMicro).TextColor(p.muted).LineHeight(1.6)
					})
					ui.Column(c).Width(56).Shrink(0).Children(func() {
						ui.Textf(c, "%d", exp.StatusCode).FontSize(apiFontMicro).TextColor(p.success).SingleLine()
					})
					ui.Column(c).Width(70).Shrink(0).Children(func() {
						ui.Textf(c, "%d ms", exp.DelayMs).FontSize(apiFontMicro).TextColor(p.faint).SingleLine()
					})
					ui.Column(c).Width(56).Shrink(0).Children(func() {
						on := exp.Enabled || exp.Default
						sw := apiSwitch(c, "mock-expect-enabled:"+exp.ID, fmt.Sprintf("启用期望 %s", name), on, p)
						if exp.Default {
							sw.Disabled(true)
						} else {
							sw.OnClick(func() {
								exp.Enabled = !exp.Enabled
								a.markMockDirty()
							})
						}
					})
					ui.Column(c).Width(96).Shrink(0).Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							apiTextButton(c, "mock-expect-edit:"+exp.ID, fmt.Sprintf("编辑 Mock 期望 %d", index+1), p).Children(func() {
								ui.Text(c, "编辑").FontSize(apiFontTable).TextColor(p.primary)
							}).OnClick(func() { a.openMockExpectDialog(exp.ID) })
							if !exp.Default {
								a.apiIconButton(c, "mock-expect-del:"+exp.ID, fmt.Sprintf("删除 Mock 期望 %d", index+1), iconTrash, func() {
									a.confirmMockExpect = index + 1
								})
							}
						})
					})
				})
			}
		})
	})
}

// mockExpectDialog is the create/edit expectation dialog: name and enable
// switch, the parameter-condition table, and the response definition. Edits
// land in a draft and are committed only on save.
func (a *App) mockExpectDialog(c *ui.Context, p apiPalette) {
	if !a.mockExpectOpen || a.mockExpectDraft == nil {
		return
	}
	draft := a.mockExpectDraft
	title := "新建期望"
	if a.mockExpectEditID != "" {
		title = "编辑期望"
	}
	ui.Modal(c, &a.mockExpectOpen, func() {
		ui.Column(c).Width(640).Gap(12).Children(func() {
			ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(p.ink)
			_, windowH := c.Size()
			ui.Scroll(c.Key("mock-expect-scroll")).FillWidth().MinHeight(0).MaxHeight(max(240, windowH-230)).Children(func() {
				ui.Column(c).FillWidth().Shrink(0).Gap(14).Padding(2, 2).Children(func() {
					ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
						mockField(c, p, "期望名称", "", 1, func() {
							apiInput(ui.TextInputBase(c.Key("mock-expect-name"), &draft.Name), p).FillWidth().
								Label("Mock 期望名称").OnChange(func() { a.mockExpectErr = "" })
						})
						on := draft.Enabled || draft.Default
						sw := apiSwitch(c, "mock-expect-enabled", "启用期望", on, p)
						if draft.Default {
							sw.Disabled(true)
						} else {
							sw.OnClick(func() { draft.Enabled = !draft.Enabled })
						}
						ui.Text(c, "启用期望").FontSize(apiFontTable).TextColor(p.muted)
					})
					a.mockConditionRows(c, p, draft, func() {})
					ui.Row(c).Padding(16, 0, 0, 0).Children(func() {
						ui.Text(c, "返回数据").FontSize(apiFontTable).FontWeight(600).TextColor(p.ink)
					})
					ui.Row(c).Gap(20).Padding(12, 0, 0, 0).Children(func() {
						mockField(c, p, "状态码", "", 1, func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								apiInput(ui.TextInputBase(c.Key("mock-expect-status"), &a.mockExpectStatus), p).Width(70).
									Label("Mock 期望状态码")
								a.mockStepButton(c, p, "mock-expect-status-minus", "减少状态码", "−", func() { mockStep(&a.mockExpectStatus, -1, 200, 599) })
								a.mockStepButton(c, p, "mock-expect-status-plus", "增加状态码", "+", func() { mockStep(&a.mockExpectStatus, 1, 200, 599) })
							})
						})
						mockField(c, p, "延迟（毫秒）", "", 1, func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								apiInput(ui.TextInputBase(c.Key("mock-expect-delay"), &a.mockExpectDelay), p).Width(70).
									Label("Mock 期望延迟毫秒")
								a.mockStepButton(c, p, "mock-expect-delay-minus", "减少延迟", "−", func() { mockStep(&a.mockExpectDelay, -50, 0, 10000) })
								a.mockStepButton(c, p, "mock-expect-delay-plus", "增加延迟", "+", func() { mockStep(&a.mockExpectDelay, 50, 0, 10000) })
							})
						})
					})
					ui.Row(c).Padding(16, 0, 0, 0).Children(func() {
						mockField(c, p, "Content-Type", "", 0, func() {
							ct := draft.ContentType
							if ct == "" {
								ct = "application/json"
							}
							choices := append([]string{}, mockContentTypes...)
							found := false
							for _, option := range choices {
								if option == ct {
									found = true
								}
							}
							if !found {
								choices = append([]string{ct}, choices...)
							}
							apiSelect(c, "mock-expect-ct", &ct, choices, "Mock 期望 Content-Type", p).FillWidth().
								OnChange(func() { draft.ContentType = ct })
						})
					})
					ui.Column(c).Gap(6).Padding(18, 0, 0, 0).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "响应体").FontSize(apiFontTable).TextColor(p.muted)
							ui.Spacer(c).Grow(1)
							apiButton(c, "mock-expect-format", "JSON 格式化", p).Children(func() {
								ui.Text(c, "JSON 格式化").FontSize(apiFontBody).TextColor(p.ink)
							}).OnClick(func() { a.formatMockBody() })
							apiButton(c, "mock-expect-compact", "JSON 压缩", p).Children(func() {
								ui.Text(c, "JSON 压缩").FontSize(apiFontBody).TextColor(p.ink)
							}).OnClick(func() { a.compactMockBody() })
						})
						ui.TextAreaBase(c.Key("mock-expect-body"), &draft.Body).FillWidth().MinHeight(140).
							Font(apiMono()).FontSize(apiFontTable).LineHeight(1.8).Radius(6).
							Border(1, ui.RGB(208, 213, 221)).Padding(8, 10).Label("Mock 期望响应体").
							Placeholder(`{"ok":true}`)
					})
					ui.Column(c).Gap(6).Padding(16, 0, 0, 0).Children(func() {
						ui.Text(c, "响应 Headers").FontSize(apiFontTable).TextColor(p.muted)
						a.kvEditor(c, &draft.Headers, kvOptions{
							Label: "mock-expect-header", Workbench: true, Fill: true,
						})
					})
				})
			})
			if a.mockExpectErr != "" {
				ui.Text(c, a.mockExpectErr).FontSize(apiFontTable).TextColor(p.danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				apiButton(c, "mock-expect-cancel", "取消", p).Children(func() {
					ui.Text(c, "取消").FontSize(apiFontBody).TextColor(p.ink)
				}).OnClick(func() { a.mockExpectOpen = false })
				apiPrimary(c, "mock-expect-save", "保存", p).Children(func() {
					ui.Text(c, "保存").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
				}).OnClick(a.saveMockExpectation)
			})
		})
	})
	if !a.mockExpectOpen {
		a.mockExpectDraft = nil
		a.mockExpectEditID = ""
		a.mockExpectErr = ""
	}
}

// mockConditionRows is the parameter-condition table of one expectation. The
// changed callback fires on edits; the dialog passes a no-op because its draft
// is committed (and marked dirty) only on save.
func (a *App) mockConditionRows(c *ui.Context, p apiPalette, exp *apifox.MockExpectation, changed func()) {
	ui.Column(c).FillWidth().Gap(6).Padding(16, 0, 0, 0).Children(func() {
		ui.Text(c, "参数条件").FontSize(apiFontTable).TextColor(p.muted)
		ui.Column(c).FillWidth().Border(1, p.line).Radius(6).Children(func() {
			ui.Row(c).FillWidth().Height(apiTableHead).Gap(6).Padding(0, 8).AlignItems(ui.Center).
				Background(p.head).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
				ui.Column(c).Width(110).Shrink(0).Children(func() {
					ui.Text(c, "参数位置").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "参数名").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Width(140).Shrink(0).Children(func() {
					ui.Text(c, "比较").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "参数值").SingleLine().FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
				})
				ui.Box(c).Size(32, 1)
			})
			for i := range exp.Conditions {
				cond := &exp.Conditions[i]
				index := i
				ui.Row(c).FillWidth().Height(apiTableRow).Gap(6).Padding(0, 8).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine).Children(func() {
					sourceLabel := mockSourceLabel(cond.Source)
					ui.Column(c).Width(110).Shrink(0).Children(func() {
						apiSelect(c, fmt.Sprintf("mock-cond-%d-source", index), &sourceLabel, mockSourceLabels,
							fmt.Sprintf("Mock 条件%d参数位置", index+1), p).FillWidth().Height(apiControl).
							OnChange(func() {
								cond.Source = mockSourceCode(sourceLabel)
								changed()
							})
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						apiInput(ui.TextInputBase(c.Key(fmt.Sprintf("mock-cond-%d-name", index)), &cond.Name), p).FillWidth().
							Label(fmt.Sprintf("Mock 条件%d参数名", index+1)).OnChange(changed)
					})
					opLabel := mockOpLabel(cond.Op)
					ui.Column(c).Width(140).Shrink(0).Children(func() {
						apiSelect(c, fmt.Sprintf("mock-cond-%d-op", index), &opLabel, mockOpLabels,
							fmt.Sprintf("Mock 条件%d比较", index+1), p).FillWidth().Height(apiControl).
							OnChange(func() {
								cond.Op = mockOpCode(opLabel)
								changed()
							})
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						apiInput(ui.TextInputBase(c.Key(fmt.Sprintf("mock-cond-%d-value", index)), &cond.Value), p).FillWidth().
							Label(fmt.Sprintf("Mock 条件%d参数值", index+1)).OnChange(changed)
					})
					ui.Column(c).Width(32).Shrink(0).Center().Children(func() {
						trash := ui.ButtonBase(c.Key(fmt.Sprintf("mock-cond-%d-delete", index))).
							Label(fmt.Sprintf("删除条件 %d", index+1)).Size(24, 24).Radius(4).Padding(0).
							Background(ui.Transparent).BorderWidth(0)
						if trash.Hovered() {
							trash.Background(p.badge)
						}
						trash.Children(func() { ui.Icon(c, iconTrash).Size(14, 14).TextColor(p.faint) })
						trash.OnClick(func() {
							if index < len(exp.Conditions) {
								exp.Conditions = append(exp.Conditions[:index], exp.Conditions[index+1:]...)
								changed()
							}
						})
					})
				})
			}
			ui.Row(c).FillWidth().Padding(4, 8).Children(func() {
				apiTextButton(c, "mock-cond-add", "添加条件", p).OnClick(func() {
					exp.Conditions = append(exp.Conditions, apifox.MockCondition{Source: "query", Op: "eq"})
					changed()
				})
			})
		})
	})
}

// mockContentTypes are the response Content-Type choices offered in the dialog.
var mockContentTypes = []string{
	"application/json", "application/xml", "text/plain", "text/html",
	"text/css", "application/javascript", "application/octet-stream",
}

// mockSourceLabels lists the condition parameter positions in display order;
// the stored value is the lowercase code.
var mockSourceLabels = []string{"Query", "Header", "Cookie"}

var mockSourceCodes = map[string]string{"Query": "query", "Header": "header", "Cookie": "cookie"}

func mockSourceLabel(source string) string {
	for label, code := range mockSourceCodes {
		if code == source {
			return label
		}
	}
	return "Query"
}

func mockSourceCode(label string) string {
	if code, ok := mockSourceCodes[label]; ok {
		return code
	}
	return "query"
}

package workbench

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// Stored page constants retain their meaning; presentation has its own order.
var requestPageOrder = []int{PageParams, PageBody, PageHeaders, PageCookies, PageAuth}

var (
	methods   = apifox.Methods
	bodyKinds = []string{"none", "json", "text", "form-urlencoded", "form-data"}
	authKinds = []string{"none", "bearer", "basic", "apikey"}
)

func requestPageIndex(page int) int {
	for i, p := range requestPageOrder {
		if p == page {
			return i
		}
	}
	return 0
}

// editorSurface is the white request sheet; dark keeps the theme's surface.
func editorSurface(theme *ui.Theme) ui.Color {
	if theme.Dark {
		return theme.Background
	}
	return ui.RGB(255, 255, 255)
}

// readableEditorColor keeps status text at 4.5:1 on its own background,
// moving toward whichever pole (black or white) contrasts more.
func readableEditorColor(color, background ui.Color) ui.Color {
	luminance := func(c ui.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
	}
	ratio := func(a, b float64) float64 {
		return (math.Max(a, b) + .05) / (math.Min(a, b) + .05)
	}
	bg := luminance(background)
	if ratio(luminance(color), bg) >= 4.5 {
		return color
	}
	up := ratio(luminance(ui.RGB(255, 255, 255)), bg) >= ratio(luminance(ui.RGB(0, 0, 0)), bg)
	for i := 0; i < 255; i++ {
		if ratio(luminance(color), bg) >= 4.5 {
			break
		}
		if up {
			if color.R < 255 {
				color.R++
			}
			if color.G < 255 {
				color.G++
			}
			if color.B < 255 {
				color.B++
			}
			continue
		}
		if color.R > 0 {
			color.R--
		}
		if color.G > 0 {
			color.G--
		}
		if color.B > 0 {
			color.B--
		}
	}
	return color
}

// sectionTabs keeps native tab focus, arrows and accessibility, with AntD's 38 DIP tab.
func sectionTabs(c *ui.Context, key string, selected *int, labels []string, marks []string, changed func()) {
	p := apiColors(c.Theme())
	x := apiContentX(c)
	secondary := key == "参数类型"
	parts := ui.TabsBase(c.Key(key), selected, len(labels))
	list := parts.List.FillWidth().Height(apiTabHeight).Shrink(0).Label(key).
		BorderWidth(0, 0, 1, 0).BorderColor(p.line).OnChange(changed).PaddingX(x).Gap(4)
	if secondary {
		list.PaddingX(0).Gap(24)
	}
	list.Children(func() {
		for i, label := range labels {
			on := i == *selected
			description := ""
			if i < len(marks) && marks[i] != "" {
				if marks[i] == "dot" {
					description = "已配置"
				} else {
					description = marks[i] + " 项已启用"
				}
			}
			item := parts.Tab(i).Label(label).Description(description).Height(apiTabHeight).
				MinWidth(44).PaddingX(10).Gap(6).AlignItems(ui.Center).TextColor(p.muted).FontSize(apiFontBody)
			if secondary {
				item.PaddingX(0).MinWidth(88)
			}
			if on {
				item.TextColor(p.primary).FontWeight(500)
			}
			item.DrawOver(func(painter *ui.Painter, r ui.Rect) {
				if on {
					inset := float32(10)
					if secondary {
						inset = 0
					}
					painter.Fill(ui.Rect{X: r.X + inset, Y: r.Y + r.H - 2, W: r.W - inset*2, H: 2}, p.primary, 0)
				}
			}).Children(func() {
				ui.Text(c, label).SingleLine().FontSize(apiFontBody)
				if i < len(marks) && marks[i] != "" {
					if marks[i] == "dot" {
						ui.Box(c).Size(5, 5).Radius(3).Background(p.primary)
					} else {
						ui.Text(c, marks[i]).FontSize(apiFontMicro).PaddingX(4).Radius(3).
							Background(p.badge).TextColor(p.faint)
					}
				}
			})
		}
	})
}

func (a *App) requestEditor(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	if tab == nil || tab.request.ID == "" {
		ui.Column(c).Fill().MinHeight(0).Label("请求面板").Background(p.paper).Center().Gap(6).Children(func() {
			ui.Text(c, "从左侧选择一个接口，查看详情").FontSize(apiFontBody).TextColor(p.faint)
		})
		return
	}
	ui.Column(c.Key(tab)).Fill().MinWidth(0).MinHeight(0).Label("请求面板").
		Background(p.paper).TextColor(p.ink).FontSize(apiFontBody).Children(func() { a.requestPages(c, tab) })
}

// requestMeta mirrors .request-breadcrumb: one 48 DIP row with folder, name and state.
func (a *App) requestMeta(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	x := apiContentX(c)
	ui.Row(c.Key("request-meta")).FillWidth().Shrink(0).Height(apiBreadcrumb).
		Label("接口名称路径状态").Padding(0, x).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, apifox.FolderPath(a.project.Folders, tab.folderID)+" /").SingleLine().
			MaxWidth(160).FontSize(apiFontTable).TextColor(p.faint).Shrink(0)
		name := ui.TextInputBase(c.Key("request-name"), &tab.request.Name).Grow(1).MinWidth(80).
			Height(apiControl).Padding(2, 6).FontSize(apiFontBody).FontWeight(500).
			Background(ui.Transparent).Border(1, ui.Transparent).Radius(4).
			Label("接口名称").TextColor(p.ink).OnChange(func() { a.tabEdited(tab) })
		if name.Focused() {
			name.Background(p.paper).BorderColor(p.primary)
		} else if name.Hovered() {
			name.BorderColor(ui.RGB(208, 213, 221))
		}

	})
}

// boolFloat feeds a boolean state into Animate.
func boolFloat(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// applyTimeout keeps TimeoutMs inside the model's 0–120000 ms range; text
// that is not a number leaves the saved value alone.
func (tab *requestTab) applyTimeout() {
	n, err := strconv.Atoi(strings.TrimSpace(tab.timeoutText))
	if err != nil || n < 0 {
		return
	}
	if n > 120000 {
		n = 120000
	}
	tab.request.TimeoutMs = n
}

// requestLine mirrors .request-address and .request-address-hint.
func (a *App) requestLine(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	x := apiContentX(c)
	ui.Row(c.Key("request-line")).FillWidth().Shrink(0).Height(apiControl).Label("请求操作栏").
		Padding(0, x).Gap(8).AlignItems(ui.Center).Children(func() {
		method := tab.request.Method
		if method == "" {
			method = "GET"
		}
		apiMethodSelect(c, "request-method", &method, methods, "HTTP 方法", p).
			Width(104).MinWidth(104).OnChange(func() {
			tab.request.Method = method
			a.tabEdited(tab)
		})
		apiInput(ui.TextInputBase(c.Key("request-url"), &tab.request.URL), p).
			Placeholder("https://api.example.com/users").Grow(1).MinWidth(0).
			Font(apiMono()).FontSize(apiFontTable).Label("请求 URL").OnChange(func() { a.tabEdited(tab) })
		// Timeout, as the original product: 0 keeps the 60 s default.
		ui.Icon(c, iconClock).Size(13, 13).TextColor(p.faint).Shrink(0)
		ui.Text(c, "超时").FontSize(apiFontSmall).TextColor(p.muted).Shrink(0)
		apiInput(ui.TextInputBase(c.Key("request-timeout"), &tab.timeoutText), p).
			Width(64).MinWidth(64).Font(apiMono()).FontSize(apiFontTable).
			Label("超时时间（毫秒）").Tooltip("0 表示默认 60 秒，最大 120 秒").
			OnChange(func() {
				tab.applyTimeout()
				a.tabEdited(tab)
			})
		ui.Text(c, "ms").FontSize(apiFontMicro).TextColor(p.faint).Shrink(0)
		if tab.sending {
			apiButton(c, "request-cancel", "取消", p).Width(72).Children(func() {
				ui.Text(c, "取消").FontSize(apiFontBody)
			}).OnClick(func() { a.cancelSend(tab) })
		} else {
			apiPrimary(c, "request-send", "发送", p).Width(84).Children(func() {
				ui.Icon(c, iconSend).Size(14, 14).TextColor(ui.RGB(255, 255, 255))
				ui.Text(c, "发送").FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255))
			}).OnClick(func() { a.send(tab) })
		}
		flashing := a.saveFlashUntil.Load() > time.Now().UnixNano()
		save := apiButton(c, "request-save", "保存", p).Width(80).Disabled(a.saving).Gap(6)
		flash := save.Animate("save-flash", boolFloat(flashing), 160*time.Millisecond)
		save.Background(blendColor(p.paper, ui.RGB(230, 247, 240), flash)).
			BorderColor(blendColor(ui.RGB(208, 213, 221), p.success, flash))
		save.Children(func() {
			// Only the colours change: the label always reads 保存.
			ui.Icon(c, iconSave).Size(14, 14).TextColor(blendColor(p.muted, p.success, flash))
			ui.Text(c, "保存").FontSize(apiFontBody).TextColor(blendColor(p.ink, p.success, flash))
		})
		save.OnClick(func() { a.saveTab(tab) })
	})
	ui.Row(c.Key("request-url-hint")).FillWidth().Shrink(0).MinHeight(apiHint).Label("请求环境提示").
		Padding(4, x, 8).Gap(14).AlignItems(ui.Center).Children(func() {
		env := a.activeEnvironmentName()
		if env == "" {
			env = "未选择环境"
		}
		ui.Text(c, env+" · 支持 {{变量}} 与 Path 参数").SingleLine().
			FontSize(apiFontSmall).TextColor(p.faint).Grow(1).MinWidth(0)
		ui.Text(c, "实际请求由 Go 构建").SingleLine().FontSize(apiFontSmall).TextColor(p.faint).Shrink(0)
	})
}

func (a *App) requestPages(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	x := apiContentX(c)
	index := requestPageIndex(tab.page)
	marks := []string{"", "", enabledCountText(tab.request.Headers), "", ""}
	if tab.request.BodyType != "" && tab.request.BodyType != "none" {
		marks[1] = "dot"
	}
	if tab.request.AuthType != "" && tab.request.AuthType != "none" {
		marks[4] = "dot"
	}
	sectionTabs(c, "请求定义页签", &index, []string{"Params", "Body", "Headers", "Cookies", "Auth"}, marks, func() {
		tab.page = requestPageOrder[index]
	})
	// Keep secondary tabs' native focus identity when Query/Path changes.
	ui.Scroll(c.Key(struct {
		Tab  *requestTab
		Page int
	}{tab, tab.page})).Grow(1).MinHeight(0).MinWidth(0).Label("请求参数区").Children(func() {
		ui.Column(c).FillWidth().Shrink(0).Gap(0).Padding(6, x, 16).Children(func() {
			switch tab.page {
			case PageParams:
				a.paramsEditor(c, tab)
			case PageHeaders:
				ui.Text(c, "请求头 · "+enabledCountText(tab.request.Headers)+" 项已启用").
					FontSize(apiFontBody).Padding(0, 0, 4)
				a.kvEditor(c, &tab.request.Headers, kvOptions{Label: "header", Workbench: true, Changed: func() { a.tabEdited(tab) }})
			case PageCookies:
				ui.Text(c, "Cookies · "+enabledCountText(tab.request.Cookies)+" 项已启用").
					FontSize(apiFontBody).Padding(0, 0, 4)
				a.kvEditor(c, &tab.request.Cookies, kvOptions{Label: "cookie", Workbench: true, Changed: func() { a.tabEdited(tab) }})
				ui.Text(c, "发送时编码为 Cookie 头；与手动 Cookie 头同时启用会被拒绝。").
					FontSize(apiFontSmall).TextColor(p.faint).Padding(12, 0, 0)
			case PageBody:
				a.bodyEditor(c, tab)
			case PageAuth:
				a.authEditor(c, tab)
			}
		})
	})
}

func (a *App) paramsEditor(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	sectionTabs(c, "参数类型", &tab.paramPage, []string{"Query 参数", "Path 参数"}, nil, nil)
	rows, label, title := &tab.request.QueryParams, "query", "Query 参数"
	note := "Query 参数会追加到 URL，保留同名参数；未勾选的行不会发送。"
	if tab.paramPage == 1 {
		rows, label, title = &tab.request.PathParams, "path", "Path 参数"
		note = "Path 参数会替换 URL 中的同名占位符；未勾选的行不会发送。"
	}
	ui.Row(c.Key("param-summary")).Height(apiControl).Shrink(0).Gap(8).AlignItems(ui.Center).
		Label("参数摘要").Children(func() {
		ui.Text(c, title).FontSize(apiFontBody)
		ui.Text(c, enabledCountText(*rows)+" 项已启用").FontSize(apiFontSmall).TextColor(p.faint)
	})
	a.kvEditor(c, rows, kvOptions{Label: label, Workbench: true, Changed: func() { a.tabEdited(tab) }})
	ui.Text(c, note).FontSize(apiFontSmall).TextColor(p.faint).Padding(12, 0, 0).LineHeight(1.8)
}

func (a *App) bodyEditor(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	kind := tab.request.BodyType
	if kind == "" {
		kind = "none"
	}
	ui.RadioGroup(c.Key("body-kind"), func() {
		labels := []string{"none", "JSON", "Text", "x-www-form-urlencoded", "form-data"}
		for i, value := range bodyKinds {
			choice := ui.RadioBase(c.Key(value), &kind, value).Height(apiControl).MinWidth(apiControl).
				Gap(6).AlignItems(ui.Center).FontSize(apiFontBody).TextColor(p.ink).Label(labels[i])
			choice.Children(func() {
				circle := ui.Box(c).Size(16, 16).Shrink(0).Radius(8).Border(1, p.faint).Center()
				if kind == value {
					circle.BorderColor(p.primary).Children(func() { ui.Box(c).Size(8, 8).Radius(4).Background(p.primary) })
				}
				ui.Text(c, labels[i]).SingleLine().FontSize(apiFontBody)
			}).OnChange(func() {
				if tab.request.BodyType != value {
					tab.request.BodyType = value
					tab.formatErr = ""
					a.tabEdited(tab)
				}
			})
		}
	}).Row().Wrap().Gap(16).FillWidth().Shrink(0).Margin(10, 0, 12).Label("Body 类型")
	switch kind {
	case "none":
		ui.Text(c, "这个请求没有请求体。").FontSize(apiFontBody).TextColor(p.faint).Padding(12, 0)
	case "form-urlencoded", "form-data":
		a.kvEditor(c, &tab.request.FormFields, kvOptions{Label: "form", Form: true, Files: kind == "form-data", Workbench: true, Changed: func() { a.tabEdited(tab) }})
	default:
		ui.Row(c.Key("body-toolbar")).Height(apiControl).Shrink(0).Margin(0, 0, 8).AlignItems(ui.Center).Children(func() {
			contentType := "text/plain · UTF-8"
			if kind == "json" {
				contentType = "application/json · UTF-8"
			}
			ui.Text(c, contentType).FontSize(apiFontSmall).TextColor(p.faint)
			ui.Spacer(c).Grow(1)
			if kind == "json" {
				apiTextButton(c, "format-json", "格式化 JSON", p).Children(func() {
					ui.Icon(c, iconBullet).Size(12, 12).TextColor(p.muted)
					ui.Text(c, "格式化 JSON").FontSize(apiFontTable).TextColor(p.muted)
				}).OnClick(func() { a.formatJSONBody(tab) })
			}
		})
		body := ui.TextAreaBase(c.Key("body-text"), &tab.request.Body).FillWidth().Height(220).Shrink(0).
			Font(apiMono()).FontSize(apiFontTable).LineHeight(1.8).Padding(10, 12).Radius(6).
			Background(p.paper).Border(1, p.line).TextColor(p.code).Label("请求正文").
			Placeholder(`{"name":"Alice"}`).Bind(&tab.bodyInput)
		if body.Focused() {
			body.BorderColor(p.primary)
		}
		body.OnChange(func() {
			tab.formatErr = ""
			a.tabEdited(tab)
		})
		if tab.formatErr != "" {
			ui.Text(c, tab.formatErr).FontSize(apiFontTable).TextColor(p.danger).
				Role(ui.RoleAlert).Padding(6, 0, 0)
		}
	}
}

// Indent validates without decoding: number/string tokens, duplicate keys and
// key order survive. Invalid (including empty) input never replaces the draft.
func (a *App) formatJSONBody(tab *requestTab) {
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(tab.request.Body), "", "  "); err != nil {
		tab.formatErr = "JSON 格式不合法，原始内容已保留。"
		tab.bodyInput.Focus()
		return
	}
	tab.formatErr = ""
	if formatted := out.String(); formatted != tab.request.Body {
		tab.request.Body = formatted
		a.tabEdited(tab)
	}
	tab.bodyInput.Focus()
}

func (a *App) authEditor(c *ui.Context, tab *requestTab) {
	p := apiColors(c.Theme())
	kind := tab.request.AuthType
	if kind == "" {
		kind = "none"
	}
	ui.Row(c).Height(apiControl).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "类型").FontSize(apiFontTable).TextColor(p.muted).Width(88)
		apiSelect(c, "auth-kind", &kind, authKinds, "鉴权类型", p).Width(180).OnChange(func() {
			tab.request.AuthType = kind
			a.tabEdited(tab)
		})
	})
	hint := map[string]string{
		"none": "不加鉴权头。", "bearer": "填写 token，发送时加上 Authorization: Bearer。支持 {{变量}}。",
		"basic":  "填写 username:password，发送时做 Base64。支持 {{变量}}。",
		"apikey": "填写 Header=Value，例如 X-API-Key={{key}}。",
	}[kind]
	ui.Text(c, hint).FontSize(apiFontTable).TextColor(p.faint).Padding(10, 0).LineHeight(1.8)
	if kind == "none" {
		return
	}
	ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "值").FontSize(apiFontTable).TextColor(p.muted).Width(88)
		field := apiInput(ui.TextInputBase(c.Key("auth-raw"), &tab.request.AuthRaw), p).Grow(1).MinWidth(0).
			Font(apiMono()).FontSize(apiFontTable).MaxWidth(540).
			Placeholder(map[string]string{
				"bearer": "token", "basic": "user:password", "apikey": "X-API-Key=value",
			}[kind]).Label("鉴权值").OnChange(func() { a.tabEdited(tab) })
		if kind == "bearer" || kind == "basic" {
			field.Password()
		}
	})
}

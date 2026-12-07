package workbench

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

const (
	responseNavWidth     = 151
	responseCompactWidth = 1100 // window width including the API rail and directory
)

var responseLabels = [...]string{"Body", "响应头", "实际请求"}
var responseIcons = [...]*ui.SVG{iconServer, iconBullet, iconSend}

func (a *App) responsePanel(c *ui.Context, tab *requestTab) {
	p, x := apiColors(c.Theme()), apiContentX(c)
	key := any("empty-response")
	if tab != nil {
		key = tab
	}
	ui.Column(c.Key(key)).Fill().MinWidth(0).MinHeight(0).Label("响应面板").Background(p.paper).
		TextColor(p.ink).FontSize(apiFontBody).Children(func() {
		a.responseHeading(c, tab, p, x)
		switch {
		case tab == nil:
			a.responseEmpty(c, p, "还没有响应", "选择一个接口并发送后，这里显示返回内容。", nil)
		case tab.sending:
			a.responseEmpty(c, p, "正在等待响应", "切换接口不会中断此请求。", func() { a.cancelSend(tab) })
		case tab.result == nil:
			if tab.err != "" {
				a.responseEmpty(c, p, tab.err, "修正请求后重新发送。", nil)
			} else {
				a.responseEmpty(c, p, "发送请求后查看响应", "Body、响应头和实际请求将在这里显示。", nil)
			}
		default:
			a.responseInspector(c, tab, p, x)
		}
	})
}

func (a *App) responseInspector(c *ui.Context, tab *requestTab, p apiPalette, x float32) {
	r := tab.result
	if tab.respPage < 0 || tab.respPage >= len(responseLabels) {
		tab.respPage = 0
	}
	if r.Cancelled || r.Error != "" {
		message, tone := r.Error, p.danger
		if r.Cancelled {
			message, tone = "请求已取消", p.muted
			if r.ResolvedURL != "" {
				message += "。可查看已生成的请求快照。"
			}
		}
		ui.Text(c, strings.ToValidUTF8(message, "\uFFFD")).Role(ui.RoleStatus).MaxLines(2).FillWidth().Shrink(0).
			Padding(6, x).Background(p.head).TextColor(readableEditorColor(tone, p.head))
	}
	width, _ := c.Size()
	compact := width <= responseCompactWidth
	build := func() {
		a.responseNav(c, tab, p, compact)
		page := tab.respPage
		ui.Column(c.Key(page)).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Clip().Role(ui.RoleTabPanel).
			Label("响应视图：" + responseLabels[page]).Children(func() {
			title := responseLabels[page]
			if page == 0 {
				title = "响应 Body"
			}
			ui.Row(c).Height(34).Shrink(0).FillWidth().Padding(0, x).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
				ui.Text(c, title).FontWeight(650).TextColor(p.ink)
			})
			switch page {
			case 0:
				a.responseBody(c, tab, p, x)
			case 1:
				ui.Scroll(c.Key(r)).Fill().MinWidth(0).MinHeight(0).Padding(8, x).Label("响应头滚动区").Children(func() {
					responseHeaderTable(c, r.Headers, "响应头表格", "没有可显示的响应头", p)
				})
			case 2:
				ui.Scroll(c.Key(r)).Fill().MinWidth(0).MinHeight(0).Padding(8, x).Label("实际请求滚动区").Children(func() {
					a.responseRequest(c, r, p)
				})
			}
		})
	}
	if compact {
		ui.Column(c.Key("response-layout")).Grow(1).MinHeight(0).FillWidth().Children(build)
	} else {
		ui.Row(c.Key("response-layout")).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(build)
	}
}

func (a *App) responseNav(c *ui.Context, tab *requestTab, p apiPalette, compact bool) {
	draw := func() {
		parts := ui.TabsBase(c.Key("response-nav"), &tab.respPage, len(responseLabels))
		list := parts.List.FillWidth()
		if compact {
			list.Orientation(ui.Horizontal).Label("响应页签").Height(apiTabHeight).
				Shrink(0).Padding(0, 8).Gap(4).BorderWidth(0, 0, 1, 0).BorderColor(p.line)
		} else {
			list.Column().FocusGroup(ui.Vertical).Orientation(ui.Vertical).Padding(6).Gap(2)
		}
		list.Children(func() {
			for i, label := range responseLabels {
				selected := tab.respPage == i
				fg, bg := p.muted, ui.Transparent
				accessLabel := label
				if i == 0 {
					accessLabel = "响应 Body 页签"
				}
				b := parts.Tab(i).Label(accessLabel).Height(38).Padding(0, 9).Radius(5).Shrink(0)
				if !compact {
					b.FillWidth().Height(44)
				}
				if selected {
					fg, bg = readableEditorColor(p.primary, p.selected), p.selected
				} else if b.Hovered() || b.Focused() {
					bg = p.badge
				}
				if b.Pressed() {
					bg = blendColor(p.selected, p.ink, .14)
				}
				b.Background(bg).TextColor(fg).Children(func() {
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						if !compact {
							ui.Icon(c, responseIcons[i]).Size(15, 15).TextColor(fg).Shrink(0)
						}
						weight := 500
						if selected {
							weight = 650
						}
						ui.Text(c, label).FontWeight(weight).TextColor(fg).SingleLine().Shrink(0)
						if i == 1 {
							if !compact {
								ui.Spacer(c).Grow(1)
							}
							ui.Textf(c, "%d", len(tab.result.Headers)).Label("响应头名称数").Font(apiMono()).FontSize(11).
								Padding(1, 4).Radius(4).Background(p.badge).TextColor(p.muted).Shrink(0)
						}
					})
				})
			}
		})
	}
	if compact {
		draw()
	} else {
		ui.Scroll(c.Key("response-nav-scroll")).Label("响应导航").Width(responseNavWidth).FillHeight().Shrink(0).MinHeight(0).
			Background(p.sidebar).BorderEndWidth(1).BorderColor(p.line).Children(draw)
	}
}

// The heading stays an independent 38 DIP row, even when the user shrinks the response pane.
func (a *App) responseHeading(c *ui.Context, tab *requestTab, p apiPalette, x float32) {
	ui.Row(c.Key("response-heading")).FillWidth().Shrink(0).Height(apiTabHeight).Padding(0, x).
		Gap(14).AlignItems(ui.Center).Background(p.sidebar).BorderWidth(0, 0, 1, 0).
		BorderColor(p.line).Label("响应状态栏").Children(func() {
		state, color := "未发送", p.muted
		var result *apifox.RequestResult
		if tab != nil {
			result = tab.result
			switch {
			case tab.sending:
				state, color, result = "发送中", p.primary, nil
			case result != nil && result.Cancelled:
				state = "已取消"
			case result != nil && result.StatusCode > 0:
				state, color = strings.TrimSpace(fmt.Sprintf("%d %s", result.StatusCode, result.StatusText)), p.success
				if result.StatusCode >= 400 || result.Error != "" {
					color = p.danger
				}
			case tab.err != "" || result != nil && result.Error != "":
				state, color = "请求失败", p.danger
			}
		}
		ui.Text(c, "响应").FontWeight(650).Shrink(0)
		ui.Spacer(c).Grow(1)
		ui.Text(c, state).SingleLine().MinWidth(0).Font(apiMono()).FontSize(12).FontWeight(650).
			Tooltip(state).TextColor(readableEditorColor(color, p.sidebar))
		if result != nil && (result.DurationMs > 0 || result.StatusCode > 0) {
			ui.Row(c).Gap(4).Shrink(0).AlignItems(ui.Center).Tooltip("请求耗时").Children(func() {
				ui.Icon(c, iconClock).Size(13, 13).TextColor(p.muted)
				ui.Textf(c, "%d ms", result.DurationMs).Font(apiMono()).FontSize(12).TextColor(p.muted)
			})
		}
		if result != nil && result.StatusCode > 0 && result.Error == "" && !result.Cancelled {
			ui.Text(c, humanBytes(result.SizeBytes)).Font(apiMono()).FontSize(12).TextColor(p.muted).Tooltip("响应体大小").Shrink(0)
		}
	})
}

func (a *App) responseEmpty(c *ui.Context, p apiPalette, text, hint string, cancel func()) {
	ui.Scroll(c.Key("response-empty")).Grow(1).FillWidth().MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(5).Padding(8).Children(func() {
			ui.Text(c, text).Role(ui.RoleStatus).TextColor(p.ink).TextAlign(ui.Center)
			ui.Text(c, hint).FontSize(12).TextColor(p.muted).TextAlign(ui.Center)
			if cancel != nil {
				apiButton(c, "response-cancel", "取消等待", p).OnClick(cancel)
			}
		})
	})
}

func responseHeaderNames(headers map[string]string) []string {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a == b {
			return names[i] < names[j]
		}
		return a < b
	})
	return names
}

func responseHeaderTable(c *ui.Context, headers map[string]string, label, empty string, p apiPalette) {
	if len(headers) == 0 {
		ui.Text(c, empty).TextColor(p.muted).Padding(6, 2)
		return
	}
	ui.Column(c.Key(label)).FillWidth().MinWidth(0).Role(ui.RoleTable).Label(label).Children(func() {
		ui.Row(c.Key("head")).FillWidth().Height(apiTableHead).AlignItems(ui.Stretch).Role(ui.RoleRow).Background(p.head).
			BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			for i, title := range []string{"名称", "值"} {
				cell := ui.Row(c).AlignItems(ui.Center).Padding(0, 10).Role(ui.RoleColumnHeader).Label(title)
				if i == 0 {
					cell.WidthPercent(30).Shrink(0)
				} else {
					cell.Grow(1)
				}
				cell.Children(func() { ui.Text(c, title).FontSize(12).TextColor(p.muted) })
			}
		})
		for _, name := range responseHeaderNames(headers) {
			ui.Row(c.Key(name)).FillWidth().MinHeight(apiTableRow).AlignItems(ui.Stretch).Role(ui.RoleRow).
				BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine).Children(func() {
				for i, value := range []string{name, headers[name]} {
					role := ui.RoleCell
					if i == 0 {
						role = ui.RoleRowHeader
					}
					cell := ui.Column(c).MinWidth(0).Padding(7, 10).Role(role)
					if i == 0 {
						cell.WidthPercent(30).Shrink(0)
					} else {
						cell.Basis(0).Grow(1)
					}
					cell.Children(func() {
						ui.Text(c, strings.ToValidUTF8(value, "\uFFFD")).Font(apiMono()).FontSize(13).FillWidth().MinWidth(0).Selectable()
					})
				}
			})
		}
	})
}

func (a *App) responseRequest(c *ui.Context, r *apifox.RequestResult, p apiPalette) {
	if r.ResolvedURL == "" {
		ui.Text(c, "未生成请求快照").TextColor(p.ink).FontWeight(650).Padding(5, 0)
		ui.Text(c, "没有可显示的方法、地址、请求头或 Body。").TextColor(p.muted).FontSize(12)
		return
	}
	ui.Column(c).FillWidth().MinWidth(0).Gap(6).Label("请求快照").Children(func() {
		ui.Row(c.Key("snapshot-url")).FillWidth().MinWidth(0).MinHeight(38).Gap(8).Padding(3, 7).
			AlignItems(ui.Center).Radius(5).Background(p.sidebar).Border(1, p.line).Children(func() {
			if r.Method != "" {
				ui.Text(c, r.Method).Font(apiMono()).FontSize(12).FontWeight(700).Shrink(0).
					TextColor(readableEditorColor(apiMethodColor(r.Method, p), p.sidebar))
			}
			ui.Text(c, strings.ToValidUTF8(r.ResolvedURL, "\uFFFD")).Font(apiMono()).FontSize(13).
				Basis(0).Grow(1).MinWidth(0).Selectable()
			a.responseCopy(c, "copy-url", "复制 URL", r.ResolvedURL, "已复制请求地址", p)
		})
		ui.Text(c, "发送前记录的请求快照，不含传输层补充或重定向后的报文。").FillWidth().MinWidth(0).FontSize(12).TextColor(p.muted)
		ui.Textf(c, "请求头 · %d", len(r.RequestHeaders)).Padding(4, 0, 0).FontWeight(650)
		responseHeaderTable(c, r.RequestHeaders, "实际请求头表格", "没有可显示的请求头", p)
		ui.Row(c.Key("snapshot-body-head")).FillWidth().MinHeight(32).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "请求 Body").FontWeight(650)
			if r.RequestBody != "" {
				ui.Spacer(c).Grow(1)
				a.responseCopy(c, "copy-request-body", "复制请求 Body 原文", r.RequestBody, "已复制请求 Body 原文", p)
			}
		})
		if r.RequestBody == "" {
			ui.Text(c, "没有请求 Body").TextColor(p.muted)
		} else {
			text := strings.ToValidUTF8(r.RequestBody, "\uFFFD")
			responseReadOnly(c, "request-body", "实际请求 Body 只读内容", &text, p).FillWidth().Height(86).Shrink(0)
		}
	})
}

func (a *App) responseCopy(c *ui.Context, key, label, text, success string, p apiPalette) {
	b := apiTextButton(c, key, label, p).Shrink(0)
	b.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconCopy).Size(13, 13)
			ui.Text(c, label).FontSize(12)
		})
	})
	if b.Clicked() {
		c.WriteClipboardThen(text, func(err error) {
			if err != nil {
				a.showToast("剪贴板写入失败，可选择文本手动复制。")
				return
			}
			a.showToast(success)
		})
	}
}

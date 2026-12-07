package workbench

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// Tokens from the original product's frontend/src/styles/global.css.
// The API page owns them: the shell and the other pages keep MyGo's theme.
const (
	apiSidebarWidth = 240 // Splitter default, min 210
	apiHeaderHeight = 44
	apiControl      = 32 // AntD --ant-control-height
	apiTreeRow      = 32
	apiTableHead    = 30
	apiTableRow     = 34
	apiTabHeight    = 38
	apiBreadcrumb   = 48
	apiHint         = 30
	apiStatusHeight = 26
	apiFontBody     = 13
	apiFontSmall    = 11
	apiFontMicro    = 10
	apiFontTable    = 12
)

type apiPalette struct {
	paper, sidebar, head, line, rowLine     ui.Color
	ink, muted, faint, code, placeholder    ui.Color
	primary, selected, badge                ui.Color
	success, warn, danger, put, patch, gray ui.Color
}

func apiColors(t *ui.Theme) apiPalette {
	if t.Dark {
		return apiPalette{
			paper: t.Background, sidebar: t.Surface, head: t.Surface,
			line: t.Border, rowLine: t.Border,
			ink: t.Text, muted: readableEditorColor(t.TextMuted, t.Background),
			faint: readableEditorColor(t.TextMuted, t.Background), code: t.Text,
			placeholder: readableEditorColor(t.TextMuted, t.Background),
			primary:     ui.RGB(88, 125, 241), selected: ui.RGB(38, 51, 79), badge: ui.RGB(38, 45, 56),
			success: ui.RGB(22, 162, 118), warn: ui.RGB(212, 154, 32), danger: ui.RGB(217, 77, 80),
			put: ui.RGB(75, 133, 212), patch: ui.RGB(151, 114, 203), gray: ui.RGB(120, 131, 155),
		}
	}
	return apiPalette{
		paper: ui.RGB(255, 255, 255), sidebar: ui.RGB(252, 252, 253), head: ui.RGB(249, 250, 251),
		line: ui.RGB(234, 236, 240), rowLine: ui.RGB(240, 241, 244),
		ink: ui.RGB(52, 64, 84), muted: ui.RGB(102, 112, 133), faint: ui.RGB(152, 162, 179),
		code: ui.RGB(71, 84, 103), placeholder: ui.RGB(183, 190, 201),
		primary: ui.RGB(88, 125, 241), selected: ui.RGB(235, 239, 253), badge: ui.RGB(242, 244, 247),
		success: ui.RGB(22, 162, 118), warn: ui.RGB(212, 154, 32), danger: ui.RGB(217, 77, 80),
		put: ui.RGB(75, 133, 212), patch: ui.RGB(151, 114, 203), gray: ui.RGB(120, 131, 155),
	}
}

// macOS supplies Menlo locally; Font falls back through the platform text system.
// blendColor mixes two colors, t running from 0 (from) to 1 (to).
func blendColor(from, to ui.Color, t float32) ui.Color {
	t = min(max(t, 0), 1)
	mix := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*t) }
	return ui.RGB(mix(from.R, to.R), mix(from.G, to.G), mix(from.B, to.B))
}

func apiMono() string { return "Menlo" }

// apiInput is a 32 DIP field: transparent until hover, white with a soft ring on focus.
func apiInput(e ui.Element, p apiPalette) ui.Element {
	e.Height(apiControl).FontSize(apiFontBody).Padding(4, 8).Radius(6).
		Background(ui.Transparent).Border(1, ui.Transparent).TextColor(p.ink).PlaceholderColor(p.placeholder)
	if e.Focused() {
		e.Background(p.paper).BorderColor(p.primary)
	} else if e.Hovered() {
		e.BorderColor(ui.RGB(208, 213, 221))
	}
	return e
}

// apiCellInput is the borderless field inside a table cell.
func apiCellInput(e ui.Element, p apiPalette) ui.Element {
	e.Height(apiTableRow).FontSize(apiFontTable).Padding(0, 10).Radius(0).
		Background(ui.Transparent).Border(1, ui.Transparent).TextColor(p.ink).PlaceholderColor(p.placeholder)
	if e.Focused() {
		e.BorderColor(p.primary).Background(p.paper)
	} else if e.Hovered() {
		e.BorderColor(p.rowLine)
	}
	return e
}

// apiButton is the default (secondary) button: white, 1px border, 32 DIP.
func apiButton(c *ui.Context, key, label string, p apiPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(apiControl).MinWidth(apiControl).
		Padding(4, 12).Radius(6).Background(p.paper).Border(1, ui.RGB(208, 213, 221)).
		TextColor(p.ink).FontSize(apiFontBody)
	if b.Pressed() {
		b.Background(p.badge).BorderColor(blendColor(p.primary, ui.RGB(0, 0, 0), .15)).
			TextColor(blendColor(p.primary, ui.RGB(0, 0, 0), .15))
	} else if b.Hovered() {
		b.BorderColor(p.primary).TextColor(p.primary)
	}
	return b
}

// apiPrimary is the filled action button.
func apiPrimary(c *ui.Context, key, label string, p apiPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(apiControl).MinWidth(apiControl).
		Padding(4, 14).Radius(6).Background(p.primary).Border(1, p.primary).
		TextColor(ui.RGB(255, 255, 255)).FontSize(apiFontBody)
	if b.Pressed() {
		b.Background(blendColor(p.primary, ui.RGB(0, 0, 0), .22)).
			BorderColor(blendColor(p.primary, ui.RGB(0, 0, 0), .22))
	} else if b.Hovered() {
		b.Background(ui.RGB(73, 107, 214))
	}
	return b
}

// apiTextButton is the light action, such as "格式化 JSON".
func apiTextButton(c *ui.Context, key, label string, p apiPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(apiControl).MinWidth(apiControl).
		Padding(4, 6).Radius(4).Background(ui.Transparent).Border(1, ui.Transparent).
		TextColor(p.primary).FontSize(apiFontTable)
	if b.Pressed() {
		b.Background(blendColor(p.selected, ui.RGB(0, 0, 0), .12))
	} else if b.Hovered() {
		b.Background(p.selected)
	}
	return b
}

func apiMethodColor(method string, p apiPalette) ui.Color {
	fg := p.gray
	switch strings.ToUpper(method) {
	case "GET":
		fg = p.success
	case "POST":
		fg = p.warn
	case "PUT":
		fg = p.put
	case "PATCH":
		fg = p.patch
	case "DELETE":
		fg = p.danger
	}
	return fg
}

// apiMethodBadge is the 10 point colored method label, min 34 DIP wide.
func apiMethodBadge(c *ui.Context, method string, selected bool) {
	p := apiColors(c.Theme())
	fg := apiMethodColor(method, p)
	if selected {
		fg = p.primary
	}
	ui.Text(c, method).SingleLine().Font(apiMono()).FontSize(apiFontMicro).FontWeight(700).
		MinWidth(34).TextColor(fg).Shrink(0)
}

// apiSelect is the plain 32 DIP dropdown: a value and a caret.
func apiSelect(c *ui.Context, key string, value *string, choices []string, label string, p apiPalette) ui.Element {
	return apiSelectTrigger(c, key, value, choices, label, p, false)
}

// apiMethodSelect shows the method in its own color, as the address bar does.
func apiMethodSelect(c *ui.Context, key string, value *string, choices []string, label string, p apiPalette) ui.Element {
	return apiSelectTrigger(c, key, value, choices, label, p, true)
}

func apiSelectTrigger(c *ui.Context, key string, value *string, choices []string, label string, p apiPalette, method bool) ui.Element {
	parts := ui.SelectBase(c.Key(key), value)
	trigger := apiInput(parts.Trigger, p).Label(label).Gap(4).Justify(ui.Start).AlignItems(ui.Center)
	trigger.Children(func() {
		fg := p.ink
		if method {
			fg = apiMethodColor(*value, p)
		}
		ui.Text(c, *value).SingleLine().FontSize(apiFontBody).FontWeight(600).TextColor(fg).
			Grow(1).MinWidth(0)
		ui.Icon(c, iconChevronDown).Size(12, 12).TextColor(p.faint).Shrink(0)
	})
	parts.Popup(func(panel ui.Element) {
		panel.Padding(4).Background(p.paper).Border(1, p.line).Radius(6).TextColor(p.ink)
		for _, option := range choices {
			item := parts.Item(option).Label(option).Height(30).Padding(4, 10).Radius(4)
			if item.Highlighted() {
				item.Background(p.selected)
			}
			item.Children(func() {
				fg := p.ink
				if option == *value {
					fg = p.primary
				}
				if method {
					fg = apiMethodColor(option, p)
				}
				ui.Text(c, option).FontSize(apiFontBody).TextColor(fg)
			})
		}
	})
	return trigger
}

// apiSwitch is the 36x20 track the original product draws. The page owns its
// accent, so it never borrows the shell theme's switch colour.
func apiSwitch(c *ui.Context, key, label string, on bool, p apiPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Role(ui.RoleSwitch).Width(36).Height(20).
		Radius(10).Padding(0, 2).AlignItems(ui.Center).BorderWidth(0)
	b.Background(p.primary)
	if !on {
		b.Background(p.gray)
	}
	if b.Pressed() {
		if on {
			b.Background(blendColor(p.primary, ui.RGB(0, 0, 0), .22))
		} else {
			b.Background(blendColor(p.gray, ui.RGB(0, 0, 0), .22))
		}
	} else if b.Hovered() {
		if on {
			b.Background(blendColor(p.primary, ui.RGB(0, 0, 0), .12))
		} else {
			b.Background(blendColor(p.gray, ui.RGB(0, 0, 0), .12))
		}
	}
	b.Children(func() {
		if on {
			ui.Spacer(c).Grow(1)
		}
		ui.Box(c).Size(16, 16).Radius(8).Background(ui.RGB(255, 255, 255)).Shrink(0)
		if !on {
			ui.Spacer(c).Grow(1)
		}
	})
	return b
}

// apiDanger is the filled action that removes something, in the page's red.
func apiDanger(c *ui.Context, key, label string, p apiPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(apiControl).MinWidth(apiControl).
		Padding(4, 14).Radius(6).Background(p.danger).Border(1, p.danger).
		TextColor(ui.RGB(255, 255, 255)).FontSize(apiFontBody)
	if b.Pressed() {
		b.Background(blendColor(p.danger, ui.RGB(0, 0, 0), .22)).
			BorderColor(blendColor(p.danger, ui.RGB(0, 0, 0), .22))
	} else if b.Hovered() {
		b.Background(blendColor(p.danger, ui.RGB(0, 0, 0), .12))
	}
	b.Children(func() { ui.Text(c, label).FontSize(apiFontBody).TextColor(ui.RGB(255, 255, 255)) })
	return b
}

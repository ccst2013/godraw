package workbench

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
)

// kvOptions describes one parameter table. Other pages keep the default look.
type kvOptions struct {
	Label     string
	Form      bool
	Files     bool
	Workbench bool // explicitly opt in to request-workbench styling and edit notices
	Changed   func()
	// Fill takes the container's width instead of scrolling sideways; the
	// request page keeps its own calculation for wide forms.
	Fill      bool
	ValueHint string // placeholder of the value cell, defaults to 参数值
	DescHint  string // placeholder of the description cell
}

// A placeholder's row/column identity is unchanged when it becomes a real row.
type kvKey struct {
	Table string
	Row   int
	Col   string
}

type kvEntryState struct {
	pending apifox.KV
}

var formTypes = []string{"string", "integer", "number", "boolean", "object", "array"}

func enabledCountText(rows []apifox.KV) string {
	n := 0
	for _, row := range rows {
		if row.Enabled {
			n++
		}
	}
	return fmt.Sprint(n)
}

func (a *App) kvEditor(c *ui.Context, rows *[]apifox.KV, opts kvOptions) {
	theme := c.Theme()
	// Only state is retained, never this pass's element or Context.
	box := ui.Column(c.Key("kv:" + opts.Label)).FillWidth().Shrink(0)
	state := ui.Local(box, "entry", func() kvEntryState { return kvEntryState{} })
	box.Children(func() {
		count := len(*rows)
		changed := false
		var pick, remove *apifox.KV
		notice := func() {}
		if opts.Workbench && opts.Changed != nil {
			notice = opts.Changed
		}
		if opts.Workbench {
			a.workbenchKVRows(c, rows, state, opts, notice, &changed, &pick, &remove)
		} else {
			// Shared editors retain MyGo's original table and sizing.
			cols := []ui.TableColumn{
				{Title: "", ID: "enabled", Width: 36},
				{Title: "名称", ID: "key", MinWidth: 120},
				{Title: "值", ID: "value", MinWidth: 120},
				{Title: "说明", ID: "desc", MinWidth: 100},
			}
			if opts.Form {
				cols = append(cols, ui.TableColumn{Title: "类型", ID: "type", Width: 108})
			}
			if opts.Files {
				cols = append(cols, ui.TableColumn{Title: "文件", ID: "file", Width: 150})
			}
			ui.Table(c.Key("kv-table:"+opts.Label), nil, cols, count+1, func(row, col int) {
				kv := &state.pending
				placeholder := row == count
				if !placeholder {
					kv = &(*rows)[row]
				}
				a.kvCell(c, kv, placeholder, row, col, opts, notice, &changed, &pick, &remove, rows)
			})
		}
		// Collection changes wait until all cells and their bindings are built.
		if state.pending.Key != "" || state.pending.Value != "" || state.pending.Desc != "" {
			pending := state.pending
			pending.Enabled = true
			if opts.Form {
				pending.Type = "string"
			}
			*rows = append(*rows, pending)
			state.pending = apifox.KV{}
			changed = true
		}
		if remove != nil {
			remove.File = nil
			changed = true
		}
		if pick != nil {
			index := -1
			for i := range *rows {
				if &(*rows)[i] == pick {
					index = i
					break
				}
			}
			a.chooseAttachment(a.attachmentRowResolver(rows, index), notice)
		}
		if changed && opts.Changed != nil {
			opts.Changed()
		}
		if err := kvNameError(*rows); err != "" {
			ui.Text(c, err).FontSize(12).TextColor(theme.Danger)
		}
	})
}

// Request-only rows remove the stock table's inner padding/skin. The outer
// request-content scroll owns vertical movement; this scroll owns wide forms.
func (a *App) workbenchKVRows(c *ui.Context, rows *[]apifox.KV, state *kvEntryState, opts kvOptions,
	notice func(), changed *bool, pick, remove **apifox.KV) {
	p := apiColors(c.Theme())
	least := float32(560)
	if opts.Form {
		least = 700
	}
	if opts.Files {
		least = 880
	}
	height := float32(apiTableHead + apiTableRow*(len(*rows)+1))
	label := opts.Label + " 参数表"
	if opts.Fill {
		// The table takes the room it is given: its columns give way instead of
		// asking for a sideways scrollbar.
		ui.Column(c.Key("kv-table:" + opts.Label)).FillWidth().MinWidth(0).Shrink(0).Height(height).
			Role(ui.RoleTable).Background(p.paper).Label(label).Children(func() {
			a.kvTableRows(c, rows, state, opts, notice, changed, pick, remove)
		})
		return
	}
	ui.ScrollHorizontal(c.Key("kv-table:" + opts.Label)).FillWidth().MinWidth(0).Shrink(0).
		Height(height).Label(label).Children(func() {
		windowWidth, _ := c.Size()
		x := apiContentX(c)
		contentWidth := max(least, windowWidth-railWidth-folderPaneWidth-2*x)
		ui.Column(c).Width(contentWidth).MinWidth(least).Shrink(0).Role(ui.RoleTable).
			Background(p.paper).Children(func() {
			a.kvTableRows(c, rows, state, opts, notice, changed, pick, remove)
		})
	})
}

// kvTableRows draws a parameter table's header and rows, filling whatever width
// the table was given.
func (a *App) kvTableRows(c *ui.Context, rows *[]apifox.KV, state *kvEntryState, opts kvOptions,
	notice func(), changed *bool, pick, remove **apifox.KV) {
	p := apiColors(c.Theme())
	buildRow := func(row int, header bool) {
		box := ui.Row(c.Key(row)).FillWidth().Shrink(0).Height(apiTableRow).AlignItems(ui.Stretch).
			Role(ui.RoleRow).BorderWidth(0, 0, 1, 0).BorderColor(p.rowLine)
		if header {
			box.Height(apiTableHead).Background(p.head).BorderColor(p.line).BorderWidth(1, 0, 1, 0)
		}
		box.Children(func() {
			cols := []int{0, 1, 2, 3, 6}
			if opts.Form {
				cols = []int{0, 1, 4, 2, 3, 6}
			}
			if opts.Files {
				cols = append(cols, 5)
			}
			for _, col := range cols {
				cell := ui.Column(c.Key(col)).Basis(0).Grow(1).MinWidth(0).Justify(ui.Center).Role(ui.RoleCell)
				switch col {
				case 0:
					cell.Grow(0).Basis(40).Width(40).Shrink(0)
				case 2:
					cell.Grow(1.4)
				case 4:
					cell.Grow(0).Basis(112).Width(112).Shrink(0)
				case 5:
					cell.Grow(0).Basis(180).Width(180).Shrink(0)
				case 6:
					cell.Grow(0).Basis(32).Width(32).Shrink(0)
				}
				cell.Children(func() {
					if header {
						// 参数名 sits above the checkbox column, as the original
						// product draws it, so the name column stays unlabelled.
						labels := []string{"参数名", "", "参数值", "说明", "类型", "文件", ""}
						cell.Role(ui.RoleColumnHeader)
						label := ui.Text(c, labels[col]).SingleLine().
							FontSize(apiFontSmall).FontWeight(500).TextColor(p.muted)
						if col > 0 {
							label.PaddingX(10)
						} else {
							label.PaddingX(4)
						}
						return
					}
					kv := &state.pending
					placeholder := row == len(*rows)
					if !placeholder {
						kv = &(*rows)[row]
					}
					a.kvCell(c, kv, placeholder, row, col, opts, notice, changed, pick, remove, rows)
				})
			}
		})
	}
	buildRow(-1, true)
	for row := 0; row <= len(*rows); row++ {
		buildRow(row, false)
	}
}

func (a *App) kvCell(c *ui.Context, kv *apifox.KV, placeholder bool, row, col int, opts kvOptions,
	notice func(), changed *bool, pick, remove **apifox.KV, rows *[]apifox.KV) {
	input := func(column string, value *string, hint string) {
		var field ui.Element
		if opts.Workbench {
			p := apiColors(c.Theme())
			field = apiCellInput(ui.TextInputBase(c.Key(kvKey{opts.Label, row, column}), value), p).
				FillWidth().MinWidth(44).Padding(0, 10).OnChange(notice)
		} else {
			field = ui.TextInput(c.Key(kvKey{opts.Label, row, column}), value)
		}
		field.Placeholder(hint)
		if column == "key" && placeholder {
			field.Label("新参数名")
		} else if opts.Workbench {
			field.Label(fmt.Sprintf("%s-%d-%s", opts.Label, row, column))
		}
	}
	valueHint, descHint := opts.ValueHint, opts.DescHint
	if valueHint == "" {
		valueHint = "参数值"
	}
	if descHint == "" {
		descHint = "说明"
	}
	if placeholder {
		switch col {
		case 0:
			// The empty row still shows an unticked box, as the original does.
			if opts.Workbench {
				p := apiColors(c.Theme())
				ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
					ui.Box(c).Size(14, 14).Radius(3).Border(1, p.rowLine)
				})
			}
		case 1:
			input("key", &kv.Key, "添加参数")
		case 2:
			input("value", &kv.Value, valueHint)
		case 3:
			input("desc", &kv.Desc, descHint)
		}
		return
	}
	switch col {
	case 0:
		if opts.Workbench {
			p := apiColors(c.Theme())
			check := ui.CheckboxBase(c.Key(kvKey{opts.Label, row, "on"}), &kv.Enabled).Width(40).Height(32).Center().
				Label(fmt.Sprintf("%s-%d-on", opts.Label, row)).OnChange(notice)
			check.Children(func() {
				// The mark sits in the middle of the checkbox column, as the
				// original product draws it, not against its left edge.
				ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					mark := ui.Box(c).Size(14, 14).Radius(3).Border(1, p.faint)
					if kv.Enabled {
						mark.Background(p.primary).BorderColor(p.primary).Children(func() {
							ui.Text(c, "✓").FontSize(9).TextColor(ui.RGB(255, 255, 255))
						})
					}
				})
			})
		} else {
			ui.Checkbox(c.Key(kvKey{opts.Label, row, "on"}), &kv.Enabled, "")
		}
	case 1:
		input("key", &kv.Key, "")
	case 2:
		input("value", &kv.Value, "")
	case 3:
		input("desc", &kv.Desc, "")
	case 4:
		if !opts.Form {
			return
		}
		current := kv.Type
		if current == "" {
			current = "string"
		}
		types := formTypes
		if opts.Files {
			types = append(append([]string(nil), formTypes...), "file")
		}
		if opts.Workbench {
			p := apiColors(c.Theme())
			apiSelect(c.Key(kvKey{opts.Label, row, "type"}), "form-type", &current, types, fmt.Sprintf("%s-%d-type", opts.Label, row), p).
				FillWidth().MinWidth(44).Height(apiTableRow).Radius(0).Padding(0, 10).
				FontSize(apiFontTable).Border(1, ui.Transparent).Background(ui.Transparent).OnChange(func() {
				kv.Type = current
				notice()
			})
		} else {
			ui.Select(c.Key(kvKey{opts.Label, row, "type"}), &current, types)
			if current != kv.Type && current != "" {
				kv.Type = current
				*changed = true
			}
		}
	case 5:
		if !opts.Files {
			return
		}
		if kv.File != nil {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "%s · %s", kv.File.Name, humanBytes(kv.File.Size)).SingleLine().FontSize(12).Grow(1).MinWidth(0)
				var button ui.Element
				if opts.Workbench {
					button = apiButton(c.Key(kvKey{opts.Label, row, "remove"}), "remove-file", "移除", apiColors(c.Theme())).
						Children(func() { ui.Text(c, "移除").FontSize(12) })
				} else {
					button = ui.Button(c.Key(kvKey{opts.Label, row, "remove"}), "移除")
				}
				if button.Clicked() {
					*remove = kv
				}
			})
			return
		}
		var button ui.Element
		if opts.Workbench {
			button = apiButton(c.Key(kvKey{opts.Label, row, "pick"}), "pick-file", "选择文件", apiColors(c.Theme())).
				Children(func() { ui.Text(c, "选择文件").FontSize(12) })
		} else {
			button = ui.Button(c.Key(kvKey{opts.Label, row, "pick"}), "选择文件")
		}
		if button.Clicked() {
			*pick = kv
		}
	case 6:
		// A click arrives after the table is built, so the row is removed here
		// rather than through a flag the next frame would drop.
		p := apiColors(c.Theme())
		trash := ui.ButtonBase(c.Key(kvKey{opts.Label, row, "delete"})).
			Label(fmt.Sprintf("删除 %s 第 %d 行", opts.Label, row+1)).
			Size(24, 24).Radius(4).Padding(0).Background(ui.Transparent).BorderWidth(0)
		if trash.Hovered() {
			trash.Background(p.badge)
		}
		trash.Children(func() { ui.Icon(c, iconTrash).Size(14, 14).TextColor(p.faint) })
		trash.OnClick(func() {
			if rows == nil || row >= len(*rows) {
				return
			}
			*rows = append((*rows)[:row], (*rows)[row+1:]...)
			notice()
		})
	}
}

func kvNameError(rows []apifox.KV) string {
	for _, kv := range rows {
		if kv.Enabled && strings.TrimSpace(kv.Key) == "" {
			return "参数名不能为空"
		}
	}
	return ""
}

// The resolver owns the slice field, not an element in its current backing array.
func (a *App) attachmentRowResolver(rows *[]apifox.KV, index int) func() *apifox.KV {
	projectID := a.project.ID
	return func() *apifox.KV {
		if a.project.ID != projectID || index < 0 || index >= len(*rows) {
			return nil
		}
		return &(*rows)[index]
	}
}

// chooseAttachment opens the system's file picker and stores a private copy,
// then hands the reference back on the UI thread.
func (a *App) chooseAttachment(resolve func() *apifox.KV, changed func()) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "选择要上传的文件",
			Filters: []mygo.FileFilter{{Name: "所有文件", Extensions: []string{"*"}}},
		})
		if err != nil {
			a.Update(func() { a.showToast(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		file, err := a.svc.ImportFormFileFromPath(paths[0])
		a.Update(func() {
			if err != nil {
				a.showToast(err.Error())
				return
			}
			// Resolve on the UI thread: appending rows may have replaced the slice backing array.
			if into := resolve(); into != nil {
				into.File = &file
				into.Type = "file"
				into.Enabled = true
				changed()
			}
		})
	}()
}

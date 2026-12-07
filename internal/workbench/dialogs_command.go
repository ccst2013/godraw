package workbench

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"godraw/internal/apifox"
	"godraw/internal/apifox/commandimport"
)

// commandDialog draws the curl/wget import: the command, its parse, and the
// request it would create.
func (a *App) commandDialog(c *ui.Context) {
	if !a.commandOpen {
		return
	}
	theme := c.Theme()
	ui.Modal(c, &a.commandOpen, func() {
		ui.Column(c).Width(760).Gap(theme.Space(2)).Children(func() {
			ui.Text(c, "从 curl / wget 导入").Bold()
			ui.Text(c, "只解析本地文本：不执行 shell，不读取命令引用的文件或变量，不自动发送。").FontSize(12).TextColor(theme.TextMuted)
			ui.Textf(c, "目标目录：%s", a.commandFolderPath()).FontSize(12).TextColor(theme.TextMuted)
			ui.TextArea(c.Key("command-text"), &a.commandText).MinHeight(200).
				Placeholder("curl 'https://api.example.com/users?page=1' -H 'Accept: application/json'")
			if a.commandErr != "" {
				ui.Text(c, a.commandErr).FontSize(12).TextColor(theme.Danger)
			}
			if a.commandPreview != nil {
				parsed := a.commandPreview
				ui.Textf(c, "%s %s", parsed.Request.Method, parsed.Request.URL).FontSize(12).Bold()
				ui.Textf(c, "Query %d · Headers %d · Cookies %d · 表单 %d · 超时 %d ms",
					len(parsed.Request.QueryParams), len(parsed.Request.Headers), len(parsed.Request.Cookies),
					len(parsed.Request.FormFields), parsed.Request.TimeoutMs).FontSize(12).TextColor(theme.TextMuted)
				for _, warning := range parsed.Warnings {
					ui.Text(c, "· "+warning).FontSize(11).TextColor(theme.TextMuted)
				}
			}
			ui.Row(c).Gap(theme.Space(2)).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.commandOpen, a.commandErr, a.commandPreview = false, "", nil
				}
				if ui.Button(c, "解析预览").Clicked() {
					a.previewCommand()
				}
				if ui.PrimaryButton(c, "保存").Clicked() {
					a.saveCommand()
				}
			})
		})
	})
}

// openCommandImport starts an import into the chosen folder.
func (a *App) openCommandImport() {
	folder := a.selectedFolder()
	if folder == nil {
		a.showToast("先选择一个目录")
		return
	}
	a.openCommandImportFor(folder.ID)
}

// openCommandImportFor starts an import into one folder, from its row menu.
func (a *App) openCommandImportFor(folderID string) {
	if _, ok := a.folderByID(folderID); !ok {
		a.showToast("目录已不存在")
		return
	}
	a.folder = folderID
	a.commandOpen, a.commandFolder = true, folderID
	a.commandText, a.commandErr, a.commandPreview = "", "", nil
}

func (a *App) commandFolderPath() string {
	if a.commandFolder == "" {
		return "根目录"
	}
	return apifox.FolderPath(a.project.Folders, a.commandFolder)
}

// previewCommand parses the command without creating anything.
func (a *App) previewCommand() {
	if a.commandText == "" {
		a.commandErr = "请先粘贴一条 curl 或 wget 命令"
		a.commandPreview = nil
		return
	}
	parsed, err := commandimport.Parse(a.commandText)
	if err != nil {
		a.commandErr = err.Error()
		a.commandPreview = nil
		return
	}
	a.commandErr = ""
	a.commandPreview = &parsed
}

// saveCommand creates the request the previewed command defines.
func (a *App) saveCommand() {
	if a.commandPreview == nil {
		a.previewCommand()
		if a.commandPreview == nil {
			return
		}
	}
	var folder *apifox.Folder
	for i := range a.project.Folders {
		if a.project.Folders[i].ID == a.commandFolder {
			folder = &a.project.Folders[i]
			break
		}
	}
	if folder == nil {
		a.commandErr = "目录已不存在，请重新选择"
		return
	}
	id, err := apifox.NewID()
	if err != nil {
		a.commandErr = "无法生成接口标识"
		return
	}
	request := a.commandPreview.Request
	request.ID = id
	request.Name = requestName(*folder, request.Name)
	folder.Requests = append(folder.Requests, request)
	a.requestSave()
	a.openRequest(folder.ID, id)
	a.commandOpen, a.commandErr, a.commandPreview = false, "", nil
	a.showToast(fmt.Sprintf("已导入 %s", request.Name))
}

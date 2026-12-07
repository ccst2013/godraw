# 接口编辑 · 权威上下文

## 已核对源码

| 内容 | 依据 |
|---|---|
| Go / MyGo版本 | `go.mod:8`，v0.10.0 |
| 目录272DIP、打开标签、请求响应上下Split | `internal/workbench/page_apis.go:8`、`:26` |
| 方法 / URL、发送取消与保存、名称 / 路径 | `internal/workbench/request_editor.go:34`、`:72` |
| Params / Headers / Cookies / Body / Auth | `internal/workbench/request_editor.go:90` |
| Body与Auth选项 | `internal/workbench/request_editor.go:9`、`:115`、`:146` |
| 参数连续录入、启用状态、表单类型和附件 | `internal/workbench/kv_editor.go:34` |
| 发送前保存、发送结果与取消 | `internal/workbench/tabs.go:107` |
| 响应正文 / 头 / 实际请求 | `internal/workbench/response_panel.go:10` |
| URL、变量、JSON、Cookie等校验 | `internal/apifox/request_builder.go` |
| 目录创建 / 搜索 / 标签 / 发送验收 | `internal/workbench/page_apis_test.go` |
| 品牌图形与共用外壳 | `internal/workbench/icons.go`、`shell.go` |

本轮只读取源码，不修改Go。64个原生文件SHA-256基线位于session scratch `api-editor-native-baseline.json`；交付前复核，保持已有项目库等改动不变。

## 公开参照（已查看实际截图）

1. **Postman 官方请求基础文档**：https://learning.postman.com/docs/use/send-requests/create-requests/request-basics/ 。官方图片 https://assets.postman.com/postman-docs/v12/echo-request.png 。实际图为 method / URL / Send、请求页签和Query参数表，未展示完整响应区；不能把未展示部分当作截图证据。借稳定请求栏与参数列对齐，不借Docs、Scripts、分享或协作功能。
2. **VS Code 官方界面文档**：https://code.visualstudio.com/docs/editing/getting-started/userinterface 。图片 https://code.visualstudio.com/assets/docs/editing/userinterface/hero.png 。实际显示活动栏、主侧栏、编辑组与底部Panel，借编辑容量与输出区分工；不是HTTP客户端，不复制代码工具功能。

两张图片下载到session scratch `api-editor-postman-reference.png`、`api-editor-vscode-reference.png`，在 `api-editor-references.html` 查看并截图。

HTTPie和Insomnia官方页已核实可访问，但没有获取可用编辑器图；不将其作为已亲眼看过的视觉依据。`ref_board.py`因缺Python Playwright未成功，未安装依赖。采用现有BrowserPreview与浏览器截图核对素材。

## huashu检查与样张

- learn / ledger为空；capabilities为T0，node可用，Python Playwright缺失。
- 技能目录不是git克隆，跳过版本检查，不升级技能。
- 秒数S=25：Web20种 → 第6项Bold Big-Type；east12种 → 第2项Song Block-Print。已查看样张图片 `web/06-bold-big-type.jpg`、`east/02-song-block-print.jpg`。
- 样张是海报 / 刻本，不适合完整搬入桌面工具；只探索字级对位与信息界栏，降低视觉还原，备选卡会写明降级，不宣称≥70%风格还原。

## MyGo可用表达

核对当前模块 docs/ui/split.md、table.md：
- 上下 / 左右请求响应：`SplitVerticalPercent` / `SplitPercent`，分隔条可拖和键盘调整。
- 编辑主场＋响应台：原生Column / Row、可收起面板、Split；折叠只改视图，不加后端功能。
- 参数列：Table + 原生TextInput / Checkbox / Select，稳定Key避免编辑丢失。
- 标签与菜单：TabsBase / Tabs、PopoverMenuButton；不自建焦点系统。
- JSON / 文本：现有TextArea，响应ReadOnly；原型不引入Monaco、第三方高亮或JSON树。
- 错误 / 空态 / 模拟发送：Text / Modal / Button / Spinner，原生实施待选择后再规划。

## 设计边界

示例和响应为 `spec.md` 固定演示数据。未读取 `~/Library/Application Support/godraw-workbench`，未控制当前运行应用，未发送HTTP或打开白板。截图只在session scratch，独立原型不依赖这些图片运行。

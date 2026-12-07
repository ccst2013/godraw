# Mock 工作台 · 权威上下文

## 任务
重设计 godraw 工作台的「本地 Mock」页（`internal/workbench/page_mock.go`），参考 apifox-wails 的 MockWorkspace，要求美观简洁。流程走 huashu-design：三方向初稿 → 用户选定 → MyGo 原生实现。

## 现状（godraw，2026-12-02）
- 原生控件堆叠：20px Bold 标题 + Badge + 端口输入 + 启动/停止/保存按钮挤一行；左栏 240 宽普通按钮列表（「+ 路由」「删除」）；右侧 Checkbox/Select/NumberInput/TextArea 默认皮肤；试请求结果是一行截断文本。
- 模型有 `Name` 字段但 UI 没有编辑入口；`MockStatus.Requests`（已处理请求数）与 `LastError` 没有展示；`GenerateExample`（JSON Schema → 示例响应）服务已实现但 UI 未接。
- 删除路由无确认。

## 服务能力（internal/apifox/mock.go，已核实）
- `MockConfig{Port, Routes}`；`MockRoute{ID, Name, Enabled, Method, Path, StatusCode, ContentType, Body, Headers []KV, DelayMs}`。
- `MockService`: `GetConfig / SaveConfig / Start(port) / Stop / Status / GenerateExample(schemaJSON)`。
- `MockStatus{Running, URL, Port, Requests, LastError}`。
- 路径参数 `{id}` 试请求时以 1 代入；端口 0 自动分配；保存实时生效，改端口需重启。

## 原产品参考（apifox-wails，本地代码已读）
`frontend/src/features/mock/MockWorkspace.tsx`（607 行）+ `mock.css`（273 行）。结构：
1. 页头：eyebrow「LOCAL DEVELOPMENT」10px/字距1 + h1 19/600「Mock 工作台」+ 副题 12 `#98a2b3`；右侧状态 Badge（服务运行中/已停止）。
2. 工具条：监听端口 InputNumber 90 宽 +「0 = 自动」+ 启动/停止（primary 带图标）+ 保存配置 + 刷新状态 + 右侧保存状态 11px（dirty `#b88212`）。
3. 地址条：`#f9fafb` 底、上下 1px `#eaecf0`；URL code 12 mono `#587df1` + 复制按钮 + 「已处理 N 个请求」+ 右侧提示「保存会实时更新路由；更改端口需重启」。
4. 布局：左 230（≤1180 时 205）`#fcfcfd` 右边框 + 右详情。
5. 路由列表：头 44 高「路由 N」+ 新建图标；条目 padding 12/14：MethodBadge + 名称 12 + 状态码 10 `#16a276`（停用灰字），第二行 path code 11 mono `#98a2b3` 缩进 40；hover `#f2f4f7`、选中 `#ebeffd`。
6. 详情：padding 20/24；「响应定义」14/600 +「配置固定响应，不执行脚本」；右侧 Switch 启用 + 删除（danger text，弹确认）。
7. 表单 grid 两列 gap 16/20 max-width 950：名称/方法；路径整行（small 提示支持 /users/{id}）；状态码/延迟；Content-Type 整行。标签 12 `#667085` 在上。
8. 响应体 mono 12 行高 1.8，minRows 8；自定义响应头 KV 表；Collapse「从 JSON Schema 生成响应示例」。
9. 「保存并试请求」+ 提示「使用 Go 客户端，路径参数以 1 代入」；结果区：上边框 + 标题 + 状态码 Tag（绿/红）+ 耗时·大小 + URL mono 11 + 代码视图。
10. 空态：Empty +「创建第一个 Mock 路由」+ primary 新建路由。

## Token（原产品 global.css，与接口页同源）
`:root` 13px；primary `#587df1`、selected `#ebeffd`、border `#eaecf0`、head `#f9fafb`、sidebar `#fcfcfd`、muted `#667085`、faint `#98a2b3`、ink `#344054`；方法色 GET `#16a276` POST `#d49a20` PUT `#4b85d4` PATCH `#9772cb` DELETE `#df6568`；mono Menlo。

## 外壳与实现约束
- godraw 外壳保留：46 DIP 工具条 + 56 DIP 导航栏；页面只拥有自己的 token，不 SetTheme 全局。
- MyGo v0.10.0；已有组件 `api_style.go`（apiInput/apiButton/apiPrimary/apiSelect/apiSwitch/apiDanger/kvEditor Fill 模式）。
- 现有测试锚点：`本地 Mock`、`+ 路由`、`启动服务`、`保存并试请求`、`停止服务`、`Mock页面`、`Mock编辑区`；行为断言 mockResp 含 200/pong、坏端口报错。实现时可更新测试但保留行为覆盖。
- 危险操作（删除路由）需确认弹窗（与本项目环境页一致）。
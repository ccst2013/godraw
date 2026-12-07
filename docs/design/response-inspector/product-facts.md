# 响应区 · 来源核验

## 本地 apifox-wails（主要参照）

参考的是用户提供的本地工程，不是 Apifox 在线服务。该副本的 `frontend/package.json` 声明前端版本 `0.2.10`；目录未提供 Git 提交号。未启动或修改原应用。

| 证据 | 核实结果 |
|---|---|
| `frontend/src/features/requests/ResponsePanel.tsx:99–174` | 响应分为 Body、响应头和实际请求。响应头显示名称数；实际请求分方法／解析后 URL、请求头、请求 Body。 |
| `frontend/src/components/CodeView.tsx:37–84` | JSON 视图格式化并着色，解析失败回退原文。行号不属于正文，复制使用原始值。该实现调用 `JSON.parse` / `JSON.stringify`，本次稿只借展示方式，不照搬会改写数字或重复键的格式化方式。 |
| `frontend/src/styles/global.css:741–884` | 38px 响应标题、名称列 30%、长值换行、浅色表头和代码工具栏。 |

用原版组件、样式和既有前端依赖渲染本轮离线夹具，仅替换 Workspace 的页签状态接口。[Body](refs/shots/reference-apifox-body.png) · [响应头](refs/shots/reference-apifox-headers.png) · [实际请求](refs/shots/reference-apifox-request.png)。这些是组件渲染图，不是运行中的原应用截图。

## Chrome DevTools（次要参照）

核对 [Chrome 官方网络功能参考](https://developer.chrome.com/docs/devtools/network/reference)，并归档其[标头页截图](refs/devtools-headers.png)。只借用将报文按概要、响应头、请求头分组的阅读方法。不移植 DevTools 的数据采集、功能、品牌或界面外壳。`ref_board.py` 需要本机缺少的 Python Playwright；此处用官方图和本地浏览器渲染代替。

## Godraw（实现边界）

- `internal/workbench/response_panel.go:13–65`：当前三视图共用只读文本区；保留工作台外壳和请求／响应的分隔条。
- `internal/apifox/service.go:88–103, 139–199`：发送前生成解析 URL / 方法 / 请求头 / Body 快照；响应头以名称映射聚合值。未采集网络报文、传输层附加头与重定向链。
- 本轮原型只演示已有数据如何呈现。不扩大响应大小限制，不改变发送、保存或取消的实际行为。

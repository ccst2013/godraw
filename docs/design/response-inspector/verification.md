# 接口响应区 · 原型验收

**状态：已按方向二实现原生响应区。** 三套离线原型作为设计记录保留，见下方验收说明。

## 已验证

- 三版分别切换或展开 Body、响应头、实际请求。横排与左栏支持方向键；分段版可同时打开三个区块。
- JSON 视图保留大整数、小数尾零、重复键和转义。Text 显示原文，非 JSON 或解析失败保留原文。验证了长文本退化和正文换行开关。
- 响应头的 `Link` 长值完整显示。实际请求读独立的发送前快照，不取编辑器草稿。构建失败不补造快照。
- 验证了未发送、等待、已取消、连接失败、构建失败、空 Body、纯文本、无效 JSON 和 HTTP 422；正常 JSON 是默认样例。HTTP 422 的 Body 可读。
- 用剪贴板测试替身核对了响应原文、URL 与请求 Body 的复制参数，以及拒绝后的提示。未读写系统剪贴板。
- Chromium 在 1440×900、1024×680、375×812 运行。三版的完整 URL 和长 Header 均可换行，页面无横向溢出。无浏览器控制台错误，无 HTTP 请求。

## 截图与入口

- [三套可交互原型及各视图截图](design-demos/index.html)；[六格候选截图](refs/shots/thumbs.png)。
- `refs/shots/dir-{1,2,3}-*.png` 是浏览器原型截图；`reference-apifox-*.png` 是原版组件的离线夹具渲染，均非原生窗口截图。
- 375×812 仅验证 Web 原型退化，不表示 Godraw 支持原生移动端。MyGo 窗口测试留到选型后。花叔的 Python `design_lint check/compare` 因缺少 Python Playwright 跳过；使用现有 Node Playwright、Chromium 和截图对照代替。

## 本机复现

从 Godraw 仓库根目录运行。使用本机已有 Playwright 与 Chrome，不安装依赖：

```bash
base=docs/design/response-inspector/design-demos
node "$base/build.mjs"
PLAYWRIGHT_PACKAGE=/Users/alsc/source/apifox-wails/frontend/node_modules/playwright \
CHROME_PATH='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' \
node "$base/verify.mjs"
```

## 方向二 · 原生验收

- 宽窗使用 151 DIP 左栏；窗口宽度不超过 1100 DIP 时使用 38 DIP 横排页签。两种布局均支持键盘切换，调整宽度保留当前视图。
- Body 支持 JSON 缩进、语法着色、行号、Text 和原文复制。JSON 排版保留大整数、重复键、小数尾零和转义。超出富文本预览预算时，用只读纯文本显示，不截短复制内容。
- 响应头按名称／值分列。长值可换行、选择。实际请求分段显示发送前记录的 URL、方法、请求头和 Body；无快照时不使用草稿补齐。
- Tester 验证了 1440×900 与 1024×680、键盘切换、长值换行、只读、原文复制、HTTP 422、构建失败和等待态。全量 Go 测试、无 CGO 测试、workbench/apifox 竞态检测和 MyGo vet 均通过。
- 已编译 `build/godraw`（macOS arm64、MyGo v0.10.0）。未重启现有实例，未做系统窗口端到端测试。

Tester 渲染：[宽窗 Body](refs/shots/native-response-body-1440.png) · [宽窗响应头](refs/shots/native-response-headers-1440.png) · [宽窗实际请求](refs/shots/native-response-request-1440.png) · [窄窗 Body](refs/shots/native-response-body-1024.png) · [窄窗实际请求](refs/shots/native-response-request-1024.png)。

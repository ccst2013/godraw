# 项目库方向 · MyGo 原生验收

## 结果与授权

用户选择原话为“项目库方向”，随后在独立 MyGo 实施计划交付后回复“继续”。本次已按该计划完成项目管理原生实现和相关回归，不再停留在 HTML 原型阶段。

- 项目库卡片网格已替代通栏项目行；单项目限定宽度，多项目自动换列。
- 标题 / 新建、搜索 / 计数固定，项目网格独立滚动。
- 当前状态、名称、接口 / 环境 / 场景规模、更新时间与进入按钮分层。
- 管理菜单包含重命名和删除保护；名称校验仍由现有 Go 服务执行。
- 当前项目进入接口页保留草稿与标签；切到其他项目先保存当前快照，失败不切页。
- 列表读取失败保留当前数据与草稿；新建成功后列表重试不会再次新建。
- 菜单、表单、Escape、Tab 和过滤后焦点经过回归与原生补充验收。

## 修改范围

仅修改以下项目管理相关源码 / 测试：

- `internal/workbench/page_projects.go`
- `internal/workbench/app.go` 中项目页持久状态和切换忙碌保护
- `internal/workbench/state.go` 中项目列表重载反馈与切换期间保存保护
- `internal/workbench/page_projects_test.go`
- `internal/workbench/layout_test.go`

说明同步到 `docs/workbench.md` 与本设计目录。未改后端服务 / 数据结构、依赖、主入口、外壳或其他页面源码。

执行前后 SHA-256 比较一致的文件：`shell.go`、`page_apis.go`、`page_environments.go`、`page_scenarios.go`、`page_mock.go`（均在 `internal/workbench/`），以及 `go.mod`、`go.sum`、`main.go`。这证明本轮保留之前已有未提交改动，不将原有改动算为本轮变更。

## 已运行检查

| 检查 | 结果 |
|---|---|
| `go test ./...` | 通过；542 个测试通过事件，243 个顶层测试，无失败 |
| `go test -race ./internal/workbench` | 通过；58 个测试通过事件，48 个顶层测试，无失败 |
| `CGO_ENABLED=0 go test ./...` | 通过；542 个测试通过事件，无失败 |
| `go tool mygo vet .` | 通过，无错误 |
| 项目页 / 方向 A 针对性回归 | 32 个通过事件 |
| 正式 `go build -tags mygo_nodownload` | 通过，输出仅在 scratch |
| 原生自动化第一组 | 36 项检查通过，四组尺寸 / 主题 |
| 最终原生补充组 | 8 项通过，含最终尺寸截图与激活后的键盘 / 焦点 |
| `git diff --check` | 通过；未跟踪源码另外经过 gofmt 和编译 / 测试 |
| 范围核验 | 8 个不在改动范围的文件哈希未变化 |

测试事件包含子测试，不能把 542 称为新增测试或互不重复的功能数量。原生两组有重复的尺寸核对，不声称 44 项是全部独立检查。

覆盖单项目、六项目、30 项长列表、当前 / 普通项目、空结果与清除、80 字符名称、零规模、创建不切当前、重复提交保护、名称错误、重命名目标、当前 / 最后项目删除保护、删除确认、保存失败、读取重试、切换失败、最新快照保存、返回后选择身份、菜单键盘与对话框焦点。

## 原生验证隔离与截图来源

- 使用仓库现有 `e2e` 标签与 MyGo automation 私有 Unix socket，未安装或升级依赖。
- 原生截图 harness 与演示夹具只放 session scratch，并通过 Go `-overlay` 加载。仓库与正式构建没有截图用调试入口。
- 原生进程使用新的 `HOME` 和 `GODRAW_WORKBENCH_DATA_DIR`，隔离工作台项目、窗口偏好和最近文件；客户端使用独立 session。
- 正式应用也单独构建成功。harness 使用当前 App.View / shell / 页面代码，额外能力只有演示数据、尺寸 / 主题与场景切换。
- 六项目名称和规模来自 `spec.md` 的同一演示数据集；不是实际项目统计。没有发送 HTTP 请求、运行场景或启动 Mock。
- 截图来自实际运行的 MyGo native 窗口内容帧，不是 HTML，也不是 Tester 图像。MyGo capture 是内容帧的内存栅格化，不等于系统桌面 / GPU 合成截图。
- 最终窗口内容 DIP 为 1440×900 / 1024×680；系统标题栏不在 capture 中。最终设备像素 / DIP 为 1，PNG 尺寸与 DIP 一致；较早 2×截图不作为最终凭据。
- 激活后的菜单 Enter / Escape、表单自动焦点与 Escape 关闭实测通过。早期后台焦点与父网格键盘冲突已诊断；最终用子控件焦点时让出网格键盘处理修正并复测，不把失败项伪装成通过。
- 每个本任务启动的验证实例都用其私有菜单正常退出并确认 exitCode=0。未重启、停止或注入用户既有应用，也未操作真实白板文档 / 项目数据。

## 最终真实截图

截图只留在本会话 scratch：
`/Users/alsc/.aie-desktop/scratch/d2b16e0b-505d-4882-bd89-808cc2c0f5e9/`。

| 文件 | 内容 | SHA-256 |
|---|---|---|
| `native-library-1440x900-light.png` | 六项目浅色 | `0b606b588d87169f275e19d640219323784652de628f02070ed14d3cac7abd7a` |
| `native-library-1440x900-dark.png` | 六项目深色 | `8493f23e1d5ac2056ff570fb52c8dccc5900ead2a73af1ca973bf67cdb26a741` |
| `native-library-1024x680-light.png` | 紧凑桌面浅色 | `0dcf9c52d61fd1e121099ca0e324f3070521e0fcbc6c05b262be3fc19642df3a` |
| `native-library-1024x680-dark.png` | 紧凑桌面深色 | `4bd9482b030b23e647ebc8caff17034c544e0f34ec0efa2500a2914d6c3be4f8` |
| `native-library-single-1440x900-light.png` | 单项目限宽 | `1e4934a9cb4108d78eed14b491bbc4eeb7f85ed5a68ec6d481f4fd9ae4024698` |
| `native-library-name-error.png` | 名称错误保留表单 | `b90208d83fdbc3576b83b7334fee2a7e0c9d273afbe72eeba3320a5db2a7cc8c` |
| `native-library-delete-confirm.png` | 删除确认 | `e342a030a16a1ebb9397a019e0b000573e2c4fbd45acc5030a5982a701ed9d02` |

还包括每种尺寸 / 主题的单项目截图、`native-library-search-empty.png`、`native-library-menu-current.png`、`native-library-read-error.png`、`native-library-save-error.png`、`native-library-long-list.png`、`native-library-new-dialog-dark.png`。读取 / 保存失败截图由隔离夹具注入展示状态；真实文件故障 / 重试因果由临时目录 Go 测试验证，不混为原生磁盘故障注入。

最终核对页 `native-library-proof.html` 已在内置 Browser 检查首屏与完整页面截图。原型文件保持原样，不以修改原型来掩盖原生差异。

## 与选定 HTML 的必要差异

| 项目 | 原生处理与原因 |
|---|---|
| 外壳 | 沿用已有 46 DIP 顶栏、56 DIP 导航及原生系统主题，不重新设计外壳 |
| 卡片高度 | GridView 行高 272 DIP，内层卡片扣除 2 DIP 选择边框约 268 DIP；避免长名称 / 控件裁切 |
| 长项目名 | 单行省略，完整名称保留在 Tooltip / 重命名输入；不让名称把操作挤出卡片 |
| 间距 | GridView 局部主题间距为 20 / 16 DIP，卡片内部仍沿用原主题；不改全局主题 |
| 搜索 | v0.10.0 SearchField 内部 editor 只有行高，改用官方 `TextInput.Search()` 得到真实 44 DIP 输入热区，保留搜索语义与 Escape 清除 |
| 主按钮 | 使用官方 ButtonBase 承载原生输入 / 焦点，项目页局部颜色保证深色白字可读；不改全局 Accent |
| 图形与阴影 | 使用仓库既有线性图形，保留 MyGo 原生边框 / 选择环，不复制 CSS 阴影或引入 HTML 图形依赖 |
| 更新时间 | 保留既有 `shortTime` 的完整日期时间；HTML 演示为本地格式，原生不在本任务更改全局时间格式 |
| 原型场景条 | 不进入产品；原生内容铺满外壳剩余高度 |

基于库内 LightTheme / DarkTheme 色值的计算：次级文字在普通背景约 6.14 / 8.22:1，在当前卡片约 5.42 / 7.40:1；当前状态文字约 10.95 / 9.78:1。项目页主按钮深色用 AccentPressed，白字约 5.17:1（普通 / hover / pressed 均达到 4.5:1）。这些是固定主题配色计算，不是屏幕逐像素 OCR 测量；自定义系统 Accent 的所有组合不在本次验证范围内。

## 复核与限制

一次 code-reviewer 复核指出“dirty 过期导致最新草稿未保存”和“直接打开后返回时选择索引未重映射”两项，已最小修正并补回归。原生验收另发现搜索内部热区和父网格消费子菜单 Enter 两项，已修正且复测。未开展重复或宽泛复核。

- 仅在本机 macOS 验证；Windows / Linux 打包、GPU 合成、系统文件选择器和移动端未验收。
- 白板关系通过已有外壳回调 / 测试确认，原生 harness 不打开用户白板文档。
- huashu Python Playwright 检查仍缺依赖；本次没有安装，历史原型的跳过状态仍保留，不声称其通过。
- 截图与验证二进制在 session scratch，随会话清理；仓库保存源码、计划和验收结论。
- 用户运行中的旧实例未重启，不会自动显示这次新代码；本次交付是源码与成功构建 / 隔离验证，不声称已替换正在运行的应用。

## 报告交付限制

`RenderHtmlReport` 返回 `Invalid report identity or revision.`，未生成本轮 HTML 报告；已停止重试，不以脚本或其他渲染器绕过。原生源码、检查结果、截图与本验收记录已完成，内置 Browser 的截图核对页仍可查看。

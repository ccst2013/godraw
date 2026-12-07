# 请求工作台 · 原生实施与验收

## 结果与授权

用户先选 **“请求工作台”**，再对实施计划明确回答 **“按计划实施”**。记录见 `direction-approved.md`。已将最新参考稿的请求配置与上下工作结构落实到MyGo v0.10.0原生界面，不增加HTML运行时或依赖。

- 请求名称/路径/保存状态、方法/URL/发送栏分层，接口标签与响应区基线清楚。
- Params / Body / Headers / Cookies / Auth顺序，细下划线、配置点及启用数量。
- 每请求Query/Path单表切换，浅表头、细横线、连续输入和禁用状态。
- 五Body水平单选、JSON/Text正文、Content-Type/UTF-8、JSON格式化；失败保留原文，数字/重复键/转义/变量字符串不重写。
- 响应状态/耗时/大小与正文/响应头/实际请求三视图。仍使用真实服务结果，不加入演示工具条。
- 保留项目库、46/56/272 DIP外壳、独立白板与其他页面。

原生截图入口：`design-demos/native.html`。该页照片来自隔离原生窗口，不是HTML原型。200响应与示例数据是测试夹具，未执行真实业务请求。

## 实际源码范围

| 文件 | 改动 |
|---|---|
| `internal/workbench/request_editor.go` | 原生布局、页签映射、二级参数页、Body单选、格式化和局部可读色 |
| `internal/workbench/kv_editor.go` | 请求页显式启用的新表格、持久占位状态、输入dirty通知、附件当前行解析 |
| `internal/workbench/page_apis.go` | 接口标签层级、可访问关闭按钮、上下Split稳定Key |
| `internal/workbench/response_panel.go` | 响应层级、只读三视图与错误/空态 |
| `internal/workbench/tabs.go` | 每请求视图状态、错误定位；关闭保留完整草稿与活动接口 |
| `internal/workbench/app.go` | 默认请求占比55%→64%，保证1024×680实际内容可见 |
| `internal/workbench/request_editor_test.go` | 新增行为、格式化、焦点、关闭重开、对比度、附件扩容测试 |
| `internal/workbench/layout_test.go` | 实际控件热区、首行/正文可见性、固定请求栏与原有各页回归 |

没有编辑 `internal/apifox`、其他页面、`shell.go`、依赖、`main.go`。fixer完成主干，父级编译/测试并修复具体缺陷；仅一次code-reviewer只读复核。

## 最终命令与结果

以下命令均由父级实际执行，使用现有依赖且GOPROXY/GOSUMDB关闭；测试使用临时目录与本机httptest，不读取用户项目。

| 检查 | 结果 | scratch证据 |
|---|---|---|
| `go test -json ./...` | 291个顶层测试通过，含子测试607条通过事件，0失败 | `native-api-full-tests.jsonl` |
| `CGO_ENABLED=0 go test -json ./...` | 291个顶层测试，607条通过事件，0失败 | `native-api-nocgo-tests.jsonl` |
| `go test -race -json ./internal/workbench` | 63个顶层测试，90条通过事件，0失败 | `native-api-race-tests.jsonl` |
| `go tool mygo vet .` | 通过 | `native-api-vet.log` |
| 生产 `go build` | 通过；二进制留scratch，不覆盖现有运行版本 | `native-api-production-build.log` |
| e2e+overlay验证构建 | 通过；夹具/菜单/入口不进产品源码 | `native-api-overlay-build.log` |
| 原生自动化 | 125条断言，8组尺寸/主题/页面 | `native-api-verification.json` |
| 原生补测 | 13条断言通过 | `native-api-supplement.json` |

数量是断言/子测试/尺寸覆盖，不代表新增独立功能。最终汇总与源码哈希见scratch `native-api-delivery-summary.json`。

## 已验证行为

- 方法/URL/名称/鉴权编辑触发dirty；视图切换不触发dirty。
- 五参数表连续占位行提升、稳定焦点、字段编辑、禁用不自动启用。
- 页签原常量语义不变；一级/二级方向键，独立请求视图与草稿保留。
- JSON格式化无效/空/已格式化文本不错误覆盖或标dirty；大整数、指数、重复键、负零、转义、变量保留。
- 保存失败保留/重试、发送前失败阻断、发送取消与原有服务回归。
- 响应只读、响应头排序、空态、错误/取消；原生实际JSON格式化成功/失败与Body键盘单选。
- 保存/关闭/重开/再保存保留URL/名称/Body；关闭前面的标签不跳到另一个接口。
- 原生无障碍树包含44 DIP关闭按钮，Enter关闭指定标签，目录重开保留已保存正文。
- 附件回调按slice字段和索引重新定位，不持有旧数组元素指针；扩容、行不存在及项目切换的解析测试通过。
- 两尺寸×浅深色：输入/按钮/页签/单选热区≥44 DIP；请求/响应不重叠；首行参数44 DIP可见；1024×680正文首屏约66.5 DIP可见。
- 长参数滚动请求栏固定；原生Split拖拽和方向键调整通过。
- 局部状态文字颜色按背景对比调整，标准浅深主题的状态/强调/按钮候选颜色组合≥4.5:1；不修改全局主题。

## 实拍和隔离

所有PNG、日志、夹具位于本会话scratch：
`/Users/alsc/.aie-desktop/scratch/d2b16e0b-505d-4882-bd89-808cc2c0f5e9/`。

八张主实拍：`native-api-params|body-1440x900|1024x680-light|dark.png`。另有headers/cookies/auth/empty/error/cancelled/save-error/invalid-json/long状态。已查看实际截图及完整内容，非仅DOM判断。

验证使用Go overlay替换main并注入scratch fixture、独立HOME与`GODRAW_WORKBENCH_DATA_DIR`、私有`api.sock`。没有向产品源码加入调试入口。三个本轮验证进程均通过其菜单正常退出，Bash任务退出码0；未停止用户进程，未重启正常godraw。

## 修正经过

1. 固定版本不支持BorderBottomWidth/BorderTopWidth，编译失败后按实际BorderWidth参数修正。
2. Tab构造后Key触发Tester panic；使用构造前父组Context.Key和原生Tab身份。
3. 热区测试误取Find文字框；改用AccessByRole真实控件框，仍保留44 DIP要求。
4. 实拍发现小尺寸只露表头/正文边缘；默认64%并新增首行/正文可见性断言，复测通过。
5. code-reviewer指出关闭后旧项目草稿、活动索引、Tab叶节点隐藏按钮及附件旧slice指针；父级验证并修复，补回归。
6. 标准/系统强调色小字对比不足；局部调整到≥4.5:1，不更改其他页面主题。

## 明确差异和未运行项

- **原生Split仍用MyGo握柄**：视觉线1 DIP，自带拖拽握柄约6 DIP，未达到参考原型的44 DIP。拖拽与键盘正常，保留既有Split，不修改依赖。普通请求控件均按44 DIP验证。
- 原生目录工具栏/样式保留既有能力，不能把HTML演示范围菜单当成生产菜单。不声称逐像素一致。
- 深色采用主题面而非白色textarea；可读性与层级已核对。
- 正文字级14 DIP、标签12 DIP按实现/几何验证；系统文件对话框未自动化操作，不能把解析回归当作真实系统文件选择器验收。
- 最后附件解析helper提取未改变视觉；八张交付截图来自提取前同视觉代码，最后代码全量/race/vet/构建重新通过。
- 未做Windows/Linux打包、全Unicode输入法和所有协议边界验收；375px仅历史HTML预览，不是移动端支持。
- 56个保护性基线文件中55个一致；`main.go`在任务期间另有修改，mtime与新capture/snapui内容已观察。本任务未写它且子代理scope禁写；保留外部改动，**不声称main.go哈希未变**。最终全量测试/构建基于当前工作区通过，不回滚其他任务变更。

本次原生实施完成；没有自动启动新生产版本。

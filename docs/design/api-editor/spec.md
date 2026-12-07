# godraw 接口编辑页面 · 共用设计规格

## 目标与当前授权

用户原话：**“使用huashu重新设计接口编辑页面”**。

本轮按 huashu 三方向门制作六个候选缩略图、三套可交互 HTML 初稿和对照入口，展示后停止等待方向选择。**不修改 Go、依赖或真实接口数据，不操作正在运行的应用，不发送实际请求。** 后续原生落地须先记录方向选择并单独规划。

## 题材与 form 五问

- 叙事角色：开发者近距离操作的请求编辑器，不是产品宣传页或运行大盘。
- 观看距离：桌面工具，字段输入、URL 和响应代码必须可读。
- 视觉温度：安静、可靠、精确。颜色区分 HTTP 方法、当前项和状态，不用彩色装饰模块。
- 内容容量：3 个接口、多个打开标签、多个参数表和长响应；各区域独立滚动，主动作位置稳定。
- 视觉母题：请求定义和返回结果之间的关系。三套分别探索上下流程、左右对照、编辑主场与可收起响应台。

form 来自“先编辑请求，再发送并检查结果”的真实任务，而非与题材无关的隐喻。

## 共用外壳与边界

- godraw 原有线性标识和文字，不重造 logo。
- 46px 顶栏，56px 活动导航；白板 / API 工作台入口可见，白板独立窗口关系不变。
- 桌面目录栏 272px，显示示例项目、接口目录搜索、新建入口、层级和选中接口。
- 本轮主要重设计请求编辑区和响应区；项目库、环境、场景、Mock 实际页面不改。
- 原型底部明确标注“设计原型 · 演示数据 · 无网络请求”，可切换演示状态；该条不属于原生产品。
- 1440×900 和 1024×680 是桌面比较尺寸；375×812 只检查网页预览可读性，不增加移动端应用支持。窄预览允许目录收起、字段重排和上下布局。
- 系统本地字体，无 CDN、无远程资源、无 fetch/XHR/WebSocket、无 localStorage/IndexedDB/后端。所有数据只在页面内存。

## 已有能力与设计规则

### 目录与接口标签

- 目录搜索保留匹配接口的父目录；支持展开、选择和打开接口。
- 接口不重复打开；可切换和关闭标签，当前接口随之更新。关闭最后一个显示未打开接口空态。
- 原型可用“新建接口”创建一个内存样例并打开，不增加原生能力。目录管理 / 导入菜单可展开，非本轮主设计的操作明确提示演示范围，不能假称实际导入或删除。
- 三版展示同一项目、目录与打开接口，不新增历史、协作、收藏、脚本、测试断言、GraphQL、WebSocket 或云同步。

### 请求编辑

- 方法选项与仓库一致：GET、POST、PUT、PATCH、DELETE、HEAD、OPTIONS。
- URL 和接口名称可编辑；名称更改同步标签与目录，必须作为文本显示，不能注入 HTML。
- 请求页签：Params、Headers、Cookies、Body、Auth。Params 同时包含 Query 与 Path 两张表。
- 表格列：启用、名称、值、说明；Form 另有类型，form-data 另有文件。
- 最后一行是连续录入占位行；填写名称 / 值 / 说明之一后变为真实启用行，追加新占位行。手动禁用的已存在行编辑后不能自动启用。
- 参数名为空且启用时提示错误。Path 重名、未定义变量、Cookie 与手动 Cookie 头冲突、非法 URL、非法 JSON、Auth 格式错误按已有规则提示；不要编造更多校验。
- Body 类型：none、json、text、form-urlencoded、form-data。切换类型不丢原有文本 / 表单草稿。
- Form 类型：string、integer、number、boolean、object、array；form-data 另有 file。选择文件仅选择固定的“演示附件.txt · 128 B”样例，不打开系统文件选择器，不读取本地文件；可移除演示附件。
- Auth 类型：none、bearer、basic、apikey。bearer / basic 输入默认遮蔽；演示值不是凭据。
- 测试 / 生产环境在原有顶栏切换，只切页面内存变量，不修改环境配置。
- “保存”只复制内存快照，修改显示未保存。可模拟400ms自动保存或显式保存，但保存失败必须保留输入并支持重试。发送前保存失败不能继续发送。

### 模拟发送与响应

- 按发送后显示“发送中”和取消入口，主动作不能重复触发；约600–800ms后得到固定样例结果。绝不执行 fetch 或调用本机服务。
- Cancel 能终止计时并显示已取消，不可让迟到回调覆盖取消状态。
- 演示场景可切 success / idle / slow / error / save-error / empty。其选择器只用于预览，不进入原生产品。
- 成功响应显示 HTTP 状态、耗时和大小（均标注模拟），响应页签“正文 / 响应头 / 实际请求”。正文与实际请求是只读。
- error 为模拟请求失败；save-error 为模拟保存失败，不能混成 HTTP 响应。空响应显示诚实空态。
- 实际请求页显示当前模拟发送的 method、解析后 URL、编码参数、Headers 与 Body，不带演示附件字节。
- 不增加性能图、请求历史、代码生成、JSON树编辑等已有页面没有的功能。代码正文可用本地等宽字体，无第三方编辑器依赖。

## 同一演示数据集

项目：示例项目。环境：测试环境（默认）与生产环境，均为演示。

- 测试 `baseUrl=https://api.example.invalid`，生产 `baseUrl=https://prod.example.invalid`。
- `token=DEMO_TOKEN_NOT_A_SECRET`，`tenant=demo`。三个变量都是固定样例，不读真实环境。
- 目录“用户服务”包含 r-user、r-login；目录“订单服务”包含 r-order。
- 初始打开 r-user 与 r-order，当前 r-user；目录树选中 r-user。

| ID | 接口名 | 方法 | URL | Body | Auth |
|---|---|---|---|---|---|
| r-user | 获取用户详情 | GET | `{{baseUrl}}/users/{userId}` | none | bearer：`{{token}}` |
| r-order | 创建订单 | POST | `{{baseUrl}}/orders` | json | bearer：`{{token}}` |
| r-login | 演示登录 | POST | `{{baseUrl}}/login` | json | none |

r-user：
- Query：enabled include=profile（说明“附加资料”）；disabled debug=false（说明“调试开关，默认不发送”）。
- Path：enabled userId=42（说明“用户标识”）。
- Headers：enabled Accept=application/json；disabled X-Debug=1。
- Cookies：disabled demo_session=demo_only。
- 保留 Body 草稿 `{"displayName":"示例用户"}`，BodyType=none。
- 保留 Form 草稿 enabled name=示例用户/type=string，disabled attachment/type=file。

r-order：Query为空、Path为空、Headers enabled Accept=application/json；JSON Body `{"sku":"TEST-001","quantity":2}`。
r-login：Headers同上；JSON Body `{"username":"demo_user","password":"DEMO_ONLY"}`，不是凭据。

初始响应为明确标记的固定“模拟响应”：200 OK、128 ms、486 B。

```json
{
  "id": 42,
  "displayName": "示例用户",
  "tenant": "demo",
  "profile": {"role": "developer", "active": true}
}
```

模拟响应头：Content-Type=application/json、X-Demo-Response=true。响应展示必须标注演示，不能当作真实线上状态。

## 统一交互与测试标识

三版为独立自包含 HTML，核心元素保持以下标识以便共同验收（可增加自身class，但不能改这些ID）：

- `#method`、`#url`、`#request-name`、`#send`、`#save`、`#cancel-send`（仅发送中可见）
- `#tree-search`、`#new-request`、`#open-tabs`、`#request-tabs`、`#response-tabs`、`#scenario`
- 页签按钮 `data-request-page="params|headers|cookies|body|auth"`；响应 `data-response-page="body|headers|actual"`。
- 目录接口按钮 `data-request-id`；打开标签选择 `data-tab-id`，关闭 `data-close-id`。
- 参数区域 `data-table="query|path|headers|cookies|form"`，行带 `data-row-id`，单元控件 `data-field="enabled|key|value|desc|type"`。
- Body `#body-type`、`#body-text`；Auth `#auth-type`、`#auth-raw`。
- 状态 `#save-state`、`#send-state`、`#request-error`、`#response-body`。错误区 aria-live，隐藏时不留空白占位。
- 公开只读 `window.apiDemo` getter：返回 JSON 可序列化副本，含 `activeRequestId`、`openRequestIds`、`requests`（字段与上表一致）、`saveState`、`sendState`、`response`、`scenario`。
- `window.resetDemo(mode)` 只重置内存样例，不能重载页面、请求外部服务或写存储。用于逐版同数据 / 状态对照。

不要为了测试增加可见产品功能。所有编辑、选择与模拟请求均使用浏览器原生 DOM。

## 可读性、焦点与验收

- 正文 / 输入至少14px，标签至少12px；375px预览正文 / 输入至少16px。
- 可点热区至少44×44px（checkbox可用44px外层label，不能只扩大视觉）。
- 正文对比度至少4.5:1。方法 / HTTP状态颜色同样可读，禁用控件单独说明。
- 主区 min-width/min-height正确，表格和长代码允许区域内滚动，不得让整个文档横向溢出。
- 键盘可达所有页签、字段、菜单、对话框；Escape关闭、Tab焦点约束、关闭后恢复触发器。分隔条若可调，键盘可达且热区44px。
- 三版在1440×900、1024×680、375×812分别检查搜索、标签切换、参数连续输入 / 禁用、Body / Auth、保存失败、发送 / 取消和响应视图。
- `design_lint.py check/compare`按现有能力运行；Python Playwright缺失则明确跳过，不能宣称通过。

## 文件与停止点

新目录 `docs/design/api-editor/`：spec.md、brand-spec.md、authoritative-context.md、directions.md；`design-demos/thumbs.html`、dir-1.html、dir-2.html、dir-3.html、index.html；验收结果 verification.md。

截图与参考素材只在 session scratch。每个原型创建后调用 BrowserPreview，并实际检查首屏 / 整页截图与交互。

**三套初稿展示后立即停止，等待明确选择。** 不创建方向批准文件、不修改接口编辑 Go 代码，不将设计师推荐当作用户选择。

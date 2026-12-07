# 权威上下文与素材来源

## 项目事实

本项目是 Go + MyGo v0.10.0 原生桌面应用。版本由 `go.mod:8` 确認，不依赖官网版本猜测。此次批准的是 HTML 设计原型，不是生产级 Web App 或 MyGo 实现。

| 内容 | 仓库依据 |
|---|---|
| 当前页面结构与项目操作 | `internal/workbench/page_projects.go:12` |
| 项目摘要字段 | `internal/apifox/projects.go:4` |
| 名称规则（trim、1–80 字符、控制字符、忽略大小写重复） | `internal/apifox/project_store.go:44` |
| 删除保护（最后一个、当前项目不能删除） | `internal/apifox/project_store.go:323` |
| 46 DIP 顶栏、56 DIP 导航、白板入口 | `internal/workbench/shell.go:11` |
| godraw 现有线性标识 | `internal/workbench/icons.go:10` |
| 当前项目正常状态与交互测试 | `internal/workbench/page_projects_test.go:20` |
| 已修复的几何约束 | `internal/workbench/layout_test.go` |
| 先前选定的方向 A | `docs/design/workbench-directions.html` |

## 公开桌面界面参考

只借信息组织，不复制 logo、产品内容、协作功能或配色。

1. **Linear 项目官方文档**：https://linear.app/docs/projects 。已查看官方项目详情图片，以项目名优先、元数据分组和说明层级为参考；没有登录或查看实际团队项目列表。截图：session scratch `linear-ui-reference.png`。
2. **Apple Finder 官方说明**：https://support.apple.com/guide/mac-help/view-and-organize-your-files-in-the-finder-mchlp2605/mac 。已查看官方图标视图截图，借稳定工具栏、侧栏与内容区分工；“列表＋详情”是本项目依据 MyGo Split 可行性做的结构探索，不声称截图展示了 Finder 详情页。截图：session scratch `finder-ui-reference.png`。

实际访问的 Apple 图像来源：`https://ipcdn-web.apple.com/assets/v2/web/c0649d14-3767-4290-a5ac-7ece02a965a3`。

`ref_board.py` 因未安装 Python Playwright 退出（不安装）。改用已安装 ego-browser 取真实截图并在本地参考板核对。截图仅用于设计研究，不进入用户数据或生产资源。

## huashu 开工检查

- `learn.py 项目管理 桌面 原生UI godraw`：没有适用偏好记录。
- `design_lint.py ledger`：外观账本为空。
- `capabilities.py`：T0；node 可用，Python Playwright 不可用。
- 轮盘记录 S=56：网页第17项“Functional Brutalism”，东亚第9项“Tanaka Geometric Poster”。样张在技能资源中，后者仅作为探索备选；强烈几何装饰不强行带入桌面工具。
- 技能目录不是 git 克隆，按技能规则跳过更新检查；未更新或安装任何依赖。

## 原生组件映射（核对 v0.10.0 文档）

| 用户需求 | MyGo 可用组件 | 设计约束 |
|---|---|---|
| 浏览项目卡片 | `GridView` / `GridState` | 可虚拟化、键盘选择；卡片构成是结构，不自建网格选择行为 |
| 扫描对齐属性 | `Table` / `ListState` / `TableColumn` | 行选择、键盘、可调列宽；不复制排序/表头功能 |
| 项目列表＋所选概要 | `Split` + `List` | 真实分隔条可拖；窄预览用垂直重排，不增加移动原生能力 |
| 新建 / 重命名 | `Modal` + `TextInput` / `Field` | 保留输入、焦点、校验和退出路径 |
| 删除确认 | `AlertDialog` | 仅在明确的删除操作后出现 |
| 低频管理操作 | `PopoverMenuButton` / `MenuButton` | 键盘可达；删除当前项提供禁用理由 |
| 项目搜索 | `SearchField` | 不改变数据，空结果可清除 |
| 当前项目 | `Badge` / `Text` | 用已有 Active 状态，不编造健康状态 |
| 瞬时结果 | `c.Toast` | 与操作同处反馈；持久失败用就地错误区域 |

阅读来源：该模块的 `docs/ui/grid-view.md`、`table.md`、`split.md`，并沿用已有菜单和对话框接口。

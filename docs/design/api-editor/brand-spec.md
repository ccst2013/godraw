# godraw 接口编辑原型 · 品牌与外壳

- 唯一产品品牌为现有 godraw：全小写文字和 `internal/workbench/icons.go` 的折线 / 底线图形。沿用 `shell.go` 顶栏，不重造 logo。
- 白板、接口、环境、场景、Mock 使用仓库已有线性图形；图标24×24 viewBox，正文与功能标签清楚，不用 emoji。
- 桌面共用46px顶栏、56px活动导航、272px目录栏。接口为当前页；白板入口可见，点击仅解释独立窗口行为，不打开实际应用。
- 本地字体：`-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif`；代码使用 `ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`。无CDN或字体下载。
- 共同中性底与蓝色功能强调：正文#17202d、辅助#586575、边线#dbe1e8、品牌蓝#1d4ed8。允许页面内局部深色代码区，但正文对比度须达4.5:1。
- 方法颜色只表示HTTP方法，状态颜色只表示演示响应 / 错误，不代表真实线上健康。
- 请求栏、页签、字段、菜单和分隔条热区≥44×44px；正文 / 输入≥14px，标签≥12px，375px预览正文≥16px。
- 不把第三方产品的logo、团队、协作、脚本、历史功能带入godraw。参考板中的Postman与VS Code截图仅内部研究，不是产品页内容。
- 三版共享外壳和数据，差异由信息结构、请求响应关系、编辑容量与面板状态产生，不是换主题色。

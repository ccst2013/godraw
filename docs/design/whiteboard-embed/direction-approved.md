# 白板同窗化 · 方向选定记录

## 用户选择（原话，最终）
> 方向一 · 三栏工作区

改选记录：同一报告页先选过「方向二 · 轨页 + 浮动工具」，该方向的原生实现委托在开工前被中止、
未产生任何代码改动；用户随后改选方向一。以下展示记录仍涵盖三版。

来源：报告页「白板同窗化 · 方案与三方向」（reportId 5bc93c8f-891b-4e49-9b7a-33cc5ae85933，
revision dc9942696397d0be53d9f571e3acd42683482021cba0e964bbc6132b6095afa5）的 ask 选择，
2026-12-03 由用户在内置 Browser 报告控件提交。

## 展示过的版本
- 方向一 · 三栏工作区：design-demos/dir-1.html；截图 refs/shots/dir-1.png（无头 Chrome 1440×900）。
- 方向二 · 轨页 + 浮动工具：design-demos/dir-2.html；截图 refs/shots/dir-2.png。
- 方向三 · 分屏共存：design-demos/dir-3.html；截图 refs/shots/dir-3.png。
- 六格缩略（三主选 + 备选 A/B/C）：design-demos/thumbs.html；截图 refs/shots/thumbs.png。
- 交互入口：design-demos/index.html。三主选均经浏览器交互验证（真画/工具/色板/zoom/文档/模式）。

## 选定方向要点（实现依据 · 方向一）
单窗双模式；顶栏「白板 / API 工作台」原地切换；白板模式隐藏 56 轨。
白板内容＝220 文档栏（搜索 + 双行条目 + 新建）+ 中列（工具行 + 画布 + 32 状态条）+ 260 可收起样式面板。
状态条：zoom −/百分比/＋/适应、形状数、Pages 入口；保存态在顶栏。
切模式/切文档先落盘；菜单与快捷键按模式路由。
## 豁免与限制记录
- 风格由用户锁定为「与当前服务一致」；三方向为同 token 下三种布局（见 directions.md）。
- 内置浏览器面板视口过窄（约 540 CSS px）不适合取证，改用无头 Chrome 1440×900 截图，如实记录。
- ref_board.py 未跑（无 Python Playwright）；参照以本机源码核实。

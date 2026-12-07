# 方向选定 · Mock 工作台

- 展示：三张完整交互初稿 dir-1/2/3 + 六格缩略图（含备选 R2/W2/E2），选择页 `design-demos/index.html` 已在内置浏览器打开。
- 截图：`refs/shots/dir-1.png`、`dir-2.png`、`dir-3.png`、`thumbs.png`（1440×900，thumbs 1520×1000）。
- 交互冒烟：dir-1/dir-2 试请求返回 201、起停切换正常；dir-3 试请求 201、删除确认弹出、取消保留 4 条路由；三版均无 JS 报错。
- **用户选择原话：「方向一」**（2026-12-03）。
- 落地：dir-1 = 现实参照 R1（apifox-wails MockWorkspace 还原，global.css token），用 MyGo 原生实现于 `internal/workbench/page_mock.go`。
- 自检说明：design_lint check/compare 因缺 Python Playwright 跳过；三版差异以截图肉眼对照确认（缩略图与三版截图均已亲眼看）。
- 密度说明：工具页正文 12–13px，低于 huashu 网页 14px 底线，属工具密度让位，已记录于 spec。
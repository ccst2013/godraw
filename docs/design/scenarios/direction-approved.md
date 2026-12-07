# 测试场景页 · 方向选定记录

## 用户选择（原话）
> 方向一 · 原产品还原

来源：报告页「测试场景页 · 三方向初稿待选」（reportId 12f8987e-ce8a-4ff8-a7b7-490f0ea1058e，
revision f95c368bacbd1e0ba56770aaa582c70519e45e5c01eb7080f430820f9d23f72e）的 ask 选择，
2026-12-03 由用户在内置 Browser 报告控件提交。

## 展示过的版本
- 方向一 · 原产品还原：design-demos/dir-1.html；截图 refs/shots/dir-1.png（内置浏览器 1024×768）。
- 方向二 · 运行流时间线：design-demos/dir-2.html；截图 refs/shots/dir-2.png（含运行态联动）。
- 方向三 · 表驱动 + 抽屉：design-demos/dir-3.html；截图 refs/shots/dir-3.png（含抽屉运行态）。
- 六格缩略（三主选 + 备选 A/B/C）：design-demos/thumbs.html；截图 refs/shots/thumbs.jpg。
- 交互入口：design-demos/index.html。三主选均经浏览器交互验证（切场景/展开/运行模拟/报告联动）。

## 选定方向要点（实现依据）
240 搜索列表（双行条目）+ 明细头（名称/失败即停/添加步骤/运行/删除）+ 步骤有序行表
（序号/方法色/名称/URL/状态/↑↓✕）+ 四标签编辑（请求/Headers/提取/断言）+ 底部固定报告面板。
token 与全站一致；危险操作确认；运行中不伪造结果。

## 豁免与限制记录
- 风格由用户锁定为「与当前服务一致」，三方向为同 token 下三种信息架构（见 directions.md）。
- ref_board.py 未跑（无 Python Playwright）；参照以本机 apifox-wails 源码核实。
- 截图视口为浏览器面板 1024×768，非 1440；如实记录。

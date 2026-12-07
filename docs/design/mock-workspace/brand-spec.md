# Mock 工作台 · 品牌资产说明

- 本项目为 godraw 桌面工作台的内嵌页面，不展示任何第三方品牌 logo；无需外部品牌资产。
- 品牌语境＝godraw 工作台既有视觉：外壳 46px 工具条 + 56px 导航栏（MyGo 主题），接口页/环境页已按 apifox-wails `global.css` token 落地（primary #587df1、selected #ebeffd、border #eaecf0、ink #344054、muted #667085、faint #98a2b3、方法色 GET #16a276 / POST #d49a20 / PUT #4b85d4 / PATCH #9772cb / DELETE #df6568）。
- 用户指定参考 apifox-wails：其 MockWorkspace 代码与 mock.css 已在本地读取（见 authoritative-context.md），方向 R1 直接以这套 token 还原；其余方向是同一工作台词境里的不同诠释，可偏离 token 但需说明与外壳的共存方式。
- Mockoon 仅作版式参考（现实参照 R2），不在页面中出现其 logo 或名称。
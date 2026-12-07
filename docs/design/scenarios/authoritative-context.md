# 测试场景页 · 权威上下文

## 任务
重构 godraw 工作台的「测试场景」页（`internal/workbench/page_scenarios.go`，491 行）。
用户原话：「重构测试场景页面，使用huashu设计，确保简洁，风格保持和当前服务一致」。

## 风格约束（用户指定，不豁免三方向门，但收窄解释空间）
- 与当前服务同一套 token（源：apifox-wails `frontend/src/styles/global.css`，已在本项目落地）：
  13px 根字号；primary `#587df1`；选中 `#ebeffd`；边线 `#eaecf0`；表头 `#f9fafb`；
  侧栏 `#fcfcfd`；muted `#667085`；faint `#98a2b3`；ink `#344054`；
  树行 32；标签页 38；kv 表头 30/11、行 34 线 `#f0f1f4`；
  方法色 GET `#16a276` POST `#d49a20` PUT `#4b85d4` PATCH `#9772cb` DELETE `#df6568`。
- 外壳不变：46 DIP 工具条 + 56 DIP 导航栏；页面只用自己的 token，不全局 SetTheme。
- 三个方向是**同一视觉语言下的三种信息架构**，不是三种品牌风格。

## 现有能力（必须保留，不得假状态）
- 场景：新建 / 删除 / 改名 / 列表选择 / 搜索（原产品有搜索，现原生页缺）。
- 场景级：失败即停开关；运行 / 取消运行；运行错误条。
- 步骤：添加 / 删除 / 上移 / 下移 / 选择；名称、方法、URL（支持 `{{var}}`）、
  Body 类型与正文、Headers KV、变量提取表（变量/来源/表达式/移除）、断言表。
- 执行报告：逐步状态（pass/fail/skip/running）、耗时、错误文本；运行中 spinner。
- 保存模型：结构操作即时保存（与 env/mock 一致）；运行不保存。

## 参照
- 原产品 `apifox-wails/frontend/src/features/scenarios/`：ScenarioWorkspace.tsx（240 列表 +
  搜索 + 双行条目；detail：名称头 + 动作 + 环境行 + steps 区）、StepEditor.tsx、
  ScenarioReportView.tsx、scenarios.css（grid 240px + 1fr）。
- 本项目已落地页：`page_mock.go`（期望表 + 弹窗）、`page_environments.go`（240 侧栏 + 明细）、
  `page_projects.go`（紧凑卡片 + 紧凑菜单）——密度与控件档位向它们看齐。

## 简洁要求
- 一屏一个主任务：配置步骤 / 看运行结果，不并列三个滚动区。
- 控件档位：行 32、按钮 32、图标 14–16、标签 11–12、正文 13。
- 删除现页的三栏嵌套（200 列表 + 144 步骤栏 + 上下 split）造成的拥挤。

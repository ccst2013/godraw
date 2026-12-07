# 接口编辑 · 用户参考优化

## 用户输入与范围

用户原话：**“根据我提供的参考再次优化一下”**，附两张请求配置区域截图：
- Params / Body / Headers / Cookies / Auth 一级导航，蓝色细下划线、Body / Auth圆点、Headers数量徽标。
- Params下Query / Path二级导航，轻量参数表，参数名 / 参数值 / 说明，启用计数和发送规则说明。
- Body使用none / JSON / Text / x-www-form-urlencoded / form-data横向单选，JSON白底细边编辑区与内容类型 / UTF-8提示、格式化入口。

参考直接由用户提供，本轮不重复外部搜图、不重新探索六套方向。是在已交付三套初稿上的局部迭代，仍同时展示三套结构供选择；**不是用户批准某个方向，也不授权原生实施**。不创建虚假的direction-approved.md。

## 采用与保留

- 三版保留各自上下请求响应 / 左右对照 / 编辑主场与可收起响应台的整体布局，外壳不改。
- 配置导航顺序统一为Params / Body / Headers / Cookies / Auth。Body / Auth圆点表示已配置，不表示错误或未保存；Headers显示启用行数量。
- Query / Path切换只改变可见表，数据继续在原request的queryParams / pathParams，不清空或写存储。参数启用计数明确。
- 表格取消强竖线和卡片外框，采用浅灰表头、细横分隔和完整输入热区。正文、输入与提示颜色保持足够对比度，不复制参考图中过浅的占位灰。
- Body改横向原生radio；JSON / Text / Form草稿仍通过旧字段与事件处理保存。
- JSON格式化仅整理当前本地文本；成功保持变量字符串，失败保留原文并就地提示。此按钮来自用户参考，不扩大为JSON树、脚本或真实网络能力。

## 验收要求

三版同数据，1440×900 / 1024×680 / 375×812检查；二级tabs键盘、radio类型、格式化正确 / 错误、参数连续输入、保存失败重试、发送取消、状态点动态更新。输入正文14px（窄预览16px）、标签12px、操作热区44px、正文对比4.5:1。

只改HTML原型与设计说明，不修改Go、依赖、运行中的godraw或真实接口数据。旧稿备份在session scratch `api-editor-before-reference/`；最终检查结果与截图另存scratch，报告默认更新原报告。

## 本轮已执行结果

- 三版已完成参考组件迭代；fixer 子代理负责三文件初次集成，父级静态检查、浏览器验证及最终修正。
- 基础回归每版23项，共69项通过：原有草稿、连续输入、禁用状态、保存失败重试、模拟发送与取消等；`api-reference-regression.json`。
- 参考专项每版10项，共30项通过：页签顺序、配置标记、单表和键盘导航、每请求二级页签保留、隐藏Path校验自动展示、Body单选焦点、格式化成功与失败保留；`api-reference-special.json`。
- 三版 × 三尺寸 × Params/Body，共18组几何检查通过：无文档横溢，实际控件热区不低于44px，正文/输入14px、窄预览16px；`api-reference-geometry.json`。这是尺寸覆盖，不计为18个独立功能。
- 五配置页可见文字检查最低对比度 **5.18 / 5.18 / 4.92:1**，没有低于12px的可见文字；`api-reference-readable.json`。
- 补测原始大整数、指数、重复键及转义保留，三版Body方向键切换正常；对比页Params/Body六张截图加载及三个尺寸无横溢；`api-reference-final.json`。file iframe内部状态读取受源隔离，改以浏览器可见树验证，不绕过隔离。
- 三套原型的六段inline脚本经Node语法解析通过。64个原生文件SHA-256未变；`api-reference-native-hashes.json`。
- 18张参考优化截图：`api-reference-dir-N-params|body-WxH.png`，均只在session scratch。实际查看三版桌面Params/Body画面；独立原型与更新对比页均已BrowserPreview。

## 修正记录与限制

1. 初次Body radio点击被通用click微任务刷新复位，导致change未发生；父级跳过radio未完成交互的刷新，完整69项回归与30项专项复测通过。
2. 专项脚本最初误认为初始GET请求配置了JSON；按原始bodyType=none补齐前置条件，不改变示例数据。
3. 第三版原有editor-hint仍为12px；桌面改14px、窄预览16px，18组几何复测无失败。
4. Python Playwright仍缺失，huashu体检仍为**跳过**；未安装或升级。实际验证使用现有ego-browser及BrowserPreview，不声称完整浏览器兼容性测试。

本轮仍停在三套HTML参考优化稿展示，等待明确方向选择。没有实现Go页面、修改真实接口数据、重启或操作运行中的godraw。

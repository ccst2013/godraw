# 接口编辑方向确认：请求工作台

## 用户选择

- 问题原文：**“接口编辑选哪个方向？”**
- 用户答案原文：**“请求工作台”**。
- 来源：本会话 Report choice，明确选择，不是推荐项默认值。
- reportId：`97e70782-3e79-40aa-9af9-48375d9b7756`。
- 选择时报告 revision：`06dd6a7a033c54a3baa31e4fb994a17f537499afd2446a4d7b29915f17cee591`。
- 选择时报告标题：`接口编辑 · 三套可交互初稿`。

## 展示与选定内容

已展示三套完整HTML：请求工作台、双栏校对台、编辑主场；六个初始结构候选另保留在缩略图页。用户提供Params / Body参考后的最新版三稿已经交互、几何与实拍核对，记录见 `reference-refinement.md`。

选定 **`design-demos/dir-1.html` 最新参考优化版**，不是参考优化前的旧缩略图。

- 请求在上、响应在下；稳定接口标签、名称/路径/保存状态和方法/URL/发送栏。
- Params / Body / Headers / Cookies / Auth一级页签，细蓝线、配置圆点、Headers启用数量。
- Query / Path二级单表切换；浅灰表头、横向分隔、启用计数和规则说明。
- 五种Body水平单选；白色JSON/Text编辑区、类型/编码信息及格式化JSON。
- 保留46 DIP顶栏、56 DIP活动导航、272 DIP桌面目录栏和独立白板关系。

未选择双栏校对台或编辑主场；它们仍作为对照保留，不合并其布局。

## 固定指纹与截图

选定HTML SHA-256：`7c5dd1e5dadfae482bea489a7c27d299997a78927b9fa14e894ddcc5a23275df`。

下列真实截图位于本会话scratch：
`/Users/alsc/.aie-desktop/scratch/d2b16e0b-505d-4882-bd89-808cc2c0f5e9/`。

| 文件名 | SHA-256 |
|---|---|
| `api-reference-dir-1-params-1440x900.png` | `9862f11d28e078008426cba8d7332da209657f5f95c8738a51d68d630a638b6f` |
| `api-reference-dir-1-body-1440x900.png` | `d32056303006d6abe5ef24f61dd3fe269dcb5f4994e9a5a7ff4f77b39f3a43d0` |
| `api-reference-dir-1-params-1024x680.png` | `09c6d272872e7893069d31d8a9fedbb53c1d4598f8bc6f051848070a5da82eb8` |
| `api-reference-dir-1-body-1024x680.png` | `638acc3f6ba4edc850ec6b8585193b87a70aba7cf9e5c13aea5bb87449931cad` |
| `api-reference-dir-1-params-375x812.png` | `adb19b39d182ae4e136234e8bfbecc7515070020bbd8729244bf686238596f7d` |
| `api-reference-dir-1-body-375x812.png` | `bcae4faf2e839083a1bec38be5516881608356bc854edb009c2b25d764dfc647` |

指纹独立记录：scratch `api-editor-direction-choice-hashes.json`。截图只用于预览和对照，不是原生截图或真实请求结果。

## 授权边界

这次选择批准视觉方向，并允许进入下一步计划；**不等于批准执行原生改动、重启现有应用或操作真实接口数据**。

原生计划见 `native-implementation-plan.md`，当前尚待实施确认。本轮只记录选择与计划，Go和依赖保持不变。

## 后续原生实施授权

用户随后在本会话Report choice中明确批准：
- 问题原文：**“是否按计划实施请求工作台？”**
- 答案原文：**“按计划实施”**。
- reportId：`97e70782-3e79-40aa-9af9-48375d9b7756`。
- revision：`2646550678270f431adf555b3004c021dd9ff28d6814a3e456d8c80fa4856185`。

授权执行 `native-implementation-plan.md` 的原生改动、回归与隔离实拍，不包括重启现有应用、读取真实接口数据或扩展其他页面。上文待实施确认状态为方向选择当时的历史状态。

## 样式还原迭代授权

用户在指出实际样式与设计不一致并要求仅分析原因后，明确要求：**“那样式也还原”**。这次是已选请求工作台的视觉还原，不重新探索方向；按本页选定稿落实控件外观、留白、字体、表格列比例和固定请求栏/分隔区结构。保留业务行为，不自动停止或重启当前运行实例；同尺寸实拍是视觉验收，不以功能测试替代。

# 插件设置页三层架构与动态表单视图规范

本文档定义 FluentLauncher 插件设置页的完整架构与协议规范，供宿主维护者、插件作者及后续接手插件改造的 Agent 直接查阅和遵循。

## 一、设计原则：分级自由度（Progressive Freedom）

不同复杂度的插件对设置页的需求差异巨大。宿主不强制所有插件使用同一种固定表单，而是提供 **三层分级模式**，由插件按需选择：

| 层级 | Manifest 声明 | 布局控制权 | 适用场景 | 宿主兼容与代价 |
| --- | --- | --- | --- | --- |
| **L1 静态声明式** | `settings`（可选 `group`） | 宿主自动按分组双列卡片渲染 | 简单插件（≤ 10 项，无条件联动，如 `official.echo`） | 零 UI 代码、插件未启动也能编辑；不支持条件显隐、滑块、色板和多语言标签 |
| **L2 动态布局视图（推荐主力）** | `settingsView: "<viewId>"`（基于 `views.v1` 表单与布局积木） | **插件自主决定 Tabs、网格列数、折叠区、控件类型、条件显隐与多语言**；宿主用 MyGo 原生绘制 | 中大型插件（如 `official.monitor`、`official.english`、`official.screenshot`） | 极高自由度 + 100% 跟随宿主主题/亚克力/DPI + SDK 仍仅依赖标准库；需启动插件进程 |
| **L3 完全自绘独立窗口** | `settingsCommand: "<commandId>"` | **插件 100% 自主**（自行弹出 Win32 / Direct2D / MyGo 窗口） | 极重度视觉交互（如自由拖拽排版皮肤编辑器） | 无限自由度；需插件自行管理窗口、高 DPI 与 `ThemeHandler` 主题同步 |

### 优先级与向后兼容
当插件详情页打开且插件处于**已启用**状态时，宿主按以下顺序决定配置区渲染方式：
1. 若声明 `settingsView` 且插件实现 `views.v1`：直接**内嵌渲染**插件返回的动态设置视图，并在顶部提供「独立窗口打开」按钮（方便边拖滑块边预览桌面/任务栏变化）。
2. 否则若声明 `settingsCommand`：渲染「打开自定义设置窗口」按钮，点击后调用 `executeCommand(settingsCommand)`。
3. 否则若声明 `settings`：渲染宿主自动生成的分组双列静态表单（L1）。
4. **优雅降级技巧**：采用 L2 的插件可以**同时保留** `settings` 数组作为持久化 Schema 与旧宿主兜底——新版宿主只渲染 `settingsView`，旧版宿主自动回退为 L1 静态表单，且共用同一份 `config.json`。

---

## 二、Manifest 字段与校验规则

定义位于 `internal/plugin/protocol/protocol.go` 与 `internal/plugin/protocol/settings.go`：

```json
{
  "id": "official.monitor",
  "settingsView": "settings",
  "settingsCommand": "open-settings",
  "settings": [
    { "id": "showFloat", "group": "显示与外观", "title": "显示桌面悬浮窗", "type": "bool", "default": true }
  ]
}
```

- `settingsView`（可选 string）：必须满足 `ValidID`，最长 200 字符；开启设置页时宿主调用 `openView(sessionId, viewId=settingsView, params={"embedded":"true"})`。
- `settingsCommand`（可选 string）：若非空，必须引用同 manifest `commands` 中已声明且 `activation == "invoke"` 的命令 ID。
- `settings`（可选数组，上限 60 项）：新增可选 `group`（最长 100 字符），供 L1 静态页按分组标题 + 双列卡片紧凑排列；数值控件按范围自动选择步长（跨度 ≤ 2 用 `0.05`，≤ 10 用 `0.1`，其余用 `1`）。

---

## 三、动态布局与表单积木协议（`views.v1` 向后兼容扩展）

类型同步定义在：
- 宿主：`FluentLauncher/internal/plugin/protocol/views.go`
- SDK：`FluentLauncher-plugins/sdk/views.go`

在既有 `ViewBlock`（`heading` / `badges` / `buttons` / `section` / `callout` / `divider` / `loading`）基础上，新增 3 种可组合积木，**无需升级 `protocolVersion`**，且同时适用于**嵌入式设置页**和**独立插件窗口**：

### 1. 布局积木

| `ViewBlock.Kind` | 关键字段 | 行为说明 |
| --- | --- | --- |
| `"grid"` | `title`（可选分组小标题）、`columns`（`1` / `2` / `3`，默认 `2`）、`children`（`[]ViewBlock`） | 按插件指定的列数网格排布子块；子 `control` 可通过 `span` 跨列（如 `span: 2` 占满两列） |
| `"collapsible"` | `id`（必填稳定键）、`title`、`collapsed`（初始是否折叠）、`children`（`[]ViewBlock`） | 原生折叠面板；展开/折叠状态由宿主本地即时响应，零 RPC 延迟 |
| `"control"` | `control`（`*ViewControl`） | 渲染单个原生表单控件卡片；可独立放置（自动占满整行），也可放进 `grid.children` |

### 2. 表单控件（`ViewControl`）

```json
{
  "id": "taskbarItemGap",
  "kind": "slider",
  "title": "任务栏列间距",
  "description": "调节各列之间的水平空隙",
  "numberValue": 8,
  "min": 2,
  "max": 40,
  "step": 1,
  "unit": "px"
}
```

支持的 `ViewControl.Kind` 一览：

| `kind` | 使用的值字段 | 附加约束字段 | 交互后发送的 `viewEvent`（`type: "change"`） |
| --- | --- | --- | --- |
| `"switch"` | `boolValue` | `disabled` | `value`: `"true"` 或 `"false"` |
| `"slider"` | `numberValue` | `min`, `max`, `step`, `unit` | `value`: 十进制数字字符串（如 `"12"`, `"0.75"`） |
| `"number"` | `numberValue` | `min`, `max`, `step`, `unit` | `value`: 十进制数字字符串 |
| `"select"` | `textValue` | `options: [{value, label}]`（支持多语言 label！） | `value`: 选中项的 `option.value` |
| `"text"` | `textValue` | `placeholder` | `value`: 文本内容（输入变更时防抖或提交发送） |
| `"chips"` | `selected: []string` | `options: [{value, label}]` | `value`: JSON 字符串数组，如 `["cpu","mem","net"]` |
| `"color"` | `textValue`（`#RRGGBB` 或空表示默认） | `swatches: []string`（推荐色板）、`placeholder` | `value`: `#RRGGBB` 或 `""`（清空恢复默认） |

### 3. 事件与联动闭环
- 宿主在用户操作控件时发送 `viewEvent`：
  - 表单控件变更：`{sessionId, viewId, type: "change", targetId: control.ID, value: "<encoded>"}`
  - Tab 切换：`{sessionId, viewId, type: "tab", targetId: tab.ID}`
  - 按钮点击（HeaderActions / FooterActions / `buttons` 块）：`{sessionId, viewId, type: "action", targetId: button.ID}`
- 插件处理 `HandleViewEvent`：
  1. 解析并校验新值，立即热生效并落盘持久化；
  2. 返回更新后的 `ViewModel`（`ViewEventResult{View: &vm}`）——宿主立刻重绘，从而天然支持**条件显隐**（例如关闭主开关后隐藏子项）、**动态选项刷新**（例如实时列出本机网卡）和**实时状态反馈**。
- 插件也可在后台通过 `view.update` 主动推送最新状态（例如驱动安装完成后刷新传感器页）。

---

## 四、持久化方案选择指南（给插件开发者 / 后续 Agent）

使用 L2 `settingsView` 或 L3 `settingsCommand` 时，插件有两种持久化策略可选：

1. **宿主托管 `config.json`（推荐用于有旧宿主兼容需求的插件）**：
   - 在 `plugin.json` 中保留 `settings` 字段定义，读写走宿主 `settings.get` / `settings.set`。
   - 优点：自动兼容旧宿主 L1 回退，配置校验由宿主双重兜底。
   - 示例：`official.monitor`（`plugins/monitor/settings_view.go`）。
2. **插件自管 `DataDir/settings.json`（适合数据结构含嵌套数组/对象的复杂插件）**：
   - 省略 `plugin.json` 的 `settings`，直接将结构化 JSON 原子写入 `host.Configuration().DataDir` 下的 `settings.json`。
   - 优点：`plugin.json` 极简，可存任意复杂嵌套配置（如自定义规则列表、多组 API Profile）。

---

## 五、生命周期与边界约定

- **会话清理**：用户从插件详情返回列表、切出插件市场页、关闭设置窗口、或禁用/卸载/停止插件时，宿主自动调用 `closeView(sessionId)` 释放会话。
- **插件未启用时**：嵌入视图不会拉起禁用中的插件；详情页仅提示「启用插件后可自定义设置」，或若存在静态 `settings` 则仍允许查看/编辑。
- **独立窗口弹出**：嵌入式设置页右上角提供「独立窗口打开」按钮，点击后以 `detached: true` 打开同一个 `settingsView`（支持置顶），便于用户边调参数边观察屏幕上的实时变化。
- **多语言要求**：L2 设置视图的所有 Tab、标题、描述、控件选项和按钮文案必须根据 `host.Configuration().Locale`（`zh-Hans` / `zh-Hant` / `en`）动态生成，禁止硬编码单一语言。

---

## 六、其他插件迁移到 L2 设置页的接入清单（Checklist）

后续 Agent 改造 `official.english`、`official.screenshot` 或新增插件时，按以下步骤即可完成接入：

1. 在 `plugin.json` 增加 `"settingsView": "settings"`（并确认 `hostServices` 包含 `"view.open"` / `"view.update"` / `"view.close"`；若需复用 `config.json` 则保留 `settings`）。
2. 让插件 `Handler` 实现 `pluginsdk.ViewHandler`（`OpenView` / `HandleViewEvent` / `CloseView`），在 `req.ViewID == "settings"` 时分发到设置视图构建器。
3. 使用 `pluginsdk.ViewTab` 分页（推荐 2~4 个 Tab），在每个 Tab 内使用 `grid`（1~3 列）、`collapsible` 和 `control`（`switch` / `slider` / `chips` / `select` / `color` / `text` / `number`）自由编排布局；用 `if` 条件控制联动显隐。
4. 在 `HandleViewEvent` 中处理 `pluginsdk.ViewEventTab`、`pluginsdk.ViewEventChange`、`pluginsdk.ViewEventAction`，保存配置后返回重新构建的 `ViewModel`。
5. 补全三语词条并编写单元测试覆盖 `OpenView`、Tab 切换、控件 `change` 事件与条件显隐逻辑。

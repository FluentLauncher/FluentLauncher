<div align="center">
  <img src="assets/brand/source.png" width="96" height="96" alt="FluentLauncher Logo" />
  <h1>FluentLauncher</h1>
  <p><strong>专为 Windows 11 打造的轻量、原生、键盘优先启动器。</strong></p>
  <p>
    <a href="https://github.com/FluentLauncher/FluentLauncher/releases/latest">
      <img src="https://img.shields.io/github/v/release/FluentLauncher/FluentLauncher?style=flat-square&label=Release" alt="Latest Release" />
    </a>
    <img src="https://img.shields.io/badge/Platform-Windows%2011%20x64-0078D4?style=flat-square" alt="Platform: Windows 11 x64" />
    <a href="https://github.com/FluentLauncher/FluentLauncher-plugins">
      <img src="https://img.shields.io/badge/Plugins-Official%20Marketplace-107C10?style=flat-square" alt="Official Plugin Marketplace" />
    </a>
  </p>
  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong>
  </p>
  <p>
    <a href="https://github.com/FluentLauncher/FluentLauncher/releases/latest"><strong>下载最新版本</strong></a>
    &nbsp;·&nbsp;
    <a href="https://github.com/FluentLauncher/FluentLauncher-plugins/blob/main/README.zh-CN.md">官方插件市场</a>
    &nbsp;·&nbsp;
    <a href="https://github.com/FluentLauncher/FluentLauncher/issues">反馈问题</a>
  </p>
</div>

---

FluentLauncher 是一款为 Windows 11 设计的单文件原生启动器。启动应用、检索文件、切换窗口、使用即时工具、按需扩展官方插件——一切操作都可以在键盘上瞬间完成，无需 WebView 或 .NET 运行时。

## 核心亮点

- **统一极速搜索** — 一个输入框直达已安装应用、本地文件、已打开窗口、Windows 系统设置、自定义启动项与网页搜索；支持中文全拼与首字母匹配、别名、固定、隐藏与使用频率排序。
- **内置即时工具** — 内置计算器（`=1+2`）、日期与时间推算（`date +3d`、`timestamp`、`week`、`days`）、`uuid`、随机数（`rand 1-100`）与密码生成（`pass 16`），支持逐项启停与自定义触发词。
- **高速文件检索** — 开箱即用的本地目录增量索引，同时可选接入 [Everything](docs/everything.md) 实现全盘秒搜。
- **Windows 11 原生质感** — 支持系统原生 Mica（云母）、Acrylic（亚克力模糊）、纯色、渐变及自定义图片背景；自动适配系统深浅色与动画偏好，交互细腻跟手。
- **键盘优先体验** — 全局热键呼出，独立快捷键中心支持录制与冲突管理；`Ctrl+K` 呼出动作菜单，支持 `Alt+1`–`Alt+9` 一键执行。
- **屏幕边缘滚轮调音量** — 鼠标移至屏幕边缘滚轮即可调节系统音量，搭配不抢焦点的轻量浮层提示。
- **内置官方插件市场** — 所有官方插件均经独立签名并按需安装、独立更新，不增加主程序负担：
  - **英语查词与生词本** — 内置 8 万词离线词库、9 语种互译与对比、可扩展 AI 语音与润色、全局划词即译、SM-2 闪卡与拼写复习。
  - **截图与贴图** — 区域截图标注、长截图滚动自动拼接、MP4/GIF 录屏、OCR 文字识别、像素放大镜与原地贴图。
  - **剪贴板历史** — 纯内存记录复制文本，退出即清空，搜索后回车即可粘贴复用。
  - **开发工具** — 离线 JSON 格式化、Base64/URL 编解码、正则匹配、摘要计算与颜色格式转换。
- **签名原地自动更新** — 单文件便携版，支持稳定版与预览版通道，后台校验签名后一键原地更新并重启。
- **多语言界面** — 原生支持简体中文、繁體中文与 English，默认跟随系统并支持即时切换。

## 快速开始

1. 前往 [最新发布页](https://github.com/FluentLauncher/FluentLauncher/releases/latest) 下载 `FluentLauncher.exe`。
2. 保留 `FluentLauncher.exe` 文件名并直接运行。为方便原地更新，请选择程序目录和上级目录都可写的位置。
3. 按 `Alt+Space` 呼出搜索。试试 `=12*8`，按 `Enter` 复制结果。若快捷键被占用，从托盘选择「显示搜索」，查看面板提示的备用键，或在「设置 → 快捷键」里改键。
4. 输入 `tool` 查看已启用的工具。打开「设置 → 插件市场」安装所需插件，例如启用「截图与贴图」后输入 `截图` 查看操作。
5. 在「设置 → 其他 → 软件更新」选择「稳定版」或「预览版 / Nightly」，点击「检查更新」。发现新版本后点击「更新并重启」。

### 常用快捷键

| 快捷键 | 说明 |
| --- | --- |
| `↑` / `↓` | 切换选中项 |
| `Enter` | 打开选中项 / 执行命令 |
| `Ctrl+K` 或 `Shift+F10` | 打开动作菜单（支持 `Alt+1`–`Alt+9` 快速执行） |
| `Esc` | 返回搜索或收起面板 |

> 以上快捷键均可在 **设置 → 快捷键** 自由调整。

## 系统要求

- **操作系统**：Windows 11（x64）
- **运行依赖**：无（单文件独立运行）

## 隐私与本地数据

FluentLauncher 坚持本地优先：

- 设置、索引、主题与已安装插件均保存在本机 `%LOCALAPPDATA%\FluentLauncher` 目录。
- 默认在本机保存最多 2,000 组规范化搜索词与打开条目的关联，用于排序。可在「常规」中关闭搜索习惯学习，在「其他」中重置学习记录。诊断日志省略搜索原文，启用的插件可按查询设置接收搜索内容。
- 主程序更新与官方插件目录均经过加密签名校验。

## 文档与生态

- [官方插件与 SDK](https://github.com/FluentLauncher/FluentLauncher-plugins/blob/main/README.zh-CN.md) — 查看全部官方插件及第三方插件开发指南
- [搜索与即时工具](docs/search-tools.md) — 内置工具配置与触发词说明
- [统一快捷键](docs/shortcuts.md) — 按键绑定、冲突规则与插件命令
- [Everything 连接说明](docs/everything.md) — 全盘文件秒搜配置指南
- [更新日志](CHANGELOG.md) — 版本发布记录

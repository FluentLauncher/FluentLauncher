# WinUI → Go/MyGo 复刻状态

日期：2026-11-13

## 已复刻

新增发布能力：GitHub Actions 生成 Windows x64 单文件 EXE，main 自动发布独立 nightly，正式版支持一键递增版本；官方插件不嵌入。签名构建支持稳定版／预览版更新通道、后台检测、手动检测和原地更新后重启。配置与验证边界见 docs/releasing.md。

| 原 C# 模块 | Go 落点 | 状态 |
| --- | --- | --- |
| Launcher.Core/SearchEngine | internal/core/search/engine.go | 分档、拼音/首字母/acronym、别名、固定、最近使用、隐藏、稳定排序 |
| QueryCoordinator | internal/core/search/query.go | 前缀解析、并发来源、取消、增量合并、路径去重 |
| ResultCommands | internal/core/search/commands.go | 打开、管理员、位置、复制、插件动作/预览、别名/固定/隐藏 |
| UtilityProvider / Calculator | internal/core/search/utility.go | URL、路径、网页搜索、四则/括号/百分比/幂 |
| WebSearchSite | internal/core/settings/items.go + search/sites.go | 关键词触发、URL 编码、冲突提示 |
| CustomLaunchItem / Workspace | internal/core/settings/items.go + app/actions.go | 目标/参数/工作目录/管理员、顺序执行、失败隔离 |
| ScreenEdgeVolume | internal/core/volume + winapi/volume | 边缘命中、滚轮累积、Core Audio、钩子线程 |
| LauncherDatabase | internal/store/db.go | 三张表、个人规则、文件索引、WAL、备份 |
| LauncherSettingsStore/ConfigurationFiles | internal/store/config.go | 原子写、旧配置补齐、导入导出 |
| FileIndexService | internal/store/fileindex.go | 递归扫描、排除目录、差异写入、粗粒度监听 |
| ThemePackage | internal/store/theme.go | zip 导入导出、路径/大小限制 |
| StartMenuCatalog | internal/winapi/apps | Shell 应用列表、便携目录、PATH、监听 |
| WindowsApplicationLauncher | internal/winapi/apps/launch.go | 以 explorer 为父进程的 CreateProcess、ShellExecuteEx 兜底（协议、文档、打包应用、runas）、UAC 取消、打开位置 |
| EverythingProvider | internal/winapi/everything | WM_COPYDATA Unicode 查询、按需后台启动（需管理员时跳过、失败不重复）、程序检测/手动选择、合并启动、查询失败退避、可取消排队与真实 IPC 连接探测；前缀＋常规双查询本地重排，分数低于本地来源，默认排除系统组件目录；见 docs/everything.md |
| WindowCatalog | internal/winapi/windowlist | EnumWindows、cloaked/tool 过滤、还原置前 |
| ShortcutResolver | internal/winapi/shortcut | WScript.Shell 读取 .lnk 目标/参数/工作目录，用于去重 |
| Plugin Host/Manager | internal/plugin | 帧协议、进程、Job Object、超时/取消/回收/暂停、按需下载安装与独立升级 |
| SDK 与 Echo/DevTools/Clipboard 插件 | 独立 FluentLauncher-plugins 仓库 | 标准库 SDK；三个可执行插件与开发模板独立构建发布，剪贴板历史仅内存 50 条 |
| MainWindow / SettingsWindow | internal/app | 搜索面板、动作面板、设置页、浮层、工作区结果 |
| 窗口材质与标题栏 | internal/winapi/glass + internal/app/chrome.go | 亚克力模糊透出下层窗口；云母通过 MyGo VibrancyMica 使用 Windows 原生系统材质，不叠加应用着色或透明度；设置与工作区窗口自绘标题栏 |
| 音量浮层 | internal/app/volume.go + internal/winapi/volume/overlay_windows.go | 底部居中的胶囊：图标、进度条、百分比，自身带模糊；圆角交给 Windows 裁切，面板不另设圆角并去掉系统 1px 描边，避免浅色边圈；按鼠标所在屏幕的物理工作区定位，支持不同缩放屏幕间移动；静音时显示静音图标并把进度条与百分比置灰，滚轮调节与系统音量键一致，会同时解除静音；点击喇叭图标切换静音，与系统音量浮窗一致，浮层带 WS_EX_NOACTIVATE，点击不抢前台焦点，鼠标停留时不自动隐藏 |
| 插件市场 | internal/plugin + internal/app/plugins_view.go | 独立进程、manifest 校验、状态/耗时/重启、每次搜索查询开关；设置页按插件展示状态与诊断 |
| 系统功能搜索 | internal/core/systemsearch + internal/core/search | 79 条 Windows 设置/控制面板/系统工具目录，支持中文同义词、英文名与拼音首字母；缺失的系统程序、控制面板项不显示 |
| 设置保存 | internal/app/settings_view.go | 无保存/取消按钮，改动 600ms 后自动应用并保存；校验失败时回退已保存值并提示 |
| 统一快捷键 | internal/core/shortcuts + internal/app/shortcuts*.go | 内置命令与插件命令统一设置、录制/多绑定/启停/冲突替换；全局差异注册与失败恢复；插件 manifest commands、可选 executeCommand 能力和后台按需调用；详情见 docs/shortcuts.md |
| 托盘菜单 | internal/app/app.go | 使用系统菜单，跟随应用深/浅色（mygo 设置首选应用模式） |
| 选中态 | internal/app/view.go | 结果行/侧栏/下拉的选中用 42% 强调色着色 + 主题文字色，不再整块不透明确色 |
| 图标 | internal/app/app.go + view.go | 结果图标按 32 DIP、以 设备像素=32×缩放 向 shell 取图，避免 1.5× 放大导致的模糊 |
| 设置窗口 | internal/app/app.go | 默认 1180×840（更宽更矮），StateKey 换新以丢弃旧的过高窗口尺寸 |
| 弹出位置与尺寸 | internal/app/size_preview.go + internal/core/layout | 拖动缩略图或面板手柄设置尺寸与相对位置（AnchorX/AnchorY），按屏幕比例记忆；搜索框高度、结果行高度可调 |
| 界面国际化 | locales/（mygo ARB catalog）+ settings.Language | 简体中文（source）、繁体中文、英文；默认跟随系统语言，设置页可切换、立即生效；窗口标题/托盘菜单经 OnLocaleChanged 重建；系统功能目录三语显示，匹配关键词保持多语言 |
| 即时工具与内置图标 | internal/core/search/utility.go + instant.go + tools.go + internal/app/tools_view.go | 9 个日常工具（计算、UUID、随机数、密码、日期、时间、时间戳、周数、天数），按格式逐行列出；逐项启停、固定前缀、自定义触发词、普通搜索参与；计算器默认仅 `=` 前缀，`tool` 为显式入口；单位换算已移除，编码与颜色交给开发工具插件；详见 search-tools.md |
| 官方插件清单 | internal/plugin/catalog.go | 在线签名三语目录、缓存、固定版本 ZIP 与哈希校验；内置名称仅作无下载能力的回退 |

## 仍需补齐

- Windows 会按版本、设备和策略限制或重定向部分设置页，例如 Wi-Fi、触摸板和节电模式。新增或修改设置 URI 时，先对照 [Microsoft 的设置 URI 表](https://learn.microsoft.com/windows/apps/develop/launch/launch-settings)，再在 Windows 11 确认打开的是目标页面（仅收到 Shell 成功返回不算通过），并更新 `TestCatalogSettingsURIs`。程序、`.cpl` 文件和控制面板规范名称在本次运行的首次系统功能查询时检查；安装可选功能后需重启启动器。

- Everything 已在本机 1.4.1.1028 x64 客户端验证 IPC 探测、英文/中文/无命中查询、连续取消后的恢复，并通过独立 MyGo 事件循环验证；截图中的偶发超时未稳定复现。冷启动与用户原窗口的实际输入体验仍待验收，默认实例之外的命名实例尚不支持。验证与故障处理见 `docs/everything.md`。
- 插件为新的可执行模型；旧 C# 插件不会运行（仓库会跳过 `entryAssembly` 包）。
- 云母使用 Windows 原生 Mica，不提供背景色、透明度或强度控件；系统材质不可用时回退为主题不透明底色。无窗口渲染仅能验证应用绘制与回退，真实 Mica 合成由 Windows 管理。
- 设置页的启动项/站点/工作区是基础编辑，缺少 C# 的完整校验提示与图标选择。
- 动作面板默认支持 Ctrl+K / Shift+F10 / 菜单键打开，方向键选择、回车或 Alt+1–9 执行，Esc / Ctrl+K 返回；均可在快捷键页改键，自动化回归覆盖输入框/列表焦点、旧键停用、新键生效及返回查询。无障碍、主题包预览和高对比度仍需人工验收。
- 插件为独立进程，其 manifest 名称/描述与结果文本不随界面语言翻译（属于插件内容，不在 catalog 内）；官方示例插件仍是中文。
- 繁中用户输入繁体关键词可命中系统功能目录（繁体标题已并入关键词），但应用/文件的搜索匹配数据仍是用户自己的命名。
- 截图插件（official.screenshot）1.6.0 已在独立插件仓库实现：截图标注、手动滚动自动拼接、细线图片预览与底部操作条，原选区持续显示鼠标穿透的边界框。菜单及普通 / 长截图工具栏同步背景不透明度和完整渐变，两端色与方向跟随宿主，文字与图片不淡化。截图 / 预览保持完整帧绘制及捕获排除，默认保留贴图参与二次截图。宿主在现有主题协议中增加可选 gradientEnd，完整渐变需配套更新宿主和插件，旧宿主显示主色。真实网页、用户 IME 与混合 DPI 仍待人工验收。1.8.0 的录制支持 MP4（H.264，可带系统声音和麦克风）与 GIF（区域 / 当前显示器、暂停、自动保存到视频文件夹），录制中可画矩形、画笔、箭头和序号，宿主无需更新。窗口 / 延时截图与 OCR 后续推进，范围见 `docs/plugin-screenshot.md`。取色器、汇率按用户决定不做。

插件市场已重构为浏览 / 管理 / 更新与详情，图标后台校验加载，安装结果保留提示，管理使用开关。双向宿主服务、独立配置及标准库 SDK 可选接入已实现；当前接口与兼容边界见 `plugin-host-api.md`。真实系统通知、剪贴板及原生文件选择器的交互仍需实机验收。

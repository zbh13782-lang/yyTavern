# 扩展运行时交接

日期：2026-12-31。下一轮真实扩展适配只走这一条：扩展与脚本继续在已经运行的 TT 主 WebView 里执行。MyGo 承接当前聊天时，把该 WebView 呈现到同一会话的扩展面板。依据是 [compatibility.md](./compatibility.md)、[parity.md](./parity.md)、[protocol.md](./protocol.md) 与下文源码。本文不改代码。未读本机用户目录。

已决定：JS 与 DOM 的权威是同一 TT 进程里标签为 `main` 的 WebView。第一刀只在父进程内执行，目标必须与 WebView 当前聊天一致；已经切换就拒绝并提示，不切回，不触发聊天加载。窗口显示之后打开已有扩展面板；面板已打开时保持打开。插件清单和「打开原版扩展环境」不代替兼容。现行 v1 不增加帧，也不向插件开放任意命令。

## 现有入口

主窗口由 `create_main_window` 创建。桌面端先 `visible(false)`，恢复几何后再 `show` 与 `set_focus`（`src-tauri/crates/tauritavern/src/app/host/window.rs`）。之后的呈现统一走 `present_main_window`：`show`、`unminimize`、`set_focus`（`presentation/main_window_presenter.rs`）。调用处是单实例二次启动（`app/host/plugins.rs`）、Windows 托盘和通知点击。`hide()` 只出现在 Windows 关闭到托盘（`presentation/windows_tray.rs`）。

原生插件页按钮「打开原版扩展环境」执行 `/usr/bin/open -b com.tauritavern.client`，且仅当 `GOOS` 为 darwin、数据根等于正式 `default-user`（`native/plugins.go` 的 `openOfficialExtensionHost`）。单实例插件会因此再调用 `present_main_window`，不携带聊天身份，也不打开扩展抽屉。页面文案写明 yyTavern 不运行这些扩展。

扩展面板在同一页：抽屉 `#extensions-settings-button`，内容 `#rm_extensions_block`，两列 `#extensions_settings` 与 `#extensions_settings2`（`src/index.html`）。已有打开方式是 `.drawer-opener` 且 `data-target="extensions-settings-button"`。酒馆助手面板挂在 `#extensions_settings` 下的 `#tavern_helper`。输入框是 `#send_textarea`。消息按钮留在该页的消息模板里。

聊天虚拟化：`isChatVirtualizationEnabled()` 读已初始化的 `chat_virtualization_enabled`（`chat-virtualization-state.js`）。仓库默认状态文件里该值为 false（`src/tauri/web-host/default-state.json`）。为 true 时，`APP_READY` 之前调用 `activateRequiredChatSurfaceExtensions`（`src/script.js`）。该函数提前激活已启用的代码块渲染扩展，以及 manifest 含 `hooks.chatSurface` 的扩展（`src/scripts/extensions.js`）。硬编码能力是 JS-Slash-Runner 的 `js-slash-runner/message-runtime`（`tavern_helper.render.enabled !== false`）和 LittleWhiteBox。JS-Slash-Runner 的 manifest 只有 `hooks.activate`，没有 `chatSurface`。虚拟化关闭时，渲染条数是 `power_user.chat_truncation`，默认 100。扩展看到的会话切换来自 `getChatResult` 发出的 `CHAT_CHANGED`，其前有 `CHAT_LOADED`。角色入口是 `selectCharacterById(id, { chatFile })`，群聊入口是 `openGroupChat(groupId, chatId)`。

## 第一刀：父进程打开当前会话的扩展面板

动作只在父进程内执行，不进入 v1 帧，也不注册成插件命令。父进程使用它已经持有的当前投影 `target`（`kind`、`id`、`chatId`，约束见 [protocol.md](./protocol.md) §4）。比较对象是 WebView 已经加载的聊天。`selectCharacterById` 与 `openGroupChat` 仍然是聊天加载入口，本动作不调用它们。

1. 读取 WebView 当前聊天的 `kind`、`id`、`chatId`。三者与当前投影 `target` 一致才继续。任一不一致、当前没有聊天、或 `target` 尚未写出：拒绝。提示说明当前聊天已经不是该目标。不调用 `present_main_window` 的成功路径，不打开扩展面板，不发出 `CHAT_CHANGED` 或 `CHAT_LOADED`，不写 `chat[]` 与设置。
2. 一致时调用 `present_main_window`，窗口标签 `main`。
3. 窗口显示后，按 `doDrawerOpenClick` 打开 `#extensions-settings-button`。该函数在 `isTopLevelDrawerOpen` 为真时直接返回（`src/script.js`）。因此再次执行保持抽屉打开。不调用 `doNavbarIconClick` 的关闭分支，该分支会 `setTopLevelDrawerOpen(panel, false)`。不注入节点，不替换 `#send_textarea`，不另写 `extension_settings`。

`open -b` 仍只表示启动已安装正式库。它不携带投影 `target`，不能当作本动作。插件清单只显示安装与启用字段，不加载脚本。

## v2 待协商：`openExtensions(handle, epoch)`

未打通。下面是后续协商的固定动作，当前没有帧、没有命令、没有子进程发送路径。v1 的类型仍只有 [protocol.md](./protocol.md) §3 的七种。现在若在 v1 管道里写出这个名字，按 §7 的未知类型关闭连接。

协商完成后的形状：

| 项 | 约束 |
| --- | --- |
| 名称 | 固定为 `openExtensions`。不接受别名，不接受由调用方给出的命令字符串 |
| 参数 | 只有 `handle` 与 `epoch`。`handle` 是父进程已分配的非空字符串，`epoch` 是正安全整数，含义与 [protocol.md](./protocol.md) §4 相同 |
| 发送者 | 只有父进程当前拉起、且这次连接已完成 `hello` / `ready` 的那个 `--tt-stdio` 子进程 |
| 身份 | 只接受与当前已写出快照一致的 `handle` + `epoch`。已 `end` 的旧 `handle`、`epoch` 不一致、连接未 `ready`、尚无当前会话：拒绝，状态写明未授权或已过期 |
| 拒绝字段 | 路径、脚本、选择器、扩展名，以及任何未声明字段。不向插件提供可传入这些值的命令 |
| 执行 | 用该 `handle` 上父进程已有的 `target` 做第一刀的同一比较。WebView 当前聊天已经不同：拒绝并提示，不加载、不切回。一致时才 `present_main_window`，再按 `doDrawerOpenClick` 打开扩展抽屉；已打开则保持打开 |

未打通时的可见状态：子进程不能发送 `openExtensions`；父进程没有对应接收；插件页按钮仍是 `open -b`，状态保持「未实现」。第一刀不依赖这个动作。

## 验收

临时数据目录。不打开真实 `chats/`，不读密钥，不发模型请求，不运行用户脚本正文。

| 步骤 | 通过标准 |
| --- | --- |
| 父进程持有合成投影，且 WebView 的 `kind`、`id`、`chatId` 与之相同 | 标签 `main` 被 `show` 并获得焦点；`#rm_extensions_block` 离开 `closedDrawer`；未调用 `selectCharacterById` / `openGroupChat`；未启动第二个 `com.tauritavern.client` |
| 抽屉已经打开时再执行一次 | 抽屉保持打开；不进入 `doNavbarIconClick` 的关闭分支 |
| WebView 已在另一会话，或当前没有聊天 | 动作为拒绝并带提示；不呈现为成功打开；无 `CHAT_CHANGED` / `CHAT_LOADED`；`chat[]` 与设置字节不变 |
| 插件页「打开原版扩展环境」 | 行为仍是 `open -b` 的正式库限制；不把它记为同一会话已打开 |
| 虚拟化默认 false | 未走 `activateRequiredChatSurfaceExtensions`；渲染条数不超过 `chat_truncation` |
| v1 管道 | 帧类型仍只有 [protocol.md](./protocol.md) §3 的七种；无 JS 字符串，无第二份聊天写入 |
| `openExtensions` | 状态为未实现。v1 上出现该名字则连接按未知类型关闭。不存在接受路径、脚本或选择器的插件命令 |

## 其后的原生适配

这些仍只在主 WebView 里发生，原生只保留投影或拒绝写入。条目编号沿用 [parity.md](./parity.md)。

- 生成、停止、斜杠与宏走 JS 入口（08–11、20）。取消进入既有 AbortSignal。
- 编辑、滑动、删除使用消息模板上的原按钮，保存仍是 `chat[]`（13、14）。
- 系统扩展与点名扩展的激活顺序、事件名和未验收项保持 [compatibility.md](./compatibility.md) §2–§6。虚拟化是否提前激活酒馆助手，仍待读到运行中的 `chat_virtualization_enabled` 后再核。
- 卢克之光、双马尾只验证启用字段；正文不执行（29）。
- 龙血玄黄保持未安装。`extension-store` 第一层目录是存储命名空间（30）。
- 不把扩展 DOM、iframe 或脚本放进 v1 的 `rows[].text`。`rich: true` 只表示交互留在 TT。

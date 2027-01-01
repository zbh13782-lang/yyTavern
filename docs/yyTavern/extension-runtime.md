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
2. 一致时由 Rust 宿主调用 `present_main_window`，窗口标签 `main`。
3. 窗口显示后再次核对当前聊天，身份变化则拒绝。仍一致时检查 `#rm_extensions_block`：若 `isTopLevelDrawerOpen` 已为真（`openDrawer` 且不带 `closedDrawer`），直接幂等成功，不再触发点击。若当前关闭，通过 `.drawer-opener[data-target="extensions-settings-button"]` 走既有 `doDrawerOpenClick` / `doNavbarIconClick` 路径，仅触发一次（`src/script.js`）。由于其他未固定顶栏抽屉处于打开状态且 `animation_duration > 0` 时，`doNavbarIconClick` 会先关闭其他抽屉并 `await delay(animation_duration)` 后再调用 `setTopLevelDrawerOpen(panel, true)`，点击返回并不代表抽屉已经打开；调用方须等待可观察打开终态（`tt-drawer-state-change` 或 `isTopLevelDrawerOpen` 为真且离开 `closedDrawer`）并再次复核当前目标仍一致后才计为成功。等待超时、抽屉处于 `resizing`、或终态仍关闭则失败；等待期间目标变化则按身份不符拒绝。不得在打开中途重复点击，也不得走会调用 `setTopLevelDrawerOpen(panel, false)` 的 `doNavbarIconClick` 关闭分支。不注入节点，不替换 `#send_textarea`，不另写 `extension_settings`。

`open -b` 仍只表示启动已安装正式库。它不携带投影 `target`，不能当作本动作。插件清单只显示安装与启用字段，不加载脚本。

## v2 扩展面板动作（评审稿）

主树未接入 v2。启动参数、`openExtensions` 的完整帧和回执以[协议草案](protocol-v2.md)为准。动作绑定到已确认快照的 `handle`、`epoch`、`revision`。窗口呈现前后均须复核当前会话；抽屉已打开时直接幂等，关闭时仅触发一次并等待可观察打开终态（含其他未固定抽屉异步切换延迟）且再核目标，超时或终态仍关回 `unavailable`，等待期间目标变更回 `identity`，按[执行与归属](protocol-v2.md#63-执行与归属)处理。现行 [v1](protocol.md) 保持只读，收到该动作按未知类型关闭连接。

## 验收

临时数据目录。不打开真实 `chats/`，不读密钥，不发模型请求，不运行用户脚本正文。

| 步骤 | 通过标准 |
| --- | --- |
| 父进程持有合成投影，且 WebView 的 `kind`、`id`、`chatId` 与之相同（抽屉原关闭，含其他未固定抽屉打开且 `animation_duration > 0` 的异步场景） | 标签 `main` 被 `show` 并获得焦点；仅触发一次打开后等待 `#rm_extensions_block` 进入 `openDrawer`（离开 `closedDrawer`）且再次复核目标未变才成功；中途不重复点击；未调用 `selectCharacterById` / `openGroupChat`；未启动第二个 `com.tauritavern.client` |
| 抽屉已经打开时再执行一次 | 复核目标后检测到已打开，直接幂等成功；抽屉保持打开；不重复点击；不进入 `doNavbarIconClick` 的关闭分支 |
| WebView 已在另一会话、当前没有聊天，或在异步打开等待期间切换目标 | 动作为拒绝并带提示（v2 回 `identity`）；不呈现为成功打开；无 `CHAT_CHANGED` / `CHAT_LOADED`；`chat[]` 与设置字节不变 |
| 开关缺失、抽屉 `resizing`、呈现失败、等待超时或终态仍关闭 | 动作为失败（v2 回 `unavailable`）；不写成成功打开；不重复点击反向关闭 |
| 插件页「打开原版扩展环境」 | 行为仍是 `open -b` 的正式库限制；不把它记为同一会话已打开 |
| 虚拟化默认 false | 未走 `activateRequiredChatSurfaceExtensions`；渲染条数不超过 `chat_truncation` |
| v1 管道 | 帧类型仍只有 [protocol.md](./protocol.md) §3 的七种；无 JS 字符串，无第二份聊天写入 |
| `openExtensions` | v2 仅为评审稿。v1 上出现该名字则连接按未知类型关闭。不存在接受路径、脚本或选择器的插件命令 |

## 其后的原生适配

这些仍只在主 WebView 里发生，原生只保留投影或拒绝写入。条目编号沿用 [parity.md](./parity.md)。

- 生成、停止、斜杠与宏走 JS 入口（08–11、20）。取消进入既有 AbortSignal。
- 编辑、滑动、删除使用消息模板上的原按钮，保存仍是 `chat[]`（13、14）。
- 系统扩展与点名扩展的激活顺序、事件名和未验收项保持 [compatibility.md](./compatibility.md) §2–§6。虚拟化是否提前激活酒馆助手，仍待读到运行中的 `chat_virtualization_enabled` 后再核。
- 卢克之光、双马尾只验证启用字段；正文不执行（29）。
- 龙血玄黄保持未安装。`extension-store` 第一层目录是存储命名空间（30）。
- 不把扩展 DOM、iframe 或脚本放进 v1 的 `rows[].text`。`rich: true` 只表示交互留在 TT。

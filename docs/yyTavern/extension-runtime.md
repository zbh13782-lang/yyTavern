# 扩展运行时交接

日期：2026-12-31。下一轮真实扩展适配只走这一条：扩展与脚本继续在已经运行的 TT 主 WebView 里执行。MyGo 承接当前聊天时，把该 WebView 呈现到同一会话的扩展面板。依据是 [compatibility.md](./compatibility.md)、[parity.md](./parity.md)、[protocol.md](./protocol.md) 与下文源码。本文不改代码。未读本机用户目录。

已决定：JS 与 DOM 的权威是同一 TT 进程里标签为 `main` 的 WebView。内置事件只经现有打开聊天与抽屉入口发出。插件清单和「打开原版扩展环境」不代替兼容。受限只读协议 v1 不增加通用 JS 执行、任意命令或第二份持久化。

## 现有入口

主窗口由 `create_main_window` 创建。桌面端先 `visible(false)`，恢复几何后再 `show` 与 `set_focus`（`src-tauri/crates/tauritavern/src/app/host/window.rs`）。之后的呈现统一走 `present_main_window`：`show`、`unminimize`、`set_focus`（`presentation/main_window_presenter.rs`）。调用处是单实例二次启动（`app/host/plugins.rs`）、Windows 托盘和通知点击。`hide()` 只出现在 Windows 关闭到托盘（`presentation/windows_tray.rs`）。

原生插件页按钮「打开原版扩展环境」执行 `/usr/bin/open -b com.tauritavern.client`，且仅当 `GOOS` 为 darwin、数据根等于正式 `default-user`（`native/plugins.go` 的 `openOfficialExtensionHost`）。单实例插件会因此再调用 `present_main_window`，不携带聊天身份，也不打开扩展抽屉。页面文案写明 yyTavern 不运行这些扩展。

扩展面板在同一页：抽屉 `#extensions-settings-button`，内容 `#rm_extensions_block`，两列 `#extensions_settings` 与 `#extensions_settings2`（`src/index.html`）。已有打开方式是 `.drawer-opener` 且 `data-target="extensions-settings-button"`。酒馆助手面板挂在 `#extensions_settings` 下的 `#tavern_helper`。输入框是 `#send_textarea`。消息按钮留在该页的消息模板里。

聊天虚拟化：`isChatVirtualizationEnabled()` 读已初始化的 `chat_virtualization_enabled`（`chat-virtualization-state.js`）。仓库默认状态文件里该值为 false（`src/tauri/web-host/default-state.json`）。为 true 时，`APP_READY` 之前调用 `activateRequiredChatSurfaceExtensions`（`src/script.js`）。该函数提前激活已启用的代码块渲染扩展，以及 manifest 含 `hooks.chatSurface` 的扩展（`src/scripts/extensions.js`）。硬编码能力是 JS-Slash-Runner 的 `js-slash-runner/message-runtime`（`tavern_helper.render.enabled !== false`）和 LittleWhiteBox。JS-Slash-Runner 的 manifest 只有 `hooks.activate`，没有 `chatSurface`。虚拟化关闭时，渲染条数是 `power_user.chat_truncation`，默认 100。扩展看到的会话切换来自 `getChatResult` 发出的 `CHAT_CHANGED`，其前有 `CHAT_LOADED`。角色入口是 `selectCharacterById(id, { chatFile })`，群聊入口是 `openGroupChat(groupId, chatId)`。

## 第一刀：返回同一会话的扩展面板

动作在父进程执行，不进入 v1 帧。父进程使用它已经持有的当前投影 `target`（`kind`、`id`、`chatId`，约束见 [protocol.md](./protocol.md) §4）。载荷只有这三项，不含路径、脚本或命令字符串。

1. 调用 `present_main_window`，窗口标签 `main`。
2. 页面把该 `target` 与已加载会话比较。已经是同一会话时不重新加载。角色不一致时只调用 `selectCharacterById`；群聊不一致时只调用 `openGroupChat`。由此发出既有的 `CHAT_LOADED` 与 `CHAT_CHANGED`。找不到对应角色或群时停止，不打开另一份聊天，不写设置。
3. 沿既有 `.drawer-opener` 打开 `#extensions-settings-button`。不注入节点，不替换 `#send_textarea`，不另写 `extension_settings`。

`open -b` 仍只表示启动已安装正式库。它不携带投影 `target`，不能当作本动作。插件清单只显示安装与启用字段，不加载脚本。

子进程按钮要发起这同一次点击，必须另有一个闭集动作。v1 把未知 `type` 视为非法并关闭连接（[protocol.md](./protocol.md) §7）。本轮不把该动作写入 v1。

请 Codex 决策：第一刀是否只做父进程侧（推荐，不改 v1）。若要求 MyGo 插件页按钮直接触发，需要在 v1 之外单定一个不含脚本的固定动作；证据是当前子进程只能写 v1 帧，而 v1 没有该类型。

## 验收

临时数据目录。不打开真实 `chats/`，不读密钥，不发模型请求，不运行用户脚本正文。

| 步骤 | 通过标准 |
| --- | --- |
| 父进程持有合成投影 `target` 后执行本动作 | 标签 `main` 被 `show` 并获得焦点；未启动第二个 `com.tauritavern.client` |
| WebView 已在该 `chatId` | 不调用 `selectCharacterById` / `openGroupChat`；`#rm_extensions_block` 离开 `closedDrawer`；`#send_textarea` 仍是原节点 |
| WebView 在另一会话 | 只经上述入口切到该 `target`，并出现一次 `CHAT_CHANGED`；抽屉随后打开 |
| `target` 无法解析 | 抽屉保持关闭，当前 `chat[]` 与设置文件字节不变 |
| 插件页「打开原版扩展环境」 | 行为仍是 `open -b` 的正式库限制；不把它记为同一会话已打开 |
| 虚拟化默认 false | 未走 `activateRequiredChatSurfaceExtensions`；渲染条数不超过 `chat_truncation` |
| v1 管道 | 帧类型仍只有 [protocol.md](./protocol.md) §3 的七种；无 JS 字符串，无第二份聊天写入 |

## 其后的原生适配

这些仍只在主 WebView 里发生，原生只保留投影或拒绝写入。条目编号沿用 [parity.md](./parity.md)。

- 生成、停止、斜杠与宏走 JS 入口（08–11、20）。取消进入既有 AbortSignal。
- 编辑、滑动、删除使用消息模板上的原按钮，保存仍是 `chat[]`（13、14）。
- 系统扩展与点名扩展的激活顺序、事件名和未验收项保持 [compatibility.md](./compatibility.md) §2–§6。虚拟化是否提前激活酒馆助手，仍待读到运行中的 `chat_virtualization_enabled` 后再核。
- 卢克之光、双马尾只验证启用字段；正文不执行（29）。
- 龙血玄黄保持未安装。`extension-store` 第一层目录是存储命名空间（30）。
- 不把扩展 DOM、iframe 或脚本放进 v1 的 `rows[].text`。`rich: true` 只表示交互留在 TT。

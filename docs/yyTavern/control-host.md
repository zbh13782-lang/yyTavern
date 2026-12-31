# 受限实验 v2 的 Rust 父端

日期：2027-01-01。帧以 `70539b0` 的 `docs/yyTavern/protocol-v2.md` 为准。扩展面板的执行约束以 `6c22aaf` 的 `docs/yyTavern/extension-runtime.md` 为准：动作留在标签 `main` 的 WebView，不加载聊天，不切回旧会话。v1 仍以 `docs/yyTavern/host.md` 和 `protocol.md` 为准。本文不改这两份协议。

本树从 `893cabd` 拉出，分支 `yy/control-host`。`yy/host` 不再提交。JS 归 #5，Go 子进程归 #19。这里只改 Rust 父端、宿主命令和本文件。

## 一条管道

v1 与 v2 共用 `yy-native-reader` 里的同一条状态机、同一处 `Child` 槽和同一条 `yy_publish_projection`。版本在父进程启动子进程时确定，不在连接上协商，也不另做一套回收。

| 宿主参数 | 子进程参数 | 帧的 `v` |
| --- | --- | --- |
| 无 | 不启动 |  |
| 只有 `--yy-native-reader` | 同目录 `yyTavern --tt-stdio` | 1。`ready` 仍只有 `v` 与 `type` |
| 只有 `--yy-native-reader-v2` | 同目录 `yyTavern --tt-stdio-v2` | 2。`ready` 另有固定的 `capabilities` |
| 两个参数都有 | 不启动 |  |

参数必须整段相等。`--yy-native-reader=1` 与 `--yy-native-reader-v2=1` 都不算。非 macOS 上两个启动函数都返回不支持，不创建进程。

`yy_native_reader_enabled()` 仍只表示 v1 参数出现过，不表示子进程存活，也不表示 v2。只开 v2 时它返回 `false`。`yy_publish_projection` 在 v2 子进程已经选定后仍接受投影，写出的 `snapshot`、`end`、`ack` 规则与 v1 相同，帧里的 `v` 为 2。未选定任一版本时返回 `false`，不启动进程。选定了但进程没起来或连接已关闭时返回错误，不返回 `true`。

两个宿主参数同时出现时按 v1 启动失败处理：`yy_native_reader_enabled()` 为 `true`，发布返回错误，两个子进程都不创建。

## 父端对动作做的事

v2 在与 v1 相同的 `hello`、`ready`、`subscribe`、`snapshot`、`ack`、`cancel`、`end` 之后，才接受 `openExtensions`、`send`、`stop`。`ready.capabilities` 固定为 `["openExtensions","send","stop"]`，顺序不另算。

父端只在同时满足这些条件时把动作交给页面：当前订阅已经写出快照，没有在途快照，最新 `ack` 已经核销，帧里的 `handle`、`epoch`、`revision` 等于这一已回执快照。`revision` 取快照上的修订，不是 `seq`。动作帧不带 `target`。所有者与 `chatId` 用已回执快照上的 `target`。

身份不符时写 `result`，`reason` 为 `identity`，不执行，不关闭连接。未知类型、未声明字段、错误方向、越界、`v` 与这条连接不符，仍关闭连接，不补 `end`。v1 连接上出现这三个动作名，按未知类型关闭。

下列 `send` 在进入通道之前就写 `result`，帧和日志都不含 `text`：

- trim 之后以 `/` 开头：`command`
- trim 之后为空：`unavailable`
- 已回执目标是群：`unavailable`

`stop` 在群目标上为 `unavailable`。群目标上的 `openExtensions` 仍可以进入页面复核。

`clientRequestId` 长度为 1 至 64，字符只含 `A-Za-z0-9_-`。同一条连接里同一个号码只执行一次。已有结果时把该结果再写一帧，仍不含 `text`。第一次还在执行时，不写第二笔结果，也不把第二次当作重试。被拒绝的号码不能再次发送。

`stop` 的 `generation` 必须是这一已回执三元组上已经 `accepted` 的那次发送。从未发出为 `unavailable`。代次不符为 `generation`。同一代次已经停止过时再写 `accepted`，不再把停止交给页面。`generation` 由页面在进入 `Generate` 时分配，父端只在页面回执 `message_sent` 之后写入 `accepted`。

日志可以有 `type`、`clientRequestId`、`handle`、`epoch`、`revision`、`generation`、`status`、`reason`。不记录 `text`、`author`、`id`、`chatId`。

## 通道

`yy_v2_bind` 只接受标签 `main` 的 WebView 交来的一对 Tauri `Channel`：宿主到页面，页面到宿主。参数没有动作名、正文、路径、脚本或选择器。v2 子进程未运行、调用者不是 `main`、或这条连接已经绑定过时，返回 `false`。第二次绑定不换通道。

宿主到页面的载荷带宿主分配的 `actionId`。页面回执只带 `actionId`、`status`、`reason`，以及 `send` 被接受时的 `generation`。对不上在途 `actionId` 的回执忽略。回执不含 `text`。

`present_main_window` 仍是现有函数。它只出现在 `openExtensions` 的路径上，并且只在第一次页面复核通过之后调用。插件公共 API、`window.__TAURITAVERN__.api` 和 v1 命令名单不增加动作入口。

页面侧的所有者复核、`createProvidedNormalSend`、`Generate('normal')`、`doDrawerOpenClick`、`stopGeneration` 由 #5 接。`--tt-stdio-v2` 的子进程由 #19 接。父端测试只用合成管道，不启动 `yyTavern`，不读用户目录，不发模型请求。

## 未决

请 Codex 决策。两处协议没有给出父端可执行的消息，当前代码不补字段。

1. `openExtensions` 要先由页面复核当前聊天，通过后父进程才调用 `present_main_window`，窗口显示后页面再复核一次，通过才打开抽屉。页面回执的 `status` 只有 `accepted` 和 `rejected`，没有“第一次复核已通过、请显示窗口”的取值。在这一个中间结果定下来之前，父端不调用 `present_main_window`，也不把 `openExtensions` 写成已经打开。

2. 一个 `send` 还没有页面回执时，另一个 `clientRequestId` 到达。协议只写了同一个号码：已有结果则重写该结果，仍在执行则不写第二笔。没有写不同号码是拒绝、忽略，还是可以并行。`stop` 把这一已回执三元组上已经 `accepted` 的发送当作一次。在这一定下来之前，父端只实现同号规则，不给另一个号码写 `result`，也不把它送进页面。

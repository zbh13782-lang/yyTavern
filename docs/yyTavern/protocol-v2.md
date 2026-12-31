# 原生协议 v2

日期：2027-01-01。本文定可与 v1 并存的下一版帧，供评审。v1 仍以 [protocol.md](./protocol.md) 为唯一约定，本文件不给 v1 增加字段、类型或启动参数。未改代码，未启动应用，未读用户目录。

已提交接线：主树页面投影在 `src/tauri/main/services/yy-live/native-reader.js`，经私有命令 `yy_publish_projection` 上报。宿主帧状态机在 `yy/host` 的 `0b1b095`（`yy-native-reader`：`v` 只能为 1，子进程参数只有 `--tt-stdio`，在途快照以 `ack` 的 `handle`、`epoch`、`seq` 核销）。子进程在 `yy/client` 的 `80c396b`（`native/live.go`：界面先应用快照再写 `ack`；取消点击只携带当时显示的 `handle` 与 `epoch`，空句柄与过期意图丢弃，未送出的旧点击被新点击替换）。普通文字发送的既有入口在 [generation.md](./generation.md)：`createProvidedNormalSend` 后调用 `Generate('normal')`。扩展面板的打开方式在 [extension-runtime.md](./extension-runtime.md)。

## 1. 边界

同一连接只使用一个版本。`--yy-native-reader` 仍只启动同目录 `yyTavern --tt-stdio`，帧保持 v1。v2 由父进程另外调用启动函数，参数只有 `--tt-stdio-v2`。两个参数同时出现时子进程不读管道并退出。v1 测试不传入 `--tt-stdio-v2`。

v2 不监听端口，不进入 `window.__TAURITAVERN__.api`，不提供可传入命令字符串、脚本、选择器或文件路径的调用。斜杠命令与多媒体不在本版动作里。

父进程与子进程同一次打包，双方内置同一份能力表。能力表不协商子集。

## 2. 握手与能力

编码、8 MiB 行上限、整数范围、路径字符规则与 [protocol.md](./protocol.md) §2、§4 相同。`v` 只能是 `2`。开头顺序仍是：子 `hello`，父 `ready`，子 `subscribe`。`hello` 与 `subscribe` 只有 `v` 与 `type`。

`ready` 在这两个字段之外只有 `capabilities`。数组必须逐项相等，顺序固定：

```json
["openExtensions","send","stop"]
```

缺项、多项、重排或类型不符，关闭连接。此后这条连接才能进入与 v1 相同的订阅、快照、确认、取消和结束。快照字段不变，`v` 为 2。

## 3. 动作的共同前提

三个动作都由子进程在 `subscribe` 之后发出。父进程只接受同时满足下列条件的一帧：

- 当前订阅已经写出快照，且没有在途快照。最新一帧的 `ack` 已经核销。
- 帧里的 `handle`、`epoch`、`revision` 等于这一已回执快照。`revision` 是快照上的修订，不是 `seq`。
- 该快照仍是子进程界面正在显示的一帧。子进程先应用快照，再写 `ack`；`ack` 未写完，或更新的快照已经画上界面，都不发送动作。
- 发送者是父进程本次拉起的那个 `--tt-stdio-v2` 子进程。

未 `ready`、尚无快照、在途未确认、三元组不一致、已 `end` 的旧 `handle`，父进程回结果，原因 `identity`，不执行动作。这些身份失败不关闭连接。未知类型、未声明字段、错误方向、越界和 `v` 不为 2，仍按 v1 第 7 节关闭连接。

动作帧不携带 `target`。父进程用已回执快照上的 `target` 作为所有者与 `chatId`。子进程不能在动作里另给一套身份。

## 4. 帧

子 → 父的新类型：

| `type` | `v` 与 `type` 之外的字段 |
| --- | --- |
| `openExtensions` | `handle`、`epoch`、`revision` |
| `send` | `handle`、`epoch`、`revision`、`clientRequestId`、`text` |
| `stop` | `handle`、`epoch`、`revision`、`generation` |

父 → 子的新类型只有 `result`。`text` 不出现在结果、日志、stderr 或追踪字段里。日志可以记录 `type`、`clientRequestId`、`handle`、`epoch`、`revision`、`generation`、`status`、`reason`。

`clientRequestId` 是非空字符串，长度 1 至 64，字符只含 `A-Za-z0-9_-`。`text` 是 JSON 字符串，整行仍受 8 MiB 限制。`generation` 是父进程页面在这次发送进入 `Generate` 时分配的正安全整数，子进程只回显结果里收到的值。

`result` 的字段按动作与 `status` 取齐，未列出的字段不得出现。`status` 只为 `accepted` 或 `rejected`。`reason` 只为 `identity`、`duplicate`、`command`、`generation`、`unavailable`。

| 动作与状态 | 字段 |
| --- | --- |
| `send` 且 `accepted` | `action`、`clientRequestId`、`status`、`generation` |
| `send` 且 `rejected` | `action`、`clientRequestId`、`status`、`reason` |
| `openExtensions` 且 `accepted` | `action`、`status` |
| `openExtensions` 且 `rejected` | `action`、`status`、`reason` |
| `stop` 且 `accepted` | `action`、`generation`、`status` |
| `stop` 且 `rejected` | `action`、`generation`、`status`、`reason` |

`action` 只为这三种动作名。

## 5. 完整帧

下列每行都以 LF 结束。标识与正文是合成值。

握手：

```json
{"v":2,"type":"hello"}
{"v":2,"type":"ready","capabilities":["openExtensions","send","stop"]}
{"v":2,"type":"subscribe"}
```

已回执的角色快照沿用 v1 的字段，`v` 为 2。子进程对它写 `ack` 之后才可以发送下列动作。`revision` 取该快照的 `1`。

```json
{"v":2,"type":"openExtensions","handle":"h-1","epoch":1,"revision":1}
{"v":2,"type":"result","action":"openExtensions","status":"accepted"}
```

普通文字。管道写完这一帧并不清空草稿。

```json
{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-1","text":"合成一句"}
{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":1}
```

同一次生成的停止：

```json
{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":1,"generation":1}
{"v":2,"type":"result","action":"stop","generation":1,"status":"accepted"}
```

身份不符时连接保持，草稿保留：

```json
{"v":2,"type":"send","handle":"h-1","epoch":1,"revision":1,"clientRequestId":"req-2","text":"合成一句"}
{"v":2,"type":"result","action":"send","clientRequestId":"req-2","status":"rejected","reason":"identity"}
```

以 `/` 开头的文本在父进程被拒绝，页面收不到这帧的正文：

```json
{"v":2,"type":"result","action":"send","clientRequestId":"req-3","status":"rejected","reason":"command"}
```

## 6. 执行

父进程校验帧之后，只把结构化动作写给标签 `main` 的 WebView。页面启动时调用一次私有命令 `yy_v2_bind`，参数只有两条 Tauri `Channel`：宿主到页面，页面到宿主。命令不接受动作名、正文、路径、脚本或选择器。v2 子进程未运行、WebView 不是 `main`，或这条连接已经绑定过时，命令返回 `false`。第二次绑定不能换掉通道。

通道上的发送载荷带有宿主分配的 `actionId`。页面回执只带 `actionId`、`status`、`reason` 和必要时的 `generation`，不带 `text`。与在途 `actionId` 对不上的回执忽略。子进程不能调用该命令。载荷不做结构化克隆，避免丢掉 `Generate` options 上的 symbol。

页面用快照里的所有者复核当前聊天，再执行。角色目标的 `characterId` 为 `target.id`，`groupId` 为空，`chatId` 为 `target.chatId`。群目标的 `groupId` 为 `target.id`，`characterId` 为空。复核使用 `captureChatIdentity` 与 `assertProvidedSendStillCurrent` 的同一比较。不一致则回 `identity`，不调用加载聊天的入口。

`openExtensions`：页面对当前聊天复核通过后，父进程调用 `present_main_window`。显示之后页面再复核一次，通过才按 `doDrawerOpenClick` 打开 `#extensions-settings-button`。该函数在抽屉已经打开时返回，因此重复帧保持打开，不走会关闭抽屉的图标点击。第二次复核不通过时不打开抽屉，结果为 `identity`。此时主窗口可能已经显示。不切回旧聊天，不发出 `CHAT_CHANGED` 或 `CHAT_LOADED`。

`send`：父进程先用与 `isChatInputSlashCommand` 相同的规则处理 `text`。trim 之后以 `/` 开头则结果为 `command`，不把正文写入通道。空字符串结果为 `unavailable`。群目标结果为 `unavailable`。通过后，页面在同一 JavaScript 上下文调用 `createProvidedNormalSend({ text, identity })`，再以 `type === 'normal'` 调用 `Generate`。`attachPendingFiles` 保持该入口已有的 `false`，不读 `#file_form_input`，不清 `#send_textarea`。

成功只认这次发送在 `sendMessageAsUser` 里发出的 `message_sent`。该事件位于 `saveChatConditional` 之后。父进程收到页面的这一回执才写 `accepted`，并带上这次 `Generate` 的 `generation`。管道写出 `send` 帧、通道送达、以及其后的 `user_message_rendered`，都不作为清空条件。`ChatChangedBeforeSendError`、写入前抛错、或没有 `message_sent`，结果为 `identity` 或 `unavailable`，不写 `generation`。

`stop`：`generation` 必须是这一已回执三元组上、已经 `accepted` 的那次发送。页面只在该代次仍是当前代次时调用一次 `stopGeneration()`。代次已被后续生成替换、从未发出、或已经因这一代次停止过，都不再调用 `stopGeneration()`。从未发出时结果为 `unavailable`；代次不符或已经停过时，不符为 `generation`，同一代次的重复停止回 `accepted` 且不再次中断。`result` 写出之前子进程还没有 `generation`，不能构造 `stop`。

## 7. 幂等与草稿

`clientRequestId` 在一条连接里只执行一次。第二次同号帧不进入页面。第一次已有结果时，父进程把该结果再写一帧，仍不包含 `text`。第一次还在执行时，不写第二笔结果，也不把第二次当作重试。被拒绝的号码不能用来再次发送；子进程要改用新的 `clientRequestId`。

子进程的输入草稿只在收到同号 `send` 结果且 `status` 为 `accepted` 时清空。`rejected`、连接关闭、身份变化、以及 `send` 帧已经写入管道，都留下草稿。未送出的新一次发送替换还停在本地的旧意图，替换不清空草稿。

`openExtensions` 没有草稿，重复执行保持抽屉打开。`stop` 的重复见上一节。

投影仍只由现有 `yy_publish_projection` 在消息已经进入 `chat[]` 之后发出。动作通道不另写一份快照，也不把待发送正文放进 `rows[].text`。

## 8. 接口

| 侧 | 入口 | 行为 |
| --- | --- | --- |
| Rust | 新的启动函数，参数仅 `--tt-stdio-v2` | 与 `stdio_command` 的 `--tt-stdio` 分开。`--yy-native-reader` 不调用它 |
| Rust | v2 会话 | 解析 `v=2`，维护在途与已回执修订，校验三元组后写通道。不记录 `text` |
| Rust | `present_main_window` | 只在 `openExtensions` 的第一次页面复核通过之后调用 |
| Rust | `yy_v2_bind` | 只登记主 WebView 的一对 `Channel`，返回布尔值 |
| JS | `yy-live` 里的通道回调 | 复核所有者与 `chatId`，调用本节列出的既有函数，回执不含正文 |
| JS | `createProvidedNormalSend`、`Generate('normal')` | 普通文字的唯一执行路径 |
| JS | `doDrawerOpenClick` | 扩展抽屉的唯一打开路径 |
| JS | `stopGeneration` | 仅当前代次调用一次 |
| Go | `--tt-stdio-v2` 下的 `serve` | `hello` 的 `v` 为 2，核对 `capabilities` 后 `subscribe` |
| Go | 动作发送 | 与 `80c396b` 的取消点击相同：只携带当前已显示且已写完 `ack` 的身份；发送另加该快照的 `revision`。过期意图丢弃 |

## 9. 验收

合成标识，临时数据。不打开真实聊天，不读密钥，不发模型请求，不运行用户脚本。

| 步骤 | 通过标准 |
| --- | --- |
| `--tt-stdio` 的 v1 帧 | `ready` 仍无其他字段；七种类型的读写与 [protocol.md](./protocol.md) §10 相同 |
| `--tt-stdio-v2` 握手 | `hello`、带固定 `capabilities` 的 `ready`、`subscribe`。能力表不一致则关闭 |
| 两个启动参数同时出现 | 子进程不读管道 |
| 已回执快照上的 `openExtensions` | `present_main_window` 之后抽屉离开 `closedDrawer`；再次执行仍打开；无聊天加载事件 |
| 三元组过期或在途未确认 | 结果 `identity`；不呈现为成功打开；不调用 `Generate`；草稿字节不变 |
| `send` 被 `message_sent` 接受 | 结果 `accepted` 且带 `generation`；草稿在这一结果之后才清空；日志与结果帧不含 `text` |
| 只写完 `send` 帧、或身份在写入前变化 | 草稿仍在；无第二份 `chat[]` |
| 同一 `clientRequestId` 再送 | 不第二次调用 `Generate`；已有结果则原样再写一帧 |
| trim 后以 `/` 开头、空文本、群目标、附件字段 | `/` 为 `command`，其余为 `unavailable` 或未声明字段关闭；不执行斜杠，不读文件输入 |
| `stop` 使用结果中的 `generation` | 只调用一次 `stopGeneration()`；另一代次的停止为 `generation`，且不调用该函数 |
| v1 连接上出现 `send` 或 `openExtensions` | 按未知类型关闭 |

## 10. 不可用

- 斜杠命令、继续生成、重新生成、滑动、安静生成、dry run、工具递归。
- 群聊上的 `send` 与 `stop`。群聊上的 `openExtensions` 仍按第 6 节复核后打开抽屉。
- 附件、图片、音频和其他多媒体字段。出现未声明字段则关闭连接。
- 选择器、脚本、扩展名、文件路径作为动作参数。
- 用动作切换或加载聊天。
- 在 `message_sent` 之前停止。此段没有发给子进程的 `generation`；页面内部失败仍走 `Generate` 已有的解锁。
- v1 子进程发送 v2 帧，或 v2 子进程发送 `v=1`。

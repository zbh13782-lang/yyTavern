# 原生协议 v2

日期：2027-01-01。本文记录已决定的 v2。v1 仍以 [protocol.md](./protocol.md) 为唯一约定，本文件不给 v1 增加字段、类型或启动参数。本轮只改本文，未改代码，未启动应用，未读用户目录。

已提交接线：主树页面投影在 `src/tauri/main/services/yy-live/native-reader.js`，经私有命令 `yy_publish_projection` 上报。宿主帧状态机在 `yy/host` 的 `0b1b095`（`yy-native-reader`：`v` 只能为 1，子进程参数只有 `--tt-stdio`，在途快照以 `ack` 的 `handle`、`epoch`、`seq` 核销）。子进程在 `yy/client` 的 `80c396b`（`native/live.go`：界面先应用快照再写 `ack`；取消点击只携带当时显示的 `handle` 与 `epoch`，空句柄与过期意图丢弃，未送出的旧点击被新点击替换）。普通文字发送的既有入口在 [generation.md](./generation.md)：`createProvidedNormalSend` 后调用 `Generate('normal')`。扩展面板的打开方式在 [extension-runtime.md](./extension-runtime.md)。

## 1. 边界

同一连接只使用一个版本。默认不启动原生子进程。

| 宿主参数 | 子进程 | 帧 |
| --- | --- | --- |
| 无 | 不启动 |  |
| 只有 `--yy-native-reader` | 同目录 `yyTavern --tt-stdio` | v1。`ready` 仍只有 `v` 与 `type` |
| 只有 `--yy-native-reader-v2` | 同目录 `yyTavern --tt-stdio-v2` | v2 |
| 两个都有 | 不启动 |  |

参数必须整段相等。`--yy-native-reader=1` 与 `--yy-native-reader-v2=1` 都不算。非 macOS 上两个启动函数都不创建子进程。v1 测试不传入 `--yy-native-reader-v2`，也不传入 `--tt-stdio-v2`。

子进程上 `--tt-stdio` 与 `--tt-stdio-v2` 同时出现时，不读管道并退出。两个版本不在同一连接上协商，也不从 v2 回退到 v1。

`yy_native_reader_enabled()` 仍只表示 `--yy-native-reader` 出现过，不表示子进程存活，也不表示 v2。只带 `--yy-native-reader-v2` 时它返回 false。两个宿主参数同时出现时，该函数为 true，`yy_publish_projection` 返回错误，两个子进程都不创建。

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

未 `ready`、尚无快照、在途未确认、三元组不一致、已 `end` 的旧 `handle`，父进程回结果，原因 `identity`，不执行动作。这些身份失败不关闭连接。未知类型、未声明字段、错误方向、越界和 `v` 不为 2，在宿主读入这帧时关闭连接，不把该帧送进页面。

动作帧不携带 `target`。父进程用已回执快照上的 `target` 作为所有者与 `chatId`。子进程不能在动作里另给一套身份。

## 4. 帧

子 → 父的新类型：

| `type` | `v` 与 `type` 之外的字段 |
| --- | --- |
| `openExtensions` | `handle`、`epoch`、`revision` |
| `send` | `handle`、`epoch`、`revision`、`clientRequestId`、`text` |
| `stop` | `handle`、`epoch`、`revision`、`generation` |

父 → 子的新类型只有 `result`。`status` 只有 `accepted` 与 `rejected`，没有中间值。`text` 不出现在结果、日志、stderr 或追踪字段里。日志可以记录 `type`、`clientRequestId`、`handle`、`epoch`、`revision`、`generation`、`status`、`reason`。日志不记录 `text`、`author`、`id`、`chatId`。

`clientRequestId` 是非空字符串，长度 1 至 64，字符只含 `A-Za-z0-9_-`。`text` 是 JSON 字符串，整行仍受 8 MiB 限制。`generation` 是父进程页面在这次发送进入 `Generate` 时分配的正安全整数，子进程只回显结果里收到的值。

`result` 的字段按动作与 `status` 取齐，未列出的字段不得出现。`reason` 只为 `identity`、`duplicate`、`command`、`generation`、`unavailable`。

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

前一笔 `send` 还没有最终 `result` 时，另一 `clientRequestId` 立刻得到拒绝。前一笔继续等待自己的结果：

```json
{"v":2,"type":"result","action":"send","clientRequestId":"req-4","status":"rejected","reason":"unavailable"}
```

## 6. 执行

归属：`yy_v2_bind`、`yy_v2_present`、回执写入和子进程生命周期由 #18 实现。`APP_READY` 之后的页面调用、通道回调和三个动作的执行由 #5 实现。`--tt-stdio-v2` 子进程由 #19 实现。子进程不调用这两个命令。

页面在 `APP_READY` 之后调用一次 `yy_v2_bind`。JS 调用形如 `invoke('yy_v2_bind', { toPage, toHost })`。`toPage` 是宿主到页面的 Tauri `Channel`，`toHost` 是页面到宿主的 `Channel`。命令不接受动作名、正文、路径、脚本或选择器。v2 子进程未运行、调用者不是标签 `main`、或这条连接已经绑定过时，返回 `false`。第二次绑定不能换掉通道。载荷不做结构化克隆，避免丢掉 `Generate` options 上的 symbol。

宿主到页面的载荷只含下表的键。`actionId` 由宿主分配，规则与 `clientRequestId` 相同：长度 1 至 64，字符只含 `A-Za-z0-9_-`。`target` 是已回执快照上的 `{kind,id,chatId}`，不从子进程动作帧读取。

| 动作 | 载荷键 |
| --- | --- |
| `openExtensions` | `actionId`、`action`、`target` |
| `send` | `actionId`、`action`、`target`、`text` |
| `stop` | `actionId`、`action`、`target`、`generation` |

页面到宿主的回执只含 `actionId`、`status`，拒绝时另有 `reason`，以及下表中的 `generation`。回执不含 `text`。

| 回执 | 键 |
| --- | --- |
| `openExtensions` 且 `accepted` | `actionId`、`status` |
| `openExtensions` 且 `rejected` | `actionId`、`status`、`reason` |
| `send` 且 `accepted` | `actionId`、`status`、`generation` |
| `send` 且 `rejected` | `actionId`、`status`、`reason` |
| `stop` 且 `accepted` 或 `rejected` | `actionId`、`status`、`generation`；拒绝时另有 `reason` |

对不上在途 `actionId` 的回执忽略。在途动作的回执没有 `status` 时，宿主把这一等待结束为 `rejected`，`reason` 为 `unavailable`，不写成 `accepted`。已 `end` 的 `handle` 上迟到的页面回执由宿主丢弃，不写 `result`。

页面用载荷里的 `target` 复核当前聊天，再执行。投影里角色目标的 `id` 是 avatar 文件名，群目标的 `id` 是群标识。复核比较这一组 `kind`、`id`、`chatId`。构造 `createProvidedNormalSend` 时，`characterId` 取同一次读取里的 `thisChid`，`groupId` 为空，`chatId` 为 `target.chatId`。群目标的 `groupId` 为 `target.id`，`characterId` 为空。这次读取和 `createProvidedNormalSend` 之间不再 `await`。若中间发生 `await`，必须重新读取并再次核对，通过后才构造发送。不一致则回 `identity`，不调用加载聊天的入口。

`openExtensions`：页面先按投影身份复核。通过后只调用 `invoke('yy_v2_present', { actionId })`。Rust 同时核对调用者是 `main`、`actionId` 属于正在进行的这一次 `openExtensions`、以及该动作的 `handle`、`epoch`、`revision` 仍等于当前已回执快照。核对通过后调用既有 `present_main_window`。核对与呈现都成功时命令返回 `true`。任一不成立或呈现失败时返回 `false`，不打开抽屉。返回 `true` 之后，页面再次核对身份，通过才按 `doDrawerOpenClick` 打开 `#extensions-settings-button`。该函数在抽屉已经打开时返回，因此重复帧保持打开，不走会关闭抽屉的图标点击。`accepted` 只表示第二次核对已通过并且这次打开调用已经发生。第一次核对通过不写 `result`。命令返回 `false`、调用失败或找不到开关时，结果为 `unavailable`，不点击。第二次核对失败时不打开抽屉，结果为 `identity`。此时主窗口可能已经显示。不切回旧聊天，不发出 `CHAT_CHANGED` 或 `CHAT_LOADED`。

`send`：父进程先用与 `isChatInputSlashCommand` 相同的规则处理 `text`。trim 之后以 `/` 开头则结果为 `command`，不把正文写入通道。空字符串结果为 `unavailable`。群目标结果为 `unavailable`。通过后，页面在同一 JavaScript 上下文调用 `createProvidedNormalSend({ text, identity })`，再以 `type === 'normal'` 调用 `Generate`。`attachPendingFiles` 保持该入口已有的 `false`，不读 `#file_form_input`，不清 `#send_textarea`。

成功只认这次发送在 `sendMessageAsUser` 里发出的 `message_sent`。该事件位于 `saveChatConditional` 之后。父进程收到页面的这一回执才写 `accepted`，并带上这次 `Generate` 的 `generation`。管道写出 `send` 帧、通道送达、以及其后的 `user_message_rendered`，都不作为清空条件。`ChatChangedBeforeSendError`、写入前抛错、或没有 `message_sent`，结果为 `identity` 或 `unavailable`，不写 `generation`。

`stop`：`generation` 必须是这一已回执三元组上、已经 `accepted` 的那次发送。页面只在该代次仍是当前代次时调用一次 `stopGeneration()`。代次已被后续生成替换、从未发出、或已经因这一代次停止过，都不再调用 `stopGeneration()`。从未发出时结果为 `unavailable`；代次不符时结果为 `generation`；同一代次的重复停止回 `accepted` 且不再次中断。`result` 写出之前子进程还没有 `generation`，不能构造 `stop`。

## 7. 幂等与草稿

`clientRequestId` 在一条连接里只执行一次。第二次同号帧不进入页面。第一次已有结果时，父进程把该结果再写一帧，仍不包含 `text`。第一次还在执行时，不写第二笔同号结果，也不把第二次当作重试。被拒绝的号码不能用来再次发送；子进程要改用新的 `clientRequestId`。

另一号码且种类相同的动作，在前一笔尚未写出最终 `result` 时，宿主立刻为这一新号码写 `rejected`，`reason` 为 `unavailable`，不送进页面，不替换前一笔。`openExtensions` 没有 `clientRequestId`；前一次打开还没有最终 `result` 时，后一帧按同一规则拒绝。子进程在等待某一种动作的最终 `result` 期间，不再发出同一种动作。

子进程的输入草稿只在收到同号 `send` 结果且 `status` 为 `accepted` 时清空。`rejected`、连接关闭、身份变化、以及 `send` 帧已经写入管道，都留下草稿。未送出的新一次发送替换还停在本地的旧意图，替换不清空草稿。已经写出、正在等待结果的一笔不被后来的点击替换。

`openExtensions` 没有草稿，重复执行保持抽屉打开。`stop` 的重复见上一节。

投影仍只由现有 `yy_publish_projection` 在消息已经进入 `chat[]` 之后发出。动作通道不另写一份快照，也不把待发送正文放进 `rows[].text`。

## 8. 接口

| 侧 | 入口 | 行为 |
| --- | --- | --- |
| Rust | `--yy-native-reader-v2` | 只启动 `--tt-stdio-v2`。`--yy-native-reader` 不调用它。默认两个参数都不启用 v2 |
| Rust | v2 会话 | 解析 `v=2`，维护在途与已回执修订，校验三元组后写通道。不记录 `text` |
| Rust | `yy_v2_bind` | 参数只有 `toPage`、`toHost` 两条 `Channel`。只登记标签 `main`，返回布尔值 |
| Rust | `yy_v2_present` | 参数只有 `actionId`。核对 `main`、活跃三元组与正在进行的同一次 `openExtensions` 后调用 `present_main_window`，成功返回 `true` |
| Rust | 回执 | 按第 6 节把页面回执写成 `result`。无 `status` 结束为 `unavailable`。已结束 `handle` 的迟到回执丢弃 |
| JS | `APP_READY` 后的通道回调 | 调用 `yy_v2_bind`，复核 `target`，执行第 6 节的函数。回执不含正文 |
| JS | `createProvidedNormalSend`、`Generate('normal')` | `characterId` 用同一次读取的 `thisChid`。普通文字的唯一执行路径 |
| JS | `yy_v2_present` 与 `doDrawerOpenClick` | 扩展抽屉的唯一打开路径。`present_main_window` 不由页面直接调用 |
| JS | `stopGeneration` | 仅当前已接受代次调用一次 |
| Go | `--tt-stdio-v2` 下的 `serve` | `hello` 的 `v` 为 2，核对 `capabilities` 后 `subscribe` |
| Go | 动作发送 | 只携带当前已显示且已写完 `ack` 的 `handle`、`epoch`、`revision`。等待最终 `result` 期间不再发同一种动作 |

## 9. 验收

合成标识，临时数据。不打开真实聊天，不读密钥，不发模型请求，不运行用户脚本。

| 步骤 | 通过标准 |
| --- | --- |
| 无宿主参数，或只有 `--yy-native-reader` | 不进入 v2。后者的 `--tt-stdio` 帧与 [protocol.md](./protocol.md) §10 相同 |
| 只有 `--yy-native-reader-v2` | 子进程参数只有 `--tt-stdio-v2`。握手为 `hello`、带固定 `capabilities` 的 `ready`、`subscribe` |
| 两个宿主参数，或子进程两个 stdio 参数 | 不创建可读的 v2 管道 |
| `yy_v2_bind` | 只接受 `toPage` 与 `toHost`。非 `main`、未运行 v2、重复绑定返回 `false`，通道不更换 |
| 已回执快照上的 `openExtensions` | 第一次复核后 `yy_v2_present({actionId})` 返回 `true`，随后抽屉离开 `closedDrawer`；再次执行仍打开；无聊天加载事件；无中间 `status` |
| `yy_v2_present` 返回 `false` 或第二次复核失败 | 结果为 `unavailable` 或 `identity`；不点击抽屉；不写成 `accepted` |
| 三元组过期或在途未确认 | 结果 `identity`；不呈现为成功打开；不调用 `Generate`；草稿字节不变 |
| `send` 被 `message_sent` 接受 | 结果 `accepted` 且带 `generation`；`characterId` 来自构造当时的 `thisChid`；草稿在这一结果之后才清空；日志与结果帧不含 `text` |
| 只写完 `send` 帧、或身份在写入前变化 | 草稿仍在；无第二份 `chat[]` |
| 同一 `clientRequestId` 再送 | 不第二次调用 `Generate`；已有结果则原样再写一帧 |
| 另一 `clientRequestId` 的同类动作在前一笔未完成时到达 | 新号码立刻 `rejected` / `unavailable`；前一笔不被替换，并继续等待自己的结果 |
| 回执没有 `status` | 等待结束为 `rejected` / `unavailable`，不写成 `accepted` |
| 已 `end` 的 `handle` 上迟到回执 | 宿主丢弃，不写 `result` |
| trim 后以 `/` 开头、空文本、群目标、附件字段 | `/` 为 `command`，其余为 `unavailable` 或未声明字段关闭；不执行斜杠，不读文件输入 |
| `stop` 使用已经 `accepted` 的 `generation` | 只调用一次 `stopGeneration()`；另一代次的停止为 `generation`，且不调用该函数 |
| v1 连接上出现 `send` 或 `openExtensions` | 按未知类型关闭 |

## 10. 不可用

- 斜杠命令、继续生成、重新生成、滑动、安静生成、dry run、工具递归。
- 群聊上的 `send` 与 `stop`。群聊上的 `openExtensions` 仍按第 6 节复核后打开抽屉。
- 附件、图片、音频和其他多媒体字段。出现未声明字段则在宿主读入时关闭连接。
- 选择器、脚本、扩展名、文件路径作为动作参数。
- 用动作切换或加载聊天。
- 在 `message_sent` 之前停止。此段没有发给子进程的 `generation`；页面内部失败仍走 `Generate` 已有的解锁。
- 前一笔同类动作尚未有最终 `result` 时，再送另一笔并让它停在无结果的状态。
- v1 子进程发送 v2 帧，或 v2 子进程发送 `v=1`。

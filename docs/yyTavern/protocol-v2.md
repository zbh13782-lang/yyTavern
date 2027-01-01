# 原生协议 v2（评审稿）

主树尚未接入 v2。现行约定仍为[只读协议 v1](protocol.md)，其启动参数、帧和序号规则不变。以下 v2 接口和验收条件供评审，合入与验证范围见[交接表](handoff.md)。

[页面投影](live.md)通过私有命令 `yy_publish_projection` 上报，由 [Rust 宿主](host.md)管理订阅，[Go 子进程](client.md)显示快照后确认。v2 拟复用该链路和 TT 的[普通发送](generation.md)、[扩展面板](extension-runtime.md)入口。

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

宿主先按 v1 §7 的结构规则检查管道输入，版本值改为 2。未知类型、未声明字段、错误方向或越界均关闭连接。对已 `end` 的句柄丢弃后续动作和回执，不写任何 `result`，即使已有可重放的结果。握手顺序错误仍按 v1 §6 关闭。订阅后新动作身份失败（尚无快照、在途未确认或三元组不符）回 `rejected` / `identity`，不执行、不关闭连接。同一活动订阅已登记的发送重试优先按 §7 处理，不作为新动作重新校验修订。

动作帧不携带 `target`。父进程用已回执快照上的 `target` 作为所有者与 `chatId`。子进程不能在动作里另给一套身份。

## 4. 帧

子 → 父的新类型：

| `type` | `v` 与 `type` 之外的字段 |
| --- | --- |
| `openExtensions` | `handle`、`epoch`、`revision` |
| `send` | `handle`、`epoch`、`revision`、`clientRequestId`、`text` |
| `stop` | `handle`、`epoch`、`revision`、`generation` |

父 → 子的新类型只有 `result`。`status` 只有 `accepted` 与 `rejected`，没有中间值。`text` 不出现在结果、日志、stderr 或追踪字段里。日志可以记录 `type`、`clientRequestId`、`handle`、`epoch`、`revision`、`generation`、`status`、`reason`。日志不记录 `text`、`author`、`id`、`chatId`。

`clientRequestId` 是非空字符串，长度 1 至 64，字符只含 `A-Za-z0-9_-`。`text` 是 JSON 字符串，整行仍受 8 MiB 限制。`generation` 是 TT 页面为一次用户级普通生成分配的正安全整数，子进程只回显结果里收到的值。

`result` 除 `v`、`type` 外的字段按动作与 `status` 取齐，未列出的字段不得出现。`reason` 只为 `identity`、`duplicate`、`command`、`generation`、`unavailable`。

| 动作与状态 | 字段 |
| --- | --- |
| `send` 且 `accepted` | `action`、`clientRequestId`、`status`、`generation` |
| `send` 且 `rejected` | `action`、`clientRequestId`、`status`、`reason` |
| `openExtensions` 且 `accepted` | `action`、`status` |
| `openExtensions` 且 `rejected` | `action`、`status`、`reason` |
| `stop` 且 `accepted` | `action`、`generation`、`status` |
| `stop` 且 `rejected` | `action`、`generation`、`status`、`reason` |

`action` 只为这三种动作名。`result` 没有 `seq`，也不产生 `ack`。按 v1 §4、§6、§11，订阅从 `snapshot.seq = 1` 开始，首次结果和重放均不占用序号、不推进 `revision`。若最后写出的快照序号为 1，中间写出任意次结果，下一帧快照或直接结束的 `end.seq` 仍为 2。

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

同一活动订阅上，若宿主在结果仍保留时再次收到上面的 `req-1`，只重放下列一帧。Go 已核销该结果时保留当前输入，不再清空草稿。

```json
{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":1}
```

同一次生成的停止（假设仍在生成且快照修订未变）：

```json
{"v":2,"type":"stop","handle":"h-1","epoch":1,"revision":1,"generation":1}
{"v":2,"type":"result","action":"stop","generation":1,"status":"accepted"}
```

以下各例相互独立。活动会话身份不符时连接保持，草稿保留：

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

### 6.1 内部调用与方向

主树 [Cargo.lock](../../src-tauri/Cargo.lock) 锁定 Tauri 2.12.3。本机依赖 `tauri-2.12.3/src/ipc/channel.rs:110–114,458–479` 中，Rust 从页面回调 ID 构造 `Channel`，由 Rust 调用 `send`。同版本 `scripts/bundle.global.js` 的页面端提供 `onmessage` 和回调 ID 序列化，没有发往 Rust 的 `send`。[仓库桥接](../../src/tauri-bridge.js)也用 `new Channel(onmessage)`。[类型声明](../../src/types.d.ts)将 `__TAURI__` 声明为 `any`，无法在类型检查时发现方向错误。第二条 Channel 仍只注册另一个页面回调，宿主收不到动作结果。

页面在 `APP_READY` 后调用一次 `invoke('yy_v2_bind', { toPage })`。唯一的 Channel 只从宿主送动作到页面。v2 子进程未运行、调用 WebView 非 `main` 或同一连接重复绑定时返回 `false`，不替换已有通道。页面有最终结果时单独调用 `invoke('yy_v2_result', { result })`。窗口呈现仅用 `invoke('yy_v2_present', { actionId })`。三个入口仅供 TT 内部使用，参数只允许所列字段，不注册公开 API 或通用命令。Go 只用管道。

Rust 从 Tauri 调用上下文取得实际 WebView，检查标签 `main` 与所属活动连接。绑定后，呈现和回执还须匹配该 WebView 的有效绑定及本次在途 `actionId`。不接受页面自报的来源、会话或动作类型。宿主保存动作对应的绑定、句柄、代次、修订和目标；同一绑定存续期间不得复用仍可能收到迟到回执的标识。

例如页面确认 `req-1` 对应的用户消息已发送时，只传宿主分配的页面动作标识与终态字段。宿主自行关联管道请求号。

```js
await invoke('yy_v2_result', {
    result: { actionId: 'a-1', status: 'accepted', generation: 1 },
});
```

### 6.2 动作与最终回执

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

宿主按以下顺序处理页面回执。

1. 按 §6.1 检查调用者和绑定，再按 `actionId` 查在途动作。页面重载使旧绑定失效，离开会话使旧目标上的动作失效。拒收失效、未知或已核销的回执，不消耗其他等待。重载后即使标签仍是 `main`，旧回执也不得归到新绑定。
2. 用宿主记录确认原 `handle`、`epoch` 和 `target` 仍然有效。动作开始时校验 §3 的修订，呈现时另按 §6.3 复核。同一目标的消息写入可推进快照修订，回执不允许改绑到另一目标。已结束句柄直接丢弃。
3. 按在途动作检查上表的精确字段、类型、枚举和代次。拒绝多余字段。能归属到有效在途动作的异常回执（包括缺少 `status`）结束为 `rejected` / `unavailable`。成功打开还要求该动作的呈现已经成功。停止回执的代次须与请求一致。
4. 终态只核销一次。核销和管道写出与 `end` 按同一订阅串行处理，写出前再检查句柄。若 `end` 已先写出，丢弃结果。页面重复调用不再写帧。§7 的重放仅由子进程同号请求触发。

### 6.3 执行与归属

页面用载荷里的 `target` 复核当前聊天，再执行。投影里角色目标的 `id` 是 avatar 文件名，群目标的 `id` 是群标识。复核比较这一组 `kind`、`id`、`chatId`。构造 `createProvidedNormalSend` 时，`characterId` 取同一次读取里的 `thisChid`，`groupId` 为空，`chatId` 为 `target.chatId`。这次读取和 `createProvidedNormalSend` 之间不再 `await`。若中间发生 `await`，必须重新读取并再次核对，通过后才构造发送。不一致则回 `identity`，不调用加载聊天的入口。

`openExtensions`：页面先按投影身份复核。通过后只调用 `invoke('yy_v2_present', { actionId })`。Rust 按 §6.1 检查调用者与绑定，并核对 `actionId` 属于正在进行的这一次 `openExtensions`，且该动作的 `handle`、`epoch`、`revision` 仍等于当前已回执快照。核对通过后调用既有 `present_main_window`。核对与呈现都成功时命令返回 `true`。任一不成立或呈现失败时返回 `false`，不打开抽屉。返回 `true` 之后，页面再次核对身份，通过才按 `doDrawerOpenClick` 打开 `#extensions-settings-button`。该函数在抽屉已经打开时返回，因此重复帧保持打开，不走会关闭抽屉的图标点击。`accepted` 只表示第二次核对已通过且抽屉已打开或保持打开。第一次核对通过不写 `result`。命令返回 `false`、调用失败、找不到开关或操作后抽屉仍关闭时，结果为 `unavailable`。第二次核对失败时不打开抽屉，结果为 `identity`。此时主窗口可能已经显示。不切回旧聊天，不发出 `CHAT_CHANGED` 或 `CHAT_LOADED`。

`send`：父进程先用与 `isChatInputSlashCommand` 相同的规则处理 `text`。trim 之后以 `/` 开头则结果为 `command`，不把正文写入通道。空字符串结果为 `unavailable`。群目标结果为 `unavailable`。通过后，页面先核身份，再检查是否已有生成在执行。已有生成时拒绝为 `unavailable`。进入可能让出执行权的操作前登记发送，避免二次进入。在同一 JavaScript 上下文调用 `createProvidedNormalSend({ text, identity })`，再以 `type === 'normal'` 调用 `Generate`。`attachPendingFiles` 保持该入口已有的 `false`，不读 `#file_form_input`，不清 `#send_textarea`。

成功只认这次发送在 `sendMessageAsUser` 里发出的 `message_sent`。该事件位于 `saveChatConditional` 之后。父进程收到页面的这一回执才写 `accepted`，并带上这次 `Generate` 的 `generation`。管道写出 `send` 帧、通道送达、以及其后的 `user_message_rendered`，都不作为清空条件。`ChatChangedBeforeSendError`、写入前抛错、或没有 `message_sent`，结果为 `identity` 或 `unavailable`，不写 `generation`。

`accepted` 确认用户消息已发送，生成仍可能继续。页面以一次用户发起的普通生成为单位维护 `generation`。工具调用导致的递归 `Generate` 沿用同一归属，不重新发送用户输入，不分配新代次，也不再回执。直到实际生成结束，另一号码的 `send` 均拒绝为 `unavailable`。宿主可直接拒绝未核销期间的并发请求；核销后的实际运行状态由页面检查。

`stop` 仍须通过 §3 的当前快照检查。宿主只转发同一活动会话已接受的 `send` 所属的 `generation`。同一会话后续快照可更新修订，生成归属不随之转移。页面先复核身份，再确认当前执行仍属于该用户级生成，才可调用一次 `stopGeneration()`。尚未接受、已经结束或无法确认归属时拒绝为 `unavailable`，代次不匹配时拒绝为 `generation`。同一活动会话内已核销的成功停止请求优先按重试处理，沿用原成功结果，不再中断。停止请求获回执不作为生成已结束的依据。

## 7. 幂等与草稿

`clientRequestId` 仅标识 `send`，在一条连接内不得复用来发起新业务。宿主的 `actionId` 只关联页面调用，`generation` 只标识用户级生成。三者均不替代快照序号。

| 情况 | 处理 |
| --- | --- |
| 同一活动 `handle`、`epoch` 上重试同一在途发送 | 宿主静默等待原结果，不再投递，不写第二笔结果 |
| 同一发送已核销，结果仍在记忆范围内 | 仅向原活动订阅重放原 `result`，包括拒绝结果。按 §4 不分配 `seq`，不重新执行 |
| 同一号码在其他会话出现 | 已结束句柄按 §3 丢弃。新会话复用旧号时拒绝为 `duplicate`，不移交原结果，不执行 |
| 另一号码的发送在前一笔未核销或生成仍在运行时到达 | 新号码得到 `rejected` / `unavailable`，不得替换第一笔或中断原生成 |
| Go 收到同一活动订阅内已核销发送的重放 | 对照请求号和完整终态字段。完全一致则幂等丢弃，连接保持，不更改草稿、生成归属或新请求。矛盾结果按协议错误拒绝 |
| 订阅结束、跨会话或无法对应当前请求的结果 | 结束时撤销旧等待。旧结果不得清除草稿、核销新请求或改变新会话，`changed` 后等待下一快照期间也不例外 |

父子两端的已完成记录必须有界，仅保留核销所需标识与终态，不保存正文。在途请求不能被完成记录挤出。记录过期后禁止重新投递业务动作或推定成功，无法确认的重放不得改变状态。现有任意字符串 ID 的判定限制见 §11。

Go 等待最终结果期间不再发同类动作。宿主收到在途期间另一笔 `openExtensions` 时拒绝为 `unavailable`，不替换原动作。该动作没有请求号，不套用发送重放规则。停止按 §6.3 处理。

仅当首次核销本会话同号 `send` 的 `accepted`，且输入仍为发出时的草稿，Go 才清空该草稿。拒绝、断开、身份变化或仅写完请求均保留草稿。新的点击只能替换尚未发出的本地意图。

投影仍只由现有 `yy_publish_projection` 在消息已经进入 `chat[]` 之后发出。动作通道不另写一份快照，也不把待发送正文放进 `rows[].text`。

## 8. 接口

| 侧 | 入口 | 行为 |
| --- | --- | --- |
| Rust | `--yy-native-reader-v2` | 只启动 `--tt-stdio-v2`。`--yy-native-reader` 不调用它。默认两个参数都不启用 v2 |
| Rust | v2 会话 | 解析 `v=2`，维护在途与已回执修订，校验三元组后写通道。不记录 `text` |
| Rust | `yy_v2_bind` | 仅接收 `toPage`，绑定规则见 §6.1 |
| Rust | `yy_v2_present` | 参数只有 `actionId`。核对 `main`、活跃三元组与正在进行的同一次 `openExtensions` 后调用 `present_main_window`，成功返回 `true` |
| Rust | `yy_v2_result` | 仅接收 `result`，按 §6.2 校验并核销 |
| JS | `APP_READY` 后的通道回调 | 调用 `yy_v2_bind`，复核 `target`，按 §6.3 执行，由 `yy_v2_result` 回传终态 |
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
| `yy_v2_bind` | 只接受 `toPage`。非 `main`、未运行 v2、重复绑定返回 `false`，通道不更换 |
| 已回执快照上的 `openExtensions` | 第一次复核后 `yy_v2_present({actionId})` 返回 `true`，随后抽屉离开 `closedDrawer`；再次执行仍打开；无聊天加载事件；无中间 `status` |
| `yy_v2_present` 返回 `false` 或第二次复核失败 | 结果为 `unavailable` 或 `identity`；不点击抽屉；不写成 `accepted` |
| 三元组过期或在途未确认 | 结果 `identity`；不呈现为成功打开；不调用 `Generate`；草稿字节不变 |
| `send` 被 `message_sent` 接受 | 结果 `accepted` 且带 `generation`；`characterId` 来自构造当时的 `thisChid`；草稿在这一结果之后才清空；日志与结果帧不含 `text` |
| 只写完 `send` 帧、或身份在写入前变化 | 草稿仍在；无第二份 `chat[]` |
| 同一 `clientRequestId` 再送 | 不第二次调用 `Generate`；在途静默，已完成且记录有效时重放，快照序号不变 |
| 另一 `clientRequestId` 的同类动作在前一笔未完成时到达 | 新号码立刻 `rejected` / `unavailable`；前一笔不被替换，并继续等待自己的结果 |
| 非绑定页面、重载或离开后的旧回执、重复页面回执 | 不核销新动作，不写第二次终态 |
| 同一活动订阅已核销后收到匹配重放，再收到矛盾结果 | 匹配时保持连接且不清新草稿，冲突时拒绝，不改变已核销结果 |
| 用户消息已接受，工具递归尚在执行 | 新发送拒绝为 `unavailable`，停止只作用于原用户级生成 |
| 回执没有 `status` | 等待结束为 `rejected` / `unavailable`，不写成 `accepted` |
| 已 `end` 的 `handle` 上迟到回执 | 宿主丢弃，不写 `result` |
| trim 后以 `/` 开头、空文本、群目标、附件字段 | `/` 为 `command`，其余为 `unavailable` 或未声明字段关闭；不执行斜杠，不读文件输入 |
| `stop` 使用已经 `accepted` 的 `generation` | 只调用一次 `stopGeneration()`；另一代次的停止为 `generation`，且不调用该函数 |
| v1 连接上出现 `send` 或 `openExtensions` | 按未知类型关闭 |

## 10. 不可用

- 斜杠命令、继续生成、重新生成、滑动、安静生成、dry run，以及从子进程直接发起工具递归。
- 群聊上的 `send` 与 `stop`。群聊上的 `openExtensions` 仍按第 6 节复核后打开抽屉。
- 附件、图片、音频和其他多媒体字段。出现未声明字段则在宿主读入时关闭连接。
- 选择器、脚本、扩展名、文件路径作为动作参数。
- 用动作切换或加载聊天。
- 在 `message_sent` 之前停止。此段没有发给子进程的 `generation`；页面内部失败仍走 `Generate` 已有的解锁。
- 前一笔同类动作尚未有最终 `result` 时，再送另一笔并让它停在无结果的状态。
- v1 子进程发送 v2 帧，或 v2 子进程发送 `v=1`。

## 11. 评审问题

- **有界去重**。§4 允许任意合法字符串，未定义单调顺序。淘汰记录后，宿主无法仅凭号码区分过期重试和首次请求。需要确定有界记忆的上限、过期识别与无法识别时的处理，不能把缓存未命中直接当成新发送。
- **跨会话关联**。`result` 不携带句柄。`openExtensions` 无请求号，`stop` 仅回显代次。若旧结果违反顺序在新会话同类等待期间到达，Go 缺少独立判据。需核实宿主串行写出和失效处理能否排除歧义。
- **绑定与失效**。同一 `main` 内的脚本共享调用环境，标签无法鉴别具体脚本。需核实重载通知、失效时未决动作如何结束，以及一次绑定限制下如何恢复。不得用 JS 自报来源解决。v1 的 `yy_native_reader_enabled()` 在仅启用 v2 时为假，还须核对页面投影启动条件。
- **生成归属**。[src/script.js](../../src/script.js) 的工具流程会再次调用 `Generate('normal')`，`stopGeneration()` 可同时接触 Agent、流处理器与中止控制器。需确认外层生成实际结束的判据和递归期间的当前归属。仅凭全局停止事件或一次函数返回无法确认停止对象。

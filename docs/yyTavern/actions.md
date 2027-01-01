# v2 动作的页面执行

日期：2027-01-01。本文记录 `main` WebView 如何消费 [protocol-v2.md](./protocol-v2.md) 的三个动作。帧解析、`yy_v2_bind`、`present_main_window` 与 Go 子进程不在本次范围。页面不调用这些尚未接上的入口。

已复用的发送规则见 [generation.md](./generation.md)。抽屉的现有检查在 `src/tauri/main/services/yy-live/native-reader.js` 的 `openCurrentExtensionsDrawer`。投影身份见 [live.md](./live.md)。

## 1. 范围

页面只消费已经由父进程校验过的结构化动作：`openExtensions`、单角色普通文字 `send`、`stop`。

v1 的 `startYyNativeReader` 只调用 `yy_native_reader_enabled` 与 `yy_publish_projection`。该函数返回 false 或在发布失败时 `stop`，都不安装动作消费。动作模块不挂进这条监听，也不在它的 `stop` 里绑定。

动作模块不静态 import `script.js`。`src/init.js` 先加载 `tauri-main.js`，再加载 `script.js`；`script.js` 在顶层访问 `document`。`generate` 与 `stopGeneration` 由调用方在 `APP_READY` 之后注入，注入物是已经求值的 `Generate` 与 `stopGeneration`。本次不改 `src/tauri/main/bootstrap.js`。

页面不把动作放进 `window`、`window.__TAURITAVERN__.api` 或 Tauri command。不 `eventSource.emit` 第二次，不在 `message.extra` 写入会进入存档的字段。

## 2. 状态

幂等键是宿主分配的 `actionId`。`clientRequestId` 的去重在父进程，第二次同号帧不进入页面。

| 状态 | 归属 | 规则 |
| --- | --- | --- |
| 在途 `actionId` | 动作模块 | 同一 `actionId` 还在执行时，不第二次调用 `Generate`、抽屉或 `stopGeneration`。`run` 返回 `{ actionId, suppressed: true }`，没有 `status`。宿主不把这一返回写成结果帧 |
| 已完成 `actionId` | 动作模块 | 再次送到时不执行，把原回执再给出。原回执不含 `text` |
| `generation` | 动作模块 | 校验通过、即将调用 `Generate` 时分配的正安全整数，从 1 起。只出现在 `accepted` 的 `send` 回执里。该次发送最终被拒绝时，号码不出现在回执，计数仍消耗 |
| 生成归属 | `normal-send-input.js` | 每次 `Generate` 经 `withGeneration` 计入忙碌。用户级 `normal` 等调用清空当前归属；带 `GENERATION_OWNER` 的工具递归共享该 `ProvidedGeneration`；`quiet` 与 dry run 不改变当前归属。归属把实际创建的 `abortController` 与流处理器绑定到该对象，工具递归更新绑定，quiet 与 dry run 不更新 |
| 已停止的 `generation` | 动作模块 | 同一已接受号码只调用一次 `stopGeneration(owner)`。`stopGeneration` 对 `ProvidedGeneration` 核对归属，接受后 abort 其控制器与流；无参数时保留网页取消路径 |

快照上的 `epoch` 由父进程在入页前核销，页面停止看生成归属。`send` 的 `accepted` 返回后，生成链继续运行时 `generationBusy()` 与动作模块的发送占用保持为真，直到该次 `Generate` 退出。另一 `actionId` 的 `send` 回 `unavailable`；同号重放回原回执，不再次进入 `Generate`。

## 3. 回执

回执含 `actionId` 与 `status`。`rejected` 另有 `reason`。`send` 被接受时另有 `generation`。`stop` 在 `generation` 已是正安全整数时，`accepted` 与 `rejected` 都带回该数，供父进程填写结果帧。回执没有 `text`。

`status` 只为 `accepted` 或 `rejected`。`reason` 只为 `identity`、`command`、`generation`、`unavailable`。页面不写 `duplicate`：同号去重在父进程；页面把重复的 `actionId` 当成上一节的在途静默或原回执重放。

`send` 的 `accepted` 只在这次发送自己的已捕获对象上发出。`GenerateInternal` 在非空用户文本那一支 `sendMessageAsUserAtProviderBarrier` 返回后，调用 `noteProvidedSendAccepted(providedSend, message)`。`message_sent` 位于该函数内部的 `saveChatConditional` 之后，所以这一返回表示该事件已经发出。网页并发的 `sendMessageAsUser` 没有这次的 `providedSend`，不会触发这次的通知。另一个 v2 `send` 的对象也不会触发这次的通知。

通知发生时立刻回 `accepted`，不等待 `Generate` 里随后的模型请求结束。此后 `Generate` 的拒绝不再写第二张回执。调用方接住该拒绝，避免未处理拒绝。

## 4. 失败

共同顺序：先看字段是否都属于该动作，再核对投影目标，再执行。未列出的键（含 `file`、`files`、`path`、`selector`、`script`、`command`）不执行，不读 `#file_form_input`，不调用 `Generate`，不点击抽屉。页面不给这种情况发明 `reason`，回执不带 `status`。见第 7 节。

| 动作 | 条件 | 结果 |
| --- | --- | --- |
| 三个动作 | 投影目标与当前会话不一致，或会话读失败、当前没有会话 | `identity`。不加载聊天，不发 `CHAT_CHANGED` / `CHAT_LOADED` |
| `openExtensions` | 第一次复核通过，`present` 失败 | `unavailable`。不点击 |
| `openExtensions` | `present` 之后第二次复核失败 | `identity`。不点击。主窗口可能已经显示 |
| `openExtensions` | 找不到 `.drawer-opener[data-target="extensions-settings-button"]` | `unavailable` |
| `openExtensions` | 群目标且复核通过 | 按同一打开路径执行 |
| `send` | 投影目标与当前会话一致，但已有生成或另一次 `send` 在途 | `unavailable`。不调用 `Generate` |
| `send` | 身份复核通过后 `text` 为空字符串 | `unavailable`。不调用 `Generate` |
| `send` | 身份复核通过后 `isChatInputSlashCommand(text)` 为真，含 trim 后才以 `/` 开头 | `command`。发生在 `createProvidedNormalSend` 之前 |
| `send` | 目标是群 | `unavailable`。身份不一致时先回 `identity` |
| `send` | `Generate` 在通知前抛出 `ChatChangedBeforeSendError` | `identity` |
| `send` | `Generate` 在通知前以其他错误结束，或正常结束仍无通知 | `unavailable`。只含 bias 的 `sendSystemMessage` 与 `send_if_empty` 分支都不发通知 |
| `send` | 仅空白、且不是斜杠 | 可创建已捕获发送。空字符串才是上面的 `unavailable` |
| `stop` | 该 `generation` 从未 `accepted` | `unavailable`。不调用 `stopGeneration` |
| `stop` | 已 `accepted`，但归属已被独立用户级生成替换 | `generation`。不调用 `stopGeneration`，不取消新请求 |
| `stop` | 已 `accepted`，归属仍是当前且生成链仍在运行，这一号码尚未停过 | 调用一次 `stopGeneration(owner)`，回 `accepted`。工具递归与同次内部延续保持归属，`quiet` 与 dry run 不改变归属 |
| `stop` | 同一号码再次停止 | `accepted`，不再调用 |
| `stop` | 目标是群且与当前会话一致 | `unavailable`。不一致时先回 `identity` |

`openExtensions` 的 `accepted` 表示第二次复核已通过并且已经点击开关。第一次复核通过不写成 `accepted`。

## 5. 接线

`openExtensions` 使用 `openCurrentExtensionsDrawer`。该函数增加 `open`，默认 `true`。`false` 时走同一套目标检查，不查询、不点击开关。现有调用不传 `open`。

页面分两段：

1. `open: false` 复核。
2. 调用注入的 `present`。生产环境由宿主在这一段显示主窗口。
3. 默认 `open: true` 再复核并点击。`doDrawerOpenClick` 未导出；抽屉已打开或带 `resizing` 时该点击的既有处理直接返回。重复帧因此保持打开。

身份复核使用 `requireCurrentChat` 的回调，复核通过后在回调内检查忙碌、群目标、空串与斜杠，再以复核对应的 `thisChid` 与投影 `chatId` 调用 `createProvidedNormalSend({ text, identity })`，并注入 `Generate('normal', { [NORMAL_SEND_INPUT]: provided, [GENERATION_OWNER]: owner })`。`attachPendingFiles` 仍由 `resolveNormalSendUserText` 对已捕获文本返回 `false`。不清 `#send_textarea`，不读 `#file_form_input`。

`stop` 只在第 4 节的情况下调用注入的 `stopGeneration(owner)`。`src/script.js` 的 `stopGeneration` 对 `ProvidedGeneration` 委托该对象核对归属并 abort 其绑定的控制器与流，无参数调用保留网页取消全局 `abortController`、流处理器、Agent 运行与 `GENERATION_STOPPED` 的既有语义。归属已被替换时不能调用，否则会打断后一次生成。

## 6. 身份

投影里角色目标的 `id` 是 `character.avatar`，`chatId` 是 `character.chat`。群目标的 `id` 是 `selectedGroup`，`chatId` 是 `group.chat_id`。`openCurrentExtensionsDrawer` 与 `sessionFromState` 已经按这一组字段比较。

`currentNormalSendIdentity` 的 `characterId` 是 `this_chid`，`chatId` 是 `getCurrentChatId()`，群聊时 `groupId` 为 `selected_group` 且 `characterId` 为空。`GenerateInternal` 开头用这个对象做 `assertProvidedSendStillCurrent`。

页面拒绝陈旧目标时比较投影字段。比较通过后，`createProvidedNormalSend` 的 `characterId` 使用当前 `thisChid`，`chatId` 使用投影里的 `character.chat`，`groupId` 为 null。这样现有比较能通过。本次不改 `currentNormalSendIdentity`，也不在帧上增加字段。

## 7. 请 Codex 决策

1. **角色标识的两个值。** [protocol-v2.md](./protocol-v2.md) 第 6 节写角色目标的 `characterId` 为 `target.id`。`target.id` 在 `native-reader.js` 的 `sessionFromState` 中是 avatar 文件名。`script.js` 的 `currentNormalSendIdentity` 比较的是 `this_chid`。把 avatar 交给 `createProvidedNormalSend` 后，`GenerateInternal` 会抛出 `ChatChangedBeforeSendError`。本次按第 6 节实现：投影字段用于拒绝陈旧目标，`thisChid` 用于已捕获发送。若要求 `characterId` 字面等于 `target.id`，需要改 `currentNormalSendIdentity`。本次未改。

2. **`openExtensions` 没有中间回执。** 协议把 `present_main_window` 放在两次页面复核之间。`accepted` 只表示整段完成。`present_main_window` 目前只在 Rust 内部调用，没有 Tauri command。`yy_v2_bind` 的参数名协议没有写出。本次不调用该命令，也不猜参数。页面导出 `createYyV2ActionRunner({ readSession, present, generate, stopGeneration, document })`。`present` 由测试或以后的宿主胶水注入。两次复核之间不新增 `reason`。

3. **未声明字段没有页面 `reason`。** 帧层对未声明字段关闭连接，五值 `reason` 里没有对应项。页面收到多余字段时丢弃且不执行，回执不带 `status` 与 `reason`。请决定：由宿主在入页前关闭连接，或把这种无 `status` 的回执当成关闭条件。本次不把这种情况写成 `unavailable`。

## 8. 验证

`tests/yy-actions.test.mjs` 在 Node 中加载动作模块、`normal-send-input.js` 与 `startYyNativeReader`。`generate` 注入真实的 `withGeneration` 与 `ProvidedGeneration`，`stopGeneration` 调用该对象的 `stop()`。覆盖：斜杠 `command`、空串 `unavailable`、群 `send` / `stop` 的 `unavailable`、陈旧目标先于空串与斜杠回 `identity`、未声明字段不执行、`accepted` 后生成链未退出时另一 `actionId` 为 `unavailable` 且同号不重送、通知只对自己的已捕获对象回 `accepted`、`ChatChangedBeforeSendError` 为 `identity`、没有通知为 `unavailable`、当前归属下 `stop` 只调用一次并停止流、独立新生成后旧 `stop` 为 `generation` 且不取消新请求、同一号码再次 `stop` 为 `accepted` 且不再调用、未知号码为 `unavailable`。另断言 `startYyNativeReader` 的 `invoke` 记录里没有 `yy_v2_bind`。

`tests/normal-send-input.test.mjs` 覆盖 `withGeneration` 的 `quiet`、dry run 与工具递归归属，以及 `generationBusy()`。`tests/yy-actions-dom.test.mjs` 在本机已安装的 Chromium 中加载真实的 `openCurrentExtensionsDrawer`、动作模块与 `withGeneration`。第一次复核点击数为 0；`present` 期间会话变化则第二次为 `identity` 且抽屉仍关；成功路径打开抽屉；再执行仍打开。`send` 期间 `#file_form_input.files` 的读取次数为 0，`#send_textarea` 的草稿保持原文字。

`tests/webview/yy-actions-send.test.mjs` 在既有 Web Host 浏览器框架中加载真实 `script.js`，使用框架内的临时合成聊天与真实页面初始化。已捕获发送的身份与当前会话不一致时，`Generate` 在发起任何 provider 请求前拒绝，网页草稿与聊天长度保持不变。该框架的固定后端包含 `chat-completions/generate` 回放，本测试不调用该端点；`accepted` 之后 `Generate` 会继续进入 provider 请求，因此 `accepted` 后保留草稿与附件、第二笔发送拦截仍只由 Node 与 DOM 测试覆盖。

`script.js` 不能在 `node --test` 中加载。测试执行不到 `script.js` 中 `runGeneration` 的控制器与流绑定、`stopGeneration` 的 `ProvidedGeneration` 分支以及网页无参数取消路径。这些位置只经静态检查核对。

## 9. 交接

- 未改 Rust、Go、`bootstrap.js`、帧字段与 `currentNormalSendIdentity`。
- v2 启动点应与 `startYyNativeReader` 并列，放在 macOS 分支且 `APP_READY` 之后，不放进该函数的 `stop`。`yy_v2_bind` 仍未调用。
- 第 7 节三件事待 Codex 决定。
- 本次修复独立审查三条：发送忙碌与同号重送、生成停止归属、身份复核顺序与 `thisChid` 使用。未改 Rust、Go、帧字段与 v1 入口。
- 未启动 TT，未请求模型，未运行用户脚本。

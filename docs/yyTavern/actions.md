# v2 动作的页面执行

日期：2027-01-01。本文记录 `main` WebView 如何消费 [protocol-v2.md](./protocol-v2.md) 的三个动作。帧解析、`yy_v2_bind` 的 Rust 侧校验、`present_main_window` 与 Go 子进程不在本次范围。页面不新增公开入口。

已复用的发送规则见 [generation.md](./generation.md)。投影身份见 [live.md](./live.md)。

## 1. 范围与接线

页面只消费父进程校验过的结构化动作：`openExtensions`、单角色普通文字 `send`、`stop`。动作模块不静态 import `script.js`；`Generate` 与 `stopGeneration` 在 `APP_READY` 后由动态 import 注入。页面不把动作放进 `window`、`window.__TAURITAVERN__.api` 或第二个公开命令。

`src/tauri/main/bootstrap.js` 仅在 macOS 分支、且 `startYyNativeReader` 返回 `false`（包括 `yy_native_reader_enabled()` 为 false 或读取失败）时，等 `APP_READY` 后调用一次 `startYyV2Page`。该函数：

1. 创建唯一的页面回调通道 `toPage`。
2. 调用 `invoke('yy_v2_bind', { toPage })`。返回非 `true` 或抛错时静默返回 `false`，不创建投影监听，不重试；单次绑定丢失须重新启动。
3. 绑定成功后才加载 `script.js` 并创建动作执行器。脚本尚未就绪时先到的动作与之后从通道到达的动作进入同一个 FIFO 队列，按送达顺序逐个处理；每个动作等 `runner.run` 返回并写完 `yy_v2_result` 后才处理下一项。最终回执以 `invoke('yy_v2_result', { result })` 回传；被抑制的重复 `actionId` 没有 `status`，不回传。`send` 的 `accepted` 在用户消息发送边界就返回，队列随后可立即处理 `stop`，不必等真实生成链退出。
4. 启动与 v1 共用的 `yy_publish_projection` 发布器，使仅启用 v2 时也上报投影。v1 的 `startYyNativeReader` 不调用 `yy_v2_bind`，其开关与投影不变。

窗口呈现只通过 `invoke('yy_v2_present', { actionId })`。页面不传来源、会话或动作类型；重载后旧回执由宿主按绑定丢弃。

## 2. 状态

| 状态 | 归属 | 规则 |
| --- | --- | --- |
| 在途 `actionId` | 动作模块 | 同一 `actionId` 执行中不第二次调用 `Generate`、抽屉或 `stopGeneration`；返回 `{ actionId, suppressed: true }`，不回传 |
| 已完成 `actionId` | 动作模块 | 再次送到时不执行，返回原回执；原回执不含 `text` |
| `generation` | 动作模块 | 校验通过、即将调用 `Generate` 时分配的正安全整数，从 1 起。只出现在 `accepted` 的 `send` 回执。被拒绝时号码不出现在回执，计数仍消耗 |
| 生成归属 | `normal-send-input.js` | 每次 `Generate` 经 `withGeneration` 计入忙碌。用户级 `normal` 等调用清空当前归属；带 `GENERATION_OWNER` 的工具递归共享 `ProvidedGeneration`；`quiet` 与 dry run 不改变归属。归属绑定实际创建的 `abortController` 与流处理器，工具递归更新绑定，quiet 与 dry run 不更新 |
| 已接受代次 | 动作模块 | 按目标记录最新已接受 `generation`。新代次被接受时删除同目标旧代次的停止记录；存在更新代次时旧 `stop` 一律回 `generation` |
| 已停止代次 | 动作模块 | 同一最后一代只调用一次 `stopGeneration(owner)`；再次停止回 `accepted` 且不再调用；自然结束或归属已失效时回 `unavailable` 且不调用 |

`send` 的 `accepted` 返回后，真实生成链继续运行时 `generationBusy()` 与发送占用保持为真，直到该次 `Generate` 退出。另一 `actionId` 的 `send` 回 `unavailable`；同号不重送。`clientRequestId` 的 `req-1` 单调编号与宿主高水位加最近 64 项去重属于 Go/Rust 侧，不在页面状态。

## 3. 执行

共同前提：先按精确字段集合解析。动作带合法 `actionId` 时，多余字段、未知动作或字段类型不符一律回 `rejected` / `unavailable`，不留在途动作；缺少或非法 `actionId` 无法形成合法回执，才丢弃且不回传。再复核当前会话身份，目标结构非法、读失败、无会话或目标不一致回 `identity`，不加载聊天。角色目标比较投影的 `kind`、`id`（avatar 文件名）、`chatId`；构造 `createProvidedNormalSend` 时 `characterId` 取同一次读取的 `thisChid`，`groupId` 为空，`chatId` 为 `target.chatId`，中间不再 `await`。

`openExtensions`：

1. 第一次身份复核。
2. 调用 `present(actionId)`；仅返回 `true` 继续，否则回 `unavailable` 且不点击。
3. 第二次身份复核；不一致回 `identity`。
4. 检查 `#rm_extensions_block`。已打开（`isTopLevelDrawerOpen` 为真、具备 `openDrawer`、不带 `closedDrawer`）直接幂等回 `accepted`，不点击。
5. 关闭时检查 `.drawer-opener[data-target="extensions-settings-button"]` 与 `resizing`；缺失或调整中回 `unavailable`，只触发一次点击。
6. 等待可观察打开终态：监听 `#rm_extensions_block` 的 `tt-drawer-state-change` 与类变化，上限 2000 ms。终态后再次复核目标；等待期间目标变化回 `identity`，打开则 `accepted`，超时、终态仍关闭或点击失败回 `unavailable`。

`send`：身份复核通过后依次检查已有生成或另一次发送在途（`unavailable`）、群目标（`unavailable`）、空字符串（`unavailable`）、trim 后以 `/` 开头（`command`），再在同一同步段创建 `createProvidedNormalSend` 并调用 `Generate('normal', { [NORMAL_SEND_INPUT]: provided, [GENERATION_OWNER]: owner })`。不读 `#file_form_input`，不清 `#send_textarea`。`sendMessageAsUser` 在 `saveChatConditional` 成功并写出 `MESSAGE_SENT` 之后、`addOneMessage`、`reloadCurrentChat` 与 `finalizeMessageContent` 之前，对传入的已捕获发送一次性调用 `noteProvidedSendAccepted`；其后的渲染或扩展抛错不会把已发送写成拒绝，也不会产生第二张回执。`accepted` 带本次 `generation`；`ChatChangedBeforeSendError` 与写入前身份变化回 `identity`；其他失败或未到通知边界回 `unavailable`。

`stop`：先身份复核；群目标回 `unavailable`。按固定优先级：

1. 当前目标存在更新的已接受 `generation` 时，旧代次一律回 `generation`，即使旧代次曾成功停止，也不调用 `stopGeneration`。
2. 请求代次不是当前目标最新已接受代次时回 `unavailable`。
3. 当前最后一代已停止过则幂等回 `accepted`。
4. 归属 `availability()` 不是 `accepted` 时按 `generation` 或 `unavailable` 拒绝，不调用 `stopGeneration`。
5. 否则调用一次 `stopGeneration(owner)`；返回 `accepted` 时记录已停止并回 `accepted`，其余映射为 `generation` 或 `unavailable`。

`src/script.js` 的 `stopGeneration(owner)` 对 `ProvidedGeneration` 委托其核对归属并 abort 绑定控制器与流；无参数调用保留网页取消全局 `abortController`、流处理器、Agent 运行与 `GENERATION_STOPPED` 的既有语义。

## 4. 回执与失败

回执只含 `actionId`、`status`；`rejected` 另有 `reason`（`identity`、`command`、`generation`、`unavailable`）；`send.accepted` 另含 `generation`；`stop` 的 `accepted` 与 `rejected` 都带回正安全整数 `generation`。回执不含 `text`、`target`、`seq`。

| 动作 | 条件 | 结果 |
| --- | --- | --- |
| 三个动作 | 目标不是当前会话或会话读失败 | `identity` |
| `openExtensions` | `present` 返回非 `true` 或抛错 | `unavailable` |
| `openExtensions` | 打开后或等待期间目标变化 | `identity` |
| `openExtensions` | 开关缺失、面板缺失、`resizing`、点击失败、等待超过 2 秒、终态仍关闭 | `unavailable` |
| `send` | 空闲检查、群目标、空串、缺 `generate` | `unavailable` |
| `send` | 斜杠命令 | `command` |
| `send` | `Generate` 通知前身份变化 | `identity` |
| 三个动作 | 动作带合法 `actionId` 但字段多余、类型不符或未知动作 | `unavailable` |
| 三个动作 | 目标结构非法 | `identity` |
| `stop` | 旧代次被更新代次淘汰 | `generation` |
| `stop` | 未接受、已自然结束、归属不可确认或群目标 | `unavailable` |

## 5. 验证

`tests/yy-actions.test.mjs` 在 Node 中加载动作模块、`normal-send-input.js`、`native-reader.js` 与 `v2-page.js`，用真实的 `withGeneration`、`ProvidedGeneration` 与状态检查覆盖：身份先于空串与斜杠、发送忙碌与同号不重送、`accepted` 后保持忙碌、停止只调用一次、旧停止不取消新请求、新代次淘汰旧停止记录、自然结束不调用 `stopGeneration`、`openExtensions` 呈现失败/已开/调整中/延迟打开/超时/等待期间目标变化、带 `actionId` 的非法目标与字段返回合法拒绝回执，以及 `yy_v2_bind` 失败静默不回传、成功后才加载脚本并发布仅 v2 投影、动作走 `yy_v2_present` 与 `yy_v2_result`、绑定前排队动作与后续动作按 FIFO 逐个派发且 `send` 接受后 `stop` 可继续处理。原有 `startYyNativeReader` 断言仍确认 v1 不调用 `yy_v2_bind`。

`tests/yy-actions-dom.test.mjs` 在 Chromium 中加载真实动作模块、`drawers.js` 与 `withGeneration`：验证两次身份复核、抽屉已开、异步延迟打开、等待期间会话变化为 `identity`，以及发送不读文件输入、不清草稿。

`tests/webview/yy-actions-send.test.mjs` 在既有 Web Host 浏览器框架中加载真实 `script.js` 验证已捕获发送身份过时在发起 provider 请求前拒绝且草稿与聊天不变。`accepted` 之后真实 `Generate` 会继续进入 provider 请求，框架固定后端的回放端点未被使用；`accepted` 后浏览器级草稿与附件保留、第二笔发送拦截仍由 Node 与 DOM 测试覆盖。

`script.js` 不能在 `node --test` 中加载；`sendMessageAsUser` 在 `MESSAGE_SENT` 后的通知边界、`runGeneration` 的控制器与流绑定、`stopGeneration` 的 `ProvidedGeneration` 分支与无参数网页取消路径只经静态检查核对，未做真实浏览器联调。

## 6. 交接

- 未改 Rust、Go、帧字段、`currentNormalSendIdentity` 或 v1 启动参数。
- 页面只实现动作消费与绑定/呈现/回执接线；宿主侧高水位与最近 64 项去重、`req-1` 编号、绑定失效与旧回执丢弃由 Rust/Go 线程完成。
- 未启动正式 TT，未读取真实数据，未请求模型，未运行用户脚本。

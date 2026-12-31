# 普通发送输入与生成链路

本文记录原生聊天接入 TT `Generate` / `GenerateInternal` 时，普通发送的输入获取与处理如何分开，以及哪些链路已经可复用、哪些边界尚未打通。

## 1. 可复用链路

普通发送、斜杠命令、世界书、故事字符串、宏和扩展事件仍在现有 JavaScript 内核中完成。原生界面将来只提供文本、生成类型和停止信号，不重写提示词。

| 步骤 | 位置 | 行为 |
| --- | --- | --- |
| 网页发送入口 | `sendTextareaMessage` → `generateFromChatInput` | 读取 `#send_textarea` 只用于分流：空输入且上一条为角色消息时改为 `continue`；识别是否斜杠命令以选择 Agent 选项；无角色选中时可能先 `newAssistantChat`。随后调用 `Generate`，不在这里清空输入框 |
| 生成入口 | `Generate` → `GenerateInternal` | `dryRun` 之外进入 generation idle gate。工具递归再次调用 `Generate('normal')` 时不携带本次用户文本 |
| 命令阶段 | `resolveNormalSendCommandInput` → `processCommands` | 非 dry run、非工具递归、且类型不是 `regenerate` / `swipe` / `quiet` 时执行。网页路径按 `isChatInputSlashCommand` 识别斜杠命令，走 `executeSlashCommandsOnChatInput`，并中断后续生成，不发出 `GENERATION_AFTER_COMMANDS`。已捕获斜杠命令在 `createProvidedNormalSend` 被拒绝，到不了这里 |
| 用户消息阶段 | `resolveNormalSendUserText` | 在 ping、群聊分流之后读取最终用户文本。网页路径的 `normal` 与 `continue` 都会读到这里，并随后清空 `#send_textarea`、派发 `input`。已捕获文本只有 `type === 'normal'` 且不是斜杠命令才会到达这里 |
| 用户消息写入 | `sendMessageAsUser` | 正则之后做一次 `substituteParams`，写入 `chat[]`，`saveChatConditional`，发出 `MESSAGE_SENT`，再 `addOneMessage`。空输入且 OpenAI `send_if_empty` 非空时，仍由 `GenerateInternal` 使用该设置。网页路径在文本非空，或 `#file_form_input` 有待发送文件时，由 `populateFileAttachment` 读取、上传，并在 `finally` 里 reset `#file_form`。已捕获文本的 `attachPendingFiles` 为 false，不读取该 input，也不调用 `populateFileAttachment` |
| 世界书 | `getWorldInfoPrompt` → `checkWorldInfo` | 扫描 `chat[]` 与 `globalScanData`。`scan === true` 的扩展提示经 `setExtensionPrompt` 进入同一缓冲区。非 dry run 发出 `WORLD_INFO_ACTIVATED` |
| 故事字符串 | `renderStoryString` | Handlebars 编译 `story_string` 后再做宏替换。`templates.js` 的 `renderTemplate` 只产出 HTML，不参与生成 |
| 扩展上下文 | `getContext()` | 继续暴露 `chat`、`generate`、`extensionPrompts`、`setExtensionPrompt`、`eventSource`、`addOneMessage`。生成期间同步事件包括 `GENERATION_STARTED`、`GENERATION_AFTER_COMMANDS`、`GENERATE_BEFORE_COMBINE_PROMPTS`、`GENERATE_AFTER_COMBINE_PROMPTS`、`GENERATE_AFTER_DATA`、`CHAT_COMPLETION_PROMPT_READY`、`WORLD_INFO_ACTIVATED` |
| 模型请求 | `sendOpenAIRequest` 及原有 text completion 路径 | 提示词组装完成后的请求、流式事件和 JSONL 写回保持原路径 |

`getContext().generate` 仍是扩展使用的单飞封装，参数形状不变。内部票据不在 `window` 上，也不进入 `window.__TAURITAVERN__.api` 或 Tauri command。

## 2. 决策

网页普通发送和将来的原生普通发送使用同一对解析函数：`src/scripts/tauri/generation/normal-send-input.js`。

- **网页路径**：`provided` 为空。命令阶段在 `GENERATION_STARTED` 之后现场读取 `#send_textarea`，`slashClearsComposer` 为 true，斜杠命令仍先清空输入框再执行。用户消息阶段在 `GENERATION_AFTER_COMMANDS` 与 ping 之后再次现场读取。两次读取之间输入框若被改写，写入 `chat[]` 的是第二次的内容。只有第二次读取会在原位置清空输入框。
- **已捕获文本**：调用方在获取时执行 `createProvidedNormalSend({ text, identity })`，identity 含 `characterId` 或 `groupId` 之一，以及 `chatId`。对象只能由该函数创建，经 `NORMAL_SEND_INPUT` 符号挂到传给 `Generate` 的 options 上。`readNormalSendInput` 不认识 `messageText` 字段。
- **聊天身份**：进入 `GenerateInternal` 时、命令阶段、写入 `chat_metadata.tainted` 之前、用户消息阶段，用 `getCurrentChatId()`、`selected_group`、`this_chid` 比对。群聊身份只认 `groupId` 与群聊 `chatId`，不把当前发言成员的 `this_chid` 当成角色聊天。前三处发现不一致时抛出 `ChatChangedBeforeSendError`，且不写 `chat_metadata.tainted`。用户消息阶段再次比对，不一致时不调用 `sendMessageAsUser`，不清空输入框。
- **宏**：捕获的文本原样进入 `sendMessageAsUser`。`{{user}}` 仍只在那里替换一次。
- **类型**：已捕获文本只接受 `type === 'normal'`，且不是 dry run、工具递归或群聊。`continue`、`regenerate`、`swipe`、`quiet`、`impersonate` 以及其他类型在 `GENERATION_STARTED` 之前拒绝。网页路径没有票据，`generateFromChatInput` 在空输入且上一条为角色消息时仍把类型改成 `continue`，再走原来的 `Generate`。
- **斜杠命令**：`isChatInputSlashCommand` 与网页输入框使用同一判断，字符串 trim 之后以 `/` 开头。`generateFromChatInput` 与 `processCommands` 调用它。网页斜杠命令仍在 `GenerateInternal` 里执行，执行前清空 `#send_textarea` 的行为不变。已捕获文本在 `createProvidedNormalSend` 用这个函数拒绝，拒绝发生在调用 `Generate` 之前。已捕获的斜杠命令因此不进入 `executeSlashCommandsOnChatInput`，不写 `#send_textarea` 的进度样式，也不清空输入框。`/send` 的回调调用 `sendMessageAsUser`，会读取并 reset `#file_form`。`/gen`、`/ask`、`/trigger` 会把 `#send_textarea` 设为空。v1 不执行这些命令，也不按命令名分别处理。后续为斜杠单独做输入上下文适配。
- **待发送附件**：`#file_form_input` 里尚未发送的文件属于网页草稿。`resolveNormalSendUserText` 对网页路径返回 `attachPendingFiles: true`，对已捕获文本返回 `false`。用户消息阶段调用 `normalSendHasPendingComposerFile(attachPendingFiles)`，参数为 `false` 时不访问 `#file_form_input`。`sendMessageAsUser` 只在 `attachPendingFiles` 为 `true` 时调用 `populateFileAttachment`。已捕获发送因此不读取文件、不上传、不触发 `#file_form` 的 reset，附件条也不会因此被加上 `displayNone`。捕获文本为空、网页上只有待发送附件时，不把该附件当作本次用户消息。OpenAI `send_if_empty` 非空时，仍发送该设置的文本，并带上 `attachPendingFiles: false`。网页路径保持原条件：文本非空，或待发送文件存在且类型不在 `regenerate` / `swipe` / `impersonate` / `quiet` / `continue` 中，就进入 `sendMessageAsUser`。文本只含 bias 时仍走 `sendSystemMessage`，该函数不调用 `populateFileAttachment`。`sendMessageAsUser` 与 `sendMessageAsUserAtProviderBarrier` 的新参数默认 `true`。斜杠命令、群聊和 `tests/webview/chat-end.test.mjs` 的现有调用不传该参数。`generateFromChatInput` 仍用 `hasPendingFileAttachment` 决定空输入是否改为 `continue`。参数为 `true` 时，`normalSendHasPendingComposerFile` 与 `hasPendingFileAttachment` 使用同一判断：元素不是 `HTMLInputElement` 则为 false，否则看 `files.length`。
- **options 与结构化克隆**：`NORMAL_SEND_INPUT` 是 symbol 键。结构化克隆不复制 symbol 键，克隆后的 options 上没有该键，`readNormalSendInput` 返回 null，随后按网页路径读取 `#send_textarea` 草稿。同一 JavaScript 上下文里，把非 `createProvidedNormalSend` 返回值放在该 symbol 上时，`readNormalSendInput` 抛出 `TypeError`。禁止把 `Generate` 的 options 跨进程克隆。后续 IPC 在接收端校验明确的消息字段，再在同一个 JavaScript 上下文里调用 `createProvidedNormalSend`。本次不实现 IPC，也不把该入口放到 `window`、`window.__TAURITAVERN__.api` 或 Tauri command。

`generateFromChatInput` 在 `newAssistantChat` 之前读取输入框，是因为新建助手聊天会改变当前聊天，而草稿还留在输入框里，随后的 `GenerateInternal` 再读取。这条网页顺序保持原样，不把第一次读取冻结成用户消息。

## 3. 尚未打通的边界

- **群聊发送**：`generateGroupWrapper` 自行读取并清空 `#send_textarea`。本次不修改该函数。已捕获文本在进入 `GenerateInternal` 时若当前已是群聊，直接拒绝。生成过程中若切换到群聊，写 `chat_metadata.tainted` 之前的身份检查抛出 `ChatChangedBeforeSendError`。群聊分支内原先的第二次拒绝已删除：该分支紧接在身份检查之后，中间没有 `await`，`hideSwipeButtons` 不改变 `selected_group`，因此到不了那里。
- **`continue` 及其他非 `normal` 类型**：已捕获文本一律拒绝。网页 `continue` 发生在输入框为空时；用户消息阶段对非空文本会调用 `sendMessageAsUser`。若允许已捕获文本走 `continue`，会先插入一条用户消息再续写。dry run、工具递归同样拒绝。
- **无输入框 DOM**：已捕获的普通文本不读取输入框。已捕获斜杠命令在 `createProvidedNormalSend` 被拒绝，不会执行。网页斜杠命令仍进入 `executeSlashCommandsOnChatInput`，该函数会写 `#send_textarea` 的进度样式。去掉输入框之后，网页斜杠命令还不能执行。
- **列表、流式气泡、无 DOM 的 `addOneMessage`**：仍由网页 `#chat` 承担。`STREAM_TOKEN_RECEIVED` 尚未改推原生界面。
- **原生调用点**：本模块没有接到 `native/`，也没有新增宿主 command、端口或全局执行函数。调用必须在同一个 JavaScript 上下文里执行 `createProvidedNormalSend`，再把返回值放进 `Generate` 的 options。跨进程克隆 options 会丢掉 symbol，生成改为读取网页草稿。
- **新建聊天**：已捕获文本必须带已有 `chatId` 与所有者。网页“无角色时先 `newAssistantChat` 再发送”仍只服务输入框里的草稿。

## 4. 插件风险

- `GENERATION_STARTED` 之后，扩展仍可切换聊天或改写 `#send_textarea`。网页路径继续采用改写后的输入框内容。已捕获文本在用户消息阶段发现聊天变化后失败，扩展看不到新的 `MESSAGE_SENT`。
- 已捕获斜杠命令在进入 `Generate` 前被拒绝。扩展看不到这次命令执行，`#send_textarea` 与 `#file_form` 保持原样。网页斜杠命令仍在执行前清空输入框。
- 已捕获的普通发送不读取、不重置 `#file_form`。扩展在 `GENERATION_STARTED` 之后仍能看到网页上原来的待发送附件。
- 已捕获文本不经过 `getContext().generate` 的新参数名。扩展继续用原 options 调用 `generate` 时，行为与以前相同，仍读取输入框。
- 世界书、正则、故事字符串和 `CHAT_COMPLETION_PROMPT_READY` 只有在用户消息已经按原函数写入 `chat[]` 之后才运行。本次没有平行的提示词组装。

## 5. 验证

`tests/normal-send-input.test.mjs` 用临时目录中的 `composer-draft.txt` 与 `chat-identity.json` 跑同一阶段顺序：

- 网页路径两次读取看到草稿被中途改写，用户消息阶段才清空草稿。
- 网页斜杠命令清空草稿，且不产生被接受的用户文本。
- 已捕获文本写入接受结果，草稿文件保持不变；已捕获斜杠命令同样保留草稿。
- `chatId`、角色所有者或群聊所有者变化时拒绝，草稿与接受结果都不写。
- 伪造对象、缺少身份、群聊、`continue`、`impersonate`、dry run、工具递归被拒绝。`provided` 为空时，`continue` 仍通过适用性检查。
- 已捕获文本 trim 后以 `/` 开头时，`createProvidedNormalSend` 拒绝，草稿文件保持不变。普通文本和空文本仍可创建。

同一测试文件在本机已安装的 Chromium 中执行 `normalSendHasPendingComposerFile`。页面含 `#file_form` 与 `#file_form_input`，并用临时文件调用 `setInputFiles`。`attachPendingFiles` 为 false 时不访问 `files`，文件仍在，表单不 reset，也不加上 `displayNone`。为 true 时读到 `files.length > 0`。元素缺失时返回 false。

`script.js` 在模块顶层访问 `document` 并安装聊天界面。`chats.js` 反过来 import `script.js`。`node --test` 不能加载这两份文件，因此测试执行不到 `populateFileAttachment` 的上传与 `finally` reset，也执行不到 `executeSlashCommandsOnChatInput`。已捕获路径跳过上传和 reset，是因为 `sendMessageAsUser` 只在 `attachPendingFiles` 为 true 时调用 `populateFileAttachment`。已捕获斜杠命令跳过斜杠执行，是因为 `createProvidedNormalSend` 已经拒绝。该测试不启动 TT、不打开端口、不请求模型。

## 6. 交接

本文件所述的斜杠拒绝与待发送附件决策随本次提交交给独立复核。本次没有 IPC，没有宿主接口。

- **宏**：`createProvidedNormalSend` 保存原文。`substituteParams` 仍只在 `sendMessageAsUser` 执行一次。未在运行中的 TT 里核对 `{{user}}` 的展开结果。
- **DOM**：网页路径仍在命令阶段和用户消息阶段读取 `#send_textarea`，只在用户消息阶段清空并派发 `input`。已捕获的普通文本不读、不清输入框，也不读、不重置 `#file_form`。已捕获斜杠命令在创建时拒绝，不接触 `#send_textarea`。网页斜杠命令仍进入 `executeSlashCommandsOnChatInput`，该函数会写 `#send_textarea` 的进度样式。没有该元素时，网页斜杠命令还不能执行。消息列表和流式气泡仍在网页 `#chat`。
- **事件**：类型、dry run、工具递归、群聊适用性检查，以及进入时的身份检查，都在 `GENERATION_STARTED` 之前。通过之后，事件顺序与原来相同。命令阶段或写 `chat_metadata.tainted` 之前的身份失败会 `unblockGeneration`。用户消息阶段的身份失败发生在 `is_send_press = true` 之后，由 `Generate` 的 catch 解锁。未在浏览器里观察这些事件。
- **未验证的生产行为**：未启动 TT，未请求模型，未加载插件，未对真实 `GenerateInternal` 做端到端。`script.js` 把 `attachPendingFiles` 传给 `sendMessageAsUser`、并在该参数为 false 时跳过 `populateFileAttachment` 的接线没有在测试里执行。`populateFileAttachment` 的上传与 `#file_form` reset，以及 `executeSlashCommandsOnChatInput`，也没有执行。结构化克隆丢掉 symbol 键、随后读取草稿，依据的是结构化克隆不复制 symbol 键；没有在 WebView 里实测。

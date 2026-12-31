# 页面侧只读投影

本文是 `yy/live` 上 JS #20 的过程记录。帧格式以 `1616618` 的 `docs/yyTavern/protocol.md` 为准，尤其是第 11 节。`transport.md` 里的增量帧不进入 v1，页面也不实现管道帧。

页面只在 macOS 上、且 `yy_native_reader_enabled()` 严格为 `true` 时，向私有命令 `yy_publish_projection({projection})` 上报投影。返回值不是 `true` 或调用抛错时摘掉监听并停止。命令不存在、返回 `false` 或其他值时不订阅。非 macOS 不调用该命令，也不注册监听。浏览器和未带 `--yy-native-reader` 的宿主保持原路径。

投影不进入 `window.__TAURITAVERN__.api`。本模块不改 `src/script.js`，不分配 `handle`、`epoch`、`revision`、`seq`，不传子程序路径。这些属于 Rust #18。

## 上报形状

`projection` 为 `null`，或仅含 `target`、`total`、`rows` 的对象。不附加未声明字段。

`null` 只表示离开会话。Rust 在已经写出过带 `handle` 的 `snapshot` 时发 `reason` 为 `closed` 的 `end`。页面不发送 `end`。

切换到另一个合法目标时，页面直接上报新的 `{target, total, rows}`，中间不插入 `null`。`null` 会被 Rust 写成 `closed`，子进程不会自动再 `subscribe`。目标变化的 `changed` 由 Rust 比较先后投影后写出。这是相对任务书「先清旧」字面的协议优先取舍。

`target` 为 `{kind, id, chatId}`。`kind` 为 `character` 或 `group`。`id` 与 `chatId` 为非空字符串，且不得含 `/`、`\`、`~`，不得以盘符开头，也不得为 `.` 或 `..`。非法标识不上报为 `target`；若此前已经成功上报过投影，则改为上报 `null`。

身份来自现有上下文，不另存一份：

| 会话 | `id` | `chatId` |
| --- | --- | --- |
| 群聊（`groupId` 已设置） | `groupId` 的字符串 | 该群 `chat_id` 的字符串 |
| 角色聊天 | 当前角色的 `avatar` 文件名 | 当前角色的 `chat` 文件名主干 |

`avatar` 在角色数据里就是角色标识，不是目录路径。含路径分隔符时按上一节拒绝。

`total` 是当前 `chat` 数组长度。`rows` 只取尾部 `min(total, 50)` 条。`index` 是从 0 计数的整场绝对下标，从 `total - rows.length` 连续到 `total - 1`。`total` 为 0 时 `rows` 为 `[]`。尾部窗口不跳过消息，空正文仍占一行，以免绝对下标断开。

每行只有 `index`、`author`、`text`、`role`、`rich`。`author` 取消息的 `name`，缺省为空串。不传头像路径、`extra.reasoning`、`extra.bias`、工具参数或凭据。

`role` 只取协议的三个值：`is_user` 为 `user`；`is_system` 或消息 `role` 为 `system` / `tool` 时为 `system`；其余为 `assistant`。

## 正文

正文只走已有的只读字符串：`extra.display_text` 为非空字符串时用它，否则用 `mes`。不调用 `messageFormatting`、`substituteParams` 或正则扩展，也不构造 DOM，避免再执行宏、扩展或在解析时发出网络请求。

整段都能确认是安全静态文本时，`text` 原样发送，`rich` 为 `false`。这里的安全静态文本指普通中文、不含原始 HTML 的 Markdown，以及可以明确当成纯文本的比较符。比较符只认 `<` 后面是结尾、空白、数字或 `=`，例如 `1 < 2`、`价格<10`、`a<=b`。

不能确认时，该行不带原始正文。`rich` 为 `true`，`text` 固定为 `交互内容留在 TT`。这包括交互式 HTML、脚本、事件处理属性，以及不能可靠解析的标签。`<` 后面紧跟字母、`/`、`!` 或 `?` 即视为未确认。斜杠结尾的 `script`、`iframe`、`object` 开标签在 HTML 中不是空元素，后面的正文仍算内容；`embed` 同样不拆开。事件名大小写混合，或属性用 `/` 分隔而不是空白，也不单独剥离。这些情况都整行换成占位，不扩展标签黑名单。同一窗口里其余已确认的行仍发原文。占位不含原文字符，因此这些标记不会出现在 projection 里。

`user_prompt_bias` 在关闭显示时，渲染路径会先展开宏再剥前缀。页面不展开宏，因此该前缀可能仍留在 `mes` 里。这是已知缺口，不在本模块补第二条宏路径。

## 事件与在途

启用之后用 `on` 追加监听，不用 `makeFirst` / `makeLast`，避免改动已有监听顺序。监听器不返回 Promise，发布不挡住同一事件上的后续监听。

触发发布的事件：`chat_id_changed`、`message_edited`、`message_updated`、`message_deleted`、`user_message_rendered`、`character_message_rendered`。另外加上 `message_swiped` 与 `more_messages_loaded`。滑动候选不经过编辑、更新或已渲染事件；继续加载历史会改变 `total` 和绝对下标。二者都走同一条发布，不是第二条机制。不监听 `stream_token_received`。

订阅成功后立刻读一次当前会话，避免启用前已经发出的 `chat_id_changed` 被错过。`SillyTavern.getContext` 还不存在时返回空，跳过这一拍，不把它当成离开会话。

读取若是异步的，用单调序号丢掉过时结果。同一时刻只向命令送出一笔；等待期间只保留最后一笔投影。命令失败后不再发送。

## 当前会话打开扩展抽屉

`6c22aaf` 的 `docs/yyTavern/extension-runtime.md` 要求：只打开 WebView 里已有的扩展面板，目标必须与当前聊天一致；已经打开则保持打开；聊天已经切换时拒绝，不切回去。v1 没有这个帧。文档里的 `openExtensions` 仍是未实现的 v2 名字，页面不发送它。

页面导出 `openCurrentExtensionsDrawer(target)`，只给 TT 内部接线调用。它不进入 `window.__TAURITAVERN__.api`，不在启动接线里注册，不监听事件，也不调用任何命令。对外接通要等后续 Rust 的明确授权事件。这次没有永久监听，也没有未受控命令。

`target` 只能是 `{kind, id, chatId}`。多一个字段、换成 selector、脚本或路径，都视为目标无效并失败。身份与上面的投影共用同一套读取：调用时重新读当前会话。没有会话、读会话失败，或 `kind`、`id`、`chatId` 与当前不一致，都失败。失败时不点击开关，不调用 `selectCharacterById` 或 `openGroupChat`，不改 `chat`，也不发聊天事件。

一致时只点击文档里已有的 `.drawer-opener[data-target="extensions-settings-button"]`。找不到这个控件则失败。点击进入 `script.js` 里已经绑定的 `doDrawerOpenClick`。该函数在面板已打开，或抽屉带有 `resizing` 时直接返回，所以已打开的抽屉不会被关掉。本动作不调用 `doNavbarIconClick`。

显示主窗口的 `present_main_window` 不在这个函数里。后续授权事件如果要先显示标签 `main`，由 Rust 在调用本动作之前完成。

# 原生消息行

本文核对 TT 2.5.0 当前消息展示与 MyGo `v1.0.0-beta.19` 的列表、Markdown 能力，并记录 `native/surface.go` 的消息行。原生界面只渲染已经读出的展示正文，不重做 `messageFormatting`，不发外部请求，不执行脚本，不打开链接。

长会话挂载口径见 `performance.md`，无窗滚动记录见 `verification.md`，传输边界见 `transport.md`。本文不实现管道，也不改 `native/reader.go`。

## 1. TT 当前展示

`yy-history` 的 transcript 读取走 `Selection::Transcript`（`message_read.rs`）。`extra.display_text` 非空时用它，否则用 `mes`。该字符串写入 Go 侧 `message.Text`。`tool_calls` 与 `extra.tool_invocations` 不进入这条结果。

角色由 `classify_message_role` 决定：`role == "tool"` 为 tool，否则 `is_user` 为 user，否则 `is_system` 为 system，否则 assistant。JSON 名为 `user`、`assistant`、`system`、`tool`。

页面展示在此之前还有一层格式化：

| 位置 | 行为 |
| --- | --- |
| `src/script.js` `messageFormatting`（约 2624 行） | 正则、`fixMarkdown`、引号包 `<q>`、showdown、`DOMPurify.sanitize` |
| `finishMessageFormatting`（约 2660–2717 行） | `isSystem` 时跳过 showdown，仍经过 DOMPurify |
| `getMessageFormattingArgs`（约 3421 行） | 带 `extra.tool_invocations` 的系统楼层走 `ToolManager` HTML；其余用 `extra.display_text \|\| mes` |
| `getToolMessageHTML`（约 3402 行） | `role == "tool"` 时另按 `tool_calls` 拼 HTML |
| `src/index.html` `.mes`（约 7837 行起） | `is_user`、`is_system`、名字、时间、`.mes_text`、复制。另有编辑、删除、swipe、推理与媒体 |

虚拟列表的默认参数见 `performance.md` §2.2：估计行高 200px、overscan 2、视口上限 32、贴底 5px。WebView 中的链接可以离开页面，图片可以请求远程地址。DOMPurify 去掉脚本标签后，扩展 HTML 仍在页面内执行。原生侧没有这层 DOM。

因此原生消息行的输入只有 `message` 的 `Index`、`Role`、`Name`、`Text`、`SendDate`。`Text` 已是展示正文。Go 侧不再判断 `display_text`，也不补工具调用 HTML。

## 2. MyGo 组件

| 能力 | 行为 | 消息行用法 |
| --- | --- | --- |
| `markdown.View` | CommonMark 与 GFM。`PreserveLineBreaks` 保留聊天换行。`Reveal.Unit = AtOnce` 一次显示，不走流式节奏 | 全部角色的 Markdown 正文 |
| `Options.OnLink` | 返回 true 时 `follow` 直接返回，不再 `OpenURL`，也不滚动到 `#` 锚点。脚注引用不经过 `OnLink`，只在视图内滚动 | 固定返回 true |
| `Options.LoadImage` | 为空时图片只显示说明，`image.go` 不启动加载。`FileImages` 会读本地文件 | 留空，不用 `FileImages` |
| `Options.HTML` | 为空时 HTML 块以等宽文本显示。行内未知标签（含 `script`）回落为原文；`img` 显示 `[alt]`；`b`、`i`、`code` 等格式标签仍生效 | 留空 |
| `Options.Code`、`Math` | 自定义代码块与公式渲染 | 留空。代码与公式按其文本显示 |
| `ui.Text(...).Selectable()` | 纯文本，可选中 | 纯文本开关打开时的正文 |
| `ui.List` | 只挂载视口与 overscan。`ScrollTo(i)` 的 `i` 是 items 下标，不是 key。`FollowEnd` 从末尾开始，滚离末尾后停止跟随 | 估计行高 280、overscan 1，与当前 `reader` 一致 |
| `ui.Current().Clipboard().SetText` | 写入剪贴板 | 复制整段 `message.Text` |

`SafeToOpen` 只允许 `http`、`https`、`mailto`。消息行不依赖这道过滤，因为 `OnLink` 已经先返回。

列表父级必须有界高度（`fill`：`Grow(1)`、`MinHeight(0)`、`MinWidth(0)`）。再套一层 `ScrollView` 会把行做成最多 4096 行的整页，虚拟列表失效。

单条列表行在挂载时排版本行的全部文本。一条超长正文若独占一行，滚到它时会整篇排版。消息行把超长正文切成多个列表行；拼接后与原文字节相同。复制始终用 `message.Text`，不用当前可见片段。

## 3. 消息行

实现在 `native/surface.go`，类型 `messageSurface`。调用方持有指针，不要复制结构体。`newMessageSurface` 在 `reader()` 开头调用一次，生命周期与 `query`、`focus` 相同：打开会话时创建，切换会话时随 `reader()` 重建。纯文本状态不放进 `workspace`，草稿仍按会话路径留在 `workspace`。

一条正文函数服务全部角色。角色只改变作者回退名、徽章和正文底色。Markdown 与纯文本由 `messageSurface.plain` 切换，默认 false。不为用户消息保留第二套纯文本渲染，也不做按消息的开关。

| 项 | 归属 |
| --- | --- |
| 作者 | `Name` 非空用 `Name`，否则 user→我、system→系统、tool→工具、其余→角色 |
| 徽章 | user→用户、assistant→角色、system→系统、tool→工具、其余→角色 |
| 楼层 | `#` 加 `message.Index` |
| 片段 | 多于一片时显示 `1/3` 这种序号，滚到长文中部仍能辨认楼层 |
| 日期 | `SendDate`，样式 `muted` |
| 用户正文底色 | `rail`，圆角 10，内边距 11×14 |
| 系统正文底色 | `tint`，圆角与内边距同上 |
| 角色与工具正文 | 无额外底色 |
| 聚焦行 | `focus.Get() == message.Index` 时整行 `tint`。`focus` 由 `reader` 写入 |
| 复制 | 按钮文字「复制」，标签「复制第 N 楼」，`N` 为 `message.Index`。剪贴板为整段 `Text` |
| 纯文本 | `PlainToggle()` 画出复选框「纯文本」。只在点击处理里写 `plain`。列表行只构建一次，正文用 `ui.Show(plain)` 在两支之间更换 |

样式只用 `library.go` 已有的 `rail`、`accent`、`tint`、`muted`、`fill`。名字为 `accent`、加粗、单行。

分片阈值 `surfacePartRunes` 为 8000 个码位：

- 字节长度不超过阈值时不切。
- 围栏外在换行处切开。围栏行是去掉至多三个前导空格后以 ` ``` ` 或 `~~~` 开头的行。
- 围栏内的换行不切，直到围栏结束，或该片达到 4 倍阈值。
- 没有换行的长行在 2 倍阈值处按码位切开，不切断 UTF-8。
- 各片按顺序拼接等于原文字符串。

`markdown.Options` 与当前 `reader` 的字号、行高、块间距、`PreserveLineBreaks`、`AtOnce` 相同，并设置 `OnLink`。不设置 `LoadImage`、`HTML`、`Code`、`Math`。草稿预览继续用 `reader` 自己的 `Options`：那是输入框预览，不是消息正文。两份 `Options` 不合并。

渲染函数只读 signal。`plain` 的写入在复选框点击里，`focus` 的写入仍在 `reader` 的搜索与「最新」里。

空会话仍由 `reader` 显示「会话中还没有消息」并返回，不调用 `Show`。

## 4. 交给 reader 的替换

当前 `reader`（`native/reader.go`）在列表行内按 `m.Role == "user"` 分成 `ui.Text` 与 `markdown.View` 两条正文路径（约 85–108 行）。搜索滚动是 `list.ScrollTo(matches[pos], s.Start)`（约 70 行），「最新」是 `list.ScrollToEnd()`（约 82 行）。`ScrollTo` 的参数是 `messages` 的切片下标。消息未分片时，该下标等于列表下标；分片后不再相等。`message.Index` 在 transcript 里与切片下标相同，`focus` 继续存这个数。

替换时在同一次改动中删除上述列表行，改为：

```go
view := newMessageSurface()
focus := ui.NewSignal(-1)
// 搜索工具栏里，在现有按钮旁：
view.PlainToggle()
// 搜索栏与 composer 之间，代替 ui.List：
view.Show(messages, focus)
```

滚动改为：

```go
view.ScrollTo(matches[pos])
view.ScrollToEnd()
```

`ScrollTo` 把切片下标映到该楼第一片的列表下标，再 `ScrollTo(..., s.Start)`。找不到该下标时不滚动。`list` 局部变量可以去掉。`composer(draft, &opts)` 保持不动，继续使用 `reader` 里的 `opts`。

替换之后，用户楼层也走 Markdown，复选框再切到纯文本。这是相对当前「用户纯文本、其余 Markdown」的行为变化。复制标签保持「复制第 N 楼」，`TestReader` 里对「复制第 334 楼」的点击仍然找得到按钮。

`Show` 必须放在已有的有界列里，与现在的 `ui.List(...).Style(fill)` 相同，不要再包 `ScrollView`。

# 原生界面与 TT 内核通信方案

本文记录 MyGo 原生界面与 TT（TauriTavern 2.5.0）JavaScript/Rust 内核之间的通信候选方案、现有机制核查结果，以及首个可验收的只读闭环。范围限于传输与授权边界，不涉及原生输入、模型请求或聊天写回实现；普通发送输入处理见 `yy/bridge` 分支的 `docs/yyTavern/generation.md`（`git show yy/bridge:docs/yyTavern/generation.md`），本文不重复输入提取。

## 1. 核查结论

TT 的页面级通信都终止于应用内 WebView 与 Rust host。仓库中没有可供外部原生进程直接加入的本机接口。

| 位置 | 实际机制 | 对原生通信的影响 |
| --- | --- | --- |
| `packages/app-use/src/index.ts`、`src/scripts/extensions/in-app-agent/src/tools.ts` | 观察、交互与截图引擎在页面内运行；工具注册走扩展工具桥 | 只能读取或操作当前 WebView 中的 DOM，无法跨进程连接 MyGo，也不能承载结构化状态流 |
| `docs/FrontendHostContract.md` §3.6、`src/tauri/main/bootstrap.js`、`src/tauri/main/context/index.js` | `window.__TAURITAVERN__` 暴露稳定的宿主 API；前端经 `safeInvoke`、事件与 Channel 调用 Rust | 该通道只存在于页面脚本与 Rust host 之间。页面脚本、第三方扩展和同源 iframe 共用同一组原生能力，宿主不区分调用者 |
| `src-tauri/crates/tauritavern/capabilities/default.json`、`src-tauri/crates/tauritavern/src/presentation/commands/registry.rs` | 默认窗口能力包含 core、剪贴板写入、opener 与通知；没有 `fs:*`、`dialog:*` 与 asset 协议。应用命令集中在单一 `invoke_handler` | 页面不能直接读写宿主文件。新增任何页面可调用的命令都会处于同一信任域，不能依靠 JS 调用方身份做授权 |
| `src-tauri/crates/tauritavern/src/infrastructure/agent_extension_tools.rs`、`src/tauri/main/api/agent-tools.js`、`src-tauri/crates/tt-contracts/src/extension_tools.rs` | 扩展用 `Channel` 注册工具；Rust 以 requestId 分发调用、等待回执、超时后发送 Cancel；未完成调用在页面卸载时清理 | 这是现成的“页面插件与 Rust 双向调用/取消”模式，可复用其请求-回执-取消语义。owner 只记录 WebView label（`main`），不能区分具体扩展 |
| `src/tauri/main/services/ai/generation-stream.js`、`src/tauri/main/services/ai/generation-sessions.js`、`src/tauri/main/routes/ai-routes.js` | JS 生成入口经路由调用 Rust `start_*_stream`，Rust 生成流会话按 seq 缓冲 chunk，JS 通过 `read_generation_stream` 消费并转成 SSE；取消由 JS 侧 AbortSignal 触发 `cancel_generation` 或 `close_generation_stream` | Rust 流是供应商原始 chunk，不含聊天身份、模板、宏、世界书、扩展事件或最终显示结果。`streamId` 与 `requestId` 由页面生成，注册表不绑定聊天或调用者；直接把它交给原生进程会绕过 JS 的显示与保存链路 |
| `src-tauri/crates/tt-application/src/services/generation_runtime/mod.rs`、`stream_session.rs` | 流会话全局按 `stream_id` 存取，读取游标有确认顺序与 16 MiB 回放上限；取消按 `request_id` 查全局注册表 | 序号、终态和取消语义可借鉴；现有标识不能作为原生权限句柄 |
| `src-tauri/crates/tt-adapter-workspace-shell/src/*`、`docs/Agent/Workspace.md` | `workspace.shell` 仅在 Bashkit/QuickJS/Python 受限环境与工作区视图中执行，不启动宿主程序，也不监听端口 | 它属于 Agent 工具执行环境，无法承担原生界面传输 |
| `native/history.go`、`src-tauri/crates/yy-history` | 原生应用按次拉起 `yy-history`，参数为文件路径，结果写 stdout；助手只读并校验文件未并发变化 | 适合静态只读解析，不提供长连接、事件、回执或取消；把它扩展为通用命令通道会扩大参数与执行面 |
| `src-tauri/crates/tauritavern/src/presentation/commands/chat_commit_commands.rs`、`src/tauri/main/api/chat.js` | 聊天读写与提交由 Rust 服务及 JS `chat-payload-transport` 管理，目标身份使用 `ChatHistoryLocator`（角色聊天为 `characterId + fileName`，群聊为 `chatId`） | 持久化单写者必须保留在 TT 内。原生端不应直接写 JSONL，也不应另建一套保存状态 |

## 2. 方案决策表

| 方案 | 复用面 | 授权与边界 | 结论 |
| --- | --- | --- | --- |
| 复用 `app-use` 或页面 API 作为原生传输 | 页面内观察与工具回调 | 仅限当前 WebView 页面；外部 Go 进程无法调用；快照会暴露页面文本 | 不采用 |
| 新建 loopback HTTP/WebSocket 或本机监听服务 | 可跨进程 | 需要监听端口、令牌与访问控制；同机其他进程和页面脚本都可能接触；扩大网络面 | 不采用 |
| 在 MyGo 进程内合并 Go 运行时与 Tauri/WebView 事件循环 | 可省 IPC | 两套 UI 事件循环与主线程约束冲突；需要 FFI、跨语言崩溃隔离与平台适配；现有代码没有可复用接口 | 不采用 |
| 由 TT Rust host 作为中介，复用现有 Tauri IPC/Channel 连接 WebView，并以宿主创建的子进程管道连接 MyGo | 页面侧继续使用现有 Channel/命令与扩展工具回执模式；原生侧沿用 `yy-history` 的父子进程模式，但使用固定双向帧协议；不监听端口，不接受任意命令 | 管道由 TT host 创建并继承给子进程，其他进程默认无法加入；Rust/JS 只发送固定 DTO；原生端只持有宿主签发的句柄，不传文件路径、URL、脚本或任意命令 | 首版采用 |
| 每次请求拉起一次 CLI 并输出 JSON | 与现有 `yy-history` 相同 | 适合静态快照；无法保持订阅、顺序流、回执与取消；进程生命周期成本高 | 仅保留给静态只读文件解析 |
| MyGo 直接消费 Rust `generation_stream` | 可复用流序号 | 绕过 JS 模板、宏、世界书、扩展事件与 `chat[]` 写入；流标识不绑定聊天；取消会让 JS 调用方悬挂 | 不采用 |

## 3. 推荐链路与职责

```text
TT JS 内核（模板、宏、世界书、扩展事件、ChatSurface DOM、chat[] 与保存）
        ↑ Tauri command / Channel（现有页面-Rust 通道）
TT Rust host（授权、目标身份、句柄、生命周期、单写者提交入口）
        ↕ 固定帧协议，stdin/stdout 管道（父子进程，无监听端口）
MyGo 原生进程（窗口、消息列表、只读投影渲染）
```

TT Rust host 创建 MyGo 子进程并持有管道端点；MyGo 只连接继承的管道。若改为 MyGo 启动 TT，TT 的日志占用 stdout，且授权边界转为由外部进程发起，因此首版由 TT host 管理子进程与管道更清楚。打包、签名与窗口关闭联动属于后续实现项。

页面侧新增的内核接口只服务宿主内部组合，不把底层帧协议或管道入口暴露到 `window.__TAURITAVERN__.api`。由于扩展与页面共享 WebView 权限，任何页面接口仍可能被扩展调用；Rust host 对每条请求重新检查能力、目标与状态，不依据调用者自称的第一方身份放行。

## 4. 授权、目标身份、取消与流式

### 4.1 授权

- 传输层授权来自 TT host 创建的子进程管道与启动握手；协议带版本号，拒绝未知版本、未知消息类型和超长帧。
- 消息类型限定为投影订阅、快照/增量帧、回执、取消与关闭等固定 DTO。不提供通用 `invoke` 转发、任意路径读取、任意 shell、URL 下载或脚本执行。
- 宿主为原生端签发不透明句柄，句柄记录所属原生进程、窗口与目标。MyGo 关闭、管道断开或窗口销毁时，宿主释放该进程的全部句柄并停止推送。
- 持久化仍只由 TT 的 JS/Rust 保存链路执行。原生端即使出现写意图，也只能作为后续显式用户动作经 JS 校验后进入既有保存入口，首版不开放。

### 4.2 目标身份

- 目标身份以 TT host 持有的当前聊天为准：角色聊天为 `characterId + fileName`，群聊为 `chatId`，并带稳定聊天标识与会话 epoch/revision。
- MyGo 订阅或操作时只提交宿主句柄，不提交任意聊天路径。切换聊天、删除聊天、页面重载或原生窗口切换时，宿主校验身份已变化即终止旧订阅，并为新目标签发新句柄。
- 后续发送与停止沿用 `yy/bridge:docs/yyTavern/generation.md` 的身份比对语义：在生成入口、命令阶段、写入前和用户消息阶段核对聊天身份；不一致时拒绝，不写入。原生端不保存第二份 `chat[]` 事实。
- 投影帧携带目标描述、epoch、revision 与递增 seq。原生端拒绝旧 epoch 或非连续 seq 的帧，宿主不把旧聊天数据重定向到新聊天。

### 4.3 取消与终态

- 取消使用宿主句柄，目标为某次订阅或操作。原生端取消自己的句柄时，宿主先关闭管道侧订阅，晚到帧按 epoch/seq 丢弃；取消操作幂等，重复取消返回同一终态。
- 生成取消必须进入 JS 生成控制器（现有 AbortSignal/生成收尾），由 JS 执行既有关闭流与终态处理，再向原生端回执最终状态；原生端不直接调用 `cancel_generation` 或 `close_generation_stream`。现有 Rust 注册表的 `request_id`/`stream_id` 不绑定调用者，不能直接充当原生权限句柄。
- 页面卸载、原生进程退出、管道错误都视为取消来源。已发生的持久化结果不回滚；原生端收到断开后不得假定操作未执行。

### 4.4 流式与背压

- 首版只传输 JS 已经生成的只读显示投影：快照帧给出目标身份、revision、总楼层与初始显示条目；增量帧按楼层与顶层内容块更新；终态帧给出完成、错误或取消及对应 revision。原始供应商 chunk、未格式化文本与扩展 DOM 不进入原生协议。
- 富文本中的脚本、iframe、第三方扩展运行节点继续留在 WebView；原生投影只携带可静态渲染的展示字段。无法由原生安全渲染的内容以占位或回退到 WebView 的边界标记表达，不在 MyGo 执行页面脚本。
- 帧按 seq 有序并经有界队列发送。原生端慢时，宿主合并同一楼层的中间内容更新，保留最新状态；终态帧与身份变更帧不得被合并丢弃。队列溢出或回执超时按错误关闭句柄，不做静默丢弃或补发猜测。
- 首版不实现模型流式；后续生成流仍由 JS 生成控制器消费，JS 将最终展示投影按同一帧协议推送。这样扩展事件、模板与保存顺序保持原路径。

## 5. 首个只读闭环验收

首个可验收闭环只包含“打开当前聊天并展示只读投影”，不接收输入、不触发模型请求、不写聊天或设置：

1. TT host 启动原生子进程并完成协议握手；拒绝未知版本与未握手消息，确认没有监听端口。
2. MyGo 请求订阅当前聊天；宿主解析当前聊天身份，由 TT JS 从现有 `chat[]` 与显示格式化链路生成只读投影快照，经 Rust host 转发。
3. MyGo 显示快照并回执 seq。宿主随后推送同一聊天的测试用增量帧（可由既有内容更新路径驱动，不发起模型请求），验证顺序、块更新合并与末帧落盘。
4. 切换聊天、原生端取消、关闭窗口或断开管道时，旧订阅关闭且不再交付帧；重新订阅只看到新目标身份。
5. 全程聊天文件字节、`chat[]` 与设置保持不变；扩展事件不被伪造为消息业务事件；模型请求数为零。

该闭环验证授权边界、目标身份、流序号、回执、取消与单写者约束。普通输入、生成启动、停止按钮、写回、扩展富文本交互与打包集成均不在其中。

## 6. 未实现项

- TT Rust host 与 MyGo 之间没有子进程管道桥、握手、固定帧编解码、有界队列与进程清理。
- TT JS 没有面向原生的只读显示投影 DTO 或订阅控制器；`api.chat.history` 提供聊天数据查询，`api.chatSurface` 的 participant 只服务同一 WebView 内的 DOM 投影，均未连接外部进程。
- 没有宿主签发句柄、原生进程/窗口归属、目标 epoch 校验与统一取消语义；现有扩展工具 owner 仅为 WebView label。
- 没有原生端订阅、回执、背压与旧帧拒绝代码；`native/` 当前仅包含只读文件扫描、历史解析与界面，不含 TT 通信客户端。
- 没有原生发送、停止、保存入口；普通发送输入链路按既有文档保持未接入状态。
- 没有子进程打包、签名、异常退出回收与跨平台适配方案。
- 没有传输相关测试；本文只记录设计与核查依据。

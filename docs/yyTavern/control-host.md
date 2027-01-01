# 受限实验 v2 的 Rust 父端

日期：2027-01-01。帧、动作前提与结果字段以 `8fb09117` 的 `docs/yyTavern/protocol-v2.md` 为准。发送标识按已确认决定：`send` 的 `clientRequestId` 从 `req-1` 起使用单调十进制编号，宿主保存高水位与最近 64 条完成记录，淘汰后同号重试拒绝为 `unavailable`，不得重复执行。v1 仍以 `docs/yyTavern/host.md` 和 `protocol.md` 为准。

本树分支 `yy/control-host`。只改 Rust 父端、宿主内部命令和本文件；JS 与 Go 子进程由其他线程接。

## 一条管道

v1 与 v2 共用 `yy-native-reader` 的状态机、`Child` 槽和 `yy_publish_projection`。版本在父进程启动子进程时确定，不在连接上协商。

| 宿主参数 | 子进程参数 | 帧的 `v` |
| --- | --- | --- |
| 无 | 不启动 |  |
| 只有 `--yy-native-reader` | 同目录 `yyTavern --tt-stdio` | 1。`ready` 只有 `v` 与 `type` |
| 只有 `--yy-native-reader-v2` | 同目录 `yyTavern --tt-stdio-v2` | 2。`ready` 另有固定 `capabilities` |
| 两个参数都有 | 不启动 |  |

参数必须整段相等，`--yy-native-reader=1` 与 `--yy-native-reader-v2=1` 不算。非 macOS 上两个启动函数都返回不支持，不创建进程。两个宿主参数同时出现时 `yy_native_reader_enabled()` 为 `true`，`yy_publish_projection` 返回错误，两个子进程都不创建。只开 v2 时 `yy_native_reader_enabled()` 为 `false`，`yy_publish_projection` 在 v2 下可用。

## v2 握手与订阅

`hello` 与 `subscribe` 只有 `v` 与 `type`。父端 `ready` 在 `v=2` 时只多出 `capabilities`，数组逐项等于 `["openExtensions","send","stop"]`。此后复用 v1 的 `snapshot`、`ack`、`cancel`、`end`、`seq`、`revision` 与超时规则；v2 快照的 `v` 为 2。

v2 动作只在订阅已写出快照、无在途快照、`ack` 已核销且帧内 `handle`、`epoch`、`revision` 与已回执快照一致时进入页面。动作帧不带 `target`，宿主用已回执快照上的 `target`。已 `end` 句柄上的动作与回执静默丢弃，不写 `result`。动作身份失败写 `rejected` / `identity`，连接保持。未知类型、未声明字段、错误 `v`、越界或错误方向关闭连接。

## 内部命令与单向通道

页面在 `APP_READY` 后调用一次 `yy_v2_bind({ toPage })`。`toPage` 是唯一通道，只能由宿主向页面发送动作载荷；页面不向宿主回传通道消息。

- `yy_v2_bind`：只接受标签 `main` 的 WebView。v2 子进程未运行、调用者非 `main`、同一连接已绑定过时返回 `false`，不替换通道。
- `yy_v2_present({ actionId })`：只接受标签 `main`。核对 `actionId` 属于在途 `openExtensions`，且该动作三元组仍等于当前已回执快照，然后调用既有 `present_main_window`；呈现与再次确认都成功才返回 `true` 并记录该动作已呈现。
- `yy_v2_result({ result })`：只接受标签 `main`。按 `actionId` 查找在途动作，校验精确字段、状态、原因与代次，核销一次并写回管道。失效、未知、重复或旧绑定回执忽略；能归属到有效在途动作的异常回执（含缺少 `status`）结束为 `rejected` / `unavailable`。

页面重载在 `PageLoadEvent::Started` 触发离开：父端写出 `changed`，使当前绑定失效，并清掉在途动作与停止记录。旧绑定上的迟到回执不得归到新绑定；同一连接绑定丢失后再次 `yy_v2_bind` 返回 `false`，恢复需要重新启动。

宿主到页面的载荷只含协议键：`openExtensions` 为 `actionId`、`action`、`target`；`send` 另含 `text`；`stop` 另含 `generation`。`actionId` 由宿主按 `a-1` 起单调分配，不复用。日志与结果帧不记录 `text`、`author`、`id`、`chatId`。

## 动作规则

- `send`：`clientRequestId` 必须符合协议字符集，并按 `req-<正整数>` 解析。首见号码更新高水位，结果记录保留最近 64 条；完成记录在相同活动 `handle` 与 `epoch` 上重放原结果（包括拒绝结果），在其他会话复用同号拒绝为 `duplicate`；低于或等于高水位且已不在最近记录中的号码拒绝为 `unavailable`。在途同号静默等待，另一号码在前一笔未完成时立即拒绝为 `unavailable`，不替换原动作。trim 后为空、以 `/` 开头或群目标在进入页面前直接拒绝，原因分别为 `unavailable`、`command`、`unavailable`。页面接受回执必须带正安全整数 `generation`；信息写入 `message_sent` 后才由页面回传 `accepted`。
- `openExtensions`：同一时刻只允许一笔在途动作，重复到达拒绝为 `unavailable`。只有页面调用过成功的 `yy_v2_present` 后，`accepted` 回执才写为 `accepted`；未呈现即回 `accepted` 结束为 `rejected` / `unavailable`。
- `stop`：先做结构、已结束句柄、活动 `handle`/`epoch`、已回执快照与群目标检查。存在更新的已接受 `generation` 时，旧代次一律拒绝为 `generation`；当前最后一代同号已成功停止时直接重放 `accepted`（不受后续 `revision` 推进影响），同代次在途重复静默等待；其余新停止要求 `revision` 等于已回执快照，页面只对当前最后一代调用一次停止，回执代次须与请求一致。订阅结束、连接关闭或接受更新一代发送时释放停止记录。

## 生命周期与验收

进程 `Exit` 仍走 `shutdown`：已有句柄时尝试写 `closed`，关闭管道并回收子进程。主窗口开始加载时结束订阅并失效 v2 绑定。连接关闭或退出会清空在途动作与绑定。

`yy-native-reader` 测试使用合成管道与通道接收端，不启动 `yyTavern`，不读用户目录，不发模型请求。覆盖 v1 回归、v2 能力表、三元组校验、发送去重与最近 64 条淘汰、停止幂等与代次优先级、`openExtensions` 呈现前置、单次绑定与重载后旧回执丢弃。

命令：

```bash
RUSTUP_TOOLCHAIN=nightly-2026-11-08 CARGO_BUILD_JOBS=4 CARGO_TARGET_DIR=/Users/bohao/Desktop/yyTavern/src-tauri/target cargo test --offline --manifest-path src-tauri/Cargo.toml -p yy-native-reader
RUSTUP_TOOLCHAIN=nightly-2026-11-08 CARGO_BUILD_JOBS=4 CARGO_TARGET_DIR=/Users/bohao/Desktop/yyTavern/src-tauri/target cargo check --offline --manifest-path src-tauri/Cargo.toml -p tauritavern --lib
```

未完成项：页面侧 JS、Go 子进程的 `--tt-stdio-v2` 与窗口实际呈现不在本分支；真实 Tauri 命令调用、WebView 重载与 `present_main_window` 未做实机验证。

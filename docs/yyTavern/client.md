# 原生只读订阅

`yyTavern --tt-stdio` 是协议 v1 的子进程。父进程是 TT 宿主：创建管道，写子进程的标准输入，读子进程的标准输出。子进程不监听端口，不读用户目录，不启动 `yy-history`。

帧以 `1616618` 的 `docs/yyTavern/protocol.md` 为准。第 11 节优先于本文草稿之外的任何旧说法。`transport.md` 里的增量帧不进入这一版。

## 启动

普通启动仍进入会话、资源、插件三页，数据目录与 `yy-history` 的用法不变。

`--tt-stdio` 单独出现。此时不解析数据目录，不调用用户主目录，不启动 helper。窗口只渲染管道里的当前会话。标准输出只写协议帧。错误写到界面和标准错误，格式是 `yy-stdio: ` 加原因，不含消息正文。

## 子进程状态

一次连接开头固定是 `hello`、`ready`、`subscribe`。`hello` 和 `ready` 不在后续订阅里重复。`subscribe` 不带目标。发出新的 `subscribe` 之前先清空本地会话和界面。

| 状态 | 接受的帧 | 结果 |
| --- | --- | --- |
| 等待 ready | `ready` | 清空后写 `subscribe` |
| 已订阅，尚无 snapshot | `snapshot` | `seq` 必须是 1，显示后写 `ack` |
| 会话进行中 | `snapshot` 或 `end` | 见下文 |
| 已结束 | 任何帧 | 非法，关闭管道并清空 |

同一订阅内，后续 `snapshot` 必须是同一个 `handle`、同一个 `epoch`、同一个 `target`。`revision` 严格增大，可以跳号。`seq` 从 1 连续加 1，不跳号也不回退。`rows` 的长度是 `min(total, 50)`，`index` 从 `total - len(rows)` 连续到 `total - 1`。`total = 0` 时 `rows` 是空数组。`index` 是整场聊天从 0 计数的绝对下标，界面的楼层就是这个数。

`end.seq` 是最后一帧已显示 `snapshot.seq` 加 1。尚无 snapshot、因此尚无 handle 时，收到 `end` 视为非法。子进程在这个时刻也不发 `cancel`。

`end.reason`：

| reason | 界面 | 随后 |
| --- | --- | --- |
| `changed` | 清空，显示正在等待新的当前会话 | 再写一条 `subscribe` |
| `cancelled` | 清空，显示已取消 | 不再订阅 |
| `closed` | 清空，显示已离开会话 | 不再订阅 |

用户按下「取消」时，这次点击绑定界面当时已经显示的 `handle` 和 `epoch`。子进程只在当前仍是这一活动订阅时写出 `cancel`，然后仍接受同一会话的后续合法 `snapshot` 并回 `ack`，直到 `end`。这样父进程在看到 `cancel` 之前已经写进管道的下一帧不会把连接判死。没有 `handle` 的点击忽略。订阅已经结束，或 `handle`、`epoch` 已经不同时，这条旧意图丢弃，不取消后面的会话。尚未送出的旧点击会被新的点击替换，新点击不会因为通道里还有旧信号被丢掉。`cancel` 本身不自动重新订阅；是否再订阅只看 `end.reason`。

关窗且当前有 handle、尚未写出 `cancel` 时，子进程尽力写一条 `cancel`，然后关闭管道，不等待 `end`。没有 handle 就只关管道。

非法帧、半行、超限、非法 UTF-8 和管道断开使用同一关闭结果：标准错误和界面给出原因，清空句柄、序号和在途快照，关闭管道两端。此后标准输出不再写。断开时写不出 `end` 也不补帧。标准错误只有 `yy-stdio: ` 加原因。

上述路径里 `serve` 返回时，若窗口上下文仍有效，子进程调用 `App.Quit()`。它在主线程先关掉窗口，再停事件循环，不调用 `os.Exit`。窗口已经先关时上下文已取消，会话协程不再请求退出，避免在关闭过程里重入。主动 `cancel` 和 `end.reason` 为 `cancelled` 或 `closed` 都不结束进程；进程留到管道断开。

## 子进程写出的帧

编码是 UTF-8、紧凑 JSON、以 LF 结束，不转义中文，也不转义 `<`、`>`、`&`。

```text
{"v":1,"type":"hello"}
{"v":1,"type":"subscribe"}
{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":1}
{"v":1,"type":"cancel","handle":"h-1","epoch":1}
```

`ack` 的 `handle`、`epoch`、`seq` 与刚显示的那帧 `snapshot` 一致。读循环可以让缓冲预先读到字节，但下一帧要等这条 `ack` 写完才解析。

## 父进程仍要做的事

这些不在本目录的 Go 代码里。

- `yy_native_reader_enabled()` 返回 bool。未启用时 `yy_publish_projection` 返回 false，并且不启动进程。启用且这帧被接收时返回 true。
- 父进程分配 `handle`，合并同一会话里尚未写出的投影，并保证同时只有一帧 `snapshot` 在途。
- 父进程在写出 `end` 之后，对这个旧 handle 上迟到的 `ack` 和 `cancel` 幂等忽略，不影响新会话。
- 父进程按第 5 节写 `ready`、`snapshot` 和 `end`。`rows[].text` 只作为静态文本。`rich = true` 表示交互留在 TT，子进程不执行脚本，也不解释 Markdown。

## 范围外

Rust 宿主、`yy_publish_projection`、JS 投影、写入聊天、打包，以及 `native/reader.go` 的行样式，都不在这次实现里。

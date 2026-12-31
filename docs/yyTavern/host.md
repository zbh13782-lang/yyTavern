# TT 宿主与 yyTavern 子进程

协议以 `1616618` 的 `docs/yyTavern/protocol.md` 第 11 节为准。本文只记录 Rust 父端的落点。`protocol.md` 未改。

## 位置

管道、帧校验和父端状态机在 `src-tauri/crates/yy-native-reader`。该 crate 不依赖 Tauri，也不依赖 `tt-*`。

`tauritavern` 只做四件事：识别启动参数、注册命令、在主窗口开始加载时结束订阅、在进程退出时关掉子进程。

不为此新增 port 或 adapter。调用方只有宿主这一处，具体 IO 不进 `tt-application`。crate 边界脚本的名单与 `yy-history` 一样不包含它。

## 开关与进程

进程参数里出现恰好为 `--yy-native-reader` 的一项时，`yy_native_reader_enabled()` 为 `true`。`--yy-native-reader=…` 不算开启。该项后面如果还有别的参数，不把它当成程序路径。

开启时，只在 macOS 上启动当前可执行文件所在目录中的 `yyTavern`，参数只有 `--tt-stdio`。不搜索 `PATH`，不接受外部路径。标准输入和标准输出是帧管道，标准错误原样继承，不解析成帧。

其他系统即使带了开关也不启动进程。这些系统上库和验收程序仍然可以编译；`spawn_sibling` 返回不支持，不创建进程。启动失败时命令返回错误，不返回 `true`。

没有该参数时不创建进程，`yy_publish_projection` 返回 `false`。

## 父端状态

一条连接的开头是子 `hello`、父 `ready`、子 `subscribe`。`hello` 与 `ready` 不在后续订阅里重复。当前订阅没有结束时又收到 `subscribe`，关闭连接。

父只在持有页面投影且当前没有在途 `snapshot` 时写出 `snapshot`。`handle` 在该次订阅的第一帧 `snapshot` 写出时分配，形如 `h-1`。`seq` 每次 `subscribe` 之后从 1 连续增加，只有实际写出的 `snapshot` 占用序号。

同一连接上，同一个 `target`（`kind`、`id`、`chatId`）第一次写出时分配 `epoch`，从 1 递增。此后该目标的 `snapshot` 沿用这个 `epoch`，包括 `end` 之后的新订阅。`revision` 在该 `epoch` 上严格递增。新订阅使用新的 `handle`，`seq` 重新从 1 开始。离开或重载丢掉尚未写出的投影，不擦除这张 `epoch` 表。

同一时刻只有一帧 `snapshot` 在途。等待 `ack` 期间，同一目标的新投影只保留最后一帧，`ack` 到达后写出。`revision` 与 `seq` 各增加 1，`epoch` 不变。目标变化时立即写 `end`，`reason` 为 `changed`，不等待在途 `ack`；新投影留到下一次 `subscribe` 再写成 `snapshot`。

`end.seq` 是最后一帧已写出 `snapshot.seq` 加 1。还没有 `handle` 时不写 `end`。写出 `end` 之后不再对该 `handle` 写 `snapshot`。旧 `handle` 上迟到的、格式合法的 `ack` 与 `cancel` 忽略。格式不合法的帧仍然关闭连接。

`projection` 为 `null`，以及主窗口 `PageLoadEvent::Started`，都按离开处理。已有 `handle` 时写 `reason` 为 `changed` 的 `end`，并丢掉尚未写出的投影。下一次 `subscribe` 不收到旧行，只等待之后新到的投影。还没有 `handle` 时不写 `end`。

用户 `cancel` 写 `cancelled`。进程 `Exit` 写 `closed`。这两条结束之后，父端在下一次 `subscribe` 并且又有新投影之前不再写 `snapshot`。只有 `changed` 允许子进程自动再 `subscribe`。

页面上报的未声明字段、越界、路径和错误枚举只拒绝这一次上报，不写帧，命令不返回 `true`，连接保持。管道上的非法帧、半行、坏 UTF-8、超长行、错误方向和在途 `ack` 错配则关闭连接并清空这一连接的协议状态，不补 `end`。

`snapshot` 写出之后，10 秒内没有配上的 `ack`，父端关闭连接，不补 `end`。之后的 `yy_publish_projection` 返回错误。测试可以传入更短的时限。管道写满时，退出仍尝试写 `closed`；这一写完不成就关掉管道并结束子进程，不等待 `ack`。

`target` 的 `id` 与 `chatId` 必须非空。出现 `/`、`\`、以 `~` 开头，或以盘符 `C:` 这种形式开头，视为路径，拒绝。

页面命令在状态被接受后返回，不等待子进程的 `ack`，因此不堵住界面线程。关闭用户数据文件和发起模型请求都不在这条路径上。日志不记录 `author`、`text`、`id` 或 `chatId`。

## 命令

`yy_native_reader_enabled()` 返回布尔值，表示启动参数，不表示子进程仍然存活。

`yy_publish_projection({projection})`：

- 未启用：返回 `false`，不启动进程。
- 启用且投影已接受：返回 `true`。`null` 也按接受处理。
- 投影不合法：返回错误，不写帧。
- 启用但进程没起来或连接已关闭：返回错误，不返回 `true`。

这两个命令不写入 `window.__TAURITAVERN__.api`。现有 capabilities 没有应用级命令白名单，`removeUnusedCommands` 不会摘掉它们。

## 收尾

主窗口 `PageLoadEvent::Started` 走与 `projection == null` 相同的离开：已有 `handle` 时写 `changed`，并清掉尚未写出的投影。还没有 `handle` 时不写 `end`。

进程 `Exit` 时，若管道仍可写且已有 `handle`，先写 `closed`，再关掉管道并结束子进程。写不出时直接结束，不补帧。管道里还有未写完的字节时同样结束，不等待 `ack`。

子进程的 `Child` 只放在一处。IO 线程和 500ms 超时兜底都从这一处取走后再 `kill` 和 `wait`。取走之后不再按 pid 发信号。线程尚未接管子进程就失败时，同一处负责回收。

## 同目录验收

显式运行：

`cargo run --manifest-path src-tauri/Cargo.toml -p yy-native-reader --bin yy-native-reader-accept`

验收程序与 `yyTavern` 必须在同一目录。它只启动这个同目录程序，参数只有 `--tt-stdio`，并写入两份合成投影，目标是 `角色甲` / `聊天一`。中间用 `projection == null` 写 `changed`。两份 `snapshot` 都要被 `ack`。同目录没有 `yyTavern`，或子进程没有按协议 `ack`，进程以非 0 退出。

当前 `native/main.go` 没有 `--tt-stdio`，默认 `-data` 指向用户目录并打开窗口。不要把现有界面程序放到验收程序旁边，也不要改用它来跑这一命令。

## 范围外

协议第 7 节没有 `ack` 超时这一项。父端仍按上面的时限关闭连接。

不扫描 `text` 里的脚本。静态文本由页面侧保证。

不修改 `protocol.md`，不实现 Go 子进程和页面投影。

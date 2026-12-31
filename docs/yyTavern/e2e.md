# 第一步独立进程验收

本文件记录 `yy/e2e` 对 MyGo 子进程标准管道的第一步验收。协议以 `1616618` 的 `docs/yyTavern/protocol.md` 为准，blob 为 `1d6647e5e2ae86f2038e31ce73e872a0b81b77a4`，与本分支 `e0e156c` 里的 `protocol.md` 相同。传输约束见 `docs/yyTavern/transport.md`，基线 `8e40905`。父进程写子进程 stdin，读子进程 stdout。子进程固定文件名 `yyTavern`，参数只有 `--tt-stdio`。宿主不接受外部程序路径。不监听端口。

## 范围

工具路径是 `tests/yy-native-e2e/run.mjs`。它充当父进程替身。`--bin` 只属于这个工具，用来指向临时编译出的 Mach-O。协议里的宿主仍然只启动同目录固定文件名。

本步覆盖协议 §10 里父进程替身能直接观察的部分：

1. 子进程写出 `hello`，父进程回 `ready`，子进程再写 `subscribe`。
2. 父进程写 `total` 为 52 的角色 `snapshot`。`rows` 长度为 50，`index` 从 2 连续到 51。子进程回的 `ack` 与该帧的 `handle`、`epoch`、`seq` 一致。
3. 父进程写 `reason` 为 `changed` 的 `end`，`seq` 为 2。子进程再次 `subscribe`。父进程再写群聊 `snapshot`，子进程回对应 `ack`。
4. 关闭 stdin 后，子进程在时限内退出。
5. 握手后写入 `{"v":1,"type":"nope"}`，子进程在时限内退出。
6. 存活期间不监听 TCP，命令行只有 `--tt-stdio`，打开的路径不落在用户主目录下。

协议 §7 要求关闭管道并清空本连接状态。本工具把 stdin 结束或非法帧之后进程在时限内退出当作第一步通过条件。进程只关管道但仍存活时，本工具失败。

下列项目不在本工具里：宿主 `--yy-native-reader`、`yy_publish_projection`、同一会话合并、`closed`、`cancel` 后的幂等忽略、页面像素、TT 完整联调。样例通过只说明帧字节与校验器一致。

## 分支现状

记录时间为本文件写入时。

| 分支 | HEAD | 工作树 | 与本步的关系 |
| --- | --- | --- | --- |
| `yy/e2e` | `e0e156c` | 本文件与 `tests/yy-native-e2e/` | 验收工具 |
| `yy/client` | `d8c1762`「接入 --tt-stdio 只读订阅并显示当前会话」 | 干净 | 已有 `--tt-stdio`。`runStdio` 进入 `mygo.App.Run()`。`serve` 在界面协程里运行，管道结束后该函数返回，窗口循环仍在 |
| `yy/host` | `8e40905` | 未跟踪 `docs/yyTavern/host.md`、`src-tauri/crates/yy-native-reader/` | 本步未编译、未运行 |
| `yy/live` | `31006a7` | 干净 | 页面验收不在本工具里 |

## TT 隔离

独立临时 macOS 应用标识、独立 WebView 存储、独立 portable 数据这三项没有同时成立。本步不启动 `com.tauritavern.client`，不启动已安装应用，不启动 `native/dist`。

1. 应用标识写在 `src-tauri/crates/tauritavern/tauri.conf.json`，值为 `com.tauritavern.client`。本仓库没有运行时改标识的入口。
2. `create_main_window`（`src-tauri/crates/tauritavern/src/app/host/window.rs`）没有调用 `data_directory` 或 `data_store_identifier`。依赖里的 wry 0.57.0 在非无痕、且没有 `data_store_identifier` 时使用 `WKWebsiteDataStore::defaultDataStore`（`wry-0.57.0/src/wkwebview/mod.rs`）。这条路径按应用标识取默认库。portable 的 `data_root` 不参与该选择。
3. portable 由 `TAURITAVERN_RUNTIME_MODE=portable`、可执行文件旁的 `portable.flag`，或 cargo feature `portable` 进入（`src-tauri/crates/tauritavern/src/infrastructure/paths.rs`）。`app_root` 是可执行文件目录，`data_root` 是 `app_root/data`。同目录的 `tauritavern-runtime.json` 可以把 `data_root` 改成配置里的路径。`resolve_runtime_paths` 会 `create_dir_all` 数据目录和日志目录。

## 工具

`package.json` 的 `test:contracts` 只匹配 `tests/*.test.mjs`。`tests/yy-native-e2e/run.mjs` 不在这个 glob 里。直接执行且没有 `NODE_TEST_CONTEXT` 时才进入 `main`。`node --test` 会设置该变量，因此不进入 `main`，也不启动子进程。

无 `--bin` 时只校验样例，不创建子进程。有 `--bin` 时：

- `realpath` 之后必须在用户主目录之外。
- 路径中出现 `native/dist`，或路径以 `.app` 结束，或路径包含 `.app/`，都拒绝。
- 必须是带执行位的普通文件。前 4 字节为 `feedface`、`cefaedfe`、`feedfacf`、`cffaedfe`、`cafebabe`、`bebafeca` 之一。`#!` 拒绝。
- 不从环境变量读取二进制路径。找不到文件时的错误不回显路径。

样例包含协议 §5 的九条紧凑帧，以及与 `cancelled` 同形的 `changed`、`closed` 两条 `end`。另生成 `total` 为 52 和 `total` 为 0 的窗口。拒绝项包括额外字段、`v` 不为 1、未知类型、小数、`epoch` 为 0、缺字段、路径样标识、`rows` 长度不符、`index` 不连续、非法 `reason`、空行、非对象、半行，以及单字节 `0xff`。

## 进程场景

子进程的 `cwd`、`HOME`、`TMPDIR` 都是 `os.tmpdir()` 下的 `yy-native-e2e-*`。环境只有 `PATH=/usr/bin:/bin:/usr/sbin:/sbin`、`HOME`、`TMPDIR`、`LANG=C`。参数只有 `--tt-stdio`。`detached` 为真，超时后对进程组发 `SIGKILL`。

时限：`HELLO_MS` 5000，`FRAME_MS` 2000，`EXIT_MS` 3000，`SESSION_MS` 20000。

顺序：

1. 等待 `hello`，然后检查命令行、打开路径和 TCP 监听。
2. 写 `ready`，等待 `subscribe`。
3. 写角色 `snapshot`：`handle` 为 `h-1`，`epoch` 为 1，`seq` 为 1，`total` 为 52。等待 `ack`，三个字段必须一致。再次检查进程。
4. 写 `end`：`handle` 为 `h-1`，`epoch` 为 1，`seq` 为 2，`reason` 为 `changed`。等待下一次 `subscribe`。
5. 写群聊 `snapshot`：`handle` 为 `h-2`，`epoch` 为 2，`total` 为 1。等待对应 `ack`。
6. 结束 stdin，等待退出。

非法场景在握手场景失败时不启动。它先确认 `{"v":1,"type":"nope"}` 被校验器拒绝，再走到 `subscribe`，写入该行，等待退出。

存活期间用 `lsof -nP -Fn -p <pid>` 读取打开路径。路径原文或 `realpath` 等于用户主目录的 `realpath`，或位于其下，即失败。失败信息不包含路径。`lsof -nP -a -p <pid> -iTCP -sTCP:LISTEN` 有输出即失败。`ps` 的参数不得包含 `-data`、`com.tauritavern.client` 和用户主目录，且必须包含 `--tt-stdio`。

`lsof` 只看到检查当时仍打开的描述符。已经关闭的短暂打开不会留下记录。

stderr 最多保留 2000 字，其中用户主目录字符串替换为 `<home>`。

## 编译与传入

在 `yy/client` 的 `native` 目录编译到主目录之外的临时目录，再把该路径传给 `--bin`。不要对 `native/dist`、已安装 `.app`、用户主目录内的路径执行 `--bin`。

```sh
tmpdir=$(mktemp -d /tmp/yy-native-e2e.XXXXXX)
cache=$(mktemp -d /tmp/yy-go-cache.XXXXXX)
cd /Users/bohao/Desktop/yyTavern/.worktrees/client/native
GOCACHE="$cache" GOPROXY=off GOSUMDB=sum.golang.org go build -mod=readonly -trimpath -o "$tmpdir/yyTavern" .
node /Users/bohao/Desktop/yyTavern/.worktrees/e2e/tests/yy-native-e2e/run.mjs --bin "$tmpdir/yyTavern"
```

`-mod=readonly` 与 `GOPROXY=off` 用来避免改写 `go.sum` 和拉取模块。`GOCACHE` 放在 `/tmp`，避免把编译缓存写进用户主目录。

## 本轮命令

工作目录是 `/Users/bohao/Desktop/yyTavern/.worktrees/e2e`。Node 为 v24.16.0。

`node --check tests/yy-native-e2e/run.mjs` 退出码 0。

`node tests/yy-native-e2e/run.mjs` 输出：

```text
样例: 合法 13，拒绝 17
尾窗: total=52 rows=50 index=2..51
进程: 未运行，未传入 --bin
```

`node --test --test-reporter tap tests/yy-native-e2e/run.mjs` 退出码 0。输出里没有样例行，也没有子进程。测试运行器把该文件计为 1 个通过项。`tests/*.test.mjs` 的匹配结果中，路径含 `yy-native` 的数量为 0。

进程模式使用 `yy/client` `d8c17621e9d455ed535f3216770902da9cb565f4`。`go build` 产出 Mach-O 64-bit executable arm64。随后：

```text
样例: 合法 13，拒绝 17
尾窗: total=52 rows=50 index=2..51
断开后未退出
yy-stdio: 管道已关闭
```

退出码 1。工具在 `断开后未退出` 之前已经完成 hello、52 条尾窗的 `ack`、`changed` 后的再次 `subscribe` 和群聊 `ack`，并完成两次存活检查。stderr 只有管道关闭这一行，对应子进程 `onEOF`。进程没有在 3000 毫秒内退出。非法帧场景没有启动。工具在结束时杀掉该进程组。临时二进制和 `GOCACHE` 已删除。编译后 `yy/client` 工作树仍干净。

## 交接

- `docs/yyTavern/handoff.md` 仍把协议记为 `f166387`，并写「§11 四项未决」。`1616618` 的 `protocol.md` 第 11 节标题是「已决」，共六项。本线程没有改 `handoff.md`。
- 子进程在管道关闭后继续留在 `mygo.App.Run()`。本工具按「断开退出」判失败。客户端与协议文件不在本线程范围内。
- 宿主侧验收和 TT 完整联调仍不启动。未证实隔离之前不启动真实 TT。

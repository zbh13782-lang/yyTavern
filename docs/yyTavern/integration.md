# 导航集成顺序与接口测试

本文记录主树 `yy/macos` 上已合入的固定提交，以及导航第三项的接入。`handoff.md` 不在本文范围。

## 顺序

共同基点 `746dd5c`。合入前主树为 `641298a`。两次都先用 `git merge-tree --write-tree --name-only` 确认无冲突，再用 `git merge --no-ff`。未暂存其他线程已改的 `docs/yyTavern/README.md`、`verification.md`、`handoff.md`、`roadmap.md`、`native/reader_test.go`。

| 顺序 | 合入提交 | 合并提交 | 内容 |
| --- | --- | --- | --- |
| 1 | `620375d` | `426b1b1` | 顶部分段「会话 / 资源」，`resourcesPage(root)` 按需首访，切页保留会话与资源状态 |
| 2 | `ec3908b` | `aa94a85` | `pluginsPage(root)`，只列已安装扩展与启用状态，临时目录不打开正式库 |

导航第三项在上述两次合并之后改 `native/navigation.go` 与 `native/navigation_test.go`，提交 `0654889`。

## 接口

`main` 仍只调用 `navigate(root, helper)`。分段为「会话」「资源」「插件」，对应下标 0、1、2。

- 0：进入时创建 `library(root, helper)`。
- 1：第一次切到「资源」才创建 `resourcesPage(root)`。
- 2：第一次切到「插件」才创建 `pluginsPage(root)`。

已创建的页面放在 `Hidden` 列里。离开页面只隐藏，不拆掉。滚动、选中项、草稿，以及插件页里点击「打开原版扩展环境」后的拒绝文案，切回后仍在。

`pluginsPage` 只接收当前 `root`。测试使用 `t.TempDir()`。该路径不是标准默认目录时，页面在点击前已经显示「当前不是标准默认目录，未启动已安装的 TauriTavern」。点击「打开原版扩展环境」后，同一句再增加一条，不出现「已请求打开 com.tauritavern.client」，不执行 `open`。离开后再回到插件页，点击增加的这条文案仍在。

`TestLibraryCatalogRetry` 使用另一处临时目录，核对的是拒绝反馈、不启动正式应用，以及会话目录失败和重试之后状态仍在。进入插件页时上述拒绝句已经出现。点击后再增加一条，并且不出现「已请求打开 com.tauritavern.client」。会话目录改为不可读、重试恢复后，再进入插件页，多出的这条拒绝文案和「重试扩展」仍在。

## 测试

`TestNavigationKeepsPages` 在临时目录写入真实 JSONL、世界书和一份扩展清单，用 `ui.NewTester` 无窗驱动 `navigate`。覆盖：

- 首屏只有会话；资源和插件正文在第一次进入前不出现。
- 进入资源页后插件清单仍不出现。
- 会话滚动、选中项和草稿在切到资源、插件后再返回时保留。
- 资源选中项在切到插件后再返回时保留。
- 插件清单、计数和拒绝文案在切走再返回时保留。
- 界面不出现清单脚本、`settings.json` 中的测试密钥，也不出现「已请求打开 com.tauritavern.client」。
- 860×560 下主导航仍可见，会话页仍铺满剩余高度。

命令：

```bash
cd native && GOSUMDB=sum.golang.org gofmt -w navigation.go navigation_test.go && GOSUMDB=sum.golang.org go vet ./... && GOSUMDB=sum.golang.org go test -count=1 ./...
```

导航提交 `0654889` 当时没有跑完整 `pnpm run check`。该检查在 `8d67147` 之后执行，分项见下文。本机没有完整 Xcode。打包尚未在本轮重建。

## 后续合入

| 合并提交 | 合入提交 | 内容 |
| --- | --- | --- |
| `e0e156c` | `34cc118` | 资源页角色卡文本块选择，并保留重复世界书行 |
| `8d67147` | `4e500ce` | 发送跳过网页待发附件，进入生成前拒绝斜杠命令。祖先 `99f73dc`、`78fb527` 随历史可达 |
| `9929cfc` | `90f8fc6` | `native/surface.go`、`native/surface_test.go`。祖先 `25bc4c4` 带入 `docs/yyTavern/surface.md` |

三次都先 `git merge-tree --write-tree`，索引干净后再 `git merge --no-ff`。`9929cfc` 相对第一父只增加上述三个文件，没有改 `native/reader.go`。

## 检查

`8d67147` 上执行 `pnpm run check`。环境为 `RUSTUP_TOOLCHAIN=nightly-2026-11-08`、`GOSUMDB=sum.golang.org`、`PLAYWRIGHT_SKIP_BROWSER_GC=1`。退出码 1，停在 `test:contracts`。此前通过：`check:platform`、`check:frontend`、`check:types`、`check:lint`、`check:logging-boundaries`、`check:rust-boundaries`、`check:rust:fmt`、`test:perf`。

`test:contracts` 为 351 项，350 通过，1 失败。失败项是 `tests/tauri-icons-contract.test.mjs:16`：`xcrun` 找不到 `actool`，退出码 72。未改契约，未安装 Xcode。

`pnpm run check` 因此没有跑到后面三项。随后按原脚本补跑，并加上 `CARGO_BUILD_JOBS=4`、`RUST_TEST_THREADS=4`：

| 命令 | 结果 |
| --- | --- |
| `pnpm run test:dom` | `rstest`：87 个文件、392 通过、0 失败。`rstest --browser.name webkit`：87 个文件、392 通过、0 失败 |
| `pnpm run test:rust` | 21 个套件，1341 通过，0 失败，1 忽略 |
| `pnpm run check:rust:clippy` | 结束，无警告输出 |

## 消息行

`9929cfc` 之后，`newMessageSurface` 只存在于 `native/surface.go`。`reader.go`、`navigation.go`、`library.go` 都没有调用它。阅读器仍使用原有消息列表。消息行尚未接线。

`cd native && GOSUMDB=sum.golang.org go vet ./...` 无输出。`go test -count=1 ./...` 结果为 `ok yytavern 1.724s`。`TestSurfaceRows`、`TestSurfaceLongText`、`TestSurfaceTextParts` 随包测试运行。本轮没有改 `reader.go` 或其他源码。

## 应用包

默认 `stable` 的 rustc 1.94.1 不满足 `yy-history` 要求的 rustc 1.95。本次构建在命令里指定已安装的 `RUSTUP_TOOLCHAIN=nightly-2026-11-08`（rustc 1.102.0-nightly），没有改默认工具链。

`make -C native app check` 完成。`history` 使用已有 release 构建。`app` 写入 `native/dist/yyTavern.app`。`codesign --verify --deep --strict` 退出码 0。包标识 `local.yytavern.reader`，`Signature=adhoc`，`TeamIdentifier=not set`。同目录 `yy-history` 也是 ad-hoc。随后 `go vet ./...` 无输出，`go test -count=1 ./...` 为 `ok yytavern 1.427s`。

隔离启动使用空临时目录，命令为 `native/dist/yyTavern.app/Contents/MacOS/yyTavern -data` 该目录。3 秒后进程仍在，stderr 为 0 字节。随后结束该进程。未读取正式用户目录。

## 只读子进程

合并提交 `d81642bf`，合入 `80c396b`。祖先 `d8c17621`、`6c811043` 随历史可达。帧以 `1616618` 的 `docs/yyTavern/protocol.md` 为准。相对第一父只增加 `docs/yyTavern/client.md`、`native/live.go`、`native/live_test.go`、`native/live_ui.go`，并修改 `native/main.go`。没有改 `native/surface.go`。

`native/main.go` 在参数只有 `--tt-stdio` 时进入管道订阅，不解析数据目录，不启动 `yy-history`。普通启动仍调用 `navigate(root, helper)`。TT Rust 宿主没有合入：没有 `yy_native_reader_enabled()`，也没有 `yy_publish_projection`。

`cd native && GOSUMDB=sum.golang.org go vet ./...` 无输出。`go test -count=1 ./...` 为 `ok yytavern 1.342s`。

临时隔离二进制在主目录之外编译：`GOCACHE` 放在 `/tmp`，`GOPROXY=off`，`GOSUMDB=sum.golang.org`，`go build -mod=readonly -trimpath`。产物是 Mach-O 64-bit executable arm64。主树执行 `node tests/yy-native-e2e/run.mjs --bin` 该产物，退出码 0。输出为「样例: 合法 13，拒绝 17」「尾窗: total=52 rows=50 index=2..51」「进程: 握手、52 条尾窗、跨聊天 changed、断开退出、非法帧退出」。随后删除该二进制和 `GOCACHE`。没有推送。

## Rust 父端

合并提交 `48c326b6cb90a17fdedf25aa4188ff5e6f28b2ee`，合入 `893cabd`。父为 `362c013` 与 `893cabd`。祖先 `b70695bc`、`2acd5421`、`0b1b095c`、`831be627`、`b5336f46`、`3983dc0c` 随历史可达。合入前 `git merge-tree --write-tree` 得到 `57862ada`，退出码 0。相对第一父是 `docs/yyTavern/host.md`、`src-tauri/Cargo.lock`、`src-tauri/Cargo.toml`、`tauritavern` 的宿主接线与 `yy_native_reader_commands.rs`，以及新建的 `src-tauri/crates/yy-native-reader`。没有改 `window.rs`。`ISOLATED_WEBVIEW_IDENTIFIER` 仍是 `com.tauritavern.e2e.isolated`，主窗口和弹窗在该标识下仍调用 `incognito(true)`。

`node scripts/check-rust-crate-boundaries.mjs` 退出码 0，输出 clean。`RUSTUP_TOOLCHAIN=nightly-2026-11-08 cargo test --manifest-path src-tauri/Cargo.toml -p yy-native-reader --offline` 为 24 通过、0 失败。`cargo check -p tauritavern --lib` 没有执行：自动审批对 `deveco/DeepSeek-V4.1-Flash-1214` 返回 HTTP 403，同一命令再试一次仍是 403。

同目录验收把主树现编的 `yy-native-reader-accept` 与 `yyTavern` 放到主目录之外的同一临时目录。两者都是 Mach-O arm64。Go 侧使用 `GOCACHE` 在 `/tmp`、`GOPROXY=off`、`GOSUMDB=sum.golang.org`、`go build -mod=readonly -trimpath`。验收程序按 `current_exe` 同目录启动 `yyTavern --tt-stdio`，写入两份合成投影并等待 `ack`。进程退出码 0。临时目录和 `GOCACHE` 已删除。没有启动 `com.tauritavern.client`，没有推送。

## 2027-01-01 非法帧关闭测试

`yy/reader-order` 基于 `0cc29d26`。在完整 Rust 测试中，`illegal_frames_close_the_pipe` 偶尔收到 `Ok(true)`。对端写入完成时，读取线程可能尚未处理非法帧，此时另一个线程仍可发布。两个关闭用例改为先观察真实下行管道的 EOF，再断言发布返回 `ReaderError::Closed`。保留错误码检查，不改变生产调度或帧格式。

- 修复前，90 份有完整结果的并发测试日志中有 2 份在同一断言失败。未完成的批次不计入。
- 修复后，`cargo fmt -p yy-native-reader --check` 和 `cargo test --offline -p yy-native-reader` 通过。对同一测试二进制并行启动 6 个进程，每个进程使用 4 个测试线程，共运行 90 次，每次 24 项通过。
- `node scripts/check-rust-crate-boundaries.mjs` 通过。`pnpm run test:rust` 通过 1365 项，忽略 1 项。
- 主树与工作树运行 `pnpm run check` 均停在 macOS 图标契约。当前开发工具目录为 Command Line Tools。仅使用系统 PATH 的 `xcrun --no-cache --find actool` 找不到工具，默认环境则找到仓库的 `scripts/macos/actool`。该脚本再次执行 `xcrun actool`，最终报 `Argument list too long`。复验前需确认解析到 Xcode 的实际工具。
- 以上为分支自测。合入前待独立审查。

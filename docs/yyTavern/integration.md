# macOS 集成记录

2027-01-02，`yy/macos` 依次合入管道关闭测试 `33d16c41`、页面动作 `22148490`、Rust 宿主 `b378c419` 和 MyGo 控件 `fbfcb03a`。各分支提交与验收缺口见[交接表](handoff.md)。

## 合并检查

- `make -C native check` 通过，覆盖只读助手构建、Go 静态检查和测试。
- 页面及生成相关 Node 测试 48 项通过。`pnpm run test:dom` 在 Chromium 和 WebKit 各通过 393 项。
- 合并前组合验证的 Rust 工作区测试通过 1372 项，忽略 1 项。复用临时工作树的编译目录时，内置技能测试可能引用旧目录。可清理 `tt-adapter-storage-userdata` 的测试构建缓存后重编。
- 完整检查受 macOS 图标工具影响，排查方法见下文。v2 真实宿主端到端验收仍待执行。

## 消息行

阅读器已接入[消息行](surface.md)。滚动定位使用切片下标，楼层查询按消息的 `Index` 匹配。无窗基准见[实测记录](verification.md)。

## 应用包

构建 `yy-history` 需要 Rust 1.95 或更新版本。本机使用 `RUSTUP_TOOLCHAIN=nightly-2026-11-08`。构建命令见[迁移索引](README.md)。

## 只读子进程

同目录验收程序 `yy-native-reader-accept` 启动 `yyTavern --tt-stdio`，两份合成投影均收到回执，退出码 0。宿主隔离验收见[实测步骤](e2e.md)。

## Rust 父端

[只读宿主](host.md)与[动作宿主](control-host.md)分别记录进程管理和页面绑定。两版均使用继承管道。

## 2027-01-01 非法帧关闭测试

`yy/reader-order` 基于 `0cc29d26`。在完整 Rust 测试中，`illegal_frames_close_the_pipe` 偶尔收到 `Ok(true)`。对端写入完成时，读取线程可能尚未处理非法帧，此时另一个线程仍可发布。两个关闭用例改为先观察真实下行管道的 EOF，再断言发布返回 `ReaderError::Closed`。保留错误码检查，不改变生产调度或帧格式。

- 修复前，90 份有完整结果的并发测试日志中有 2 份在同一断言失败。未完成的批次不计入。
- 修复后，`cargo fmt -p yy-native-reader --check` 和 `cargo test --offline -p yy-native-reader` 通过。对同一测试二进制并行启动 6 个进程，每个进程使用 4 个测试线程，共运行 90 次，每次 24 项通过。
- `node scripts/check-rust-crate-boundaries.mjs` 通过。`pnpm run test:rust` 通过 1365 项，忽略 1 项。
- 主树与工作树运行 `pnpm run check` 均停在 macOS 图标契约。当前开发工具目录为 Command Line Tools。仅使用系统 PATH 的 `xcrun --no-cache --find actool` 找不到工具，默认环境则找到仓库的 `scripts/macos/actool`。该脚本再次执行 `xcrun actool`，最终报 `Argument list too long`。复验前需确认解析到 Xcode 的实际工具。

## P2.1 分支检查

`yy/p21-isolated` 从 `a342797c` 开始，`77974a34` 修复聊天页扩展抽屉。实机过程见[隔离实测](e2e.md#p21-隔离实测)。

- `cargo test --offline --manifest-path src-tauri/Cargo.toml -p yy-native-reader` 通过 31 项。`node scripts/check-rust-crate-boundaries.mjs` 通过。
- 首次 Go 测试缺少 yy-history。`make -C native check` 构建助手、静态检查与测试通过，在 native 目录重跑 `GOSUMDB=sum.golang.org go test -count=1 ./...` 通过。
- 修复后 `node --test tests/yy-*.test.mjs tests/normal-send-input.test.mjs tests/generation-single-flight.test.mjs tests/generation-lifecycle-contract.test.mjs` 通过 53 项。`pnpm run test:dom` 在 Chromium、WebKit 各通过 393 项。
- 修复前后 `pnpm run check` 均退出 1，契约 392 项中通过 391 项。`tests/tauri-icons-contract.test.mjs:36` 需要 actool，系统 PATH 下 `xcrun --no-cache --find actool` 退出 72。完整检查未执行后续 Rust 工作区测试和 Clippy。

### P2.1 完整检查复测

2027-01-02，`yy/p21-isolated`，基线 `a342797c`，代码目标 `6eae0643`。本次复测解除上节的工具链阻塞。真实窗口操作仍对应[隔离实测](e2e.md#p21-隔离实测)中的版本。

- `b9fa108d` 修复包装脚本递归。Tauri 将 scripts/macos 放在 PATH 首位，缺少 Xcode 时 xcrun 会找到同名脚本。包装脚本为 xcrun 限定系统 PATH 并禁用查找缓存，保留 DEVELOPER_DIR 与空 stdin。契约测试复现 Tauri 的 PATH。缺少工具时直接报错，安装后编译真实 Assets.car 并检查浅色、深色和着色外观。
- 本机安装 Xcode 27.3（27C47）。`xcodebuild -checkFirstLaunchStatus` 返回 0，`xcrun --no-cache -f actool` 指向 Xcode.app 内的 Developer/usr/bin/actool。`node --test tests/tauri-icons-contract.test.mjs` 通过 3 项。
- 单独运行 `pnpm run check:rust:clippy` 发现 yy-native-reader 的发送预检有重复分支。`6eae0643` 合并群聊和已有在途发送两个 unavailable 条件，保留身份、空文本、命令检查顺序。复跑 yy-native-reader 31 项、crate 边界、格式和 Clippy 均通过。
- 在仓库根目录执行 `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer RUSTUP_TOOLCHAIN=nightly-2026-11-08 CARGO_PROFILE_DEV_DEBUG=0 pnpm run check`，退出 0。契约 392 项通过，Chromium、WebKit 各 393 项通过，Rust 工作区 1372 项通过、忽略 1 项，Clippy 通过。独立审查见[复审记录](review.md#2027-01-02-p21-独立复审)。

### P2.1 主树检查

2027-01-02，`yy/macos` 从 `a342797c` 快进至 `8ea7a8b1`。沿用上节 Rust 工具链和开发配置。主树执行 `node scripts/check-rust-crate-boundaries.mjs` 和 `cargo test --manifest-path src-tauri/Cargo.toml --offline -p yy-native-reader` 通过，协议测试 31 项。`make -C native check app APP="$d/yyTavern.app"` 在临时目录打包，Go 静态检查、测试和严格签名校验通过。`pnpm run check` 退出 0，契约 392 项、Chromium 与 WebKit 各 393 项、Rust 1372 项通过，Rust 忽略 1 项，Clippy 通过。窗口交互证据沿用分支隔离实测。

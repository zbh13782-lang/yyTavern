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

## 完整 TT 隔离启动条件

独立 bundle 标识、临时 portable 数据根、独立 WebView 存储、隔离浏览器缓存这四项仍没有在一次启动里同时证实。WebView 接线已经写进 `create_main_window`。本节不编译 TT，不启动 `com.tauritavern.client`，也不启动覆盖标识后的包。

### 编译期覆盖

仓库已有的覆盖方法是 Tauri CLI 的 `--config`。本机 `@tauri-apps/cli` 为 2.12.2。该版本在加载配置时把 `--config` 的 JSON 写入环境变量 `TAURI_CONFIG`（tauri-cli 2.12.2 `crates/tauri-cli/src/helpers/config.rs` 的 `load_config`）。`tauri-build` 2.7.2 与 `tauri-codegen` 2.7.2 用 `json_patch::merge` 把这个 JSON 合并进 `tauri.conf.json` 的解析结果。合并只存在于这次编译，不写回已跟踪文件。

`src-tauri/crates/tauritavern/Info.macos.plist` 没有 `CFBundleIdentifier`。打包时 `BundleSettings.identifier` 取合并后的 `identifier`（同一 CLI 版本 `crates/tauri-cli/src/interface/rust.rs`）。因此只覆盖 `identifier` 就会改 macOS 包标识和编译进程序的配置标识。

覆盖文件是 `tests/yy-native-e2e/tauri.isolated.conf.json`，内容只有 `"identifier": "com.tauritavern.e2e.isolated"`。已跟踪的 `tauri.conf.json` 保持 `com.tauritavern.client`。预检 `tests/yy-native-e2e/precheck.mjs` 只读这两份 JSON，按同一合并规则检查结果。它不读用户目录，不启动子进程。直接执行且没有 `NODE_TEST_CONTEXT` 时才进入 `main`。

换标识不需要在宿主组合层增加测试入口。

最小编译命令如下。本线程没有执行。`TAURITAVERN_SKIP_WEB_BUILD=1` 让 `scripts/tauri-before-build.mjs` 跳过前端构建。命令本身仍会编译 Rust。`--bundles app` 才会写出带新标识的 `.app`。`scripts/build-portable.mjs` 使用 `--no-bundle --features portable`，不改 `identifier`，产物没有独立 Bundle Identifier。

```sh
TAURITAVERN_SKIP_WEB_BUILD=1 node scripts/tauri-app.mjs build --bundles app --config tests/yy-native-e2e/tauri.isolated.conf.json
```

工作目录是仓库根。产物若出现在 `src-tauri/target`，该目录位于用户主目录内。将来运行前要把整个 `.app` 复制到主目录之外的临时目录。本线程没有产物。

### portable 数据根

`--config` 的合并结果里没有 portable 数据根。数据根由运行时决定。`TAURITAVERN_RUNTIME_MODE=portable` 时，`resolve_portable_runtime_paths` 把 `app_root` 设为 `current_exe()` 的父目录，`RuntimePaths::new` 把 `data_root` 设为 `app_root/data`（`src-tauri/crates/tauritavern/src/infrastructure/paths.rs`）。同一目录的 `tauritavern-runtime.json` 会把 `data_root` 换成文件里的路径。`ensure_startup_paths` 会创建 data 与 logs。

将来只有在临时目录里的 `.app` 存在、且 `Contents/MacOS` 下没有 `tauritavern-runtime.json` 时，才能对包内可执行文件设置 `TAURITAVERN_RUNTIME_MODE=portable`。数据目录会建在包内可执行文件旁边。本线程没有执行。

`app.appDirectoriesOverride` 只改变标准模式的 `app_data_dir()`。portable 分支不读它。macOS 上 WKWebView 的数据也不走这个目录。隔离步骤不使用该字段。

### WebView 存储与浏览器缓存

本地依赖支持 macOS 非持久库。`tauri` 2.12.3 `WebviewWindowBuilder::incognito` 的说明写明 macOS / iOS 使用 nonPersistent DataStore。`tauri-runtime-wry` 2.12.1 把 `webview_attributes.incognito` 传给 `WebViewBuilder::with_incognito`。wry 0.57.0 `src/wkwebview/mod.rs` 的匹配顺序是：`incognito == true` 时调用 `WKWebsiteDataStore::nonPersistentDataStore`，不看系统版本；仅在 `incognito == false` 且 macOS 14 及以上并给出 `data_store_identifier` 时才用 `dataStoreForIdentifier`；其余走 `defaultDataStore`。已有 `WKWebViewConfiguration` 时 wry 沿用该配置里的 data store，本仓库的建窗路径没有传入这种配置。

`WindowConfig.incognito` 会被 `From<&WindowConfig> for WebviewAttributes` 读入，默认 `false`。`--config` 对 `app.windows` 的数组合并是整表替换，不能只给主窗口补一个字段。popup 使用 `WebviewWindowBuilder::new`，不经过 `from_config`。因此不把 `incognito` 写进覆盖 JSON。

`data_store_identifier` 不采用。`tauri-runtime` 2.12.1 的 `From<&WindowConfig>` 不读取该字段，也不读取 `data_directory`。即便改 builder 传入 16 字节 UUID，库也落在应用容器里，调用方不能把缓存指到临时目录。容器仍在用户主目录下。

接线在 `src-tauri/crates/tauritavern/src/app/host/window.rs` 的 `create_main_window`。`use_non_persistent_webview` 只在编译进包的 `identifier` 等于 `com.tauritavern.e2e.isolated` 时为真。主窗口 builder 和 popup builder 在 `build()` 之前调用 `incognito(true)`。正式标识 `com.tauritavern.client` 不调用。没有另做测试专用二进制。

这项接线还没有跑起来。非持久库不写磁盘；只换标识时默认库会改到 `com.tauritavern.e2e.isolated` 的容器，该容器仍在用户目录。所以仍然不启动任何 TT 包。

### 启动预检

用上面的最小编译命令和 `tests/yy-native-e2e/tauri.isolated.conf.json` 打出 `.app`，再把整个包复制到用户主目录之外的临时目录。`Contents/MacOS` 下不得有 `tauritavern-runtime.json`。对包内可执行文件设置 `TAURITAVERN_RUNTIME_MODE=portable`。不要就地运行 `src-tauri/target` 里的产物，不要使用 `com.tauritavern.client`，不要读或清理用户目录。

启动后的核对：

1. 临时包 `Info.plist` 的 `CFBundleIdentifier` 为 `com.tauritavern.e2e.isolated`。读的是这个包，不是用户目录里的配置。
2. 进程参数不含用户主目录，也不含 `com.tauritavern.client`。
3. `lsof -nP -Fn -p <pid>` 的打开路径不得位于用户主目录之下。正式容器和隔离标识自己的容器都算失败。`lsof` 只看见当时仍打开的 fd。
4. 进程退出后删除临时包。不要清理 `~/Library`。

`precheck.mjs` 只合并 JSON，看不见 WKWebView。不另写启动脚本，避免在未证实隔离时把启动做成可执行入口。非持久库是否生效，要等这次进程预检：打开路径落在用户目录时，隔离不成立。

## 2027-01-01 独立标识下的 v1 窗口实测

固定测试标识已有实例占用，首次启动的记录见[主树隔离宿主实测](#2027-01-01-主树隔离宿主实测)。第二次从 `20e81f71` 导出临时副本，为隔离标识增加一次性后缀。构建时同步替换隔离配置和非持久 WebView 的精确匹配值，保留原有判断。复用此方法时必须确认三处替换之外的源文件不变，包标识、编译配置和窗口判断相符，新套接字路径未占用。变更 `TMPDIR` 无法改变单实例插件在 macOS 上使用的固定路径。

宿主日志记录了 portable 模式，数据根位于临时包的 `Contents/MacOS/data`。临时沙箱配置禁止网络、用户主目录和原隔离套接字的读写。宿主启动期间尝试检查上游版本，日志记录了 DNS 失败。

| 操作 | 从本次临时目录复核的结果 |
| --- | --- |
| 打开合成会话 | MyGo 显示 3 条消息，楼层依次为 0、1、2。交互内容显示“交互留在 TT” |
| 切换至测试副本自带角色 | 标题与角色一同变更，窗口仅显示新会话的 1 条消息 |
| 关闭当前聊天 | 列表清空，提示“等待当前会话”，取消按钮不可用 |
| 核对合成文件 | 在临时目录执行 `shasum -a 256 -c chat.sha256` 返回 `OK`，核验范围为该合成会话的 JSONL |
| 检查退出后的状态 | 复核时已无该临时包的宿主和阅读器进程，专用套接字不存在。未测退出耗时 |

以上窗口结果来自隔离应用的截图。未保留完整握手、逐帧回执、运行时文件描述符和 WebView 存储检查记录。完整隔离验收仍需补齐这些证据。未测生成、插件实际执行和设置写回。

## 2027-01-01 主树隔离宿主实测

本次在 `yy/macos` 的 `39816548` 构建。与指定基线 `20e81f71` 相比仅两份 README 有变化。`git merge-base --is-ancestor` 对 `893cabd`、`80c396b`、`c96e937` 均返回 0。

### 构建与打包

`node tests/yy-native-e2e/precheck.mjs` 返回 0，合并后的标识为 `com.tauritavern.e2e.isolated`。`node tests/yy-native-e2e/run.mjs` 输出合法 13、拒绝 17，尾窗为 52 条中的索引 2 至 51。该命令未传入子程序。

以下命令在仓库根目录执行，`d` 为本次在 `/private/tmp` 下创建的临时目录，已创建包目录和缓存目录。

```sh
TAURI_CONFIG="$(cat tests/yy-native-e2e/tauri.isolated.conf.json)" \
RUSTUP_TOOLCHAIN=nightly-2026-11-08 CARGO_BUILD_JOBS=4 \
cargo build --manifest-path src-tauri/Cargo.toml -p tauritavern --bin tauritavern --release --offline
(cd native && GOCACHE="$d/cache" GOPROXY=off GOSUMDB=sum.golang.org \
  go build -mod=readonly -trimpath -o "$d/TTIsolated.app/Contents/MacOS/yyTavern" .)
```

两次构建均返回 0，Rust release 构建用时 8 分 18 秒。Cargo 指纹记录了隔离配置和 `default`、`custom-protocol` 特性。`frontendDist` 指向仓库的 `src`，`tauritavern_lib.d` 包含 `index.html`、`src/dist` 的 core、editor、optional 三个生产包和 `yy-live/native-reader.js`。

`PATH=/usr/bin:/bin xcrun --no-cache -f actool` 找不到工具。手工组装临时包，沿用 `Info.macos.plist`，设置隔离标识和 `CFBundleExecutable=tauritavern`，按配置复制 `default`、`frontend-templates` 和图标。两个 arm64 可执行文件同在 `Contents/MacOS`，目录中无其他文件。先对子程序再对包执行 `codesign --force --sign -`，`codesign --verify --deep --strict --verbose=2` 返回 0。签名、Info.plist 和编译配置的标识一致。宿主二进制含隔离标识和 `nonPersistentDataStore`。已核对主窗口与弹窗按该标识启用 `incognito(true)`。

### 单实例冲突

从临时目录直接执行包内 `tauritavern --yy-native-reader`，仅为该次运行设置 `TAURITAVERN_RUNTIME_MODE=portable`，将 HOME、CFFIXED_USER_HOME 和 TMPDIR 指向临时目录，并通过 `sandbox-exec` 禁止访问 `/Users` 和远端 IP。未预置数据。约 1.6 秒后进程返回 0，标准输出与标准错误均为空，未生成 `data` 和 `logs`。

启动后用 `stat` 和 `lsof -nP -Fpc /tmp/com_tauritavern_e2e_isolated_si.sock` 核对，套接字修改时间为当日 10:59:58，早于本次启动，已有一个 `tauritavern` 持有。macOS 的 `tauri-plugin-single-instance` 2.5.3 按编译标识生成固定套接字路径，成功通知已有实例后直接退出。临时包目录与 portable 数据根不会改变该路径。

本轮仅验证构建和签名。未观察到本次宿主建窗、WebView 存储与缓存、portable 数据落点、MyGo 握手、页面投影、会话切换或正常退出回收。未读取已有实例的窗口或数据，未停止该实例或删除套接字。本次临时目录已移至废纸篓。

请 Codex 决策。建议由原启动方退出已有隔离实例。复验前先检查上述套接字，若仍有持有者或归属不明，停止启动，避免通知其他实例。确认无冲突后再按四项隔离条件复验。

## P2.1 隔离实测

2027-01-02，macOS 27.2.1，分支 `yy/p21-isolated`，基线 `a342797c`，修复 `77974a34`。下表记录分支实测，主树状态见[交接表](handoff.md)。

### 环境和操作

1. 运行 `node tests/yy-native-e2e/precheck.mjs`、`pnpm run web:build`。在临时源码副本中使用上节的 `TAURI_CONFIG` 和 nightly 工具链，设置 `CARGO_PROFILE_DEV_DEBUG=0`，执行 `cargo build --manifest-path src-tauri/Cargo.toml -p tauritavern --bin tauritavern --offline`。在副本的 native 目录执行 `GOPROXY=off GOSUMDB=sum.golang.org go build -mod=readonly -trimpath -o "$macos/yyTavern" .`。两个程序置于临时包的 Contents/MacOS。按上节复制资源、签名，`codesign --verify --deep --strict` 通过。
2. 每次确认单实例套接字空闲、无运行时覆盖文件，包标识为 `com.tauritavern.e2e.isolated`。用临时 HOME、CFFIXED_USER_HOME 和 TMPDIR，portable 模式，sandbox-exec 禁读写 /Users、禁本地和远端 IP 网络。宿主日志的数据根为包内 Contents/MacOS/data。直接读取主 WKWebView 的 websiteDataStore.isPersistent 得到 false。父子进程 lsof 采样未见 /Users 路径或 TCP 监听。版本检查被沙箱拒绝。
3. 临时 default-user 使用仓库默认设置，关闭首次引导。给内置样例角色准备 A、B 两份 JSONL，A 只有元数据，B 另含一条合成消息。通过 TT 的 selectCharacterById 切换。临时探针在 MyGo UI 线程更新草稿并投递控件使用的 intent，在原管道重送同一帧。页面记录动作身份比较、事件和抽屉状态。未操作物理鼠标或键盘。
4. 临时页面设置本地连接状态，普通发送进入 Generate。sendMessageAsUserAtProviderBarrier 返回后等待本代 AbortSignal，取消后抛出 AbortError 进入生成清理。模型请求为 0。另两处暂停点位于页面收到动作后、调用执行器前，用于切换会话或暂存待回执的 actionId。探针仅在临时副本中使用，未增加产品命令、参数或写入器。

### 结果

| 操作 | 观察结果 |
| --- | --- |
| 启动 | 宿主仅带 `--yy-native-reader-v2`，MyGo 仅带 `--tt-stdio-v2`。hello → ready（openExtensions、send、stop）→ subscribe，绑定返回 true。A 的 h-1、epoch 1、revision 1、seq 1、total 0，收到对应 ack |
| 呈现 | 基线在聊天页返回 unavailable，抽屉保持 closedDrawer。原快捷按钮仅出现在欢迎模板。改用顶栏开关后，两次 present 均为 true，点击 1 次，均观察到 openDrawer 和 accepted。期间 CHAT_CHANGED、CHAT_LOADED 各 0 次 |
| 发送和重复 | 页面核对角色文件名及会话均相符。req-1 连写两次，非 dry run 的 Generate、MESSAGE_SENT、USER_MESSAGE_RENDERED 各 1 次。revision 和 seq 均到 2，total 1。快照应用时原稿仍在，收到 generation 1 的 accepted 后清空。核销后重送只重放一次成功，A 恰有一条匹配的用户消息，B 的 SHA-256 不变 |
| 并发和停止 | 生成中 req-2 被拒为 unavailable，保留 10 字节草稿。对 generation 1 连写两次 stop，页面调用 stopGeneration 1 次，signal.aborted 为 true，GENERATION_STOPPED 和 GENERATION_ENDED 各 1 次。首次结果 accepted，之后重送只重放一次 accepted。A 未追加助手消息 |
| 切换 | A → B → A 的句柄依次 h-1、h-2、h-3，epoch 为 1、2、1。旧订阅以 changed 结束，新订阅从 seq 1 确认。含首次打开，CHAT_CHANGED 和 CHAT_LOADED 各 3 次。B 草稿为空，返回 A 恢复 10 字节 |
| 重载 | 暂存 h-3 上 req-3 的 a-6，执行 location.reload()。收到 changed、重新订阅，7 字节原稿匹配。新文档用旧 actionId 调用 yy_v2_result 返回 false，管道无该结果。未观察到第二次 APP_READY 绑定，恢复动作仍需重启宿主 |
| 写入前切换 | 独立启动，在 A 的发送抵达页面后先切到 B，再执行原动作。页面拒绝为 identity，旧句柄已结束，管道无旧结果。非 dry run 的 Generate 为 0 次，返回 A 原稿逐字匹配，两个文件的 SHA-256 均不变 |
| 断管 | 新请求抵达页面、尚无回执时关闭 MyGo 的 stdout。关闭前后内存原稿均匹配，宿主记录 eof，子进程消失，父进程仍在。草稿只保存在进程内 |
| 正常退出 | 另一次启动打开 A 并成功呈现抽屉。对本次隔离包 PID 调用 NSRunningApplication.terminate()，宿主退出码 0，父子 PID 与单实例套接字均消失 |

相关检查见[集成记录](integration.md)。未覆盖真实模型、工具递归、流式渲染或用户插件执行。

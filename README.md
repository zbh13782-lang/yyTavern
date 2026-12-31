# yyTavern

yyTavern 在 [TauriTavern](https://github.com/Darkatse/TauriTavern) 2.5.0 源码上为 macOS 增加 [MyGo](https://github.com/egoist/mygo) 原生界面。下文把 TauriTavern 2.5.0 称为 TT。当前工作分支是 `yy/macos`。许可为 [AGPL-3.0](LICENSE)。

本文件是仓库入口。迁移决策见 [docs/yyTavern/README.md](docs/yyTavern/README.md)。阶段验收见 [docs/yyTavern/roadmap.md](docs/yyTavern/roadmap.md)。组件哈希与缺口见 [docs/yyTavern/handoff.md](docs/yyTavern/handoff.md)。行为目标见 [docs/yyTavern/parity.md](docs/yyTavern/parity.md)。

状态只用三个词，定义在路线图中：

- **已提交**：提交在某条分支上，尚未进入 `yy/macos`。
- **已集成**：提交已进入 `yy/macos`，尚无对应验收证据。
- **已验证**：在集成后的主树上执行了验收命令或实机检查，并记录了命令、环境与结果。

路线图写明：只写“已提交”的项目不得表述为已完成；阶段在验收条件全部有证据且达到“已验证”后才算完成。当前交接表里的组件均未标为已验证。目标包含扩展与脚本的全部行为条目；当前交付停在只读。

`README.en.md`、`README.ja.md`、`README.ru.md`、`README.pt-BR.md` 保留上游 TauriTavern 宣传稿。其中的下载、徽章、包管理器安装和 Canary 说明不描述本仓库。

## 已集成、未验证

下列能力已在主树，阶段验收尚未记录。

- **会话阅读。** `native/` 扫描数据目录中的 `chats/` 与 `group chats/`，用同目录的 `yy-history` 读取选中的 JSONL。消息列表按需挂载，支持筛选、`#楼层` 跳转、正文搜索、回到底部和单条复制。草稿按会话路径留在内存中，关闭窗口后释放。颜色跟随系统明暗。窗口默认 `1160×820`，最小 `860×560`。
- **资源库。** 只读浏览世界书、OpenAI 预设和角色卡。见 [docs/yyTavern/resources.md](docs/yyTavern/resources.md)。
- **插件清单。** 只扫描已安装扩展的清单、`disabledExtensions` 和酒馆助手脚本的分层开关。见 [docs/yyTavern/plugins.md](docs/yyTavern/plugins.md)。
- **页面投影与扩展抽屉。** 页面侧按只读协议准备静态文本，并有按当前会话点击已有扩展抽屉开关的接线。见 [docs/yyTavern/live.md](docs/yyTavern/live.md)。与 TT 的联调未验证。
- **普通输入。** TT 页面内已捕获的普通发送跳过网页待发附件，进入生成前拒绝斜杠命令。见 [docs/yyTavern/generation.md](docs/yyTavern/generation.md)。该路径未接入 `native/`，写回未验证。
- **隔离 WebView 记录。** 隔离标识下主窗口与弹窗使用非持久 WebView 的改动已进入主树，待复核。见 [docs/yyTavern/e2e.md](docs/yyTavern/e2e.md)。该记录不代替插件执行、写回或与 TT 的联调。
- **macOS 应用包。** `make -C native app` 组装 `native/dist/yyTavern.app` 并做 ad-hoc 签名校验。重新打包尚未写入阶段 1 验收记录。
- **既有测量。** [docs/yyTavern/verification.md](docs/yyTavern/verification.md) 记录过一次 3 秒启动和 1245 条合成会话的无窗基准。该次打包应用的 stderr 含修复前的 Effect 写入。修复后的实机 stderr 尚未复测。实际 Metal 帧率尚未测量。无窗耗时与实际 Metal 帧率分开记录。

## 尚未打通

- 主树原生界面不发送、编辑、删除、重生成或切换 Swipe，也不写回 JSONL。
- `yy-history` 一次读取整份 JSONL，尚未使用存储层的倒序分页接口。
- Rust 父进程与 `yyTavern --tt-stdio` 子进程尚未一起进入主树。主树上的页面投影尚未与 TT 联调。
- 模型请求、世界书、宏、正则、斜杠命令和第三方扩展仍由 TT 的 JavaScript 内核执行。原生界面尚未把这些结果接成可发送的会话。
- 真实执行插件未验证。清单识别和手动打开已安装的 TauriTavern 都不算兼容通过。档案见 [docs/yyTavern/compatibility.md](docs/yyTavern/compatibility.md)。扩展继续在 TT 主 WebView 中执行的决定见 [docs/yyTavern/extension-runtime.md](docs/yyTavern/extension-runtime.md)。

## 只读与插件

原生三页的顶栏是会话、资源、插件。

插件页读取清单白名单字段和设置里的禁用项，不读取脚本正文，不执行脚本，不改写清单或设置。每一行的已验证计数保持为 0。脚本区固定显示未执行。

按钮「打开原版扩展环境」只在当前数据目录就是本机标准默认目录、该目录存在，且没有便携标记或数据根改写时，执行 `/usr/bin/open -b com.tauritavern.client`。启动的是已经安装的 TauriTavern，它使用自己的数据目录，不加载 yyTavern 当前会话里的扩展。路径不符时只显示原因，不调用 `open`。

生成、世界书、宏、模板、扩展事件和聊天写入的权威仍是 TT。原生侧不另建一套可写聊天状态。

## 数据目录

`native/main.go` 的 `-data` 默认指向：

`$HOME/Library/Application Support/com.tauritavern.client/data/default-user`

这是已安装 TT 的用户目录，里面有聊天、预设、角色卡、扩展和设置。不带 `-data` 启动会读取该目录。验证、演示和代理操作使用临时目录，或调用方明确给出的隔离目录，并且不把真实聊天、密钥或脚本正文写入日志、文档和提交。

隔离目录沿用 TT 的用户数据布局，例如 `chats/`、`group chats/`、`worlds/`、`OpenAI Settings/`、`characters/`、`extensions/` 和 `settings.json`。空目录可以启动，列表为空。

## 构建与验证

原生界面在 `native/`。Go 模块声明为 `go 1.27.3`。直接执行 Go 命令时设置 `GOSUMDB=sum.golang.org`；`native/Makefile` 已导出该默认值。

```bash
cd native && GOSUMDB=sum.golang.org go test -count=1 ./...
make -C native check
make -C native app
```

`check` 会先以 `--locked --release` 编译 `yy-history`，再执行 `go vet ./...` 与 `go test -count=1 ./...`。`app` 把助手和 `yyTavern` 放进 `native/dist/yyTavern.app/Contents/MacOS/`，并用 `codesign --sign -` 做 ad-hoc 签名和 `--verify --deep --strict`。单独 `go build` 出的二进制若旁边没有 `yy-history`，打开会话时会失败。

workspace 的 `rust-version` 为 1.95，`yy-history` 使用 edition 2024。迁移记录中，默认工具链无法编译时使用 `RUSTUP_TOOLCHAIN=nightly-2026-11-08`。

用隔离目录启动已打包的二进制：

```bash
native/dist/yyTavern.app/Contents/MacOS/yyTavern -data "$TMPDIR/yytavern-demo"
```

TT 宿主仍用本仓库的前端与 Rust workspace 构建。Node.js 要求 `>=22.13.0`，包管理器为 `pnpm@11.22.0`。下面的命令构建 TT 的 WebView 宿主。MyGo 应用使用上一节的 `make -C native app`。

```bash
pnpm install
pnpm run check
pnpm run tauri:dev
pnpm run tauri:build
```

上游构建说明仍有效，适用范围是 TT 宿主：

- [docs/TechStack.md](docs/TechStack.md)
- [docs/BackendStructure.md](docs/BackendStructure.md)
- [docs/FrontendGuide.md](docs/FrontendGuide.md)
- [docs/FrontendHostContract.md](docs/FrontendHostContract.md)
- [docs/AndroidDevelopment.md](docs/AndroidDevelopment.md)
- [docs/iOSDevelopment.md](docs/iOSDevelopment.md)
- [docs/OpenHarmonyDevelopment.md](docs/OpenHarmonyDevelopment.md)

文档索引见 [docs/README.md](docs/README.md)。

## 进程协议

已决定的通信方式：TT 的 Rust 进程在启动参数带有 `--yy-native-reader` 时，创建同目录子进程 `yyTavern --tt-stdio`。帧走子进程继承的 stdin/stdout，编码为 UTF-8 NDJSON。不监听端口。协议不进入 `window.__TAURITAVERN__.api`。

v1 是当前唯一约定，见 [docs/yyTavern/protocol.md](docs/yyTavern/protocol.md)。传输取舍见 [docs/yyTavern/transport.md](docs/yyTavern/transport.md)。[docs/yyTavern/protocol-v2.md](docs/yyTavern/protocol-v2.md) 是评审稿，未改代码。静态 JSONL 解析仍由每次启动的 `yy-history` 完成，不把该助手扩展成通用命令通道。

## 来源与许可

本仓库的 TT 代码来自 [TauriTavern v2.5.0](https://github.com/Darkatse/TauriTavern/releases/tag/v2.5.0)。前端体验来自 [SillyTavern](https://github.com/SillyTavern/SillyTavern)。两者与本仓库的适用文本均为 [AGPL-3.0](LICENSE)。

贡献约定里的项目哲学和测试准入见 [CONTRIBUTING.md](CONTRIBUTING.md#项目哲学)。其中的目标分支 `dev` 属于上游 TauriTavern 的流程。本仓库当前的主树是 `yy/macos`，没有面向本入口的安装包发布通道。

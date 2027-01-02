# yyTavern

yyTavern 在 [TauriTavern](https://github.com/Darkatse/TauriTavern) 2.5.0 源码上为 macOS 增加 [MyGo](https://github.com/egoist/mygo) 原生界面。下文把 TauriTavern 2.5.0 称为 TT。当前工作分支是 `yy/macos`。许可为 [AGPL-3.0](LICENSE)。

本文件是仓库入口。迁移决策见 [docs/yyTavern/README.md](docs/yyTavern/README.md)。阶段验收见 [docs/yyTavern/roadmap.md](docs/yyTavern/roadmap.md)。组件哈希与缺口见 [docs/yyTavern/handoff.md](docs/yyTavern/handoff.md)。行为目标见 [docs/yyTavern/parity.md](docs/yyTavern/parity.md)。

## 使用方式

- 单独运行 yyTavern 可浏览会话、资源和插件，搜索消息，复制正文，并在内存里保留草稿。打开长会话时仍需读完整份 JSONL。
- 在 TT 宿主中启用只读窗口，可以查看当前聊天，切换聊天后窗口随之更新。参见[隔离实测](docs/yyTavern/e2e.md)。
- 发送、停止和扩展面板的实现范围见[交接表](docs/yyTavern/handoff.md)。扩展和脚本的实际兼容情况见[兼容档案](docs/yyTavern/compatibility.md)。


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

macOS 下，TT 宿主使用 `--yy-native-reader` 启动同目录的只读窗口 `yyTavern --tt-stdio`，使用 `--yy-native-reader-v2` 启动带动作控件的窗口 `yyTavern --tt-stdio-v2`。两项互斥。通信通过继承的标准输入输出传输 UTF-8 NDJSON 帧。

[只读协议 v1](docs/yyTavern/protocol.md)和[动作协议 v2](docs/yyTavern/protocol-v2.md)分别规定两种启动方式。默认不启动子进程。架构取舍见[传输方案](docs/yyTavern/transport.md)。静态存档始终由只读助手 `yy-history` 解析。

## 来源与许可

本仓库的 TT 代码来自 [TauriTavern v2.5.0](https://github.com/Darkatse/TauriTavern/releases/tag/v2.5.0)。前端体验来自 [SillyTavern](https://github.com/SillyTavern/SillyTavern)。两者与本仓库的适用文本均为 [AGPL-3.0](LICENSE)。

贡献约定里的项目哲学和测试准入见 [CONTRIBUTING.md](CONTRIBUTING.md#项目哲学)。其中的目标分支 `dev` 属于上游 TauriTavern 的流程。本仓库当前的主树是 `yy/macos`，没有面向本入口的安装包发布通道。

# yyTavern 迁移决策、架构边界与踩坑记录

[返回全仓文档](../README.md) · [仓库首页](../../README.md) · [本页架构设计](#2-核心模块与架构设计) · [构建与验证命令](#42-构建与验证命令)

TT 指 Darkatse/TauriTavern 2.5.0，MyGo 指 egoist/mygo 的 Go 原生界面。MyGo 展示消息并保留内存草稿，`yy-history` 只读解析存档。生成和扩展由 TT 主 WebView 执行，写回由 TT 服务负责。

## 入门和任务

首次阅读建议按以下顺序。接手已有改动可直接查交接表。

1. 读[背景与迁移决策](#1-背景与迁移决策)，了解为什么迁移界面并保留 TT 内核。
2. 查[行为与验收矩阵](parity.md)，确定目标操作和需要观察的结果。
3. 查[路线图](roadmap.md)，确认阶段依赖及“已提交”“已集成”“已验证”的判定条件。
4. 查[交接表](handoff.md)，核对组件状态、提交哈希、接口归属与缺口。当前状态以该表为准。

## 原生界面与性能

- [消息行](surface.md)说明 TT 消息如何分片、渲染并进入 MyGo 阅读器。[资源库](resources.md)说明世界书、预设和角色卡的只读范围及读取预算。
- [性能分析](performance.md)定位长会话的读取、布局和首屏开销。[启动与长会话验收](verification.md)记录如何复测，并区分无窗耗时与实际 Metal 帧率。

## 进程通信

- [传输方案](transport.md)解释为何选用父子进程标准流。[只读协议 v1](protocol.md)是当前约定，规定订阅、快照、确认与结束条件。
- 沿数据流排查时，先看[页面投影](live.md)如何选取可展示文本，再查 [Rust 宿主](host.md)如何管理子进程与帧，最后看[原生订阅端](client.md)如何展示和取消订阅。
- [控制协议 v2](protocol-v2.md)规定显式启用的发送、停止、打开扩展抽屉与最终回执。v1 的只读订阅不授予这些操作权限。
- 排查 v2 动作时，沿[原生控件](controls.md)、[宿主校验](control-host.md)、[页面执行](actions.md)追踪同一笔请求。


## 生成与插件

- [普通发送](generation.md)说明如何绑定输入与会话，以及何时拒绝斜杠命令。
- [插件清单](plugins.md)说明只读扫描能识别哪些扩展与开关。扫描不加载脚本。
- [扩展运行时](extension-runtime.md)说明为何在 TT 主 WebView 打开扩展面板。[兼容档案](compatibility.md)列出各项功能需要验证的实际行为。清单可见或面板打开都不能替代执行验收。

## 集成验收

- [集成记录](integration.md)列出导航接入顺序、接口测试和宿主验证结果。
- [独立进程验收](e2e.md)说明如何隔离数据目录与 WebView，区分进程测试和完整 TT 联调。

## 过程记录

- [本地审查](review.md)记录审查流程和仍需复核的事项。

## 1. 背景与迁移决策

在千条级长会话与高频流式渲染场景下，TT 现有 WebView 界面存在全量 JSONL 驻留内存、首屏串行准备末尾 33 条消息及双次几何提交等开销。`yyTavern` 采用渐进式原生化路线，核心决策如下：

1. **交互界面迁移至 MyGo 原生 UI（Metal）**：用 `native/` 下的 Go 程序承接会话列表、消息虚拟列表、楼层/正文搜索与输入草稿区，利用 `ui.List` 的按需测量与锚点跟随机制替换 WebView 滚动与排版层。
2. **存档解析复用 TT 既有 Rust 核心**：通过独立只读命令行助手 `yy-history`（`src-tauri/crates/yy-history`）直接依赖 `tt-adapter-storage-core`，复用 TT 的 JSONL 解析、header integrity 校验与并发变更检测，避免在 Go 侧重复实现一套与 TT 分叉的存档解析器。
3. **保留 TT 的生成与扩展机制**。世界书扫描、故事字符串（Handlebars）、宏替换、斜杠命令、扩展提示、事件、DOM 与模型请求继续由 TT 的 JavaScript 内核处理。原生界面负责输入和展示，聊天与扩展状态由 TT 服务写入。v1 仅在 TT 带 `--yy-native-reader` 时启动同目录的 `yyTavern --tt-stdio`，通过继承的 stdin/stdout 传帧，不监听端口。控制操作需要显式授权、校验目标会话、支持取消与去重，失败时保留草稿。

## 2. 核心模块与架构设计

### 2.1 Rust 只读助手（`yy-history`）

- **依赖边界**：`tt-adapter-storage-core`、`tt-ports`、`tt-domain`、`tt-contracts` 均无 `tauri` 依赖。`src-tauri/crates/yy-history` 直接依赖 `tt-adapter-storage-core` 与单线程 `tokio` 运行时，编译为独立可执行文件，打包在 `yyTavern.app/Contents/MacOS/yy-history`。
- **读取流程**：
  1. 校验入参为 `.jsonl` 常规文件，调用 `FileChatRepository::read_transcript(&path)`。
  2. 通过 `OpenedChatFile::open` 与 `Records` 顺序遍历记录：首条记录执行 `parse_header_integrity` 校验；后续每条记录执行 `parse_record`，校验 `mes` 为字符串，并在存在非空 `extra.display_text` 时优先采用其作为展示正文，裁剪其余冗余字段。
  3. 遍历完成后调用 `source.check_unchanged()`，若读取期间文件发生变化则立即返回错误，拒绝输出半截或混合版本数据。
  4. 将 `ChatMessagesReadResult` 序列化为 JSON 写入 stdout。
- **Go 侧调用约定**：`native/history.go` 通过 `exec.CommandContext` 拉起同目录 `yy-history`，反序列化后校验 `totalMessages == len(messages)`；若助手退出码非零，则透传 stderr 信息并中止展示。
- **只读与后续演进能力**：当前阶段严格只读，不触发任何写盘或缓存修改。`tt-adapter-storage-core` 底层已具备倒序分页只读接口（`get_chat_payload_tail_lines` / `get_chat_payload_before_lines`，基于 `{ offset, size, modified_millis }` 游标签名校验）以及基于 `.partial` 暂存、`sync_all` 和 `rename` 的 `ChatCommitRepository` 原子提交链路，供后续分页加载与写入阶段复用。

### 2.2 插件兼容代价与 JS 内核边界

TT 沿袭 SillyTavern 生态，第三方扩展高度依赖全局上下文与事件钩子：

- **上下文暴露**：扩展通过 `getContext()` 访问 `chat`、`generate`、`extensionPrompts`、`setExtensionPrompt`、`eventSource`、`addOneMessage`、`messageFormatting`、`scrollChatToBottom`。
- **全局状态与事件链**：`setExtensionPrompt` 写入全局 `extension_prompts`，世界书扫描（`getWorldInfoPrompt` / `checkWorldInfoInternal`）与提示词组装均读取该状态；生成过程中同步触发 `GENERATION_STARTED`、`GENERATION_AFTER_COMMANDS`、`GENERATE_BEFORE_COMBINE_PROMPTS`、`GENERATE_AFTER_COMBINE_PROMPTS`、`GENERATE_AFTER_DATA`、`CHAT_COMPLETION_PROMPT_READY`、`WORLD_INFO_ACTIVATED`，扩展可在这些节点修改注入内容与最终提示词。
- **兼容代价分析**：
  - 若在 Go 或 Rust 中重写世界书扫描、递归预算、故事字符串编译（`renderStoryString`）和斜杠命令，需持续追平上游语义变化，且无法运行现有 JS 扩展，生态兼容成本高。
  - 普通输入通过 `createProvidedNormalSend` 绑定聊天身份，再以 `NORMAL_SEND_INPUT` 符号传给 `Generate`。`readNormalSendInput` 只接受普通发送，不读取 `messageText`。已捕获的文本跳过网页待发附件，进入生成前拒绝斜杠命令。
  - 迁移聊天视图时需区分 `addOneMessage` 的消息提交与 DOM 更新。依赖 DOM 的扩展仍需保留隐藏的 `#chat` 容器，世界书编辑器和扩展设置留在网页侧。

| 保留在 JS 内核 | 交由 MyGo 原生 UI |
| --- | --- |
| `chat[]` 状态、JSONL 持久化、角色卡、预设、世界书 | 会话目录浏览、侧边栏筛选、虚拟列表与滚动 |
| 宏替换、故事字符串、世界书扫描、扩展提示与事件链 | 消息正文渲染、楼层与关键词搜索、单条复制 |
| OpenAI 等模型请求（`sendOpenAIRequest`）与流式接收 | 输入框（含系统 IME 预编辑）、草稿管理、发送/停止触发 |
| 世界书编辑器、扩展管理与第三方扩展 UI | 订阅投影数据，不直接修改 `extension_prompts` |

### 2.3 MyGo 原生 UI 实现要点

- **可变行高虚拟列表**：`native/reader.go` 使用 `ui.List` 承载消息流，配置 `EstimatedRowHeight(280)`、`Overscan(1)` 与 `FollowEnd()`。MyGo 内部按 64 行分块维护前缀和高度表，以「视口首行锚点 + 行内偏移 + 稳定 key」维持滚动位置，避免列表前置插入或测量更新引起的跳动。
- **Markdown 与流式渲染**：角色与系统消息使用 `markdown.View` 并开启 `PreserveLineBreaks: true`、`Reveal: AtOnce`；草稿预览使用 `markdown.Stream(draft, false, opts)`，支持中文标点闭合强调语法与尾部增量解析。
- **中文输入法支持**：`ui.TextInput` 与 `ui.TextArea` 通过 UTF-16 `TextInputClient` 协议接入系统 IME 预编辑，支持组合态预览与提交后单步撤销。

## 3. 当前进度与边界

<a id="已集成未验证"></a>
<a id="已提交待集成或待复核"></a>

组件进度见[交接表](handoff.md)。上表描述职责划分，发送、停止、编辑、删除、重生成和 Swipe 切换等操作逐项按[行为矩阵](parity.md)验收。

### 数据和验收边界

- **存档与草稿**。会话目录按修改时间倒序排列，角色会话、独立会话与群聊分别归类。阅读器支持 `Cmd+F`、`#楼层`、正文循环搜索和单楼复制。草稿按会话路径隔离，关闭窗口后释放。只读模式不修改 JSONL。
- **读取与路径**。`yy-history` 一次输出整份存档。Go 目录扫描过滤隐藏项与非 JSONL 文件。按名称解析路径或写入时须由 Rust 统一解析并校验别名，防止路径穿越。
- **隔离验收**。默认数据目录指向已安装的 TT。验收时用 `-data` 指定只含合成数据的临时目录，完整宿主隔离条件见[独立进程验收](e2e.md)。

## 4. 构建、验证与踩坑记录

### 4.1 环境与构建踩坑

1. **Xcode `actool` 缺失**
   - **现象**：在未安装完整 Xcode 或未配置 `xcode-select` 指向完整 Xcode.app 的 macOS 环境上，依赖 `.xcassets` 编译的打包流程会因找不到 `actool` 而失败。
   - **处理**：`native/Makefile` 的 `app` 目标直接拼装最小标准 bundle 结构（`dist/yyTavern.app/Contents/Info.plist` 与 `Contents/MacOS/{yyTavern,yy-history}`），不引入 `.xcassets` 编译步骤，随后通过 `codesign --force --sign -` 完成本地签名与 `--verify --deep --strict` 校验。
2. **Go 模块校验需显式设置 `GOSUMDB=sum.golang.org`**
   - **现象**：在部分网络或代理配置下，默认校验和数据库配置会导致依赖拉取或 `go test` 校验失败。
   - **处理**：在 `native/Makefile` 中通过 `export GOSUMDB ?= sum.golang.org` 固定默认值；直接执行 Go 命令时需显式传入 `GOSUMDB=sum.golang.org`。
3. **Rust 最低工具链以 `src-tauri/Cargo.toml` 的 `rust-version = "1.95"` 为准**
   - **现象**：workspace 要求 Rust 1.95，`yy-history` 使用 edition 2024。`native/Makefile` 不设置 `RUSTUP_TOOLCHAIN`。
   - **处理**：按 `rust-version` 构建，并保持 `--locked` 以遵循 `src-tauri/Cargo.lock`。默认工具链无法编译时，本机验收使用过 `RUSTUP_TOOLCHAIN=nightly-2026-11-08`；该 nightly 只作为当时的本机验收方式。
4. **`ui.Row` 交叉轴拉伸修复**
   - **现象**：主界面使用 `ui.Row()` 并排放置侧边栏、1px 分割线与右侧阅读列时，若未显式声明交叉轴拉伸，子列无法继承父容器高度，导致虚拟列表区域高度塌陷或无法正常滚动。
   - **处理**：在 `native/library.go` 中将公共填充样式定义为 `fill = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))`，并在外层容器显式声明 `ui.Row().Style(fill, s.Align(s.Stretch))`，确保左右两栏与分割线均完整撑满窗口高度。

### 4.2 构建与验证命令

原生 Go 侧行为与 UI 集成验证（无需拉起真实窗口，基于 `ui.NewTester` 驱动）：

```bash
cd native && GOSUMDB=sum.golang.org go test -count=1 ./...
```

该测试套件覆盖：

- `TestSnapshot`：验证群聊与角色会话扫描、BOM/CRLF 兼容、未知 `extra` 字段容忍、`extra.display_text` 优先展示，以及截断 JSON、非法 `integrity`、非对象行、非字符串 `mes` 等损坏存档的严格拒绝。
- `TestReader`：构造 1245 条不定高合成会话，验证打开后从末尾按需渲染（`#1244` 可见、`#0` 未挂载）、`#334` 楼层搜索定位与单楼复制、回到底部、窗口缩放（`860×560`）、测试代码设置暗色、IME 组合输入（`Compose` + `Type`）、Markdown 预览、跨会话草稿隔离，以及全程结束后原始 JSONL 文件字节零变更。

以下命令从仓库根目录执行，目标定义见 [native/Makefile](../../native/Makefile)。

- `make -C native history`：使用 `--locked --release` 编译 `yy-history`。最低工具链是 `src-tauri/Cargo.toml` 的 `rust-version = "1.95"`。
- `make -C native app`：构建并签名 `native/dist/yyTavern.app`。
- `make -C native check`：编译助手并执行 `go vet ./...` 与 `go test -count=1 ./...`。

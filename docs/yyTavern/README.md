# yyTavern 迁移决策、架构边界与踩坑记录

本文档记录 `yyTavern` 基于 **TT**（`Darkatse/TauriTavern v2.5.0`）与 **MyGo**（`egoist/mygo` 原生 UI，Metal 渲染后端）演进的架构决策、当前进度、边界约束及构建验证踩坑。性能实测基线与热点分析见 [performance.md](./performance.md)，阶段计划与验收见 [roadmap.md](./roadmap.md)，线程分工与组件哈希见 [handoff.md](./handoff.md)，通信方案见 [transport.md](./transport.md)，只读协议见 [protocol.md](./protocol.md)，行为矩阵见 [parity.md](./parity.md)，扩展与脚本档案见 [compatibility.md](./compatibility.md)。组件哈希以交接表为准，本文不记录主树 HEAD。

## 1. 背景与迁移决策

在千条级长会话与高频流式渲染场景下，TT 现有 WebView 界面存在全量 JSONL 驻留内存、首屏串行准备末尾 33 条消息及双次几何提交等开销。`yyTavern` 采用渐进式原生化路线，核心决策如下：

1. **交互界面迁移至 MyGo 原生 UI（Metal）**：用 `native/` 下的 Go 程序承接会话列表、消息虚拟列表、楼层/正文搜索与输入草稿区，利用 `ui.List` 的按需测量与锚点跟随机制替换 WebView 滚动与排版层。
2. **存档解析复用 TT 既有 Rust 核心**：通过独立只读命令行助手 `yy-history`（`src-tauri/crates/yy-history`）直接依赖 `tt-adapter-storage-core`，复用 TT 的 JSONL 解析、header integrity 校验与并发变更检测，避免在 Go 侧重复实现一套与 TT 分叉的存档解析器。
3. **生成语义与生态兼容留在 JS 内核**：首版及后续交互发送阶段，世界书扫描、故事字符串（Handlebars）、宏替换、斜杠命令、扩展提示组装与模型请求继续保留在 TT 现有 JavaScript 内核中执行，原生 UI 仅作为输入、展示与控制面接入。TT 现有 JavaScript 内核是生成、世界书、宏、模板、扩展事件与 DOM 的权威执行环境，原生界面只接收展示数据；聊天与扩展状态写入仍由 TT 现有服务单一完成。通信由 TT Rust 宿主作为父进程，仅在启动参数带 `--yy-native-reader` 时创建同目录子进程 `yyTavern --tt-stdio`，经继承的 stdin/stdout 双向传递固定帧，不监听端口。方案见 [transport.md](./transport.md)（`8e40905`），只读协议 v1 见 [protocol.md](./protocol.md)（`1616618`，§11 已决）。主树另有评审稿 [protocol-v2.md](./protocol-v2.md)（`70539b0e`），该文件写明 v1 仍是唯一约定，未改代码。页面投影 `967526f` 已在主树。Rust 父端 `0b1b095` 未集成。实现仍须具备显式授权、目标会话校验、取消、去重与失败保留草稿，并先在隔离数据目录验证。与 TT 的联调未验。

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
  - 若保留 JS 生成内核、仅用原生 UI 替换聊天视图，需承担桥接与双轨维护代价：普通发送输入不通过 `messageText` 参数传递。主树 `8d67147`（含 `99f73dc` 与 `4e500ced`）在 `src/scripts/tauri/generation/normal-send-input.js` 模块内部提供 `createProvidedNormalSend`，返回带聊天身份的对象，经 `NORMAL_SEND_INPUT` 符号挂到传给 `Generate` 的 options；`readNormalSendInput` 不识别 `messageText` 字段；已捕获文本只接受 `normal` 类型；进入生成前拒绝斜杠命令。说明见 [generation.md](./generation.md)。该提交已集成，未验证，未接入 `native/`。写回未验。审查 #12 已记录合入。状态仍为已集成、未验证。群聊发送、无输入框时的斜杠命令、无 DOM 的 `addOneMessage`、流式阶段向原生界面推送气泡以及编辑等链路均未打通。`addOneMessage` 需后续支持无 DOM 提交；为依赖 DOM 的第三方扩展仍需保留隐藏 `#chat` 容器，世界书编辑器与扩展设置面板继续留在网页侧。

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

### 已集成、未验证

哈希与缺口的完整表见 [handoff.md](./handoff.md)。此处只记行为：

- **只读存档目录扫描**（`native/history.go`）：扫描用户目录下的 `chats/`（按角色子目录及根目录独立会话归类）与 `group chats/`（归类为群聊），按修改时间倒序展示，默认指向 macOS 下 TT 用户数据目录，支持 `-data` 启动参数覆盖。
- **Rust 只读解析接入**（`src-tauri/crates/yy-history` + `native/history.go`）：完整解析 BOM/CRLF、优先展示 `extra.display_text`、严格校验损坏 JSONL 与并发修改并快速失败。
- **原生阅读、搜索与草稿**（`native/library.go`、`native/reader.go`、`native/search.go`；阅读器 `4bd1724`，正文搜索 `2015e0e`）：
  - 侧边栏按角色名/会话标题实时筛选与手动刷新。
  - 消息列表按需渲染、默认贴底、`Cmd+F` 聚焦搜索、支持 `#楼层` 精准跳转与正文子串循环定位、支持一键回到底部与单楼复制。
  - 底部草稿区支持按会话路径隔离的内存草稿、Markdown 实时预览与一键复制。
  - 颜色跟随系统明暗（`s.LightDark`）。窗口默认 `1160×820`，最小 `860×560`。没有应用内主题切换控件。
- **三页导航**（`0654889`）：顶栏为会话、资源、插件。
- **资源库**（`e0e156cf`，来源 `34cc1181`，含读取预算 `8635458`）：只读浏览世界书、OpenAI 预设与角色卡，文档见 [resources.md](./resources.md)。未验证。
- **插件清单**（`dc738219`，含 `671e0ca` 的脚本分层开关与 `3b4d66e2`）：只扫描已安装扩展清单与 `disabledExtensions`，不加载脚本；仅在标准默认目录且无改写时启动已安装的 TauriTavern。文档见 [plugins.md](./plugins.md)。真实执行插件未验。
- **页面投影**（`967526f`）：页面按只读协议上报静态文本窗口。文档见 [live.md](./live.md)。与 TT 的联调未验。
- **扩展抽屉**（`8eb63f6f`，来源 `d1d4a2b`）：按当前会话点击已有扩展抽屉开关。真实行为未验。
- **普通输入**（`8d67147`）：已捕获发送跳过网页待发附件，并在进入生成前拒绝斜杠命令。未接入 `native/`。写回未验。
- **E2E**（`1324df3a`，来源 `c96e937`）：隔离标识下主窗口与弹窗使用非持久 WebView。记录见 [e2e.md](./e2e.md)（`acddead3`、`c6c4bdb4`）。待复核。该记录不代替插件执行、写回或 TT 联调。
- **macOS 最小应用包构建**（`native/Makefile` + `native/Info.plist`）：支持打包 `dist/yyTavern.app` 并执行 ad-hoc 签名校验。重新打包与签名校验尚未作为阶段 1 验收记录。
- **基线验证**：[verification.md](./verification.md) 记录实机 3 秒启动与 1245 条合成会话无窗基准。该次启动 stderr 含修复前的 `reader.go` Effect 写入。`62bdd55` 已把查询清除移出 Effect。审查 #13 记录目录重试已在主树。修复后的实机 stderr 尚未复测。实际 Metal 帧率尚未测量。

### 已提交、待集成或待复核

- `yy/host` `0b1b095`：补上 `changed` 收尾与 `ack` 超时。未进入主树。当前还在修进程回收与非 macOS 编译，该修正无新哈希。
- `yy/client` `80c396b`：取消点击绑定当时显示的会话。待复核，未进入主树。
- #17 正在查首帧回退。`yy/surface` `90f8fc66` 的消息行已经进入主树。首帧回退无新哈希。

分支、接口归属与移交条件见 [handoff.md](./handoff.md)。阶段依赖与验收见 [roadmap.md](./roadmap.md)。行为条目见 [parity.md](./parity.md)。

### 当前边界（尚未覆盖）

- **严格只读**：主树的原生界面不提供消息发送、编辑、删除、重生成、Swipe 切换或任何写回 JSONL 的能力；草稿仅驻留内存，关闭窗口即释放。普通输入 `8d67147` 已在主树，未接入 `native/`，写回未验。用户目标是 [parity.md](./parity.md) 的全部条目，含扩展与脚本；当前交付停在只读。真实执行插件、写回、与 TT 的联调均未验证。
- **未接入 JS 生成内核**：模型调用、世界书激活、正则脚本、宏替换与第三方扩展尚未与原生界面桥接。页面投影 `967526f` 已在主树，联调未验。GitHub 远端为私有，已推送的 `yy/macos` 停在 `72ebf77`，其后本地提交随集成批次再推送。
- **全量转译读取**：`yy-history` 当前一次读取整份 JSONL 并输出全部消息，尚未接入 `tt-adapter-storage-core` 的倒序分页接口。
- **目录校验约束**：Go 侧目录扫描仅过滤隐藏目录/文件与非 `.jsonl` 文件；后续若接入写入或通过名称解析路径，需统一走 Rust 侧路径解析函数并校验别名键不含路径穿越片段。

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

完整构建与打包目标见 `native/Makefile`：

- `make -C native history`：使用 `--locked --release` 编译 `yy-history`。最低工具链是 `src-tauri/Cargo.toml` 的 `rust-version = "1.95"`。
- `make -C native app`：构建并签名 `native/dist/yyTavern.app`。
- `make -C native check`：编译助手并执行 `go vet ./...` 与 `go test -count=1 ./...`。

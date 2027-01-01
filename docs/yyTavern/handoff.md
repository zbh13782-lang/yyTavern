# yyTavern 迁移交接表

本文是 yyTavern 多线程协作的唯一交接表。原交接由 #9 维护，#30 已停止文档工作，本轮由当前交接表唯一维护人接手。

- 状态只使用“已提交”“已集成”“已验证”，含义见 [roadmap.md](./roadmap.md)。未集成内容不写为已完成。待修复、待集成、待审查、待复核写在待决列，不升格为已验证。
- 保留通信方案历史基线 `8e40905`。本轮代码基线为 `20e81f71`；文档索引至 `dbad9612`；草案修订见 `a0e1e34c` 与 `535bd1b4`；隔离构建与单实例冲突验收记录见 `4eed51f1`。本表不跟踪主树 HEAD，也不复制整份协议正文。各组件按实际合入或验收的提交记录。
- 集成前各线程在自己的最终报告中给出交接信息：分支名、提交哈希、独占路径、接口与状态归属、输入输出、测试证据、待决问题、依赖和移交条件。信息不全时不进入集成。
- 只有本轮维护人修改本表，其他线程在交接报告中提出更新。
- 集成开始时冻结分支：各线程不再改写已报告的分支提交，如需修正先报告新哈希并重新交接。
- 主树为 `yy/macos`。目标见[行为矩阵](parity.md)。主树原生界面按 v1 只读边界交付。主树隔离构建与签名已在 `4eed51f1` 记录，因既有隔离单实例套接字冲突未能完成宿主建窗与完整 TT 隔离联调，现由 #11 负责隔离；原生发送路径由 #25 负责。真实插件执行、JSONL 与设置写回均未验收。

## 组件哈希

| 组件 | 哈希 | 位置 | 状态与缺口 |
| --- | --- | --- | --- |
| 通信方案 | `8e40905` | 主树 [transport.md](transport.md) | 已集成。父子进程证据见下方 v1 各项 |
| 只读协议 v1 | `1616618` | [协议与已决项](protocol.md) | 已集成。§11 是主树帧与命令约定 |
| Go 只读子进程 | `d81642bf` | [原生订阅](client.md) | 已集成。合成帧进程场景已验证，见[只读子进程](integration.md#只读子进程) |
| Rust 父端 | `48c326b6` | [宿主管道](host.md) | 已集成。`yy-native-reader` 测试和同目录合成投影往返已验证，见[父端验收记录](integration.md#rust-父端) |
| 文档索引 | `dbad9612` | [全仓导航](../README.md)、[原生迁移](README.md) | 已集成。专题按目录入口查阅，状态归本表 |
| 协议 v2 草案 | `a0e1e34c` | [评审稿](protocol-v2.md) | 已集成（评审稿文档），未接入 v2 代码。已决定单向 `toPage` + `yy_v2_result`，不再使用反向 Channel；绑定生命周期、有界去重、跨会话关联、生成归属与异步抽屉超时阈值待核 |
| 扩展面板运行时 | `535bd1b4` | [扩展运行时](extension-runtime.md) | 已集成（文档），未接入 v2 代码。v2 动作按已确认快照、两次复核与异步打开终态判据修订 |
| 验收矩阵 | `e15e1f6` | 主树 [parity.md](./parity.md) | 已集成（文档）。条目未验证 |
| 审查流程 | `57b5ab7c` | 主树 [review.md](./review.md) | 已集成（流程文档）。审查记录不是阶段验收 |
| 兼容档案 | `06efb1d` | 主树 [compatibility.md](./compatibility.md) | 已集成（档案）。实际行为未验收 |
| 三页导航 | `0654889` | 主树 `native/navigation.go` | 已集成。未验证 |
| 阅读器 | `4bd1724` | 主树 `native/reader.go` | 已集成。含 `62bdd55`。应用包短时启动与阅读器性能分开验收 |
| 消息行 | `0c18487e` | [消息行](surface.md) | 已集成。沿用 `90f8fc66` 的组件，改为按字节切分。首帧性能待复核 |
| 正文搜索 | `2015e0e` | 主树 `native/search.go` | 已集成。未验证。审查 #14 记录独立复核没有发现 |
| 插件清单 | `dc738219` | 主树 `native/plugins.go` | 已集成。未验证。含 `671e0ca` 的脚本分层开关与 `3b4d66e2`。真实执行插件未验 |
| 资源库 | `e0e156cf` | 主树，来源 `34cc1181` | 已集成。未验证。含 `1c413f7` 与读取预算 `8635458` |
| 普通输入 | `8d67147` | 主树，来源 `4e500ced`；见 [generation.md](./generation.md) | 已集成。未验证。含 `99f73dc`。未接入 `native/`。写回未验 |
| 页面投影 | `967526fb` | [页面投影](live.md) | 已集成。完整页面到子进程的隔离联调待 #11 解决隔离后再验 |
| 扩展抽屉 | `8eb63f6f` | 主树，来源 `d1d4a2b` | 已集成。未验证。真实行为未验 |
| E2E 与隔离验收记录 | `4eed51f1`（含 `1324df3a` 来源 `c96e937`） | 主树 [e2e.md](./e2e.md)、`tests/yy-native-e2e/` | 已验证（主树隔离构建与签名）；完整 TT 隔离联调因单实例套接字冲突未完成，现归 #11 推进。不代替插件执行或写回 |

## 当前分工

以下为本轮在途工作，与下方已合入或已停止的历史条目区分。

| 工作项 | 负责人 | 范围与基线 | 状态 | 待决与移交条件 |
| --- | --- | --- | --- | --- |
| 交接表与评审稿维护 | 本轮交接表唯一维护人（接手已停的 #30） | `yy/macos` 上 `docs/yyTavern/handoff.md`、`protocol-v2.md`、`extension-runtime.md`；代码基线 `20e81f71` | 已集成（文档修订） | 仅修订文档与交接状态，不写代码；v2 评审稿未决项见 [protocol-v2.md §11](protocol-v2.md#11-评审问题) |
| TT 隔离 | #11 | 解决 `4eed51f1` 暴露的 `tauri-plugin-single-instance` 固定套接字冲突，落实四项隔离条件与主树 v1 隔离联调 | 已集成（v1 各端），未验证 | 需提供分支、提交哈希、独占路径、四项隔离验证命令与实测输出 |
| 发送 | #25 | 推进普通发送链路（承接主树 `8d67147` 普通输入与 v2 发送评审约束） | 已集成（普通输入 `8d67147`），未验证 | 需提供分支、提交哈希、独占路径、接口归属与隔离验收证据；v2 未接入主树 |

## 历史交接记录（已合入或已停）

以下为已完成合入、阶段验收记录或已停止推进的历史条目，供追溯提交与归属。

| 线程/角色 | 负责人 | 分支与基线 | 独占路径 | 接口与状态归属 | 输入与输出 | 测试证据 | 状态 | 待决、依赖与移交条件 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 原交接表维护 | #30（已停） | `yy/macos` · `343b15c0`、`a0e1e34c`、`535bd1b4` | `docs/yyTavern/handoff.md`、`protocol-v2.md`、`extension-runtime.md` | 前一轮交接基线核对与 v2 单向通道评审稿整理 | 分支、提交与验收记录 → 三份文档 | 已合入主树，由本轮接手补齐人工评审项 | 已集成（历史交接） | 后续更新归本轮唯一维护人 |
| 主树集成与协议 | #1 | `yy/macos` | `native/Makefile`、`native/Info.plist`、[集成记录](integration.md) | 集成、构建与签名 | 原生源码 → 应用包 | [应用包](integration.md#应用包)在 `72ebf771` 记录 `make -C native app check`、签名校验通过及空临时目录启动 3 秒，stderr 为空 | 已验证（该次打包与短时启动） | 该次记录早于后续管道合入，完整 TT 隔离联调现归 #11 |
| 会话阅读 | #3 | 阅读器 `4bd1724`、搜索 `2015e0e` 已在主树 | `native/reader.go`、`native/reader_test.go`、`native/search.go`、`native/search_test.go`；实机口径见 [verification.md](./verification.md) | 会话阅读列表、搜索、草稿隔离与实机启动证据归 #3。消息行实现来自 #17 的 `90f8fc66` | 输入：`yy-history` 只读 JSON 与临时数据目录；输出：阅读列表、离界面线程的正文搜索、回归测试 | [verification.md](./verification.md) 的 3 秒启动记录的是修复前 stderr。`62bdd55` 将查询清除移出 Effect。审查 #13 记录目录重试已在主树。无窗基准见该文档 | 已集成，未验证 | 后续空目录启动见上行，长会话与实际帧率另验 |
| 资源库 | #8 | `e0e156cf` 已在主树，来源 `yy/library` `34cc1181` | `native/resources.go`、`native/resources_ui.go`、`native/resources_test.go`、`docs/yyTavern/resources.md` | `resourcesPage(root)` 的只读状态、按需加载、OpenAI 预设白名单、角色卡元数据与读取预算归 #8。三页顶栏归 #1 | 输入：`worlds/`、`OpenAI Settings/`、`characters/`；输出：只读资源列表与详情 | 审查 #14 记录五项关闭并合入 `e0e156cf`。本表未把它记为已验证 | 已集成，未验证 | 读取预算 `8635458` 已在主树。阶段 1 的资源操作仍需实机验收 |
| 插件清单 | #6 | `dc738219` 已在主树，含 `671e0ca` 与 `3b4d66e2` | `native/plugins.go`、`native/plugins_test.go`、`docs/yyTavern/plugins.md` | `pluginsPage(root)` 只读清单、启用判定、脚本分层开关、存储包名、仅在标准默认目录且无改写时启动已安装的 TauriTavern。不加载脚本，不改清单或设置 | 输入：扩展 `manifest.json`、`disabledExtensions`、extension-store 第一层目录；输出：清单页与未知项 | 审查未把真实执行记为通过。本表未复跑测试 | 已集成，未验证 | 真实执行插件未验。保留禁用项与内置扩展展示。真实行为归兼容档案，不由清单页宣布通过 |
| JS 普通输入 | #5 | `8d67147` 已在主树，来源 `yy/bridge` `4e500ced`，含 `99f73dc` | `src/script.js`、`src/scripts/tauri/generation/normal-send-input.js`、`tests/normal-send-input.test.mjs`、`docs/yyTavern/generation.md` | `createProvidedNormalSend`、`NORMAL_SEND_INPUT`、聊天身份校验与 `ChatChangedBeforeSendError` 归 #5。不新增 `messageText`。已捕获文本只接受 `normal`。进入生成前拒绝斜杠命令。未接入 `native/` | 输入：网页输入框或捕获的 `{ text, identity }`；输出：`Generate` 接受或拒绝，草稿保留 | 审查 #12 记录该路径已合入 `8d67147`。本表未复跑测试，也无运行中的 TT 端到端记录 | 已集成，未验证 | 写回未验。后续发送推进见当前分工 #25。群聊发送、`continue`、无输入框斜杠命令、无 DOM `addOneMessage`、流式气泡、编辑均未通。跨进程结构化克隆会丢掉 symbol 键并退回网页草稿 |
| 兼容档案 | 档案提交已在主树；负责人未单独占分支 | 哈希 `06efb1d` | `docs/yyTavern/compatibility.md` | 六重点扩展与脚本的清单、启用字段、事件与 DOM 证据、禁用项及未安装边界 | 输入：清单与设置中的禁用项、脚本入口与 hooks；输出：档案与未验收标记 | 档案写明实际验证未执行。手动启动 TT 与清单识别不计通过 | 已集成（档案），未验证 | 真实行为按 [roadmap.md](./roadmap.md) 阶段 2、阶段 4 与 [parity.md](./parity.md) 验收。不读取真实聊天与密钥，不运行用户脚本正文 |
| 原生消息行 | #17 | `yy/surface` 的 `90f8fc66` 已合入，后续主树切分见组件表 | `native/surface.go`、`native/surface_test.go` | 消息行与分片 | 正文 → 阅读器消息行 | [早期组件测试](integration.md#消息行)早于阅读器接线和按字节切分 | 已集成 | 首帧回退仍需同口径测量 |
| Rust 宿主管道 v1 | #18 | `yy/host` 的 `893cabda` 已合入 | `src-tauri/crates/yy-native-reader/`、`tauritavern` 宿主与命令接线 | `--yy-native-reader` 启动同目录子进程，管理句柄、序号、在途快照与回收 | `yy_publish_projection` → `snapshot` / `end` | [记录](integration.md#rust-父端)于 `2ff59ff6` 提交。crate 边界检查通过，离线测试 24/24，同目录验收程序两次投影获确认，退出码 0 | 已验证（组件及同目录进程） | 该次未执行 `cargo check -p tauritavern --lib`，完整 TT 隔离验收现归 #11 |
| Go 子进程 v1 | #19 | `yy/client` 的 `80c396b7` 已合入 | `native/main.go`、`native/live.go`、`native/live_ui.go`、`native/live_test.go` | `--tt-stdio` 只读订阅、确认、取消与清空 | 快照 → 静态文本及确认帧，仅 `changed` 自动重订阅 | [记录](integration.md#只读子进程)在 `0d245a96` 给出 Go vet、测试通过，`node tests/yy-native-e2e/run.mjs --bin` 合法 13、拒绝 17，进程场景退出码 0 | 已验证（合成帧与进程场景） | 不含完整 TT 页面 |
| JS 投影 | #20 | 页面投影 `967526f`、扩展抽屉 `8eb63f6f` 已在主树。`yy/live` 尖端为 `d1d4a2b` | `src/tauri/main/services/yy-live/native-reader.js`、`tests/yy-live-native-reader.test.mjs`、`tests/yy-live-extensions-drawer.test.mjs`、`docs/yyTavern/live.md`；页面接线见 `src/tauri/main/bootstrap.js` | 最近至多 50 条已格式化静态文本，`index` 用整场绝对下标，组成 `{target, total, rows}`，设置 `rich`，离开会话时上报 `null`。不分配句柄或序号，不把投影交给公开宿主 API | 输入：当前聊天的已格式化文本；输出：私有命令 `yy_publish_projection` 的参数 | 审查 #12 记录投影占位已合入 `967526f`。扩展抽屉 `8eb63f6f` 在该审查记录之后进入主树。无 TT 联调记录 | 已集成，未验证 | 宿主命令已合入。投影仅含静态文本，完整隔离联调现归 #11 |
| E2E | #21 | `c96e937` 已由 `1324df3a` 进入主树。同目录记录还有 `acddead3`、`c6c4bdb4` | `docs/yyTavern/e2e.md`、`tests/yy-native-e2e/` | 隔离标识下主窗口与弹窗使用非持久 WebView。`e2e.md` 的第一步工具覆盖管道帧的一部分，并写明 TT 完整联调不在该工具内 | 输入：临时编译的 `yyTavern --tt-stdio` 与合成帧；输出：`e2e.md` 与 `tests/yy-native-e2e/` | 本表未复跑。该文件写明样例通过只说明帧字节与校验器一致 | 已集成，待复核，未验证 | 隔离构建实测见下方 #27 与当前分工 #11，插件与写回另验 |
| TT 隔离联调 v1（阶段实测） | #27（历史记录） | `yy/macos` · `4eed51f1`（在 `39816548` 构建） | [隔离验收](e2e.md#2027-01-01-主树隔离宿主实测) | 按 v1 核对主树隔离构建、签名与临时目录启动 | 隔离配置构建、手工拼包签名、沙箱启动 `tauritavern --yy-native-reader` → [e2e.md](e2e.md#2027-01-01-主树隔离宿主实测) | 构建与签名验证通过；启动约 1.6 秒因 `/tmp/com_tauritavern_e2e_isolated_si.sock` 单实例冲突退出，未进入建窗、WebView 存储、数据落点与管道握手 | 已验证（构建与签名）；隔离联调未验证 | 单实例冲突与完整隔离联调转由 #11 承接 |

### v2 独立工作树（历史提交，未接入主树）

以下只记录既有分支提交与职责，均未将 v2 功能合入主树。工作区未提交变动不计入交接。详细协议见 [protocol-v2.md](protocol-v2.md)。

| 负责人 | 分支与提交 | 范围与移交条件 |
| --- | --- | --- |
| #5 | `yy/actions` · `ce154f46` 已提交 | 页面动作执行。负责 `APP_READY` 后接线、身份复核与动作执行。需对照 [protocol-v2.md](protocol-v2.md) 修订稿更新单向回执、`stop` 优先级与 `openExtensions` 异步终态后再复核验收 |
| #18 | `yy/control-host` · `b4289b68` 已提交（设计记录） | Rust 父端控制设计。评审稿已决定单向 `toPage` + `yy_v2_result`（不再采用反向 Channel），当前分支未接入 v2 实现，且绑定生命周期、重载失效与恢复仍有待核项（见 [protocol-v2.md §11](protocol-v2.md#11-评审问题)） |
| #19 | `yy/controls` · `80c396b7` 为既有 v1 提交 | Go 控制端尚无独立 v2 提交。等待最终回执期间禁止重复发起同类操作 |

## 已决定

下列各项按主线程决定记入本文，不再挂起：

1. 原生颜色跟随系统明暗，没有应用内主题切换。证据：`native/main.go` 的 `WindowOptions` 只有标题与尺寸；`native/library.go` 使用 `s.LightDark`。
2. 通信是 TT Rust 父进程与双向继承管道，不监听端口。证据：[transport.md](./transport.md) §2、[protocol.md](./protocol.md) §1。本机回环不再作为待评估方案。
3. 普通输入保留 TT 的生成入口，原生控制动作与页面普通输入分别验收。
4. 通信方案沿用历史基线，复核范围见维护规则。仅在组件或验收证据变化时更新对应条目。
5. 协议 §11 以 `1616618` 为准，六项已决，见 [protocol.md](./protocol.md) §11。`index` 是从 0 计数的整场绝对下标，`rows` 长度为 `min(total, 50)`，下标从 `total - rows.length` 连续到 `total - 1`，`total` 为 0 时 `rows` 为 `[]`。`end.seq` 是最后一帧已写出 `snapshot.seq` 加 1；首个 `snapshot` 之前尚无 `handle` 时不发 `end`。已发 `end` 的旧 `handle` 上迟到的 `ack` 与 `cancel` 幂等忽略。所有对象上未声明的字段都拒绝。`yy_publish_projection` 未启用时返回 `false` 且不启动进程；启用且接收成功时返回 `true`。关闭后清空界面。主动 `cancel` 不自动重新订阅。只有 `changed` 才自动重新订阅。

## 集成检查清单

1. 来源分支冻结，交接报告列明提交、路径、接口与测试证据。
2. 本表维护人核对提交祖先与实际验收范围。独立审查按[审查流程](review.md)另记。
3. 集成后记录主树测试与打包结果。验收通过的范围标为已验证。
4. 检查文档引用与 `git diff --check`。维护本表不推送。

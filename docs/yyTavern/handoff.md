# yyTavern 迁移交接表

本文是 yyTavern 多线程协作的唯一交接表，由 #9 维护。协作规则如下：

- 状态只使用“已提交”“已集成”“已验证”，含义见 [roadmap.md](./roadmap.md)。未集成内容不写为已完成。待修复、待集成、待审查写在待决列，不升格为已验证。
- 本表不记录主树 HEAD。基线快照固定为 `8e40905`（[transport.md](./transport.md)）。各组件只保留一个最新哈希；主树继续前进时不改已记录且仍然有效的哈希。
- 集成前各线程在自己的最终报告中给出交接信息：分支名、提交哈希、独占路径、接口与状态归属、输入输出、测试证据、待决问题、依赖和移交条件。信息不全时不进入集成。
- 只有 #9 修改本表；其他线程在自己的报告中提出更新，不直接改本表。
- 集成开始时冻结分支：各线程不再改写已报告的分支提交，如需修正先报告新哈希并重新交接。
- 主树为 `yy/macos`。用户目标是 [parity.md](./parity.md) 的全部条目，含扩展与脚本。当前交付停在只读。

## 组件哈希

| 组件 | 哈希 | 位置 | 状态与缺口 |
| --- | --- | --- | --- |
| 通信方案 | `8e40905` | 主树，亦为 #17–#20 的分支基线 | 已集成（方案文档）。实现未提交 |
| 只读协议 v1 | `f166387` | 主树 [protocol.md](./protocol.md) | 已集成（协议文档）。帧实现未提交。§11 四项未决 |
| 验收矩阵 | `e15e1f6` | 主树 [parity.md](./parity.md) | 已集成（文档）。条目未验证 |
| 审查流程 | `55d4bf4` | 主树 [review.md](./review.md) | 已集成（流程文档）。#12、#13、#14 待结果 |
| 兼容档案 | `06efb1d` | 主树 [compatibility.md](./compatibility.md) | 已集成（档案）。实际行为未验收 |
| 三页导航 | `0654889` | 主树 `native/navigation.go` | 已集成。未验证 |
| 阅读器 | `62bdd55` | 主树 `native/reader.go` | 已集成。审查 #13 待结果。修复后的实机 stderr 未复测 |
| 插件清单增量 | `671e0ca` | `yy/plugins` | 已提交，待集成。主树已有更早的 `ec3908b`（合并 `aa94a85`） |
| 资源库 | `1c413f7` | `yy/library` | 已提交，待集成。含 PNG 读取预算 `8635458`。主树已有更早的 `620375d`（合并 `426b1b1`），该版仍整文件读取 PNG |
| 普通发送 | `99f73dc` | `yy/bridge` | 已提交，待审查与集成。审查 #12 待结果。未接入 `native/` |

## 交接表

| 线程/角色 | 负责人 | 分支与基线 | 独占路径 | 接口与状态归属 | 输入与输出 | 测试证据 | 状态 | 待决、依赖与移交条件 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 文档与交接表 | #9 | 基线快照 `8e40905`；只改主树上的三份文档 | `docs/yyTavern/roadmap.md`、`docs/yyTavern/handoff.md`、`docs/yyTavern/README.md` | 维护本表、状态标记与阶段路线；不写代码，不改其他线程的分支文件 | 输入：各线程报告与上表哈希；输出：这三份文档 | `git diff --check` 与文档路径引用检查；不重复执行代码测试 | 已集成（文档随主树提交），未验证 | 组件哈希以上表为准。信息不全的线程不进入集成 |
| 主树集成与协议 | #1 | 主树 `yy/macos`；协议文档 `f166387`；导航 `0654889` | 主树合并；`docs/yyTavern/protocol.md`；打包入口 `native/Makefile`、`native/Info.plist`、`native/dist` | 合并顺序、协议文档、完整测试与打包归 #1。协议实现归 #18、#19、#20，三页内部状态归来源线程 | 输入：待集成哈希 `1c413f7`、`671e0ca`、`99f73dc` 与协议实现提交；输出：进入主树的提交、`yyTavern.app`、测试与实机记录 | 协议与导航的文档或代码已在主树。未见集成后的 `make -C native check`、`make -C native app` 与实机记录 | 协议文档与三页导航已集成，未验证；打包未记录 | 待集成 `yy/library` `1c413f7`、`yy/plugins` `671e0ca`。`99f73dc` 等审查 #12。移交条件：来源分支冻结并报告哈希后由 #1 合并，验收证据交回 #9 |
| 会话阅读 | #3 | 阅读器 `62bdd55` 已在主树。更早基线 `4c89461` | `native/reader.go`、`native/reader_test.go`；实机口径由 #9 汇总进 [verification.md](./verification.md) | 会话阅读列表、搜索、草稿隔离与实机启动证据归 #3 | 输入：`yy-history` 只读 JSON 与临时数据目录；输出：Effect 修复、回归测试、实机 stderr | [verification.md](./verification.md) 的 3 秒启动记录的是修复前 stderr。`62bdd55` 将查询清除移出 Effect。无窗基准 `BenchmarkLongSession` 见该文档 | 已集成，未验证 | 审查 #13 待结果。修复后的实机 stderr 未复测。依赖 #1 打包后再做实机验收 |
| 资源库 | #8 | `yy/library` `1c413f7`，含 `8635458`；主树仍为 `620375d`（合并 `426b1b1`） | 分支内 `native/resources.go`、`native/resources_ui.go`、`native/resources_test.go`、`docs/yyTavern/resources.md` | `resourcesPage(root)` 的只读状态、按需加载、OpenAI 预设白名单、角色卡元数据与读取预算归 #8。三页顶栏归 #1 | 输入：`worlds/`、`OpenAI Settings/`、`characters/`；输出：只读资源列表与详情 | 分支上有资源测试的历史记录。主树未见 `1c413f7` 的复跑 | 已提交，待集成。主树上的 `620375d` 为已集成、未验证 | 主树 PNG 仍整文件读取，预算在待集成的 `8635458`。移交条件：冻结 `yy/library` 于 `1c413f7` 后由 #1 合并 |
| 插件清单 | #6 | `yy/plugins` `671e0ca`；主树仍为 `ec3908b`（合并 `aa94a85`） | 分支内 `native/plugins.go`、`native/plugins_test.go`、`docs/yyTavern/plugins.md` | `pluginsPage(root)` 只读清单、启用判定、脚本分层开关、存储包名、打开原版应用限制归 #6。不加载脚本，不改清单或设置 | 输入：扩展 `manifest.json`、`disabledExtensions`、extension-store 第一层目录；输出：清单页与未知项 | 主树未见 `671e0ca` 的复跑 | 已提交，待集成。主树上的 `ec3908b` 为已集成、未验证 | 保留禁用项与内置扩展展示。移交条件：冻结 `yy/plugins` 于 `671e0ca` 后由 #1 合并。真实行为归兼容档案，不由清单页宣布通过 |
| JS 普通发送 | #5 | `yy/bridge` `99f73dc`，基于 `746dd5c`。不在主树 | `src/script.js`、`src/scripts/tauri/generation/normal-send-input.js`、`tests/normal-send-input.test.mjs`、`docs/yyTavern/generation.md` | `createProvidedNormalSend`、`NORMAL_SEND_INPUT`、聊天身份校验与 `ChatChangedBeforeSendError` 归 #5。不新增 `messageText`。已捕获文本只接受 `normal`。未接入 `native/` | 输入：网页输入框或捕获的 `{ text, identity }`；输出：`Generate` 接受或拒绝，草稿保留 | 审查流程见 [review.md](./review.md)。#12 待结果。本表未复跑测试，也无运行中的 TT 端到端记录 | 已提交，待审查、待集成，未验证 | 群聊发送、`continue`、无输入框斜杠命令、无 DOM `addOneMessage`、流式气泡、编辑均未通。跨进程结构化克隆会丢掉 symbol 键并退回网页草稿。移交条件：#12 有结果、测试命令与冻结哈希同时报告 |
| 兼容档案 | 档案提交已在主树；负责人未单独占分支 | 哈希 `06efb1d` | `docs/yyTavern/compatibility.md` | 六重点扩展与脚本的清单、启用字段、事件与 DOM 证据、禁用项及未安装边界 | 输入：清单与设置中的禁用项、脚本入口与 hooks；输出：档案与未验收标记 | 档案写明实际验证未执行。手动启动 TT 与清单识别不计通过 | 已集成（档案），未验证 | 真实行为按 [roadmap.md](./roadmap.md) 阶段 2、阶段 4 与 [parity.md](./parity.md) 验收。不读取真实聊天与密钥，不运行用户脚本正文 |
| 原生表面 | #17 | `yy/surface`，基线 `8e40905`，无超出基线的提交 | 尚未报告 | 尚未报告 | 尚未报告 | 无 | 未提交 | 协议 §9 未列出本线程的文件范围。独占路径待该线程报告后才写入本表 |
| Rust 宿主管道 | #18 | `yy/host`，基线 `8e40905`，无超出基线的提交 | 尚未报告；范围以 [protocol.md](./protocol.md) §9 的 Rust 行作为起点 | `--yy-native-reader`、同目录 `yyTavern --tt-stdio`、stdin/stdout 帧、拒绝关闭、`handle` / `epoch` / `revision` / `seq`、单笔在途与合并、`yy_publish_projection`、`end` | 输入：JS 上报的 `{target, total, rows}` 或 `null`；输出：发往子进程的 `snapshot` 与 `end` | 无。协议 §10 的 12 条尚未执行 | 未提交 | 实现前先对照协议 §5 的完整帧。§11 四项未决，不各自选取。冻结提交后交 #1 集成 |
| Go 子进程 | #19 | `yy/client`，基线 `8e40905`，无超出基线的提交 | 尚未报告；范围以协议 §9 的 Go 行为作为起点 | `--tt-stdio` 下的 `hello`、`subscribe`、`ack`、`cancel`；按 `snapshot` 渲染静态 `text`；`end` 后清空；`changed` 后再 `subscribe` | 输入：父进程帧；输出：子进程帧与只读界面。不写聊天 | 无 | 未提交 | 非法帧或断管时关闭并清空。发现帧不互通时改实现或回到协议，不另定帧格式 |
| JS 投影 | #20 | `yy/live`，基线 `8e40905`，无超出基线的提交 | 尚未报告；范围以协议 §9 的 JS 行为作为起点 | 最近至多 50 条已格式化静态文本，组成 `{target, total, rows}`，设置 `rich`，离开会话时上报 `null`。不分配句柄或序号，不把投影交给公开宿主 API | 输入：当前聊天的已格式化文本；输出：私有命令 `yy_publish_projection` 的参数 | 无 | 未提交 | `text` 不放脚本。依赖 #18 的命令入口。隔离数据，不读真实聊天 |

## 已决定

下列各项按主线程决定记入本文，不再挂起：

1. 原生颜色跟随系统明暗，没有应用内主题切换。证据：`native/main.go` 的 `WindowOptions` 只有标题与尺寸；`native/library.go` 使用 `s.LightDark`。
2. 通信是 TT Rust 父进程与双向继承管道，不监听端口。证据：[transport.md](./transport.md) §2、[protocol.md](./protocol.md) §1。本机回环不再作为待评估方案。
3. 普通发送的记录哈希是 `99f73dc`。审查对象随之固定为该提交，审查 #12 仍待结果。
4. 交接表使用基线快照 `8e40905` 与组件哈希，不随主树 HEAD 改写每一行。

## 请 Codex 决策

`#17` / `yy/surface` 已按决定建行，分支与 #18、#19、#20 一样停在 `8e40905`。[protocol.md](./protocol.md) §9 只写 Rust #18、Go #19、JS #20，没有 #17 的文件或接口。证据：`git branch -v` 中四条分支均为 `8e40905`；`git log 8e40905..yy/surface` 为空。请决定 #17 的独占路径，或确认在该线程报告前保持“尚未报告”。本表不补写未给出的路径。

## 集成检查清单

1. 各线程已报告分支、提交哈希、独占路径、接口与测试证据，分支已冻结。
2. #9 核对本表组件哈希仍指向原提交，状态只在有集成或验收证据时更新。
3. #1 在集成后的 `yy/macos` 执行完整测试与打包，证据交 #9；只有验收通过后才把对应项标为已验证。
4. 文档引用检查与 `git diff --check` 通过。

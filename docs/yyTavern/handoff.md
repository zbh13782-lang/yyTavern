# yyTavern 迁移交接表

本文是 yyTavern 多线程协作的唯一交接表，由 #9 维护。协作规则如下：

- 状态只使用“已提交”“已集成”“已验证”，含义见 [roadmap.md](./roadmap.md)。未集成内容不写为已完成。待修复、待集成、待审查、待复核写在待决列，不升格为已验证。
- 本表不记录主树 HEAD。基线快照固定为 `8e40905`（[transport.md](./transport.md)）。各组件只保留一个最新哈希；主树继续前进时不改已记录且仍然有效的哈希。
- 集成前各线程在自己的最终报告中给出交接信息：分支名、提交哈希、独占路径、接口与状态归属、输入输出、测试证据、待决问题、依赖和移交条件。信息不全时不进入集成。
- 只有 #9 修改本表；其他线程在自己的报告中提出更新，不直接改本表。
- 集成开始时冻结分支：各线程不再改写已报告的分支提交，如需修正先报告新哈希并重新交接。
- 主树为 `yy/macos`。用户目标是 [parity.md](./parity.md) 的全部条目，含扩展与脚本。当前交付停在只读。真实执行插件、JSONL 与设置写回、以及与 TT 的联调均未验证。

## 组件哈希

| 组件 | 哈希 | 位置 | 状态与缺口 |
| --- | --- | --- | --- |
| 通信方案 | `8e40905` | 主树 [transport.md](./transport.md)，亦为后续分支的历史基线 | 已集成（方案文档）。Rust 父端实现未集成 |
| 只读协议 v1 | `1616618` | 主树 [protocol.md](./protocol.md) | 已集成（协议文档）。§11 六项已决。管道实现未验收 |
| 协议 v2 拟定稿 | `70539b0e` | 主树 [protocol-v2.md](./protocol-v2.md) | 已集成（评审稿）。该文件写明 v1 仍是唯一约定，未改代码。未验证 |
| 验收矩阵 | `e15e1f6` | 主树 [parity.md](./parity.md) | 已集成（文档）。条目未验证 |
| 审查流程 | `57b5ab7c` | 主树 [review.md](./review.md) | 已集成（流程文档）。审查记录不是阶段验收 |
| 兼容档案 | `06efb1d` | 主树 [compatibility.md](./compatibility.md) | 已集成（档案）。实际行为未验收 |
| 三页导航 | `0654889` | 主树 `native/navigation.go` | 已集成。未验证 |
| 阅读器 | `4bd1724` | 主树 `native/reader.go` | 已集成。未验证。消息行来自 `90f8fc66`。`62bdd55` 仍在祖先链。修复后的实机 stderr 未复测 |
| 正文搜索 | `2015e0e` | 主树 `native/search.go` | 已集成。未验证。审查 #14 记录独立复核没有发现 |
| 插件清单 | `dc738219` | 主树 `native/plugins.go` | 已集成。未验证。含 `671e0ca` 的脚本分层开关与 `3b4d66e2`。真实执行插件未验 |
| 资源库 | `e0e156cf` | 主树，来源 `34cc1181` | 已集成。未验证。含 `1c413f7` 与读取预算 `8635458` |
| 普通输入 | `8d67147` | 主树，来源 `4e500ced`；见 [generation.md](./generation.md) | 已集成。未验证。含 `99f73dc`。未接入 `native/`。写回未验 |
| 页面投影 | `967526f` | 主树 `src/tauri/main/services/yy-live/native-reader.js` | 已集成。未验证。与 TT 的联调未验 |
| 扩展抽屉 | `8eb63f6f` | 主树，来源 `d1d4a2b` | 已集成。未验证。真实行为未验 |
| E2E | `1324df3a` | 主树，来源 `c96e937`；记录见 [e2e.md](./e2e.md) | 已集成。待复核。未验证。不代替插件执行、写回或 TT 联调 |

## 交接表

| 线程/角色 | 负责人 | 分支与基线 | 独占路径 | 接口与状态归属 | 输入与输出 | 测试证据 | 状态 | 待决、依赖与移交条件 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 文档与交接表 | #9 | 基线快照 `8e40905`；只改主树上的三份文档 | `docs/yyTavern/roadmap.md`、`docs/yyTavern/handoff.md`、`docs/yyTavern/README.md` | 维护本表、状态标记与阶段路线；不写代码，不改其他线程的分支文件 | 输入：各线程报告与上表哈希；输出：这三份文档 | `git diff --check` 与文档路径引用检查；不重复执行代码测试 | 已集成（文档随主树提交），未验证 | 组件哈希以上表为准。信息不全的线程不进入集成 |
| 主树集成与协议 | #1 | 主树 `yy/macos`；协议 `1616618`；导航 `0654889` | 主树合并；`docs/yyTavern/protocol.md`；打包入口 `native/Makefile`、`native/Info.plist`、`native/dist` | 合并顺序、协议文档、完整测试与打包归 #1。管道实现归 #18、#19，投影归 #20，三页内部状态归来源线程 | 输入：待集成的 `0b1b095`、待复核的 `80c396b`，以及 #17 首帧回退的新哈希；输出：进入主树的提交、`yyTavern.app`、测试与实机记录 | 上表已集成项尚无集成后的 `make -C native check`、`make -C native app` 与实机记录 | 协议文档与已上表的主树提交为已集成，未验证；打包未记录 | 真实执行插件、写回、TT 联调未验。移交条件：来源分支冻结并报告哈希后由 #1 合并，验收证据交回 #9 |
| 会话阅读 | #3 | 阅读器 `4bd1724`、搜索 `2015e0e` 已在主树 | `native/reader.go`、`native/reader_test.go`、`native/search.go`、`native/search_test.go`；实机口径由 #9 汇总进 [verification.md](./verification.md) | 会话阅读列表、搜索、草稿隔离与实机启动证据归 #3。消息行实现来自 #17 的 `90f8fc66` | 输入：`yy-history` 只读 JSON 与临时数据目录；输出：阅读列表、离界面线程的正文搜索、回归测试 | [verification.md](./verification.md) 的 3 秒启动记录的是修复前 stderr。`62bdd55` 将查询清除移出 Effect。审查 #13 记录目录重试已在主树。无窗基准见该文档 | 已集成，未验证 | 修复后的实机 stderr 未复测。依赖 #1 打包后再做实机验收 |
| 资源库 | #8 | `e0e156cf` 已在主树，来源 `yy/library` `34cc1181` | `native/resources.go`、`native/resources_ui.go`、`native/resources_test.go`、`docs/yyTavern/resources.md` | `resourcesPage(root)` 的只读状态、按需加载、OpenAI 预设白名单、角色卡元数据与读取预算归 #8。三页顶栏归 #1 | 输入：`worlds/`、`OpenAI Settings/`、`characters/`；输出：只读资源列表与详情 | 审查 #14 记录五项关闭并合入 `e0e156cf`。本表未把它记为已验证 | 已集成，未验证 | 读取预算 `8635458` 已在主树。阶段 1 的实机与打包证据仍缺 |
| 插件清单 | #6 | `dc738219` 已在主树，含 `671e0ca` 与 `3b4d66e2` | `native/plugins.go`、`native/plugins_test.go`、`docs/yyTavern/plugins.md` | `pluginsPage(root)` 只读清单、启用判定、脚本分层开关、存储包名、仅在标准默认目录且无改写时启动已安装的 TauriTavern。不加载脚本，不改清单或设置 | 输入：扩展 `manifest.json`、`disabledExtensions`、extension-store 第一层目录；输出：清单页与未知项 | 审查未把真实执行记为通过。本表未复跑测试 | 已集成，未验证 | 真实执行插件未验。保留禁用项与内置扩展展示。真实行为归兼容档案，不由清单页宣布通过 |
| JS 普通输入 | #5 | `8d67147` 已在主树，来源 `yy/bridge` `4e500ced`，含 `99f73dc` | `src/script.js`、`src/scripts/tauri/generation/normal-send-input.js`、`tests/normal-send-input.test.mjs`、`docs/yyTavern/generation.md` | `createProvidedNormalSend`、`NORMAL_SEND_INPUT`、聊天身份校验与 `ChatChangedBeforeSendError` 归 #5。不新增 `messageText`。已捕获文本只接受 `normal`。进入生成前拒绝斜杠命令。未接入 `native/` | 输入：网页输入框或捕获的 `{ text, identity }`；输出：`Generate` 接受或拒绝，草稿保留 | 审查 #12 记录该路径已合入 `8d67147`。本表未复跑测试，也无运行中的 TT 端到端记录 | 已集成，未验证 | 写回未验。群聊发送、`continue`、无输入框斜杠命令、无 DOM `addOneMessage`、流式气泡、编辑均未通。跨进程结构化克隆会丢掉 symbol 键并退回网页草稿 |
| 兼容档案 | 档案提交已在主树；负责人未单独占分支 | 哈希 `06efb1d` | `docs/yyTavern/compatibility.md` | 六重点扩展与脚本的清单、启用字段、事件与 DOM 证据、禁用项及未安装边界 | 输入：清单与设置中的禁用项、脚本入口与 hooks；输出：档案与未验收标记 | 档案写明实际验证未执行。手动启动 TT 与清单识别不计通过 | 已集成（档案），未验证 | 真实行为按 [roadmap.md](./roadmap.md) 阶段 2、阶段 4 与 [parity.md](./parity.md) 验收。不读取真实聊天与密钥，不运行用户脚本正文 |
| 原生表面 | #17 | `yy/surface` `90f8fc66` 已进入主树。当前在查首帧回退，无新哈希 | 已合入范围为 `native/surface.go`、`native/surface_test.go`。首帧回退的路径尚未报告 | 可复用消息行归该提交。阅读器 `4bd1724` 使用该消息行。首帧回退的接口尚未报告 | 已合入提交的输入输出见该两文件的测试。首帧回退尚未报告 | 无首帧回退证据 | 消息行已集成，未验证。首帧回退未提交 | 首帧回退需另报哈希与独占路径后再写入组件表 |
| Rust 宿主管道 | #18 | `yy/host` `0b1b095`，未进入主树 | 尚未报告；范围以 [protocol.md](./protocol.md) §9 的 Rust 行作为起点 | `--yy-native-reader`、同目录 `yyTavern --tt-stdio`、stdin/stdout 帧、拒绝关闭、`handle` / `epoch` / `revision` / `seq`、单笔在途与合并、`yy_publish_projection`、`end` | 输入：JS 上报的 `{target, total, rows}` 或 `null`；输出：发往子进程的 `snapshot` 与 `end` | 无。协议 §10 的 12 条尚未执行 | 已提交，未集成 | `0b1b095` 的提交说明是补上 `changed` 收尾与 `ack` 超时。当前在修进程回收与非 macOS 编译，该修正无新哈希。实现对照 §5 与已决的 §11，不另定帧 |
| Go 子进程 | #19 | `yy/client` `80c396b`，未进入主树 | 尚未报告；范围以协议 §9 的 Go 行为作为起点 | `--tt-stdio` 下的 `hello`、`subscribe`、`ack`、`cancel`；按绝对 `index` 渲染静态 `text`；`end` 后清空；只有 `changed` 再 `subscribe` | 输入：父进程帧；输出：子进程帧与只读界面。不写聊天 | 无 | 已提交，待复核，未集成 | 提交说明是取消点击绑定当时显示的会话。按已决 §11 实现。发现帧不互通时改实现或回到协议，不另定帧格式 |
| JS 投影 | #20 | 页面投影 `967526f`、扩展抽屉 `8eb63f6f` 已在主树。`yy/live` 尖端为 `d1d4a2b` | `src/tauri/main/services/yy-live/native-reader.js`、`tests/yy-live-native-reader.test.mjs`、`tests/yy-live-extensions-drawer.test.mjs`、`docs/yyTavern/live.md`；页面接线见 `src/tauri/main/bootstrap.js` | 最近至多 50 条已格式化静态文本，`index` 用整场绝对下标，组成 `{target, total, rows}`，设置 `rich`，离开会话时上报 `null`。不分配句柄或序号，不把投影交给公开宿主 API | 输入：当前聊天的已格式化文本；输出：私有命令 `yy_publish_projection` 的参数 | 审查 #12 记录投影占位已合入 `967526f`。扩展抽屉 `8eb63f6f` 在该审查记录之后进入主树。无 TT 联调记录 | 已集成，未验证 | 与 TT 的联调未验。`text` 不放脚本。依赖 #18 的命令入口。隔离数据，不读真实聊天 |
| E2E | #21 | `c96e937` 已由 `1324df3a` 进入主树。同目录记录还有 `acddead3`、`c6c4bdb4` | `docs/yyTavern/e2e.md`、`tests/yy-native-e2e/` | 隔离标识下主窗口与弹窗使用非持久 WebView。`e2e.md` 的第一步工具覆盖管道帧的一部分，并写明 TT 完整联调不在该工具内 | 输入：临时编译的 `yyTavern --tt-stdio` 与合成帧；输出：`e2e.md` 与 `tests/yy-native-e2e/` | 本表未复跑。该文件写明样例通过只说明帧字节与校验器一致 | 已集成，待复核，未验证 | 真实执行插件、写回、TT 联调未验 |

## 已决定

下列各项按主线程决定记入本文，不再挂起：

1. 原生颜色跟随系统明暗，没有应用内主题切换。证据：`native/main.go` 的 `WindowOptions` 只有标题与尺寸；`native/library.go` 使用 `s.LightDark`。
2. 通信是 TT Rust 父进程与双向继承管道，不监听端口。证据：[transport.md](./transport.md) §2、[protocol.md](./protocol.md) §1。本机回环不再作为待评估方案。
3. 普通输入的主树哈希是 `8d67147`（含 `99f73dc` 与 `4e500ced`）。审查 #12 已记录该合入。状态仍为已集成、未验证。
4. 交接表使用基线快照 `8e40905` 与组件哈希，不随主树 HEAD 改写每一行。
5. 协议 §11 以 `1616618` 为准，六项已决，见 [protocol.md](./protocol.md) §11。`index` 是从 0 计数的整场绝对下标，`rows` 长度为 `min(total, 50)`，下标从 `total - rows.length` 连续到 `total - 1`，`total` 为 0 时 `rows` 为 `[]`。`end.seq` 是最后一帧已写出 `snapshot.seq` 加 1；首个 `snapshot` 之前尚无 `handle` 时不发 `end`。已发 `end` 的旧 `handle` 上迟到的 `ack` 与 `cancel` 幂等忽略。所有对象上未声明的字段都拒绝。`yy_publish_projection` 未启用时返回 `false` 且不启动进程；启用且接收成功时返回 `true`。关闭后清空界面。主动 `cancel` 不自动重新订阅。只有 `changed` 才自动重新订阅。

## 远端

GitHub 远端为私有。已推送的只有 `yy/macos`，停在 `72ebf77`。该提交之后的本地主树尚未推送。后续随集成批次推进。本表的维护者不推送。

## 请 Codex 决策

`#17` 当前在查首帧回退，没有新哈希，独占路径也未报告。证据：`yy/surface` 尖端仍是 `90f8fc66`（`native/surface.go`、`native/surface_test.go`），该提交已在主树，阅读器 `4bd1724` 在其后。请决定首帧回退的路径，或确认在该线程报告前保持“尚未报告”。本表不补写未给出的路径。

`70539b0e` 已把 [protocol-v2.md](./protocol-v2.md) 放进主树。该文件自称为评审稿，并写明 v1 仍是唯一约定；它另外提出启动参数 `--tt-stdio-v2`。请决定评审结束前实现线程是否完全不接该参数。本表在决定前只把 v1 `1616618` 当作约定。

## 集成检查清单

1. 各线程已报告分支、提交哈希、独占路径、接口与测试证据，分支已冻结。
2. #9 核对本表组件哈希仍指向原提交，状态只在有集成或验收证据时更新。
3. #1 在集成后的 `yy/macos` 执行完整测试与打包，证据交 #9；只有验收通过后才把对应项标为已验证。
4. 文档引用检查与 `git diff --check` 通过。

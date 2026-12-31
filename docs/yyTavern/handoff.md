# yyTavern 迁移交接表

本文是 yyTavern 多线程协作的唯一交接表，由 #9 维护。协作规则如下：

- 状态只使用“已提交”“已集成”“已验证”，含义见 [roadmap.md](./roadmap.md)。未集成内容不写为已完成。
- 集成前各线程在自己的最终报告中给出交接信息：分支名、提交哈希、独占路径、接口与状态归属、输入输出、测试证据、待决问题、依赖和移交条件。信息不全时不进入集成。
- 只有 #9 修改本表；其他线程在自己的报告中提出更新，不直接改本表。
- 集成开始时冻结分支：各线程不再改写已报告的分支提交，如需修正先报告新哈希并重新交接。
- 主树为 `yy/macos`，编写起点基线 `641298a`。本表编写期间 #1 已产生合并提交 `426b1b1`（`yy/library` `620375d`）与 `aa94a85`（`yy/plugins` `ec3908b`），当前 HEAD 为 `aa94a85`；工作区仍有未提交修改，相关线程尚未完成交接报告。

## 交接表

| 线程/角色 | 负责人 | 分支与基线 | 独占路径 | 接口与状态归属 | 输入与输出 | 测试证据 | 状态 | 待决、依赖与移交条件 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 文档与交接表 | #9 | `yy/macos` @ `641298a` 起编写，提交在 `aa94a85` 之上，仅文档提交 | `docs/yyTavern/roadmap.md`、`docs/yyTavern/handoff.md`、`docs/yyTavern/README.md` | 维护本表、状态标记与阶段路线；不写代码，不改其他线程分支文档文件 | 输入：各线程报告、分支哈希与验收结果；输出：路线图、交接表、README 修订与引用检查记录 | 本线程执行 `git diff --check` 与文档路径引用检查；不重复执行代码测试 | 已提交（本表所在提交） | 待各线程补齐报告；`compatibility.md` 尚未落入主树；集成开始后本表只追加状态与证据，不移动已冻结分支 |
| 主树合并、顶栏、测试与打包 | #1 | 主树 `yy/macos`，编写起点 `641298a`，当前 HEAD `aa94a85`；已有合并提交 `426b1b1`、`aa94a85` | 主树合并操作；`native/main.go`、`native/navigation.go`、`native/navigation_test.go` 与顶栏整合；测试入口与 `native/Makefile`、`native/Info.plist`、`native/dist` 打包产物 | 顶栏三页（会话、资源、插件）集成状态、合并顺序、完整测试与打包结果归 #1；三页内部状态归各来源模块 | 输入：`yy/library` `620375d`、`yy/plugins` `ec3908b`、#3 的 `reader.go` 修复报告、`yy/bridge` 评审结论；输出：集成后的 `yy/macos`、`yyTavern.app`、测试与实机记录 | 尚无集成后完整验证记录；主树工作区有未提交的顶栏、测试与 reader 修改。待执行 `make -C native check`、`make -C native app`、签名校验、实机启动与 `go test` | 合并提交已集成（`426b1b1`、`aa94a85`），未验证；三页顶栏与测试改动未提交 | 待决：工作区未提交改动的归属与提交哈希；#3 Effect 修复、#8 PNG 内存修复尚未交接；移交条件：各来源修改报告哈希并冻结，集成后由 #9 更新状态 |
| 会话阅读与实机 | #3 | 分支与提交哈希尚未报告；基线提交 `4c89461`、`641298a`；主树工作区有未提交修改 | `native/reader.go`、`native/reader_test.go` 与实机验收范围；`verification.md` 的启动与 `BenchmarkLongSession` 口径由 #9 汇总 | 会话阅读列表、搜索、草稿隔离与实机启动证据归 #3；不改资源页、插件页与主树其他文件 | 输入：`yy-history` 只读 JSON、会话列表与临时隔离数据目录；输出：`reader.go` 的 Effect 警告修复、回归测试、实机 stderr/退出记录、无窗基准数据 | 基线证据见 `verification.md`：3 秒实机启动保留 `reader.go:49/50` Effect 警告；无窗基准 `BenchmarkLongSession` 两轮输出。工作区已有 `reader.go`、`reader_test.go`、`verification.md` 修改，但无提交哈希与最终验证报告 | 基线已集成（`4c89461`、`641298a`）；新修复未提交、未验证 | 待决：报告分支与最终提交哈希、实际执行的测试与实机 stderr。依赖 #1 打包后再做实机验收；移交条件：提交哈希、测试命令与实机结果同时报告 |
| 资源库与初始导航 | #8 | `yy/library` @ `620375d`，基于 `746dd5c`；已合入主树提交 `426b1b1` | 分支内 `native/resources.go`、`native/resources_ui.go`、`native/resources_test.go`、`native/navigation.go`、`native/navigation_test.go`、`docs/yyTavern/resources.md` | `resourcesPage(root)` 与资源页只读状态、按需加载、OpenAI 预设白名单、角色卡元数据解析归 #8；最终三页顶栏归 #1，分支内两页导航作为集成输入已被合入 | 输入：`default-user` 下的 `worlds/`、`OpenAI Settings/`、`characters/`；输出：只读资源列表与详情、`resourcesPage`、`resources.md` | 分支文档记录 `gofmt`、`go vet`、`go test -count=1 ./...` 与 `TestResourcesCatalogAndDecode`、`TestResourcesPageUI`；本表未见集成树复跑记录 | 已集成（合并提交 `426b1b1`），未验证 | 待决：PNG 缩略图当前 `os.ReadFile(path)` 读取整张 PNG 后再 `DecodeBitmapScaled`，主树 `resources.go` 尚无对应修复提交；需报告 PNG 内存修复哈希与测试证据。移交条件：报告修复哈希并冻结 `yy/library` |
| 插件清单 | #6 | `yy/plugins` @ `ec3908b`，基于 `746dd5c`；已合入主树提交 `aa94a85` | 分支内 `native/plugins.go`、`native/plugins_test.go`、`docs/yyTavern/plugins.md` | `pluginsPage(root)` 只读清单、启用/禁用判定、扩展存储包名、打开原版应用限制归 #6；不加载脚本，不修改清单或设置 | 输入：`default-user/extensions/*/manifest.json`、`default-user/settings.json` 的 `disabledExtensions`、`_tauritavern/extension-store` 第一层目录；输出：插件清单页面函数、清单字段白名单与测试 | 分支文档记录 `plugins_test.go` 覆盖；本表未见集成树复跑记录 | 已集成（合并提交 `aa94a85`），未验证 | 依赖 #1 将插件页接入三页顶栏并执行集成测试；保留禁用项及内置扩展名称展示；移交条件：报告测试命令结果与冻结确认；阶段 2 兼容档案仍由另一线程核实 |
| JS 普通发送输入 | #5 | `yy/bridge` 任务给定 `78fb527`，当前分支头 `99f73dc`，基于 `746dd5c` | `src/script.js`、`src/scripts/tauri/generation/normal-send-input.js`、`tests/normal-send-input.test.mjs`、`docs/yyTavern/generation.md` | 模块内部 `createProvidedNormalSend`、`NORMAL_SEND_INPUT` 符号、聊天身份校验与 `ChatChangedBeforeSendError` 归 #5；不新增 `messageText` 参数，不增加宿主 command、端口或全局执行函数；未接入 `native/` | 输入：网页输入框或调用方捕获的 `{ text, identity }`，身份含 `characterId`/`groupId` 与 `chatId`；输出：TT `Generate` 链路接受或拒绝结果，草稿保留 | 分支文档记录 `tests/normal-send-input.test.mjs` 与 `tests/generation-single-flight.test.mjs` 覆盖声明；无运行中 TT 端到端记录；本表未复跑 | 已提交（`78fb527`、`99f73dc`），未集成，尚待评审，未验证 | 待决：`99f73dc` 相对 `78fb527` 新增仅接受 `normal` 类型与结构化克隆说明，需评审结论与合入时点。群聊发送、`continue`、无输入框斜杠命令、无 DOM `addOneMessage`、流式气泡推送、编辑均未通；移交条件：评审通过、报告测试结果、冻结分支；跨进程结构化克隆会丢 symbol 键并回退读取草稿，需本机受限通信方案保持同一 JS 上下文 |
| 兼容调查 | 另一线程（负责人未报告） | 分支与基线尚未报告 | `docs/yyTavern/compatibility.md`（尚未在主树出现） | 六重点扩展与脚本的真实行为档案、禁用项及内置扩展说明归该线程 | 输入：插件清单、设置中禁用项、脚本入口与 hooks、隔离环境行为验证；输出：`compatibility.md` | 尚无已报告的测试或行为证据；手动启动 TT 与清单识别不计兼容通过 | 未报告（未提交/未集成/未验证） | 待决：报告负责人、分支、提交哈希与 `compatibility.md` 内容；禁止读取真实聊天与密钥；移交条件：报告哈希与真实行为验收证据，合入后由 #9 更新引用和状态 |

## 请 Codex 决策

1. **#3 与兼容调查线程缺少分支和提交哈希**：当前 `git branch -v` 仅见 `yy/macos`、`yy/library`、`yy/plugins`、`yy/bridge`；#3 在主树工作区留下未提交的 `native/reader.go`、`native/reader_test.go`、`docs/yyTavern/verification.md` 修改，兼容调查线程没有可见分支或文件。请决策是否要求这两个线程在集成收尾前补齐分支、哈希与报告，或指定其工作路径。证据：`git branch -v`、`git status --short`。
2. **`yy/bridge` 分支头已从 `78fb527` 前进到 `99f73dc`，是否作为同一评审对象**：`99f73dc` 将已捕获文本限制为仅 `type === 'normal'`，并补充结构化克隆丢失 symbol 键时回退网页草稿的说明；该分支仍未合入主树、未接 `native/`。请决策评审对象固定为 `78fb527` 还是 `99f73dc`，以及合入时点。证据：`git diff 78fb527..99f73dc --stat` 与 `git show 99f73dc`。
3. **阶段 1 修复未交接时集成是否继续**：主树已合入 `yy/library` 与 `yy/plugins`，但 `resources.go` 仍以 `os.ReadFile(path)` 读取整张 PNG，主树工作区未提交修改中也没有该修复；#3 的 Effect 修复尚未提交。请决策先完成 PNG 内存与 Effect 修复后再打包验收，还是允许以当前合并状态继续集成顶栏并在打包前补交两项修复证据。证据：主树 `native/resources.go` 的 `readCharacterCard` 与 `git status --short`。

## 集成检查清单

1. 各线程已报告分支、提交哈希、独占路径、接口与测试证据，分支已冻结。
2. #9 已核对本表哈希与 `git log`、`git merge-base` 一致，并更新状态为已集成。
3. #1 在集成后的 `yy/macos` 执行完整测试与打包，证据交 #9 写入本表；只有验收通过后才把对应项标为已验证。
4. 文档引用检查与 `git diff --check` 通过。

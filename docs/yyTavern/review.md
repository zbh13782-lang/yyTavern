# 本地审查

本文记录 2026-12-31 的审查流程和已返回结果。审查在本机完成。不推送，不开 PR。自测、作者修复和独立审查分开记录。没有返回结果的项写「待结果」。后台口头进度不写入本表。

主树 `yy/macos` 当前为 `4d0aa80`。`yy/bridge` 尖端为 `99f73dc`，不在主树。`yy/library` 尖端为 `34cc118`，已在主树。`yy/plugins` 尖端为 `671e0ca`，不在主树。`4c89461`、`62bdd55`、`0654889` 已在主树。

## 流程

1. 实现者先自测并提交。报告写明基线、目标哈希、命令和输出。哈希在独立审查开始后不再改写；需要修复时另交新哈希。
2. 非作者针对这两个哈希使用 Claude Code 本地 `code-review` skill。调用写明基线与目标。不使用 `--comment`，不使用 `--fix`。前者会向 PR 写评论，后者会改工作区。
3. 审查者用 `git diff --name-only <基线> <目标>` 核对 skill 覆盖的路径。未出现在审查结果中的路径，在同一条记录里补审，并写明补审范围。补审只读。
4. 发现只分三类：阻塞合入、阻塞启用、后续跟踪。每条写复现方式、`文件:行号` 和影响。模块测试不作为真实生成、读档或资源解析的证据。
5. 原作者在原分支修复，并提交能复现该问题的回归。回归使用临时文件或现有集成测试。
6. 另一名非作者复核修复提交。复核记录写入本表之前，原项保持待结果。
7. 集成者只合入已授权哈希。合入后再跑集成、打包和全量检查。工具链校验、签名、沙箱和本机权限失败单列，不写入功能结论。

## 记录

回填来自已结束的 Claude Code 内置 `code-review`。下列新行没有附带文件行号，只记录返回的现象、分类和后续动作。

| 编号 | 基线 | 目标 | 记录 | 分类 | 状态 |
| --- | --- | --- | --- | --- | --- |
| #7 手工评审 | `746dd5c` | `yy/bridge` `78fb527` | 审查者为 #7，作者为 #5。只读对照 `git show 78fb527` 与当时 `yy/macos` 的 `GenerateInternal`。网页发送仍由 `generateFromChatInput` 读 `#send_textarea` 后调用 `Generate`，没有生产代码调用 `createProvidedNormalSend`。命令阶段在 `GENERATION_STARTED` 之后读取，斜杠命令仍以 `clearChatInput: true` 进入 `executeSlashCommandsOnChatInput`。用户消息阶段在 `GENERATION_AFTER_COMMANDS` 和 `pingServer` 之后再次读取并清空。`tests/normal-send-input.test.mjs` 只导入 `normal-send-input.js`。三条意见：`readNormalSendInput` 在 symbol 缺失时返回空，结构化克隆会退回网页草稿，当时 `docs/yyTavern/generation.md` 写成拒绝；已捕获文本不拒绝 `continue`，非空文本仍进入 `sendMessageAsUser`；`src/script.js` 群聊分支里的第二次拒绝在入口检查之后不可达。 | 后续跟踪 | 已记录。独立审查见 #12 |
| #5 修复 | `78fb527` | `99f73dc` | 提交说明：已捕获文本只接受 `normal`；删除群聊分支中不可达的重复拒绝；文档改为写明克隆 options 会退回草稿。网页空输入 `continue` 保持原路径。该提交包含在 #12 的实际范围里。 | 未分类 | #12 已返回，见下 |
| #12 | `746dd5c` | `99f73dc` | 实际审查范围为 `746dd5c..99f73dc`。已捕获输入会拿走网页附件。部分斜杠命令回调会清网页草稿。 | 阻塞启用 | #5 修复中。目标不在主树 |
| #3 | `4c89461` | `62bdd55` | `docs/yyTavern/verification.md` 记录实机 stderr：`reader.go:49` 与 `reader.go:50` 在 Effect 中写 signal。`62bdd55` 把查询变化时的清除移到 Watch 的 apply，并增加 `native/reader_test.go`。该文档中的临时二进制 stderr 属于作者侧记录。 | 未分类 | 含在 #13 范围 |
| #13 | `4c89461` | `62bdd55` | 聚焦改动未发现新阻塞。`TestSnapshot`、`TestReader`、`TestReaderSearchScroll` 通过。初次目录失败没有重试。 | 后续跟踪 | 目录失败无重试，#3 正在修 |
| #8 内存限制 | `620375d` | `8635458` | zTXt 与压缩 iTXt 的解压结果超过 32 MiB 时停止读取；缩略图先看文件大小和 IHDR，超过 32 MiB 或单边 4096 像素时保留角色元数据并显示原因。该提交包含在 #14 的实际范围里。 | 未分类 | 见 #14 |
| #14 | `746dd5c` | `8635458` | 实际审查范围为 `746dd5c..8635458`。五项：预设漏三字段；首个 ccv3；ASCII 大小写；Vertex 模型回退；世界书重复 UID 丢行。#8 的修复为 `1c413f7`、`34cc118`。#14 只读复核这两笔增量，native 全测通过。 | 已复核 | 准合入 `34cc118`（含 `1c413f7`）。该哈希已在主树 |
| #15 导航与插件页 | `746dd5c` | `0654889` | 导航无回归。插件有三项：global 目录漏扫；hooks 类型；打开门闩与错误。 | 未分类 | 导航无回归。插件三项 #6 待修。`0654889` 已在主树 |
| #15 脚本增量 | `ec3908b` | `671e0ca` | 配置截断时文档与实现不一致。Codex 决定：整份 JSON 语法损坏视为不可用；合法对象中个别键类型错误按字段隔离。 | 未分类 | 待补文档回归。目标不在主树 |

环境失败目前无独立审查条目。`verification.md` 里未签名 `.app` 的 `sandbox_extension_issue_file_to_process failed` 留在该文档，不计入上表的功能状态。

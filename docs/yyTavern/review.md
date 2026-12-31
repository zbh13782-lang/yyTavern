# 本地审查

本文记录 2026-12-31 的审查流程和已派发项。审查在本机完成。不推送，不开 PR。自测、作者修复和独立审查分成三列记录。独立审查没有结果时，状态写「待结果」。

主树 `yy/macos` 当前为 `5ba783c`。`yy/bridge` 尖端为 `99f73dc`，不在主树。`yy/library` 尖端为 `8635458`，不在主树。`4c89461` 与 `62bdd55` 已在主树。

## 流程

1. 实现者先自测并提交。报告写明基线、目标哈希、命令和输出。哈希在独立审查开始后不再改写；需要修复时另交新哈希。
2. 非作者针对这两个哈希使用 Claude Code 本地 `code-review` skill。调用写明基线与目标。不使用 `--comment`，不使用 `--fix`。前者会向 PR 写评论，后者会改工作区。
3. 审查者用 `git diff --name-only <基线> <目标>` 核对 skill 覆盖的路径。未出现在审查结果中的路径，在同一条记录里补审，并写明补审范围。补审只读。
4. 发现只分三类：阻塞合入、阻塞启用、后续跟踪。每条写复现方式、`文件:行号` 和影响。模块测试不作为真实生成、读档或资源解析的证据。
5. 原作者在原分支修复，并提交能复现该问题的回归。回归使用临时文件或现有集成测试。
6. 另一名非作者复核修复提交。复核记录写入本表之前，原项保持待结果。
7. 集成者只合入已授权哈希。合入后再跑集成、打包和全量检查。工具链校验、签名、沙箱和本机权限失败单列，不写入功能结论。

## 记录

| 编号 | 基线 | 目标 | 记录 | 分类 | 状态 |
| --- | --- | --- | --- | --- | --- |
| #5 手工评审 | `746dd5c` | `yy/bridge` `78fb527` | 只读对照 `git show 78fb527` 与当时 `yy/macos` 的 `GenerateInternal`。网页发送仍由 `generateFromChatInput` 读 `#send_textarea` 后调用 `Generate`，没有生产代码调用 `createProvidedNormalSend`。命令阶段在 `GENERATION_STARTED` 之后读取，斜杠命令仍以 `clearChatInput: true` 进入 `executeSlashCommandsOnChatInput`。用户消息阶段在 `GENERATION_AFTER_COMMANDS` 和 `pingServer` 之后再次读取并清空。`tests/normal-send-input.test.mjs` 只导入 `normal-send-input.js`。三条意见：`readNormalSendInput` 在 symbol 缺失时返回空，结构化克隆会退回网页草稿，当时 `docs/yyTavern/generation.md` 写成拒绝；已捕获文本不拒绝 `continue`，非空文本仍进入 `sendMessageAsUser`；`src/script.js` 群聊分支里的第二次拒绝在入口检查之后不可达。 | 后续跟踪 | 已记录。此条是手工评审，不是独立审查 |
| #5 修复 | `78fb527` | `99f73dc` | 提交说明：已捕获文本只接受 `normal`；删除群聊分支中不可达的重复拒绝；文档改为写明克隆 options 会退回草稿。网页空输入 `continue` 保持原路径。改动文件为 `src/script.js`、`src/scripts/tauri/generation/normal-send-input.js`、`tests/normal-send-input.test.mjs`、`docs/yyTavern/generation.md`。 | 未分类 | 待 #12 |
| #12 | `78fb527` | `yy/bridge` `99f73dc` | 非作者独立审查该提交。 | 未分类 | 待结果 |
| #3 | `4c89461` | `62bdd55` | `docs/yyTavern/verification.md` 记录实机 stderr：`reader.go:49` 与 `reader.go:50` 在 Effect 中写 signal。`62bdd55` 把查询变化时的清除移到 Watch 的 apply，并增加 `native/reader_test.go`。该文档中的临时二进制 stderr 属于作者侧记录。 | 未分类 | 待 #13 |
| #13 | `4c89461` | `62bdd55` | 读档范围的非作者独立审查。`git diff --name-only 4c89461 62bdd55` 除 `native/reader.go`、`native/reader_test.go` 外，还含导航、资源、插件和文档。覆盖核对使用这份完整路径列表。 | 未分类 | 待结果 |
| #8 | `620375d` | `yy/library` `8635458` | 作者提交两项内存限制：zTXt 与压缩 iTXt 的解压结果超过 32 MiB 时停止读取；缩略图先看文件大小和 IHDR，超过 32 MiB 或单边 4096 像素时保留角色元数据并显示原因。改动文件为 `native/resources.go`、`native/resources_ui.go`、`native/resources_test.go`、`docs/yyTavern/resources.md`。 | 未分类 | 待 #14 |
| #14 | `620375d` | `8635458` | 资源提交的非作者独立审查。 | 未分类 | 待结果 |
| 导航 | 派发时确定 | 派发时确定 | 另派。本表没有审查结果。 | 未分类 | 待结果 |
| 插件脚本 | 派发时确定 | 派发时确定 | 另派。本表没有审查结果。 | 未分类 | 待结果 |

环境失败目前无独立审查条目。`verification.md` 里未签名 `.app` 的 `sandbox_extension_issue_file_to_process failed` 留在该文档，不计入上表的功能状态。

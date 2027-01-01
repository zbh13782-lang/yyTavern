# v2 动作

日期：2027-01-01。本树从 `80c396b` 分出，只做 `--tt-stdio-v2`。帧与判定以主树 `8fb09117` 的 `docs/yyTavern/protocol-v2.md` 为准；v1 帧、序号与启动参数保持不变。

## 启动

`--tt-stdio` 仍是 v1，走原有 `serve`、界面与测试。`--tt-stdio-v2` 单独出现时进入 v2；两个参数同时出现，或其中任一与 `-data` 同现，以「未知参数」退出，不读标准输入与用户目录，不启动 `yy-history`。标准输出只写协议帧，标准错误只写 `yy-stdio: ` 加原因，不含消息正文。

## 握手

一次连接固定为 `hello`、`ready`、`subscribe`，`v` 为 2。`ready` 只允许 `v`、`type`、`capabilities`，能力数组必须逐项等于 `["openExtensions","send","stop"]`；缺字段为「帧无效」，缺项、多项、重排或类型不符为「能力不符」，未知字段为「未知字段」，均关闭连接。v1 与 v2 不混用；错误方向、未知类型、非对象帧按协议关闭。

快照与结束帧沿用 v1 结构（`v` 为 2）。子进程先同步把快照应用到界面状态，再写出 `ack`；`ack` 写完前不发送任何动作。成功或失败帧不占序号，也不产生 `ack`。

## 控件与动作

界面只在 v2、当前有已显示快照时画出「扩展面板」「消息」输入框、「发送」「停止」；「取消」与 v1 一样按点击时的 `handle`、`epoch` 写出，不要求修订。动作与取消共用最后一次尚未送出的点击，新点击替换旧点击，不清空草稿。动作帧不携带 `target`、路径、选择器或脚本。

- `openExtensions`、`send`、`stop` 仅在连接 v2、订阅活动、`ack` 已写完，且点击携带的 `handle`、`epoch`、`revision` 等于当前已回执快照时写出；否则不写帧，界面记 `identity`。
- `openExtensions` 在途时再次点击不写帧，界面记 `duplicate`。
- `send` 的请求号按 `req-1`、`req-2` 单调十进制分配，只在帧真正写出时占用；`text` 为点击当时草稿原文。`trim` 后为空或群目标记 `unavailable`，`trim` 后以 `/` 开头记 `command`；前一笔 `send` 尚未核销时不再写新帧，界面记 `duplicate`。Go 等待结果期间不发同类动作。
- `stop` 只带该页当前已接受的角色目标 `generation`；无已接受代次或未携带代次、群目标记 `unavailable`，与当前代次不符记 `generation`，在途、已停止记 `duplicate`，被拒绝为 `generation` 的当代次不再发送停止。旧代次的停止结果晚于新发送接受到达时，只核销在途状态，不改新代次的停止状态。
- `cancel` 仍只在活动订阅、尚未写过 `cancel`、身份仍一致时写出；`cancelled` 或 `closed` 后不再订阅。

## 草稿

草稿按 `target` 的 `kind`、`id`、`chatId` 分开保存。切换会话或订阅结束不把上一页草稿写入下一页；下一次进入该目标时恢复自己的草稿。同一目标后续快照不改写输入框。

仅首次核销当前活动订阅内同号 `send` 的 `accepted`，且界面当前草稿仍等于发出时的原文、目标键与发送时的编辑版本，才清空草稿。每次用户编辑递增该目标的草稿版本，发送动作记录点击时的版本；发送后重新编辑再改回相同文字时版本不同，旧回执不会清空。`rejected`、只写完请求、身份变化、切换会话后的旧结果、断开连接都保留草稿。`openExtensions` 与 `stop` 不改草稿。

## 结果、重放与有界记录

`result` 只在活动订阅内，或 `end.reason` 为 `changed` 之后、下一帧快照之前接受；必须精确匹配动作与终态字段：`openExtensions` 无请求号；`send` 带 `clientRequestId` 与 `reason`/`generation`；`stop` 带 `generation` 与可选 `reason`。`phaseReady`、`cancelled`/`closed` 后、未知请求或字段不符都按「帧无效」关闭。

- 已核销的发送只保留有界的最近 64 项完成记录（仅请求号与终态，不保存正文，在途请求单独持有且不被挤出）。同一活动订阅收到匹配的完整重放时幂等忽略，不改变草稿、当前代次或新请求；相同请求号但字段矛盾时关闭连接。
- 订阅 `changed` 时保存旧在途动作到陈旧集合；在下一帧快照前到达的匹配旧结果核销并丢弃，不清草稿、不改变新代次；下一帧快照、`cancelled`、`closed` 后陈旧记录清空。
- `stop` 成功接受后同代次重放 `accepted` 幂等忽略，不再触发停止；存在新接受代次时旧代次停止记录释放。

## 父进程仍要做的事

- 仅用 `--yy-native-reader-v2` 启动 `--tt-stdio-v2`；`--yy-native-reader` 仍只启动 v1。
- `yy_v2_bind({toPage})` 只绑定 `main`；`yy_v2_present({actionId})` 与 `yy_v2_result({result})` 只走内部命令，重载或离开会话后旧绑定与旧回执失效。
- 宿主为 `clientRequestId` 保留高水位与最近 64 项；已淘汰号码的重复请求拒绝为 `unavailable`，严禁再次执行。结果、日志不记录 `text`。
- 页面复核 `target` 后执行 `openExtensions`、`createProvidedNormalSend` 与 `Generate('normal')`、`stopGeneration`；完成动作后按协议写 `result`。

## 测试

`native/live_controls_ui_test.go` 用真实 `os.Pipe` 与 `ui.NewTester` 无窗覆盖：

- 原有 v2 界面流程：扩展面板拒绝、发送草稿版本保护、停止拒绝、新请求号、接受后清草稿、取消与 `end.cancelled`。等待检查点推进到新界面状态，不依赖上一条 `accepted` 状态。
- 草稿版本保护与 `req-1`/`req-2`/`req-3` 递增、已核销结果相同重放幂等、矛盾重放关闭且标准错误不含正文；发送后重新编辑再改回相同文字时旧 `accepted` 不清草稿，下一次发送仍按新版本清空。
- 切换会话草稿隔离、`changed` 后旧 `accepted` 结果不清草稿、返回原目标恢复草稿、取消后隐藏控件。
- 真实管道下界面应用阻塞时不得先写 `ack`，应用完成后再写 `ack`。
- 错误能力握手拒绝；本地 `command`/`unavailable`/`duplicate`、停止在途与成功重放、群目标发送拒绝、新代次替换停止归属。

验证命令（仅本工作树）：

```bash
cd native && GOSUMDB=sum.golang.org go vet ./... && GOSUMDB=sum.golang.org go test -count=1 ./...
```

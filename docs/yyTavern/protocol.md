# 原生只读协议 v1

本文是主树 `yy/macos` 上 Rust #18、Go #19、JS #20 的协作约定。基线为 `8e40905`（`docs/yyTavern/transport.md`）。整理时该提交已是 `HEAD` 的祖先，其后的文档提交不改本协议。

第一期是受限只读链路，默认关闭。协议版本固定为 v1。先完成真实互通，再考虑写入。本文件不增加字段、帧类型或传输方式。`transport.md` 里的增量帧和其他更宽候选不进入 v1。

## 1. 开关与进程

`yy_native_reader_enabled()` 返回布尔值。TT 宿主只有在进程启动参数中带有显式 `--yy-native-reader` 时该函数为 `true`，并才启动子程序。为 `false` 时不创建子进程，页面侧没有原生订阅。

子程序是宿主可执行文件同目录下的固定文件 `yyTavern`，参数只有 `--tt-stdio`。宿主不接受调用方传入的程序路径，也不接受替换文件名。

方向：

| 角色 | 进程 | 管道 |
| --- | --- | --- |
| 父 | TT Rust 宿主 | 写子进程 stdin，读子进程 stdout |
| 子 | `yyTavern --tt-stdio` | 写自己的 stdout，读自己的 stdin |

帧只走上述两条管道。不监听端口。不把本协议放到 `window.__TAURITAVERN__.api`。stderr 不承载帧。

## 2. 帧格式与上限

编码为 UTF-8 NDJSON。一个帧是一行，以 LF（`U+000A`）结束。单行上限为 8 MiB，即该行 UTF-8 字节长度含结尾 LF 不超过 8388608。

每一帧是一个 JSON 对象，必有数字字段 `v` 和字符串字段 `type`。`v` 只能是 `1`。`target` 与 `rows` 是这两个名字下的值，不再套一层信封。键的书写顺序无协议意义。示例写成紧凑单行，便于对照字节。

整数范围：

| 名称 | 范围 |
| --- | --- |
| 正安全整数 | `epoch`、`revision`、`seq` 以及 `end.seq`：闭区间 \[1, 9007199254740991\] |
| 非负整数 | `total`、`rows[].index`：闭区间 \[0, 9007199254740991\] |

超出上表、或 JSON 数字带小数部分，都算越界。

## 3. 类型与方向

| `type` | 方向 | `v` 与 `type` 之外的字段 |
| --- | --- | --- |
| `hello` | 子 → 父 | 无 |
| `ready` | 父 → 子 | 无 |
| `subscribe` | 子 → 父 | 无 |
| `snapshot` | 父 → 子 | `handle`、`epoch`、`revision`、`seq`、`target`、`total`、`rows` |
| `ack` | 子 → 父 | `handle`、`epoch`、`seq` |
| `cancel` | 子 → 父 | `handle`、`epoch` |
| `end` | 父 → 子 | `handle`、`epoch`、`seq`、`reason` |

反方向发送上表中的类型，算错误方向。`type` 不在上表，算未知类型。

`hello`、`ready`、`subscribe` 不得带额外字段。其余类型必须带齐上表字段，且不得缺少其中任何一项。帧对象、`target`、`rows` 元素和投影对象上，凡未在本文声明的字段都拒绝。

## 4. 字段

`handle` 是父生成的非空字符串。子在 `ack` 与 `cancel` 中原样带回。父在同一会话的 `snapshot` 与 `end` 上使用它发给子进程的那个值。

`epoch`、`revision`、`seq` 都是正安全整数。`seq` 在每一次 `subscribe` 之后从 1 连续递增，该次订阅内不跳号、不回退。同一目标上的后续 `snapshot` 保持同一个 `epoch`。每次实际写出的替换 `snapshot`，其 `revision` 严格大于同一 `epoch` 上一次写出的 `revision`。

`target` 是对象 `{kind, id, chatId}`：

- `kind` 只能是 `character` 或 `group`。
- `id` 与 `chatId` 是非空字符串。
- 三者都不携带文件路径、URL 或程序路径。字符串中出现 `/`、`\`，或以盘符、`~` 表示路径，算越界。

`total` 是非负整数，表示该聊天的消息条数。`rows` 是数组，只放最近的尾部窗口，长度等于 `min(total, 50)`。`total` 为 0 时 `rows` 为 `[]`。长度不符或 `total` 小于 `rows` 长度算越界。窗口内每条都已经格式化成静态文本。

`rows` 的元素为对象 `{index, author, text, role, rich}`：

- `index` 是从 0 计数的整场聊天绝对下标，从 `total - rows.length` 连续到 `total - 1`。相邻元素相差 1。
- `author` 与 `text` 是字符串，允许空串。
- `role` 只能是 `user`、`assistant` 或 `system`。
- `rich` 是布尔值。`true` 表示交互内容留在 TT。`text` 只放静态文本，任何 `rich` 都不传脚本。

更新使用同形的完整窗口 `snapshot` 替换，不另设增量帧。

`reason` 只能是 `changed`、`cancelled` 或 `closed`。字面对应：

| `reason` | 含义 |
| --- | --- |
| `changed` | 当前订阅的目标已变。子清空界面后自动再发 `subscribe` |
| `cancelled` | 子已主动发 `cancel`。父用该 `handle` 与 `epoch` 回 `end`。子不自动再订阅 |
| `closed` | 页面离开会话。父结束当前会话。子清空界面后不自动再订阅 |

## 5. 合法完整帧

下列每行都含结尾 LF。内容是合成标识，不是聊天记录。

握手：

```json
{"v":1,"type":"hello"}
{"v":1,"type":"ready"}
{"v":1,"type":"subscribe"}
```

角色聊天的一帧 `snapshot`，以及子对它的 `ack`：

```json
{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色甲","chatId":"会话甲"},"total":2,"rows":[{"index":0,"author":"甲","text":"上一句","role":"user","rich":false},{"index":1,"author":"乙","text":"下一句","role":"assistant","rich":true}]}
{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":1}
```

群聊目标使用同一 `snapshot` 形状，`kind` 为 `group`：

```json
{"v":1,"type":"snapshot","handle":"h-2","epoch":2,"revision":1,"seq":1,"target":{"kind":"group","id":"群组甲","chatId":"群会话甲"},"total":1,"rows":[{"index":0,"author":"丙","text":"一句","role":"system","rich":false}]}
```

`total` 为 0 时 `rows` 为空数组：

```json
{"v":1,"type":"snapshot","handle":"h-0","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色空","chatId":"空会话"},"total":0,"rows":[]}
```

`total` 为 52 时，`rows` 长度必须为 50，`index` 从 2 连续到 51。元素字段与角色帧相同。

子主动 `cancel` 后，父结束该会话。该订阅已写出的 `snapshot.seq` 为 1，所以 `end.seq` 为 2。此后子不自动再 `subscribe`。

```json
{"v":1,"type":"cancel","handle":"h-1","epoch":1}
{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"cancelled"}
```

`reason` 为 `changed` 或 `closed` 时，`end.seq` 仍是最后一帧已写出 `snapshot.seq` 加 1，其余字段与上面的 `end` 相同。首个 `snapshot` 之前尚无 `handle` 时不发 `end`。

## 6. 时序、在途与合并

一条连接上的开头顺序固定为：子 `hello`，父 `ready`，子 `subscribe`。未按这个顺序出现的帧按非法帧处理。`hello` 与 `ready` 属于这一次进程连接，不在每次 `subscribe` 时重复。

`subscribe` 不携带目标。父只在持有页面投影时写出 `snapshot`。子收到 `snapshot` 后回 `ack`，`handle`、`epoch`、`seq` 与该帧一致。

同一时刻只有一帧 `snapshot` 在途。父在收到与该帧一致的 `ack` 之前不写下一帧 `snapshot`。等待期间，同一会话新来的投影合并成一条待发的完整窗口，不按到达次数各写一帧。会话以父已经分配的 `handle` 与 `epoch` 标识。只有实际写出的 `snapshot` 占用 `seq` 与 `revision`。

子在发送新的 `subscribe` 之前清空本地旧会话和界面。当前订阅尚未结束时又发 `subscribe`，按非法帧处理。父写出 `end` 后不再对该 `handle` 写 `snapshot`。已发 `end` 的旧 `handle` 上迟到的 `ack` 与 `cancel` 幂等忽略，不影响新会话。子收到 `end` 或连接关闭后清空界面。只有 `reason` 为 `changed` 时，子自动再 `subscribe`。主动 `cancel` 以及 `closed` 都不自动再订阅。

## 7. 拒绝、关闭与清空

任一端遇到下列情况，关闭本连接的管道，并清空本连接上的句柄、序号、在途快照和待发合并：

- 未知类型
- 越界，包括超过 8 MiB、整数超出第 2 节、`rows` 长度不是 `min(total, 50)`、`target` 含路径
- 错误方向
- 非法 UTF-8
- 非完整行：连接在 LF 之前结束，或一帧未写完
- 缺字段、未声明字段、字段类型不符、`v` 不是 `1`、枚举值不在第 3 与第 4 节
- 当前在途 `snapshot` 的 `ack` 与该帧的 `handle`、`epoch`、`seq` 不一致

已发 `end` 的旧 `handle` 上迟到的 `ack` 与 `cancel` 不进入上表，幂等忽略。不解析半行。清空协议状态只作用于本连接，不写聊天文件；子同时清空界面。管道断开与非法帧使用同一关闭结果。断开时如果已经写不出 `end`，双方仍各自清空，不再补帧。首个 `snapshot` 之前尚无 `handle` 时不补发 `end`。

## 8. 页面上报

页面通过私有 Tauri 命令 `yy_publish_projection({projection})` 把投影交给 Rust。该命令不进入 `window.__TAURITAVERN__.api`。页面不传 `handle`、`epoch`、`revision`、`seq` 或子程序路径。这些元数据由 Rust 分配。

`yy_native_reader_enabled()` 为 `false` 时，该命令返回 `false`，不启动进程。启用且投影接收成功时返回 `true`。投影含未声明字段或越界时拒绝，不写帧，命令不返回 `true`。

`projection` 为 `null` 表示离开会话。已经写出过带 `handle` 的 `snapshot` 时，Rust 写 `reason` 为 `closed` 的 `end`，其 `seq` 为最后一帧 `snapshot.seq` 加 1。首个 `snapshot` 之前尚无 `handle` 时不发 `end`。`projection` 非 `null` 时为 `{target, total, rows}`，字段约束与第 4 节相同。Rust 把这一投影写成 `snapshot` 或并入同会话待发窗口。

## 9. 责任交接

| 线程 | 范围 |
| --- | --- |
| Rust #18 | `yy_native_reader_enabled()`、`--yy-native-reader` 开关、同目录固定 `yyTavern --tt-stdio`、stdin/stdout 帧、8 MiB 与第 7 节的拒绝关闭、未声明字段、`handle` / `epoch` / `revision` / `seq`、`end.seq`、尚无 `handle` 时不发 `end`、旧 `handle` 迟到 `ack` / `cancel` 幂等忽略、单笔在途与同会话合并、`yy_publish_projection` 的布尔返回值 |
| Go #19 | `--tt-stdio` 下的 `hello`、`subscribe`、`ack`、`cancel`，按绝对 `index` 渲染静态 `text`，收到 `end` 或连接关闭后清空界面，只有 `changed` 自动再 `subscribe`，主动 `cancel` 不自动重订阅 |
| JS #20 | 按 `min(total, 50)` 取尾部窗口，`index` 用整场绝对下标，组成 `{target, total, rows}`，设置 `rich`，不把脚本放进 `text`，离开会话时上报 `null`。不分配句柄或序号，不添加未声明字段 |

三方都先对照第 5 节的完整帧实现读写。发现帧不互通时改实现或回到本文，不在各自仓库里另定一种帧。Go 不写聊天。JS 不把投影交给公开宿主 API。Rust 不接受外部程序路径。

## 10. 端到端验收

验收使用合成投影，不读取用户聊天、密钥或脚本。通过条件：

1. 宿主不带 `--yy-native-reader` 时，`yy_native_reader_enabled()` 为 `false`，`yy_publish_projection` 返回 `false`，不启动 `yyTavern`。
2. 带上该参数时该函数为 `true`。子进程是同目录的 `yyTavern`，参数只有 `--tt-stdio`。传入其他程序路径不会被启动。启用且投影接收成功时命令返回 `true`。
3. 子写出第 5 节的 `hello`，父回 `ready`，子再写 `subscribe`。父没有投影时不写 `snapshot`。
4. 页上报角色投影后，父写出的 `snapshot` 含父分配的 `handle`、`epoch`、`revision`、`seq`，以及原样的 `target`、`total`、`rows`。`seq` 从 1 起。`index` 从 `total - rows.length` 连续到 `total - 1`。子回对应 `ack`。
5. 群聊投影的 `kind` 为 `group`，其余形状与角色帧相同。
6. `rows` 长度等于 `min(total, 50)`，`text` 为静态文本。`total` 为 0 时 `rows` 为 `[]`。`total` 为 52 时长度 50，`index` 从 2 连续到 51。`rich` 为 `true` 的元素里仍然没有脚本。
7. 上一帧 `ack` 未到时连续两次上报同一会话，父只再写出一帧完整窗口。该帧 `revision` 比上一帧大，`seq` 比上一帧大 1，`epoch` 不变。
8. 已有 `handle` 时上报 `null`，父写 `reason` 为 `closed` 的 `end`，`seq` 为最后一帧 `snapshot.seq` 加 1，子清空界面。尚无 `handle` 时不发 `end`。
9. 目标变化时父写 `reason` 为 `changed` 的 `end`。子清空界面后自动 `subscribe`。
10. 子写 `cancel` 后父写 `reason` 为 `cancelled` 的 `end`，子不自动再订阅。此后该旧 `handle` 上的 `ack` 与 `cancel` 被幂等忽略，新会话不受影响。
11. 未知类型、未声明字段、越界、错误方向、非法 UTF-8、非完整行、当前在途 `ack` 错配，都使该连接关闭并清空协议状态和界面。聊天文件保持不动。
12. 全程没有监听端口，`target` 不含路径。

## 11. 已决

1. `index` 是从 0 计数的整场聊天绝对下标。`rows` 长度是 `min(total, 50)`，下标从 `total - rows.length` 连续到 `total - 1`。`total` 为 0 时 `rows` 为 `[]`。
2. `end.seq` 是最后一帧已写出 `snapshot.seq` 加 1。首个 `snapshot` 之前尚无 `handle` 时不发 `end`。
3. 已发 `end` 的旧 `handle` 上迟到的 `ack` 与 `cancel` 幂等忽略，不影响新会话。
4. 所有对象上未声明的字段都拒绝。
5. `yy_native_reader_enabled()` 返回布尔值。`yy_publish_projection` 未启用时返回 `false` 且不启动进程；启用且接收成功时返回 `true`。
6. 关闭后清空 UI。主动 `cancel` 不自动重新订阅。只有 `changed` 才自动重新订阅。

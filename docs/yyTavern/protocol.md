# 原生只读协议 v1

本文是主树 `yy/macos` 上 Rust #18、Go #19、JS #20 的协作约定。基线为 `8e40905`（`docs/yyTavern/transport.md`）。整理时该提交已是 `HEAD` 的祖先，其后的文档提交不改本协议。

第一期是受限只读链路，默认关闭。协议版本固定为 v1。先完成真实互通，再考虑写入。本文件不增加字段、帧类型或传输方式。`transport.md` 里的增量帧和其他更宽候选不进入 v1。

## 1. 开关与进程

TT 宿主只有在进程启动参数中带有显式 `--yy-native-reader` 时才启动子程序。未带该参数时不创建子进程，页面侧没有原生订阅。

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

`hello`、`ready`、`subscribe` 不得带额外字段。其余类型必须带齐上表字段，且不得缺少其中任何一项。

## 4. 字段

`handle` 是父生成的非空字符串。子在 `ack` 与 `cancel` 中原样带回。父在同一会话的 `snapshot` 与 `end` 上使用它发给子进程的那个值。

`epoch`、`revision`、`seq` 都是正安全整数。`seq` 在每一次 `subscribe` 之后从 1 连续递增，该次订阅内不跳号、不回退。同一目标上的后续 `snapshot` 保持同一个 `epoch`。每次实际写出的替换 `snapshot`，其 `revision` 严格大于同一 `epoch` 上一次写出的 `revision`。

`target` 是对象 `{kind, id, chatId}`：

- `kind` 只能是 `character` 或 `group`。
- `id` 与 `chatId` 是非空字符串。
- 三者都不携带文件路径、URL 或程序路径。字符串中出现 `/`、`\`，或以盘符、`~` 表示路径，算越界。

`total` 是非负整数，表示该聊天的消息条数。`rows` 是数组，首版只放最近的尾部窗口，长度不超过 50。`total` 小于 `rows` 长度算越界。窗口内每条都已经格式化成静态文本。

`rows` 的元素为对象 `{index, author, text, role, rich}`：

- `index` 从 0 连续。相邻元素的 `index` 相差 1。
- `author` 与 `text` 是字符串，允许空串。
- `role` 只能是 `user`、`assistant` 或 `system`。
- `rich` 是布尔值。`true` 表示交互内容留在 TT。`text` 只放静态文本，任何 `rich` 都不传脚本。

更新使用同形的完整窗口 `snapshot` 替换，不另设增量帧。

`reason` 只能是 `changed`、`cancelled` 或 `closed`。字面对应：

| `reason` | 含义 |
| --- | --- |
| `changed` | 当前订阅的目标已变。子先清空旧会话，再发下一次 `subscribe` |
| `cancelled` | 子已发 `cancel`。父用该 `handle` 与 `epoch` 回 `end` |
| `closed` | 页面离开会话。父结束当前会话 |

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

子取消后，父结束该会话。此处 `end.seq` 取 `1`，与该订阅已经出现的 `snapshot.seq` 相同。这只证明 `end.seq` 必填且为正安全整数，不选定第 7 节里的序号口径。

```json
{"v":1,"type":"cancel","handle":"h-1","epoch":1}
{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":1,"reason":"cancelled"}
```

`reason` 为 `changed` 或 `closed` 时，其余字段与上面的 `end` 相同。

## 6. 时序、在途与合并

一条连接上的开头顺序固定为：子 `hello`，父 `ready`，子 `subscribe`。未按这个顺序出现的帧按非法帧处理。`hello` 与 `ready` 属于这一次进程连接，不在每次 `subscribe` 时重复。

`subscribe` 不携带目标。父只在持有页面投影时写出 `snapshot`。子收到 `snapshot` 后回 `ack`，`handle`、`epoch`、`seq` 与该帧一致。

同一时刻只有一帧 `snapshot` 在途。父在收到与该帧一致的 `ack` 之前不写下一帧 `snapshot`。等待期间，同一会话新来的投影合并成一条待发的完整窗口，不按到达次数各写一帧。会话以父已经分配的 `handle` 与 `epoch` 标识。只有实际写出的 `snapshot` 占用 `seq` 与 `revision`。

子在发送新的 `subscribe` 之前清空本地旧会话。当前订阅尚未结束时又发 `subscribe`，按非法帧处理。父写出 `end` 后，该 `handle` 与 `epoch` 不再接收 `ack` 或新的 `snapshot`。`reason` 为 `changed` 时，子清空后再 `subscribe`。`cancelled` 与 `closed` 结束后，子不自动再订阅。

## 7. 拒绝、关闭与清空

任一端遇到下列情况，关闭本连接的管道，并清空本连接上的句柄、序号、在途快照和待发合并：

- 未知类型
- 越界，包括超过 8 MiB、整数超出第 2 节、`rows` 超过 50、`total` 小于 `rows` 长度、`target` 含路径
- 错误方向
- 非法 UTF-8
- 非完整行：连接在 LF 之前结束，或一帧未写完
- 缺字段、字段类型不符、`v` 不是 `1`、枚举值不在第 3 与第 4 节
- `ack` 的 `handle`、`epoch`、`seq` 与在途 `snapshot` 不一致

不解析半行。清空只作用于本连接的协议状态，不写聊天文件。管道断开与非法帧使用同一关闭结果。断开时如果已经写不出 `end`，双方仍各自清空，不再补帧。

## 8. 页面上报

页面通过私有 Tauri 命令 `yy_publish_projection({projection})` 把投影交给 Rust。该命令不进入 `window.__TAURITAVERN__.api`。页面不传 `handle`、`epoch`、`revision`、`seq` 或子程序路径。这些元数据由 Rust 分配。

`projection` 为 `null` 表示离开会话，Rust 按 `reason` `closed` 结束当前会话。否则 `projection` 为 `{target, total, rows}`，字段约束与第 4 节相同。Rust 把这一投影写成 `snapshot` 或并入同会话待发窗口。

## 9. 责任交接

| 线程 | 范围 |
| --- | --- |
| Rust #18 | `--yy-native-reader` 开关、同目录固定 `yyTavern --tt-stdio`、stdin/stdout 帧、8 MiB 与第 7 节的拒绝关闭、`handle` / `epoch` / `revision` / `seq`、单笔在途与同会话合并、`yy_publish_projection`、`end` |
| Go #19 | `--tt-stdio` 下的 `hello`、`subscribe`、`ack`、`cancel`，按 `snapshot` 渲染静态 `text`，收到 `end` 后清空，`changed` 时再 `subscribe`，非法帧或断管时关闭并清空 |
| JS #20 | 取最近至多 50 条已格式化的静态文本组成 `{target, total, rows}`，设置 `rich`，不把脚本放进 `text`，离开会话时上报 `null`。不分配句柄或序号 |

三方都先对照第 5 节的完整帧实现读写。发现帧不互通时改实现或回到本文，不在各自仓库里另定一种帧。Go 不写聊天。JS 不把投影交给公开宿主 API。Rust 不接受外部程序路径。

## 10. 端到端验收

验收使用合成投影，不读取用户聊天、密钥或脚本。通过条件：

1. 宿主不带 `--yy-native-reader` 时不启动 `yyTavern`。
2. 带上该参数时，子进程是同目录的 `yyTavern`，参数只有 `--tt-stdio`。传入其他程序路径不会被启动。
3. 子写出第 5 节的 `hello`，父回 `ready`，子再写 `subscribe`。父没有投影时不写 `snapshot`。
4. 页上报角色投影后，父写出的 `snapshot` 含父分配的 `handle`、`epoch`、`revision`、`seq`，以及原样的 `target`、`total`、`rows`。`seq` 从 1 起。子回对应 `ack`。
5. 群聊投影的 `kind` 为 `group`，其余形状与角色帧相同。
6. `rows` 最多 50 条，`text` 为静态文本。`rich` 为 `true` 的元素里仍然没有脚本。
7. 上一帧 `ack` 未到时连续两次上报同一会话，父只再写出一帧完整窗口。该帧 `revision` 比上一帧大，`seq` 比上一帧大 1，`epoch` 不变。
8. 上报 `null` 后父写 `reason` 为 `closed` 的 `end`，子清空本地会话。
9. 目标变化时父写 `reason` 为 `changed` 的 `end`。子清空后才能再 `subscribe`。
10. 子写 `cancel` 后父写 `reason` 为 `cancelled` 的 `end`，两侧不再沿用该 `handle`。
11. 未知类型、越界、错误方向、非法 UTF-8、非完整行、错配的 `ack`，都使该连接关闭并清空协议状态。聊天文件保持不动。
12. 全程没有监听端口，`target` 不含路径。

## 11. 未决

下列各项本决定没有给出唯一读法。三方在 Codex 写入本文之前不各自选取，也不实现依赖该选择的分支。

1. `total` 大于 `rows` 长度时，`index` 从 0 连续与「这是聊天尾部窗口」不能同时按绝对下标成立。第 5 节的示例把 `total` 限制在不超过 50，使窗口下标和从头开始的下标重合。`total` 大于已发送条数时的 `index` 口径未决。
2. `end.seq` 应等于最后一帧已写出 `snapshot` 的 `seq`，还是该订阅的下一个序号，未决。第 5 节的 `end` 不构成选择。
3. 对象上出现第 3 节未列出的键时如何处理，未决。未知 `type` 已经拒绝。
4. 未启动原生子进程时，`yy_publish_projection` 的返回值未决。第 1 节只规定此时不创建子进程。

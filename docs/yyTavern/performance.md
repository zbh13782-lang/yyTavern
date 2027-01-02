# yyTavern 性能基线与热点分析

本文档记录 `yyTavern`（基于 **TT** `Darkatse/TauriTavern v2.5.0` 与 **MyGo** `egoist/mygo` 原生 UI Metal）的本机只读性能实测基线、TT 原应用长会话瓶颈分析，以及后续同口径对比验证指标。

## 1. 本机只读基线实测

以下数据基于本机单份真实长会话存档（脱敏统计，仅记录体积与耗时指标）通过 Rust 只读助手 `yy-history` 实测获得：

| 指标 | 测量值 | 说明 |
| --- | --- | --- |
| 原始 JSONL 存档体积 | 63.24 MB | 包含完整消息历史、header 与大量 `extra` 扩展元数据 |
| 消息总条数 | 1245 条 | 真实长会话规模 |
| `yy-history` JSON 输出体积 | 9.60 MB | 仅保留展示所需字段（索引、角色、名称、发送时间、正文），裁剪冗余 `extra` 字段，体积缩减约 84.8% |
| 热读端到端耗时 | 约 74 ms | 计入子进程拉起、文件读取、逐行 JSON 解析、`check_unchanged` 校验与 9.60 MB stdout 管道传输 |

**口径说明**：上述 74 ms 为系统页缓存命中条件下，`yy-history` 只读解析路径的独立基线测量，衡量的是数据读取与裁剪转译阶段开销，属于只读助手基线，未包含原生 UI 首帧排版时间，亦非与原 TT 应用完整打开流程的同口径对比结果。

## 2. TT 原应用长会话路径与已知热点

根据 TT `v2.5.0` 源码静态与路径分析，原 WebView 应用在千条级长会话下的主要瓶颈分布在以下四个阶段：

### 2.1 加载与内存驻留

- `getChat`（`src/script.js`）调用 `loadCharacterChatPayload`（`src/scripts/tauri/chat/transport.js`），经 `open_chat_payload_jsonl` 与 `jsonlStreamToPayload`（`src/scripts/tauri/chat/jsonl.js`）将整份 JSONL 全部解析并推进内存数组后，才进入 `printMessages`。
- 虚拟化关闭时仅渲染末尾 `chat_truncation` 条（默认 100）；开启 `chat_virtualization_enabled` 后取消截断，全量消息对象持续驻留 JS 堆内存。

### 2.2 首屏渲染与几何提交

- 虚拟化开启且无 `.welcomePanel` 时，渲染走 `bounded.open`（`bounded-chat-surface.js`）。默认参数为估计行高 200px、overscan 2、视口上限 32 条、贴底阈值 5px、滚动复位 150ms（`virtualization-config.js`）。
- `bounded.open` 先以 `tail` 模式仅投影最后一条并 `scrollToEnd`，随后切换 `normal` 模式，连续触发两次 `commitCurrentGeometry`。
- `materializationCandidates` 会提前准备末尾 33 条消息内容，且 `content-preparation.js` 内部处理器队列为串行执行；`Rendered bounded projection (mounted/total)` 日志落点在两次几何提交与 `contentPreparation.ready` 之后，晚于 `tail` 首次上屏。

### 2.3 滚动与重锚

- 滚动手势期间，`scheduleGeometryCommit` 将 runtime demand 置为 suspended，暂停 DOM 投影提交；手势停稳后才按实测高度提交并重锚。
- 当行高测量失效触发 `commitMeasurementRefresh` 时，会对锚点执行两次强制测量、提交与回锚。
- `jumpToMessage` 要求目标节点必须落入视口内，否则判定为 fault。

### 2.4 流式输出

- `StreamingProcessor.generate` 对每个到达的 token 都会发出 `STREAM_TOKEN_RECEIVED`；DOM 更新通过 `Stopwatch` 按 `streaming_fps`（默认 30 fps）节流，由 `createStreamingMesTextWriter` 写入瞬态块 HTML，流式结束帧再切换为完整 `messageFormatting`。未开启 `scrollLock` 时，每次进度回调均触发 `scrollChatToBottom`。

### 2.5 现有性能套件缺口

TT 现有 `tests/perf/frontend.mjs` 基于 CDP 采集 Layout、forced layout、帧率、DOM 节点数、JS 分配与 host 传输字节，但已有用例仅覆盖中等会话打开（约 42 条）、单条超长消息（末条约 15 万字）及长回复流式（约 320 字分块），尚未包含千条级长会话打开与高速甩动滚动用例。

## 3. 原生只读端当前特征与优化空间

### 3.1 当前实现特征

- **按需虚拟化挂载**：`native/reader.go` 中 `ui.List` 配置 `EstimatedRowHeight(280)`、`Overscan(1)`、`FollowEnd()`。MyGo 内部按 64 行分块维护前缀和高度表，仅实例化视口及两侧各 1 条缓冲行；在 1245 条合成长会话的集成测试 `TestReader` 中，打开后仅挂载末尾可见区间（`#1244` 可见、`#0` 未挂载）。
- **锚点稳定性**：MyGo `ui.List` 以「视口首行锚点 + 行内偏移 + 稳定消息索引 key」维护滚动位置，视口宽度不变时已测行高按块复用，避免无效重排。
- **裁剪传输**：`yy-history` 在 Rust 侧过滤 `extra` 冗余字段，使 63.24 MB 存档在跨进程传输前缩减至 9.60 MB，显著降低 Go 侧 JSON 反序列化与内存占用。

### 3.2 已知瓶颈与后续优化方向

- **全量读取仍随文件线性增长**：当前 `yy-history` 调用 `FileChatRepository::read_transcript` 一次性读取整份 JSONL 并输出全量 `transcript`。对于 63.24 MB 存档热读约 74 ms 已满足交互响应，但面对百兆级或数万条存档时，整表反序列化与全量内存驻留仍会抬高首屏延迟与内存峰值。
- **演进路径**：`tt-adapter-storage-core` 已实现从文件尾倒读的分页接口（`get_chat_payload_tail_lines` / `get_chat_payload_before_lines`），支持按字节偏移游标 `{ offset, size, modified_millis }` 增量拉取并校验文件签名。后续可在不改变存档格式的前提下，将 `yy-history` 或常驻服务升级为「首屏仅取末尾 N 条 + 上滚按需向前翻页」，并在签名失效时回退重取尾部窗口。

## 4. 后续同口径对比验证方案

在接入完整渲染计时与流式链路后，需在同一份测试 JSONL 上分别测量 TT 原应用与 `yyTavern` 原生端。

原生端实测记录见 [verification.md](./verification.md)「实际 Metal 窗口滚动」（真实 180 Hz 窗口，合成 1245 条 / 61.3 MB 存档）：长会话打开的首屏挂载 2 行、读入 280–297 ms、进程内存峰值 333–353 MB；从尾部滚到 20% 位置的 23498 帧里帧间隔 p50 5.56 ms、p95 5.66 ms、> 16.7 ms 的帧 2 个；停稳后锚点 0 行误差，首尾跳转目标都在视口内。TT 原应用一侧尚未同口径测量，流式输出（第 3 项）尚未测，因为原生还没有流式链路。

1. **长会话打开**（≥ 1200 条不定高中文消息，JSONL ≥ 4 MB）
   - 观测指标：解析耗时、尾条首次上屏时间、首屏挂载行数、进程内存峰值。
   - 验收口径：首屏挂载行数 ≤ 33；视口外正文不参与首屏排版；全量数据驻留与视图对象分开记账。
2. **高速滚动与首尾跳转**
   - 观测指标：从尾部快速甩动至约 20% 位置期间的帧间隔 p95、超过 16.7 ms 的掉帧数、停稳后锚点误差；跳转第 0 条再回尾部的目标可视性。
   - 验收口径：停稳后锚点误差 ≤ 1 行；首尾跳转后目标楼层位于视口内。
3. **长文本流式输出**（尾部持续追加约 8000 汉字）
   - 观测指标：token 接收延迟、界面提交频率、未手动上滚时的贴底误差、收尾帧排版一致性。
   - 验收口径：流式期间稳定贴底；收尾帧执行完整 Markdown 排版，与整篇静态解析结果一致。

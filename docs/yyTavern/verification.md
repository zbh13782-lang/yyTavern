# yyTavern 启动与长会话验收

本文记录 2026-12-31 在本机执行的两项验收：已构建 macOS 应用的短时启动，以及 1245 条、约 60MB 合成中文 JSONL 的无窗性能基准。无窗耗时与真实帧率分开陈述。真实帧率本次没有测量。

## 决策

1. 实机启动直接执行已构建的 `native/dist/yyTavern.app/Contents/MacOS/yyTavern`，参数 `-data /tmp/yyTavern.4yMRqLdQ/demo`。验收标准是进程在 3 秒内未被系统回收且未自行退出，并保留 stderr。不枚举窗口、不截图、不使用 Finder 或 AppleScript。
2. 长会话基准放在 `native/benchmark_test.go` 的 `BenchmarkLongSession`。数据由测试在临时目录生成，不读取真实用户存档。路径复用现有 `readHistory`、`reader` 与 `ui.NewTester`。
3. 基准不断言毫秒阈值。`go test` 的 `ns/op` 与 `ReportMetric` 只报告耗时。正确性条件是：Rust 读入结果为 1245 条，无窗首帧能看到 `#1244` 且看不到 `#0`，滚动后 `#1244` 离开挂载。
4. 滚动采样仍为 150 次，与参考测法的样本数一致。单次位移使用 `-1200` DIP，而不是 `-180` DIP。合成文件把约 60MB 分到 1245 条多行正文后，单条高度大于 `150 * 180` DIP，较小位移仍停在末条内部。若 150 次后末条仍在，最多再滚 250 次，额外次数写入日志。

## 环境

| 项 | 值 |
| --- | --- |
| 系统 | Darwin arm64，macOS 27.2.1（26B131） |
| CPU | Apple M5，10 核 |
| 模块工具链 | go 1.27.3 darwin/arm64（`go.mod` 的 `go 1.27.3`） |
| 壳层 `go version` | go1.26.1 darwin/arm64 |
| 基准参数 | `go test -bench BenchmarkLongSession -benchtime=2x -run '^$' -count=1` |

## 实机启动

命令：

```bash
native/dist/yyTavern.app/Contents/MacOS/yyTavern -data /tmp/yyTavern.4yMRqLdQ/demo
```

| 项 | 结果 |
| --- | --- |
| 本次 PID | 9872 |
| 3 秒时进程 | 仍在运行 |
| stdout | 0 字节 |
| stderr | 446 字节，见下方 |
| 结束方式 | 向 PID 9872 发送 SIGKILL，随后该 PID 已不存在 |

stderr 原文：

```text
2026/12/31 18:32:31 mygo: yytavern/reader.go:49 writes a signal while a component's body, a memo or an effect runs, which should only read (write it in an event handler or a Watch's apply, or derive the value with NewMemo)
2026/12/31 18:32:31 mygo: yytavern/reader.go:50 writes a signal while a component's body, a memo or an effect runs, which should only read (write it in an event handler or a Watch's apply, or derive the value with NewMemo)
```

这两行来自 `reader` 里 `Effect` 调用 `reset` 时写入 `status` 与 `focus`。进程没有因此退出。

## 搜索状态写入

### 决策

查询框的值变化时，要清掉已有匹配、当前序号、状态文字和高亮楼层，再接受下一次搜索。「最新」在点击处理函数里做同样的清除，并调用 `ScrollToEnd`。草稿信号由会话路径持有，不进入这条路径。

`ui.Effect` 的跟踪阶段只能读 signal。`reset` 里的 `status.Set` 与 `focus.Set` 因此被记入 stderr。`ui.Watch` 把读取和写入拆开：`compute` 只读 `query`，`apply` 调用原来的 `reset`。`Signal.Set` 在新值与当前值相等时直接返回，首次挂载时对空状态和 `-1` 的写入不会通知订阅者，列表不会因此重建。

查询变化不改变 `library` 里选中的会话或刷新计数，阅读区不应因这次清除而整段重建。

### 回归计划

`native/reader_test.go` 使用临时 JSONL，不读真实存档。覆盖：正文搜索与「下一个」、改查询后状态被清掉、`#楼层`、 「最新」回到末条、滚轮离开末条后再回到末条、切换会话后草稿仍留在原会话。并用 `Tester.OwnedWrites` 确认报告位置不含 `reader.go`。

随后在 `native` 目录执行 `gofmt`、`GOSUMDB=sum.golang.org go vet ./...` 与 `go test -count=1 ./...`。另将当前 `reader.go` 构建到临时目录，旁边放已有 `yy-history`，用临时 JSONL 启动，检查 stderr 不再出现该警告，并只结束本次 PID。不覆盖 `native/dist`。

### 结果

`gofmt -w reader.go reader_test.go` 之后，`go vet ./...` 无输出，`go test -count=1 ./...` 结果为 `ok yytavern 0.998s`。`TestReaderSearchScroll` 与原有 `TestReader` 均在这次运行中通过。

私有二进制路径为 `/tmp/yytavern-reader.ZAUfjR/yyTavern`，由 `go build -trimpath` 生成，未写入 `native/dist`。同目录的 `yy-history` 先记录一次调用，再执行 `src-tauri/target/release/yy-history`。数据目录为 `/tmp/yytavern-demo.84fmQP`，内有合成的角色 JSONL 与群聊 JSONL。

| 项 | 结果 |
| --- | --- |
| 本次 PID | 53907 |
| 3 秒时进程 | 仍在运行 |
| `yy-history` 调用 | 1 次 |
| stdout | 0 字节 |
| stderr | 0 字节 |
| `writes a signal` | 未出现 |
| 结束方式 | 向 PID 53907 发送 SIGKILL，随后该 PID 已不存在 |

另一次把同一二进制放进 `/tmp` 下未签名的 `.app` 后，stderr 出现 `sandbox_extension_issue_file_to_process failed ... Operation not permitted`。该次不作为通过记录。通过记录使用的是临时目录中的可执行文件。

## 无窗基准

`BenchmarkLongSession` 在临时目录生成 `chats/青岚/长会话.jsonl`。文件含 1 行 header 与 1245 条消息，正文为重复的两行中文。实测文件大小 61333818 字节（约 61.3MB）。

计时分段：

- `load`：`yy-history` 读入并完成 JSON 解码，直到 `readHistory` 返回。
- `firstFrame`：`ui.NewTester` 同步布局并画出无窗首帧的耗时，不含读入。
- `scroll median` / `p95` / `max`：随后 150 次 `Scroll(450,350, 0, -1200)` 的分布。`ui.Tester.Scroll` 每次都会触发一帧。

这些数字来自测试宿主里的无窗表面，不是 Metal 上屏帧率，也不能换算成显示器 fps。

`go test` 输出：

```text
goos: darwin
goarch: arm64
pkg: yytavern
cpu: Apple M5
BenchmarkLongSession
    benchmark_test.go:69: env go=go1.27.3 darwin/arm64 cpu=10 file=61333818
    benchmark_test.go:114: n=1245 bytes=61333818 load=302.345042ms firstFrame=61.378209ms scrollMedian=342.25µs p95=434.25µs max=23.554166ms moved=true extra=0 dy=-1200
    benchmark_test.go:69: env go=go1.27.3 darwin/arm64 cpu=10 file=61333818
    benchmark_test.go:114: n=1245 bytes=61333818 load=298.894541ms firstFrame=36.033458ms scrollMedian=336.916µs p95=392.792µs max=17.66075ms moved=true extra=0 dy=-1200
    benchmark_test.go:114: n=1245 bytes=61333818 load=282.33875ms firstFrame=35.649709ms scrollMedian=331.667µs p95=352.583µs max=17.528458ms moved=true extra=0 dy=-1200
BenchmarkLongSession-10    	       2	 476960042 ns/op	        35.84 ms/first-frame	       290.6 ms/read	        17.59 ms/scroll-max	         0.3343 ms/scroll-median	         0.3727 ms/scroll-p95
PASS
ok  	yytavern	2.517s

```

## 会话目录重试

### 决策

`catalog` 对不存在的 `chats` 与 `group chats` 返回空列表。根目录不存在时两条路径都是 NotExist，结果仍是空列表，界面进入「没有找到会话」，侧栏保留「刷新会话」。`WalkDir` 或条目 `Info` 失败时 `catalog` 返回 error。`load` 遇到 error 只调用 `notice`，没有按钮；这次渲染会拆掉侧栏里的「刷新会话」。进程保持运行，目录恢复后没有入口再读。

会话页在 `readSessionCatalog` 里先 `Stat` 根目录。`Stat` 失败，或目标不是目录时，返回带有「读取会话目录失败」的 error。根目录存在时再调用 `catalog`，并把 `WalkDir` 与 `Info` 的 error 用同一句包装。`library` 把结果放进 `catalogView`，交给 `load` 的 error 通道为 nil。`showCatalogError` 显示失败文字和「重试」。

「重试」只把 `workspace.refresh` 加一。`workspace` 创建在 `DynamicOn` 外面，`drafts` 与 `previous` 留在该实例上。这次刷新不重建 `navigate`，不改 `page`、`resourcesReady`、`pluginsReady`。根目录存在且两个会话子目录都不存在时，仍显示原来的空列表和「刷新会话」。

### 回归计划

`TestLibraryCatalogRetry` 通过 `navigate` 打开三页。数据目录一开始不存在，应出现「重试」和「读取会话目录失败」，测试进程不退出。随后在该临时目录写入 `chats/青岚/沿河.jsonl`、两本世界书和一个扩展清单，点击「重试」后应读到这条会话。在草稿中输入「留着」，在资源页选中「乙书」，在插件页点击「打开原版扩展环境」。把 `chats` 改为模式 `000` 后点击「刷新会话」，应再次出现「重试」。`t.Cleanup` 会在删除临时目录前把模式改回 `0755`。恢复权限并再次点击「重试」后，草稿剪贴板仍为「留着」，资源详情仍为「乙书详情」，插件页的拒绝文案仍在。

`TestLongSessionSearchWorst` 使用已有的 `writeLongChineseJSONL`。`readHistory` 返回 1245 条之后，对内存中的消息调用 `findMessages`。每种查询计 5 次，记录最大耗时。未出现的字符串会扫完每条正文。计时不含子进程读入、JSON 解码、列表布局和滚动。该耗时不作为帧率。

### 结果

在 `native` 目录执行 `gofmt -w library.go library_test.go`。`GOSUMDB=sum.golang.org go vet ./...` 无输出。`GOSUMDB=sum.golang.org go test -count=1 -timeout 180s ./...` 结果为 `ok yytavern 0.986s`。工具链为 `go1.27.3 darwin/arm64`。

`TestLibraryCatalogRetry` 在 `go test -count=1 -timeout 180s -v -run 'TestLibraryCatalogRetry|TestLongSessionSearchWorst'` 中通过，耗时 0.05s。目录不存在时出现「重试」；写入真实临时文件并点击后读到会话；`chats` 模式 `000` 时再次出现「重试」；恢复 `0755` 后草稿仍为「留着」，资源详情仍为「乙书详情」，插件拒绝文案仍在。上面的全量 `go test` 也包含该测试。

搜索测量来自上述 `-run` 命令里的 `TestLongSessionSearchWorst`。文件 61333818 字节，1245 条。`readHistory` 返回之后，每种查询调用 `findMessages` 5 次，下表取其中最大的一次。计时不含 `yy-history` 读入、JSON 解码、列表布局和滚动，也不换算成帧率。

| 查询 | 命中 | 5 次中的最大耗时 |
| --- | --- | --- |
| 未出现的正文 | 0 | 24.823791ms |
| 每条都含「河风穿过芦苇」 | 1245 | 87.917µs |
| 只在末条的「第 1244 段」 | 1 | 12.382625ms |
| 楼层 `#1244` | 1 | 417ns |

最差是未出现的正文，24.823791ms。该查询会扫完每条 `Text`。

## 长会话搜索

### 决策

未命中正文的最大耗时为 24.823791ms，调用点在提交处理函数里。这段时间占住当前这一帧。

`#` 后为整数时，提交处理函数直接解析楼层。范围内用该下标滚动，范围外把状态写成「无结果」。这种查询不进入正文扫描，并作废尚未返回的正文扫描。

每个阅读器启动一个 goroutine 扫描正文。提交、「上一个」和「下一个」只把查询字符串和世代号交给它。消息切片在 `readHistory` 之后不再改，worker 持有切片头，查询只传字符串头。一次只保留尚未开始的那次查询。同一查询已经有结果时，翻页在界面线程按原公式移动，不再扫描。结果未返回时，后续翻页按点击顺序排进这次结果，从 `pos=-1` 逐步套用原公式，不合并成一个净步长。

查询变化、「最新」、楼层跳转和阅读器卸载会增加世代或取消 context。worker 每条消息前核对世代和 context，不符就停止。回到界面线程时再核对一次，不符就不改状态文字、高亮和滚动位置。

短会话仍用同一套按钮、楼层跳转和草稿。40 条记录的正文结果在扫描结束后的帧写入。行渲染不改。

### 回归

`TestReaderSearchScroll` 继续使用 40 条临时 JSONL。楼层状态在提交当帧核对。正文的「1 / 40」和「无结果」用帧循环等待，不使用 sleep。查询变化后上一次状态立即消失，重建次数不变。切到「短会话」并抽干已请求的帧后，不出现「1 / 40」。草稿仍留在「沿河」。

`TestSearchTextRejectsStale` 用两条内存消息：世代不一致或 context 已取消时不返回命中；当前世代返回「河风」的下标 0。`TestFindMessagesKeepsFloorAndText` 核对楼层、越界楼层，以及 `#` 后不是整数时仍走正文。

`TestTextScanKeepsLatestJob` 在 worker 启动前提交两个查询，只保留后一个。`TestTextScanStopsWhenCancelled` 在已取消的 context 上提交查询，worker 退出且不提交结果。`TestNextMatchPosAppliesStepsInOrder` 核对先 `-1` 再 `+1` 与把两步合成 `0` 的落点不同。

长记录不进入常规 `go test` 用例。`BenchmarkLongSearchOffThread` 复用 `writeLongChineseJSONL`。`readHistory` 返回 1245 条之后，对未出现的正文调用 `searchText`，`-benchtime=5x` 记录其中最大耗时，并另对 `findMessages` 记 5 次最大耗时。计时不含子进程读入、JSON 解码、列表布局和滚动。随后在已打开的阅读器里对同一查询按 Enter，记录这次 `Key` 的返回耗时，以及返回时「无结果」是否已经出现，再记到状态出现的耗时。

### 结果

在 `native` 目录执行 `gofmt -w reader.go reader_test.go search.go search_test.go`。`GOSUMDB=sum.golang.org go vet ./...` 无输出。`GOSUMDB=sum.golang.org go test -count=1 -timeout 180s ./...` 结果为 `ok yytavern 1.035s`。工具链为 `go1.27.3 darwin/arm64`。

长记录测量命令：

```bash
GOSUMDB=sum.golang.org go test -bench BenchmarkLongSearchOffThread -benchtime=5x -run '^$' -count=1 -timeout 180s -v
```

```text
goos: darwin
goarch: arm64
pkg: yytavern
cpu: Apple M5
BenchmarkLongSearchOffThread
    search_test.go:127: env go=go1.27.3 darwin/arm64 cpu=10 file=61333818
    search_test.go:145: searchText bytes=61333818 messages=1245 max=23.736167ms n=1
    search_test.go:160: findMessages bytes=61333818 messages=1245 rounds=5 max=23.904708ms
    search_test.go:191: submitFrame=14.084µs resultVisibleAtEnter=false untilStatus=25.103584ms tail=true head=false
    search_test.go:127: env go=go1.27.3 darwin/arm64 cpu=10 file=61333818
    search_test.go:145: searchText bytes=61333818 messages=1245 max=24.999875ms n=5
    search_test.go:160: findMessages bytes=61333818 messages=1245 rounds=5 max=24.246167ms
    search_test.go:191: submitFrame=10.25µs resultVisibleAtEnter=false untilStatus=24.387417ms tail=true head=false
BenchmarkLongSearchOffThread-10    	       5	  23629383 ns/op	        25.00 ms/miss-max
PASS
ok  	yytavern	1.413s
```

计次运行是 `n=5` 的那一组。`searchText` 5 次的最大耗时是 24.999875ms，`ns/op` 为 23629383，合平均 23.629383ms。同一次运行在计时结束后对 `findMessages` 再测 5 次，最大 24.246167ms。先前在界面线程测得的 `findMessages` 最大是 24.823791ms。两次都是 1245 条、文件 61333818 字节、未出现的正文、5 次取最大，不含 `yy-history` 读入、JSON 解码、列表布局和滚动，也不换算成帧率。

已打开阅读器后，计次运行里 Enter 的 `Key` 返回耗时 10.25µs，返回时「无结果」尚未出现。该状态在 Enter 之后 24.387417ms 出现。此时末条 `#1244` 仍在，`#0` 不在。扫描仍约 25ms，耗时留在 worker，提交处理函数不再等待它。

函数开头的 `n=1` 是探测运行。那一次 `searchText` 最大 23.736167ms，`findMessages` 最大 23.904708ms，Enter 返回 14.084µs，状态出现于 25.103584ms。上面的对照使用计次运行。

## 消息行接入

### 决策

`reader` 在空会话返回之后调用一次 `newMessageSurface`。工具栏在「最新」旁放 `PlainToggle`。消息列表改为 `Show(messages, focus)`，删除 `reader` 里的行回调。`composer` 继续使用 `reader` 自己的 `markdown.Options`。

搜索 worker 保留。命中保存的是 `messages` 切片下标，`ScrollTo` 接收这个下标。高亮写入该下标上消息的 `Index`，画面楼层号仍是这个 `Index`。「最新」调用 `ScrollToEnd`。

`#` 后的整数按 `message.Index` 查找切片下标。`floorQuery` 的上界用 `math.MaxInt`，只取出整数。本地完整记录里 `Index` 与下标相同，`#3`、`#30` 的落点不变。尾窗里 `Index` 可以大于窗口长度，查找不把楼层号直接当作下标。

### 回归

`TestReaderSearchScroll` 仍用 40 条临时 JSONL，楼层在提交当帧核对，正文用帧循环等待。`TestReaderFloorFollowsMessageIndex` 用 40 条内存消息，`Index` 从 1000 起。`#5` 得到「无结果」，不滚到切片下标 5。`#1002` 滚进视口。正文「沿河标记」在扫描结束后滚到 `#1000`。该用例不读取 60MB 文件。

### 结果

在 `native` 目录执行 `gofmt -w reader.go reader_test.go`。`GOSUMDB=sum.golang.org go vet ./...` 无输出。`GOSUMDB=sum.golang.org go test -count=1 -timeout 180s ./...` 结果为 `ok yytavern 1.069s`。工具链为 `go1.27.3 darwin/arm64`。

长会话命令与原先相同：

```bash
GOSUMDB=sum.golang.org go test -bench BenchmarkLongSession -benchtime=2x -run '^$' -count=1 -timeout 180s -v
```

```text
goos: darwin
goarch: arm64
pkg: yytavern
cpu: Apple M5
BenchmarkLongSession
    benchmark_test.go:69: env go=go1.27.3 darwin/arm64 cpu=10 file=61333818
    benchmark_test.go:114: n=1245 bytes=61333818 load=281.243416ms firstFrame=82.191583ms scrollMedian=171.625µs p95=1.157167ms max=1.699625ms moved=true extra=0 dy=-1200
    benchmark_test.go:69: env go=go1.27.3 darwin/arm64 cpu=10 file=61333818
    benchmark_test.go:114: n=1245 bytes=61333818 load=285.093167ms firstFrame=58.181625ms scrollMedian=170.542µs p95=822.416µs max=1.663791ms moved=true extra=0 dy=-1200
    benchmark_test.go:114: n=1245 bytes=61333818 load=278.923542ms firstFrame=58.188291ms scrollMedian=171.167µs p95=842.792µs max=1.641167ms moved=true extra=0 dy=-1200
BenchmarkLongSession-10    	       2	 377481750 ns/op	        58.18 ms/first-frame	       282.0 ms/read	         1.652 ms/scroll-max	         0.1709 ms/scroll-median	         0.8326 ms/scroll-p95
PASS
ok  	yytavern	1.494s
```

对照使用 `ReportMetric`。文件仍是 61333818 字节、1245 条。读入 282.0 ms，先前 290.6 ms。首帧 58.18 ms，先前 35.84 ms。滚动中位 0.1709 ms，先前 0.3343 ms。p95 0.8326 ms，先前 0.3727 ms。最大 1.652 ms，先前 17.59 ms。末条离开挂载，`extra=0`，位移仍是 `-1200` DIP，采样仍是 150 次。日志第一行是探测运行，首帧 82.191583 ms；计次是后两行。

首帧增加来自分片。另一次 `-benchtime=1x` 的 CPU 采样里，`reader` 调用 `Show`，`messageSurface.parts` 与 `splitSurfaceText` 的累计样本为 50ms，其中 `utf8.DecodeRuneInString` 累计 40ms。该次首帧日志是 87.745167 ms。采样间隔 10ms。这条扫描在 `surface.go`，本轮文件不包括它。滚动最大从 17.59 ms 降到 1.652 ms，挂载行是正文片段。

请 Codex 决策：要不要改 `surface.go`，让整篇分片不占首帧。本轮不改 `surface.go`，也不改基准的位移、样本数和正确性条件。

## 实际 Metal 窗口滚动

### 决策

用临时测量程序打开真实 mygo 窗口（1160×820），内容为 `reader(messages, draft)`，数据为 `writeLongChineseJSONL` 同款合成存档（1245 条，61333818 字节），经 `yy-history` 读入。测量程序是 `native` 包的一份临时副本，加了两个探针：`messageSurface.Show` 处记录列表句柄，`ui.OnFrame` 每帧读 `Frame.Delta`。测完已删除，不在主树。

每一轮：预热 60 帧（只记间隔）→ 150 帧每帧调用 `list.ScrollBy(-1200)` → 停 60 帧看锚点 → `ScrollTo(0)` 30 帧 → `ScrollToEnd()` 30 帧。另有一轮从尾部按 `-1200` DIP/帧一路滚到可见首行 ≤ 20% 位置（23498 帧），以及一轮设 `MYGO_FRAME_STATS=all` 记录每帧工作量。内存取 `/usr/bin/time -l` 的 maximum resident set size。

`Frame.Delta` 是相邻两次帧回调之间的时间。主显示器为 Q27G40E，2560×1440 @ 180 Hz，刷新间隔 5.556 ms；窗口显示在它上面，帧由 Metal 呈现（帧统计里 154/154 帧都是 drawn on the GPU）。

### 结果

**打开**

| 项 | 值 |
| --- | --- |
| `yy-history` 读入（含子进程与 JSON 解码） | 280.5 – 296.5 ms |
| 视图创建到首帧回调 | 3.1 – 5.8 ms |
| 首帧工作量（`MYGO_FRAME_STATS`） | 39.2 ms：layout 16.4、paint 9.8、present 13.0 |
| 首屏挂载行数 | 2（可见 1 行 + overscan 1 行），总行数 7470 |
| 进程内存峰值 | max RSS 333 – 353 MB；peak memory footprint 316 – 322 MB |

**滚动（150 帧 × -1200 DIP/帧）**

| 轮 | p50 | p95 | max | > 16.7 ms | > 8.33 ms |
| --- | --- | --- | --- | --- | --- |
| 1 | 5.56 | 8.01 | 12.90 | 0 | 7 |
| 2 | 5.56 | 5.61 | 11.48 | 0 | 4 |
| 3 | 5.56 | 5.58 | 11.76 | 0 | 2 |
| 4（`MYGO_FRAME_STATS=all`） | 5.56 | 5.83 | 13.00 | 0 | 7 |

p50 正好等于 180 Hz 的刷新间隔，说明每帧都等到了下一次刷新。超过 8.33 ms（1.5 个刷新间隔）的帧，来自新正文片段进入视口时的首次排版：帧统计里每 23–24 帧出现一次 layout 8–11 ms（`22 measured, 6 arranged, 7 shaped`），其余帧 took 中位 0.4 ms、p95 4.3 ms、max 11.8 ms。paint max 4.4 ms，present max 2.8 ms。

**从尾部甩到 20% 位置（23498 帧）**

p50 5.56、p95 5.66、max 42.02 ms；> 16.7 ms 的帧 2 个（帧 1414 为 42.02 ms、帧 18636 为 16.87 ms），> 8.33 ms 的 667 个（2.8%）。全程约 134 秒。

**停稳与跳转**

- 滚动停止后 60 帧，可见行不变（7431 → 7431），锚点误差 0 行。
- `ScrollTo(0)` 后可见行首为 0；`ScrollToEnd()` 后可见行首为 7469（末行）。首尾跳转都落在视口内。
- 停稳阶段帧间隔 p95 5.62–5.64 ms、max 5.77 ms；跳转阶段 p95 5.63–5.72 ms、max 5.89 ms。

### 局限

- 这是原生端自己的数字，TT 原应用没有同口径测量，[performance.md](./performance.md) §4 的对比仍缺 TT 一侧。
- 长文本流式输出未测：原生还没有流式链路（阶段 3 未打通）。
- 滚动由 `ScrollBy(-1200)` 每帧驱动，不是真实滚轮或触控板事件；`ScrollBy` 走的是列表自己的滚动路径。
- 测试数据是合成的，未读真实用户目录。

## 局限

- 实机项只证明该 PID 在 3 秒内没有退出，以及 stderr 的内容。没有证明窗口像素、中文排版或滚动帧率。
- 无窗首帧和滚动不经过窗口服务器，不能当作真实帧率。
- 基准数据是合成 JSONL。数字不能和真实 63.24MB 存档的 74ms 热读基线直接对比：消息条数同为 1245，但正文长度分布不同，且本次数包含子进程读入与解码。
- 第一次以 `-180` DIP 滚动 150 次时，末条 `#1244` 仍在挂载，基准失败，耗时 0.943s。原因是单条长文高于这段位移。正式记录采用 `-1200` DIP。
- 未读取 demo 目录中的文件内容，未打开真实 TauriTavern 用户目录，未对其它 PID 发信号。

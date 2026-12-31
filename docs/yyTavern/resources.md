# yyTavern 资源库只读浏览设计与边界

本文档记录 `native/resources.go`、`native/resources_ui.go` 与 `native/resources_test.go` 的实现边界、TT 数据格式对照、安全白名单、踩坑记录与验证方式。

## 1. 集成入口与目录对照

资源库页在 `native` 包 `main` 中提供 `func resourcesPage(root string)`，由集成层挂入顶层导航，参数 `root` 为 TauriTavern 的 `default-user` 目录路径。

目录与文件扩展名对照 TT 源码（`tt-domain/src/models/user_directory.rs`、`preset.rs`、`file_world_info_repository.rs`、`file_character_repository/shallow_index.rs`）：

| 资源类型 | 相对目录 | 匹配文件 | 扫描深度 |
| --- | --- | --- | --- |
| 世界书（World Info） | `worlds/` | 常规 `.json` 文件 | 单层，跳过隐藏文件与子目录 |
| OpenAI 预设（OpenAI Settings） | `OpenAI Settings/` | 常规 `.json` 文件 | 单层，跳过隐藏文件与子目录 |
| 角色卡（Characters） | `characters/` | 常规 `.png` 文件 | 单层，跳过隐藏文件与立绘子目录 |

目录不存在时返回空列表并在界面提示，不报错也不创建目录。列表按文件修改时间倒序排列，同时间戳按文件名升序。

## 2. 按需加载与渲染策略

- **目录扫描阶段**：仅调用 `os.ReadDir` 读取文件名、修改时间与字节数，不读取 JSON/PNG 文件内容，也不解码图片像素。
- **详情按需解码**：仅在左侧列表选中单项后，通过 `load` 在后台协程异步解码该单个文件。
- **虚拟列表渲染**：左侧资源列表、世界书条目列表、OpenAI 预设提示词列表与角色卡正文区块均使用 `ui.List` 按需挂载可见项，避免百条以上条目或大角色卡全量渲染。
- **中文搜索**：左侧支持按资源名称进行不区分大小写的中文子串筛选；右侧详情支持在世界书条目（备注、主/次关键词、正文）、预设提示词（名称、标识、正文）及角色卡正文区块内按中文子串实时筛选。
- **严格只读**：所有路径仅执行文件读取，不写回磁盘、不生成缓存文件、不修改原文件时间戳或内容。

## 3. 安全边界与 OpenAI 预设白名单

OpenAI 预设采用强类型结构体 `openAIPresetWhitelist` 反序列化，未知键在 JSON 解码阶段直接丢弃，不进入内存模型与界面渲染：

- **允许展示的采样与模型参数**：`chat_completion_source`、`openai_model`、`claude_model`、`google_model`、`vertexai_model`、`mistralai_model`、`openrouter_model`、`minimax_model`、`openai_max_context`、`openai_max_tokens`、`temperature`、`top_p`、`top_k`、`top_a`、`min_p`、`frequency_penalty`、`presence_penalty`、`repetition_penalty`、`stream_openai`、`wrap_in_quotes`、`names_behavior`、`max_context_unlocked`、`bias_preset_selected`。指针字段缺省时不进入 `Params`。`stream_openai`、`wrap_in_quotes`、`max_context_unlocked` 只要出现就展示，包括 `false`（界面为「关闭」）；`names_behavior` 只要出现就展示，包括 `0`。
- **允许展示的纯文本模板与提示词**：`wi_format`、`scenario_format`、`personality_format`、`impersonation_prompt`、`new_chat_prompt`、`new_group_chat_prompt`、`new_example_chat_prompt`、`continue_nudge_prompt`、`group_nudge_prompt`、`send_if_empty`，以及 `prompts` 白名单子字段（`identifier`、`name`、`role`、`content`、`marker`、`enabled`、`injection_position`、`injection_depth`）和 `prompt_order`。
- **禁止展示与执行**：`api_key`、`proxy_password`、`reverse_proxy`、`custom_url`、`custom_include_headers`、`custom_include_body`、`custom_exclude_body` 及一切未知扩展/脚本字段均不反序列化、不展示；所有文本以只读 `ui.Text` 呈现，不执行任何脚本或正则。

## 4. 数据边界与踩坑记录

1. **PNG Chunk 跳过、截断校验与解压上限**
   - **问题**：角色卡 PNG 可能包含数 MB 像素数据（`IDAT`），且 POSIX `Seek` 允许偏移超过文件尾而不返回错误，若直接跳过 `IDAT` 长度而不校验文件总大小，会漏报截断的 PNG 文件。`zTXt` / `iTXt` 若只限制压缩块为 32 MiB，解压结果仍可放大到远超该上限。
   - **处理**：打开文件后先通过 `Stat` 获取 `fileSize`，逐 chunk 校验 `pos + length + 4 <= fileSize`；非文本块直接 `Seek` 跳过。`tEXt`、`zTXt`、`iTXt` 的压缩块上限为 32 MiB。`zTXt` 与压缩 `iTXt` 的解压结果也不得超过 32 MiB，超出时停止继续读取并返回错误，由 `load` 在详情区显示该错误。未压缩文本不再二次限制。
2. **第一块 `ccv3` 即采用**
   - **问题**：TT `png_metadata.rs` 的 `read_preferred_text_chunk` 按调用方给出的关键字顺序选择文本块。`png_card_metadata.rs` 传入 `ccv3`、`chara`。关键字比较只折叠 ASCII 大小写。更高优先级的块一旦解析成功就返回；解析失败则整次读取失败，不继续查找后面的块。同级或更低优先级的后续块不再解析。
   - **处理**：关键字与 `ccv3`、`chara` 做 ASCII 大小写不敏感比较，块类型仍区分大小写。第一块 `ccv3` 文本解析成功后停止读取，后续同名块或 `chara` 不得覆盖，其损坏也不得阻断。第一块已匹配关键字解析失败（包括解压失败）时整卡失败，不回退到后面的有效块。Base64 或 JSON 失败同样整卡失败。解压结果仍不得超过 32 MiB。
3. **缩略图读取与解码预算**
   - **问题**：选中角色卡后若先 `os.ReadFile` 整张 PNG，再交给 `ui.DecodeBitmapScaled`，流式跳过 `IDAT` 的元数据路径不再构成内存边界。交错或少位深 PNG 会回退到整图解码。
   - **处理**：元数据解析成功后才处理缩略图。先 `Stat`：文件大于 32 MiB 则不读像素。未超限时只解析 `IHDR`；单边大于 4096 像素则不读其余字节。两项都通过后才按文件大小读入，并解码为边长 128 的缩略图。超限或解码失败时保留已解析的角色元数据，在详情区显示「未加载缩略图」或「缩略图解码失败」，不把整卡视为失败。
4. **取消**
   - **问题**：`load` 在视图销毁时取消 `context`，但角色卡读取原先不观察该 `context`，离开页面后解压与缩略图读取仍会跑完。
   - **处理**：`readCharacterCard` 接受 `load` 传入的 `context`，在进入读取、每个 PNG chunk 和缩略图读盘前检查取消；已取消时返回 `context.Canceled`。`load` 在投递结果前再次检查，取消后的错误不覆盖当前页。`resourcesPage` 与 `load` 的签名不变。
5. **世界书 `entries` 双格式兼容**
   - **问题**：标准 SillyTavern/TT 世界书将 `entries` 存为对象映射（`{"0": {...}}`），部分导出文件或内嵌 `character_book` 将其存为数组（`[{...}]`），字段名亦存在 `key`/`keys`、`order`/`insertion_order`、`disable`/`enabled` 差异。
   - **处理**：校验文档必须为包含 `entries` 的 JSON 对象（与 TT `file_world_info_repository/document.rs` 一致），随后同时兼容对象与数组两种 `entries` 结构及常见别名字段，并按 `order`、`uid` 稳定排序。对象键或数组下标同时作为虚拟列表行键。该键在同一世界书内唯一；条目没有 uid、对象键不是数字，或若干条目 uid 相同，都不会合并成一行。界面仍展示原始 uid，不用行键改写它。
6. **OpenAI 预设 `prompt_order` 编排选择**
   - **问题**：预设文件的 `prompt_order` 常同时包含 `character_id: 100000`（旧默认）与 `character_id: 100001`（当前默认）多组顺序。
   - **处理**：优先采用 `character_id == 100001` 编排顺序与启用状态，其次回退 `100000` 或首组编排，未出现在编排表中的白名单提示词按原始顺序追加。
7. **无来源时的模型回退**
   - **问题**：`chat_completion_source` 缺失或不是 claude、makersuite、vertexai、mistralai、openrouter、minimax 时，回退列表原先含 claude、google、openrouter、mistral、minimax，不含 `vertexai_model`。
   - **处理**：明确来源仍只读对应模型字段。无明确来源时先用非空 `openai_model`，再按 claude、google、vertexai、openrouter、mistral、minimax 取第一个非空值。已有字段的相对顺序不变。

## 5. 验证命令与测试覆盖

在工作树根目录执行：

```bash
cd native && GOSUMDB=sum.golang.org gofmt -w resources.go resources_ui.go resources_test.go && GOSUMDB=sum.golang.org go vet ./... && GOSUMDB=sum.golang.org go test -count=1 ./...
```

测试全部使用 `t.TempDir()` 生成的临时真实 PNG/JSON，不读取本机真实用户目录：

- `TestResourcesCatalogAndDecode`：验证世界书目录过滤、对象/数组 `entries` 解码、损坏文件报错；验证 OpenAI 预设白名单解码、编排排序与密钥/代理/脚本字段零泄露，并确认 `wrap_in_quotes: false`、`names_behavior: 0`、`max_context_unlocked: true` 进入参数，缺省这三项时不进入参数；验证角色卡 PNG 的 `zTXt`/`iTXt`/`tEXt` 解码、`ccv3` 优先于损坏的 `chara`、缩略图生成、无元数据及截断 PNG 报错。
- `TestPNGMemoryBudgets`：用临时真实 PNG 验证解压后超过 32 MiB 的 `zTXt`/`iTXt` 返回可见错误；文件超过 32 MiB 或单边超过 4096 像素时仍展示角色元数据、不生成缩略图并显示原因；已取消的 `context` 使 `readCharacterCard` 返回 `context.Canceled`。
- `TestPNGKeywordPriority`：第一块 ASCII 大写 `CCV3` 解析成功后，后续损坏的 `ccv3` 与另一名称的 `Chara` 不覆盖、不报错；第一块 `ccv3` 解压失败时，后面的有效 `chara` 不能使整卡成功。
- `TestWorldBookRowKeys`：对象键不是数字且没有 uid 时，UID 保持 0，行键为对象键；数组中两条 `uid` 同为 7 时，UID 保持 7，行键为下标。无窗界面中两则备注都可见。
- `TestPresetModelFallback`：无来源时只含 `vertexai_model` 会选中它；同时有 `openai_model`、`claude_model` 或 `google_model` 时仍选原有更前的字段；`vertexai_model` 先于 `openrouter_model`。
- `TestResourcesPageUI`：基于 `ui.NewTester` 无窗驱动 `resourcesPage`，验证 150 条大世界书虚拟列表未全量渲染、左侧中文搜索与切换、条目正文复制、OpenAI 预设界面展示引号包裹、名称行为与解锁上下文且敏感信息零泄露、角色卡按需解码与开场白复制、窗口缩放（`860×560`）、暗色模式切换，以及全程结束后所有临时文件字节零变更。

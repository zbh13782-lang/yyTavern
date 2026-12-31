# 扩展与内置功能兼容档案

日期：2026-12-31。范围是 TT（TauriTavern 2.5.0）扩展加载机制，以及本机 `default-user` 上点名项的清单与启用字段。MyGo 原生界面当前不加载这些扩展。本文不记录实际运行结果。

三态分开：

| 状态 | 含义 |
| --- | --- |
| 清单 | 扩展目录中有 `manifest.json`，或酒馆助手脚本列表中有名称命中 |
| 启用 | 设置里的禁用列表或脚本 `enabled` 字段。不表示进程已加载成功 |
| 实际验证 | 在 TT 或 MyGo 中完成隔离行为验收。本次全部未执行 |

没有证据的项写「待核实」。

## 1. 去隐私识别路径与字段结构

只读路径限于两个位置：

1. 扩展清单：`~/Library/Application Support/com.tauritavern.client/data/default-user/extensions/<目录>/manifest.json`。全局目录对照：`.../data/extensions/third-party/<目录>`。只取目录名、`display_name`、`version`、`loading_order`、`js`/`css` 是否存在、`hooks` 的键名、`minimum_client_version`、`requires`/`optional` 是否为空数组。不记录 `homePage` 和其他 URL。
2. 脚本清单：`.../default-user/settings.json` 的 `extension_settings.tavern_helper.script`。用点名允许列表做名称命中。命中后只记录所在层级、对象键名、`enabled` 布尔值、版本字段是否存在。名称与允许列表不完全相等时只记录允许列表词和字符串长度，不记录完整字符串。不记录 `content`、`info`、`id`、按钮正文、预设名、角色名。

`extension_settings.disabledExtensions` 只查询允许列表中的目录名，形式为原名和 `third-party/<目录名>`。不在列表中记为启用。列表里允许列表以外的条目只记数量和 `third-party/` 前缀，不记名称。

本次读到的结构：

```text
extension_settings.tavern_helper
  标识符键: audio, listener, macro, optimize, render, script
  另有 1 个非标识符键（长度 5，未命中允许列表，值未读）
  render: enabled, allow_streaming, use_blob_url, use_cleanup_protector,
          optimize_hljs, depth_ignore_hidden, collapse_code_block, depth
  macro: enabled
  listener: enabled, enable_echo, url, duration
  optimize: 8 个布尔键（见下表）
  audio: enabled, bgm, ambient
  script
    enabled: { global, presets, characters }
    popuped: { presets, characters }
    scripts[]:
      button, content, data, enabled, export_with, id, info, name, type
      export_with 的键: button, data
      button.buttons[]: name, visible
```

本次读到的启用字段：

| 字段 | 值 |
| --- | --- |
| `render.enabled` | true |
| `render.allow_streaming` | false |
| `render.use_blob_url` | false |
| `render.use_cleanup_protector` | false |
| `render.optimize_hljs` | true |
| `render.depth_ignore_hidden` | false |
| `render.depth` | 0 |
| `render.collapse_code_block` | `frontend_only`（长度 13，与扩展源码枚举 `none` / `frontend_only` / `all` 中唯一等长项一致） |
| `macro.enabled` | true |
| `listener.enabled` | false |
| `listener.enable_echo` | true |
| `listener.duration` | 1000 |
| `listener.url` | 字符串，长度 21，值未记录 |
| `audio.enabled` | true |
| `audio.bgm` / `audio.ambient` | 各为 4 键对象，未展开 |
| `script.enabled.global` | true |
| `script.enabled.presets` / `characters` | 各 6 条字符串，内容未记录 |
| `script.popuped.presets` / `characters` | 各 6 条字符串，内容未记录 |
| `optimize.*` | 8 项均为 true：`disable_incompatible_option`、`better_message_to_load`、`better_character_update`、`better_character_export`、`better_character_deletion`、`force_recommended_worldbook_global_settings`、`save_preset_when_saving_preset_entries`、`maximize_preset_context_length` |

`script.scripts` 长度为 3。三条的 `type` 都是 `script`，条目级 `enabled` 都是 true。索引 0 的名称未命中允许列表，不记录。索引 1、2 见下文。

`disabledExtensions` 长度为 4，全部是字符串，且都带 `third-party/` 前缀。其中 3 条是下文禁用扩展，另 1 条不在点名范围。系统扩展名不在该列表中。

存储目录不等于插件安装。目录里没有 `manifest.json` 时，发现逻辑会跳过该目录，不会把它当成扩展。`data/_tauritavern` 与 `default-user` 同级。其下 `extension-store` 的第一层目录是存储命名空间，发现逻辑不扫描它。边界见第 4 节。

## 2. 加载顺序

证据在仓库源码，不是本次运行结果。

发现顺序（`file_extension_repository/discovery.rs`）：

1. 内置名单 `SYSTEM_EXTENSIONS`，类型 `system`，名称不带 `third-party/`。
2. 用户目录 `default-user/extensions`，类型 `local`，名称写成 `third-party/<目录名>`。隐藏目录、非目录、无 `manifest.json` 的项跳过。
3. 全局目录 `data/extensions/third-party`，类型 `global`，命名规则相同。同名已存在则跳过，因此用户目录优先于全局目录。

启用判定：`extension_settings.disabledExtensions` 含发现名时不激活。缺省视为启用。激活前还检查 `requires`、`dependencies`、`minimum_client_version`。版本比较是 `localeCompare(..., { numeric: true }) >= 0`（`src/scripts/utils.js` 的 `versionCompare`）。仓库内 `SILLYTAVERN_COMPAT_VERSION` 为 `1.19.1`；运行时 `CLIENT_VERSION` 若带 agent 字符串，实际比较的是冒号分段的第二段。本次没有读取运行时 agent 字符串。

排序：`loading_order` 数值升序，同序按 `display_name` 的 `localeCompare`。同一 `loading_order` 分组后才进入下一组。组内并发度在启动系统扩展时，Android 为 1，其他平台为 2；延后的第三方扩展并发度为 1。

启动顺序（`src/script.js`）：

1. `extensions` 总开关为真时，先 `activateStartupSystemExtensions`，只激活类型 `system`。
2. 聊天虚拟化打开时，接着 `activateRequiredChatSurfaceExtensions`。它会提前激活硬编码的代码块渲染扩展，以及 manifest 含 `hooks.chatSurface` 的已启用扩展。本次没有读取 `chat_virtualization_enabled`，该分支是否走到待核实。
3. 发出 `APP_INITIALIZED`、`APP_READY`。
4. 若仍有未激活的 local/global 扩展，再 `activateDeferredThirdPartyExtensions`。

安全模式复位会把当时发现到的全部 local/global 名称写入禁用并重置设置（`safe_mode_service.rs`）。这是机制，不是本机当前状态。

## 3. 系统扩展

名单来自 `SYSTEM_EXTENSIONS`，`loading_order` 来自仓库 `src/scripts/extensions/<名>/manifest.json`。`requires` 均为空数组。本次设置里的禁用列表没有这些名字，按规则视为启用。行为都未验收。

| 发现名 | display_name | loading_order | js |
| --- | --- | --- | --- |
| connection-manager | Connection Profiles | 1 | 有 |
| regex | Regex | 1 | 有 |
| translate | Chat Translation | 1 | 有 |
| attachments | Data Bank (Chat Attachments) | 3 | 有 |
| caption | Image Captioning | 4 | 有 |
| expressions | Character Expressions | 6 | 有 |
| gallery | Gallery | 6 | 有 |
| memory | Summarize | 9 | 有 |
| stable-diffusion | Image Generation | 10 | 有 |
| tts | TTS | 10 | 有 |
| quick-reply | Quick Replies | 12 | 有 |
| assets | Assets | 15 | 有 |
| token-counter | Token Counter | 15 | 有 |
| code-render | Code Render | 22 | 有 |
| data-migration | Data Migration | 23 | 有 |
| tauritavern-version | TauriTavern Version | 24 | 有 |
| agent-system | Agent System | 25 | 有 |
| in-app-agent | In-App Assistant | 26 | 有 |
| mcp-manager | MCP | 26 | 有 |
| vectors | Vector Storage | 100 | 有 |

同目录下的 `runtime/` 不在 `SYSTEM_EXTENSIONS` 中，发现结果不包含它。仓库 `src/scripts/extensions/third-party/` 为空。

MyGo 当前边界见 `docs/yyTavern/README.md`：世界书、宏、斜杠命令、扩展提示和模型请求仍留在 JS 内核，原生界面只做只读浏览。系统扩展没有接到原生界面。

## 4. 点名项与同目录已知扩展

用户目录有这 6 个扩展目录，且各有 `manifest.json`。全局 `extensions/third-party` 下这 6 个目录都不存在。发现名应为 `third-party/<目录名>`，类型 local。版本取自 manifest，与任务给出的版本一致。

| 点名 | 目录 | display_name | 版本 | loading_order | 清单 | 启用 | 实际验证 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 提示词模板 | ST-Prompt-Template | Prompt Template/提示词模板 | 1.17.9 | 1 | 有 | 禁用列表中无此名 | 未验收 |
| 酒馆助手 | JS-Slash-Runner | 酒馆助手 | 4.12.1 | 100 | 有 | 禁用列表中无此名 | 未验收 |
| Claude Web 2.0 | claude-web | Claude Web 2.0 | 2.0.164 | 100 | 有 | 禁用列表中无此名 | 未验收 |
| LittleWhiteBox | LittleWhiteBox | LittleWhiteBox | 3.2.7 | 10 | 有 | `third-party/LittleWhiteBox` 在禁用列表 | 未验收 |
| 柏宝绘 | ST-BaiBai-Image | 柏宝绘 | 0.3.2 | 100 | 有 | `third-party/ST-BaiBai-Image` 在禁用列表 | 未验收 |
| st-chatu8 | st-chatu8 | st-chatu8 | 3.2.1 | 9 | 有 | `third-party/st-chatu8` 在禁用列表 | 未验收 |

JS-Slash-Runner 的 `minimum_client_version` 为 `1.13.0`，`hooks` 只有 `activate`，函数名 `activateTauriTavernChatSurface`。没有 `hooks.chatSurface`。ST-BaiBai-Image 的 `minimum_client_version` 为 `1.12.13`。其余四份 manifest 没有该字段。空 `requires` 不构成模块门槛。

claude-web 的 `js` 入口是 `loader-2.0.164.js`。该目录里还有其他 `loader-2.0.*.js` 文件；当前入口以 manifest 的 `js` 为准，其余文件不表示已加载。

### 酒馆助手脚本

| 允许列表词 | 层级 | 名称 | enabled | version | 清单 | 实际验证 |
| --- | --- | --- | --- | --- | --- | --- |
| 卢克之光 | `script.scripts[1]` | `name` 含该词，长度 16，不完全相等；`info` 也含该词，长度 44，未记录原文 | true | 无此键 | 子串命中 | 未验收 |
| 双马尾 | `script.scripts[2]` | `name` 含该词，长度 13，不完全相等 | true | 无此键 | 子串命中 | 未验收 |
| 双马尾 | `script.scripts[2].button.buttons[0]` | `name` 含该词，长度 7，不完全相等；同对象另有 `visible` 布尔值 | 无 enabled 键 | 无此键 | 子串命中 | 未验收 |

`scripts[1].content` 长度 3726650，`scripts[2].content` 长度 5688730。正文未读取。`scripts[1].data` 为 0 键对象，`scripts[2].data` 为 1 键对象，键名未记录。`id` 长度为 36，值未记录。

允许列表中的「提示词模板」「酒馆助手」「claude」「系统扩展」「龙血玄黄」没有出现在 `script` 子树的短字符串或键名上。前四项已由扩展目录或内置名单覆盖。

### 龙血玄黄数据库

清单与脚本名都未命中。扩展目录无此名。`tavern_helper.script` 的短字符串和键名没有「龙血玄黄」。这两项都不是已安装。

存储目录在另一棵树上。`default-user` 深度 4 以内没有名为 `acu-shujuku` 或 `acu_shujuku` 的目录，该范围不覆盖 `data/_tauritavern`。`_tauritavern` 与 `default-user` 同级，父目录都是数据根。本次只对已知路径执行 `test -d`，没有打开目录，也没有列出其他条目。

| 相对数据根的路径 | `test -d` |
| --- | --- |
| `_tauritavern/extension-store/acu-shujuku` | 是目录 |
| `_tauritavern/extension-store/agent-system` | 是目录 |
| `_tauritavern/extension-store/tauritavern.mcp-manager` | 是目录 |

仓库能支持的结论：

- `FileExtensionStoreRepository` 的根是 `data_root/_tauritavern/extension-store`（`src-tauri/crates/tauritavern/src/app/composition/repositories.rs`）。`namespace_root` 把第一层目录当作 namespace。其下是 `kv/<table>/` 与 `blobs/<table>/`（`file_extension_store_repository.rs`）。namespace 只允许 `[A-Za-z0-9_.-]`，且不能以 `.` 开头。`acu-shujuku` 符合该规则，所以它可以作为存储命名空间存在。
- 扩展发现（`discovery.rs`）只扫 `SYSTEM_EXTENSIONS`、`default-user/extensions`、`data/extensions/third-party`。不扫 `extension-store`。没有 `manifest.json` 的目录不会进入发现结果。
- `native/plugins.go` 的 `listStorePackages` 只读该目录第一层目录名。`docs/yyTavern/plugins.md` 写明这些名字是存储命名空间，不并入已安装列表。`agent-system` 与内置扩展同名，这里只表示存储包名存在，不表示用户目录里安装了该扩展。

因此：龙血玄黄没有在清单或酒馆助手脚本名中命中。`acu-shujuku` 只说明 extension-store 里有同名命名空间目录。包内键、表和文件未打开，不能把该目录写成已安装扩展或已启用脚本。启用待确认，实际验证未做。

请 Codex 决策：`卢克之光`（名称长度 16）和 `双马尾`（名称长度 13、按钮名长度 7）是子串命中。本文把它们记为清单子串命中。若必须改成完全相等才算命中，需要另一次只比较后缀长度或哈希的读取，仍然不能把完整名称写入文档。

## 5. 依赖

「证据」来自仓库或已安装扩展的源码/打包文件中的调用与字段。「推测」没有对应调用证据。脚本正文没有读取，脚本内部依赖一律待核实。

### 提示词模板

证据：`dist/index.js` 中 `eventSource.on` 的参数能对上 `SETTINGS_LOADED`、`SETTINGS_UPDATED`、`APP_READY`、`GENERATION_AFTER_COMMANDS`（2 处）、`WORLDINFO_UPDATED`、`GENERATE_AFTER_DATA`、`CHAT_COMPLETION_SETTINGS_READY`、`WORLDINFO_ENTRIES_LOADED`、`MESSAGE_SWIPE_DELETED`。`makeLast(CHAT_CHANGED)`，`makeFirst(CHARACTER_MESSAGE_RENDERED)`。`emit` 能对上 `USER_MESSAGE_RENDERED`、`CHARACTER_MESSAGE_RENDERED`，以及自定义字符串 `prompt_template_prepare`。另有 `on("js_generation_before_end")`。还有 4 处参数是变量 `e` 或 `k`，事件名待核实。包内引用 `extension_settings.EjsTemplate`、`variables`、`regex`、`quickReplyV2`。DOM 字面量有 `#world_popup`、`.mes`，并有 iframe 相关代码。`getContext` 出现于包内。`{{char}}`、`{{user}}` 字面量未检出。

推测：`js_generation_before_end` 与酒馆助手的脚本事件有关。未在酒馆助手源码里为这个名字做专门核对，关系待核实。

### 酒馆助手

证据：入口把面板挂到 `#extensions_settings` 下的 `#tavern_helper`。`src/` 里对事件总线的引用包括 `APP_READY`、`CHAT_CHANGED`、`chatLoaded`、`CHARACTER_MESSAGE_RENDERED`、`USER_MESSAGE_RENDERED`、`MESSAGE_UPDATED`、`MESSAGE_SWIPED`、`MESSAGE_DELETED`、`MESSAGE_SWIPE_DELETED`、`MESSAGE_RECEIVED`、`MESSAGE_SENT`、`MESSAGE_EDITED`、`MORE_MESSAGES_LOADED`、`STREAM_TOKEN_RECEIVED`、`GENERATION_STARTED`、`GENERATION_STOPPED`、`GENERATION_ENDED`、`GENERATION_AFTER_COMMANDS`、`GENERATE_AFTER_DATA`、`CHAT_COMPLETION_SETTINGS_READY`、`CHAT_COMPLETION_PROMPT_READY`、`CHATCOMPLETION_MODEL_CHANGED`、`WORLD_INFO_ACTIVATED`、`OAI_PRESET_CHANGED_AFTER`、`OAI_PRESET_EXPORT_READY`、`SETTINGS_UPDATED`、`PRESET_RENAMED_BEFORE`、`PRESET_DELETED`、`CHARACTER_RENAMED`、`CHARACTER_DELETED`，以及自定义 `character_export_ready`。消息与脚本运行使用 iframe。宏注册了 `userAvatarPath`、`charAvatarPath`；`macro.enabled` 为真时，ChatSurface 路径会做类宏替换。设置对象是 `extension_settings.tavern_helper`。

TT 侧证据：`CHAT_SURFACE_RENDERER_CAPABILITIES` 把 `JS-Slash-Runner` 标为 `js-slash-runner/message-runtime`，条件是扩展启用且 `tavern_helper.render.enabled !== false`。当前该布尔值为 true。`activate` 钩子调用 `activateTauriTavernChatSurface`。该函数在 `render.enabled && render.allow_streaming` 时抛错；当前 `allow_streaming` 为 false，这条抛错条件按字段不成立。函数还要求 `window.__TAURITAVERN__.api.chatSurface` 的 `protocolVersion === 1`。manifest 没有 `chatSurface` 钩子，所以 `callExtensionHook(name, 'chatSurface')` 不会因为它被调用。打包文件几乎包含全部 `event_types` 字符串，那是枚举文本，不能当成它自己订阅了全部事件。

推测：聊天虚拟化打开时，这个扩展会在 `APP_READY` 之前被提前激活。虚拟化开关本次未读，待核实。

### Claude Web 2.0

证据：`loader-2.0.164.js` 动态导入同目录 `emergency.js?v=2.0.164` 与 `index.js?v=2.0.164`，失败时向 `#extensions_settings2` 或 `#extensions_settings` 插入提示。`index.js` 使用的节点包括 `#chat`、`#send_textarea`、`#form_sheld`、`.mes`、`.mes_text`、`#completion_prompt_manager_popup`、`#top-settings-holder`。源码中的 `localStorage` 键字面量为 `claude-web:enabled`、`claude-web:ghost`、`claude-web:style`、`claude-web:`、`claude-integrated-theme-restore:v2`、`language`。这是源码字面量，不是本机存储值。`index.js` 里 6 处 `eventSource` 标识符旁边是 `eventTypes` 读取，没有解析到 `eventSource.on` / `emit`。

待核实：实际监听了哪些 TT 事件；`language` 键是否写到与 TT 语言设置相同的位置。

### 卢克之光、双马尾

证据只有第 1 节的结构：它们是 `type=script` 且条目 `enabled=true` 的酒馆助手脚本，正文在 `content`。事件、DOM、宏、存储的具体依赖都在未读取的正文里，待核实。

推测：运行依赖酒馆助手扩展已激活，以及 `script.enabled.global` 或对应预设/角色范围把该脚本包含进去。`global` 当前为 true。预设名与角色名未记录，范围是否还按单卡过滤待核实。

### 龙血玄黄数据库

清单与脚本名未命中。`extension-store` 下存在命名空间目录 `acu-shujuku`，来源和边界见第 4 节。目录内容未读。事件、DOM、宏以及具体存储键全部待确认。该目录不在扩展发现路径上。

### 系统扩展

证据：按第 2 节在第三方扩展之前激活；禁用列表未包含它们。各扩展自己的事件订阅本次没有逐个展开，待核实到单项时再查对应 `src/scripts/extensions/<名>/index.js`。与 MyGo 的关系是未桥接，不是已验证兼容。

## 6. 隔离验收

以下步骤都没有执行。验收使用临时用户目录，不打开真实 `chats/`，不打印角色名、预设名、脚本正文或密钥。

1. 清单：临时目录放入对应扩展或一份不含正文的脚本元数据，确认发现名、版本、`loading_order`。
2. 启用：只断言 `disabledExtensions` 或脚本 `enabled`。然后启动 TT，断言控制台出现该扩展激活或明确的未加载原因。禁用项应停留在未激活。
3. 提示词模板：空会话上触发一次生成前事件序列，确认 `GENERATION_AFTER_COMMANDS` 与 `GENERATE_AFTER_DATA` 监听存在；不发送真实模型请求。
4. 酒馆助手：虚拟化开与关各一次。开时确认 `js-slash-runner/message-runtime` 是否注册；`allow_streaming` 保持 false。用空 `content` 的脚本条目确认面板挂载，不执行现有长脚本。
5. Claude Web：只加载 `loader-2.0.164.js` 入口，确认它导入的是 `2.0.164` 查询串；检查 `#chat` 与 `#send_textarea` 仍在。不读取 `localStorage` 现值。
6. 卢克之光、双马尾：在临时设置中只放名称、`enabled`、`type`，`content` 置空。确认启用字段被酒馆助手识别。原始正文的行为不在本次验收范围。
7. 龙血玄黄：清单与脚本名保持未命中。`extension-store/acu-shujuku` 只作为存储命名空间存在。验收不打开该目录。没有 manifest 或脚本元数据时，结论保持未安装。
8. 系统扩展：对 `loading_order` 1 与 100 各选一个内置扩展，确认分组顺序和禁用名不带 `third-party/`。不连接 Extras，不发模型请求。
9. MyGo：原生阅读器不加载上述扩展。在桥接完成前，原生界面上的兼容结论保持未验收。

## 7. 待核实汇总

- 运行时 `CLIENT_VERSION` 的第二段是否仍为 `1.19.1`。
- `chat_virtualization_enabled` 当前值，以及酒馆助手是否因此提前激活。
- 提示词模板里参数为变量的 4 处事件订阅，以及 `js_generation_before_end` 的发出方。
- Claude Web 是否订阅 TT 事件。
- 卢克之光、双马尾脚本正文内的事件、DOM、宏、存储。
- 龙血玄黄：清单与脚本名未命中。存储命名空间 `data/_tauritavern/extension-store/acu-shujuku` 经 `test -d` 确认为目录，内容未打开，不能记为已安装。
- `tavern_helper` 那个长度 5 的非标识符键。
- `audio.bgm` 与 `audio.ambient` 的内部字段。
- 禁用列表中多出来的 1 个 `third-party/` 条目的名称。本文故意不记录。
- 子串命中是否改判为未命中，见第 4 节的决策项。

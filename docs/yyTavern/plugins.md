# 扩展清单与原版环境

本文记录 `native/plugins.go` 的 `pluginsPage(root)`。`root` 已是 `default-user`。页面读取扩展清单，并在同一次 `settings.json` 扫描里读取酒馆助手脚本的分层开关。不读取脚本正文，不执行脚本，不改写清单、设置或脚本，也不在启动时打开 TauriTavern。

## 决策

1. 已安装来自两级目录，启用名都是 `third-party/<目录>`，来源在行上分开显示。本地目录是 `root/extensions`。`root` 的目录名是 `default-user` 时，再读它的父目录下 `extensions/third-party`，作为全局目录；父目录里的其他路径不读。`root` 的目录名不是 `default-user` 时不读全局目录。两级都只看第一层，跳过以 `.` 开头的名字和非目录。先读本地。本地目录存在 `manifest.json` 时，同名全局目录不进入页面，不论这份清单能否解析。本地没有这份清单时，不占用启用名，全局同名且有清单的目录仍以来源「全局」列出。计入已安装的清单必须是不超过 1 MiB 的常规文件，且整段 JSON 是对象。本地缺清单、超限或非对象时，目录名写入「未列入」。全局缺清单时跳过，不写入「未列入」。全局清单存在但不合格时，未列入文字带「全局」前缀。
2. 已启用：只看 `root/settings.json` 的 `extension_settings.disabledExtensions`。该字段是字符串数组，且数组中有 `third-party/<目录>` 时，该目录为已禁用，否则为已启用。裸名不参与判断。`memory` 这类内置名即使出现在数组里，也不禁用同名第三方目录，也不另造一行内置扩展。
3. 已验证：本页恒为 0，每一行显示「未验证」。清单能读只说明已安装，不能说明原生界面或原版 WebView 已经跑过这份扩展。
4. 启用状态未知：`settings.json` 不存在、整份 JSON 语法损坏、没有 `extension_settings`、没有 `disabledExtensions`，或该字段不是字符串数组。语法损坏包括对象没有收尾，以及字符串写到一半。此时已扫到的禁用名和脚本名都不保留，启用列显示「启用未知」。整份 JSON 能解析、只是某个字段类型不符时，只把该字段标为未知。此时仍列出已安装扩展，不用默认全启用或全禁用。
5. 扩展存储：只列 `root` 的父目录下 `_tauritavern/extension-store` 的第一层目录名。不读包内文件。这些名字是存储命名空间，不并入已安装列表。
6. 打开原版应用：按钮「打开原版扩展环境」只在点击时生效。本进程没有 TauriTavern 的 AppHandle，不把 `~/Library/Application Support/com.tauritavern.client`、yyTavern 可执行文件目录或 `TAURITAVERN_RUNTIME_MODE` 当作安装根。安装根未传入时拒绝，文案为「未能确认 TauriTavern 的安装位置，未打开正式库」，不执行 `open`。安装根传入后，按 `paths.rs` 只读该目录下的 `tauritavern-runtime.json`。文件不存在时，数据根是安装根下的 `data`。`portable.flag` 只参与安装根的选取，不改变这个数据根公式，本进程不读取该文件。配置存在时：版本缺省为 1，显式版本不是 1、`data_root` 不是绝对路径、JSON 无法解析、文件不是不超过 1 MiB 的常规文件，都拒绝，不回退到安装根下的 `data`。没有 `migration` 时，有效用户目录是 `data_root/default-user`。`migration.from` 经 `filepath.Clean` 后仍存在时拒绝，不搬迁、不改写配置。`migration.from` 不存在且目标 `default-user` 是目录时，采用 `data_root`。目标不是目录时拒绝。打开前 `root` 必须是已存在的目录，且 `filepath.Clean` 后与上述 `default-user` 相同。不解析符号链接。`exec` 失败时只显示「打开 com.tauritavern.client 失败，未进入原版扩展环境」，不附带原始错误。上述文案都不包含路径。
7. 酒馆助手脚本：键路径以主树 `5ba783c` 的 `docs/yyTavern/compatibility.md` 为准，只认 `extension_settings.tavern_helper.script`。脚本行不进入已安装列表，已安装计数、已启用计数和已验证计数都不含脚本。存储包名不进入脚本列表。目录名或显示名的子串不作为筛选条件。存储包即使与尚未确认来源的名称相近，也只留在存储包名列表。
8. 分层证据分三层。缺键或类型不符时写未知，不把缺省当成开或关。主开关是 `enabled.global` 的布尔值。父分组是 `enabled.presets` 与 `enabled.characters`：二者应是字符串数组，页面只保留条数，不保留数组里的字符串。单项是 `scripts[]` 元素的 `enabled` 布尔值。元素上没有父分组字段，分组条数不写进单行。
9. 执行与清单禁用单独显示。脚本区的执行固定为「未执行」。扩展行仍按 `disabledExtensions` 显示已启用、已禁用或启用未知，已验证仍为 0。脚本单项为开时，不改扩展行，执行栏也不改成已执行。

扫描不进入子目录，因此不会把 `extensions/<插件>/嵌套目录` 当成另一个插件。以 `.` 开头的目录和文件跳过。全局扫描只打开 `extensions/third-party` 这一层，不列出数据根下的其他目录。

界面字段来自清单白名单：`display_name`、`version`、`description`、`minimum_client_version`、`requires`、`dependencies`、`js`、`css`、`hooks` 的键。每行另显示启用名 `third-party/<目录>` 和来源「本地」或「全局」。`version` 或 `display_name` 不是字符串时，版本显示「未声明」，名称回退到目录名。没有 `description` 时用途显示「清单未声明用途」。`js` / `css` 只记录是否声明了字符串或字符串数组，不读取入口文件，也不展示入口路径。`hooks` 是对象时只展示键名。`hooks` 存在但不是对象时，该行仍算已安装，限制说明写「hooks 不是对象，未采用。」，不把整份清单记成「manifest.json 不是 JSON 对象」。

## 本机清单核对

核对对象是本机正式数据根 `~/Library/Application Support/com.tauritavern.client/data`。只读了 `default-user/extensions/*/manifest.json` 的上述字段，以及 `settings.json` 里的 `disabledExtensions` 字符串。未读聊天、脚本、密钥，未启动 TauriTavern。

`disabledExtensions` 中与第三方有关的四项：

| 禁用名 | extensions 第一层目录 |
| --- | --- |
| third-party/LittleWhiteBox | 有 |
| third-party/ST-BaiBai-Image | 有 |
| third-party/st-chatu8 | 有 |
| third-party/tt-autopull | 无，不显示为已安装 |

六个目录的清单对象均能解析。均无 `description`。

| 目录 | display_name | version | 已安装 | 已启用 | 已验证 | 清单里与兼容相关的字段 |
| --- | --- | --- | --- | --- | --- | --- |
| JS-Slash-Runner | 酒馆助手 | 4.12.1 | 是 | 是 | 否 | minimum_client_version 1.13.0；requires []；js、css 为字符串；hooks 键 activate |
| ST-Prompt-Template | Prompt Template/提示词模板 | 1.17.9 | 是 | 是 | 否 | requires []；js 为字符串；css 为空字符串 |
| claude-web | Claude Web 2.0 | 2.0.164 | 是 | 是 | 否 | requires []；js 为字符串；无 css |
| LittleWhiteBox | LittleWhiteBox | 3.2.7 | 是 | 否 | 否 | requires []；js、css 为字符串；hooks 键 activate；另有 generate_interceptor 字符串，页面不展示其值 |
| ST-BaiBai-Image | 柏宝绘 | 0.3.2 | 是 | 否 | 否 | minimum_client_version 1.12.13；requires []；js 为字符串 |
| st-chatu8 | st-chatu8 | 3.2.1 | 是 | 否 | 否 | requires []；js、css 为字符串。清单另有约 8KB 的 `updata` 字符串，页面不展示 |

`_tauritavern/extension-store` 第一层目录名：`acu-shujuku`、`agent-system`、`tauritavern.mcp-manager`。`agent-system` 与 TT 内置扩展同名，这里只表示存储包名存在，不表示 `default-user/extensions` 里安装了该扩展。

TT 源码里的内置扩展名（`SYSTEM_EXTENSIONS`）包括 regex、code-render、connection-manager、data-migration、assets、attachments、caption、expressions、gallery、memory、quick-reply、stable-diffusion、token-counter、vectors、tauritavern-version、agent-system、in-app-agent、mcp-manager、translate、tts。它们不在本次用户扩展目录中，页面不列。

## 酒馆助手脚本

同一遍 `encoding/json.Decoder` 扫描既取出 `disabledExtensions`，也取出脚本分层字段。不为脚本再解码一次 `settings.json`，也不把 `script` 或 `scripts` 整段放进 `json.RawMessage`。`content`、`info`、`id`、`data`、`button`、`export_with`、`type`、`popuped`，以及 `tavern_helper` 下除 `script` 以外的键，都在扫描时跳过，不进入页面状态。`listener.url` 因此不会出现。

`scripts[].name` 去掉首尾空白后原样显示，超过 80 个 Unicode 码位时截断并加省略号。空白或非字符串时名称显示「未知」。条目顺序与数组顺序一致。

| 页面文字 | 条件 |
| --- | --- |
| 主开关 开 / 关 | `enabled.global` 为布尔值 |
| 主开关 未知 | 没有 `global`，或值不是布尔 |
| 预设分组 N 项 | `enabled.presets` 是字符串数组，N 为元素个数，元素可以是 0 |
| 预设分组 未知 | 没有该键，或数组中有非字符串 |
| 角色分组 N 项 / 未知 | 与预设分组相同，键为 `enabled.characters` |
| 单项 开 / 关 / 未知 | 该条 `enabled` 为布尔，或缺失、类型不符 |
| 未执行 | 脚本区固定文字 |
| 未找到 settings.json，不判断脚本状态 | 没有该文件 |
| settings.json 无法读取 tavern_helper.script，不判断脚本状态 | 整份 JSON 语法损坏。已扫到的脚本名不保留，启用状态也改为未知 |
| settings.json 没有 extension_settings，不判断脚本状态 | 根对象没有该键 |
| extension_settings 不是对象，不判断脚本状态 | 该键的值不是对象 |
| 没有 tavern_helper.script | `extension_settings` 里没有 `tavern_helper` |
| tavern_helper 不是对象 | 该键的值不是对象 |
| tavern_helper 没有 script | 对象里没有 `script` |
| script 不是对象 | `script` 的值不是对象 |
| 没有 scripts | 对象里没有 `scripts`。主开关和分组仍按 `enabled` 显示 |
| scripts 不是数组 | `scripts` 的值不是数组。主开关和分组仍按 `enabled` 显示 |
| 没有脚本条目 | `scripts` 是空数组 |

`disabledExtensions` 有效而脚本键缺失时，扩展行仍按禁用列表判断，脚本区单独为未知。`disabledExtensions` 缺失而 `script` 有效时，扩展行保持启用未知，脚本区仍显示分层字段。整份 JSON 能解析时，字段类型错误互相隔离：`disabledExtensions` 不是字符串数组时脚本区仍显示；脚本字段类型不符时，扩展行仍按已解析的禁用列表判断。整份 JSON 语法损坏时不隔离。`disabledExtensions` 已经闭合，随后 `scripts[].content` 被截断，或根对象没有收尾，两种情况都把启用状态和脚本状态标为未知，并丢掉已扫到的脚本名。

本增量没有再次读取本机 `settings.json` 或扩展目录。档案里的本机开关值和名称子串不写入程序。页面打开时只反映当前 `root`。手动打开 TauriTavern、清单识别和脚本元数据都不作为兼容通过。

## 测试

`native/plugins_test.go` 用临时目录写真实文件。

- 嵌套对象按上面的键放置。`global` 为 false，一条 `enabled` 为 true，一条为 false，一条没有 `enabled`。扩展清单同时被 `third-party/<目录>` 禁用。页面同时出现「主开关 关」「单项 开」「单项 关」「单项 未知」、该扩展的「已禁用」和「未执行」。
- `content`、`info`、`id`、`data`、`button`、`popuped`、`listener.url`、分组字符串和截断名称的尾部不出现在 `pluginPage` 的文本或界面文本中。
- 没有 `tavern_helper`、值不是对象、没有 `script`、`scripts` 不是数组、分组值类型不符、文件不存在，这几类都显示未知。这些情况的 JSON 仍能解析时，`disabledExtensions` 是字符串数组则扩展启用状态保持可判断；该字段类型不符时脚本条目仍保留。
- `disabledExtensions` 已完整闭合后，`scripts[].content` 写到一半，或两个字段都完整但根对象没有收尾：启用未知，脚本区未知，页面不保留截断前的脚本名。禁用列表本身写到一半时同样两边都未知。
- 目录名为 `default-user` 的临时数据根中，同名本地与全局都有清单时只留下本地；本地没有清单、全局有清单时留下全局，本地目录名仍出现在未列入。本地没有清单且全局也没有时，只留下未列入。数据根下 `extensions/third-party` 以外的文件不出现。`root` 目录名不是 `default-user` 时，父目录里的全局扩展不出现。
- `hooks` 为数组、字符串或 `null` 的对象清单仍出现在已安装中，限制说明含「hooks 不是对象，未采用。」，未列入不含这行。
- 存储目录 `_tauritavern/extension-store/acu-shujuku` 只出现在存储包名下，不生成同名脚本行。
- `loadPluginPage` 和点击「打开原版扩展环境」之后，临时 `settings.json`、清单和存储文件的字节与读取前相同。
- 临时安装根没有 `tauritavern-runtime.json` 时，只有安装根下 `data/default-user` 与当前目录经 `filepath.Clean` 后相同、且两边都是目录，才得到 `/usr/bin/open -b com.tauritavern.client`。配置把绝对 `data_root` 指到别处时，以该目录下的 `default-user` 为准。相对路径、版本不是 1、JSON 损坏、配置超过 1 MiB 时拒绝，且不回退。`migration.from` 仍存在时拒绝，并不改写配置。`migration.from` 不存在且目标 `default-user` 是目录时采用 `data_root`。符号链接路径不解析。安装根为空时，页面拒绝文案是「未能确认 TauriTavern 的安装位置，未打开正式库」。`exec` 失败的文案不含原始错误和路径。测试不执行 `/usr/bin/open`。

## 未承诺

- 未在 yyTavern 原生界面运行上述扩展，也未把它们注入 WebView。
- 未启动已安装的 TauriTavern，因此没有这份清单在原版 WebView 中激活成功或失败的记录。
- 未把清单中的 `minimum_client_version` 与本机 TauriTavern 版本比对。
- 仓库技能文档写过 JS-Slash-Runner、LittleWhiteBox、ST-Prompt-Template 在 TT WebView 中的行为，以及虚拟化对 JS-Slash-Runner 4.9.1+、LittleWhiteBox 3.0.4+ 的版本要求。那是文档记载，不是对本机这两个目录的复测。
- `claude-web`、`ST-BaiBai-Image`、`st-chatu8` 没有上述技能文档中的对应条目。本页只记录清单字段和禁用状态。

## 踩坑

1. 本机 `default-user/settings.json` 约 10 MiB。整文件放进 `map[string]any` 会把扩展自己的设置一并留在内存里。实现用 `encoding/json.Decoder` 按键跳过，只保留 `disabledExtensions` 的字符串。
2. `st-chatu8/manifest.json` 约 19 KB，体积主要来自 `updata`。白名单结构体反序列化会丢掉该字段，界面不会把它当成用途或兼容说明。
3. 禁用数组里同时有内置裸名和 `third-party/<目录>`。若用裸名匹配目录，内置 `memory` 会把同名第三方目录判成已禁用。匹配键只使用 `third-party/` 加目录名。
4. `extension-store` 包名和扩展目录不是同一套名字。把包名并进已安装列表会多出并未安装的行。
5. 自定义 `-data` 与正式库的关系不能靠主目录下的固定路径判断。`tauritavern-runtime.json` 可以把数据根指到别处，便携模式的安装根也不是 Application Support。安装根未确认时按钮拒绝，不调用 `open`。
6. 符号链接即使指向正式 `default-user`，比较前也不解析。路径字符串不同则拒绝。`open` 的失败信息可能含有路径，页面只保留固定中文。
7. `scripts[].content` 在档案记录中可达数 MB。把 `extension_settings` 或单个脚本对象一次反序列化进结构体会留下正文。实现只按键跳过这些值。解码器为了走到下一个键仍会经过字符串，页面状态不保存它们。
8. `enabled.presets`、`enabled.characters`、`popuped` 和 `button.buttons[].name` 含预设名、角色名或按钮名。这些字符串不进入页面状态。父分组只显示条数。
9. 档案对个别脚本使用了名称子串。程序若按子串筛选，会漏掉名称不完全相等的条目，也会把调研词写成死数据。页面列出 `scripts[]` 的全部条目，并显示 `name` 原文。
10. 龙血玄黄数据库的安装位置在档案中未确认。`acu-shujuku` 只作为存储包目录名出现时，不转成脚本或已安装扩展。
11. 本机 `settings.json` 在 TauriTavern 写入过程中可能只写了一半。语法损坏后若仍采用已经扫过的 `disabledExtensions` 或脚本名，页面会把半份配置当成当前状态。语法错误一律先丢弃这两部分。

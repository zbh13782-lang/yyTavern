# 扩展清单与原版环境

本文记录 `native/plugins.go` 的 `pluginsPage(root)`。`root` 已是 `default-user`。页面只做清单，不加载扩展脚本，不改写清单、设置或脚本，也不在启动时打开 TauriTavern。

## 决策

1. 已安装：`root/extensions` 第一层目录中的 `manifest.json` 是不超过 1 MiB 的常规文件，且整段 JSON 是对象。缺文件、超限、非对象都不计入已安装，目录名写入「未列入」。
2. 已启用：只看 `root/settings.json` 的 `extension_settings.disabledExtensions`。该字段是字符串数组，且数组中有 `third-party/<目录>` 时，该目录为已禁用，否则为已启用。裸名不参与判断。`memory` 这类内置名即使出现在数组里，也不禁用同名第三方目录，也不另造一行内置扩展。
3. 已验证：本页恒为 0，每一行显示「未验证」。清单能读只说明已安装，不能说明原生界面或原版 WebView 已经跑过这份扩展。
4. 启用状态未知：`settings.json` 不存在、JSON 无效、没有 `extension_settings`、没有 `disabledExtensions`，或该字段不是字符串数组。此时仍列出已安装扩展，启用列显示「启用未知」，不用默认全启用或全禁用。
5. 扩展存储：只列 `root` 的父目录下 `_tauritavern/extension-store` 的第一层目录名。不读包内文件。这些名字是存储命名空间，不并入已安装列表。
6. 打开原版应用：按钮「打开原版扩展环境」只在点击时生效。仅当 `runtime.GOOS == darwin` 且 `filepath.Clean(root)` 等于 `~/Library/Application Support/com.tauritavern.client/data/default-user` 时，执行 `/usr/bin/open -b com.tauritavern.client`。不解析符号链接。其他目录点击后只显示拒绝文案，不执行 `open`。

扫描不进入子目录，因此不会把 `extensions/<插件>/嵌套目录` 当成另一个插件。以 `.` 开头的目录和文件跳过。全局目录 `data/extensions/third-party` 不在本次读取范围内，页面不列。

界面字段来自清单白名单：`display_name`、`version`、`description`、`minimum_client_version`、`requires`、`dependencies`、`js`、`css`、`hooks` 的键。`version` 或 `display_name` 不是字符串时，版本显示「未声明」，名称回退到目录名。没有 `description` 时用途显示「清单未声明用途」。`js` / `css` 只记录是否声明了字符串或字符串数组，不读取入口文件，也不展示入口路径。`hooks` 只展示键名。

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
5. 自定义 `-data` 仍对应已安装的 `com.tauritavern.client`。对该 bundle 调用 `open` 会打开正式库的数据，而不是当前 `root`。路径不相等时按钮只提示「当前数据目录不是已安装 TauriTavern 的 default-user，未打开正式库」。
6. 符号链接即使指向正式 `default-user`，`filepath.Clean` 后也不相等，同样不调用 `open`。漏开正式库优先于误开正式库。

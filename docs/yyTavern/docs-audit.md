# 原 TauriTavern 文档审计

审计范围是 `docs/` 下除 `docs/yyTavern/` 既有文件以外的原 TauriTavern 文档。本文件记录证据与决定。业务代码、技能、许可证、根目录文档和 `docs/yyTavern/` 里已有的进度文档不在本次改动范围。

## 核对方式

- 列出 `docs/` 下 67 个 Markdown 文件，抽出相对链接与反引号中的 `*.md` 路径，对照工作区文件是否存在。
- 在源码、测试、脚本、`.github/`、`AGENTS.md`、`CONTRIBUTING.md`、`ExtensionDEV.md`、根 README 与 `default/skills/` 中检索这些文档路径。
- 将文档中的 `pnpm` / `cargo` 命令与 `package.json` 的 `scripts` 对照。
- Rust 工具链以 `src-tauri/Cargo.toml` 的 `rust-version = "1.95"` 为准。
- `scripts/builtin-skills/build-tt-docs.mjs` 按字节把一部分文档复制到 `default/skills/tt-docs/references/`。`tests/builtin-skills.test.mjs` 要求两边一致。该技能目录禁止在本线程修改。

## 仍被依赖、全部保留的文档

下列文档描述本仓库仍在运行的 WebView、插件、数据与权限路径，或被脚本、CI、技能和根文档点名。没有整篇删除。

| 文档 | 仍在使用的依据 |
| --- | --- |
| `BackendStructure.md`、`FrontendGuide.md` | `AGENTS.md`、`scripts/check-platform-identity.mjs`、`scripts/check-css-guardrails.mjs`、概念一致性技能 |
| `FrontendHostContract.md` | 宿主契约；`FrontendGuide.md` 与后端结构互相引用 |
| `API/`、`Agent/` | 扩展 API 与 Agent 行为；`CONTRIBUTING.md` 指向 `Agent/TestingStrategy.md`；页面代码指向 `API/Extension.md` 的上游永久链接 |
| `CurrentState/` 各模块说明 | 模块索引、crate 边界与实现快照。`WebHost.md` 被 `tests/webview/web-host-startup.test.mjs` 的维护注释点名；`WindowsDistribution.md` 被 `.github/workflows/winget-release.yml` 点名；`ThirdPartyExtensions.md` 被 `scripts/README.md` 点名；`iOSPolicy.md` 被 `.github/codex/skills/tauritavern-testflight-notes/SKILL.md` 点名；`OpenHarmonyDevelopment.md` 被 `scripts/README.md` 点名 |
| `AndroidDevelopment.md`、`iOSDevelopment.md`、`OpenHarmonyDevelopment.md` | 宿主在这些平台上的 WebView 与构建事实。平台不同本身不构成删除理由 |
| `TechStack.md` | 技术栈与 `pnpm run check` 等入口。所列 `check`、`test`、`test:contracts`、`test:dom`、`test:rust`、`test:perf`、`check:rust:dev`、`dev` 均存在于 `package.json` |
| `docs/images/` | 根 README 的中、英、日、俄、葡文本引用两张图 |
| `API/Migration.md` | 从 SillyTavern 扩展适配到宿主 `window.__TAURITAVERN__.api` 的说明，扩展作者入口 `API/README.md` 仍指向它 |

`AndroidDevelopment.md` 第 5 节是 Tauri `app_data_dir` 修复后的维护约定，对应的路径抽象仍在正文中，不作为失效迁移清单删除。

反引号里的 `output/main.md`、`output/previous_output.md` 是 Agent 工作区运行时路径，不是文档链接。

## 失效入口

这三份设计稿在当前树和 `git log --all` 中都不存在：

| 引用位置 | 目标 | 决定 |
| --- | --- | --- |
| `docs/AndroidDevelopment.md` 返回键一节 | `docs/AndroidBackNavigation.md` | 已删除该句。分层关闭方式已经写在同一节 |
| `docs/CurrentState/StartupOptimization.md` 文首 | `docs/StartupOptimizationPlan.md` | 已删除该句。该文已经声明自己只记录已落地行为 |
| `docs/CurrentState/DataDirectorySelection.md` 文首 | `docs/DataDirectorySelection.md` | 已移除该句，并同步技能镜像。见「已落实」 |

## 上游发布指引

这些文档写的是 TauriTavern 宿主自己的安装来源，证据如下：

- `CurrentState/UpdateChannels.md` 的检测地址是 `GET /repos/Darkatse/TauriTavern/releases/latest` 与 `releases/tags/Canary`。
- `CurrentState/LinuxRepository.md` 的软件源是 `https://packages.tauritavern.com`，签名身份是 `packages@tauritavern.com`。
- `CurrentState/WindowsDistribution.md` 的安装包来源是 GitHub Release，WinGet 包名为 `TauriTavern.TauriTavern`。`.github/workflows/winget-release.yml` 仍引用该文，说明这是宿主发布契约，不是过期草稿。

yyTavern 原生界面的构建记录在 `docs/yyTavern/README.md`。文档首页原先只称「TauriTavern 项目文档」，读者会把上述安装源当成 yyTavern 的下载入口。

决定：

- 重写 `docs/README.md`：yyTavern 进度只指向 `docs/yyTavern/README.md`，本页保留可查找的宿主文档索引，不复制进度、哈希或构建命令。
- 在 `LinuxRepository.md` 与 `WindowsDistribution.md` 的首段写明安装来源属于上游 TauriTavern 宿主，并把 yyTavern 构建指回 `docs/yyTavern/README.md`。正文里的源地址、包名、签名与工作流保持不变。
- `UpdateChannels.md` 首段已写明检测地址属于上游 `Darkatse/TauriTavern`，yyTavern 构建见 `docs/yyTavern/README.md`。源文档与技能镜像在同一次提交中更新。见「已落实」。

## 命令对照

`docs/` 里抽到的 `pnpm run` 入口都能在 `package.json` 的 `scripts` 中找到，包括 `android:dev:pilot`、`ios:dev:pilot`、`ohos`、`flatpak:build`、`check:platform`、`check:logging-boundaries`、`web:build`。没有发现两篇宿主文档给出互相矛盾的命令。

`docs/TechStack.md` 写 Rust stable / edition 2024，与 `src-tauri/Cargo.toml` 的 `rust-version = "1.95"` 一致，因此不改。`docs/yyTavern/README.md` 已改为以该 `rust-version` 为准。`native/Makefile` 不设置 `RUSTUP_TOOLCHAIN`。`nightly-2026-11-08` 只保留为当时的本机验收方式。见「已落实」。

## 已落实

下列三项原先待决，现已进入 `yy/macos`。

1. `docs/CurrentState/DataDirectorySelection.md` 文首指向不存在的 `docs/DataDirectorySelection.md` 的句子已删除。同一提交同步 `default/skills/tt-docs/references/CurrentState/DataDirectorySelection.md`。提交 `5b2681a6a09f31c71b50735c23479980cdd6ef3c`。
2. `docs/CurrentState/UpdateChannels.md` 首段已说明检测地址属于上游 `Darkatse/TauriTavern`，yyTavern 构建见 `docs/yyTavern/README.md`。同一提交同步 `default/skills/tt-docs/references/CurrentState/UpdateChannels.md`。提交 `326ae3a999dc7ea46a482ae02cd1bd3c7b84dc74`。两份被镜像的文档与技能副本逐字节相同。
3. `docs/yyTavern/README.md` 已改为以 `src-tauri/Cargo.toml` 的 `rust-version = "1.95"` 为准。`nightly-2026-11-08` 只记为当时的本机验收方式。提交 `4b7d8832dbd92aaf0564346a31e76a7ce47ede72`。

三处不存在设计稿的无效引用均已移除：

| 已删除的引用 | 提交 |
| --- | --- |
| `docs/AndroidDevelopment.md` 中的 `docs/AndroidBackNavigation.md` | `8672d80dc1b0aa2d76621d04e323a9599b3dad53` |
| `docs/CurrentState/StartupOptimization.md` 中的 `docs/StartupOptimizationPlan.md` | `9822165121c2a4c41f984c0224e8b2c7ec8143ee` |
| `docs/CurrentState/DataDirectorySelection.md` 中的 `docs/DataDirectorySelection.md` | `5b2681a6a09f31c71b50735c23479980cdd6ef3c` |

没有足够证据删除整篇仍被依赖的技术资料。平台不同、日期、语言、缺少入链和站点暂时不可达，都不作为整篇删除的理由。上游发布文档保留正文中的源地址、包名、签名与工作流，只在首段标明安装来源属于上游 TauriTavern 宿主。启动优化不在 `tt-docs` 镜像清单内，因此只改了源文档。Linux 软件源与 Windows 安装包同样不在该镜像清单内。

## 已执行

分支 `yy/macos`，未推送。

| 提交 | 路径 |
| --- | --- |
| `aeab6cd92d8f07d4636b5ddbbe854a3811278fd4` | `docs/yyTavern/docs-audit.md` |
| `9e838d2ec76aa5ab7ec50be0631e49f40b8d471e` | `docs/README.md` |
| `8672d80dc1b0aa2d76621d04e323a9599b3dad53` | `docs/AndroidDevelopment.md` |
| `9822165121c2a4c41f984c0224e8b2c7ec8143ee` | `docs/CurrentState/StartupOptimization.md` |
| `da8fdb7e7286a48f9c9e206276ca396546f0e4fa` | `docs/CurrentState/LinuxRepository.md` |
| `06cc76c418c9cdff905b8142ddc75e7c7a77772e` | `docs/CurrentState/WindowsDistribution.md` |
| `5b2681a6a09f31c71b50735c23479980cdd6ef3c` | `docs/CurrentState/DataDirectorySelection.md` 与技能镜像 |
| `326ae3a999dc7ea46a482ae02cd1bd3c7b84dc74` | `docs/CurrentState/UpdateChannels.md` 与技能镜像 |
| `4b7d8832dbd92aaf0564346a31e76a7ce47ede72` | `docs/yyTavern/README.md` |

上述提交均在 `yy/macos`。当前树中不存在 `docs/AndroidBackNavigation.md`、`docs/StartupOptimizationPlan.md`、`docs/DataDirectorySelection.md`。CurrentState、Android 开发文档和 `default/skills/tt-docs/references/` 不再把这三份当作文档链接。`git diff --check` 对当时已提交的改动无输出。在 `4b7d8832dbd92aaf0564346a31e76a7ce47ede72` 上运行 `node --test tests/builtin-skills.test.mjs`，2 项通过。两份镜像文档与源文档逐字节相同。

## 明确不删除

未因平台、日期、语言或缺少入链删除任何文件。没有足够证据删除整篇仍在使用的技术资料。Android、iOS、OpenHarmony、Linux、Windows、更新渠道、授权、安全模式、历史实现决策和上游 API 说明全部保留。外部 URL 是否仍可访问未逐条请求；站点暂时不可达不作为删除证据。

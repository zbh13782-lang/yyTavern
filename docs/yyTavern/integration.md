# 导航集成顺序与接口测试

本文只记录主树 `yy/macos` 上已合入的两个固定提交，以及随后接入的第三项导航。`yy/bridge` 未合入。`handoff.md` 不在本文范围。

## 顺序

共同基点 `746dd5c`。合入前主树为 `641298a`。两次都先用 `git merge-tree --write-tree --name-only` 确认无冲突，再用 `git merge --no-ff`。未暂存其他线程已改的 `docs/yyTavern/README.md`、`verification.md`、`handoff.md`、`roadmap.md`、`native/reader_test.go`。

| 顺序 | 合入提交 | 合并提交 | 内容 |
| --- | --- | --- | --- |
| 1 | `620375d` | `426b1b1` | 顶部分段「会话 / 资源」，`resourcesPage(root)` 按需首访，切页保留会话与资源状态 |
| 2 | `ec3908b` | `aa94a85` | `pluginsPage(root)`，只列已安装扩展与启用状态，临时目录不打开正式库 |

导航第三项在上述两次合并之后改 `native/navigation.go` 与 `native/navigation_test.go`，提交 `0654889`。

## 接口

`main` 仍只调用 `navigate(root, helper)`。分段为「会话」「资源」「插件」，对应下标 0、1、2。

- 0：进入时创建 `library(root, helper)`。
- 1：第一次切到「资源」才创建 `resourcesPage(root)`。
- 2：第一次切到「插件」才创建 `pluginsPage(root)`。

已创建的页面放在 `Hidden` 列里。离开页面只隐藏，不拆掉。滚动、选中项、草稿，以及插件页里点击「打开原版扩展环境」后的拒绝文案，切回后仍在。

`pluginsPage` 只接收当前 `root`。测试使用 `t.TempDir()`，路径不是正式 `default-user`，点击按钮只显示「当前数据目录不是已安装 TauriTavern 的 default-user，未打开正式库」，不执行 `open`。

## 测试

`TestNavigationKeepsPages` 在临时目录写入真实 JSONL、世界书和一份扩展清单，用 `ui.NewTester` 无窗驱动 `navigate`。覆盖：

- 首屏只有会话；资源和插件正文在第一次进入前不出现。
- 进入资源页后插件清单仍不出现。
- 会话滚动、选中项和草稿在切到资源、插件后再返回时保留。
- 资源选中项在切到插件后再返回时保留。
- 插件清单、计数和拒绝文案在切走再返回时保留。
- 界面不出现清单脚本、`settings.json` 中的测试密钥，也不出现「已请求打开 com.tauritavern.client」。
- 860×560 下主导航仍可见，会话页仍铺满剩余高度。

命令：

```bash
cd native && GOSUMDB=sum.golang.org gofmt -w navigation.go navigation_test.go && GOSUMDB=sum.golang.org go vet ./... && GOSUMDB=sum.golang.org go test -count=1 ./...
```

完整 `pnpm run check`、最终合并与打包不在本次。本机没有完整 Xcode，`actool` 契约测试的失败留到下一轮原样保留，不跳过、不改测试、不安装 Xcode。

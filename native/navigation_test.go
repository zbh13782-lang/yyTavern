package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNavigationKeepsPages(t *testing.T) {
	root := t.TempDir()
	var raw strings.Builder
	raw.WriteString("{}\n")
	for i := range 40 {
		text := fmt.Sprintf("中段 %d", i)
		if i == 0 {
			text = "首段标记"
		}
		if i == 39 {
			text = "末段标记"
		}
		fmt.Fprintf(&raw, `{"name":"青岚","mes":"%s"}`+"\n", text)
	}
	longPath := writeChat(t, root, "chats/青岚/沿河漫步.jsonl", raw.String())
	writeChat(t, root, "chats/北岸/短会话.jsonl", "{}\n{\"mes\":\"晚安独有\"}")
	newer := time.Now().Add(time.Minute)
	if err := os.Chtimes(longPath, newer, newer); err != nil {
		t.Fatal(err)
	}
	writePluginFile(t, root, "extensions/Keep/manifest.json", `{"display_name":"导航扩展","version":"3.1.0","description":"导航页说明","js":"index.js"}`)
	writePluginFile(t, root, "extensions/Keep/index.js", "SECRET_NAV_SCRIPT")
	writePluginFile(t, root, "settings.json", `{"apiKey":"SECRET_NAV_SETTINGS","extension_settings":{"disabledExtensions":[]}}`)
	writeTempFile(t, root, "worlds/甲书.json", []byte(`{"name":"甲书详情","entries":{"0":{"comment":"甲条","key":["甲"],"content":"甲正文"}}}`))
	olderBook := writeTempFile(t, root, "worlds/乙书.json", []byte(`{"name":"乙书详情","entries":{"0":{"comment":"乙条","key":["乙"],"content":"乙正文"}}}`))
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(olderBook, past, past); err != nil {
		t.Fatal(err)
	}

	w := ui.NewTester(func() { navigate(root, helperPath) }, 1160, 820)
	defer w.Close()
	click := func(label string) {
		t.Helper()
		if err := w.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, w, "40 条消息")
	if w.HasExactText("资源库") || w.HasExactText("甲书") || w.HasExactText("甲书详情") || w.HasExactText("导航扩展") || w.HasExactText("扩展") {
		t.Fatal("资源页或插件页在首次进入前已经读取")
	}
	if !w.HasExactText("末段标记") || w.HasExactText("首段标记") {
		t.Fatal("会话未停在列表末尾")
	}
	refresh, ok := w.Find("刷新会话")
	if !ok || refresh.Y < 640 {
		t.Fatalf("会话页未铺满剩余高度：%v", refresh)
	}
	click("搜索消息")
	w.Type("#0")
	w.Key(0, ui.KeyEnter)
	if !w.HasExactText("首段标记") || w.HasExactText("末段标记") {
		t.Fatal("未能滚到首段")
	}
	click("草稿")
	w.Type("跨页草稿")
	click("资源")
	waitFor(t, w, "资源库")
	waitFor(t, w, "甲书详情")
	if w.HasExactText("首段标记") || w.HasExactText("跨页草稿") || w.HasExactText("沿河漫步") {
		t.Fatal("切到资源页后会话内容仍可见")
	}
	if w.HasExactText("导航扩展") || w.HasExactText("已安装 1") {
		t.Fatal("进入资源页后插件页已被读取")
	}
	click("乙书")
	waitFor(t, w, "乙书详情")
	click("会话")
	waitFor(t, w, "40 条消息")
	if !w.HasExactText("首段标记") || w.HasExactText("末段标记") {
		t.Fatal("返回会话后滚动位置未保留")
	}
	if !w.HasExactText("沿河漫步") || w.HasExactText("晚安独有") {
		t.Fatal("返回会话后选中项未保留")
	}
	w.SetClipboard("")
	click("复制草稿")
	if w.Clipboard() != "跨页草稿" {
		t.Fatalf("返回会话后草稿为 %q", w.Clipboard())
	}
	click("资源")
	waitFor(t, w, "乙书详情")
	if w.HasExactText("甲书详情") {
		t.Fatal("返回资源页后选中项未保留")
	}
	click("插件")
	waitFor(t, w, "导航扩展")
	waitFor(t, w, "3.1.0")
	if !w.HasExactText("已安装 1") || !w.HasExactText("已启用 1") || !w.HasExactText("已验证 0") {
		t.Fatalf("插件页计数不正确：%v", w.Texts())
	}
	if w.HasExactText("首段标记") || w.HasExactText("跨页草稿") || w.HasExactText("乙书详情") {
		t.Fatal("切到插件页后其他页内容仍可见")
	}
	for _, marker := range []string{"SECRET_NAV_SCRIPT", "SECRET_NAV_SETTINGS", "已请求打开 com.tauritavern.client"} {
		if w.HasText(marker) {
			t.Fatalf("插件页出现 %s", marker)
		}
	}
	refusal := "当前不是标准默认目录，未启动已安装的 TauriTavern"
	beforeRefusal := exactCount(w, refusal)
	click("打开原版扩展环境")
	waitFor(t, w, refusal)
	if exactCount(w, refusal) != beforeRefusal+1 {
		t.Fatalf("点击后拒绝文案数量 %d", exactCount(w, refusal))
	}
	if w.HasText("已请求打开 com.tauritavern.client") {
		t.Fatal("临时目录触发了打开正式应用")
	}
	click("会话")
	waitFor(t, w, "40 条消息")
	if !w.HasExactText("首段标记") || w.HasExactText("导航扩展") {
		t.Fatal("从插件页返回会话后状态未保留")
	}
	click("插件")
	if exactCount(w, refusal) != beforeRefusal+1 {
		t.Fatal("返回插件页后拒绝文案未保留")
	}
	if !w.HasExactText("导航扩展") || !w.HasExactText("3.1.0") {
		t.Fatal("返回插件页后清单未保留")
	}
	click("资源")
	waitFor(t, w, "乙书详情")
	if w.HasExactText("甲书详情") || w.HasExactText("导航扩展") {
		t.Fatal("从插件页返回资源页后选中项未保留")
	}
	w.Resize(860, 560)
	if _, ok := w.Find("主导航"); !ok {
		t.Fatal("最小窗口下主导航不可见")
	}
	click("会话")
	waitFor(t, w, "首段标记")
	refresh, ok = w.Find("刷新会话")
	if !ok || refresh.Y < 400 || refresh.Y > 560 {
		t.Fatalf("860×560 下会话页未铺满：%v", refresh)
	}
}

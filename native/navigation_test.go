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
	if w.HasExactText("资源库") || w.HasExactText("甲书") || w.HasExactText("甲书详情") {
		t.Fatal("资源页在首次进入前已经读取")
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

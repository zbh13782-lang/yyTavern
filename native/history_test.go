package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const helperPath = "../src-tauri/target/release/yy-history"

func writeChat(t *testing.T, root, rel, content string) string {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSnapshot(t *testing.T) {
	root := t.TempDir()
	path := writeChat(t, root, "group chats/群聊.jsonl", " \uFEFF\r\n{}\r\n\n"+`{"mes":"你好","is_user":true,"extra":{"unknown":"保留"}}`+"\r\n"+`{"mes":"回复","role":"tool","name":"工具","send_date":"今天"}`)
	items, err := catalog(root)
	if err != nil || len(items) != 1 || items[0].Path != path {
		t.Fatal(items, err)
	}
	history, err := readHistory(t.Context(), helperPath, path)
	if err != nil {
		t.Fatal(err)
	}
	if history.Total != 2 || history.Messages[0].Role != "user" || history.Messages[0].Text != "你好" || history.Messages[1] != (message{Index: 1, Role: "tool", Name: "工具", Text: "回复", SendDate: "今天"}) {
		t.Fatalf("%+v", history)
	}
	standalone := writeChat(t, root, "chats/短篇.jsonl", "{}\n"+`{"mes":"original","extra":{"display_text":"译文"}}`)
	items, err = catalog(root)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	translated, err := readHistory(t.Context(), helperPath, standalone)
	if err != nil || translated.Total != 1 || translated.Messages[0].Text != "译文" {
		t.Fatal(translated, err)
	}
	for _, bad := range []string{"{}\n{\"mes\":\"正常\"}\n{", "{\"chat_metadata\":{\"integrity\":false}}\n{}", "{}\n[]", "{}\n{\"mes\":1}"} {
		p := writeChat(t, root, "chats/角色/损坏.jsonl", bad)
		if data, err := readHistory(t.Context(), helperPath, p); err == nil || data != nil {
			t.Fatal("损坏的存档产生了部分历史")
		}
	}
}

func waitFor(t *testing.T, w *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !w.HasExactText(text) {
		if time.Now().After(deadline) {
			t.Fatalf("未显示 %q，当前显示 %v", text, w.Texts())
		}
		if w.FrameRequested() {
			w.Frame()
		} else {
			runtime.Gosched()
		}
	}
}

func TestReader(t *testing.T) {
	root := t.TempDir()
	var raw strings.Builder
	raw.WriteString("{}\n")
	for i := range 1245 {
		fmt.Fprintf(&raw, `{"name":"青岚","mes":"第 %d 段。%s","extra":{"memo":"%s"}}`+"\n", i, strings.Repeat("在河畔散步，远处是山。", 1+i%12), strings.Repeat("x", 3600))
	}
	writeChat(t, root, "chats/北岸/短会话.jsonl", "{}\n{\"mes\":\"晚安\"}")
	path := writeChat(t, root, "chats/青岚/沿河漫步.jsonl", raw.String())
	newer := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, newer, newer); err != nil {
		t.Fatal(err)
	}
	w := ui.NewTester(func() { library(root, helperPath) }, 1160, 820)
	defer w.Close()
	click := func(label string) {
		t.Helper()
		if err := w.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, w, "1245 条消息")
	if !w.HasExactText("#1244") || w.HasExactText("#0") {
		t.Fatalf("未从末尾按需显示，末条 %t，首条 %t", w.HasExactText("#1244"), w.HasExactText("#0"))
	}
	click("搜索消息")
	w.Type("#334")
	w.Key(0, ui.KeyEnter)
	if box, ok := w.Find("#334"); !ok || box.Y < 0 || box.Y > 650 {
		t.Fatalf("定位楼层失败 %v", box)
	}
	click("复制第 334 楼")
	if !strings.HasPrefix(w.Clipboard(), "第 334 段。") {
		t.Fatal("复制了错误的楼层")
	}
	click("最新")
	if !w.HasExactText("#1244") {
		t.Fatal("未返回最新消息")
	}
	w.Resize(860, 560)
	w.SetDark(true)
	click("草稿")
	w.Compose("nihao", 5)
	w.Type("你好")
	click("预览")
	click("复制草稿")
	if w.Clipboard() != "你好" {
		t.Fatalf("输入内容 %q", w.Clipboard())
	}
	click("短会话")
	waitFor(t, w, "1 条消息")
	if w.HasExactText("你好") {
		t.Fatal("切换会话后草稿混入其他会话")
	}
	w.SetClipboard("")
	click("沿河漫步")
	waitFor(t, w, "1245 条消息")
	click("复制草稿")
	if w.Clipboard() != "你好" {
		t.Fatal("原会话草稿未保留")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != raw.String() {
		t.Fatal("原始存档有变动", err)
	}
}

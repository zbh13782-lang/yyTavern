package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func readerOwnedWrites(w *ui.Tester) []string {
	var out []string
	for _, at := range w.OwnedWrites() {
		if strings.Contains(at, "reader.go") {
			out = append(out, at)
		}
	}
	return out
}

func TestReaderSearchScroll(t *testing.T) {
	root := t.TempDir()
	writeChat(t, root, "chats/北岸/短会话.jsonl", "{}\n{\"mes\":\"晚安\"}")
	var raw strings.Builder
	raw.WriteString("{}\n")
	for i := range 40 {
		fmt.Fprintf(&raw, "{\"name\":\"青岚\",\"mes\":\"第 %d 段河风。\"}\n", i)
	}
	path := writeChat(t, root, "chats/青岚/沿河.jsonl", raw.String())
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
	waitFor(t, w, "40 条消息")
	if got := readerOwnedWrites(w); len(got) > 0 {
		t.Fatalf("打开会话时写入 signal：%v", got)
	}
	if !w.HasExactText("#39") || w.HasExactText("#0") {
		t.Fatalf("未从末尾按需显示，末条 %t，首条 %t", w.HasExactText("#39"), w.HasExactText("#0"))
	}

	click("搜索消息")
	w.Type("#3")
	w.Key(0, ui.KeyEnter)
	if box, ok := w.Find("#3"); !ok || box.Y < 0 || box.Y > 650 {
		t.Fatalf("楼层不在视口 %v", box)
	}
	if !w.HasExactText("1 / 1") {
		t.Fatalf("楼层搜索状态 %v", w.Texts())
	}
	marks := len(w.Remakes())
	w.Type("0")
	if w.HasExactText("1 / 1") {
		t.Fatal("查询变化后仍保留上一次状态")
	}
	if got := len(w.Remakes()); got != marks {
		t.Fatalf("查询变化重建了界面 %d 次", got-marks)
	}
	w.Key(0, ui.KeyEnter)
	if box, ok := w.Find("#30"); !ok || box.Y < 0 || box.Y > 650 {
		t.Fatalf("新楼层不在视口 %v", box)
	}
	if !w.HasExactText("1 / 1") {
		t.Fatalf("新楼层状态 %v", w.Texts())
	}

	w.Key(ui.Cmd, ui.KeyA)
	w.Type("河风")
	if w.HasExactText("1 / 1") {
		t.Fatal("替换查询后仍保留楼层状态")
	}
	w.Key(0, ui.KeyEnter)
	waitFor(t, w, "1 / 40")
	click("下一个")
	if !w.HasExactText("2 / 40") {
		t.Fatalf("下一条状态 %v", w.Texts())
	}
	click("上一个")
	if !w.HasExactText("1 / 40") {
		t.Fatalf("上一条状态 %v", w.Texts())
	}
	click("搜索消息")
	w.Key(ui.Cmd, ui.KeyA)
	w.Type("外")
	if w.HasExactText("1 / 40") {
		t.Fatal("替换查询后仍保留正文状态")
	}
	w.Key(0, ui.KeyEnter)
	waitFor(t, w, "无结果")
	click("最新")
	if w.HasExactText("无结果") || !w.HasExactText("#39") {
		t.Fatalf("清除后状态 %t，末条 %t", w.HasExactText("无结果"), w.HasExactText("#39"))
	}

	for range 40 {
		if !w.HasExactText("#39") {
			break
		}
		w.Scroll(ui.Point{X: 700, Y: 400}, 0, -400)
	}
	if w.HasExactText("#39") {
		t.Fatal("滚动后仍停在末条")
	}
	click("最新")
	if !w.HasExactText("#39") || w.HasExactText("#0") {
		t.Fatal("未回到末条")
	}

	click("草稿")
	w.Type("留着")
	click("短会话")
	waitFor(t, w, "1 条消息")
	for range 20 {
		if w.FrameRequested() {
			w.Frame()
		} else {
			runtime.Gosched()
		}
	}
	if w.HasExactText("1 / 40") {
		t.Fatal("切换会话后仍显示上一次正文搜索")
	}
	if w.HasExactText("留着") {
		t.Fatal("切换会话后草稿混入其他会话")
	}
	w.SetClipboard("")
	click("沿河")
	waitFor(t, w, "40 条消息")
	click("复制草稿")
	if w.Clipboard() != "留着" {
		t.Fatalf("原会话草稿 %q", w.Clipboard())
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != raw.String() {
		t.Fatal("原始存档有变动", err)
	}
	if got := readerOwnedWrites(w); len(got) > 0 {
		t.Fatalf("交互后写入 signal：%v", got)
	}
}

func TestReaderFloorFollowsMessageIndex(t *testing.T) {
	messages := make([]message, 40)
	for i := range messages {
		messages[i] = message{Index: 1000 + i, Name: "青岚", Role: "assistant", Text: "普通句子"}
	}
	messages[0].Text = "沿河标记"
	messages[2].Text = "芦苇标记"
	messages[5].Text = "不应出现"
	w := ui.NewTester(func() {
		ui.Column().Style(fill).Children(func() {
			reader(messages, ui.NewSignal(""))
		})
	}, 900, 820)
	defer w.Close()
	if got := readerOwnedWrites(w); len(got) > 0 {
		t.Fatalf("打开时写入 signal：%v", got)
	}
	if !w.HasExactText("#1039") || w.HasExactText("#1000") {
		t.Fatalf("未从末尾显示，末条 %t 首条 %t", w.HasExactText("#1039"), w.HasExactText("#1000"))
	}
	if err := w.Click("搜索消息"); err != nil {
		t.Fatal(err)
	}
	w.Type("#5")
	w.Key(0, ui.KeyEnter)
	if !w.HasExactText("无结果") || !w.HasExactText("#1039") || w.HasExactText("不应出现") {
		t.Fatalf("楼层 5 的显示 %v", w.Texts())
	}
	w.Key(ui.Cmd, ui.KeyA)
	w.Type("#1002")
	if w.HasExactText("无结果") {
		t.Fatal("查询变化后仍保留上一次状态")
	}
	w.Key(0, ui.KeyEnter)
	if box, ok := w.Find("芦苇标记"); !ok || box.Y < 0 || box.Y > 650 {
		t.Fatalf("原始楼层不在视口 %v", box)
	}
	if !w.HasExactText("1 / 1") || w.HasExactText("#1039") {
		t.Fatalf("楼层跳转后显示 %v", w.Texts())
	}
	if err := w.Click("最新"); err != nil {
		t.Fatal(err)
	}
	if w.HasExactText("1 / 1") || !w.HasExactText("#1039") || w.HasExactText("芦苇标记") {
		t.Fatal("未回到末条")
	}
	if err := w.Click("搜索消息"); err != nil {
		t.Fatal(err)
	}
	w.Key(ui.Cmd, ui.KeyA)
	w.Type("沿河标记")
	w.Key(0, ui.KeyEnter)
	waitFor(t, w, "1 / 1")
	if box, ok := w.Find("#1000"); !ok || box.Y < 0 || box.Y > 650 {
		t.Fatalf("正文命中未滚到原始楼层 %v", box)
	}
	if w.HasExactText("#1039") {
		t.Fatal("正文命中后仍停在末条")
	}
}

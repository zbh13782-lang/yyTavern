package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func surfaceOwnedWrites(w *ui.Tester) []string {
	var out []string
	for _, at := range w.OwnedWrites() {
		if strings.Contains(at, "surface.go") {
			out = append(out, at)
		}
	}
	return out
}

func clickSurface(t *testing.T, w *ui.Tester, label string) {
	t.Helper()
	if err := w.Click(label); err != nil {
		t.Fatal(err)
	}
}

func TestSurfaceRows(t *testing.T) {
	assistant := "**重点**\n\n[站点](https://example.com/a)\n\n[跑](javascript:alert(1))\n\n![河岸](https://example.com/a.png)\n\n<script>alert(1)</script>"
	messages := []message{
		{Index: 0, Role: "user", Text: "**用户重点**", SendDate: "三月"},
		{Index: 1, Role: "assistant", Name: "青岚", Text: assistant},
		{Index: 2, Role: "system", Text: "系统提示"},
		{Index: 3, Role: "tool", Text: "工具结果"},
	}
	view := newMessageSurface()
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(toolbar).Children(func() { view.PlainToggle() })
			view.Show(messages, nil)
		})
	}, 1160, 1400)
	defer w.Close()

	if got := surfaceOwnedWrites(w); len(got) > 0 {
		t.Fatalf("打开消息行时写入 signal：%v", got)
	}
	for _, text := range []string{"我", "用户", "#0", "用户重点", "三月", "青岚", "角色", "#1", "系统", "#2", "系统提示", "工具", "#3", "工具结果", "重点", "河岸"} {
		if !w.HasText(text) {
			t.Fatalf("缺少 %q，当前 %v", text, w.Texts())
		}
	}
	if w.HasText("**用户重点**") || w.HasText("**重点**") {
		t.Fatalf("Markdown 仍显示标记 %v", w.Texts())
	}
	if !w.HasText("<script>") {
		t.Fatalf("脚本标签未按文本显示 %v", w.Texts())
	}
	clickSurface(t, w, "站点")
	clickSurface(t, w, "跑")
	if urls := w.OpenedURLs(); len(urls) != 0 {
		t.Fatalf("打开了链接 %v", urls)
	}
	clickSurface(t, w, "复制第 1 楼")
	if got := w.Clipboard(); got != assistant {
		t.Fatalf("复制正文 %q", got)
	}

	clickSurface(t, w, "纯文本")
	if !w.Checked("纯文本") || !w.HasText("**用户重点**") || !w.HasText("**重点**") {
		t.Fatalf("纯文本未显示标记，勾选 %t，当前 %v", w.Checked("纯文本"), w.Texts())
	}
	clickSurface(t, w, "复制第 0 楼")
	if got := w.Clipboard(); got != messages[0].Text {
		t.Fatalf("纯文本复制 %q", got)
	}
	clickSurface(t, w, "纯文本")
	if w.Checked("纯文本") || w.HasText("**用户重点**") {
		t.Fatal("再次点击后仍为纯文本")
	}
}

func TestSurfaceLongText(t *testing.T) {
	var body strings.Builder
	body.WriteString("起点甲\n")
	line := strings.Repeat("河岸", 20) + "\n"
	for range 900 {
		body.WriteString(line)
	}
	body.WriteString("终点乙")
	full := body.String()
	chunks := splitSurfaceText(full)
	if len(chunks) < 3 || strings.Contains(chunks[0], "终点乙") || !strings.Contains(chunks[0], "起点甲") {
		t.Fatalf("长正文未分成可滚动的片段 %d", len(chunks))
	}

	messages := make([]message, 0, 42)
	messages = append(messages, message{Index: 0, Role: "assistant", Name: "甲", Text: full})
	messages = append(messages, message{Index: 1, Role: "user", Name: "乙", Text: "目标楼正文"})
	for i := 2; i <= 40; i++ {
		messages = append(messages, message{Index: i, Role: "assistant", Text: fmt.Sprintf("短楼 %d", i)})
	}
	view := newMessageSurface()
	w := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(toolbar).Children(func() {
				ui.Button("到开头").OnClick(func() { view.ScrollTo(0) })
				ui.Button("定位").OnClick(func() { view.ScrollTo(1) })
				ui.Button("到底").OnClick(func() { view.ScrollToEnd() })
			})
			view.Show(messages, nil)
		})
	}, 1160, 820)
	defer w.Close()

	if !w.HasExactText("#40") || w.HasExactText("#0") || w.HasText("起点甲") || w.HasText("终点乙") {
		t.Fatalf("未从末尾按需显示，末条 %t，首条 %t，起点 %t，终点 %t",
			w.HasExactText("#40"), w.HasExactText("#0"), w.HasText("起点甲"), w.HasText("终点乙"))
	}
	for range 40 {
		if !w.HasExactText("#40") {
			break
		}
		w.Scroll(ui.Point{X: 700, Y: 400}, 0, -400)
	}
	if w.HasExactText("#40") {
		t.Fatal("滚动后仍停在末条")
	}
	clickSurface(t, w, "到底")
	if !w.HasExactText("#40") || w.HasText("起点甲") {
		t.Fatal("未回到末条")
	}

	clickSurface(t, w, "定位")
	if !w.HasText("目标楼正文") {
		t.Fatalf("未滚到目标楼 %v", w.Texts())
	}
	clickSurface(t, w, "到开头")
	if !w.HasText("起点甲") || w.HasText("终点乙") {
		t.Fatalf("长正文开头未挂载或结尾仍挂载，起点 %t，终点 %t", w.HasText("起点甲"), w.HasText("终点乙"))
	}
	clickSurface(t, w, "复制第 0 楼")
	if got := w.Clipboard(); got != full {
		t.Fatalf("复制长度 %d，原文 %d", len(got), len(full))
	}
}

func TestSurfaceTextParts(t *testing.T) {
	code := strings.Repeat("码码码码码码码码码码\n", 900)
	fence := "前文\n```go\n" + code + "```\n后文"
	plain := "前文\n" + code + "后文"
	cases := []string{
		"你好",
		strings.Repeat("河岸行\n", 3000),
		strings.Repeat("字", 20000),
		strings.Repeat("字🙂", 10000),
		fence,
		strings.Repeat("甲", 3000) + "`" + strings.Repeat("乙", 30000),
		"```\n" + strings.Repeat("内\n", 20000) + "```\n尾",
	}
	for _, text := range cases {
		parts := splitSurfaceText(text)
		if strings.Join(parts, "") != text {
			t.Fatalf("片段拼接长度 %d，原文 %d", len(strings.Join(parts, "")), len(text))
		}
		for _, part := range parts {
			if !utf8.ValidString(part) || utf8.RuneCountInString(part) > surfacePartBytes*4 {
				t.Fatalf("片段无效或超过上限 %d", utf8.RuneCountInString(part))
			}
		}
	}
	held := false
	for _, part := range splitSurfaceText(fence) {
		if strings.Contains(part, "```go\n"+code+"```") {
			held = true
		}
	}
	if !held {
		t.Fatal("围栏内被切开")
	}
	if parts := splitSurfaceText(plain); len(parts) < 2 {
		t.Fatal("去掉围栏的对照正文没有切开")
	}
	if parts := splitSurfaceText(strings.Repeat("河岸行\n", 3000)); len(parts) < 2 {
		t.Fatal("超长换行正文没有切开")
	}
}

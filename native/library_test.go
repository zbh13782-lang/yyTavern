package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLibraryCatalogRetry(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "user")
	chats := filepath.Join(root, "chats")
	t.Cleanup(func() { _ = os.Chmod(chats, 0o755) })

	w := ui.NewTester(func() { navigate(root, helperPath) }, 1160, 820)
	defer w.Close()
	click := func(label string) {
		t.Helper()
		if err := w.Click(label); err != nil {
			t.Fatal(err)
		}
	}

	waitFor(t, w, "重试")
	if !w.HasText("读取会话目录失败") {
		t.Fatalf("缺少失败提示：%v", w.Texts())
	}
	if w.HasExactText("刷新会话") {
		t.Fatal("目录不存在时仍显示刷新会话")
	}

	writeChat(t, root, "chats/青岚/沿河.jsonl", "{}\n{\"mes\":\"目录已恢复\",\"is_user\":true}\n")
	writeTempFile(t, root, "worlds/甲书.json", []byte(`{"name":"甲书详情","entries":{"0":{"comment":"甲条","key":["甲"],"content":"甲正文"}}}`))
	olderBook := writeTempFile(t, root, "worlds/乙书.json", []byte(`{"name":"乙书详情","entries":{"0":{"comment":"乙条","key":["乙"],"content":"乙正文"}}}`))
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(olderBook, past, past); err != nil {
		t.Fatal(err)
	}
	writePluginFile(t, root, "extensions/Retry/manifest.json", `{"display_name":"重试扩展","version":"1.0.0","js":"index.js"}`)
	writePluginFile(t, root, "settings.json", `{"extension_settings":{"disabledExtensions":[]}}`)

	click("重试")
	waitFor(t, w, "1 条消息")
	waitFor(t, w, "目录已恢复")
	click("草稿")
	w.Type("留着")

	click("资源")
	waitFor(t, w, "甲书详情")
	click("乙书")
	waitFor(t, w, "乙书详情")
	click("插件")
	waitFor(t, w, "重试扩展")
	beforeRefusal := exactCount(w, launchWrongRoot)
	if beforeRefusal < 1 {
		t.Fatal("临时目录未显示拒绝打开")
	}
	click("打开原版扩展环境")
	waitFor(t, w, launchWrongRoot)
	if exactCount(w, launchWrongRoot) != beforeRefusal+1 {
		t.Fatalf("点击后拒绝文案数量 %d", exactCount(w, launchWrongRoot))
	}
	if w.HasText("已请求打开 com.tauritavern.client") {
		t.Fatal("临时目录触发了打开正式应用")
	}

	click("会话")
	waitFor(t, w, "目录已恢复")
	w.SetClipboard("")
	click("复制草稿")
	if w.Clipboard() != "留着" {
		t.Fatalf("跨页后草稿为 %q", w.Clipboard())
	}

	if err := os.Chmod(chats, 0); err != nil {
		t.Fatal(err)
	}
	click("刷新会话")
	waitFor(t, w, "重试")
	if !w.HasText("读取会话目录失败") {
		t.Fatalf("权限失败后缺少提示：%v", w.Texts())
	}
	if w.HasExactText("刷新会话") || w.HasExactText("目录已恢复") {
		t.Fatal("读取失败后仍停留在会话列表")
	}

	click("资源")
	waitFor(t, w, "乙书详情")
	if w.HasExactText("甲书详情") {
		t.Fatal("会话读取失败后资源选中项被重置")
	}
	click("插件")
	if exactCount(w, launchWrongRoot) != beforeRefusal+1 {
		t.Fatal("返回插件页后拒绝文案未保留")
	}
	if w.HasText("已请求打开 com.tauritavern.client") {
		t.Fatal("返回插件页后触发了打开正式应用")
	}
	if !w.HasExactText("重试扩展") {
		t.Fatal("会话读取失败后插件页被重置")
	}
	click("会话")
	waitFor(t, w, "重试")

	if err := os.Chmod(chats, 0o755); err != nil {
		t.Fatal(err)
	}
	click("重试")
	waitFor(t, w, "目录已恢复")
	w.SetClipboard("")
	click("复制草稿")
	if w.Clipboard() != "留着" {
		t.Fatalf("重试后草稿为 %q", w.Clipboard())
	}
	click("资源")
	waitFor(t, w, "乙书详情")
	if w.HasExactText("甲书详情") {
		t.Fatal("重试后资源选中项被重置")
	}
	click("插件")
	if exactCount(w, launchWrongRoot) != beforeRefusal+1 {
		t.Fatal("返回插件页后拒绝文案未保留")
	}
	if w.HasText("已请求打开 com.tauritavern.client") {
		t.Fatal("返回插件页后触发了打开正式应用")
	}
	if !w.HasExactText("重试扩展") {
		t.Fatal("重试后插件页被重置")
	}
}

func TestLongSessionSearchWorst(t *testing.T) {
	path, size := writeLongChineseJSONL(t)
	data, err := readHistory(t.Context(), helperPath, path)
	if err != nil {
		t.Fatal(err)
	}
	if data.Total != 1245 || len(data.Messages) != 1245 {
		t.Fatalf("条数 total=%d len=%d", data.Total, len(data.Messages))
	}
	queries := []struct {
		name string
		q    string
		want int
	}{
		{"未出现", "这段文字不会出现在合成正文里", 0},
		{"每条都含", "河风穿过芦苇", 1245},
		{"只在末条", "第 1244 段", 1},
		{"楼层", "#1244", 1},
	}
	const rounds = 5
	var worst time.Duration
	var worstName string
	for _, query := range queries {
		var max time.Duration
		var got []int
		for range rounds {
			start := time.Now()
			got = findMessages(data.Messages, query.q)
			if elapsed := time.Since(start); elapsed > max {
				max = elapsed
			}
		}
		if len(got) != query.want {
			t.Fatalf("%s 命中 %d，预期 %d", query.name, len(got), query.want)
		}
		t.Logf("search name=%s rounds=%d max=%s bytes=%d messages=1245", query.name, rounds, max, size)
		if max > worst {
			worst = max
			worstName = query.name
		}
	}
	t.Logf("worst name=%s max=%s bytes=%d messages=1245 rounds=%d", worstName, worst, size, rounds)
}

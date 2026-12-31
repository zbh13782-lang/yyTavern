package main

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSearchTextRejectsStale(t *testing.T) {
	messages := []message{{Text: "河风"}, {Text: "山色"}}
	var gen atomic.Int64
	gen.Store(2)
	hits, ok := searchText(context.Background(), messages, "河风", 1, &gen)
	if ok || hits != nil {
		t.Fatalf("过期世代 %v %t", hits, ok)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	gen.Store(1)
	hits, ok = searchText(ctx, messages, "河风", 1, &gen)
	if ok || hits != nil {
		t.Fatalf("已取消 %v %t", hits, ok)
	}
	hits, ok = searchText(context.Background(), messages, "河风", 1, &gen)
	if !ok || len(hits) != 1 || hits[0] != 0 {
		t.Fatalf("当前世代 %v %t", hits, ok)
	}
}

func TestFindMessagesKeepsFloorAndText(t *testing.T) {
	messages := []message{{Text: "河风"}, {Text: "#岸"}}
	if got := findMessages(messages, "#1"); len(got) != 1 || got[0] != 1 {
		t.Fatalf("楼层 %v", got)
	}
	if got := findMessages(messages, "#9"); len(got) != 0 {
		t.Fatalf("越界 %v", got)
	}
	if got := findMessages(messages, "#岸"); len(got) != 1 || got[0] != 1 {
		t.Fatalf("非整数楼层 %v", got)
	}
	if got := findMessages(messages, "河风"); len(got) != 1 || got[0] != 0 {
		t.Fatalf("正文 %v", got)
	}
}

func TestNextMatchPosAppliesStepsInOrder(t *testing.T) {
	pos := nextMatchPos(-1, -1, 40)
	pos = nextMatchPos(pos, 1, 40)
	if pos != 0 {
		t.Fatalf("逐步得到 %d", pos)
	}
	if nextMatchPos(-1, 0, 40) == pos {
		t.Fatal("合成步长与逐步落点相同")
	}
}

func TestTextScanKeepsLatestJob(t *testing.T) {
	messages := []message{{Text: "甲"}, {Text: "乙"}}
	scan := newTextScan(messages)
	scan.setGen(2)
	scan.submit(1, "甲")
	scan.submit(2, "乙")
	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan struct {
		gen  int
		hits []int
	}, 1)
	exited := make(chan struct{})
	go func() {
		scan.loop(ctx, func(gen int, hits []int) {
			got <- struct {
				gen  int
				hits []int
			}{gen, append([]int(nil), hits...)}
		})
		close(exited)
	}()
	select {
	case result := <-got:
		if result.gen != 2 || len(result.hits) != 1 || result.hits[0] != 1 {
			t.Fatalf("结果 %+v", result)
		}
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
	cancel()
	select {
	case <-exited:
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
}

func TestTextScanStopsWhenCancelled(t *testing.T) {
	scan := newTextScan([]message{{Text: "河风"}})
	scan.setGen(1)
	scan.submit(1, "河风")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	exited := make(chan struct{})
	go func() {
		scan.loop(ctx, func(int, []int) {
			t.Errorf("取消后提交了结果")
		})
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("取消后 worker 未退出")
	}
}

func BenchmarkLongSearchOffThread(b *testing.B) {
	path, size := writeLongChineseJSONL(b)
	data, err := readHistory(b.Context(), helperPath, path)
	if err != nil {
		b.Fatal(err)
	}
	if data.Total != 1245 || len(data.Messages) != 1245 {
		b.Fatalf("条数 total=%d len=%d", data.Total, len(data.Messages))
	}
	b.Logf("env go=%s %s/%s cpu=%d file=%d", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), size)
	const q = "这段文字不会出现在合成正文里"
	var gen atomic.Int64
	gen.Store(1)
	var max time.Duration
	b.ResetTimer()
	for range b.N {
		start := time.Now()
		hits, ok := searchText(context.Background(), data.Messages, q, 1, &gen)
		elapsed := time.Since(start)
		if elapsed > max {
			max = elapsed
		}
		if !ok || len(hits) != 0 {
			b.Fatalf("未命中 %v %t", hits, ok)
		}
	}
	b.StopTimer()
	b.Logf("searchText bytes=%d messages=1245 max=%s n=%d", size, max, b.N)
	b.ReportMetric(float64(max)/float64(time.Millisecond), "ms/miss-max")

	var findMax time.Duration
	for range 5 {
		start := time.Now()
		hits := findMessages(data.Messages, q)
		elapsed := time.Since(start)
		if elapsed > findMax {
			findMax = elapsed
		}
		if len(hits) != 0 {
			b.Fatalf("findMessages 命中 %d", len(hits))
		}
	}
	b.Logf("findMessages bytes=%d messages=1245 rounds=5 max=%s", size, findMax)

	w := ui.NewTester(func() {
		ui.Column().Style(fill).Children(func() {
			reader(data.Messages, ui.NewSignal(""))
		})
	}, 1160, 820)
	defer w.Close()
	if !w.HasExactText("#1244") || w.HasExactText("#0") {
		b.Fatalf("打开后末条 %t 首条 %t", w.HasExactText("#1244"), w.HasExactText("#0"))
	}
	if err := w.Click("搜索消息"); err != nil {
		b.Fatal(err)
	}
	w.Type(q)
	start := time.Now()
	w.Key(0, ui.KeyEnter)
	submit := time.Since(start)
	shown := w.HasExactText("无结果")
	deadline := time.Now().Add(10 * time.Second)
	for !w.HasExactText("无结果") {
		if time.Now().After(deadline) {
			b.Fatalf("未显示无结果 %v", w.Texts())
		}
		if w.FrameRequested() {
			w.Frame()
		} else {
			runtime.Gosched()
		}
	}
	until := time.Since(start)
	b.Logf("submitFrame=%s resultVisibleAtEnter=%t untilStatus=%s tail=%t head=%t", submit, shown, until, w.HasExactText("#1244"), w.HasExactText("#0"))
	if shown {
		b.Fatalf("提交当帧已经显示无结果，submit=%s", submit)
	}
	if !w.HasExactText("#1244") || w.HasExactText("#0") {
		b.Fatal("未命中改变了滚动位置")
	}
}

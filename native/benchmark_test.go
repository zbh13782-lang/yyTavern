package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writeLongChineseJSONL(tb testing.TB) (string, int64) {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "chats", "青岚", "长会话.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		tb.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	buf := bufio.NewWriterSize(f, 1<<20)
	if _, err := buf.WriteString("{}\n"); err != nil {
		tb.Fatal(err)
	}
	const messages = 1245
	const repeats = 600
	paragraph := "山色在对岸慢慢暗下来。\n河风穿过芦苇，带来潮湿的土气。\n"
	record := struct {
		Name     string `json:"name"`
		Mes      string `json:"mes"`
		SendDate string `json:"send_date"`
	}{Name: "青岚", SendDate: "今天"}
	for i := range messages {
		record.Mes = strings.Repeat(paragraph, repeats) + fmt.Sprintf("第 %d 段。\n", i)
		raw, err := json.Marshal(record)
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := buf.Write(raw); err != nil {
			tb.Fatal(err)
		}
		if err := buf.WriteByte('\n'); err != nil {
			tb.Fatal(err)
		}
	}
	if err := buf.Flush(); err != nil {
		tb.Fatal(err)
	}
	info, err := f.Stat()
	if err != nil {
		tb.Fatal(err)
	}
	if info.Size() < 55_000_000 || info.Size() > 68_000_000 {
		tb.Fatalf("合成存档 %d 字节，不在约 60MB", info.Size())
	}
	return path, info.Size()
}

func BenchmarkLongSession(b *testing.B) {
	path, size := writeLongChineseJSONL(b)
	b.Logf("env go=%s %s/%s cpu=%d file=%d", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), size)
	b.ResetTimer()
	var loadSum, frameSum, medianSum, p95Sum, maxSum time.Duration
	for range b.N {
		start := time.Now()
		data, err := readHistory(b.Context(), helperPath, path)
		if err != nil {
			b.Fatal(err)
		}
		loaded := time.Since(start)
		if data.Total != 1245 || len(data.Messages) != 1245 {
			b.Fatalf("条数 %+v", data.Total)
		}
		frameAt := time.Now()
		w := ui.NewTester(func() {
			ui.Column().Style(fill).Children(func() {
				reader(data.Messages, ui.NewSignal(""))
			})
		}, 900, 820)
		frame := time.Since(frameAt)
		tail := fmt.Sprintf("#%d", data.Total-1)
		if !w.HasExactText(tail) || w.HasExactText("#0") {
			b.Fatalf("首帧未贴在末条，末条 %t 首条 %t", w.HasExactText(tail), w.HasExactText("#0"))
		}
		costs := make([]time.Duration, 150)
		for i := range costs {
			now := time.Now()
			w.Scroll(ui.Point{X: 450, Y: 350}, 0, -1200)
			costs[i] = time.Since(now)
		}
		moved := !w.HasExactText(tail)
		extra := 0
		for ; !moved && extra < 250; extra++ {
			w.Scroll(ui.Point{X: 450, Y: 350}, 0, -1200)
			moved = !w.HasExactText(tail)
		}
		if !moved {
			b.Fatal("滚动后仍停在末条")
		}
		slices.Sort(costs)
		loadSum += loaded
		frameSum += frame
		medianSum += costs[75]
		p95Sum += costs[142]
		maxSum += costs[149]
		b.Logf("n=%d bytes=%d load=%v firstFrame=%v scrollMedian=%v p95=%v max=%v moved=%t extra=%d dy=-1200", data.Total, size, loaded, frame, costs[75], costs[142], costs[149], moved, extra)
		w.Close()
	}
	n := float64(b.N)
	ms := float64(time.Millisecond)
	b.ReportMetric(float64(loadSum)/n/ms, "ms/read")
	b.ReportMetric(float64(frameSum)/n/ms, "ms/first-frame")
	b.ReportMetric(float64(medianSum)/n/ms, "ms/scroll-median")
	b.ReportMetric(float64(p95Sum)/n/ms, "ms/scroll-p95")
	b.ReportMetric(float64(maxSum)/n/ms, "ms/scroll-max")
}

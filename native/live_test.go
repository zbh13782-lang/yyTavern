package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const exampleSnapshot = `{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色甲","chatId":"会话甲"},"total":2,"rows":[{"index":0,"author":"甲","text":"上一句","role":"user","rich":false},{"index":1,"author":"乙","text":"下一句","role":"assistant","rich":true}]}`

type running struct {
	t         *testing.T
	parentOut *os.File
	parentIn  *os.File
	hostIn    *bufio.Reader
	stderr    *bytes.Buffer
	cancel    context.CancelFunc
	box       *cancelBox
	hold      func(liveState)
	exited    chan struct{}
	errc      chan error
	once      sync.Once
	mu        sync.Mutex
	cond      *sync.Cond
	states    []liveState
}

func startPipe(t *testing.T, handshake bool) *running {
	t.Helper()
	childIn, parentOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	parentIn, childOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{
		t:         t,
		parentOut: parentOut,
		parentIn:  parentIn,
		hostIn:    bufio.NewReader(parentIn),
		stderr:    &bytes.Buffer{},
		cancel:    cancel,
		box:       newCancelBox(),
		exited:    make(chan struct{}),
		errc:      make(chan error, 1),
	}
	r.cond = sync.NewCond(&r.mu)
	go func() {
		r.errc <- serve(ctx, childIn, childOut, r.stderr, func(st liveState) error {
			r.mu.Lock()
			r.states = append(r.states, st)
			r.cond.Broadcast()
			hook := r.hold
			r.mu.Unlock()
			if hook != nil {
				hook(st)
			}
			return nil
		}, r.box)
		close(r.exited)
	}()
	t.Cleanup(r.stop)
	if got := r.read(); got != `{"v":1,"type":"hello"}` {
		t.Fatalf("hello: %s", got)
	}
	if handshake {
		r.write(`{"v":1,"type":"ready"}`)
		if got := r.read(); got != `{"v":1,"type":"subscribe"}` {
			t.Fatalf("subscribe: %s", got)
		}
	}
	return r
}

func (r *running) write(frame string) {
	r.t.Helper()
	if _, err := io.WriteString(r.parentOut, frame+"\n"); err != nil {
		r.t.Fatal(err)
	}
}

func (r *running) writeRaw(frame []byte) {
	r.t.Helper()
	if _, err := r.parentOut.Write(frame); err != nil {
		r.t.Fatal(err)
	}
}

func (r *running) read() string {
	r.t.Helper()
	line, err := readLine(r.hostIn, maxFrame)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(line)
}

func (r *running) last() liveState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.states) == 0 {
		return liveState{}
	}
	return r.states[len(r.states)-1]
}

func (r *running) seen(status string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seenLocked(status)
}

func (r *running) seenLocked(status string) bool {
	for _, st := range r.states {
		if st.Status == status && len(st.Rows) == 0 && !st.Active {
			return true
		}
	}
	return false
}

func (r *running) waitStatus(status string) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for !r.seenLocked(status) {
		r.cond.Wait()
	}
}

func (r *running) waitErr() error {
	r.t.Helper()
	select {
	case <-r.exited:
		return <-r.errc
	case <-time.After(5 * time.Second):
		r.t.Fatal("serve 没有退出")
		return nil
	}
}

func (r *running) stop() {
	r.once.Do(func() {
		r.cancel()
		_ = r.parentOut.Close()
		_ = r.parentIn.Close()
		select {
		case <-r.exited:
		case <-time.After(5 * time.Second):
			r.t.Error("serve 没有退出")
		}
	})
}

func (r *running) prime() {
	r.t.Helper()
	r.write(exampleSnapshot)
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":1}` {
		r.t.Fatalf("ack: %s", got)
	}
}

func (r *running) expectClose(reason string) {
	r.t.Helper()
	err := r.waitErr()
	if err == nil || !strings.Contains(r.stderr.String(), "yy-stdio: "+reason) {
		r.t.Fatalf("err=%v stderr=%q", err, r.stderr.String())
	}
	if strings.Contains(r.stderr.String(), "上一句") || strings.Contains(r.stderr.String(), "下一句") {
		r.t.Fatalf("标准错误带出了正文: %s", r.stderr.String())
	}
	st := r.last()
	if !st.Failed || st.Active || len(st.Rows) != 0 || st.Status != reason {
		r.t.Fatalf("%+v", st)
	}
	if _, err := readLine(r.hostIn, maxFrame); !errors.Is(err, io.EOF) {
		r.t.Fatalf("关闭后仍写出帧: %v", err)
	}
}

func snapLine(seq, revision, epoch int64, handle, id, chat, kind string, total int64, rows []liveRow) string {
	payload := struct {
		V        int       `json:"v"`
		Type     string    `json:"type"`
		Handle   string    `json:"handle"`
		Epoch    int64     `json:"epoch"`
		Revision int64     `json:"revision"`
		Seq      int64     `json:"seq"`
		Target   any       `json:"target"`
		Total    int64     `json:"total"`
		Rows     []liveRow `json:"rows"`
	}{
		V: 1, Type: "snapshot", Handle: handle, Epoch: epoch, Revision: revision, Seq: seq, Total: total, Rows: rows,
		Target: struct {
			Kind   string `json:"kind"`
			ID     string `json:"id"`
			ChatID string `json:"chatId"`
		}{kind, id, chat},
	}
	if payload.Rows == nil {
		payload.Rows = []liveRow{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func oneRow(index int64, text string) []liveRow {
	return []liveRow{{Index: index, Author: "甲", Text: text, Role: "user", Rich: false}}
}

func (r *running) click(handle string, epoch int64) *cancelIntent {
	r.t.Helper()
	return r.box.push(handle, epoch)
}

func (r *running) waitClick(in *cancelIntent) bool {
	r.t.Helper()
	select {
	case <-in.done:
		return in.sent
	case <-time.After(5 * time.Second):
		r.t.Fatal("取消意图没有处理")
		return false
	}
}

func TestLiveSession(t *testing.T) {
	r := startPipe(t, true)
	r.prime()
	st := r.last()
	if st.Kind != "character" || st.ID != "角色甲" || st.ChatID != "会话甲" || st.Total != 2 || !st.Active || len(st.Rows) != 2 || st.Rows[0].Index != 0 || st.Rows[1].Index != 1 || !st.Rows[1].Rich || st.Rows[1].Text != "下一句" {
		t.Fatalf("%+v", st)
	}
	next := snapLine(2, 4, 1, "h-1", "角色甲", "会话甲", "character", 2, []liveRow{
		{Index: 0, Author: "甲", Text: "上一句", Role: "user", Rich: false},
		{Index: 1, Author: "乙", Text: "替换后的正文", Role: "assistant", Rich: false},
	})
	r.write(next)
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":2}` {
		t.Fatalf("ack: %s", got)
	}
	if r.last().Rows[1].Text != "替换后的正文" || r.last().Rows[1].Rich {
		t.Fatalf("%+v", r.last().Rows)
	}
	r.write(`{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":3,"reason":"changed"}`)
	if got := r.read(); got != `{"v":1,"type":"subscribe"}` {
		t.Fatalf("subscribe: %s", got)
	}
	if !r.seen("等待当前会话") || r.last().Active || len(r.last().Rows) != 0 {
		t.Fatalf("%+v", r.last())
	}
	r.write(snapLine(1, 1, 2, "句柄甲", "群组甲", "厅", "group", 0, nil))
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"句柄甲","epoch":2,"seq":1}` {
		t.Fatalf("ack: %s", got)
	}
	st = r.last()
	if st.Kind != "group" || st.Total != 0 || len(st.Rows) != 0 || st.Status != "会话中还没有消息" || !st.Active {
		t.Fatalf("%+v", st)
	}
	r.write(`{"v":1,"type":"end","handle":"句柄甲","epoch":2,"seq":2,"reason":"closed"}`)
	r.waitStatus("已离开会话")
	r.write(exampleSnapshot)
	r.expectClose("帧无效")
}

func TestLiveCancelDoesNotResubscribe(t *testing.T) {
	r := startPipe(t, true)
	r.prime()
	r.click("h-1", 1)
	if got := r.read(); got != `{"v":1,"type":"cancel","handle":"h-1","epoch":1}` {
		t.Fatalf("cancel: %s", got)
	}
	r.write(snapLine(2, 2, 1, "h-1", "角色甲", "会话甲", "character", 1, oneRow(0, "仍在途")))
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":2}` {
		t.Fatalf("ack: %s", got)
	}
	r.write(`{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":3,"reason":"cancelled"}`)
	r.waitStatus("已取消")
	r.write(exampleSnapshot)
	r.expectClose("帧无效")
}

func TestLiveTailIndex(t *testing.T) {
	r := startPipe(t, true)
	rows := make([]liveRow, 50)
	for i := range rows {
		rows[i] = liveRow{Index: int64(i + 2), Author: "说书", Text: fmt.Sprintf("楼层 %d", i+2), Role: "assistant", Rich: i == 49}
	}
	r.write(snapLine(1, 9, 4, "h-9", "角色甲", "会话甲", "character", 52, rows))
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-9","epoch":4,"seq":1}` {
		t.Fatalf("ack: %s", got)
	}
	st := r.last()
	if st.Total != 52 || len(st.Rows) != 50 || st.Rows[0].Index != 2 || st.Rows[49].Index != 51 || !st.Rows[49].Rich {
		t.Fatalf("%+v", st.Rows[0])
	}
}

func TestLiveRejects(t *testing.T) {
	cases := []struct {
		name   string
		primed bool
		frame  string
		want   string
	}{
		{name: "未知类型", frame: `{"v":1,"type":"nope"}`, want: "未知类型"},
		{name: "错误方向", frame: `{"v":1,"type":"hello"}`, want: "错误方向"},
		{name: "未知字段", frame: `{"v":1,"type":"ready","x":1}`, want: "未知字段"},
		{name: "版本不对", frame: `{"v":2,"type":"ready"}`, want: "帧无效"},
		{name: "小数版本", frame: `{"v":1.0,"type":"ready"}`, want: "越界"},
		{name: "重复 ready", frame: `{"v":1,"type":"ready"}`, want: "帧无效"},
		{name: "结束尚无句柄", frame: `{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":1,"reason":"changed"}`, want: "帧无效"},
		{name: "缺字段", frame: `{"v":1,"type":"snapshot"}`, want: "帧无效"},
		{name: "重复键", frame: `{"v":1,"type":"ready","type":"ready"}`, want: "帧无效"},
		{name: "序号不从 1 开始", frame: snapLine(2, 1, 1, "h-1", "角色甲", "会话甲", "character", 1, oneRow(0, "上一句")), want: "序号不连续"},
		{name: "标识含路径", frame: snapLine(1, 1, 1, "h-1", "角色/甲", "会话甲", "character", 1, oneRow(0, "上一句")), want: "标识含路径"},
		{name: "盘符", frame: snapLine(1, 1, 1, "h-1", "C:角色", "会话甲", "character", 1, oneRow(0, "上一句")), want: "标识含路径"},
		{name: "家目录", frame: snapLine(1, 1, 1, "h-1", "~角色", "会话甲", "character", 1, oneRow(0, "上一句")), want: "标识含路径"},
		{name: "目标多字段", frame: `{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"甲","chatId":"乙","path":"x"},"total":0,"rows":[]}`, want: "未知字段"},
		{name: "行数不符", frame: snapLine(1, 1, 1, "h-1", "角色甲", "会话甲", "character", 2, oneRow(0, "上一句")), want: "行数不符"},
		{name: "下标不连续", frame: snapLine(1, 1, 1, "h-1", "角色甲", "会话甲", "character", 2, []liveRow{{Index: 1, Author: "甲", Text: "上一句", Role: "user", Rich: false}, {Index: 2, Author: "乙", Text: "下一句", Role: "assistant", Rich: true}}), want: "下标不连续"},
		{name: "角色非法", frame: snapLine(1, 1, 1, "h-1", "角色甲", "会话甲", "character", 1, []liveRow{{Index: 0, Author: "甲", Text: "上一句", Role: "tool", Rich: false}}), want: "帧无效"},
		{name: "行多字段", frame: `{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"甲","chatId":"乙"},"total":1,"rows":[{"index":0,"author":"甲","text":"上一句","role":"user","rich":false,"html":"<b>"}]}`, want: "未知字段"},
		{name: "整数超限", frame: `{"v":1,"type":"snapshot","handle":"h-1","epoch":9007199254740992,"revision":1,"seq":1,"target":{"kind":"character","id":"甲","chatId":"乙"},"total":0,"rows":[]}`, want: "越界"},
		{name: "跳号", primed: true, frame: snapLine(3, 2, 1, "h-1", "角色甲", "会话甲", "character", 1, oneRow(0, "上一句")), want: "序号不连续"},
		{name: "修订未递增", primed: true, frame: snapLine(2, 1, 1, "h-1", "角色甲", "会话甲", "character", 1, oneRow(0, "上一句")), want: "修订未递增"},
		{name: "纪元变化", primed: true, frame: snapLine(2, 2, 2, "h-1", "角色甲", "会话甲", "character", 1, oneRow(0, "上一句")), want: "身份不一致"},
		{name: "句柄变化", primed: true, frame: snapLine(2, 2, 1, "h-2", "角色甲", "会话甲", "character", 1, oneRow(0, "上一句")), want: "身份不一致"},
		{name: "目标变化", primed: true, frame: snapLine(2, 2, 1, "h-1", "角色乙", "会话甲", "character", 1, oneRow(0, "上一句")), want: "身份不一致"},
		{name: "结束序号", primed: true, frame: `{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":1,"reason":"cancelled"}`, want: "序号不连续"},
		{name: "结束句柄", primed: true, frame: `{"v":1,"type":"end","handle":"h-2","epoch":1,"seq":2,"reason":"cancelled"}`, want: "身份不一致"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := startPipe(t, true)
			if tc.primed {
				r.prime()
			}
			r.write(tc.frame)
			r.expectClose(tc.want)
		})
	}
}

func TestLiveWindowClose(t *testing.T) {
	t.Run("有句柄", func(t *testing.T) {
		r := startPipe(t, true)
		r.prime()
		r.cancel()
		if got := r.read(); got != `{"v":1,"type":"cancel","handle":"h-1","epoch":1}` {
			t.Fatalf("cancel: %s", got)
		}
		if err := r.waitErr(); err != nil {
			t.Fatal(err)
		}
		if r.stderr.Len() != 0 {
			t.Fatalf("关窗写了标准错误: %s", r.stderr.String())
		}
		if _, err := readLine(r.hostIn, maxFrame); !errors.Is(err, io.EOF) {
			t.Fatalf("关闭后仍写出帧: %v", err)
		}
	})
	t.Run("尚无句柄", func(t *testing.T) {
		r := startPipe(t, true)
		r.cancel()
		if err := r.waitErr(); err != nil {
			t.Fatal(err)
		}
		if _, err := readLine(r.hostIn, maxFrame); !errors.Is(err, io.EOF) {
			t.Fatalf("尚无句柄却写出帧: %v", err)
		}
	})
}

func TestLiveCancelThenClose(t *testing.T) {
	r := startPipe(t, true)
	r.prime()
	r.click("h-1", 1)
	if got := r.read(); got != `{"v":1,"type":"cancel","handle":"h-1","epoch":1}` {
		t.Fatalf("cancel: %s", got)
	}
	r.cancel()
	if err := r.waitErr(); err != nil {
		t.Fatal(err)
	}
	if r.stderr.Len() != 0 {
		t.Fatalf("关闭前取消写了标准错误: %s", r.stderr.String())
	}
	if _, err := readLine(r.hostIn, maxFrame); !errors.Is(err, io.EOF) {
		t.Fatalf("关闭后仍写出帧: %v", err)
	}
}

func TestLiveBeforeReady(t *testing.T) {
	r := startPipe(t, false)
	r.write(exampleSnapshot)
	r.expectClose("帧无效")
}

func TestLiveBrokenFrames(t *testing.T) {
	t.Run("非法 UTF-8", func(t *testing.T) {
		r := startPipe(t, true)
		r.writeRaw([]byte{0xff, '\n'})
		r.expectClose("非法 UTF-8")
	})
	t.Run("非完整行", func(t *testing.T) {
		r := startPipe(t, true)
		r.writeRaw([]byte(`{"v":1`))
		if err := r.parentOut.Close(); err != nil {
			t.Fatal(err)
		}
		r.expectClose("非完整行")
	})
	t.Run("超过 8 MiB", func(t *testing.T) {
		r := startPipe(t, true)
		done := make(chan struct{})
		go func() {
			defer close(done)
			buf := bytes.Repeat([]byte("x"), maxFrame)
			buf = append(buf, '\n')
			_, _ = r.parentOut.Write(buf)
		}()
		r.expectClose("帧超过 8 MiB")
		<-done
	})
	t.Run("恰好 8 MiB", func(t *testing.T) {
		r := startPipe(t, true)
		done := make(chan struct{})
		go func() {
			defer close(done)
			buf := bytes.Repeat([]byte("x"), maxFrame-1)
			buf = append(buf, '\n')
			_, _ = r.parentOut.Write(buf)
		}()
		r.expectClose("帧无效")
		<-done
	})
}

func TestLiveArgs(t *testing.T) {
	mode, root, err := parseArgs([]string{"--tt-stdio"})
	if err != nil || mode != modeStdio || root != "" {
		t.Fatal(mode, root, err)
	}
	if _, _, err := parseArgs([]string{"--tt-stdio", "-data", t.TempDir()}); err == nil {
		t.Fatal("stdio 接受了数据目录")
	}
	dir := t.TempDir()
	mode, root, err = parseArgs([]string{"-data", dir})
	if err != nil || mode != modeLibrary || root != dir {
		t.Fatal(mode, root, err)
	}
}

func TestLiveStaleCancelDoesNotReachNext(t *testing.T) {
	r := startPipe(t, true)
	r.prime()
	release := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(release) }) }
	t.Cleanup(open)
	entered := make(chan struct{})
	var enteredOnce sync.Once
	r.mu.Lock()
	r.hold = func(st liveState) {
		if st.Status == "等待当前会话" && !st.Active {
			enteredOnce.Do(func() { close(entered) })
			<-release
		}
	}
	r.mu.Unlock()
	r.write(`{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"changed"}`)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("没有进入等待")
	}
	stale := r.click("h-1", 1)
	open()
	if got := r.read(); got != `{"v":1,"type":"subscribe"}` {
		t.Fatalf("subscribe: %s", got)
	}
	if r.waitClick(stale) {
		t.Fatal("旧点击取消了后面的会话")
	}
	r.write(snapLine(1, 1, 2, "h-2", "角色乙", "会话乙", "character", 1, oneRow(0, "新会话")))
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-2","epoch":2,"seq":1}` {
		t.Fatalf("ack: %s", got)
	}
	r.write(snapLine(2, 2, 2, "h-2", "角色乙", "会话乙", "character", 1, oneRow(0, "新会话")))
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-2","epoch":2,"seq":2}` {
		t.Fatalf("ack: %s", got)
	}
	fresh := r.click("h-2", 2)
	if !r.waitClick(fresh) {
		t.Fatal("新点击没有送出")
	}
	if got := r.read(); got != `{"v":1,"type":"cancel","handle":"h-2","epoch":2}` {
		t.Fatalf("cancel: %s", got)
	}
}

func TestLiveCancelKeepsLatest(t *testing.T) {
	r := startPipe(t, true)
	r.prime()
	r.write(`{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"changed"}`)
	if got := r.read(); got != `{"v":1,"type":"subscribe"}` {
		t.Fatalf("subscribe: %s", got)
	}
	release := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(release) }) }
	t.Cleanup(open)
	entered := make(chan struct{})
	var enteredOnce sync.Once
	r.mu.Lock()
	r.hold = func(st liveState) {
		if st.Handle == "h-2" && st.Active {
			enteredOnce.Do(func() { close(entered) })
			<-release
		}
	}
	r.mu.Unlock()
	r.write(snapLine(1, 1, 2, "h-2", "角色乙", "会话乙", "character", 1, oneRow(0, "新会话")))
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("没有停在新快照")
	}
	old := r.click("h-1", 1)
	fresh := r.click("h-2", 2)
	if r.waitClick(old) {
		t.Fatal("旧点击没有被替换")
	}
	open()
	if !r.waitClick(fresh) {
		t.Fatal("新点击没有送出")
	}
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-2","epoch":2,"seq":1}` {
		t.Fatalf("ack: %s", got)
	}
	if got := r.read(); got != `{"v":1,"type":"cancel","handle":"h-2","epoch":2}` {
		t.Fatalf("cancel: %s", got)
	}
}

func TestLiveCancelIgnoresWithoutHandle(t *testing.T) {
	r := startPipe(t, true)
	r.prime()
	empty := r.click("", 1)
	wrong := r.click("h-1", 9)
	if r.waitClick(empty) || r.waitClick(wrong) {
		t.Fatal("不匹配的点击被送出")
	}
	r.write(snapLine(2, 2, 1, "h-1", "角色甲", "会话甲", "character", 1, oneRow(0, "下一帧")))
	if got := r.read(); got != `{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":2}` {
		t.Fatalf("ack: %s", got)
	}
}

func TestLiveUI(t *testing.T) {
	childIn, parentOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	parentIn, childOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer parentOut.Close()
	defer parentIn.Close()
	var stderr bytes.Buffer
	w := ui.NewTester(func() { livePage(childIn, childOut, &stderr) }, 860, 560)
	defer w.Close()
	if !w.HasExactText("正在连接") {
		t.Fatalf("%v", w.Texts())
	}
	host := bufio.NewReader(parentIn)
	line, err := readLine(host, maxFrame)
	if err != nil || string(line) != `{"v":1,"type":"hello"}` {
		t.Fatalf("%s %v", line, err)
	}
	if _, err := io.WriteString(parentOut, "{\"v\":1,\"type\":\"ready\"}\n"); err != nil {
		t.Fatal(err)
	}
	line, err = readLine(host, maxFrame)
	if err != nil || string(line) != `{"v":1,"type":"subscribe"}` {
		t.Fatalf("%s %v", line, err)
	}
	rows := make([]liveRow, 50)
	for i := range rows {
		rows[i] = liveRow{Index: int64(i + 2), Author: "说书", Text: fmt.Sprintf("楼层 %d", i+2), Role: "assistant", Rich: false}
	}
	rows[0].Text = "首楼下标"
	rows[49].Author = "尾楼"
	rows[49].Text = "<script>alert(1)</script>"
	rows[49].Rich = true
	if _, err := io.WriteString(parentOut, snapLine(1, 1, 1, "h-1", "角色甲", "会话甲", "character", 52, rows)+"\n"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, "<script>alert(1)</script>")
	if w.HasExactText("首楼下标") || !w.HasExactText("#51") || !w.HasExactText("交互留在 TT") || !w.HasExactText("共 52 楼") {
		t.Fatalf("%v", w.Texts())
	}
	line, err = readLine(host, maxFrame)
	if err != nil || string(line) != `{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":1}` {
		t.Fatalf("%s %v", line, err)
	}
	rows[49].Text = "替换后的正文"
	rows[49].Rich = false
	if _, err := io.WriteString(parentOut, snapLine(2, 3, 1, "h-1", "角色甲", "会话甲", "character", 52, rows)+"\n"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, "替换后的正文")
	if w.HasExactText("<script>alert(1)</script>") {
		t.Fatal("替换后仍显示旧正文")
	}
	if _, err := readLine(host, maxFrame); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(parentOut, "{\"v\":1,\"type\":\"end\",\"handle\":\"h-1\",\"epoch\":1,\"seq\":3,\"reason\":\"changed\"}\n"); err != nil {
		t.Fatal(err)
	}
	line, err = readLine(host, maxFrame)
	if err != nil || string(line) != `{"v":1,"type":"subscribe"}` {
		t.Fatalf("%s %v", line, err)
	}
	waitFor(t, w, "等待当前会话")
	if w.HasExactText("替换后的正文") {
		t.Fatal("切换后没有清空")
	}
	if _, err := io.WriteString(parentOut, snapLine(1, 1, 2, "h-2", "角色乙", "会话乙", "character", 1, oneRow(0, "新会话正文"))+"\n"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, "新会话正文")
	if _, err := readLine(host, maxFrame); err != nil {
		t.Fatal(err)
	}
	w.Click("取消")
	line, err = readLine(host, maxFrame)
	if err != nil || string(line) != `{"v":1,"type":"cancel","handle":"h-2","epoch":2}` {
		t.Fatalf("%s %v", line, err)
	}
	if _, err := io.WriteString(parentOut, "{\"v\":1,\"type\":\"end\",\"handle\":\"h-2\",\"epoch\":2,\"seq\":2,\"reason\":\"cancelled\"}\n"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, "已取消")
	if w.HasExactText("新会话正文") {
		t.Fatal("取消后没有清空")
	}
	if _, err := io.WriteString(parentOut, exampleSnapshot+"\n"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, "帧无效")
	if !strings.Contains(stderr.String(), "yy-stdio: 帧无效") || strings.Contains(stderr.String(), "新会话正文") {
		t.Fatalf("%s", stderr.String())
	}
}

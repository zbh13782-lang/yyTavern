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
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLiveControlsUI(t *testing.T) {
	childIn, parentOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer parentOut.Close()
	parentIn, childOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer parentIn.Close()
	w := ui.NewTester(func() { livePage(childIn, childOut, io.Discard, 2) }, 860, 560)
	defer w.Close()

	write := func(line string) {
		t.Helper()
		if _, err := fmt.Fprintln(parentOut, line); err != nil {
			t.Fatal(err)
		}
	}
	host := bufio.NewReader(parentIn)
	read := func(kind string) map[string]any {
		t.Helper()
		var raw []byte
		incoming := make(chan error, 1)
		go func() {
			var err error
			raw, err = readLine(host, maxFrame)
			incoming <- err
		}()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case err := <-incoming:
				if err != nil {
					t.Fatalf("读取 %s 失败，%v", kind, err)
				}
				var frame map[string]any
				if json.Unmarshal(raw, &frame) != nil || frame["v"] != 2.0 || frame["type"] != kind {
					t.Fatalf("预期 v2 %s，收到 %s", kind, raw)
				}
				return frame
			case <-deadline:
				t.Fatalf("等待 %s 超时，界面 %v", kind, w.Texts())
			default:
				if w.FrameRequested() {
					w.Frame()
				} else {
					runtime.Gosched()
				}
			}
		}
	}
	click := func(label string) {
		t.Helper()
		if err := w.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	checkDraft := func(want string) {
		t.Helper()
		click("消息")
		client := w.TextInputState().Client
		if client == nil {
			t.Fatal("消息输入框未获得焦点")
		}
		if got, _ := client.TextForRange(ui.TextInputRange{End: 100}); got != want {
			t.Fatalf("草稿 %q，预期 %q", got, want)
		}
	}

	read("hello")
	write(`{"v":2,"type":"ready","capabilities":["openExtensions","send","stop"]}`)
	read("subscribe")
	snap := snapLine(1, 7, 3, "h-3", "甲.png", "会话甲", "character", 1, oneRow(0, "样例"))
	write(strings.Replace(snap, `"v":1`, `"v":2`, 1))
	read("ack")
	click("扩展面板")
	open := read("openExtensions")
	if open["handle"] != "h-3" || open["epoch"] != 3.0 || open["revision"] != 7.0 {
		t.Fatal(open)
	}
	write(`{"v":2,"type":"result","action":"openExtensions","status":"rejected","reason":"unavailable"}`)
	waitFor(t, w, "unavailable")

	click("消息")
	w.Type("初稿")
	click("发送")
	first := read("send")
	if first["text"] != "初稿" {
		t.Fatal(first)
	}
	if first["clientRequestId"] != "req-1" {
		t.Fatalf("首个请求号应为 req-1，实际 %v", first["clientRequestId"])
	}
	checkDraft("初稿")
	w.Key(ui.Cmd, ui.KeyA)
	w.Type("新输入")
	write(fmt.Sprintf(`{"v":2,"type":"result","action":"send","clientRequestId":%q,"status":"accepted","generation":19}`, first["clientRequestId"]))
	waitFor(t, w, "accepted")
	checkDraft("新输入")
	click("停止")
	if stop := read("stop"); stop["generation"] != 19.0 {
		t.Fatal(stop)
	}
	write(`{"v":2,"type":"result","action":"stop","generation":19,"status":"rejected","reason":"generation"}`)
	waitFor(t, w, "generation")

	click("发送")
	second := read("send")
	if second["text"] != "新输入" || first["clientRequestId"] == second["clientRequestId"] {
		t.Fatal(second)
	}
	if second["clientRequestId"] != "req-2" {
		t.Fatalf("第二个请求号应为 req-2，实际 %v", second["clientRequestId"])
	}
	write(fmt.Sprintf(`{"v":2,"type":"result","action":"send","clientRequestId":%q,"status":"accepted","generation":20}`, second["clientRequestId"]))
	waitFor(t, w, "accepted")
	checkDraft("")
	click("取消")
	read("cancel")
	write(`{"v":2,"type":"end","handle":"h-3","epoch":3,"seq":2,"reason":"cancelled"}`)
	waitFor(t, w, "已取消")
}

type v2UIHarness struct {
	t      *testing.T
	w      *ui.Tester
	write  func(string)
	read   func(string) map[string]any
	stderr *bytes.Buffer
}

func newV2UIHarness(t *testing.T) *v2UIHarness {
	t.Helper()
	childIn, parentOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	parentIn, childOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	w := ui.NewTester(func() { livePage(childIn, childOut, &stderr, 2) }, 860, 560)
	t.Cleanup(func() {
		w.Close()
		_ = parentOut.Close()
		_ = parentIn.Close()
	})
	h := &v2UIHarness{t: t, w: w, stderr: &stderr}
	host := bufio.NewReader(parentIn)
	h.write = func(line string) {
		t.Helper()
		if _, err := fmt.Fprintln(parentOut, line); err != nil {
			t.Fatal(err)
		}
	}
	h.read = func(kind string) map[string]any {
		t.Helper()
		var raw []byte
		incoming := make(chan error, 1)
		go func() {
			var err error
			raw, err = readLine(host, maxFrame)
			incoming <- err
		}()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case err := <-incoming:
				if err != nil {
					t.Fatalf("读取 %s 失败，%v", kind, err)
				}
				var frame map[string]any
				if json.Unmarshal(raw, &frame) != nil || frame["v"] != 2.0 || frame["type"] != kind {
					t.Fatalf("预期 v2 %s，收到 %s", kind, raw)
				}
				return frame
			case <-deadline:
				t.Fatalf("等待 %s 超时，界面 %v", kind, w.Texts())
			default:
				if w.FrameRequested() {
					w.Frame()
				} else {
					runtime.Gosched()
				}
			}
		}
	}
	return h
}

func (h *v2UIHarness) click(label string) {
	h.t.Helper()
	if err := h.w.Click(label); err != nil {
		h.t.Fatal(err)
	}
}

func (h *v2UIHarness) checkDraft(want string) {
	h.t.Helper()
	h.click("消息")
	client := h.w.TextInputState().Client
	if client == nil {
		h.t.Fatal("消息输入框未获得焦点")
	}
	if got, _ := client.TextForRange(ui.TextInputRange{End: 200}); got != want {
		h.t.Fatalf("草稿 %q，预期 %q", got, want)
	}
}

func (h *v2UIHarness) awaitDraft(want string) {
	h.t.Helper()
	h.click("消息")
	deadline := time.Now().Add(5 * time.Second)
	for {
		client := h.w.TextInputState().Client
		if client != nil {
			got, _ := client.TextForRange(ui.TextInputRange{End: 200})
			if got == want {
				return
			}
			if time.Now().After(deadline) {
				h.t.Fatalf("草稿 %q，预期 %q", got, want)
			}
		} else if time.Now().After(deadline) {
			h.t.Fatal("消息输入框未获得焦点")
		}
		if h.w.FrameRequested() {
			h.w.Frame()
		} else {
			runtime.Gosched()
		}
	}
}

func (h *v2UIHarness) handshake() {
	h.t.Helper()
	h.read("hello")
	h.write(`{"v":2,"type":"ready","capabilities":["openExtensions","send","stop"]}`)
	h.read("subscribe")
}

func (h *v2UIHarness) snapshot(seq, revision, epoch int64, handle, id, chat, kind, text string) {
	h.t.Helper()
	snap := snapLine(seq, revision, epoch, handle, id, chat, kind, 1, oneRow(0, text))
	snap = strings.Replace(snap, `"v":1`, `"v":2`, 1)
	h.write(snap)
	ack := h.read("ack")
	if ack["handle"] != handle || ack["epoch"] != float64(epoch) || ack["seq"] != float64(seq) {
		h.t.Fatalf("ack 不符：%v", ack)
	}
}

func TestV2DraftVersionAndReplay(t *testing.T) {
	h := newV2UIHarness(t)
	h.handshake()
	h.snapshot(1, 4, 1, "h-1", "甲.png", "会话甲", "character", "甲正文")
	h.click("消息")
	h.w.Type("初稿")
	h.click("发送")
	send1 := h.read("send")
	if send1["clientRequestId"] != "req-1" || send1["text"] != "初稿" || send1["revision"] != 4.0 {
		t.Fatalf("首个 send 不符：%v", send1)
	}
	h.checkDraft("初稿")
	h.w.Key(ui.Cmd, ui.KeyA)
	h.w.Type("改稿")
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":7}`)
	waitFor(t, h.w, "accepted")
	h.checkDraft("改稿")

	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":7}`)
	if h.stderr.Len() != 0 {
		t.Fatalf("重放结果导致错误：%s", h.stderr.String())
	}
	h.click("发送")
	send2 := h.read("send")
	if send2["clientRequestId"] != "req-2" || send2["text"] != "改稿" {
		t.Fatalf("重放后请求号或草稿改变：%v", send2)
	}
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-2","status":"rejected","reason":"unavailable"}`)
	waitFor(t, h.w, "unavailable")
	h.checkDraft("改稿")

	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-2","status":"rejected","reason":"unavailable"}`)
	h.checkDraft("改稿")
	h.click("发送")
	send3 := h.read("send")
	if send3["clientRequestId"] != "req-3" || send3["text"] != "改稿" {
		t.Fatalf("拒绝结果重放后不应改变状态：%v", send3)
	}
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-2","status":"accepted","generation":9}`)
	waitFor(t, h.w, "帧无效")
	if !strings.Contains(h.stderr.String(), "yy-stdio: 帧无效") {
		t.Fatalf("矛盾重放未关闭连接：%s", h.stderr.String())
	}
	for _, secret := range []string{"初稿", "改稿"} {
		if strings.Contains(h.stderr.String(), secret) {
			t.Fatalf("标准错误包含正文 %q：%s", secret, h.stderr.String())
		}
	}
}

func TestV2DraftEditVersionBlocksOldAcceptedClear(t *testing.T) {
	h := newV2UIHarness(t)
	h.handshake()
	h.snapshot(1, 1, 1, "h-1", "甲.png", "会话甲", "character", "甲正文")
	h.click("消息")
	h.w.Type("同文")
	h.click("发送")
	if send := h.read("send"); send["clientRequestId"] != "req-1" || send["text"] != "同文" {
		t.Fatalf("首个 send 不符：%v", send)
	}
	h.click("消息")
	h.w.Key(ui.Cmd, ui.KeyA)
	h.w.Type("改文")
	h.w.Key(ui.Cmd, ui.KeyA)
	h.w.Type("同文")
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":7}`)
	waitFor(t, h.w, "accepted")
	h.checkDraft("同文")

	h.click("发送")
	if send := h.read("send"); send["clientRequestId"] != "req-2" || send["text"] != "同文" {
		t.Fatalf("第二个 send 不符：%v", send)
	}
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-2","status":"accepted","generation":8}`)
	h.awaitDraft("")
	if h.stderr.Len() != 0 {
		t.Fatalf("版本回归测试出现错误：%s", h.stderr.String())
	}
}

func TestV2DraftSwitchAndStaleResult(t *testing.T) {
	h := newV2UIHarness(t)
	h.handshake()
	h.snapshot(1, 1, 1, "h-a", "甲.png", "会话甲", "character", "甲正文")
	h.click("消息")
	h.w.Type("甲草稿")
	h.click("发送")
	if send := h.read("send"); send["clientRequestId"] != "req-1" || send["text"] != "甲草稿" {
		t.Fatalf("send 不符：%v", send)
	}
	h.write(`{"v":2,"type":"end","handle":"h-a","epoch":1,"seq":2,"reason":"changed"}`)
	h.read("subscribe")
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":11}`)
	h.snapshot(1, 1, 2, "h-b", "乙.png", "会话乙", "character", "乙正文")
	if h.stderr.Len() != 0 {
		t.Fatalf("changed 后旧结果处理失败：%s", h.stderr.String())
	}
	waitFor(t, h.w, "乙正文")
	h.checkDraft("")
	h.w.Type("乙草稿")
	h.checkDraft("乙草稿")
	h.write(`{"v":2,"type":"end","handle":"h-b","epoch":2,"seq":2,"reason":"changed"}`)
	h.read("subscribe")
	h.snapshot(1, 1, 3, "h-c", "甲.png", "会话甲", "character", "回到甲正文")
	waitFor(t, h.w, "回到甲正文")
	h.checkDraft("甲草稿")
	h.click("取消")
	cancel := h.read("cancel")
	if cancel["handle"] != "h-c" || cancel["epoch"] != 3.0 {
		t.Fatalf("cancel 不符：%v", cancel)
	}
	h.write(`{"v":2,"type":"end","handle":"h-c","epoch":3,"seq":2,"reason":"cancelled"}`)
	waitFor(t, h.w, "已取消")
	if h.w.HasExactText("发送") || h.w.HasExactText("停止") || h.w.HasExactText("扩展面板") {
		t.Fatal("已取消后仍显示动作控件")
	}
}

func TestV2DisplayBeforeAck(t *testing.T) {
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan liveState, 1)
	release := make(chan struct{})
	var once sync.Once
	go func() {
		_ = serveV2(ctx, childIn, childOut, io.Discard, func(st liveState) error {
			if st.Active {
				once.Do(func() { entered <- st })
				<-release
			}
			return nil
		}, newIntentBox())
	}()
	host := bufio.NewReader(parentIn)
	write := func(line string) {
		t.Helper()
		if _, err := fmt.Fprintln(parentOut, line); err != nil {
			t.Fatal(err)
		}
	}
	readRaw := func() string {
		t.Helper()
		line, err := readLine(host, maxFrame)
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	if got := readRaw(); got != `{"v":2,"type":"hello"}` {
		t.Fatalf("hello: %s", got)
	}
	write(`{"v":2,"type":"ready","capabilities":["openExtensions","send","stop"]}`)
	if got := readRaw(); got != `{"v":2,"type":"subscribe"}` {
		t.Fatalf("subscribe: %s", got)
	}
	snap := strings.Replace(snapLine(1, 1, 1, "h-1", "甲.png", "会话甲", "character", 1, oneRow(0, "先显示")), `"v":1`, `"v":2`, 1)
	write(snap)
	select {
	case st := <-entered:
		if !st.Active || len(st.Rows) != 1 || st.Rows[0].Text != "先显示" {
			t.Fatalf("应用的状态不符：%+v", st)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("快照未应用到界面")
	}
	ackRead := make(chan string, 1)
	go func() {
		line, err := readLine(host, maxFrame)
		if err == nil {
			ackRead <- string(line)
		}
	}()
	select {
	case got := <-ackRead:
		t.Fatalf("界面尚未应用就写出了 ack：%s", got)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case got := <-ackRead:
		if got != `{"v":2,"type":"ack","handle":"h-1","epoch":1,"seq":1}` {
			t.Fatalf("ack: %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("应用后未写出 ack")
	}
}

func TestV2HandshakeRejectsCapabilities(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ready string
		want  string
	}{
		{"缺字段", `{"v":2,"type":"ready"}`, "帧无效"},
		{"缺项", `{"v":2,"type":"ready","capabilities":["openExtensions","send"]}`, "能力不符"},
		{"重排", `{"v":2,"type":"ready","capabilities":["send","openExtensions","stop"]}`, "能力不符"},
		{"类型不符", `{"v":2,"type":"ready","capabilities":["openExtensions",1,"stop"]}`, "能力不符"},
		{"未知字段", `{"v":2,"type":"ready","capabilities":["openExtensions","send","stop"],"x":1}`, "未知字段"},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var stderr bytes.Buffer
			errc := make(chan error, 1)
			go func() {
				errc <- serveV2(ctx, childIn, childOut, &stderr, func(liveState) error { return nil }, newIntentBox())
			}()
			host := bufio.NewReader(parentIn)
			if got, err := readLine(host, maxFrame); err != nil || string(got) != `{"v":2,"type":"hello"}` {
				t.Fatalf("hello: %s %v", got, err)
			}
			if _, err := fmt.Fprintln(parentOut, tc.ready); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-errc:
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(stderr.String(), "yy-stdio: "+tc.want) {
					t.Fatalf("err=%v stderr=%q", err, stderr.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("错误握手未关闭连接")
			}
			if _, err := readLine(host, maxFrame); !errors.Is(err, io.EOF) {
				// 关闭后可能先收到 EOF；若收到 subscribe 则失败。
				if err == nil {
					t.Fatal("错误握手仍写出帧")
				}
			}
		})
	}
}

func TestV2LocalRejectsAndStop(t *testing.T) {
	h := newV2UIHarness(t)
	h.handshake()
	h.snapshot(1, 1, 1, "h-1", "甲.png", "会话甲", "character", "正文")
	h.click("扩展面板")
	if open := h.read("openExtensions"); open["handle"] != "h-1" || open["revision"] != 1.0 {
		t.Fatalf("openExtensions 不符：%v", open)
	}
	h.click("扩展面板")
	waitFor(t, h.w, "duplicate")
	h.write(`{"v":2,"type":"result","action":"openExtensions","status":"accepted"}`)
	waitFor(t, h.w, "accepted")

	h.click("发送")
	waitFor(t, h.w, "unavailable")
	h.click("消息")
	h.w.Type("  /help")
	h.click("发送")
	waitFor(t, h.w, "command")
	h.click("消息")
	h.w.Key(ui.Cmd, ui.KeyA)
	h.w.Type("正文一")
	h.click("发送")
	if send := h.read("send"); send["clientRequestId"] != "req-1" || send["text"] != "正文一" {
		t.Fatalf("send 不符：%v", send)
	}
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-1","status":"accepted","generation":5}`)
	waitFor(t, h.w, "accepted")
	h.checkDraft("")
	h.click("停止")
	if stop := h.read("stop"); stop["generation"] != 5.0 || stop["handle"] != "h-1" {
		t.Fatalf("stop 不符：%v", stop)
	}
	h.click("停止")
	waitFor(t, h.w, "duplicate")
	h.write(`{"v":2,"type":"result","action":"stop","generation":5,"status":"accepted"}`)
	waitFor(t, h.w, "accepted")
	h.write(`{"v":2,"type":"result","action":"stop","generation":5,"status":"accepted"}`)
	if h.stderr.Len() != 0 {
		t.Fatalf("停止结果重放导致错误：%s", h.stderr.String())
	}
	h.click("消息")
	h.w.Type("正文二")
	h.click("发送")
	if send := h.read("send"); send["clientRequestId"] != "req-2" || send["text"] != "正文二" {
		t.Fatalf("新发送不符：%v", send)
	}
	h.write(`{"v":2,"type":"result","action":"send","clientRequestId":"req-2","status":"accepted","generation":6}`)
	h.awaitDraft("")
	h.w.Frame()
	h.w.Frame()
	h.click("停止")
	if stop := h.read("stop"); stop["generation"] != 6.0 {
		t.Fatalf("新代次停止不符：%v", stop)
	}
	h.write(`{"v":2,"type":"result","action":"stop","generation":6,"status":"rejected","reason":"generation"}`)
	waitFor(t, h.w, "generation")
}

func TestV2GroupAndIdentityLocalReject(t *testing.T) {
	h := newV2UIHarness(t)
	h.handshake()
	h.snapshot(1, 1, 1, "h-1", "群甲", "群聊甲", "group", "群正文")
	h.click("发送")
	waitFor(t, h.w, "unavailable")
	h.click("消息")
	h.w.Type("群聊正文")
	h.click("发送")
	waitFor(t, h.w, "unavailable")
	h.write(`{"v":2,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"changed"}`)
	h.read("subscribe")
	h.snapshot(1, 1, 2, "h-2", "乙.png", "会话乙", "character", "乙正文")
	waitFor(t, h.w, "乙正文")
	if h.stderr.Len() != 0 {
		t.Fatalf("本地拒绝导致错误：%s", h.stderr.String())
	}
}

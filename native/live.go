package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	maxFrame = 8 << 20
	maxSafe  = 9007199254740991
	maxRows  = 50
)

type protoError struct{ Reason string }

func (e *protoError) Error() string { return e.Reason }

func proto(reason string) error { return &protoError{Reason: reason} }

func reasonOf(err error) string {
	var pe *protoError
	if errors.As(err, &pe) && pe.Reason != "" {
		return pe.Reason
	}
	return "管道已关闭"
}

func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var acc []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(acc)+len(frag) > max {
			return nil, proto("帧超过 8 MiB")
		}
		if err == nil {
			acc = append(acc, frag...)
			line := acc[:len(acc)-1]
			if !utf8.Valid(line) {
				return nil, proto("非法 UTF-8")
			}
			return line, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			acc = append(acc, frag...)
			continue
		}
		if errors.Is(err, io.EOF) {
			acc = append(acc, frag...)
			if len(acc) == 0 {
				return nil, io.EOF
			}
			return nil, proto("非完整行")
		}
		return nil, err
	}
}

func writeJSON(w io.Writer, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	if buf.Len() > maxFrame {
		return proto("帧超过 8 MiB")
	}
	_, err := w.Write(buf.Bytes())
	return err
}

type head struct {
	V    int    `json:"v"`
	Type string `json:"type"`
}

type ackMsg struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Handle string `json:"handle"`
	Epoch  int64  `json:"epoch"`
	Seq    int64  `json:"seq"`
}

type cancelMsg struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Handle string `json:"handle"`
	Epoch  int64  `json:"epoch"`
}

type liveRow struct {
	Index  int64  `json:"index"`
	Author string `json:"author"`
	Text   string `json:"text"`
	Role   string `json:"role"`
	Rich   bool   `json:"rich"`
}

type liveTarget struct {
	Kind   string
	ID     string
	ChatID string
}

type snapshot struct {
	Handle   string
	Epoch    int64
	Revision int64
	Seq      int64
	Target   liveTarget
	Total    int64
	Rows     []liveRow
}

type endFrame struct {
	Handle string
	Epoch  int64
	Seq    int64
	Reason string
}

type inbound struct {
	kind string
	snap snapshot
	end  endFrame
}

func decodeFrame(line []byte) (inbound, error) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	obj, err := decodeObject(dec)
	if err != nil {
		return inbound{}, err
	}
	if err := mustEOF(dec); err != nil {
		return inbound{}, err
	}
	return interpret(obj)
}

func decodeObject(dec *json.Decoder) (map[string]json.RawMessage, error) {
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, proto("帧无效")
	}
	obj := map[string]json.RawMessage{}
	for dec.More() {
		keyTok, err := dec.Token()
		key, ok := keyTok.(string)
		if err != nil || !ok {
			return nil, proto("帧无效")
		}
		if _, exists := obj[key]; exists {
			return nil, proto("帧无效")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, proto("帧无效")
		}
		obj[key] = raw
	}
	tok, err = dec.Token()
	if err != nil || tok != json.Delim('}') {
		return nil, proto("帧无效")
	}
	return obj, nil
}

func mustEOF(dec *json.Decoder) error {
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return proto("帧无效")
	}
	return nil
}

func exactKeys(obj map[string]json.RawMessage, keys ...string) error {
	need := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		need[key] = struct{}{}
	}
	for key := range obj {
		if _, ok := need[key]; !ok {
			return proto("未知字段")
		}
	}
	for _, key := range keys {
		if _, ok := obj[key]; !ok {
			return proto("帧无效")
		}
	}
	return nil
}

func parseString(raw json.RawMessage) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var text string
	if err := dec.Decode(&text); err != nil {
		return "", proto("帧无效")
	}
	if err := mustEOF(dec); err != nil {
		return "", err
	}
	return text, nil
}

func parseBool(raw json.RawMessage) (bool, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var value bool
	if err := dec.Decode(&value); err != nil {
		return false, proto("帧无效")
	}
	if err := mustEOF(dec); err != nil {
		return false, err
	}
	return value, nil
}

func parseInt(raw json.RawMessage, min, max int64) (int64, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var number json.Number
	if err := dec.Decode(&number); err != nil {
		return 0, proto("帧无效")
	}
	if err := mustEOF(dec); err != nil {
		return 0, err
	}
	text := number.String()
	if text == "" || strings.ContainsAny(text, ".eE+") {
		return 0, proto("越界")
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < min || value > max {
		return 0, proto("越界")
	}
	return value, nil
}

func parseVersion(raw json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var number json.Number
	if err := dec.Decode(&number); err != nil {
		return proto("帧无效")
	}
	if err := mustEOF(dec); err != nil {
		return err
	}
	text := number.String()
	if text == "" || strings.ContainsAny(text, ".eE+") {
		return proto("越界")
	}
	if text != "1" {
		return proto("帧无效")
	}
	return nil
}

func pathLike(text string) bool {
	if strings.ContainsAny(text, `/\`) || strings.HasPrefix(text, "~") {
		return true
	}
	return len(text) >= 2 && text[1] == ':' && isASCIILetter(text[0])
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func interpret(obj map[string]json.RawMessage) (inbound, error) {
	rawType, ok := obj["type"]
	if !ok {
		return inbound{}, proto("帧无效")
	}
	typ, err := parseString(rawType)
	if err != nil {
		return inbound{}, proto("帧无效")
	}
	switch typ {
	case "hello", "subscribe", "ack", "cancel":
		return inbound{}, proto("错误方向")
	case "ready", "snapshot", "end":
	default:
		return inbound{}, proto("未知类型")
	}
	rawV, ok := obj["v"]
	if !ok {
		return inbound{}, proto("帧无效")
	}
	if err := parseVersion(rawV); err != nil {
		return inbound{}, err
	}
	switch typ {
	case "ready":
		if err := exactKeys(obj, "v", "type"); err != nil {
			return inbound{}, err
		}
		return inbound{kind: "ready"}, nil
	case "snapshot":
		snap, err := parseSnapshot(obj)
		if err != nil {
			return inbound{}, err
		}
		return inbound{kind: "snapshot", snap: snap}, nil
	default:
		end, err := parseEnd(obj)
		if err != nil {
			return inbound{}, err
		}
		return inbound{kind: "end", end: end}, nil
	}
}

func parseSnapshot(obj map[string]json.RawMessage) (snapshot, error) {
	if err := exactKeys(obj, "v", "type", "handle", "epoch", "revision", "seq", "target", "total", "rows"); err != nil {
		return snapshot{}, err
	}
	handle, err := parseString(obj["handle"])
	if err != nil || handle == "" {
		return snapshot{}, proto("帧无效")
	}
	epoch, err := parseInt(obj["epoch"], 1, maxSafe)
	if err != nil {
		return snapshot{}, err
	}
	revision, err := parseInt(obj["revision"], 1, maxSafe)
	if err != nil {
		return snapshot{}, err
	}
	seq, err := parseInt(obj["seq"], 1, maxSafe)
	if err != nil {
		return snapshot{}, err
	}
	target, err := parseTarget(obj["target"])
	if err != nil {
		return snapshot{}, err
	}
	total, err := parseInt(obj["total"], 0, maxSafe)
	if err != nil {
		return snapshot{}, err
	}
	rows, err := parseRows(obj["rows"], total)
	if err != nil {
		return snapshot{}, err
	}
	return snapshot{Handle: handle, Epoch: epoch, Revision: revision, Seq: seq, Target: target, Total: total, Rows: rows}, nil
}

func parseTarget(raw json.RawMessage) (liveTarget, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	obj, err := decodeObject(dec)
	if err != nil {
		return liveTarget{}, err
	}
	if err := mustEOF(dec); err != nil {
		return liveTarget{}, err
	}
	if err := exactKeys(obj, "kind", "id", "chatId"); err != nil {
		return liveTarget{}, err
	}
	kind, err := parseString(obj["kind"])
	if err != nil || (kind != "character" && kind != "group") {
		return liveTarget{}, proto("帧无效")
	}
	id, err := parseString(obj["id"])
	if err != nil || id == "" {
		return liveTarget{}, proto("帧无效")
	}
	chatID, err := parseString(obj["chatId"])
	if err != nil || chatID == "" {
		return liveTarget{}, proto("帧无效")
	}
	if pathLike(id) || pathLike(chatID) {
		return liveTarget{}, proto("标识含路径")
	}
	return liveTarget{Kind: kind, ID: id, ChatID: chatID}, nil
}

func parseRows(raw json.RawMessage, total int64) ([]liveRow, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('[') {
		return nil, proto("帧无效")
	}
	want := total
	if want > maxRows {
		want = maxRows
	}
	var rows []liveRow
	for dec.More() {
		if int64(len(rows)) >= want {
			return nil, proto("行数不符")
		}
		obj, err := decodeObject(dec)
		if err != nil {
			return nil, err
		}
		row, err := parseRow(obj)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	tok, err = dec.Token()
	if err != nil || tok != json.Delim(']') {
		return nil, proto("帧无效")
	}
	if err := mustEOF(dec); err != nil {
		return nil, err
	}
	if int64(len(rows)) != want {
		return nil, proto("行数不符")
	}
	start := total - int64(len(rows))
	for i, row := range rows {
		if row.Index != start+int64(i) {
			return nil, proto("下标不连续")
		}
	}
	return rows, nil
}

func parseRow(obj map[string]json.RawMessage) (liveRow, error) {
	if err := exactKeys(obj, "index", "author", "text", "role", "rich"); err != nil {
		return liveRow{}, err
	}
	index, err := parseInt(obj["index"], 0, maxSafe)
	if err != nil {
		return liveRow{}, err
	}
	author, err := parseString(obj["author"])
	if err != nil {
		return liveRow{}, err
	}
	text, err := parseString(obj["text"])
	if err != nil {
		return liveRow{}, err
	}
	role, err := parseString(obj["role"])
	if err != nil || (role != "user" && role != "assistant" && role != "system") {
		return liveRow{}, proto("帧无效")
	}
	rich, err := parseBool(obj["rich"])
	if err != nil {
		return liveRow{}, err
	}
	return liveRow{Index: index, Author: author, Text: text, Role: role, Rich: rich}, nil
}

func parseEnd(obj map[string]json.RawMessage) (endFrame, error) {
	if err := exactKeys(obj, "v", "type", "handle", "epoch", "seq", "reason"); err != nil {
		return endFrame{}, err
	}
	handle, err := parseString(obj["handle"])
	if err != nil || handle == "" {
		return endFrame{}, proto("帧无效")
	}
	epoch, err := parseInt(obj["epoch"], 1, maxSafe)
	if err != nil {
		return endFrame{}, err
	}
	seq, err := parseInt(obj["seq"], 1, maxSafe)
	if err != nil {
		return endFrame{}, err
	}
	reason, err := parseString(obj["reason"])
	if err != nil || (reason != "changed" && reason != "cancelled" && reason != "closed") {
		return endFrame{}, proto("帧无效")
	}
	return endFrame{Handle: handle, Epoch: epoch, Seq: seq, Reason: reason}, nil
}

type phase int

const (
	phaseReady phase = iota
	phaseWait
	phaseActive
	phaseIdle
)

type subState struct {
	handle     string
	epoch      int64
	revision   int64
	seq        int64
	target     liveTarget
	cancelSent bool
}

// 只保留还没送出的最后一次点击。缓冲里的旧信号不能把新会话上的点击丢掉。
type cancelBox struct {
	mu   sync.Mutex
	cur  *cancelIntent
	kick chan struct{}
}

type cancelIntent struct {
	handle string
	epoch  int64
	done   chan struct{}
	once   sync.Once
	sent   bool
}

func newCancelBox() *cancelBox {
	return &cancelBox{kick: make(chan struct{}, 1)}
}

func (b *cancelBox) push(handle string, epoch int64) *cancelIntent {
	in := &cancelIntent{handle: handle, epoch: epoch, done: make(chan struct{})}
	b.mu.Lock()
	prev := b.cur
	b.cur = in
	b.mu.Unlock()
	if prev != nil {
		prev.finish(false)
	}
	select {
	case b.kick <- struct{}{}:
	default:
	}
	return in
}

func (b *cancelBox) take() *cancelIntent {
	b.mu.Lock()
	defer b.mu.Unlock()
	in := b.cur
	b.cur = nil
	return in
}

func (in *cancelIntent) finish(sent bool) {
	in.once.Do(func() {
		in.sent = sent
		close(in.done)
	})
}

type session struct {
	ctx   context.Context
	br    *bufio.Reader
	out   io.Writer
	errW  io.Writer
	apply func(liveState) error
	box   *cancelBox
	phase phase
	sub   subState
}

func serve(ctx context.Context, in io.ReadCloser, out io.WriteCloser, errW io.Writer, apply func(liveState) error, box *cancelBox) error {
	defer in.Close()
	defer out.Close()
	s := &session{
		ctx:   ctx,
		br:    bufio.NewReader(in),
		out:   out,
		errW:  errW,
		apply: apply,
		box:   box,
		phase: phaseReady,
	}
	if err := writeJSON(out, head{V: 1, Type: "hello"}); err != nil {
		return s.fail(err)
	}
	for {
		if ctx.Err() != nil {
			s.shutdown()
			return nil
		}
		line, err := s.readFrame()
		if ctx.Err() != nil {
			s.shutdown()
			return nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return s.onEOF()
			}
			return s.fail(err)
		}
		if err := s.onFrame(line); err != nil {
			if ctx.Err() != nil {
				s.shutdown()
				return nil
			}
			return s.fail(err)
		}
	}
}

func (s *session) readFrame() ([]byte, error) {
	type got struct {
		line []byte
		err  error
	}
	ch := make(chan got, 1)
	go func() {
		line, err := readLine(s.br, maxFrame)
		ch <- got{line, err}
	}()
	for {
		select {
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		case <-s.box.kick:
			intent := s.box.take()
			if intent == nil {
				continue
			}
			sent, err := s.emitCancel(intent.handle, intent.epoch)
			intent.finish(sent)
			if err != nil {
				return nil, err
			}
		case g := <-ch:
			return g.line, g.err
		}
	}
}

func (s *session) onFrame(line []byte) error {
	in, err := decodeFrame(line)
	if err != nil {
		return err
	}
	switch s.phase {
	case phaseReady:
		if in.kind != "ready" {
			return proto("帧无效")
		}
		return s.subscribe()
	case phaseWait, phaseActive:
		switch in.kind {
		case "snapshot":
			return s.onSnapshot(in.snap)
		case "end":
			return s.onEnd(in.end)
		default:
			return proto("帧无效")
		}
	default:
		return proto("帧无效")
	}
}

func (s *session) subscribe() error {
	s.sub = subState{}
	s.phase = phaseWait
	if err := s.apply(liveState{Status: "等待当前会话"}); err != nil {
		return err
	}
	return writeJSON(s.out, head{V: 1, Type: "subscribe"})
}

func (s *session) onSnapshot(frame snapshot) error {
	if err := s.checkSnapshot(frame); err != nil {
		return err
	}
	s.sub.handle = frame.Handle
	s.sub.epoch = frame.Epoch
	s.sub.revision = frame.Revision
	s.sub.seq = frame.Seq
	s.sub.target = frame.Target
	s.phase = phaseActive
	rows := make([]liveRow, len(frame.Rows))
	copy(rows, frame.Rows)
	state := liveState{
		Handle: frame.Handle,
		Epoch:  frame.Epoch,
		Kind:   frame.Target.Kind,
		ID:     frame.Target.ID,
		ChatID: frame.Target.ChatID,
		Total:  frame.Total,
		Rows:   rows,
		Active: true,
	}
	if frame.Total == 0 {
		state.Status = "会话中还没有消息"
	}
	if err := s.apply(state); err != nil {
		return err
	}
	return writeJSON(s.out, ackMsg{V: 1, Type: "ack", Handle: frame.Handle, Epoch: frame.Epoch, Seq: frame.Seq})
}

func (s *session) checkSnapshot(frame snapshot) error {
	if s.phase == phaseWait {
		if frame.Seq != 1 {
			return proto("序号不连续")
		}
		return nil
	}
	if s.phase != phaseActive {
		return proto("帧无效")
	}
	if frame.Handle != s.sub.handle || frame.Epoch != s.sub.epoch || frame.Target != s.sub.target {
		return proto("身份不一致")
	}
	if frame.Revision <= s.sub.revision {
		return proto("修订未递增")
	}
	if frame.Seq != s.sub.seq+1 {
		return proto("序号不连续")
	}
	return nil
}

func (s *session) onEnd(frame endFrame) error {
	if s.phase != phaseActive {
		return proto("帧无效")
	}
	if frame.Handle != s.sub.handle || frame.Epoch != s.sub.epoch {
		return proto("身份不一致")
	}
	if frame.Seq != s.sub.seq+1 {
		return proto("序号不连续")
	}

	switch frame.Reason {
	case "changed":
		return s.subscribe()
	case "cancelled":
		s.phase = phaseIdle
		s.sub = subState{}
		return s.apply(liveState{Status: "已取消"})
	case "closed":
		s.phase = phaseIdle
		s.sub = subState{}
		return s.apply(liveState{Status: "已离开会话"})
	default:
		return proto("帧无效")
	}
}

func (s *session) emitCancel(handle string, epoch int64) (bool, error) {
	if handle == "" || s.phase != phaseActive || s.sub.cancelSent || s.sub.handle != handle || s.sub.epoch != epoch {
		return false, nil
	}
	if err := writeJSON(s.out, cancelMsg{V: 1, Type: "cancel", Handle: handle, Epoch: epoch}); err != nil {
		return false, err
	}
	s.sub.cancelSent = true
	return true, nil
}

func (s *session) shutdown() {
	_, _ = s.emitCancel(s.sub.handle, s.sub.epoch)
}

func (s *session) onEOF() error {
	if s.phase == phaseIdle {
		return nil
	}
	fmt.Fprintf(s.errW, "yy-stdio: 管道已关闭\n")
	if s.ctx.Err() == nil {
		_ = s.apply(liveState{Status: "管道已关闭"})
	}
	return nil
}

func (s *session) fail(err error) error {
	msg := reasonOf(err)
	fmt.Fprintf(s.errW, "yy-stdio: %s\n", msg)
	if s.ctx.Err() == nil {
		_ = s.apply(liveState{Status: msg, Failed: true})
	}
	return err
}

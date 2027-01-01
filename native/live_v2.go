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

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxCompletedSends = 64

var capabilitiesV2 = []string{"openExtensions", "send", "stop"}

type resultMsg struct {
	Action          string
	Status          string
	Reason          string
	ClientRequestID string
	Generation      int64
}

type inboundV2 struct {
	kind string
	snap snapshot
	end  endFrame
	res  resultMsg
}

type sendAttempt struct {
	id           string
	text         string
	targetKey    string
	draftVersion uint64
}

type sendRecord struct {
	id         string
	status     string
	reason     string
	generation int64
}

type stopRecord struct {
	generation int64
	status     string
	reason     string
}

type intentKind int

const (
	intentCancel intentKind = iota
	intentOpen
	intentSend
	intentStop
)

type intent struct {
	kind         intentKind
	handle       string
	epoch        int64
	revision     int64
	text         string
	draftVersion uint64
	generation   int64
	done         chan struct{}
	once         sync.Once
	sent         bool
}

func (in *intent) finish(sent bool) {
	in.once.Do(func() {
		in.sent = sent
		close(in.done)
	})
}

type intentBox struct {
	mu   sync.Mutex
	cur  *intent
	kick chan struct{}
}

func newIntentBox() *intentBox {
	return &intentBox{kick: make(chan struct{}, 1)}
}

func (b *intentBox) push(in *intent) *intent {
	if in.done == nil {
		in.done = make(chan struct{})
	}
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

func (b *intentBox) take() *intent {
	b.mu.Lock()
	defer b.mu.Unlock()
	in := b.cur
	b.cur = nil
	return in
}

func parseVersionV2(raw json.RawMessage) error {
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
	if text != "2" {
		return proto("帧无效")
	}
	return nil
}

func parseCapabilities(raw json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var value any
	if err := dec.Decode(&value); err != nil {
		return proto("能力不符")
	}
	if err := mustEOF(dec); err != nil {
		return proto("能力不符")
	}
	arr, ok := value.([]any)
	if !ok || len(arr) != len(capabilitiesV2) {
		return proto("能力不符")
	}
	for i, want := range capabilitiesV2 {
		got, ok := arr[i].(string)
		if !ok || got != want {
			return proto("能力不符")
		}
	}
	return nil
}

func validRequestID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func parseReason(raw json.RawMessage) (string, error) {
	reason, err := parseString(raw)
	if err != nil {
		return "", err
	}
	switch reason {
	case "identity", "duplicate", "command", "generation", "unavailable":
		return reason, nil
	default:
		return "", proto("帧无效")
	}
}

func parseResult(obj map[string]json.RawMessage) (resultMsg, error) {
	actionRaw, ok := obj["action"]
	if !ok {
		return resultMsg{}, proto("帧无效")
	}
	action, err := parseString(actionRaw)
	if err != nil {
		return resultMsg{}, proto("帧无效")
	}
	statusRaw, ok := obj["status"]
	if !ok {
		return resultMsg{}, proto("帧无效")
	}
	status, err := parseString(statusRaw)
	if err != nil || (status != "accepted" && status != "rejected") {
		return resultMsg{}, proto("帧无效")
	}
	keys := []string{"v", "type", "action", "status"}
	switch action {
	case "openExtensions":
		if status == "rejected" {
			keys = append(keys, "reason")
		}
	case "send":
		keys = append(keys, "clientRequestId")
		if status == "accepted" {
			keys = append(keys, "generation")
		} else {
			keys = append(keys, "reason")
		}
	case "stop":
		keys = append(keys, "generation")
		if status == "rejected" {
			keys = append(keys, "reason")
		}
	default:
		return resultMsg{}, proto("帧无效")
	}
	if err := exactKeys(obj, keys...); err != nil {
		return resultMsg{}, err
	}
	res := resultMsg{Action: action, Status: status}
	if status == "rejected" {
		reason, err := parseReason(obj["reason"])
		if err != nil {
			return resultMsg{}, err
		}
		res.Reason = reason
	}
	if action == "send" {
		id, err := parseString(obj["clientRequestId"])
		if err != nil || !validRequestID(id) {
			return resultMsg{}, proto("帧无效")
		}
		res.ClientRequestID = id
	}
	if _, hasGen := obj["generation"]; hasGen {
		gen, err := parseInt(obj["generation"], 1, maxSafe)
		if err != nil {
			return resultMsg{}, err
		}
		res.Generation = gen
	}
	return res, nil
}

func decodeFrameV2(line []byte) (inboundV2, error) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	obj, err := decodeObject(dec)
	if err != nil {
		return inboundV2{}, err
	}
	if err := mustEOF(dec); err != nil {
		return inboundV2{}, err
	}
	rawType, ok := obj["type"]
	if !ok {
		return inboundV2{}, proto("帧无效")
	}
	typ, err := parseString(rawType)
	if err != nil {
		return inboundV2{}, proto("帧无效")
	}
	switch typ {
	case "hello", "subscribe", "ack", "cancel", "openExtensions", "send", "stop":
		return inboundV2{}, proto("错误方向")
	case "ready", "snapshot", "end", "result":
	default:
		return inboundV2{}, proto("未知类型")
	}
	rawV, ok := obj["v"]
	if !ok {
		return inboundV2{}, proto("帧无效")
	}
	if err := parseVersionV2(rawV); err != nil {
		return inboundV2{}, err
	}
	switch typ {
	case "ready":
		if err := exactKeys(obj, "v", "type", "capabilities"); err != nil {
			return inboundV2{}, err
		}
		if err := parseCapabilities(obj["capabilities"]); err != nil {
			return inboundV2{}, err
		}
		return inboundV2{kind: "ready"}, nil
	case "snapshot":
		snap, err := parseSnapshot(obj)
		if err != nil {
			return inboundV2{}, err
		}
		return inboundV2{kind: "snapshot", snap: snap}, nil
	case "end":
		end, err := parseEnd(obj)
		if err != nil {
			return inboundV2{}, err
		}
		return inboundV2{kind: "end", end: end}, nil
	default:
		res, err := parseResult(obj)
		if err != nil {
			return inboundV2{}, err
		}
		return inboundV2{kind: "result", res: res}, nil
	}
}

type v2Session struct {
	ctx          context.Context
	br           *bufio.Reader
	out          io.Writer
	errW         io.Writer
	apply        func(liveState) error
	box          *intentBox
	phase        phase
	sub          subState
	snap         snapshot
	status       string
	ackReady     bool
	changedWait  bool
	nextReq      int64
	openInFlight bool
	sendInFlight *sendAttempt
	completed    []sendRecord
	stopInFlight bool
	stopPending  int64
	hasGen       bool
	gen          int64
	stopped      bool
	stopDisabled bool
	staleOpen    bool
	staleSend    *sendAttempt
	staleSendRes []sendRecord
	staleStop    bool
	staleStopGen int64
	staleStopRes *stopRecord
}

type openFrameV2 struct {
	V        int    `json:"v"`
	Type     string `json:"type"`
	Handle   string `json:"handle"`
	Epoch    int64  `json:"epoch"`
	Revision int64  `json:"revision"`
}

type sendFrameV2 struct {
	V               int    `json:"v"`
	Type            string `json:"type"`
	Handle          string `json:"handle"`
	Epoch           int64  `json:"epoch"`
	Revision        int64  `json:"revision"`
	ClientRequestID string `json:"clientRequestId"`
	Text            string `json:"text"`
}

type stopFrameV2 struct {
	V          int    `json:"v"`
	Type       string `json:"type"`
	Handle     string `json:"handle"`
	Epoch      int64  `json:"epoch"`
	Revision   int64  `json:"revision"`
	Generation int64  `json:"generation"`
}

type cancelFrameV2 struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Handle string `json:"handle"`
	Epoch  int64  `json:"epoch"`
}

type ackFrameV2 struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Handle string `json:"handle"`
	Epoch  int64  `json:"epoch"`
	Seq    int64  `json:"seq"`
}

type simpleFrameV2 struct {
	V    int    `json:"v"`
	Type string `json:"type"`
}

func targetKey(t liveTarget) string {
	return t.Kind + "\x00" + t.ID + "\x00" + t.ChatID
}

func serveV2(ctx context.Context, in io.ReadCloser, out io.WriteCloser, errW io.Writer, apply func(liveState) error, box *intentBox) error {
	defer in.Close()
	defer out.Close()
	s := &v2Session{
		ctx:     ctx,
		br:      bufio.NewReader(in),
		out:     out,
		errW:    errW,
		apply:   apply,
		box:     box,
		phase:   phaseReady,
		nextReq: 1,
	}
	if err := writeJSON(out, simpleFrameV2{V: 2, Type: "hello"}); err != nil {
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

func (s *v2Session) readFrame() ([]byte, error) {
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
			in := s.box.take()
			if in == nil {
				continue
			}
			sent, err := s.handleIntent(in)
			in.finish(sent)
			if err != nil {
				return nil, err
			}
		case g := <-ch:
			return g.line, g.err
		}
	}
}

func (s *v2Session) onFrame(line []byte) error {
	in, err := decodeFrameV2(line)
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
			if s.phase != phaseActive {
				return proto("帧无效")
			}
			return s.onEnd(in.end)
		case "result":
			if s.phase == phaseActive {
				return s.onActiveResult(in.res)
			}
			if s.changedWait {
				return s.onStaleResult(in.res)
			}
			return proto("帧无效")
		default:
			return proto("帧无效")
		}
	default:
		return proto("帧无效")
	}
}

func (s *v2Session) subscribe() error {
	s.sub = subState{}
	s.phase = phaseWait
	s.ackReady = false
	s.snap = snapshot{}
	s.status = "等待当前会话"
	if err := s.push(); err != nil {
		return err
	}
	return writeJSON(s.out, simpleFrameV2{V: 2, Type: "subscribe"})
}

func (s *v2Session) buildState() liveState {
	st := liveState{Version: 2, Status: s.status}
	if s.phase == phaseActive {
		rows := make([]liveRow, len(s.snap.Rows))
		copy(rows, s.snap.Rows)
		st.Handle = s.snap.Handle
		st.Epoch = s.snap.Epoch
		st.Revision = s.snap.Revision
		st.Kind = s.snap.Target.Kind
		st.ID = s.snap.Target.ID
		st.ChatID = s.snap.Target.ChatID
		st.Total = s.snap.Total
		st.Rows = rows
		st.Active = true
		st.HasGeneration = s.hasGen
		st.Generation = s.gen
		st.Stopped = s.stopped
		st.StopDisabled = s.stopDisabled
	}
	return st
}

func (s *v2Session) push() error {
	return s.apply(s.buildState())
}

func (s *v2Session) setStatus(status string) error {
	s.status = status
	return s.push()
}

func (s *v2Session) onSnapshot(frame snapshot) error {
	if s.phase == phaseWait {
		if frame.Seq != 1 {
			return proto("序号不连续")
		}
		s.changedWait = false
		s.staleOpen = false
		s.staleSend = nil
		s.staleSendRes = nil
		s.staleStop = false
		s.staleStopRes = nil
	} else if s.phase == phaseActive {
		if frame.Handle != s.sub.handle || frame.Epoch != s.sub.epoch || frame.Target != s.sub.target {
			return proto("身份不一致")
		}
		if frame.Revision <= s.sub.revision {
			return proto("修订未递增")
		}
		if frame.Seq != s.sub.seq+1 {
			return proto("序号不连续")
		}
	} else {
		return proto("帧无效")
	}
	s.sub.handle = frame.Handle
	s.sub.epoch = frame.Epoch
	s.sub.revision = frame.Revision
	s.sub.seq = frame.Seq
	s.sub.target = frame.Target
	s.phase = phaseActive
	s.snap = frame
	s.ackReady = false
	s.status = ""
	if frame.Total == 0 {
		s.status = "会话中还没有消息"
	}
	if err := s.push(); err != nil {
		return err
	}
	if err := writeJSON(s.out, ackFrameV2{V: 2, Type: "ack", Handle: frame.Handle, Epoch: frame.Epoch, Seq: frame.Seq}); err != nil {
		return err
	}
	s.ackReady = true
	return nil
}

func (s *v2Session) onEnd(frame endFrame) error {
	if frame.Handle != s.sub.handle || frame.Epoch != s.sub.epoch {
		return proto("身份不一致")
	}
	if frame.Seq != s.sub.seq+1 {
		return proto("序号不连续")
	}
	switch frame.Reason {
	case "changed":
		s.saveStale()
		s.dropSubscription()
		s.changedWait = true
		return s.subscribe()
	case "cancelled":
		s.dropSubscription()
		s.phase = phaseIdle
		s.status = "已取消"
		return s.push()
	case "closed":
		s.dropSubscription()
		s.phase = phaseIdle
		s.status = "已离开会话"
		return s.push()
	default:
		return proto("帧无效")
	}
}

func (s *v2Session) saveStale() {
	s.staleOpen = s.openInFlight
	s.staleSend = s.sendInFlight
	s.staleStop = s.stopInFlight
	s.staleStopGen = s.stopPending
}

func (s *v2Session) dropSubscription() {
	s.openInFlight = false
	s.sendInFlight = nil
	s.stopInFlight = false
	s.stopPending = 0
	s.hasGen = false
	s.gen = 0
	s.stopped = false
	s.stopDisabled = false
	s.completed = nil
	s.ackReady = false
	s.sub = subState{}
	s.snap = snapshot{}
}

func (s *v2Session) handleIntent(in *intent) (bool, error) {
	if in.kind == intentCancel {
		return s.emitCancel(in.handle, in.epoch)
	}
	if !s.ackReady || s.phase != phaseActive || in.handle == "" ||
		in.handle != s.sub.handle || in.epoch != s.sub.epoch || in.revision != s.sub.revision {
		return false, s.setStatus("identity")
	}
	switch in.kind {
	case intentOpen:
		if s.openInFlight {
			return false, s.setStatus("duplicate")
		}
		if err := writeJSON(s.out, openFrameV2{V: 2, Type: "openExtensions", Handle: s.sub.handle, Epoch: s.sub.epoch, Revision: s.sub.revision}); err != nil {
			return false, err
		}
		s.openInFlight = true
		return true, nil
	case intentSend:
		if s.sub.target.Kind == "group" {
			return false, s.setStatus("unavailable")
		}
		trimmed := strings.TrimSpace(in.text)
		if trimmed == "" {
			return false, s.setStatus("unavailable")
		}
		if strings.HasPrefix(trimmed, "/") {
			return false, s.setStatus("command")
		}
		if s.sendInFlight != nil {
			return false, s.setStatus("duplicate")
		}
		id := fmt.Sprintf("req-%d", s.nextReq)
		if err := writeJSON(s.out, sendFrameV2{V: 2, Type: "send", Handle: s.sub.handle, Epoch: s.sub.epoch, Revision: s.sub.revision, ClientRequestID: id, Text: in.text}); err != nil {
			return false, err
		}
		s.nextReq++
		s.sendInFlight = &sendAttempt{id: id, text: in.text, targetKey: targetKey(s.sub.target), draftVersion: in.draftVersion}
		return true, nil
	case intentStop:
		if s.sub.target.Kind == "group" {
			return false, s.setStatus("unavailable")
		}
		if !s.hasGen || in.generation == 0 {
			return false, s.setStatus("unavailable")
		}
		if in.generation != s.gen {
			return false, s.setStatus("generation")
		}
		if s.stopInFlight || s.stopped {
			return false, s.setStatus("duplicate")
		}
		if s.stopDisabled {
			return false, s.setStatus("generation")
		}
		if err := writeJSON(s.out, stopFrameV2{V: 2, Type: "stop", Handle: s.sub.handle, Epoch: s.sub.epoch, Revision: s.sub.revision, Generation: in.generation}); err != nil {
			return false, err
		}
		s.stopInFlight = true
		s.stopPending = in.generation
		return true, nil
	default:
		return false, nil
	}
}

func (s *v2Session) emitCancel(handle string, epoch int64) (bool, error) {
	if handle == "" || s.phase != phaseActive || s.sub.cancelSent || s.sub.handle != handle || s.sub.epoch != epoch {
		return false, nil
	}
	if err := writeJSON(s.out, cancelFrameV2{V: 2, Type: "cancel", Handle: handle, Epoch: epoch}); err != nil {
		return false, err
	}
	s.sub.cancelSent = true
	return true, nil
}

func (s *v2Session) recordCompleted(rec sendRecord) {
	if len(s.completed) >= maxCompletedSends {
		s.completed = s.completed[1:]
	}
	s.completed = append(s.completed, rec)
}

func (s *v2Session) findCompleted(id string) (sendRecord, bool) {
	for _, rec := range s.completed {
		if rec.id == id {
			return rec, true
		}
	}
	return sendRecord{}, false
}

func sameSendRecord(rec sendRecord, res resultMsg) bool {
	return rec.id == res.ClientRequestID && rec.status == res.Status && rec.reason == res.Reason && rec.generation == res.Generation
}

func (s *v2Session) onActiveResult(res resultMsg) error {
	switch res.Action {
	case "openExtensions":
		if !s.openInFlight {
			return proto("帧无效")
		}
		s.openInFlight = false
		if res.Status == "accepted" {
			return s.setStatus("accepted")
		}
		return s.setStatus(res.Reason)
	case "send":
		rec := sendRecord{id: res.ClientRequestID, status: res.Status, reason: res.Reason, generation: res.Generation}
		if s.sendInFlight != nil && s.sendInFlight.id == res.ClientRequestID {
			attempt := s.sendInFlight
			s.sendInFlight = nil
			s.recordCompleted(rec)
			if res.Status == "accepted" {
				s.hasGen = true
				s.gen = res.Generation
				s.stopped = false
				s.stopDisabled = false
				s.status = "accepted"
				st := s.buildState()
				st.DraftClear = &draftClear{Key: attempt.targetKey, Expected: encodeDraftClear(attempt.draftVersion, attempt.text)}
				return s.apply(st)
			}
			return s.setStatus(res.Reason)
		}
		if old, ok := s.findCompleted(res.ClientRequestID); ok {
			if sameSendRecord(old, res) {
				return nil
			}
			return proto("帧无效")
		}
		return proto("帧无效")
	case "stop":
		if s.stopInFlight && res.Generation == s.stopPending {
			s.stopInFlight = false
			s.stopPending = 0
			if res.Generation == s.gen {
				if res.Status == "accepted" {
					s.stopped = true
				} else if res.Reason == "generation" {
					s.stopDisabled = true
				}
			}
			if res.Status == "accepted" {
				return s.setStatus("accepted")
			}
			return s.setStatus(res.Reason)
		}
		if res.Status == "accepted" && res.Generation == s.gen && (s.stopped || s.stopInFlight) {
			return nil
		}
		return proto("帧无效")
	default:
		return proto("帧无效")
	}
}

func sameStopRecord(rec stopRecord, res resultMsg) bool {
	return rec.generation == res.Generation && rec.status == res.Status && rec.reason == res.Reason
}

func (s *v2Session) onStaleResult(res resultMsg) error {
	switch res.Action {
	case "openExtensions":
		if s.staleOpen {
			s.staleOpen = false
			return nil
		}
		return proto("帧无效")
	case "send":
		rec := sendRecord{id: res.ClientRequestID, status: res.Status, reason: res.Reason, generation: res.Generation}
		if s.staleSend != nil && s.staleSend.id == res.ClientRequestID {
			s.staleSend = nil
			s.staleSendRes = append(s.staleSendRes, rec)
			return nil
		}
		for _, old := range s.staleSendRes {
			if old.id == res.ClientRequestID {
				if old == rec {
					return nil
				}
				return proto("帧无效")
			}
		}
		return proto("帧无效")
	case "stop":
		rec := stopRecord{generation: res.Generation, status: res.Status, reason: res.Reason}
		if s.staleStop && res.Generation == s.staleStopGen {
			s.staleStop = false
			s.staleStopRes = &rec
			return nil
		}
		if s.staleStopRes != nil && sameStopRecord(*s.staleStopRes, res) {
			return nil
		}
		return proto("帧无效")
	default:
		return proto("帧无效")
	}
}

func (s *v2Session) shutdown() {
	_, _ = s.emitCancel(s.sub.handle, s.sub.epoch)
}

func (s *v2Session) onEOF() error {
	if s.phase == phaseIdle {
		return nil
	}
	fmt.Fprintf(s.errW, "yy-stdio: 管道已关闭\n")
	if s.ctx.Err() == nil {
		_ = s.apply(liveState{Version: 2, Status: "管道已关闭"})
	}
	return nil
}

func (s *v2Session) fail(err error) error {
	msg := reasonOf(err)
	fmt.Fprintf(s.errW, "yy-stdio: %s\n", msg)
	if s.ctx.Err() == nil {
		_ = s.apply(liveState{Version: 2, Status: msg, Failed: true})
	}
	return err
}

func encodeDraftClear(version uint64, text string) string {
	return strconv.FormatUint(version, 10) + "\x00" + text
}

func decodeDraftClear(value string) (uint64, string, bool) {
	head, text, ok := strings.Cut(value, "\x00")
	if !ok {
		return 0, "", false
	}
	version, err := strconv.ParseUint(head, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return version, text, true
}

type draftBridge struct {
	mu         sync.Mutex
	drafts     map[string]string
	versions   map[string]uint64
	currentKey string
	draft      *ui.Signal[string]
}

func newDraftBridge(draft *ui.Signal[string]) *draftBridge {
	return &draftBridge{drafts: map[string]string{}, versions: map[string]uint64{}, draft: draft}
}

func (b *draftBridge) onInput() {
	text := b.draft.Peek()
	b.mu.Lock()
	key := b.currentKey
	if key != "" {
		b.drafts[key] = text
		b.versions[key]++
	}
	b.mu.Unlock()
}

func (b *draftBridge) version() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.currentKey == "" {
		return 0
	}
	return b.versions[b.currentKey]
}

func (b *draftBridge) apply(next liveState) {
	key := ""
	if next.Active && next.Kind != "" && next.ID != "" && next.ChatID != "" {
		key = targetKey(liveTarget{Kind: next.Kind, ID: next.ID, ChatID: next.ChatID})
	}
	if key == "" && b.currentKey != "" {
		b.mu.Lock()
		b.drafts[b.currentKey] = b.draft.Peek()
		b.mu.Unlock()
	}
	if key != "" && key != b.currentKey {
		b.mu.Lock()
		if b.currentKey != "" {
			b.drafts[b.currentKey] = b.draft.Peek()
		}
		b.currentKey = key
		if _, ok := b.versions[key]; !ok {
			b.versions[key] = 0
		}
		loaded := b.drafts[key]
		b.mu.Unlock()
		b.draft.Set(loaded)
	}
	if next.DraftClear != nil {
		clear := next.DraftClear
		version, expected, ok := decodeDraftClear(clear.Expected)
		if ok && b.currentKey == clear.Key {
			b.mu.Lock()
			matches := b.versions[clear.Key] == version && b.draft.Peek() == expected
			if matches {
				b.drafts[clear.Key] = ""
				b.versions[clear.Key]++
			}
			b.mu.Unlock()
			if matches {
				b.draft.Set("")
			}
		}
	}
}

func liveV2Page(in io.ReadCloser, out io.WriteCloser, errW io.Writer) {
	state := ui.NewSignal(&liveState{Status: "正在连接", Version: 2})
	draft := ui.NewSignal("")
	bridge := newDraftBridge(draft)
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	box := newIntentBox()
	go func() {
		_ = serveV2(ctx, in, out, errW, func(next liveState) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			done := make(chan struct{})
			c.Post(func() {
				defer close(done)
				if ctx.Err() != nil {
					return
				}
				bridge.apply(next)
				cp := next
				cp.DraftClear = nil
				state.Set(&cp)
			})
			select {
			case <-done:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}, box)
		if ctx.Err() != nil || !mygo.App.IsReady() {
			return
		}
		mygo.App.Quit()
	}()
	push := func(in *intent) {
		box.push(in)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(state.Get, func(st *liveState) {
			renderLiveV2(*st, draft, bridge, push)
		})
	})
}

func renderLiveV2(st liveState, draft *ui.Signal[string], bridge *draftBridge, push func(*intent)) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(toolbar).Children(func() {
			if st.ID != "" {
				ui.Text(kindLabel(st.Kind)).Style(title)
				ui.Text(st.ID).Style(title)
				ui.Text(st.ChatID).Style(muted)
				ui.Text(fmt.Sprintf("共 %d 楼", st.Total)).Style(muted, s.Grow(1))
			} else {
				ui.Text("当前会话").Style(title, s.Grow(1))
			}
			if st.Status != "" && st.Active {
				ui.Text(st.Status).Style(muted)
			}
			handle, epoch := st.Handle, st.Epoch
			ui.Button("取消").Disabled(func() bool { return !st.Active || handle == "" }).OnClick(func() {
				if handle != "" {
					push(&intent{kind: intentCancel, handle: handle, epoch: epoch})
				}
			})
		})
		if st.Active {
			handle, epoch, revision := st.Handle, st.Epoch, st.Revision
			gen := st.Generation
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(8, 20)).Children(func() {
				ui.Button("扩展面板").OnClick(func() {
					push(&intent{kind: intentOpen, handle: handle, epoch: epoch, revision: revision})
				})
				ui.TextInput(draft).Label("消息").Placeholder("输入发送正文").OnChange(bridge.onInput).Style(s.Grow(1))
				ui.Button("发送").OnClick(func() {
					push(&intent{kind: intentSend, handle: handle, epoch: epoch, revision: revision, text: draft.Peek(), draftVersion: bridge.version()})
				})
				ui.Button("停止").Disabled(func() bool {
					return !st.HasGeneration || st.Stopped || st.StopDisabled || st.Kind == "group"
				}).OnClick(func() {
					push(&intent{kind: intentStop, handle: handle, epoch: epoch, revision: revision, generation: gen})
				})
			})
		}
		ui.Box().Style(rule)
		if !st.Active {
			notice(st.Status)
			return
		}
		if len(st.Rows) == 0 {
			notice(st.Status)
			return
		}
		ui.List(st.Rows, func(m liveRow) int64 { return m.Index }, func(m liveRow, _ ui.ListRow) {
			ui.Column().Style(s.Padding(14, 22), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(rowAuthor(m)).Style(s.FontWeight(s.Bold), s.TextColor(accent), s.MaxLines(1))
					ui.Text(fmt.Sprintf("#%d", m.Index)).Style(muted)
					if m.Rich {
						ui.Text("交互留在 TT").Style(muted)
					}
				})
				ui.Text(m.Text).Selectable()
			})
		}).EstimatedRowHeight(88).Overscan(1).FollowEnd().Style(fill)
	})
}

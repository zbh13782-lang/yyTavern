package main

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

func floorQuery(q string, n int) (int, bool) {
	suffix, ok := strings.CutPrefix(q, "#")
	if !ok {
		return 0, false
	}
	index, err := strconv.Atoi(suffix)
	if err != nil {
		return 0, false
	}
	if index < 0 || index >= n {
		return -1, true
	}
	return index, true
}

func findMessages(messages []message, q string) []int {
	if index, ok := floorQuery(q, len(messages)); ok {
		if index < 0 {
			return []int{}
		}
		return []int{index}
	}
	var gen atomic.Int64
	gen.Store(1)
	hits, ok := searchText(context.Background(), messages, q, 1, &gen)
	if !ok {
		return []int{}
	}
	return hits
}

func searchText(ctx context.Context, messages []message, q string, gen int, current *atomic.Int64) ([]int, bool) {
	hits := make([]int, 0)
	for i := range messages {
		if ctx.Err() != nil || current.Load() != int64(gen) {
			return nil, false
		}
		if strings.Contains(messages[i].Text, q) {
			hits = append(hits, i)
		}
	}
	if ctx.Err() != nil || current.Load() != int64(gen) {
		return nil, false
	}
	return hits, true
}

func nextMatchPos(pos, step, n int) int {
	if pos < 0 && step < 0 {
		pos = 0
	}
	return (pos + step + n) % n
}

type scanJob struct {
	gen int
	q   string
}

// textScan 把正文扫描留在一个 goroutine 里。提交只替换尚未开始的查询，不复制正文。
type textScan struct {
	messages []message
	current  atomic.Int64
	mu       sync.Mutex
	job      *scanJob
	wake     chan struct{}
}

func newTextScan(messages []message) *textScan {
	return &textScan{messages: messages, wake: make(chan struct{}, 1)}
}

func (s *textScan) setGen(gen int) {
	s.current.Store(int64(gen))
}

func (s *textScan) submit(gen int, q string) {
	s.mu.Lock()
	s.job = &scanJob{gen: gen, q: q}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *textScan) take() *scanJob {
	s.mu.Lock()
	job := s.job
	s.job = nil
	s.mu.Unlock()
	return job
}

func (s *textScan) loop(ctx context.Context, deliver func(gen int, hits []int)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
		for {
			if ctx.Err() != nil {
				return
			}
			job := s.take()
			if job == nil {
				break
			}
			hits, ok := searchText(ctx, s.messages, job.q, job.gen, &s.current)
			if !ok {
				continue
			}
			deliver(job.gen, hits)
		}
	}
}

package main

import (
	"context"
	"fmt"
	"io"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type liveState struct {
	Status        string
	Handle        string
	Epoch         int64
	Revision      int64
	Version       int
	Kind          string
	ID            string
	ChatID        string
	Total         int64
	Rows          []liveRow
	Active        bool
	Failed        bool
	HasGeneration bool
	Generation    int64
	Stopped       bool
	StopDisabled  bool
	DraftClear    *draftClear
}

type draftClear struct {
	Key      string
	Expected string
}

func livePage(in io.ReadCloser, out io.WriteCloser, errW io.Writer, versions ...int) {
	version := 1
	if len(versions) > 0 {
		version = versions[0]
	}
	if version == 2 {
		liveV2Page(in, out, errW)
		return
	}
	state := ui.NewSignal(&liveState{Status: "正在连接"})
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	box := newCancelBox()
	go func() {
		_ = serve(ctx, in, out, errW, func(next liveState) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.Post(func() {
				if ctx.Err() == nil {
					cp := next
					state.Set(&cp)
				}
			})
			return nil
		}, box)
		// 只在真实事件循环里退出。界面测试没有 App.Run。关窗已经取消上下文，再 Quit 会在关闭过程里重入。
		if ctx.Err() != nil || !mygo.App.IsReady() {
			return
		}
		mygo.App.Quit()
	}()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(state.Get, func(st *liveState) {
			renderLive(*st, func(handle string, epoch int64) {
				if handle == "" {
					return
				}
				box.push(handle, epoch)
			})
		})
	})
}

func renderLive(st liveState, cancel func(handle string, epoch int64)) {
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
			handle, epoch := st.Handle, st.Epoch
			ui.Button("取消").Disabled(func() bool { return !st.Active || handle == "" }).OnClick(func() {
				cancel(handle, epoch)
			})
		})
		ui.Box().Style(rule)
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

func kindLabel(kind string) string {
	if kind == "group" {
		return "群组"
	}
	return "角色"
}

func rowAuthor(m liveRow) string {
	if m.Author != "" {
		return m.Author
	}
	switch m.Role {
	case "user":
		return "我"
	case "assistant":
		return "角色"
	default:
		return "系统"
	}
}

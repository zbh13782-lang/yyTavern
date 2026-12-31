package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func findMessages(messages []message, q string) []int {
	if suffix, ok := strings.CutPrefix(q, "#"); ok {
		if n, err := strconv.Atoi(suffix); err == nil {
			if n >= 0 && n < len(messages) {
				return []int{n}
			}
			return []int{}
		}
	}
	indices := make([]int, 0)
	for i, m := range messages {
		if strings.Contains(m.Text, q) {
			indices = append(indices, i)
		}
	}
	return indices
}

func reader(messages []message, draft *ui.Signal[string]) {
	if len(messages) == 0 {
		notice("会话中还没有消息")
		return
	}
	query, status := ui.NewSignal(""), ui.NewSignal("")
	focus := ui.NewSignal(-1)
	var list *ui.ListElement[message, int]
	opts := markdown.Options{
		Theme:              &markdown.Theme{FontSize: 15, LineHeight: 1.55, BlockSpacing: 0.65},
		PreserveLineBreaks: true,
		Reveal:             &markdown.Reveal{Unit: markdown.AtOnce},
	}
	var matches []int
	pos := -1
	reset := func() {
		matches = nil
		pos = -1
		status.Set("")
		focus.Set(-1)
	}
	search := func(step int) {
		q := strings.TrimSpace(query.Peek())
		if q == "" {
			return
		}
		if matches == nil {
			matches = findMessages(messages, q)
		}
		if len(matches) == 0 {
			status.Set("无结果")
			return
		}
		if pos < 0 && step < 0 {
			pos = 0
		}
		pos = (pos + step + len(matches)) % len(matches)
		focus.Set(matches[pos])
		status.Set(fmt.Sprintf("%d / %d", pos+1, len(matches)))
		list.ScrollTo(matches[pos], s.Start)
	}
	// Effect 的跟踪阶段不能写 signal。Watch 只在 apply 里清状态。
	ui.Watch(query.Get, func(string, string) { reset() })
	ui.Row().Style(toolbar).Children(func() {
		ui.Text(fmt.Sprintf("%d 条消息", len(messages))).Style(title)
		field := ui.TextInput(query).Placeholder("搜索正文或输入 #楼层").OnSubmit(func() { search(1) })
		field.Label("搜索消息").Style(s.Grow(1))
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
		ui.Text(status).Style(muted)
		ui.Button("↑").Label("上一个").OnClick(func() { search(-1) })
		ui.Button("↓").Label("下一个").OnClick(func() { search(1) })
		ui.Button("最新").OnClick(func() { reset(); list.ScrollToEnd() })
	})
	ui.Box().Style(rule)
	list = ui.List(messages, func(m message) int { return m.Index }, func(m message, row ui.ListRow) {
		name := m.Name
		if name == "" {
			name = map[string]string{"assistant": "角色", "user": "我", "system": "系统", "tool": "工具"}[m.Role]
		}
		ui.Column().Style(s.Padding(14, 22), s.Gap(9), s.Dynamic(func() s.Attr {
			if focus.Get() == m.Index {
				return s.Background(tint)
			}
			return s.Of()
		})).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(name).Style(s.FontWeight(s.Bold), s.TextColor(accent), s.MaxLines(1))
				ui.Text(fmt.Sprintf("#%d", m.Index)).Style(muted)
				ui.Text(m.SendDate).Style(muted, s.MaxLines(1), s.Grow(1))
				ui.Button("复制").Label(fmt.Sprintf("复制第 %d 楼", m.Index)).Style(s.FontSize(12)).OnClick(func() { ui.Current().Clipboard().SetText(m.Text) })
			})
			if m.Role == "user" {
				ui.Text(m.Text).Selectable().Style(s.Background(rail), s.Radius(10), s.Padding(11, 14), s.FontSize(15), s.LineHeight(1.55))
				return
			}
			markdown.View(m.Text, &opts)
		})
	}).EstimatedRowHeight(280).Overscan(1).FollowEnd().Style(fill)
	ui.Box().Style(rule)
	composer(draft, &opts)
}

func composer(draft *ui.Signal[string], opts *markdown.Options) {
	preview := ui.NewSignal(false)
	ui.Column().Style(s.Padding(12, 20), s.Gap(10)).Children(func() {
		ui.Show(preview, func() {
			ui.Column().Style(s.MaxHeight(150), s.Overflow(s.Scroll)).Children(func() {
				markdown.Stream(draft, false, opts)
			})
		})
		ui.TextArea(draft).Lines(2, 6).Placeholder("写下草稿…").Label("草稿").Style(s.MinHeight(54), s.FontSize(15))
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text("草稿仅保留到关闭窗口").Style(muted, s.Grow(1))
			ui.Checkbox(preview, "预览")
			ui.Button("复制草稿").Disabled(func() bool { return draft.Get() == "" }).OnClick(func() { ui.Current().Clipboard().SetText(draft.Peek()) })
		})
	})
}

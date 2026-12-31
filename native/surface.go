package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 列表行挂载时会排版该行的全部文本。超长正文切成多行后，视口外的片段不参与排版。
// 上限按字节计。一个码位至少占一个字节，片内码位数不会超过字节数。
const surfacePartBytes = 8000

type surfacePart struct {
	key     int
	part, n int
	text    string
	message message
}

type messageSurface struct {
	plain *ui.Signal[bool]
	opts  markdown.Options
	list  *ui.ListElement[surfacePart, int]
	first map[int]int
}

func newMessageSurface() *messageSurface {
	return &messageSurface{
		plain: ui.NewSignal(false),
		opts: markdown.Options{
			Theme:              &markdown.Theme{FontSize: 15, LineHeight: 1.55, BlockSpacing: 0.65},
			PreserveLineBreaks: true,
			Reveal:             &markdown.Reveal{Unit: markdown.AtOnce},
			// 返回 true 后 follow 不再 OpenURL，也不滚动到 #锚点。
			OnLink: func(string) bool { return true },
		},
	}
}

func (v *messageSurface) PlainToggle() {
	ui.Checkbox(v.plain, "纯文本")
}

func (v *messageSurface) Show(messages []message, focus *ui.Signal[int]) {
	parts := v.parts(messages)
	v.list = ui.List(parts, func(p surfacePart) int { return p.key }, func(p surfacePart, _ ui.ListRow) {
		v.row(p, focus)
	}).EstimatedRowHeight(280).Overscan(1).FollowEnd().Style(fill)
}

func (v *messageSurface) ScrollTo(index int) {
	if v.list == nil {
		return
	}
	row, ok := v.first[index]
	if !ok {
		return
	}
	v.list.ScrollTo(row, s.Start)
}

func (v *messageSurface) ScrollToEnd() {
	if v.list == nil {
		return
	}
	v.list.ScrollToEnd()
}

func (v *messageSurface) parts(messages []message) []surfacePart {
	first := make(map[int]int, len(messages))
	parts := make([]surfacePart, 0, len(messages))
	for i, m := range messages {
		chunks := splitSurfaceText(m.Text)
		first[i] = len(parts)
		for j, chunk := range chunks {
			parts = append(parts, surfacePart{
				key:     len(parts),
				part:    j,
				n:       len(chunks),
				text:    chunk,
				message: m,
			})
		}
	}
	v.first = first
	return parts
}

func (v *messageSurface) row(p surfacePart, focus *ui.Signal[int]) {
	m := p.message
	ui.Column().Style(s.Padding(14, 22), s.Gap(9), s.Dynamic(func() s.Attr {
		if focus != nil && focus.Get() == m.Index {
			return s.Background(tint)
		}
		return s.Of()
	})).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(surfaceAuthor(m)).Style(s.FontWeight(s.Bold), s.TextColor(accent), s.MaxLines(1))
			ui.Text(surfaceBadge(m.Role)).Style(muted)
			ui.Text(fmt.Sprintf("#%d", m.Index)).Style(muted)
			if p.n > 1 {
				ui.Text(fmt.Sprintf("%d/%d", p.part+1, p.n)).Style(muted)
			}
			ui.Text(m.SendDate).Style(muted, s.MaxLines(1), s.Grow(1))
			ui.Button("复制").Label(fmt.Sprintf("复制第 %d 楼", m.Index)).Style(s.FontSize(12)).OnClick(func() {
				ui.Current().Clipboard().SetText(m.Text)
			})
		})
		v.body(p.text, m.Role)
	})
}

func (v *messageSurface) body(text, role string) {
	chrome := s.Of()
	switch role {
	case "user":
		chrome = s.Of(s.Background(rail), s.Radius(10), s.Padding(11, 14))
	case "system":
		chrome = s.Of(s.Background(tint), s.Radius(10), s.Padding(11, 14))
	}
	ui.Column().Style(chrome).Children(func() {
		// 列表行只构建一次，plain 变化时 Show 更换分支。
		ui.Show(v.plain, func() {
			ui.Text(text).Selectable().Style(s.FontSize(15), s.LineHeight(1.55))
		}, func() {
			markdown.View(text, &v.opts)
		})
	})
}

func surfaceAuthor(m message) string {
	if m.Name != "" {
		return m.Name
	}
	switch m.Role {
	case "user":
		return "我"
	case "system":
		return "系统"
	case "tool":
		return "工具"
	default:
		return "角色"
	}
}

func surfaceBadge(role string) string {
	switch role {
	case "user":
		return "用户"
	case "system":
		return "系统"
	case "tool":
		return "工具"
	default:
		return "角色"
	}
}

func splitSurfaceText(text string) []string {
	if len(text) <= surfacePartBytes {
		return []string{text}
	}
	// 围栏标记含 ` 或 ~。没有这两个字节时，切点只取决于换行和字节数。
	if strings.IndexByte(text, '`') < 0 && strings.IndexByte(text, '~') < 0 {
		return splitSurfacePlain(text)
	}
	return splitSurfaceMarked(text)
}

func splitSurfacePlain(text string) []string {
	n := len(text)
	parts := make([]string, 0, n/surfacePartBytes+1)
	start := 0
	for start < n {
		remain := n - start
		if remain <= surfacePartBytes {
			parts = append(parts, text[start:])
			break
		}
		hard := surfacePartBytes * 2
		limit := hard
		if remain < limit {
			limit = remain
		}
		window := text[start+surfacePartBytes : start+limit]
		if rel := strings.IndexByte(window, '\n'); rel >= 0 {
			end := start + surfacePartBytes + rel + 1
			parts = append(parts, text[start:end])
			start = end
			continue
		}
		if limit < hard {
			parts = append(parts, text[start:])
			break
		}
		end := surfaceCut(text, start, hard)
		if end <= start {
			end = start + 1
		}
		parts = append(parts, text[start:end])
		start = end
	}
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}

func splitSurfaceMarked(text string) []string {
	n := len(text)
	parts := make([]string, 0, n/surfacePartBytes+1)
	start := 0
	fence := false
	atLine := true
	for i := 0; i < n; {
		rel := strings.IndexByte(text[i:], '\n')
		lineEnd, next := n, n
		if rel >= 0 {
			lineEnd = i + rel
			next = lineEnd + 1
		}
		if cut, ok := surfaceHard(text, start, i, lineEnd, fence); ok {
			parts = append(parts, text[start:cut])
			start = cut
			if cut == i {
				continue
			}
			i, atLine = cut, false
			continue
		}
		if atLine && surfaceFenceLine(text[i:lineEnd]) {
			fence = !fence
		}
		if rel < 0 {
			break
		}
		if !fence && next-start >= surfacePartBytes {
			parts = append(parts, text[start:next])
			start = next
		}
		i = next
		atLine = true
	}
	if start < n {
		parts = append(parts, text[start:])
	}
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}

func surfaceHard(text string, start, i, lineEnd int, fence bool) (int, bool) {
	limit := surfacePartBytes * 2
	if fence {
		limit = surfacePartBytes * 4
	}
	if i > start && start+limit <= i {
		return i, true
	}
	if start+limit >= lineEnd {
		return 0, false
	}
	end := surfaceCut(text, start, limit)
	if end < i {
		end = runeEnd(text, end)
	}
	if end <= start || end >= lineEnd {
		return 0, false
	}
	return end, true
}

func surfaceCut(text string, start, budget int) int {
	end := start + budget
	if end >= len(text) {
		return len(text)
	}
	for end > start && text[end]&0xC0 == 0x80 {
		end--
	}
	if end == start {
		return runeEnd(text, start)
	}
	return end
}

func runeEnd(text string, i int) int {
	if i >= len(text) {
		return len(text)
	}
	b := text[i]
	size := 1
	switch {
	case b >= 0xF0 && b < 0xF8:
		size = 4
	case b >= 0xE0:
		size = 3
	case b >= 0xC0:
		size = 2
	}
	if i+size > len(text) {
		return i + 1
	}
	return i + size
}

func surfaceFenceLine(line string) bool {
	line = strings.TrimSuffix(line, "\r")
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	line = line[i:]
	return strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")
}

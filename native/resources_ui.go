package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type resourceBrowserState struct {
	root     string
	kind     *ui.Signal[int]
	refresh  *ui.Signal[int]
	previous map[resourceKind]string
}

type resourceViewKey struct {
	kind resourceKind
	rev  int
}

func resourcesPage(root string) {
	state := &resourceBrowserState{
		root:     root,
		kind:     ui.NewSignal(int(kindWorldInfo)),
		refresh:  ui.NewSignal(0),
		previous: make(map[resourceKind]string),
	}
	viewKey := ui.NewMemoFunc(func() resourceViewKey {
		return resourceViewKey{
			kind: resourceKind(state.kind.Get()),
			rev:  state.refresh.Get(),
		}
	}, nil)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(toolbar, s.Background(rail)).Children(func() {
			ui.Text("资源库").Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text("只读").Style(s.Background(tint), s.TextColor(accent), s.Radius(6), s.Padding(3, 8), s.FontSize(12))
			ui.Box().Style(s.Grow(1))
			ui.Segmented(state.kind, "世界书", "OpenAI 预设", "角色卡").Label("资源分类")
			ui.Button("刷新").Label("刷新资源").OnClick(func() {
				state.refresh.Set(state.refresh.Peek() + 1)
			})
		})
		ui.Box().Style(rule)
		ui.Column().Style(fill).Children(func() {
			ui.DynamicOn(viewKey.Get, func(key resourceViewKey) {
				load(func(context.Context) ([]resourceEntry, error) {
					return listResources(state.root, key.kind)
				}, func(items []resourceEntry) {
					state.showCategory(key.kind, items)
				})
			})
		})
	})
}

func (st *resourceBrowserState) showCategory(kind resourceKind, items []resourceEntry) {
	initial := ""
	if len(items) > 0 {
		initial = items[0].Path
	}
	if prev := st.previous[kind]; prev != "" {
		for _, item := range items {
			if item.Path == prev {
				initial = prev
				break
			}
		}
	}
	selected := ui.NewSignal(initial)
	query := ui.NewSignal("")
	filtered := ui.NewMemoFunc(func() []resourceEntry {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return items
		}
		var result []resourceEntry
		for _, item := range items {
			if strings.Contains(strings.ToLower(item.Name), q) {
				result = append(result, item)
			}
		}
		return result
	}, nil)

	ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(264), s.Background(rail), s.Padding(14, 12), s.Gap(10)).Children(func() {
			ui.TextInput(query).Placeholder("搜索" + kind.label()).Label("搜索资源")
			ui.Text(func() string {
				return fmt.Sprintf("%s    %d / %d", kind.label(), len(filtered.Get()), len(items))
			}).Style(muted, s.Padding(0, 6))
			if len(items) == 0 {
				notice("当前目录没有" + kind.label())
				return
			}
			ui.List(filtered, func(e resourceEntry) string { return e.Path }, func(e resourceEntry, row ui.ListRow) {
				ui.Column().Style(s.Padding(10, 10), s.Radius(7), s.Gap(4), s.Dynamic(func() s.Attr {
					if row.Selected() {
						return s.Background(tint)
					}
					return s.Of()
				})).Children(func() {
					ui.Text(e.Name).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.FontSize(14))
					ui.Text(e.Modified.Format("01/02 15:04") + "   ·   " + sizeLabel(e.Bytes)).Style(muted)
				})
			}).Select(selected).RowLabel(func(e resourceEntry) string { return e.Name }).EstimatedRowHeight(58).Style(fill)
		})
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		ui.Column().Style(fill).Children(func() {
			ui.DynamicOn(selected.Get, func(path string) {
				st.openResource(kind, path)
			})
		})
	})
}

func (st *resourceBrowserState) openResource(kind resourceKind, path string) {
	if path == "" {
		notice("请选择左侧" + kind.label() + "查看详情")
		return
	}
	st.previous[kind] = path
	switch kind {
	case kindWorldInfo:
		load(func(context.Context) (*worldBook, error) {
			return readWorldBook(path)
		}, renderWorldBook)
	case kindOpenAIPreset:
		load(func(context.Context) (*presetDetail, error) {
			return readOpenAIPreset(path)
		}, renderOpenAIPreset)
	case kindCharacter:
		load(func(ctx context.Context) (*characterDetail, error) {
			return readCharacterCard(ctx, path)
		}, renderCharacterCard)
	}
}

func renderWorldBook(book *worldBook) {
	query := ui.NewSignal("")
	filtered := ui.NewMemoFunc(func() []worldEntry {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return book.Entries
		}
		var result []worldEntry
		for _, e := range book.Entries {
			if matchWorldEntry(e, q) {
				result = append(result, e)
			}
		}
		return result
	}, nil)

	ui.Row().Style(toolbar).Children(func() {
		ui.Text(book.Name).Style(title)
		ui.Text(func() string {
			return fmt.Sprintf("%d / %d 条目", len(filtered.Get()), len(book.Entries))
		}).Style(muted)
		ui.TextInput(query).Placeholder("搜索条目备注、关键词或正文").Label("搜索世界书条目").Style(s.Grow(1))
	})
	ui.Box().Style(rule)

	if len(book.Entries) == 0 {
		notice("该世界书暂无条目")
		return
	}
	ui.List(filtered, func(e worldEntry) string { return e.RowKey }, func(e worldEntry, _ ui.ListRow) {
		heading := strings.TrimSpace(e.Comment)
		if heading == "" {
			heading = fmt.Sprintf("条目 #%d", e.UID)
		}
		status := "启用"
		if e.Disabled {
			status = "已禁用"
		} else if e.Constant {
			status = "常驻"
		}
		meta := fmt.Sprintf("UID %d · %s · 顺序 %d · %s",
			e.UID, status, e.Order, worldPositionLabel(e.Position, e.Depth, e.OutletName))
		if e.HasProb && e.Probability != 100 {
			meta += fmt.Sprintf(" · 概率 %d%%", e.Probability)
		}
		ui.Column().Style(s.Padding(12, 20), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(heading).Style(s.FontWeight(s.Semibold), s.TextColor(accent), s.MaxLines(1), s.Grow(1))
				ui.Text(meta).Style(muted, s.MaxLines(1))
				ui.Button("复制").Label(fmt.Sprintf("复制条目 %d", e.UID)).Style(s.FontSize(12)).OnClick(func() {
					ui.Current().Clipboard().SetText(e.Content)
				})
			})
			if len(e.Keys) > 0 {
				ui.Text("关键词：" + strings.Join(e.Keys, "、")).Selectable().Style(muted)
			}
			if len(e.Secondary) > 0 {
				ui.Text("次关键词：" + strings.Join(e.Secondary, "、")).Selectable().Style(muted)
			}
			if strings.TrimSpace(e.Content) != "" {
				ui.Text(e.Content).Selectable().Style(s.Background(rail), s.Radius(8), s.Padding(10, 12), s.FontSize(14), s.LineHeight(1.5))
			}
		})
	}).EstimatedRowHeight(140).Overscan(2).Style(fill)
}

func matchWorldEntry(e worldEntry, q string) bool {
	if strings.Contains(strings.ToLower(e.Comment), q) || strings.Contains(strings.ToLower(e.Content), q) {
		return true
	}
	for _, k := range e.Keys {
		if strings.Contains(strings.ToLower(k), q) {
			return true
		}
	}
	for _, k := range e.Secondary {
		if strings.Contains(strings.ToLower(k), q) {
			return true
		}
	}
	return false
}

type presetRow struct {
	Key    string
	Title  string
	Meta   string
	Body   string
	Marker bool
}

func renderOpenAIPreset(preset *presetDetail) {
	allRows := buildPresetRows(preset)
	query := ui.NewSignal("")
	filtered := ui.NewMemoFunc(func() []presetRow {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return allRows
		}
		var result []presetRow
		for _, r := range allRows {
			if strings.Contains(strings.ToLower(r.Title+" "+r.Meta+" "+r.Body), q) {
				result = append(result, r)
			}
		}
		return result
	}, nil)

	ui.Row().Style(toolbar).Children(func() {
		ui.Text(preset.Name).Style(title)
		ui.Text("仅展示白名单字段").Style(s.Background(tint), s.TextColor(accent), s.Radius(6), s.Padding(3, 8), s.FontSize(12))
		ui.TextInput(query).Placeholder("搜索提示词名称或内容").Label("搜索预设内容").Style(s.Grow(1))
	})
	ui.Box().Style(rule)

	if len(preset.Params) > 0 {
		var parts []string
		for _, kv := range preset.Params {
			parts = append(parts, kv.Key+"："+kv.Value)
		}
		ui.Column().Style(s.Padding(10, 20), s.Background(rail), s.Gap(4)).Children(func() {
			ui.Text("采样与模型参数（白名单）").Style(muted, s.FontWeight(s.Semibold))
			ui.Text(strings.Join(parts, "   ·   ")).Selectable().Style(s.FontSize(13), s.LineHeight(1.45))
		})
		ui.Box().Style(rule)
	}

	if len(allRows) == 0 {
		notice("该预设没有可展示的白名单提示词")
		return
	}
	ui.List(filtered, func(r presetRow) string { return r.Key }, func(r presetRow, _ ui.ListRow) {
		ui.Column().Style(s.Padding(12, 20), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(r.Title).Style(s.FontWeight(s.Semibold), s.TextColor(accent), s.MaxLines(1), s.Grow(1))
				ui.Text(r.Meta).Style(muted, s.MaxLines(1))
				if strings.TrimSpace(r.Body) != "" {
					ui.Button("复制").Label("复制 " + r.Title).Style(s.FontSize(12)).OnClick(func() {
						ui.Current().Clipboard().SetText(r.Body)
					})
				}
			})
			if strings.TrimSpace(r.Body) != "" {
				ui.Text(r.Body).Selectable().Style(s.Background(rail), s.Radius(8), s.Padding(10, 12), s.FontSize(14), s.LineHeight(1.5))
			} else if r.Marker {
				ui.Text("占位标记（无固定正文）").Style(muted)
			}
		})
	}).EstimatedRowHeight(110).Overscan(2).Style(fill)
}

func buildPresetRows(preset *presetDetail) []presetRow {
	rows := make([]presetRow, 0, len(preset.Prompts)+len(preset.AuxTexts))
	for _, p := range preset.Prompts {
		state := "启用"
		if !p.Enabled {
			state = "停用"
		}
		meta := fmt.Sprintf("%s · 角色 %s", state, p.Role)
		if p.ID != "" {
			meta += " · " + p.ID
		}
		if p.Position == 1 {
			meta += fmt.Sprintf(" · 深度 %d", p.Depth)
		}
		rows = append(rows, presetRow{
			Key:    "p:" + p.Key,
			Title:  p.Name,
			Meta:   meta,
			Body:   p.Content,
			Marker: p.Marker,
		})
	}
	for i, aux := range preset.AuxTexts {
		rows = append(rows, presetRow{
			Key:   fmt.Sprintf("a:%d:%s", i, aux.Key),
			Title: aux.Key,
			Meta:  "辅助模板",
			Body:  aux.Value,
		})
	}
	return rows
}

func renderCharacterCard(card *characterDetail) {
	query := ui.NewSignal("")
	filtered := ui.NewMemoFunc(func() []characterSection {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return card.Sections
		}
		var result []characterSection
		for _, sec := range card.Sections {
			if strings.Contains(strings.ToLower(sec.Title+" "+sec.Body), q) {
				result = append(result, sec)
			}
		}
		return result
	}, nil)

	ui.Row().Style(toolbar).Children(func() {
		ui.Text(card.Name).Style(title)
		if card.Spec != "" {
			specLabel := card.Spec
			if card.SpecVersion != "" {
				specLabel += " " + card.SpecVersion
			}
			ui.Text(specLabel).Style(s.Background(tint), s.TextColor(accent), s.Radius(6), s.Padding(3, 8), s.FontSize(12))
		}
		ui.TextInput(query).Placeholder("搜索角色设定或开场白").Label("搜索角色内容").Style(s.Grow(1))
	})
	ui.Box().Style(rule)

	var metaParts []string
	if card.Creator != "" {
		metaParts = append(metaParts, "作者："+card.Creator)
	}
	if card.Version != "" {
		metaParts = append(metaParts, "版本："+card.Version)
	}
	if card.World != "" {
		metaParts = append(metaParts, "关联世界书："+card.World)
	}
	if card.BookEntries > 0 {
		metaParts = append(metaParts, fmt.Sprintf("内嵌世界书：%d 条", card.BookEntries))
	}

	ui.Row().Style(s.Padding(12, 20), s.Background(rail), s.Gap(14), s.Align(s.Center)).Children(func() {
		if card.Avatar != nil {
			ui.Image(card.Avatar).Style(s.Width(64), s.Height(64), s.Radius(8))
		}
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			if len(metaParts) > 0 {
				ui.Text(strings.Join(metaParts, "   ·   ")).Selectable().Style(s.FontSize(13))
			} else {
				ui.Text("无附加作者与世界书元信息").Style(muted)
			}
			if card.AvatarNote != "" {
				ui.Text(card.AvatarNote).Style(muted)
			}
			if len(card.Tags) > 0 {
				ui.Text("标签：" + strings.Join(card.Tags, "、")).Selectable().Style(muted)
			}
		})
	})
	ui.Box().Style(rule)

	if len(card.Sections) == 0 {
		notice("该角色卡未包含可展示的正文设定")
		return
	}
	ui.List(filtered, func(sec characterSection) string { return sec.Key }, func(sec characterSection, _ ui.ListRow) {
		ui.Column().Style(s.Padding(12, 20), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(sec.Title).Style(s.FontWeight(s.Semibold), s.TextColor(accent), s.Grow(1))
				ui.Button("复制").Label("复制" + sec.Title).Style(s.FontSize(12)).OnClick(func() {
					ui.Current().Clipboard().SetText(sec.Body)
				})
			})
			ui.Text(sec.Body).Selectable().Style(s.Background(rail), s.Radius(8), s.Padding(10, 12), s.FontSize(14), s.LineHeight(1.5))
		})
	}).EstimatedRowHeight(150).Overscan(2).Style(fill)
}

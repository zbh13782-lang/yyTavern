package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	rail    = s.LightDark(s.Hex("#f0f2f5"), s.Hex("#1c1e24"))
	accent  = s.LightDark(s.Hex("#32665e"), s.Hex("#8cc9b9"))
	tint    = s.LightDark(s.Hex("#e3f0eb"), s.Hex("#233831"))
	muted   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	title   = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.MaxLines(1))
	fill    = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))
	toolbar = s.Of(s.Align(s.Center), s.Gap(8), s.Padding(12, 20))
	rule    = s.Of(s.Height(1), s.Background(s.Palette.Border))
)

func notice(text string) {
	ui.Column().Style(fill, s.Align(s.Center), s.Justify(s.Center), s.Padding(28)).Children(func() {
		ui.Text(text).Selectable().Style(s.TextColor(s.Palette.TextMuted))
	})
}

type workspace struct {
	root, helper, previous string
	drafts                 map[string]*ui.Signal[string]
	refresh                *ui.Signal[int]
}

type catalogView struct {
	items []conversation
	err   error
}

func library(root, helper string) {
	app := &workspace{root: root, helper: helper, drafts: make(map[string]*ui.Signal[string]), refresh: ui.NewSignal(0)}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(app.refresh.Get, func(int) {
			// load 在 error 上只显示文字。失败放进值里，才能在原 workspace 上画出重试。
			load(func(context.Context) (catalogView, error) {
				items, err := readSessionCatalog(app.root)
				return catalogView{items: items, err: err}, nil
			}, func(view catalogView) {
				if view.err != nil {
					app.showCatalogError(view.err)
					return
				}
				app.showLibrary(view.items)
			})
		})
	})
}

func readSessionCatalog(root string) ([]conversation, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("读取会话目录失败：%w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("读取会话目录失败：%s 不是目录", root)
	}
	items, err := catalog(root)
	if err != nil {
		return nil, fmt.Errorf("读取会话目录失败：%w", err)
	}
	return items, nil
}

func (app *workspace) showCatalogError(err error) {
	ui.Column().Style(fill, s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(28)).Children(func() {
		ui.Text(err.Error()).Selectable().Style(s.TextColor(s.Palette.TextMuted))
		ui.Button("重试").OnClick(func() { app.refresh.Set(app.refresh.Peek() + 1) })
	})
}

func (app *workspace) showLibrary(items []conversation) {
	initial := ""
	if len(items) > 0 {
		initial = items[0].Path
	}
	for _, item := range items {
		if item.Path == app.previous {
			initial = app.previous
			break
		}
	}
	selected := ui.NewSignal(initial)
	ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
		sidebar(items, selected, func() { app.refresh.Set(app.refresh.Peek() + 1) })
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		ui.Column().Style(fill).Children(func() {
			ui.DynamicOn(selected.Get, app.open)
		})
	})
}

func (app *workspace) open(path string) {
	if path == "" {
		notice("没有找到会话，请检查 TauriTavern 用户目录。")
		return
	}
	app.previous = path
	if app.drafts[path] == nil {
		app.drafts[path] = ui.NewSignal("")
	}
	load(func(ctx context.Context) (*transcript, error) {
		return readHistory(ctx, app.helper, path)
	}, func(data *transcript) {
		reader(data.Messages, app.drafts[path])
	})
}

func sidebar(items []conversation, selected *ui.Signal[string], refresh func()) {
	query := ui.NewSignal("")
	filtered := ui.NewMemoFunc(func() []conversation {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return items
		}
		var result []conversation
		for _, item := range items {
			if strings.Contains(strings.ToLower(item.Character+" "+item.Title), q) {
				result = append(result, item)
			}
		}
		return result
	}, nil)
	ui.Column().Style(s.Width(256), s.Background(rail), s.Padding(18, 12), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Padding(0, 6), s.Gap(8)).Children(func() {
			ui.Text("yyTavern").Style(s.FontSize(21), s.FontWeight(s.Bold), s.Grow(1))
			ui.Text("只读").Style(s.Background(tint), s.TextColor(accent), s.Radius(6), s.Padding(4, 8), s.FontSize(12))
		})
		ui.TextInput(query).Placeholder("筛选角色或会话").Label("筛选会话")
		ui.Text(func() string { return fmt.Sprintf("最近会话    %d", len(filtered.Get())) }).Style(muted, s.Padding(0, 6))
		ui.List(filtered, func(c conversation) string { return c.Path }, func(c conversation, row ui.ListRow) {
			ui.Column().Style(s.Padding(12, 10), s.Radius(7), s.Gap(5), s.Dynamic(func() s.Attr {
				if row.Selected() {
					return s.Background(tint)
				}
				return s.Of()
			})).Children(func() {
				ui.Text(c.Character).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.FontSize(14))
				ui.Text(c.Title).Style(s.MaxLines(1), s.FontSize(12))
				ui.Text(c.Modified.Format("01/02 15:04") + "   ·   " + sizeLabel(c.Bytes)).Style(muted)
			})
		}).Select(selected).RowLabel(func(c conversation) string { return c.Title }).Style(fill)
		ui.Button("刷新会话").OnClick(refresh)
	})
}

func sizeLabel(bytes int64) string {
	if bytes < 1000 {
		return fmt.Sprintf("%d B", bytes)
	}
	if bytes < 1000000 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1e3)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/1e6)
}

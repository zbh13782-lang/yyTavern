package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func navigate(root, helper string) {
	page := ui.NewSignal(0)
	resourcesReady := ui.NewSignal(false)
	pluginsReady := ui.NewSignal(false)
	ui.Watch(page.Get, func(current, _ int) {
		if current == 1 && !resourcesReady.Peek() {
			resourcesReady.Set(true)
		}
		if current == 2 && !pluginsReady.Peek() {
			pluginsReady.Set(true)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(toolbar, s.Justify(s.Center)).Children(func() {
			ui.Segmented(page, "会话", "资源", "插件").Label("主导航")
		})
		ui.Box().Style(rule)
		ui.Column().Style(fill).Hidden(func() bool { return page.Get() != 0 }).Children(func() {
			library(root, helper)
		})
		ui.Column().Style(fill).Hidden(func() bool { return page.Get() != 1 }).Children(func() {
			ui.DynamicOn(resourcesReady.Get, func(ready bool) {
				if ready {
					resourcesPage(root)
				}
			})
		})
		ui.Column().Style(fill).Hidden(func() bool { return page.Get() != 2 }).Children(func() {
			ui.DynamicOn(pluginsReady.Get, func(ready bool) {
				if ready {
					pluginsPage(root)
				}
			})
		})
	})
}

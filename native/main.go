package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	root := flag.String("data", filepath.Join(home, "Library", "Application Support", "com.tauritavern.client", "data", "default-user"), "TauriTavern 用户目录")
	flag.Parse()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	helper := filepath.Join(filepath.Dir(exe), "yy-history")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "yyTavern", Width: 1160, Height: 820, MinWidth: 860, MinHeight: 560,
			Content: ui.View(func() { navigate(*root, helper) }),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func load[T any](work func(context.Context) (T, error), render func(T)) {
	type result struct {
		value T
		err   error
	}
	status := ui.NewSignal[*result](nil)
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go func() {
		value, err := work(ctx)
		if ctx.Err() != nil {
			return
		}
		c.Post(func() {
			if ctx.Err() == nil {
				status.Set(&result{value, err})
			}
		})
	}()
	ui.DynamicOn(status.Get, func(r *result) {
		switch {
		case r == nil:
			notice("正在读取…")
		case r.err != nil:
			notice(r.err.Error())
		default:
			render(r.value)
		}
	})
}

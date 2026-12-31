package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type runMode int

const (
	modeLibrary runMode = iota
	modeStdio
)

func main() {
	if err := start(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		log.Fatal(err)
	}
}

func start(args []string, in io.ReadCloser, out io.WriteCloser, errW io.Writer) error {
	mode, root, err := parseArgs(args)
	if err != nil {
		return err
	}
	if mode == modeStdio {
		return runStdio(in, out, errW)
	}
	return runLibrary(root)
}

func parseArgs(args []string) (runMode, string, error) {
	fs := flag.NewFlagSet("yytavern", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	stdio := fs.Bool("tt-stdio", false, "只读管道订阅当前会话")
	data := fs.String("data", "", "TauriTavern 用户目录")
	if err := fs.Parse(args); err != nil {
		return 0, "", err
	}
	if fs.NArg() != 0 {
		return 0, "", fmt.Errorf("未知参数")
	}
	if *stdio {
		if *data != "" {
			return 0, "", fmt.Errorf("未知参数")
		}
		return modeStdio, "", nil
	}
	root, err := dataRoot(*data)
	if err != nil {
		return 0, "", err
	}
	return modeLibrary, root, nil
}

func dataRoot(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "com.tauritavern.client", "data", "default-user"), nil
}

// runStdio 在读取用户目录和启动 yy-history 之前返回。管道是唯一输入。
func runStdio(in io.ReadCloser, out io.WriteCloser, errW io.Writer) error {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "yyTavern", Width: 1160, Height: 820, MinWidth: 860, MinHeight: 560,
			Content: ui.View(func() { livePage(in, out, errW) }),
		})
	})
	return mygo.App.Run()
}

func runLibrary(root string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	helper := filepath.Join(filepath.Dir(exe), "yy-history")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "yyTavern", Width: 1160, Height: 820, MinWidth: 860, MinHeight: 560,
			Content: ui.View(func() { navigate(root, helper) }),
		})
	})
	return mygo.App.Run()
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

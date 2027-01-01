package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// -selftest starts the app and exits 0 once the first screen has drawn. A
	// build without the desktop tags shows a dialog instead and never gets
	// there, so the timeout below is what catches that.
	selftest := false
	for _, arg := range os.Args[1:] {
		if arg == "-selftest" || arg == "--selftest" {
			selftest = true
		}
	}
	times := newStartLog()
	app := NewApp()
	app.onShown = func(page PageTimes) {
		times.markAt("page asked for", page.Asked)
		times.markAt("page arrived", page.Answered)
		times.markAt("files arrived", page.Files)
		times.markAt("page runs", page.Runs)
		times.mark("screen drawn")
		times.write(filepath.Dir(app.cfgFile))
		if selftest {
			fmt.Println("selftest: the page loaded and the window is up")
			os.Exit(0)
		}
	}
	if selftest {
		go func() {
			time.Sleep(60 * time.Second)
			fmt.Fprintln(os.Stderr, "selftest: the window never reported a loaded page")
			os.Exit(2)
		}()
	}
	times.mark("settings read")
	err := wails.Run(&options.App{
		Title:            "MyToolKit",
		Width:            1360,
		Height:           860,
		MinWidth:         900,
		MinHeight:        560,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 238, G: 242, B: 244, A: 255},
		OnStartup: func(ctx context.Context) {
			times.mark("window made")
			app.startup(ctx)
		},
		OnDomReady: func(context.Context) {
			times.mark("page loaded")
		},
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind:          []any{app},
		Windows:       &windows.Options{Theme: windows.SystemDefault, WebviewUserDataPath: filepath.Join(filepath.Dir(app.cfgFile), "webview")},
	})
	if err != nil {
		log.Fatal(err)
	}
}

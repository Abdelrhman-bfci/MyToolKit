package main

import (
	"context"
	"embed"
	"log"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	times := newStartLog()
	app := NewApp()
	app.onShown = func(page PageTimes) {
		times.markAt("page asked for", page.Asked)
		times.markAt("page arrived", page.Answered)
		times.markAt("files arrived", page.Files)
		times.markAt("page runs", page.Runs)
		times.mark("screen drawn")
		times.write(filepath.Dir(app.cfgFile))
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

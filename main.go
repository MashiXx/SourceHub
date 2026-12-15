package main

import (
	"context"
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sourcehub/internal/app"
	"sourcehub/internal/settings"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	var wailsCtx context.Context
	a := app.NewApp(settings.DefaultPath(), func(name string, data any) {
		if wailsCtx != nil {
			runtime.EventsEmit(wailsCtx, name, data)
		}
	})

	err := wails.Run(&options.App{
		Title:            "SourceHub",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        600,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 0x1e, G: 0x1f, B: 0x22, A: 255},
		OnStartup: func(ctx context.Context) {
			wailsCtx = ctx
			a.Startup(ctx)
		},
		OnShutdown: a.Shutdown,
		Bind:       []interface{}{a},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}

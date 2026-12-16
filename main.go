package main

import (
	"context"
	"embed"
	"sync/atomic"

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
	// Written once in OnStartup, read by emit from op/watch goroutines.
	var wailsCtx atomic.Pointer[context.Context]
	a := app.NewApp(settings.DefaultPath(), func(name string, data any) {
		if ctx := wailsCtx.Load(); ctx != nil {
			runtime.EventsEmit(*ctx, name, data)
		}
	})
	startup, shutdown := app.Lifecycle(a)

	opts := &options.App{
		Title:     "SourceHub",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 600,
		// The app draws its own title bar with menus (frontend TitleBar.svelte).
		Frameless:        true,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 0x1e, G: 0x1f, B: 0x22, A: 255},
		OnStartup: func(ctx context.Context) {
			wailsCtx.Store(&ctx)
			startup(ctx)
		},
		OnShutdown: shutdown,
		Bind:       []interface{}{a},
	}
	platformOptions(opts)
	err := wails.Run(opts)
	if err != nil {
		println("Error:", err.Error())
	}
}

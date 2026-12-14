package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"secondbrain/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	application, err := app.NewApp()
	if err != nil {
		log.Fatalf("error inicializando app: %v", err)
	}

	err = wails.Run(&options.App{
		Title:            app.WindowTitle,
		Width:            920,
		Height:           600,
		MinWidth:         680,
		MinHeight:        440,
		Frameless:        true,
		AlwaysOnTop:      false,
		BackgroundColour: &options.RGBA{R: 192, G: 192, B: 192, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  application.Startup,
		OnShutdown: application.Shutdown,
		Bind: []any{
			application,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
	})
	if err != nil {
		log.Fatalf("error ejecutando Wails: %v", err)
	}
}

package main

import (
	"embed"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"secondbrain/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

func hasMinimizedFlag(args []string) bool {
	for _, a := range args[1:] {
		if strings.EqualFold(strings.TrimSpace(a), "--minimized") || strings.EqualFold(strings.TrimSpace(a), "--tray") {
			return true
		}
	}
	return false
}

func main() {
	startMinimized := hasMinimizedFlag(os.Args)
	application, err := app.NewApp()
	if err != nil {
		log.Fatalf("error inicializando app: %v", err)
	}
	application.SetStartMinimized(startMinimized)

	err = wails.Run(&options.App{
		Title:            app.WindowTitle,
		Width:            1040,
		Height:           660,
		MinWidth:         720,
		MinHeight:        480,
		Frameless:        true,
		AlwaysOnTop:      false,
		StartHidden:      startMinimized,
		BackgroundColour: &options.RGBA{R: 17, G: 18, B: 20, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "velt-thkiri-single-instance-v1",
			OnSecondInstanceLaunch: func(secondInstanceData options.SecondInstanceData) {
				application.ShowWindow()
			},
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

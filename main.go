package main

import (
	"context"
	"embed"
	"os/exec"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

var restart *exec.Cmd

func main() {
	if playerMode() {
		return
	}
	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:              "Mineute " + version,
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "9f43fa76-b7c1-4a40-b95d-2a747dca5d9d", OnSecondInstanceLaunch: func(options.SecondInstanceData) {}},
		Linux:              &linux.Options{Icon: appIcon, ProgramName: "Mineute", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		Width:              1220,
		Height:             800,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 32, G: 32, B: 32, A: 255},
		OnShutdown:       func(_ context.Context) { app.Stop() },
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if restart != nil {
		err = restart.Start()
	}
	if err != nil {
		println("Error:", err.Error())
	}
}

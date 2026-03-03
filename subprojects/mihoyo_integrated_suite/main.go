package main

import (
	"MiHoYoStarterGo/logic"
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	windowsopts "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	cfg, err := logic.LoadConfig()
	if err != nil {
		fmt.Println("load config failed, fallback to default window size:", err)
	}

	if cfg.WindowWidth <= 0 {
		cfg.WindowWidth = 1024
	}
	if cfg.WindowHeight <= 0 {
		cfg.WindowHeight = 768
	}

	app := NewApp()
	webviewDataPath := resolveWebViewUserDataPath()
	_ = os.MkdirAll(webviewDataPath, 0o755)

	err = wails.Run(&options.App{
		Title:  "米哈游启动器增强版",
		Width:  cfg.WindowWidth,
		Height: cfg.WindowHeight,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 43, G: 43, B: 43, A: 1},
		OnStartup:        app.startup,
		Windows: &windowsopts.Options{
			// Ensure the native title bar icon is enabled.
			DisableWindowIcon: false,
			// Keep user data path outside C drive when possible.
			WebviewUserDataPath: webviewDataPath,
			// Mitigate endpoint-security DLL injection crashes.
			WebviewDisableRendererCodeIntegrity: true,
		},
		OnBeforeClose: func(ctx context.Context) (prevent bool) {
			x, y := runtime.WindowGetPosition(ctx)
			w, h := runtime.WindowGetSize(ctx)

			currentCfg, err := logic.LoadConfig()
			if err == nil {
				currentCfg.WindowX = x
				currentCfg.WindowY = y
				currentCfg.WindowWidth = w
				currentCfg.WindowHeight = h
				_ = logic.SaveConfig(currentCfg)
				fmt.Printf(">> [system] window state saved: %dx%d pos(%d,%d)\n", w, h, x, y)
			}
			return false
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

func resolveWebViewUserDataPath() string {
	if p := strings.TrimSpace(os.Getenv("MHY_WEBVIEW2_USER_DATA")); p != "" {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}

	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "webview2_userdata")
		if !isCDrivePath(p) {
			return p
		}
	}

	cwd, _ := os.Getwd()
	return filepath.Join(cwd, "webview2_userdata")
}

func isCDrivePath(path string) bool {
	vol := strings.ToUpper(filepath.VolumeName(path))
	return strings.HasPrefix(vol, "C:")
}

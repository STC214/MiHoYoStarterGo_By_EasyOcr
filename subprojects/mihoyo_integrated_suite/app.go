package main

import (
	"MiHoYoStarterGo/app_logic"
	"MiHoYoStarterGo/logic"
	"context"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx                     context.Context
	IsPaused                atomic.Bool
	ShouldCancel            atomic.Bool
	easyOCRLoginActive      atomic.Bool
	easyOCRLoginStopRequest atomic.Bool
	trayOnce                sync.Once
	ocrBridge               *ocrBridge
}

func NewApp() *App {
	return &App{
		ocrBridge: newOCRBridge(300),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.ocrBridge.setContext(ctx)
	a.trayOnce.Do(func() {
		a.initSystemTray()
	})
	go a.ensureWindowTitleBarIcon()

	// Width policy:
	// - max width: 620
	// - min width: 2/3 of 620
	const maxWindowWidth = 620
	const minWindowWidth = (maxWindowWidth * 2) / 3
	const minWindowHeight = 620
	runtime.WindowSetMinSize(ctx, minWindowWidth, minWindowHeight)

	// Cap maximum size to configured max width and current primary screen size.
	if screens, err := runtime.ScreenGetAll(ctx); err == nil {
		for _, s := range screens {
			if s.IsPrimary {
				width := maxWindowWidth
				if s.Size.Width < width {
					width = s.Size.Width
				}
				runtime.WindowSetMaxSize(ctx, width, s.Size.Height)
				return
			}
		}
		if len(screens) > 0 {
			width := maxWindowWidth
			if screens[0].Size.Width < width {
				width = screens[0].Size.Width
			}
			runtime.WindowSetMaxSize(ctx, width, screens[0].Size.Height)
		}
	}
}

// Account operations

func (a *App) PrepareAccountEnvironment(acc logic.Account) string {
	return app_logic.HandleEnvPatch(acc)
}

func (a *App) AddAccount(alias, user, pwd, gameID string) string {
	return app_logic.AddAccount(alias, user, pwd, gameID)
}

func (a *App) DeleteAccount(id string) string {
	return app_logic.DeleteAccount(id)
}

func (a *App) UpdateAccount(id, alias, user, pwd string) string {
	return app_logic.UpdateAccount(id, alias, user, pwd)
}

func (a *App) GetPlaintext(enc string) string {
	return app_logic.GetPlaintext(enc)
}

func (a *App) SaveAccountsOrder(ids []string) string {
	return app_logic.SaveAccountsOrder(ids)
}

// Account operations

func (a *App) GetSettings() *logic.ConfigData {
	return app_logic.GetSettings()
}

func (a *App) SaveTheme(theme string) {
	app_logic.SaveTheme(theme)
}

func (a *App) SaveGamePaths(p map[string]string) {
	app_logic.SaveGamePaths(p)
}

func (a *App) SelectGameFile() string {
	return app_logic.SelectGameFile(a.ctx)
}

func (a *App) ExportBackup() string {
	return app_logic.ExportBackup()
}

func (a *App) CaptureDebugWindow(gameID string) string {
	return app_logic.CaptureDebugWindow(gameID)
}

// Account operations

func (a *App) IsGameRunning(gameID string) bool {
	return logic.IsGameRunning(gameID)
}

func (a *App) StartGame(gameID string) string {
	return app_logic.StartGame(gameID)
}

func (a *App) StartMonitor(acc logic.Account) {
	a.IsPaused.Store(false)
	a.ShouldCancel.Store(false)
	app_logic.RunMonitor(a.ctx, acc, &a.IsPaused, &a.ShouldCancel, false)
}

func (a *App) ExecuteLoginAction(acc logic.Account, action string) string {
	return app_logic.ExecuteLoginActionWithStarter(acc, action, &a.IsPaused, &a.ShouldCancel, func(acc logic.Account, directEnterFastPath bool) error {
		if shouldUseEasyOCRLogin(acc.GameID) {
			_ = directEnterFastPath
			return a.startEasyOCRMonitorFromAccount(acc)
		}
		app_logic.RunMonitor(a.ctx, acc, &a.IsPaused, &a.ShouldCancel, directEnterFastPath)
		return nil
	})
}

func (a *App) ConfirmLoginSuccess(acc logic.Account) string {
	res := app_logic.ConfirmLoginSuccess(acc)
	if res == "SUCCESS" {
		a.ShouldCancel.Store(true)
		runtime.EventsEmit(a.ctx, "monitor_finished", "SUCCESS")
	}
	return res
}

func (a *App) StopMonitor() {
	a.ShouldCancel.Store(true)
	if a.easyOCRLoginActive.Load() {
		a.easyOCRLoginStopRequest.Store(true)
		if a.ocrBridge != nil {
			_ = a.ocrBridge.Stop()
		}
	}
}

func (a *App) TogglePauseMonitor() {
	if a.easyOCRLoginActive.Load() {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "monitor_status", "EasyOCR流程不支持暂停，请使用“停止并退出”")
		}
		return
	}
	a.IsPaused.Store(!a.IsPaused.Load())
}

func (a *App) GetMonitorStatus() string {
	if a.easyOCRLoginActive.Load() {
		return "RUNNING"
	}
	if a.IsPaused.Load() {
		return "PAUSED"
	}
	return "RUNNING"
}

func (a *App) CalibrateZZZPoints() string {
	return app_logic.CalibrateZZZPoints(a.ctx)
}

func (a *App) StartGenshinOCRFlow(username, password, credentialFile string, intervalMS int, testMode bool) string {
	if a.ocrBridge == nil {
		return "START_FAILED: bridge not initialized"
	}
	err := a.ocrBridge.Start(OCRStartOptions{
		Username:       username,
		Password:       password,
		CredentialFile: credentialFile,
		IntervalMS:     intervalMS,
		TestMode:       testMode,
		GameID:         "GenshinCN",
	})
	if err != nil {
		return "START_FAILED: " + err.Error()
	}
	return "STARTED"
}

func (a *App) StopGenshinOCRFlow() string {
	if a.ocrBridge == nil {
		return "NOT_RUNNING"
	}
	err := a.ocrBridge.Stop()
	if err != nil {
		if err.Error() == "ocr flow not running" {
			return "NOT_RUNNING"
		}
		return "STOP_FAILED: " + err.Error()
	}
	return "STOPPED"
}

func (a *App) GetGenshinOCRFlowStatus() OCRFlowStatus {
	if a.ocrBridge == nil {
		return OCRFlowStatus{}
	}
	return a.ocrBridge.Status()
}

func (a *App) GetGenshinOCRFlowLogs(limit int) []string {
	if a.ocrBridge == nil {
		return []string{}
	}
	return a.ocrBridge.RecentLogs(limit)
}

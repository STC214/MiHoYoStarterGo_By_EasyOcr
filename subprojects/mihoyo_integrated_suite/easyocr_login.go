package main

import (
	"MiHoYoStarterGo/logic"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func shouldUseEasyOCRLogin(gameID string) bool {
	switch strings.TrimSpace(gameID) {
	case "GenshinCN", "GenshinOS", "StarRailCN", "StarRailOS":
		return true
	default:
		return false
	}
}

func (a *App) startEasyOCRMonitorFromAccount(acc logic.Account) error {
	if a.ocrBridge == nil {
		return errors.New("ocr bridge not initialized")
	}

	pwd, err := logic.DecryptString(acc.Password)
	if err != nil {
		return err
	}

	opts := OCRStartOptions{
		Username:       strings.TrimSpace(acc.Username),
		Password:       strings.TrimSpace(pwd),
		CredentialFile: filepath.Join("genshin_ocr", "credentials.json"),
		IntervalMS:     800,
		TestMode:       false,
		GameID:         strings.TrimSpace(acc.GameID),
	}

	if err := a.ocrBridge.Start(opts); err != nil {
		return err
	}

	a.easyOCRLoginStopRequest.Store(false)
	a.easyOCRLoginActive.Store(true)

	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "monitor_status", "EasyOCR流程已启动，正在持续识别登录界面...")
	}
	go a.watchEasyOCRLoginFlow()
	return nil
}

func (a *App) watchEasyOCRLoginFlow() {
	ticker := time.NewTicker(700 * time.Millisecond)
	defer ticker.Stop()

	lastMsg := ""
	for range ticker.C {
		if a.ocrBridge == nil {
			a.easyOCRLoginActive.Store(false)
			a.easyOCRLoginStopRequest.Store(false)
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "monitor_finished", "FAILED")
			}
			return
		}

		st := a.ocrBridge.Status()
		if !st.Running {
			a.easyOCRLoginActive.Store(false)
			stopReq := a.easyOCRLoginStopRequest.Load()
			a.easyOCRLoginStopRequest.Store(false)

			result := "SUCCESS"
			if stopReq {
				result = "CANCELLED"
			} else if strings.TrimSpace(st.LastError) != "" {
				result = "FAILED"
			}
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "monitor_finished", result)
			}
			return
		}

		parts := make([]string, 0, 3)
		parts = append(parts, "EasyOCR运行中")
		if strings.TrimSpace(st.LastInterface) != "" {
			parts = append(parts, "界面:"+strings.TrimSpace(st.LastInterface))
		}
		if strings.TrimSpace(st.LastAction) != "" {
			parts = append(parts, "动作:"+strings.TrimSpace(st.LastAction))
		}
		msg := strings.Join(parts, " | ")
		if msg != lastMsg && a.ctx != nil {
			lastMsg = msg
			runtime.EventsEmit(a.ctx, "monitor_status", msg)
		}
	}
}

package app_logic

import (
	"MiHoYoStarterGo/logic"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func CaptureDebugWindow(gameID string) string {
	hwnd := logic.GetWindowHandleByGameID(gameID)
	if hwnd == 0 {
		return "FAILED_CAPTURE"
	}

	img, err := logic.CaptureWindowByHandle(hwnd)
	if err != nil {
		return "FAILED_CAPTURE"
	}

	safeID := strings.ToLower(strings.ReplaceAll(gameID, " ", "_"))
	fileName := fmt.Sprintf("debug_capture_%s_%d.png", safeID, time.Now().Unix())
	debugDir, err := logic.RuntimeSubDir("debug")
	if err != nil {
		return "FAILED_WRITE"
	}
	filePath := filepath.Join(debugDir, fileName)
	if err := logic.EnsureNonCWritePath(filePath); err != nil {
		return "FAILED_WRITE"
	}
	f, err := os.Create(filePath)
	if err != nil {
		return "FAILED_WRITE"
	}
	defer f.Close()

	if err := png.Encode(f, img); err != nil {
		return "FAILED_WRITE"
	}
	return filePath
}

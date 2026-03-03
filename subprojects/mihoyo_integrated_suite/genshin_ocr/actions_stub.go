//go:build !windows

package main

import "genshin_ocr/internal/capture"

type autoRuntimeState struct{}

func handleAutoActions(cfg RunConfig, st *autoRuntimeState, winInfo capture.Window, items []OCRItem, decision ScreenDecision) (string, bool, error) {
	return "", false, nil
}

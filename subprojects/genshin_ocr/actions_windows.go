//go:build windows

package main

import (
	"fmt"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"genshin_ocr/internal/capture"

	"golang.org/x/sys/windows"
)

type autoRuntimeState struct {
	loginSubmitted bool
	consentClicked bool
	successHandled bool
}

type ocrCandidate struct {
	X          int
	Y          int
	Text       string
	IsAgree    bool
	IsDisagree bool
}

const (
	swRestore     = 9
	mouseLeftDown = 0x0002
	mouseLeftUp   = 0x0004
	keyEventKeyUp = 0x0002
	vkControl     = 0x11
	vkBack        = 0x08
	vkA           = 0x41
	vkV           = 0x56
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	user32Input             = windows.NewLazySystemDLL("user32.dll")
	kernel32Input           = windows.NewLazySystemDLL("kernel32.dll")
	procShowWindow          = user32Input.NewProc("ShowWindow")
	procSetForegroundWindow = user32Input.NewProc("SetForegroundWindow")
	procGetForegroundWindow = user32Input.NewProc("GetForegroundWindow")
	procSetCursorPos        = user32Input.NewProc("SetCursorPos")
	procMouseEvent          = user32Input.NewProc("mouse_event")
	procKeybdEvent          = user32Input.NewProc("keybd_event")
	procOpenClipboard       = user32Input.NewProc("OpenClipboard")
	procCloseClipboard      = user32Input.NewProc("CloseClipboard")
	procEmptyClipboard      = user32Input.NewProc("EmptyClipboard")
	procSetClipboardData    = user32Input.NewProc("SetClipboardData")
	procGlobalAlloc         = kernel32Input.NewProc("GlobalAlloc")
	procGlobalLock          = kernel32Input.NewProc("GlobalLock")
	procGlobalUnlock        = kernel32Input.NewProc("GlobalUnlock")
	procGlobalFree          = kernel32Input.NewProc("GlobalFree")
)

func handleAutoActions(cfg RunConfig, st *autoRuntimeState, winInfo capture.Window, items []OCRItem, decision ScreenDecision) (string, bool, error) {
	if !cfg.Auto || st == nil {
		return "", false, nil
	}

	switch decision.Interface {
	case "登录界面":
		if st.loginSubmitted {
			return "", false, nil
		}
		if strings.TrimSpace(cfg.Credentials.Username) == "" || strings.TrimSpace(cfg.Credentials.Password) == "" {
			return "login_detected_but_credentials_missing", false, nil
		}
		accountX, accountY, okAccount := findFirstKeywordCenter(items,
			[]string{"手机号", "手机", "账号", "邮箱", "输入手机号", "输入账号", "手机短信"},
			nil,
		)
		passwordX, passwordY, okPassword := findFirstKeywordCenter(items,
			[]string{"输入密码", "密码"},
			[]string{"忘记", "找回"},
		)
		enterX, enterY, okEnter := findFirstKeywordCenter(items,
			[]string{"进入游戏", "开始游戏"},
			nil,
		)
		if !okAccount || !okPassword || !okEnter {
			return fmt.Sprintf("login_action_skipped_missing_anchor(account=%t,password=%t,enter=%t)", okAccount, okPassword, okEnter), false, nil
		}

		if !activateWindow(winInfo) {
			return "login_action_skipped_foreground_failed", false, nil
		}
		clickAt(winInfo, accountX, accountY)
		time.Sleep(120 * time.Millisecond)
		if err := clearAndPasteText(cfg.Credentials.Username); err != nil {
			return "", false, fmt.Errorf("fill username failed: %w", err)
		}
		time.Sleep(180 * time.Millisecond)

		clickAt(winInfo, passwordX, passwordY)
		time.Sleep(120 * time.Millisecond)
		if err := clearAndPasteText(cfg.Credentials.Password); err != nil {
			return "", false, fmt.Errorf("fill password failed: %w", err)
		}
		time.Sleep(180 * time.Millisecond)

		clickAt(winInfo, enterX, enterY)
		st.loginSubmitted = true
		return fmt.Sprintf("login_action_executed(account=%d,%d,password=%d,%d,enter=%d,%d)", accountX, accountY, passwordX, passwordY, enterX, enterY), false, nil

	case "同意界面":
		if st.consentClicked {
			return "", false, nil
		}
		target, ok := findAgreeAfterDisagree(items)
		if !ok {
			return "agreement_action_skipped_target_not_found", false, nil
		}
		if !activateWindow(winInfo) {
			return "agreement_action_skipped_foreground_failed", false, nil
		}
		clickAt(winInfo, target.X, target.Y)
		st.consentClicked = true
		return fmt.Sprintf("agreement_clicked(x=%d,y=%d)", target.X, target.Y), false, nil

	case "登录成功界面":
		if st.successHandled {
			return "", cfg.StopOnSuccess, nil
		}
		st.successHandled = true
		if cfg.TestMode {
			return "success_detected_test_mode_skip_writeback", cfg.StopOnSuccess, nil
		}
		return "success_detected_writeback_disabled_in_test_project", cfg.StopOnSuccess, nil
	}
	return "", false, nil
}

func activateWindow(winInfo capture.Window) bool {
	if winInfo.Handle == 0 {
		return false
	}
	procShowWindow.Call(winInfo.Handle, swRestore)
	procSetForegroundWindow.Call(winInfo.Handle)
	deadline := time.Now().Add(700 * time.Millisecond)
	for time.Now().Before(deadline) {
		h, _, _ := procGetForegroundWindow.Call()
		if h == winInfo.Handle {
			return true
		}
		time.Sleep(30 * time.Millisecond)
		procSetForegroundWindow.Call(winInfo.Handle)
	}
	h, _, _ := procGetForegroundWindow.Call()
	return h == winInfo.Handle
}

func clickAt(winInfo capture.Window, x, y int) {
	absX := winInfo.Bounds.Min.X + x
	absY := winInfo.Bounds.Min.Y + y
	procSetCursorPos.Call(uintptr(absX), uintptr(absY))
	time.Sleep(20 * time.Millisecond)
	procMouseEvent.Call(mouseLeftDown, 0, 0, 0, 0)
	time.Sleep(14 * time.Millisecond)
	procMouseEvent.Call(mouseLeftUp, 0, 0, 0, 0)
}

func clearAndPasteText(text string) error {
	if err := setClipboardText(text); err != nil {
		return err
	}

	tapCtrlCombo(vkA)
	time.Sleep(50 * time.Millisecond)
	tapKey(vkBack)
	time.Sleep(50 * time.Millisecond)
	tapCtrlCombo(vkV)
	return nil
}

func tapCtrlCombo(vk uintptr) {
	procKeybdEvent.Call(vkControl, 0, 0, 0)
	time.Sleep(10 * time.Millisecond)
	procKeybdEvent.Call(vk, 0, 0, 0)
	time.Sleep(10 * time.Millisecond)
	procKeybdEvent.Call(vk, 0, keyEventKeyUp, 0)
	time.Sleep(10 * time.Millisecond)
	procKeybdEvent.Call(vkControl, 0, keyEventKeyUp, 0)
}

func tapKey(vk uintptr) {
	procKeybdEvent.Call(vk, 0, 0, 0)
	time.Sleep(10 * time.Millisecond)
	procKeybdEvent.Call(vk, 0, keyEventKeyUp, 0)
}

func setClipboardText(text string) error {
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}

	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return fmt.Errorf("open clipboard failed")
	}
	defer procCloseClipboard.Call()

	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("empty clipboard failed")
	}

	size := uintptr(len(utf16) * 2)
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if hMem == 0 {
		return fmt.Errorf("global alloc failed")
	}

	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("global lock failed")
	}
	buf := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(utf16))
	copy(buf, utf16)
	procGlobalUnlock.Call(hMem)

	ret, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if ret == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("set clipboard data failed")
	}
	return nil
}

func findFirstKeywordCenter(items []OCRItem, includes []string, excludes []string) (int, int, bool) {
	for _, item := range items {
		if !textMatchesAny(item.Text, includes) {
			continue
		}
		if len(excludes) > 0 && textMatchesAny(item.Text, excludes) {
			continue
		}
		x, y, ok := centerOfItem(item)
		if ok {
			return x, y, true
		}
	}
	return 0, 0, false
}

func findAgreeAfterDisagree(items []OCRItem) (ocrCandidate, bool) {
	cands := make([]ocrCandidate, 0, len(items))
	for _, item := range items {
		x, y, ok := centerOfItem(item)
		if !ok {
			continue
		}
		isAgree := textMatchesAny(item.Text, []string{"同意"})
		isDisagree := textMatchesAny(item.Text, []string{"不同意"})
		if !isAgree && !isDisagree {
			continue
		}
		cands = append(cands, ocrCandidate{
			X:          x,
			Y:          y,
			Text:       item.Text,
			IsAgree:    isAgree,
			IsDisagree: isDisagree,
		})
	}
	if len(cands) == 0 {
		return ocrCandidate{}, false
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].Y == cands[j].Y {
			return cands[i].X < cands[j].X
		}
		return cands[i].Y < cands[j].Y
	})

	notAgree := make([]ocrCandidate, 0, 2)
	pureAgree := make([]ocrCandidate, 0, 4)
	for _, c := range cands {
		if c.IsDisagree {
			notAgree = append(notAgree, c)
		}
		if c.IsAgree && !c.IsDisagree {
			pureAgree = append(pureAgree, c)
		}
	}
	if len(pureAgree) == 0 {
		return ocrCandidate{}, false
	}

	bestFound := false
	var best ocrCandidate
	bestDx := int(^uint(0) >> 1)
	for _, n := range notAgree {
		for _, a := range pureAgree {
			dy := absIntAuto(a.Y - n.Y)
			dx := a.X - n.X
			if dy > 40 || dx <= 0 {
				continue
			}
			if dx < bestDx {
				bestDx = dx
				best = a
				bestFound = true
			}
		}
	}
	if bestFound {
		return best, true
	}

	return pureAgree[len(pureAgree)-1], true
}

func centerOfItem(item OCRItem) (int, int, bool) {
	if len(item.BBox) == 0 {
		return 0, 0, false
	}
	sumX := 0
	sumY := 0
	for _, p := range item.BBox {
		sumX += p[0]
		sumY += p[1]
	}
	return sumX / len(item.BBox), sumY / len(item.BBox), true
}

func textMatchesAny(text string, keywords []string) bool {
	nText := normalizeText(text)
	for _, kw := range keywords {
		nKw := normalizeText(kw)
		if keywordMatched(nText, nKw) {
			return true
		}
	}
	return false
}

func absIntAuto(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

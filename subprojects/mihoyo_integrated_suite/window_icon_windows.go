//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/lxn/win"
)

const (
	iconSmall = 0
	iconBig   = 1
)

func (a *App) ensureWindowTitleBarIcon() {
	hwnd := waitMainWindowHandle()
	if hwnd == 0 {
		return
	}

	small, big := loadWindowIcons()
	if small != 0 {
		win.SendMessage(hwnd, win.WM_SETICON, uintptr(iconSmall), uintptr(small))
	}
	if big != 0 {
		win.SendMessage(hwnd, win.WM_SETICON, uintptr(iconBig), uintptr(big))
	}
}

func waitMainWindowHandle() win.HWND {
	classNames := []string{
		"wailsWindow",
		"MiHoYoStarterGoWindow",
	}
	windowTitles := []string{
		"米哈游启动器增强版",
		"MiHoYoStarterGo",
	}

	for i := 0; i < 100; i++ {
		for _, cls := range classNames {
			if cls == "" {
				continue
			}
			c, err := syscall.UTF16PtrFromString(cls)
			if err != nil {
				continue
			}
			hwnd := win.FindWindow(c, nil)
			if hwnd != 0 {
				return hwnd
			}
		}
		for _, title := range windowTitles {
			if title == "" {
				continue
			}
			t, err := syscall.UTF16PtrFromString(title)
			if err != nil {
				continue
			}
			hwnd := win.FindWindow(nil, t)
			if hwnd != 0 {
				return hwnd
			}
		}
		time.Sleep(120 * time.Millisecond)
	}
	return 0
}

func loadWindowIcons() (small win.HICON, big win.HICON) {
	hinst := win.GetModuleHandle(nil)

	// Wails uses AppIconID=3 internally; keep 1 as fallback for custom syso/icon tools.
	for _, id := range []uint16{3, 1} {
		if small == 0 {
			if h := win.LoadImage(hinst, win.MAKEINTRESOURCE(uintptr(id)), win.IMAGE_ICON, 16, 16, 0); h != 0 {
				small = win.HICON(h)
			}
		}
		if big == 0 {
			if h := win.LoadImage(hinst, win.MAKEINTRESOURCE(uintptr(id)), win.IMAGE_ICON, 32, 32, 0); h != 0 {
				big = win.HICON(h)
			}
		}
		if small != 0 && big != 0 {
			return small, big
		}
	}

	for _, p := range candidateIconFiles() {
		ptr, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			continue
		}
		if small == 0 {
			if h := win.LoadImage(0, ptr, win.IMAGE_ICON, 16, 16, win.LR_LOADFROMFILE); h != 0 {
				small = win.HICON(h)
			}
		}
		if big == 0 {
			if h := win.LoadImage(0, ptr, win.IMAGE_ICON, 32, 32, win.LR_LOADFROMFILE); h != 0 {
				big = win.HICON(h)
			}
		}
		if small != 0 && big != 0 {
			return small, big
		}
	}

	return small, big
}

func candidateIconFiles() []string {
	out := make([]string, 0, 4)
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		out = append(out,
			filepath.Join(exeDir, "icon.ico"),
			filepath.Join(exeDir, "windows", "icon.ico"),
			filepath.Join(exeDir, "..", "windows", "icon.ico"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		out = append(out, filepath.Join(cwd, "build", "windows", "icon.ico"))
	}
	return out
}

//go:build windows

package capture

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"strings"
	"syscall"
	"unsafe"

	"github.com/kbinani/screenshot"
	"golang.org/x/sys/windows"
)

type Window struct {
	Handle      uintptr
	PID         uint32
	ProcessName string
	Title       string
	Bounds      image.Rectangle
}

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func FindWindowByProcessNames(processNames []string) (Window, error) {
	wanted := normalizeProcessNames(processNames)
	if len(wanted) == 0 {
		return Window{}, errors.New("empty process name list")
	}

	pidToName, err := findProcessIDs(wanted)
	if err != nil {
		return Window{}, err
	}
	if len(pidToName) == 0 {
		return Window{}, fmt.Errorf("target process not found: %v", processNames)
	}

	var found Window
	err = enumWindows(func(hwnd uintptr) bool {
		if !isWindowVisible(hwnd) {
			return true
		}

		pid := getWindowPID(hwnd)
		processName, ok := pidToName[pid]
		if !ok {
			return true
		}

		bounds, ok := getWindowBounds(hwnd)
		if !ok || bounds.Empty() {
			return true
		}

		found = Window{
			Handle:      hwnd,
			PID:         pid,
			ProcessName: processName,
			Title:       getWindowTitle(hwnd),
			Bounds:      bounds,
		}
		return false
	})
	if err != nil {
		return Window{}, fmt.Errorf("enum windows failed: %w", err)
	}
	if found.Handle == 0 {
		return Window{}, fmt.Errorf("process found but visible top-level window not found: %v", processNames)
	}
	return found, nil
}

func CaptureWindow(win Window) (image.Image, error) {
	captured, err := captureRectAcrossDisplays(win.Bounds)
	if err != nil {
		return nil, err
	}
	return captured, nil
}

func captureRectAcrossDisplays(rect image.Rectangle) (image.Image, error) {
	if rect.Empty() {
		return nil, errors.New("window rect is empty")
	}

	displayCount := screenshot.NumActiveDisplays()
	if displayCount == 0 {
		return nil, errors.New("no active display found")
	}

	if displayCount == 1 {
		bounds := screenshot.GetDisplayBounds(0)
		clipped := rect.Intersect(bounds)
		if clipped.Empty() {
			return nil, fmt.Errorf("window rect %v does not intersect active displays", rect)
		}
		img, err := screenshot.CaptureRect(clipped)
		if err != nil {
			return nil, fmt.Errorf("capture rect %v failed: %w", clipped, err)
		}
		return img, nil
	}

	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	hit := false
	for i := 0; i < displayCount; i++ {
		bounds := screenshot.GetDisplayBounds(i)
		segment := rect.Intersect(bounds)
		if segment.Empty() {
			continue
		}
		part, err := screenshot.CaptureRect(segment)
		if err != nil {
			return nil, fmt.Errorf("capture rect %v failed: %w", segment, err)
		}
		target := segment.Sub(rect.Min)
		draw.Draw(dst, target, part, part.Bounds().Min, draw.Src)
		hit = true
	}

	if !hit {
		return nil, fmt.Errorf("window rect %v does not intersect active displays", rect)
	}
	return dst, nil
}

func findProcessIDs(wanted map[string]struct{}) (map[uint32]string, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("create process snapshot failed: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			return map[uint32]string{}, nil
		}
		return nil, fmt.Errorf("process32first failed: %w", err)
	}

	result := make(map[uint32]string)
	for {
		exeName := windows.UTF16ToString(entry.ExeFile[:])
		if _, ok := wanted[strings.ToLower(exeName)]; ok {
			result[entry.ProcessID] = exeName
		}

		entry.Size = uint32(unsafe.Sizeof(entry))
		err = windows.Process32Next(snapshot, &entry)
		if err == nil {
			continue
		}
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			break
		}
		return nil, fmt.Errorf("process32next failed: %w", err)
	}
	return result, nil
}

func normalizeProcessNames(names []string) map[string]struct{} {
	result := make(map[string]struct{})
	for _, name := range names {
		normalized := strings.ToLower(strings.TrimSpace(name))
		if normalized == "" {
			continue
		}
		result[normalized] = struct{}{}
		if !strings.HasSuffix(normalized, ".exe") {
			result[normalized+".exe"] = struct{}{}
		}
	}
	return result
}

func enumWindows(callback func(hwnd uintptr) bool) error {
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		if callback(hwnd) {
			return 1
		}
		return 0
	})

	r1, _, callErr := procEnumWindows.Call(cb, 0)
	if r1 == 0 && callErr != syscall.Errno(0) {
		return callErr
	}
	return nil
}

func isWindowVisible(hwnd uintptr) bool {
	r1, _, _ := procIsWindowVisible.Call(hwnd)
	return r1 != 0
}

func getWindowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func getWindowBounds(hwnd uintptr) (image.Rectangle, bool) {
	var rect winRect
	r1, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	if r1 == 0 {
		return image.Rectangle{}, false
	}
	bounds := image.Rect(int(rect.Left), int(rect.Top), int(rect.Right), int(rect.Bottom))
	if bounds.Empty() {
		return image.Rectangle{}, false
	}
	return bounds, true
}

func getWindowTitle(hwnd uintptr) string {
	r1, _, _ := procGetWindowTextLengthW.Call(hwnd)
	length := int(r1)
	if length <= 0 {
		return ""
	}

	buf := make([]uint16, length+1)
	procGetWindowTextW.Call(
		hwnd,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	return windows.UTF16ToString(buf)
}

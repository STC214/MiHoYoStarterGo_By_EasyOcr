//go:build !windows

package capture

import (
	"errors"
	"image"
)

type Window struct {
	Handle      uintptr
	PID         uint32
	ProcessName string
	Title       string
	Bounds      image.Rectangle
}

func FindWindowByProcessNames(_ []string) (Window, error) {
	return Window{}, errors.New("only supported on windows")
}

func CaptureWindow(_ Window) (image.Image, error) {
	return nil, errors.New("only supported on windows")
}

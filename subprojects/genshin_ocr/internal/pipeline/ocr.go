package pipeline

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gocv.io/x/gocv"
)

func RecognizeText(mask gocv.Mat, language string) (string, error) {
	if mask.Empty() {
		return "", fmt.Errorf("empty mask image")
	}

	tmp, err := os.CreateTemp("", "genshin_ocr_mask_*.png")
	if err != nil {
		return "", fmt.Errorf("create temp file failed: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	if err := WriteMaskPNG(tmpPath, mask); err != nil {
		return "", fmt.Errorf("failed to write temp image: %w", err)
	}

	args := []string{tmpPath, "stdout"}
	if strings.TrimSpace(language) != "" {
		args = append(args, "-l", language)
	}
	args = append(args, "--oem", "3", "--psm", "6")

	cmd := exec.Command("tesseract", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("tesseract recognize failed: %w, output=%s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func WriteMaskPNG(path string, mask gocv.Mat) error {
	if mask.Empty() {
		return fmt.Errorf("empty mask image")
	}
	if mask.Channels() != 1 {
		return fmt.Errorf("mask must be single channel, got %d", mask.Channels())
	}

	rows := mask.Rows()
	cols := mask.Cols()
	if rows <= 0 || cols <= 0 {
		return fmt.Errorf("invalid mask size: %dx%d", cols, rows)
	}

	data, err := mask.DataPtrUint8()
	if err != nil {
		data = mask.ToBytes()
	}
	need := rows * cols
	if len(data) < need {
		return fmt.Errorf("mask data too short: have %d need %d", len(data), need)
	}

	pix := make([]byte, need)
	copy(pix, data[:need])
	img := &image.Gray{
		Pix:    pix,
		Stride: cols,
		Rect:   image.Rect(0, 0, cols, rows),
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return png.Encode(f, img)
}

//go:build ignore
// +build ignore

package main

import (
    "fmt"
    "image"
    "image/color"
    "log"
    "strings"

    "genshin_ocr/internal/pipeline"
    "gocv.io/x/gocv"
)

func main() {
    src := gocv.NewMatWithSize(120, 360, gocv.MatTypeCV8UC3)
    defer src.Close()

    gocv.PutText(&src, "HELLO", image.Pt(30, 80), gocv.FontHersheySimplex, 2.0, color.RGBA{255, 255, 255, 255}, 3)

    img, err := src.ToImage()
    if err != nil {
        log.Fatalf("ToImage failed: %v", err)
    }

    cfg := pipeline.DefaultConfig()
    cfg.UseWhite = true
    cfg.UseGold = false
    cfg.MorphKernel = 1

    mask, err := pipeline.PreprocessFrames([]image.Image{img}, cfg)
    if err != nil {
        log.Fatalf("PreprocessFrames failed: %v", err)
    }
    defer mask.Close()

    nz := gocv.CountNonZero(mask)
    txt, err := pipeline.RecognizeText(mask, "eng")
    if err != nil {
        log.Fatalf("RecognizeText failed: %v", err)
    }

    fmt.Printf("mask_non_zero=%d\n", nz)
    fmt.Printf("ocr_raw=%q\n", txt)
    fmt.Printf("ocr_trimmed=%q\n", strings.TrimSpace(txt))
}

package main

import (
    "fmt"
    "image"
    "log"

    "genshin_ocr/internal/pipeline"
    "gocv.io/x/gocv"
)

func main() {
    // 1) synthetic frame with white text
    src := gocv.NewMatWithSize(120, 360, gocv.MatTypeCV8UC3)
    defer src.Close()
    gocv.PutText(&src, "HELLO", image.Pt(30, 80), gocv.FontHersheySimplex, 2.0, colorScalar(255, 255, 255), 3)

    img, err := src.ToImage()
    if err != nil {
        log.Fatalf("ToImage failed: %v", err)
    }

    cfg := pipeline.DefaultConfig()
    cfg.UseGold = false
    cfg.UseWhite = true
    cfg.MorphKernel = 1

    mask, err := pipeline.PreprocessFrames([]image.Image{img}, cfg)
    if err != nil {
        log.Fatalf("PreprocessFrames failed: %v", err)
    }
    defer mask.Close()

    nz := gocv.CountNonZero(mask)
    fmt.Printf("mask_non_zero=%d\n", nz)

    txt, err := pipeline.RecognizeText(mask, "eng")
    if err != nil {
        log.Fatalf("RecognizeText failed: %v", err)
    }
    fmt.Printf("ocr=%q\n", txt)
}

func colorScalar(b, g, r float64) gocv.Scalar {
    return gocv.NewScalar(b, g, r, 0)
}

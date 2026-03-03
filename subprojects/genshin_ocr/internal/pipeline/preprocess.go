package pipeline

import (
	"errors"
	"fmt"
	"image"

	"gocv.io/x/gocv"
)

type Config struct {
	UseWhite    bool
	UseGold     bool
	WhiteLower  gocv.Scalar
	WhiteUpper  gocv.Scalar
	GoldLower   gocv.Scalar
	GoldUpper   gocv.Scalar
	MorphKernel int
}

func DefaultConfig() Config {
	return Config{
		UseWhite:    true,
		UseGold:     true,
		WhiteLower:  gocv.NewScalar(0, 0, 180, 0),
		WhiteUpper:  gocv.NewScalar(180, 70, 255, 0),
		GoldLower:   gocv.NewScalar(15, 80, 80, 0),
		GoldUpper:   gocv.NewScalar(40, 255, 255, 0),
		MorphKernel: 2,
	}
}

func PreprocessFrames(frames []image.Image, cfg Config) (gocv.Mat, error) {
	if len(frames) == 0 {
		return gocv.NewMat(), errors.New("empty frame list")
	}

	masks := make([]gocv.Mat, 0, len(frames))
	for i, frame := range frames {
		mask, err := preprocessSingle(frame, cfg)
		if err != nil {
			for j := range masks {
				masks[j].Close()
			}
			return gocv.NewMat(), fmt.Errorf("preprocess frame %d failed: %w", i, err)
		}
		masks = append(masks, mask)
	}

	result := masks[0].Clone()
	for i := 1; i < len(masks); i++ {
		tmp := gocv.NewMat()
		gocv.BitwiseAnd(result, masks[i], &tmp)
		result.Close()
		result = tmp
	}

	for i := range masks {
		masks[i].Close()
	}
	return result, nil
}

func preprocessSingle(src image.Image, cfg Config) (gocv.Mat, error) {
	if !cfg.UseWhite && !cfg.UseGold {
		return gocv.NewMat(), errors.New("both white and gold masks are disabled")
	}

	rgb, err := gocv.ImageToMatRGB(src)
	if err != nil {
		return gocv.NewMat(), fmt.Errorf("image->mat failed: %w", err)
	}
	defer rgb.Close()

	bgr := gocv.NewMat()
	defer bgr.Close()
	gocv.CvtColor(rgb, &bgr, gocv.ColorRGBToBGR)

	hsv := gocv.NewMat()
	defer hsv.Close()
	gocv.CvtColor(bgr, &hsv, gocv.ColorBGRToHSV)

	mask := gocv.NewMatWithSize(hsv.Rows(), hsv.Cols(), gocv.MatTypeCV8U)

	if cfg.UseWhite {
		whiteMask := gocv.NewMat()
		gocv.InRangeWithScalar(hsv, cfg.WhiteLower, cfg.WhiteUpper, &whiteMask)
		gocv.BitwiseOr(mask, whiteMask, &mask)
		whiteMask.Close()
	}

	if cfg.UseGold {
		goldMask := gocv.NewMat()
		gocv.InRangeWithScalar(hsv, cfg.GoldLower, cfg.GoldUpper, &goldMask)
		gocv.BitwiseOr(mask, goldMask, &mask)
		goldMask.Close()
	}

	binary := gocv.NewMat()
	gocv.Threshold(mask, &binary, 0, 255, gocv.ThresholdBinary|gocv.ThresholdOtsu)
	mask.Close()

	k := cfg.MorphKernel
	if k <= 0 {
		k = 1
	}
	kernel := gocv.GetStructuringElement(gocv.MorphRect, image.Pt(k, k))
	defer kernel.Close()

	cleaned := gocv.NewMat()
	gocv.MorphologyEx(binary, &cleaned, gocv.MorphOpen, kernel)
	gocv.MorphologyEx(cleaned, &cleaned, gocv.MorphClose, kernel)
	binary.Close()

	return cleaned, nil
}

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"genshin_ocr/internal/capture"
)

type OCRItem struct {
	Text       string   `json:"text"`
	Confidence float64  `json:"confidence"`
	BBox       [][2]int `json:"bbox"`
	Raw        any      `json:"raw"`
}

type OCRResponse struct {
	Engine    string    `json:"engine"`
	Langs     []string  `json:"langs"`
	Detail    int       `json:"detail"`
	Paragraph bool      `json:"paragraph"`
	Items     []OCRItem `json:"items"`
}

type RunConfig struct {
	ProcessNames    []string
	GameID          string
	Langs           []string
	PythonExe       string
	RunnerPath      string
	GPU             bool
	Detail          int
	Paragraph       bool
	SaveDebug       bool
	DebugDir        string
	MinConfidence   float64
	JSON            bool
	PrintText       bool
	Loop            bool
	Interval        time.Duration
	TempDir         string
	MaxRuns         int
	ContinueOnError bool
	Auto            bool
	TestMode        bool
	StopOnSuccess   bool
	Credentials     Credentials
}

type ScreenDecision struct {
	Interface      string   `json:"interface"`
	Score          int      `json:"score"`
	SuccessScore   int      `json:"success_score"`
	LoginScore     int      `json:"login_score"`
	ConsentScore   int      `json:"consent_score"`
	PhoneCodeScore int      `json:"phone_code_score,omitempty"`
	Evidence       []string `json:"evidence"`
	Texts          []string `json:"texts"`
}

type RunOutput struct {
	Timestamp      string         `json:"timestamp"`
	Run            int            `json:"run"`
	Process        string         `json:"process"`
	Decision       ScreenDecision `json:"decision"`
	Skip           bool           `json:"skip,omitempty"`
	SkipReason     string         `json:"skip_reason,omitempty"`
	ChineseChars   int            `json:"chinese_chars,omitempty"`
	Action         string         `json:"action,omitempty"`
	Stop           bool           `json:"stop,omitempty"`
	PreprocessMode string         `json:"preprocess_mode,omitempty"`
	ModeResults    []ModeResult   `json:"mode_results,omitempty"`
}

type ModeResult struct {
	Mode         string   `json:"mode"`
	ChineseChars int      `json:"chinese_chars"`
	Skip         bool     `json:"skip,omitempty"`
	SkipReason   string   `json:"skip_reason,omitempty"`
	Interface    string   `json:"interface,omitempty"`
	Score        int      `json:"score,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
}

type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type easyOCRWorker struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr bytes.Buffer
	mu     sync.Mutex
}

type preprocessMode struct {
	ID      string
	ApplyFn func(image.Image) image.Image
}

var preprocessModes = []preprocessMode{
	{ID: "D_ORIGINAL", ApplyFn: preprocessOriginalColor},
}

func main() {
	processNamesRaw := flag.String("process-names", "YuanShen.exe,GenshinImpact.exe", "Comma separated target process names")
	gameID := flag.String("game-id", "GenshinCN", "Game ID for registry/config writeback")
	langsRaw := flag.String("langs", "ch_sim,en", "Comma separated EasyOCR language list")
	pythonRaw := flag.String("python", "auto", "Python executable path, or auto")
	runnerRaw := flag.String("runner", "easyocr_runner.py", "Path to easyocr runner script")
	gpu := flag.Bool("gpu", false, "Enable EasyOCR GPU mode")
	detail := flag.Int("detail", 1, "EasyOCR detail parameter (0 or 1)")
	paragraph := flag.Bool("paragraph", false, "EasyOCR paragraph mode")
	saveDebug := flag.Bool("save-debug", true, "Save captured frame for debugging")
	debugDir := flag.String("debug-dir", "debug", "Debug image output directory")
	minConfidence := flag.Float64("min-confidence", 0.35, "Minimum confidence for OCR item filter in detail=1 mode")
	printJSON := flag.Bool("json", false, "Print JSON output")
	printText := flag.Bool("print-text", true, "Print filtered OCR text lines")
	loop := flag.Bool("loop", false, "Run continuously")
	interval := flag.Duration("interval", 2*time.Second, "Loop interval, e.g. 500ms, 2s")
	tempDir := flag.String("temp-dir", "tmp", "Temp image directory (avoid system temp fallback)")
	maxRuns := flag.Int("max-runs", 0, "Maximum runs in loop mode (0 means unlimited)")
	continueOnError := flag.Bool("continue-on-error", true, "In loop mode continue after an OCR error")
	auto := flag.Bool("auto", true, "Enable automated actions by detected interface")
	username := flag.String("username", "", "Account username/phone (optional, can load from credential file)")
	password := flag.String("password", "", "Account password (optional, can load from credential file)")
	credentialFile := flag.String("credential-file", "credentials.json", "Credential JSON path with username/password")
	testMode := flag.Bool("test-mode", true, "Test mode: do not write back registry/hardware on success")
	stopOnSuccess := flag.Bool("stop-on-success", true, "Stop recognition loop when success interface is detected")
	flag.Parse()

	if *detail != 0 && *detail != 1 {
		log.Fatalf("invalid -detail: %d (expected 0 or 1)", *detail)
	}
	if *minConfidence < 0 || *minConfidence > 1 {
		log.Fatalf("invalid -min-confidence: %v (expected in [0,1])", *minConfidence)
	}
	if *interval <= 0 {
		log.Fatalf("invalid -interval: %s (expected > 0)", interval.String())
	}
	if *maxRuns < 0 {
		log.Fatalf("invalid -max-runs: %d (expected >= 0)", *maxRuns)
	}

	processNames := splitCSV(*processNamesRaw)
	if len(processNames) == 0 {
		log.Fatal("no process names provided")
	}
	langs := splitCSV(*langsRaw)
	if len(langs) == 0 {
		log.Fatal("no languages provided")
	}

	workDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("get working directory failed: %v", err)
	}
	runnerPath, err := resolveRunner(*runnerRaw, workDir)
	if err != nil {
		log.Fatalf("resolve runner failed: %v", err)
	}
	projectRoot := resolveProjectRoot(workDir, runnerPath)

	pythonExe, err := resolvePython(*pythonRaw, projectRoot)
	if err != nil {
		log.Fatalf("resolve python failed: %v", err)
	}
	creds, source, err := resolveCredentials(*username, *password, *credentialFile, workDir)
	if err != nil {
		log.Fatalf("resolve credentials failed: %v", err)
	}
	if *auto {
		if creds.Username == "" || creds.Password == "" {
			log.Printf("automation enabled but credentials missing; login auto-fill will be skipped")
		} else {
			log.Printf("automation credentials loaded from %s", source)
		}
	}

	cfg := RunConfig{
		ProcessNames:    processNames,
		GameID:          strings.TrimSpace(*gameID),
		Langs:           langs,
		PythonExe:       pythonExe,
		RunnerPath:      runnerPath,
		GPU:             *gpu,
		Detail:          *detail,
		Paragraph:       *paragraph,
		SaveDebug:       *saveDebug,
		DebugDir:        *debugDir,
		MinConfidence:   *minConfidence,
		JSON:            *printJSON,
		PrintText:       *printText,
		Loop:            *loop,
		Interval:        *interval,
		TempDir:         resolveWritableDir(*tempDir, workDir),
		MaxRuns:         *maxRuns,
		ContinueOnError: *continueOnError,
		Auto:            *auto,
		TestMode:        *testMode,
		StopOnSuccess:   *stopOnSuccess,
		Credentials:     creds,
	}

	if cfg.Loop {
		runLoop(cfg)
		return
	}

	output, err := runOnce(cfg, 1)
	if err != nil {
		log.Fatalf("run failed: %v", err)
	}
	printOutput(cfg, output)
}

func runLoop(cfg RunConfig) {
	state := &autoRuntimeState{}
	var worker *easyOCRWorker
	w, err := startEasyOCRWorker(cfg)
	if err != nil {
		log.Printf("easyocr worker unavailable, fallback to per-frame python process: %v", err)
	} else {
		worker = w
		defer worker.Close()
		log.Printf("easyocr worker started (persistent reader)")
	}

	for run := 1; ; run++ {
		output, err := runOnceWithWorker(cfg, run, worker, state)
		if err != nil {
			log.Printf("run=%d failed: %v", run, err)
			if !cfg.ContinueOnError {
				log.Fatalf("loop stopped on error at run=%d", run)
			}
		} else {
			printOutput(cfg, output)
			if output.Stop {
				return
			}
		}

		if cfg.MaxRuns > 0 && run >= cfg.MaxRuns {
			return
		}
		time.Sleep(cfg.Interval)
	}
}

func runOnce(cfg RunConfig, run int) (RunOutput, error) {
	return runOnceWithWorker(cfg, run, nil, &autoRuntimeState{})
}

func runOnceWithWorker(cfg RunConfig, run int, worker *easyOCRWorker, state *autoRuntimeState) (RunOutput, error) {
	win, err := capture.FindWindowByProcessNames(cfg.ProcessNames)
	if err != nil {
		return RunOutput{}, fmt.Errorf("find target window failed: %w", err)
	}
	log.Printf("run=%d target pid=%d process=%s title=%q bounds=%v", run, win.PID, win.ProcessName, win.Title, win.Bounds)

	img, err := capture.CaptureWindow(win)
	if err != nil {
		return RunOutput{}, fmt.Errorf("capture window failed: %w", err)
	}

	if cfg.SaveDebug {
		if err := os.MkdirAll(cfg.DebugDir, 0o755); err == nil {
			name := "frame0.png"
			if cfg.Loop {
				name = fmt.Sprintf("frame_%06d.png", run)
			}
			_ = savePNG(filepath.Join(cfg.DebugDir, strings.TrimSuffix(name, ".png")+"_raw.png"), img)
		}
	}

	if err := os.MkdirAll(cfg.TempDir, 0o755); err != nil {
		return RunOutput{}, fmt.Errorf("prepare temp dir failed: %w", err)
	}
	tmp, err := os.CreateTemp(cfg.TempDir, "genshin_easyocr_*.png")
	if err != nil {
		return RunOutput{}, fmt.Errorf("create temp image failed: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	baseName := "frame0.png"
	if cfg.Loop {
		baseName = fmt.Sprintf("frame_%06d.png", run)
	}
	modeResults := make([]ModeResult, 0, len(preprocessModes))
	selectedMode := ""
	selectedHanCount := 0
	selectedPriority := -1
	selectedScore := -1
	var selectedDecision ScreenDecision
	var selectedItems []OCRItem
	var selectedOCRImage image.Image

	for _, mode := range preprocessModes {
		log.Printf("run=%d OCR_PREPROCESS_MODE=%s", run, mode.ID)
		ocrImage := mode.ApplyFn(img)
		if cfg.SaveDebug {
			_ = savePNG(filepath.Join(cfg.DebugDir, strings.TrimSuffix(baseName, ".png")+"_mode_"+mode.ID+".png"), ocrImage)
		}
		if err := savePNG(tmpPath, ocrImage); err != nil {
			return RunOutput{}, fmt.Errorf("write temp image failed (%s): %w", mode.ID, err)
		}

		var resp OCRResponse
		if worker != nil {
			resp, err = worker.Run(tmpPath)
			if err != nil {
				return RunOutput{}, fmt.Errorf("easyocr(worker) failed (%s): %w", mode.ID, err)
			}
		} else {
			resp, err = runEasyOCR(cfg.PythonExe, cfg.RunnerPath, tmpPath, cfg.Langs, cfg.GPU, cfg.Detail, cfg.Paragraph)
			if err != nil {
				return RunOutput{}, fmt.Errorf("easyocr failed (%s): %w", mode.ID, err)
			}
		}

		hanCount := countChineseRunesInItems(resp.Items)
		modeResult := ModeResult{
			Mode:         mode.ID,
			ChineseChars: hanCount,
		}
		if hanCount == 0 || hanCount > 80 {
			modeResult.Skip = true
			modeResult.SkipReason = "same-frame chinese char count out of range"
			modeResults = append(modeResults, modeResult)
			continue
		}

		filtered := filterOCRItems(resp.Items, cfg.Detail, cfg.MinConfidence)
		decision := classifyScreenByGame(cfg.GameID, filtered)
		decision.Evidence = append([]string{fmt.Sprintf("OCR妫板嫬顦╅悶鍡樐佸?%s", mode.ID)}, decision.Evidence...)
		modeResult.Interface = decision.Interface
		modeResult.Score = decision.Score
		modeResult.Evidence = decision.Evidence
		modeResults = append(modeResults, modeResult)

		priority := interfacePriority(decision.Interface)
		if priority > selectedPriority || (priority == selectedPriority && decision.Score > selectedScore) {
			selectedPriority = priority
			selectedScore = decision.Score
			selectedMode = mode.ID
			selectedHanCount = hanCount
			selectedDecision = decision
			selectedItems = filtered
			selectedOCRImage = ocrImage
		}
	}

	if selectedMode == "" {
		return RunOutput{
			Timestamp:      time.Now().Format(time.RFC3339),
			Run:            run,
			Process:        win.ProcessName,
			Skip:           true,
			SkipReason:     "all preprocess modes skipped by chinese char count",
			PreprocessMode: "ALL_MODES_SKIPPED",
			ModeResults:    modeResults,
		}, nil
	}

	actionItems := selectedItems
	if detectInterfaceCategory(selectedDecision.Interface) == "login" && isStarRailGame(cfg.GameID) && selectedOCRImage != nil {
		colorItems, lowConfItems, err := runPasswordColorReOCR(cfg, worker, tmpPath, selectedOCRImage, selectedItems)
		if err != nil {
			log.Printf("run=%d login color-reocr failed: %v", run, err)
			selectedDecision.Evidence = append(selectedDecision.Evidence, "登录界面颜色重识别失败")
		} else {
			if len(colorItems) > 0 {
				actionItems = append(actionItems, colorItems...)
				selectedDecision.Evidence = append(selectedDecision.Evidence, fmt.Sprintf("登录界面颜色重识别补充词条=%d", len(colorItems)))
				selectedDecision.Texts = append(selectedDecision.Texts, colorItemTexts(colorItems)...)
			}
			if len(lowConfItems) > 0 {
				selectedDecision.Evidence = append(selectedDecision.Evidence, fmt.Sprintf("登录界面低置信度候选=%d", len(lowConfItems)))
				selectedDecision.Texts = append(selectedDecision.Texts, lowConfItemTexts(lowConfItems)...)
			}
			if len(colorItems) == 0 && len(lowConfItems) == 0 {
				selectedDecision.Evidence = append(selectedDecision.Evidence, "登录界面颜色重识别未补充到词条")
			}
		}
	}
	action, stop, actErr := handleAutoActions(cfg, state, win, actionItems, selectedDecision)
	if actErr != nil {
		log.Printf("run=%d automation failed: %v", run, actErr)
	}

	return RunOutput{
		Timestamp:      time.Now().Format(time.RFC3339),
		Run:            run,
		Process:        win.ProcessName,
		Decision:       selectedDecision,
		ChineseChars:   selectedHanCount,
		Action:         action,
		Stop:           stop,
		PreprocessMode: selectedMode,
		ModeResults:    modeResults,
	}, nil
}
func printOutput(cfg RunConfig, output RunOutput) {
	if output.Skip {
		log.Printf("run=%d skipped: %s (mode=%s)", output.Run, output.SkipReason, output.PreprocessMode)
		return
	}
	if cfg.JSON {
		log.Printf("run=%d mode=%s interface=%s action=%s score=%d chinese_chars=%d", output.Run, output.PreprocessMode, output.Decision.Interface, output.Action, output.Decision.Score, output.ChineseChars)
		if len(output.ModeResults) > 0 {
			for _, mr := range output.ModeResults {
				if mr.Skip {
					log.Printf("run=%d mode=%s => SKIP chars=%d reason=%s", output.Run, mr.Mode, mr.ChineseChars, mr.SkipReason)
					continue
				}
				log.Printf("run=%d mode=%s => interface=%s score=%d chars=%d", output.Run, mr.Mode, mr.Interface, mr.Score, mr.ChineseChars)
			}
		}
		raw, err := json.Marshal(output)
		if err != nil {
			log.Printf("marshal output failed: %v", err)
			return
		}
		fmt.Println(string(raw))
		return
	}

	fmt.Printf("[%s run=%d mode=%s] interface=%s (score=%d, success=%d, login=%d, consent=%d)\n",
		output.Timestamp,
		output.Run,
		output.PreprocessMode,
		output.Decision.Interface,
		output.Decision.Score,
		output.Decision.SuccessScore,
		output.Decision.LoginScore,
		output.Decision.ConsentScore,
	)
	if output.Action != "" {
		fmt.Printf("action: %s\n", output.Action)
	}
	if len(output.Decision.Evidence) > 0 {
		fmt.Printf("evidence: %s\n", strings.Join(output.Decision.Evidence, " | "))
	}
	if cfg.PrintText && len(output.Decision.Texts) > 0 {
		fmt.Println("ocr_text:")
		for _, line := range output.Decision.Texts {
			fmt.Println(line)
		}
	}
}

func interfacePriority(name string) int {
	n := normalizeText(name)
	switch {
	case strings.Contains(n, normalizeText(interfaceLoginAccount)):
		return 4
	case strings.Contains(n, normalizeText(interfacePhoneCode)):
		return 3
	case strings.Contains(n, normalizeText(interfaceConsent)):
		return 2
	case strings.Contains(n, normalizeText(interfaceLoginSuccess)):
		return 1
	default:
		return 0
	}
}

func isStarRailGame(gameID string) bool {
	switch strings.TrimSpace(gameID) {
	case "StarRailCN", "StarRailOS":
		return true
	default:
		return false
	}
}

func filterOCRItems(items []OCRItem, detail int, minConfidence float64) []OCRItem {
	out := make([]OCRItem, 0, len(items))
	for _, item := range items {
		text := strings.TrimSpace(cleanOCRText(item.Text))
		if text == "" {
			continue
		}
		if detail == 1 && minConfidence > 0 && item.Confidence < minConfidence {
			continue
		}
		item.Text = text
		out = append(out, item)
	}
	return out
}

func runPasswordColorReOCR(cfg RunConfig, worker *easyOCRWorker, tmpPath string, src image.Image, baseItems []OCRItem) ([]OCRItem, []OCRItem, error) {
	if src == nil {
		return nil, nil, nil
	}
	target, ok := findPasswordAnchorColor(src, baseItems)
	if !ok {
		return nil, nil, nil
	}
	masked := paintMatchingColorBlack(src, target, 24)
	if err := savePNG(tmpPath, masked); err != nil {
		return nil, nil, fmt.Errorf("save color-masked image failed: %w", err)
	}

	var (
		resp OCRResponse
		err  error
	)
	if worker != nil {
		resp, err = worker.Run(tmpPath)
		if err != nil {
			return nil, nil, fmt.Errorf("easyocr(worker) color pass failed: %w", err)
		}
	} else {
		resp, err = runEasyOCR(cfg.PythonExe, cfg.RunnerPath, tmpPath, cfg.Langs, cfg.GPU, cfg.Detail, cfg.Paragraph)
		if err != nil {
			return nil, nil, fmt.Errorf("easyocr color pass failed: %w", err)
		}
	}

	allItems := filterOCRItems(resp.Items, cfg.Detail, 0)
	lowConfItems := collectLowConfidenceItems(resp.Items, cfg.Detail, cfg.MinConfidence)
	return allItems, lowConfItems, nil
}

func findPasswordAnchorColor(src image.Image, items []OCRItem) (color.RGBA, bool) {
	keywords := []string{"输入密码", "输入手机号", "输入手机", "手机号", "邮箱", "输入手机号邮箱"}
	for _, item := range items {
		if len(item.BBox) == 0 || !textMatchesAny(item.Text, keywords) {
			continue
		}
		if c, ok := dominantColorInBBox(src, item.BBox); ok {
			return c, true
		}
	}
	return estimateHintFontColorFromFrame(src)
}

func estimateHintFontColorFromFrame(src image.Image) (color.RGBA, bool) {
	// Approximate color from provided StarRail login hint text sample.
	seed := color.RGBA{R: 166, G: 170, B: 176, A: 255}
	b := src.Bounds()
	buckets := make(map[int]int)
	bestKey := -1
	bestScore := -1

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := src.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			bl := int(b16 >> 8)
			maxC := r
			if g > maxC {
				maxC = g
			}
			if bl > maxC {
				maxC = bl
			}
			minC := r
			if g < minC {
				minC = g
			}
			if bl < minC {
				minC = bl
			}
			sat := maxC - minC
			if sat > 30 {
				continue
			}
			if maxC < 95 || maxC > 240 {
				continue
			}

			key := ((r >> 4) << 8) | ((g >> 4) << 4) | (bl >> 4)
			buckets[key]++
		}
	}

	for k, c := range buckets {
		r := ((k>>8)&0xF)*16 + 8
		g := ((k>>4)&0xF)*16 + 8
		bl := (k&0xF)*16 + 8
		dist := absInt(r-int(seed.R)) + absInt(g-int(seed.G)) + absInt(bl-int(seed.B))
		score := c*100 - dist*8
		if score > bestScore {
			bestScore = score
			bestKey = k
		}
	}
	if bestKey < 0 {
		return color.RGBA{}, false
	}
	return color.RGBA{
		R: uint8(((bestKey>>8)&0xF)*16 + 8),
		G: uint8(((bestKey>>4)&0xF)*16 + 8),
		B: uint8((bestKey&0xF)*16 + 8),
		A: 255,
	}, true
}
func dominantColorInBBox(src image.Image, bbox [][2]int) (color.RGBA, bool) {
	b := src.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	for _, p := range bbox {
		x := clampInt(p[0], b.Min.X, b.Max.X-1)
		y := clampInt(p[1], b.Min.Y, b.Max.Y-1)
		if x < minX {
			minX = x
		}
		if y < minY {
			minY = y
		}
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	if minX > maxX || minY > maxY {
		return color.RGBA{}, false
	}

	countColor := func(requireSat bool) (color.RGBA, bool) {
		buckets := make(map[int]int)
		for y := minY; y <= maxY; y++ {
			for x := minX; x <= maxX; x++ {
				r16, g16, b16, _ := src.At(x, y).RGBA()
				r := int(r16 >> 8)
				g := int(g16 >> 8)
				bl := int(b16 >> 8)
				maxC := r
				if g > maxC {
					maxC = g
				}
				if bl > maxC {
					maxC = bl
				}
				minC := r
				if g < minC {
					minC = g
				}
				if bl < minC {
					minC = bl
				}
				if maxC < 30 {
					continue
				}
				if requireSat && (maxC-minC) < 16 {
					continue
				}
				key := ((r >> 4) << 8) | ((g >> 4) << 4) | (bl >> 4)
				buckets[key]++
			}
		}
		bestKey := -1
		bestCount := 0
		for k, c := range buckets {
			if c > bestCount {
				bestCount = c
				bestKey = k
			}
		}
		if bestKey < 0 {
			return color.RGBA{}, false
		}
		r := uint8(((bestKey>>8)&0xF)*16 + 8)
		g := uint8(((bestKey>>4)&0xF)*16 + 8)
		bl := uint8((bestKey&0xF)*16 + 8)
		return color.RGBA{R: r, G: g, B: bl, A: 255}, true
	}

	if c, ok := countColor(true); ok {
		return c, true
	}
	return countColor(false)
}

func paintMatchingColorBlack(src image.Image, target color.RGBA, tol int) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, a16 := src.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			bl := int(b16 >> 8)
			da := int(a16 >> 8)
			dr := absInt(r - int(target.R))
			dg := absInt(g - int(target.G))
			db := absInt(bl - int(target.B))
			if dr <= tol && dg <= tol && db <= tol && (dr+dg+db) <= (tol*2) {
				dst.SetRGBA(x-b.Min.X, y-b.Min.Y, color.RGBA{R: 0, G: 0, B: 0, A: uint8(da)})
			} else {
				dst.SetRGBA(x-b.Min.X, y-b.Min.Y, color.RGBA{R: uint8(r), G: uint8(g), B: uint8(bl), A: uint8(da)})
			}
		}
	}
	return dst
}

func collectLowConfidenceItems(items []OCRItem, detail int, minConfidence float64) []OCRItem {
	if detail != 1 || minConfidence <= 0 {
		return nil
	}
	out := make([]OCRItem, 0, len(items))
	for _, item := range items {
		text := strings.TrimSpace(cleanOCRText(item.Text))
		if text == "" {
			continue
		}
		if item.Confidence >= minConfidence {
			continue
		}
		item.Text = text
		out = append(out, item)
	}
	return out
}

func colorItemTexts(items []OCRItem) []string {
	return taggedItemTexts(items, "[color-pass] ")
}

func lowConfItemTexts(items []OCRItem) []string {
	return taggedItemTexts(items, "[low-conf] ")
}

func taggedItemTexts(items []OCRItem, prefix string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		t := strings.TrimSpace(item.Text)
		if t == "" {
			continue
		}
		out = append(out, prefix+t)
	}
	return out
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func cleanOCRText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\uFFFD", "")
	return strings.TrimSpace(s)
}

func classifyScreen(items []OCRItem) ScreenDecision {
	texts := make([]string, 0, len(items))
	allText := strings.Builder{}
	for _, item := range items {
		texts = append(texts, item.Text)
		allText.WriteString(item.Text)
		allText.WriteString(" ")
	}

	norm := normalizeText(allText.String())
	evidence := make([]string, 0, 10)

	// Success marker.
	hasClickEnter := keywordMatched(norm, "点击进入")
	successScore := 0
	if hasClickEnter {
		successScore = 3
		if strings.Contains(norm, "点击进入") {
			evidence = append(evidence, "命中登录成功强规则: 点击进入")
		} else {
			evidence = append(evidence, "命中登录成功强规则: 点击进入(4中3)")
		}
	}

	hasInputPassword := keywordMatched(norm, "输入密码")
	hasForgotPassword := keywordMatched(norm, "忘记密码")
	loginScore := boolToInt(hasInputPassword) + boolToInt(hasForgotPassword)
	loginAll := hasInputPassword && hasForgotPassword
	if loginAll {
		loginScore += 2
		evidence = append(evidence, "命中账号登录界面: 输入密码 + 忘记密码")
	}

	consentScore := 0
	hasCareful := keywordMatched(norm, "仔细")
	hasText := keywordMatched(norm, "文本")
	hasAskAgree := keywordMatched(norm, "不同意")
	hasAgree := keywordMatched(norm, "同意")
	consentScore = boolToInt(hasCareful) + boolToInt(hasText) + boolToInt(hasAskAgree) + boolToInt(hasAgree)
	consentAll := hasCareful && hasText && hasAskAgree && hasAgree

	decision := ScreenDecision{
		Interface:    interfaceUnknown,
		Score:        0,
		SuccessScore: successScore,
		LoginScore:   loginScore,
		ConsentScore: consentScore,
		Evidence:     evidence,
		Texts:        texts,
	}

	if loginAll {
		decision.Interface = interfaceLoginAccount
		decision.Score = loginScore
		return decision
	}

	if consentAll {
		decision.Interface = interfaceConsent
		decision.Score = consentScore
		return decision
	}

	if hasClickEnter {
		decision.Interface = interfaceLoginSuccess
		decision.Score = successScore
		return decision
	}

	decision.Score = maxInt(successScore, loginScore, consentScore)
	return decision
}
func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func maxInt(vals ...int) int {
	if len(vals) == 0 {
		return 0
	}
	m := vals[0]
	for i := 1; i < len(vals); i++ {
		if vals[i] > m {
			m = vals[i]
		}
	}
	return m
}

func containsAny(text string, keywords ...string) bool {
	for _, keyword := range keywords {
		if keywordMatched(text, keyword) {
			return true
		}
	}
	return false
}

func keywordMatched(text string, keyword string) bool {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return false
	}
	if strings.Contains(text, keyword) {
		return true
	}
	if countHanRunes(keyword) >= 4 {
		return countHanRuneHits(text, keyword) >= 3
	}
	return false
}

func keywordMatchedStrict(text string, keyword string) bool {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return false
	}
	return strings.Contains(text, keyword)
}

func countHanRuneHits(text string, pattern string) int {
	seen := make(map[rune]struct{})
	hits := 0
	for _, r := range pattern {
		if !unicode.Is(unicode.Han, r) {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		if strings.ContainsRune(text, r) {
			hits++
		}
	}
	return hits
}

func countHanRunes(s string) int {
	c := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			c++
		}
	}
	return c
}

func countChineseRunesInItems(items []OCRItem) int {
	count := 0
	for _, item := range items {
		for _, r := range item.Text {
			if unicode.Is(unicode.Han, r) {
				count++
			}
		}
	}
	return count
}

func normalizeText(text string) string {
	t := strings.ToLower(text)
	replacer := strings.NewReplacer(
		" ", "", "\t", "", "\n", "", "\r", "",
		",", "", ".", "", ":", "", ";", "", "?", "", "!", "",
		"(", "", ")", "", "[", "", "]", "", "{", "", "}", "",
		"\"", "", "'", "", "-", "", "_", "", "|", "", "/", "",
		"\u3002", "", "\uff0c", "", "\uff1a", "", "\uff1b", "", "\uff1f", "", "\uff01", "",
		"\uff08", "", "\uff09", "", "\u3010", "", "\u3011", "",
		"\u201c", "", "\u201d", "", "\u2018", "", "\u2019", "",
	)
	return replacer.Replace(t)
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		v := strings.TrimSpace(part)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func resolveWritableDir(raw string, workDir string) string {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		dir = "tmp"
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(workDir, dir)
	}
	return dir
}

func resolveProjectRoot(workDir, runnerPath string) string {
	// runnerPath points to .../subprojects/mihoyo_integrated_suite/genshin_ocr/easyocr_runner.py
	// project root is usually three levels above the runner directory.
	if strings.TrimSpace(runnerPath) != "" {
		runnerDir := filepath.Dir(runnerPath)
		root := filepath.Clean(filepath.Join(runnerDir, "..", "..", ".."))
		if st, err := os.Stat(root); err == nil && st.IsDir() {
			return root
		}
	}
	return filepath.Clean(filepath.Join(workDir, "..", ".."))
}

func resolveCredentials(flagUser, flagPass, filePath, workDir string) (Credentials, string, error) {
	user := strings.TrimSpace(flagUser)
	pass := strings.TrimSpace(flagPass)
	if user != "" || pass != "" {
		if user == "" || pass == "" {
			return Credentials{}, "", errors.New("both -username and -password are required when one is provided")
		}
		return Credentials{Username: user, Password: pass}, "flags", nil
	}

	path := strings.TrimSpace(filePath)
	if path == "" {
		return Credentials{}, "none", nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(workDir, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Credentials{}, "none", nil
		}
		return Credentials{}, "", fmt.Errorf("read credential file failed: %w", err)
	}
	var payload struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Account  string `json:"account"`
		User     string `json:"user"`
		Pass     string `json:"pass"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Credentials{}, "", fmt.Errorf("parse credential file failed: %w", err)
	}
	cred := Credentials{
		Username: strings.TrimSpace(payload.Username),
		Password: strings.TrimSpace(payload.Password),
	}
	if cred.Username == "" {
		cred.Username = strings.TrimSpace(payload.Account)
	}
	if cred.Username == "" {
		cred.Username = strings.TrimSpace(payload.User)
	}
	if cred.Password == "" {
		cred.Password = strings.TrimSpace(payload.Pass)
	}
	return cred, path, nil
}

func resolvePython(raw string, projectRoot string) (string, error) {
	if v := strings.TrimSpace(raw); v != "" && !strings.EqualFold(v, "auto") {
		return v, nil
	}
	if env := strings.TrimSpace(os.Getenv("EASYOCR_PYTHON")); env != "" {
		return env, nil
	}

	candidates := []string{
		filepath.Join(projectRoot, "subprojects", "genshin_ocr", ".venv", "Scripts", "python.exe"),
		filepath.Join(projectRoot, "subprojects", "easyocr_genshin", ".venv", "Scripts", "python.exe"),
		filepath.Join(projectRoot, ".local", "conda_envs", "easyocr_genshin", "python.exe"),
		filepath.Join(projectRoot, ".local", "conda", "python.exe"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "python", nil
}

func resolveRunner(raw string, workDir string) (string, error) {
	runner := strings.TrimSpace(raw)
	if runner == "" {
		return "", errors.New("empty runner path")
	}
	if !filepath.IsAbs(runner) {
		runner = filepath.Join(workDir, runner)
	}
	if _, err := os.Stat(runner); err != nil {
		return "", fmt.Errorf("runner script not found: %s", runner)
	}
	return runner, nil
}

func startEasyOCRWorker(cfg RunConfig) (*easyOCRWorker, error) {
	workerPath := filepath.Join(filepath.Dir(cfg.RunnerPath), "easyocr_worker.py")
	if _, err := os.Stat(workerPath); err != nil {
		return nil, fmt.Errorf("worker script not found: %s", workerPath)
	}

	args := []string{
		workerPath,
		"--langs", strings.Join(cfg.Langs, ","),
		"--detail", fmt.Sprintf("%d", cfg.Detail),
		"--paragraph", fmt.Sprintf("%t", cfg.Paragraph),
		"--gpu", fmt.Sprintf("%t", cfg.GPU),
	}
	cmd := exec.Command(cfg.PythonExe, args...)
	applyNoWindow(cmd)
	cmd.Env = append(os.Environ(),
		"PYTHONUTF8=1",
		"PYTHONIOENCODING=utf-8",
	)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("create worker stdin pipe failed: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create worker stdout pipe failed: %w", err)
	}

	w := &easyOCRWorker{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReader(stdout),
	}
	cmd.Stderr = &w.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start worker failed: %w", err)
	}
	return w, nil
}

func (w *easyOCRWorker) Run(imagePath string) (OCRResponse, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	req, err := json.Marshal(map[string]string{"image": imagePath})
	if err != nil {
		return OCRResponse{}, err
	}
	if _, err := w.stdin.Write(append(req, '\n')); err != nil {
		return OCRResponse{}, fmt.Errorf("write worker stdin failed: %w, stderr=%s", err, strings.TrimSpace(w.stderr.String()))
	}

	line, err := w.stdout.ReadString('\n')
	if err != nil {
		return OCRResponse{}, fmt.Errorf("read worker stdout failed: %w, stderr=%s", err, strings.TrimSpace(w.stderr.String()))
	}
	raw := strings.TrimSpace(line)
	if raw == "" {
		return OCRResponse{}, fmt.Errorf("worker returned empty stdout, stderr=%s", strings.TrimSpace(w.stderr.String()))
	}

	var wrappedErr struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &wrappedErr); err == nil && wrappedErr.Error != "" {
		return OCRResponse{}, fmt.Errorf("worker error: %s", wrappedErr.Error)
	}

	var resp OCRResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return OCRResponse{}, fmt.Errorf("parse worker output failed: %w, stdout=%s, stderr=%s", err, raw, strings.TrimSpace(w.stderr.String()))
	}
	return resp, nil
}

func (w *easyOCRWorker) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.stdin != nil {
		_ = w.stdin.Close()
		w.stdin = nil
	}
	if w.cmd == nil {
		return
	}
	done := make(chan error, 1)
	go func() {
		done <- w.cmd.Wait()
	}()
	select {
	case <-time.After(3 * time.Second):
		if w.cmd.Process != nil {
			_ = w.cmd.Process.Kill()
		}
		<-done
	case <-done:
	}
	w.cmd = nil
}

func runEasyOCR(pythonExe, runnerPath, imagePath string, langs []string, gpu bool, detail int, paragraph bool) (OCRResponse, error) {
	args := []string{
		runnerPath,
		"--image", imagePath,
		"--langs", strings.Join(langs, ","),
		"--detail", fmt.Sprintf("%d", detail),
		"--paragraph", fmt.Sprintf("%t", paragraph),
		"--gpu", fmt.Sprintf("%t", gpu),
	}
	cmd := exec.Command(pythonExe, args...)
	applyNoWindow(cmd)
	cmd.Env = append(os.Environ(),
		"PYTHONUTF8=1",
		"PYTHONIOENCODING=utf-8",
	)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return OCRResponse{}, fmt.Errorf("%w, stderr=%s", err, strings.TrimSpace(stderr.String()))
	}

	raw := strings.TrimSpace(stdout.String())
	if raw == "" {
		return OCRResponse{}, fmt.Errorf("easyocr returned empty stdout, stderr=%s", strings.TrimSpace(stderr.String()))
	}

	var resp OCRResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return OCRResponse{}, fmt.Errorf("parse easyocr output failed: %w, stdout=%s, stderr=%s", err, raw, strings.TrimSpace(stderr.String()))
	}
	return resp, nil
}

func savePNG(path string, img image.Image) error {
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

func selectPreprocessMode(run int) preprocessMode {
	if len(preprocessModes) == 0 {
		return preprocessMode{ID: "DEFAULT", ApplyFn: preprocessLegacyBW}
	}
	if run <= 0 {
		run = 1
	}
	idx := (run - 1) % len(preprocessModes)
	return preprocessModes[idx]
}

func preprocessLegacyBW(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := src.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			bl := int(b16 >> 8)

			maxC := r
			if g > maxC {
				maxC = g
			}
			if bl > maxC {
				maxC = bl
			}
			minC := r
			if g < minC {
				minC = g
			}
			if bl < minC {
				minC = bl
			}

			luma := (299*r + 587*g + 114*bl) / 1000
			sat := maxC - minC

			// Contrast stretch: dark background suppressed, bright text boosted.
			v := (luma - 38) * 2
			if luma >= 125 && sat <= 80 {
				v += 48
			}

			// Boost yellow/white labels and blue UI text.
			yellowBias := minInt(r, g) - bl
			if yellowBias > 22 && luma > 90 {
				v += 32
			}
			blueBias := bl - ((r + g) / 2)
			if blueBias > 25 && luma > 80 {
				v += 24
			}

			if v >= 185 {
				v = 255
			} else if v <= 45 {
				v = 0
			}

			out := uint8(clampInt(v, 0, 255))
			dst.SetRGBA(x-b.Min.X, y-b.Min.Y, color.RGBA{R: out, G: out, B: out, A: 255})
		}
	}
	return dst
}

func preprocessColorMask(src image.Image) image.Image {
	b := src.Bounds()
	w := b.Dx()
	h := b.Dy()
	mask := make([]uint8, w*h)

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := src.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			bl := int(b16 >> 8)
			hue, sat, val := rgbToHSV(r, g, bl)

			whiteLike := val >= 150 && sat <= 78
			yellowLike := hue >= 35 && hue <= 68 && sat >= 55 && val >= 70
			blueLike := hue >= 190 && hue <= 255 && sat >= 65 && val >= 70
			highLight := val >= 220 && sat <= 140
			if whiteLike || yellowLike || blueLike || highLight {
				mask[(y-b.Min.Y)*w+(x-b.Min.X)] = 1
			}
		}
	}

	mask = dilateMask(mask, w, h, 1)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		rowOffset := y * w
		for x := 0; x < w; x++ {
			if mask[rowOffset+x] != 0 {
				dst.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				dst.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	return dst
}

func preprocessSoftGray(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := src.At(x, y).RGBA()
			r := int(r16 >> 8)
			g := int(g16 >> 8)
			bl := int(b16 >> 8)

			maxC := r
			if g > maxC {
				maxC = g
			}
			if bl > maxC {
				maxC = bl
			}
			luma := (299*r + 587*g + 114*bl) / 1000
			v := (luma*3 + maxC*2) / 5
			if maxC >= 180 && luma >= 105 {
				v += 28
			}
			v = clampInt((v-24)*2, 0, 255)
			if v >= 210 {
				v = 255
			} else if v <= 35 {
				v = 0
			}

			out := uint8(v)
			dst.SetRGBA(x-b.Min.X, y-b.Min.Y, color.RGBA{R: out, G: out, B: out, A: 255})
		}
	}
	return dst
}

func preprocessOriginalColor(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, src.At(x, y))
		}
	}
	return dst
}

func dilateMask(src []uint8, w, h, radius int) []uint8 {
	if radius <= 0 {
		out := make([]uint8, len(src))
		copy(out, src)
		return out
	}
	dst := make([]uint8, len(src))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			hit := false
			for dy := -radius; dy <= radius && !hit; dy++ {
				yy := y + dy
				if yy < 0 || yy >= h {
					continue
				}
				base := yy * w
				for dx := -radius; dx <= radius; dx++ {
					xx := x + dx
					if xx < 0 || xx >= w {
						continue
					}
					if src[base+xx] != 0 {
						hit = true
						break
					}
				}
			}
			if hit {
				dst[y*w+x] = 1
			}
		}
	}
	return dst
}

func rgbToHSV(r, g, b int) (int, int, int) {
	rf := float64(r) / 255.0
	gf := float64(g) / 255.0
	bf := float64(b) / 255.0
	maxV := math.Max(rf, math.Max(gf, bf))
	minV := math.Min(rf, math.Min(gf, bf))
	delta := maxV - minV

	h := 0.0
	if delta > 0 {
		switch maxV {
		case rf:
			h = 60 * math.Mod((gf-bf)/delta, 6)
		case gf:
			h = 60 * (((bf - rf) / delta) + 2)
		default:
			h = 60 * (((rf - gf) / delta) + 4)
		}
	}
	if h < 0 {
		h += 360
	}

	s := 0.0
	if maxV > 0 {
		s = delta / maxV
	}

	return int(math.Round(h)), int(math.Round(s * 255)), int(math.Round(maxV * 255))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"easyocr_genshin/internal/capture"
)

type OCRItem struct {
	Text       string   `json:"text"`
	Confidence float64  `json:"confidence"`
	BBox       [][2]int `json:"bbox"`
	Raw        any      `json:"raw"`
	Extra      struct{} `json:"-"`
}

type OCRResponse struct {
	Engine    string    `json:"engine"`
	Langs     []string  `json:"langs"`
	Detail    int       `json:"detail"`
	Paragraph bool      `json:"paragraph"`
	Items     []OCRItem `json:"items"`
}

type FilterConfig struct {
	MinConfidence   float64
	IncludeKeywords []string
	ExcludeKeywords []string
	CaseSensitive   bool
}

type AppConfig struct {
	ProcessNames    []string
	Langs           []string
	PythonExe       string
	RunnerPath      string
	GPU             bool
	Detail          int
	Paragraph       bool
	SaveDebug       bool
	DebugDir        string
	PrintJSON       bool
	Loop            bool
	Interval        time.Duration
	MaxRuns         int
	ContinueOnError bool
	QuietEmpty      bool
	OCRTimeout      time.Duration
	WorkDir         string
	Filter          FilterConfig
}

type OutputPayload struct {
	Timestamp    string    `json:"timestamp"`
	Run          int       `json:"run"`
	Engine       string    `json:"engine"`
	Langs        []string  `json:"langs"`
	Detail       int       `json:"detail"`
	Paragraph    bool      `json:"paragraph"`
	TotalItems   int       `json:"total_items"`
	MatchedItems int       `json:"matched_items"`
	Items        []OCRItem `json:"items"`
	TextLines    []string  `json:"text_lines"`
}

func main() {
	processNamesRaw := flag.String("process-names", "YuanShen.exe,GenshinImpact.exe", "Comma separated target process names")
	langsRaw := flag.String("langs", "ch_sim,en", "Comma separated EasyOCR language list")
	pythonRaw := flag.String("python", "auto", "Python executable path, or auto")
	runnerRaw := flag.String("runner", "easyocr_runner.py", "Path to easyocr runner script")
	gpu := flag.Bool("gpu", false, "Enable EasyOCR GPU mode")
	detail := flag.Int("detail", 1, "EasyOCR detail parameter (0 or 1)")
	paragraph := flag.Bool("paragraph", false, "EasyOCR paragraph mode")
	saveDebug := flag.Bool("save-debug", true, "Save captured frame for debugging")
	debugDir := flag.String("debug-dir", "debug", "Debug image output directory")
	printJSON := flag.Bool("json", false, "Print full JSON response")
	loop := flag.Bool("loop", false, "Run continuously")
	interval := flag.Duration("interval", 2*time.Second, "Loop interval, e.g. 500ms, 2s")
	maxRuns := flag.Int("max-runs", 0, "Maximum runs in loop mode (0 means unlimited)")
	continueOnError := flag.Bool("continue-on-error", true, "In loop mode continue after an OCR error")
	quietEmpty := flag.Bool("quiet-empty", false, "Do not print non-JSON output when no matched text")
	ocrTimeout := flag.Duration("ocr-timeout", 120*time.Second, "Timeout for a single EasyOCR invocation, e.g. 30s, 2m")
	minConfidence := flag.Float64("min-confidence", 0, "Minimum confidence threshold (only applied when detail=1)")
	includeKeywordsRaw := flag.String("include-keywords", "", "Comma separated keywords; keep matched items")
	excludeKeywordsRaw := flag.String("exclude-keywords", "", "Comma separated keywords; drop matched items")
	caseSensitive := flag.Bool("case-sensitive", false, "Keyword matching is case-sensitive")
	flag.Parse()

	if *detail != 0 && *detail != 1 {
		log.Fatalf("invalid -detail: %d (expected 0 or 1)", *detail)
	}
	if *interval <= 0 {
		log.Fatalf("invalid -interval: %s (expected > 0)", interval.String())
	}
	if *maxRuns < 0 {
		log.Fatalf("invalid -max-runs: %d (expected >= 0)", *maxRuns)
	}
	if *minConfidence < 0 || *minConfidence > 1 {
		log.Fatalf("invalid -min-confidence: %v (expected in [0,1])", *minConfidence)
	}
	if *ocrTimeout <= 0 {
		log.Fatalf("invalid -ocr-timeout: %s (expected > 0)", ocrTimeout.String())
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

	projectRoot := filepath.Clean(filepath.Join(workDir, "..", ".."))
	pythonExe, err := resolvePython(*pythonRaw, projectRoot)
	if err != nil {
		log.Fatalf("resolve python failed: %v", err)
	}

	runnerPath, err := resolveRunner(*runnerRaw, workDir)
	if err != nil {
		log.Fatalf("resolve runner failed: %v", err)
	}

	cfg := AppConfig{
		ProcessNames:    processNames,
		Langs:           langs,
		PythonExe:       pythonExe,
		RunnerPath:      runnerPath,
		GPU:             *gpu,
		Detail:          *detail,
		Paragraph:       *paragraph,
		SaveDebug:       *saveDebug,
		DebugDir:        *debugDir,
		PrintJSON:       *printJSON,
		Loop:            *loop,
		Interval:        *interval,
		MaxRuns:         *maxRuns,
		ContinueOnError: *continueOnError,
		QuietEmpty:      *quietEmpty,
		OCRTimeout:      *ocrTimeout,
		WorkDir:         workDir,
		Filter: FilterConfig{
			MinConfidence:   *minConfidence,
			IncludeKeywords: splitCSV(*includeKeywordsRaw),
			ExcludeKeywords: splitCSV(*excludeKeywordsRaw),
			CaseSensitive:   *caseSensitive,
		},
	}

	if cfg.Loop {
		runLoop(cfg)
		return
	}

	resp, filteredItems, lines, err := runOnce(cfg, 1)
	if err != nil {
		log.Fatalf("easyocr failed: %v", err)
	}
	if err := emitOutput(cfg, 1, resp, filteredItems, lines); err != nil {
		log.Fatalf("emit output failed: %v", err)
	}
}

func runLoop(cfg AppConfig) {
	for run := 1; ; run++ {
		resp, filteredItems, lines, err := runOnce(cfg, run)
		if err != nil {
			log.Printf("run=%d failed: %v", run, err)
			if !cfg.ContinueOnError {
				log.Fatalf("loop stopped on error at run=%d", run)
			}
		} else {
			if emitErr := emitOutput(cfg, run, resp, filteredItems, lines); emitErr != nil {
				log.Fatalf("emit output failed: %v", emitErr)
			}
		}

		if cfg.MaxRuns > 0 && run >= cfg.MaxRuns {
			return
		}
		time.Sleep(cfg.Interval)
	}
}

func runOnce(cfg AppConfig, run int) (OCRResponse, []OCRItem, []string, error) {
	win, err := capture.FindWindowByProcessNames(cfg.ProcessNames)
	if err != nil {
		return OCRResponse{}, nil, nil, fmt.Errorf("find target window failed: %w", err)
	}
	log.Printf("run=%d target pid=%d process=%s title=%q bounds=%v", run, win.PID, win.ProcessName, win.Title, win.Bounds)

	img, err := capture.CaptureWindow(win)
	if err != nil {
		return OCRResponse{}, nil, nil, fmt.Errorf("capture window failed: %w", err)
	}

	if cfg.SaveDebug {
		filename := "frame0.png"
		if cfg.Loop {
			filename = fmt.Sprintf("frame_%06d.png", run)
		}
		framePath := filepath.Join(cfg.WorkDir, cfg.DebugDir, filename)
		if saveErr := savePNG(framePath, img); saveErr != nil {
			log.Printf("warn: save debug frame failed: %v", saveErr)
		}
	}

	tmpRoot, err := resolveTempRoot()
	if err != nil {
		return OCRResponse{}, nil, nil, fmt.Errorf("resolve temp root failed: %w", err)
	}
	tmpFile, err := os.CreateTemp(tmpRoot, "easyocr_genshin_*.png")
	if err != nil {
		return OCRResponse{}, nil, nil, fmt.Errorf("create temp image failed: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := savePNG(tmpPath, img); err != nil {
		return OCRResponse{}, nil, nil, fmt.Errorf("write temp image failed: %w", err)
	}

	resp, err := runEasyOCR(cfg.PythonExe, cfg.RunnerPath, tmpPath, cfg.Langs, cfg.GPU, cfg.Detail, cfg.Paragraph, cfg.OCRTimeout)
	if err != nil {
		return OCRResponse{}, nil, nil, fmt.Errorf("easyocr invoke failed: %w", err)
	}

	filteredItems, lines := filterOCRItems(resp, cfg.Filter)
	return resp, filteredItems, lines, nil
}

func emitOutput(cfg AppConfig, run int, resp OCRResponse, filteredItems []OCRItem, lines []string) error {
	if cfg.PrintJSON {
		payload := OutputPayload{
			Timestamp:    time.Now().Format(time.RFC3339),
			Run:          run,
			Engine:       resp.Engine,
			Langs:        resp.Langs,
			Detail:       resp.Detail,
			Paragraph:    resp.Paragraph,
			TotalItems:   len(resp.Items),
			MatchedItems: len(filteredItems),
			Items:        filteredItems,
			TextLines:    lines,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil
	}

	if cfg.Loop {
		if len(lines) == 0 {
			if !cfg.QuietEmpty {
				fmt.Printf("[%s run=%d] (no matched text)\n", time.Now().Format(time.RFC3339), run)
			}
			return nil
		}
		fmt.Printf("[%s run=%d]\n%s\n", time.Now().Format(time.RFC3339), run, strings.Join(lines, "\n"))
		return nil
	}

	if len(lines) == 0 {
		if !cfg.QuietEmpty {
			fmt.Println("")
		}
		return nil
	}
	fmt.Println(strings.Join(lines, "\n"))
	return nil
}

func filterOCRItems(resp OCRResponse, filter FilterConfig) ([]OCRItem, []string) {
	filteredItems := make([]OCRItem, 0, len(resp.Items))
	lines := make([]string, 0, len(resp.Items))

	for _, item := range resp.Items {
		text := strings.TrimSpace(item.Text)
		if text == "" {
			continue
		}
		if resp.Detail == 1 && filter.MinConfidence > 0 && item.Confidence < filter.MinConfidence {
			continue
		}
		if len(filter.IncludeKeywords) > 0 && !containsAny(text, filter.IncludeKeywords, filter.CaseSensitive) {
			continue
		}
		if len(filter.ExcludeKeywords) > 0 && containsAny(text, filter.ExcludeKeywords, filter.CaseSensitive) {
			continue
		}

		filteredItems = append(filteredItems, item)
		lines = append(lines, text)
	}
	return filteredItems, lines
}

func containsAny(text string, keywords []string, caseSensitive bool) bool {
	if len(keywords) == 0 {
		return false
	}
	source := text
	if !caseSensitive {
		source = strings.ToLower(source)
	}
	for _, keyword := range keywords {
		k := strings.TrimSpace(keyword)
		if k == "" {
			continue
		}
		if !caseSensitive {
			k = strings.ToLower(k)
		}
		if strings.Contains(source, k) {
			return true
		}
	}
	return false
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

func resolvePython(raw string, projectRoot string) (string, error) {
	if v := strings.TrimSpace(raw); v != "" && !strings.EqualFold(v, "auto") {
		p, err := resolvePythonCandidate(v)
		if err != nil {
			return "", fmt.Errorf("invalid -python value: %w", err)
		}
		return p, nil
	}
	if env := strings.TrimSpace(os.Getenv("EASYOCR_PYTHON")); env != "" {
		p, err := resolvePythonCandidate(env)
		if err == nil {
			return p, nil
		}
	}
	if v := strings.TrimSpace(os.Getenv("CONDA_PREFIX")); v != "" {
		p := filepath.Join(v, "python.exe")
		if resolved, err := resolvePythonCandidate(p); err == nil {
			return resolved, nil
		}
	}
	if v := strings.TrimSpace(os.Getenv("PYTHONHOME")); v != "" {
		p := filepath.Join(v, "python.exe")
		if resolved, err := resolvePythonCandidate(p); err == nil {
			return resolved, nil
		}
	}

	localVenv := filepath.Join(projectRoot, "subprojects", "easyocr_genshin", ".venv", "Scripts", "python.exe")
	if resolved, err := resolvePythonCandidate(localVenv); err == nil {
		return resolved, nil
	}
	sharedVenv := filepath.Join(os.Getenv("GOPATH"), "python_envs", "easyocr_genshin_venv", "Scripts", "python.exe")
	if resolved, err := resolvePythonCandidate(sharedVenv); err == nil {
		return resolved, nil
	}

	for _, name := range []string{"python", "python3"} {
		p, err := exec.LookPath(name)
		if err != nil || strings.TrimSpace(p) == "" {
			continue
		}
		if resolved, err := resolvePythonCandidate(p); err == nil {
			return resolved, nil
		}
	}

	return "", errors.New("no non-C python executable available (set -python or EASYOCR_PYTHON to a non-C path)")
}

func resolvePythonCandidate(candidate string) (string, error) {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return "", errors.New("empty python path")
	}

	if filepath.IsAbs(candidate) {
		abs := filepath.Clean(candidate)
		if isCDrivePath(abs) {
			return "", fmt.Errorf("path points to C drive (blocked): %s", abs)
		}
		if _, err := os.Stat(abs); err != nil {
			return "", fmt.Errorf("python not found: %s", abs)
		}
		return abs, nil
	}

	if strings.ContainsAny(candidate, `\/`) {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			return "", err
		}
		if isCDrivePath(abs) {
			return "", fmt.Errorf("path points to C drive (blocked): %s", abs)
		}
		if _, err := os.Stat(abs); err != nil {
			return "", fmt.Errorf("python not found: %s", abs)
		}
		return abs, nil
	}

	resolved, err := exec.LookPath(candidate)
	if err != nil {
		return "", err
	}
	resolved = strings.TrimSpace(resolved)
	if resolved == "" {
		return "", errors.New("python lookup returned empty path")
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", err
	}
	if isCDrivePath(abs) {
		return "", fmt.Errorf("path points to C drive (blocked): %s", abs)
	}
	if _, err := os.Stat(abs); err != nil {
		return "", err
	}
	return abs, nil
}

func resolveTempRoot() (string, error) {
	candidates := []string{
		strings.TrimSpace(os.Getenv("EASYOCR_TMP_DIR")),
		strings.TrimSpace(os.Getenv("TMPDIR")),
		strings.TrimSpace(os.Getenv("TMP")),
		strings.TrimSpace(os.Getenv("TEMP")),
	}

	if v := strings.TrimSpace(os.Getenv("CONDA_PREFIX")); v != "" {
		candidates = append(candidates, filepath.Join(v, "tmp"))
	}
	if v := strings.TrimSpace(os.Getenv("GOPATH")); v != "" {
		candidates = append(candidates, filepath.Join(v, "tmp"))
	}
	if v := strings.TrimSpace(os.Getenv("NPM_CONFIG_PREFIX")); v != "" {
		candidates = append(candidates, filepath.Join(v, "tmp"))
	}

	for _, c := range candidates {
		if c == "" {
			continue
		}
		abs, err := filepath.Abs(c)
		if err != nil || isCDrivePath(abs) {
			continue
		}
		target := filepath.Join(abs, "easyocr_genshin")
		if err := os.MkdirAll(target, 0o755); err == nil {
			return target, nil
		}
	}
	return "", errors.New("no non-C temp directory available (set EASYOCR_TMP_DIR or TMP/TEMP)")
}

func isCDrivePath(p string) bool {
	p = strings.TrimSpace(strings.ReplaceAll(p, "/", `\`))
	return len(p) >= 2 && (p[0] == 'C' || p[0] == 'c') && p[1] == ':'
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

func runEasyOCR(pythonExe, runnerPath, imagePath string, langs []string, gpu bool, detail int, paragraph bool, timeout time.Duration) (OCRResponse, error) {
	args := []string{
		runnerPath,
		"--image", imagePath,
		"--langs", strings.Join(langs, ","),
		"--detail", fmt.Sprintf("%d", detail),
		"--paragraph", fmt.Sprintf("%t", paragraph),
		"--gpu", fmt.Sprintf("%t", gpu),
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, pythonExe, args...)
	cmd.Env = append(os.Environ(),
		"PYTHONUTF8=1",
		"PYTHONIOENCODING=utf-8",
	)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		errOut := strings.TrimSpace(stderr.String())
		stdOut := strings.TrimSpace(stdout.String())
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return OCRResponse{}, fmt.Errorf("easyocr timeout after %s, stderr=%s, stdout=%s", timeout, errOut, stdOut)
		}
		return OCRResponse{}, fmt.Errorf("%w, stderr=%s, stdout=%s", err, errOut, stdOut)
	}

	raw := strings.TrimSpace(stdout.String())
	if raw == "" {
		errOut := strings.TrimSpace(stderr.String())
		return OCRResponse{}, fmt.Errorf("easyocr returned empty stdout, stderr=%s", errOut)
	}
	var resp OCRResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		errOut := strings.TrimSpace(stderr.String())
		return OCRResponse{}, fmt.Errorf("parse easyocr output failed: %w, stderr=%s", err, errOut)
	}
	return resp, nil
}

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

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
	MaxRuns         int
	ContinueOnError bool
	Auto            bool
	TestMode        bool
	StopOnSuccess   bool
	Credentials     Credentials
}

type ScreenDecision struct {
	Interface    string   `json:"interface"`
	Score        int      `json:"score"`
	SuccessScore int      `json:"success_score"`
	LoginScore   int      `json:"login_score"`
	ConsentScore int      `json:"consent_score"`
	Evidence     []string `json:"evidence"`
	Texts        []string `json:"texts"`
}

type RunOutput struct {
	Timestamp    string         `json:"timestamp"`
	Run          int            `json:"run"`
	Process      string         `json:"process"`
	Decision     ScreenDecision `json:"decision"`
	Skip         bool           `json:"skip,omitempty"`
	SkipReason   string         `json:"skip_reason,omitempty"`
	ChineseChars int            `json:"chinese_chars,omitempty"`
	Action       string         `json:"action,omitempty"`
	Stop         bool           `json:"stop,omitempty"`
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
	minConfidence := flag.Float64("min-confidence", 0.35, "Minimum confidence for OCR item filter in detail=1 mode")
	printJSON := flag.Bool("json", false, "Print JSON output")
	printText := flag.Bool("print-text", true, "Print filtered OCR text lines")
	loop := flag.Bool("loop", false, "Run continuously")
	interval := flag.Duration("interval", 2*time.Second, "Loop interval, e.g. 500ms, 2s")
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
	projectRoot := filepath.Clean(filepath.Join(workDir, "..", ".."))

	pythonExe, err := resolvePython(*pythonRaw, projectRoot)
	if err != nil {
		log.Fatalf("resolve python failed: %v", err)
	}
	runnerPath, err := resolveRunner(*runnerRaw, workDir)
	if err != nil {
		log.Fatalf("resolve runner failed: %v", err)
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
			_ = savePNG(filepath.Join(cfg.DebugDir, name), img)
		}
	}

	tmp, err := os.CreateTemp("", "genshin_easyocr_*.png")
	if err != nil {
		return RunOutput{}, fmt.Errorf("create temp image failed: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	if err := savePNG(tmpPath, img); err != nil {
		return RunOutput{}, fmt.Errorf("write temp image failed: %w", err)
	}

	var resp OCRResponse
	if worker != nil {
		resp, err = worker.Run(tmpPath)
		if err != nil {
			return RunOutput{}, fmt.Errorf("easyocr(worker) failed: %w", err)
		}
	} else {
		resp, err = runEasyOCR(cfg.PythonExe, cfg.RunnerPath, tmpPath, cfg.Langs, cfg.GPU, cfg.Detail, cfg.Paragraph)
		if err != nil {
			return RunOutput{}, fmt.Errorf("easyocr failed: %w", err)
		}
	}

	hanCount := countChineseRunesInItems(resp.Items)
	filtered := filterOCRItems(resp.Items, cfg.Detail, cfg.MinConfidence)
	if hanCount == 0 || hanCount > 80 {
		return RunOutput{
			Timestamp:    time.Now().Format(time.RFC3339),
			Run:          run,
			Process:      win.ProcessName,
			Skip:         true,
			SkipReason:   "same-frame chinese char count out of range",
			ChineseChars: hanCount,
		}, nil
	}
	decision := classifyScreen(filtered)
	action, stop, actErr := handleAutoActions(cfg, state, win, filtered, decision)
	if actErr != nil {
		log.Printf("run=%d automation failed: %v", run, actErr)
	}

	return RunOutput{
		Timestamp:    time.Now().Format(time.RFC3339),
		Run:          run,
		Process:      win.ProcessName,
		Decision:     decision,
		ChineseChars: hanCount,
		Action:       action,
		Stop:         stop,
	}, nil
}

func printOutput(cfg RunConfig, output RunOutput) {
	if output.Skip {
		log.Printf("run=%d skipped: %s (chinese_chars=%d)", output.Run, output.SkipReason, output.ChineseChars)
		return
	}
	if cfg.JSON {
		if output.Action != "" {
			log.Printf("run=%d interface=%s action=%s (score=%d, chinese_chars=%d)", output.Run, output.Decision.Interface, output.Action, output.Decision.Score, output.ChineseChars)
		} else {
			log.Printf("run=%d interface=%s (score=%d, chinese_chars=%d)", output.Run, output.Decision.Interface, output.Decision.Score, output.ChineseChars)
		}
		raw, err := json.Marshal(output)
		if err != nil {
			log.Printf("marshal output failed: %v", err)
			return
		}
		fmt.Println(string(raw))
		return
	}

	fmt.Printf("[%s run=%d] interface=%s (score=%d, success=%d, login=%d, consent=%d)\n",
		output.Timestamp,
		output.Run,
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
	evidence := make([]string, 0, 8)

	successScore := 0
	has12Plus := strings.Contains(norm, "12+") || strings.Contains(norm, "12")
	hasClickEnter := keywordMatched(norm, "点击进入")
	if hasClickEnter {
		if strings.Contains(norm, "点击进入") {
			evidence = append(evidence, "命中: 点击进入")
		} else {
			evidence = append(evidence, "命中: 点击进入(四字词3/4命中)")
		}
	}
	if has12Plus {
		evidence = append(evidence, "命中: 12+")
	}
	if has12Plus && hasClickEnter {
		successScore = 2
	} else if hasClickEnter && !has12Plus {
		evidence = append(evidence, "忽略登录成功: 缺少 12+")
	} else if has12Plus && !hasClickEnter {
		evidence = append(evidence, "忽略登录成功: 缺少 点击进入")
	}
	successAll := has12Plus && hasClickEnter

	loginScore := 0
	hasPhoneAccount := containsAny(norm, "手机号", "手机", "账号", "邮箱")
	hasInputPassword := keywordMatched(norm, "输入密码")
	hasForgotPassword := containsAny(norm, "忘记密码", "找回密码")
	hasTapTap := keywordMatched(norm, "taptap")
	hasEnterGame := containsAny(norm, "进入游戏", "开始游戏")
	loginScore = boolToInt(hasPhoneAccount) + boolToInt(hasInputPassword) + boolToInt(hasForgotPassword) + boolToInt(hasTapTap) + boolToInt(hasEnterGame)
	if hasPhoneAccount {
		evidence = append(evidence, "命中: 手机号/账号")
	}
	if hasInputPassword {
		if strings.Contains(norm, "输入密码") {
			evidence = append(evidence, "命中: 输入密码")
		} else {
			evidence = append(evidence, "命中: 输入密码(四字词3/4命中)")
		}
	}
	if hasForgotPassword {
		evidence = append(evidence, "命中: 忘记密码")
	}
	if hasTapTap {
		evidence = append(evidence, "命中: TapTap")
	}
	if hasEnterGame {
		evidence = append(evidence, "命中: 进入游戏")
	}
	loginAll := hasPhoneAccount && hasInputPassword && hasForgotPassword && hasTapTap && hasEnterGame
	if !loginAll {
		missing := make([]string, 0, 5)
		if !hasPhoneAccount {
			missing = append(missing, "手机号/账号")
		}
		if !hasInputPassword {
			missing = append(missing, "输入密码")
		}
		if !hasForgotPassword {
			missing = append(missing, "忘记密码")
		}
		if !hasTapTap {
			missing = append(missing, "TapTap")
		}
		if !hasEnterGame {
			missing = append(missing, "进入游戏")
		}
		evidence = append(evidence, "忽略登录界面: 缺少 "+strings.Join(missing, ", "))
	}

	consentScore := 0
	hasCareful := keywordMatched(norm, "仔细")
	hasText := keywordMatched(norm, "文本")
	hasAskAgree := keywordMatched(norm, "是否同意")
	hasDisagree := keywordMatched(norm, "不同意")
	hasAgree := keywordMatched(norm, "同意")
	consentScore = boolToInt(hasCareful) + boolToInt(hasText) + boolToInt(hasAskAgree) + boolToInt(hasDisagree) + boolToInt(hasAgree)
	if hasCareful {
		evidence = append(evidence, "命中: 仔细")
	}
	if hasText {
		evidence = append(evidence, "命中: 文本")
	}
	if hasAskAgree {
		if strings.Contains(norm, "是否同意") {
			evidence = append(evidence, "命中: 是否同意")
		} else {
			evidence = append(evidence, "命中: 是否同意(四字词3/4命中)")
		}
	}
	if hasDisagree {
		evidence = append(evidence, "命中: 不同意")
	}
	if hasAgree {
		evidence = append(evidence, "命中: 同意")
	}
	// 同意界面允许出现其他词，核心关键词命中即可；"不同意"作为增强词不再是硬条件。
	consentAll := hasCareful && hasText && hasAskAgree && hasAgree
	if !consentAll {
		missing := make([]string, 0, 5)
		if !hasCareful {
			missing = append(missing, "仔细")
		}
		if !hasText {
			missing = append(missing, "文本")
		}
		if !hasAskAgree {
			missing = append(missing, "是否同意")
		}
		if !hasAgree {
			missing = append(missing, "同意")
		}
		evidence = append(evidence, "忽略同意界面: 缺少 "+strings.Join(missing, ", "))
	} else if !hasDisagree {
		evidence = append(evidence, "同意界面增强词缺失: 不同意")
	}

	decision := ScreenDecision{
		Interface:    "未知界面",
		Score:        0,
		SuccessScore: successScore,
		LoginScore:   loginScore,
		ConsentScore: consentScore,
		Evidence:     evidence,
		Texts:        texts,
	}

	matched := make([]string, 0, 3)
	if successAll {
		matched = append(matched, "登录成功界面")
	}
	if loginAll {
		matched = append(matched, "登录界面")
	}
	if consentAll {
		matched = append(matched, "同意界面")
	}

	if len(matched) == 1 {
		decision.Interface = matched[0]
		switch matched[0] {
		case "登录成功界面":
			decision.Score = successScore
		case "登录界面":
			decision.Score = loginScore
		case "同意界面":
			decision.Score = consentScore
		}
		return decision
	}

	maxScore := successScore
	if loginScore > maxScore {
		maxScore = loginScore
	}
	if consentScore > maxScore {
		maxScore = consentScore
	}
	decision.Score = maxScore
	if len(matched) > 1 {
		evidence = append(evidence, "冲突: 多个界面同时满足全量关键词 -> "+strings.Join(matched, ", "))
		decision.Evidence = evidence
	}
	return decision
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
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
	if utf8.RuneCountInString(keyword) == 4 {
		return countRuneHits(text, keyword) >= 3
	}
	return false
}

func countRuneHits(text string, pattern string) int {
	seen := make(map[rune]struct{})
	hits := 0
	for _, r := range pattern {
		if r == ' ' {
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
		",", "", "，", "", ".", "", "。", "",
		":", "", "：", "", ";", "", "；", "",
		"?", "", "？", "", "!", "", "！", "",
		"(", "", ")", "", "（", "", "）", "",
		"[", "", "]", "", "【", "", "】", "",
		"\"", "", "'", "", "“", "", "”", "", "‘", "", "’", "",
		"-", "", "_", "", "|", "", "路", "",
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

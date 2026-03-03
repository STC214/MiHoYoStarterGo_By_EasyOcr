package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type OCRStartOptions struct {
	Username       string
	Password       string
	CredentialFile string
	IntervalMS     int
	TestMode       bool
	GameID         string
	ProcessNames   []string
}

type OCRFlowStatus struct {
	Running            bool   `json:"running"`
	PID                int    `json:"pid"`
	StartedAt          string `json:"started_at,omitempty"`
	LastInterface      string `json:"last_interface,omitempty"`
	LastAction         string `json:"last_action,omitempty"`
	LastError          string `json:"last_error,omitempty"`
	LastOutputAt       string `json:"last_output_at,omitempty"`
	LastPreprocessMode string `json:"last_preprocess_mode,omitempty"`
}

type ocrBridge struct {
	mu                 sync.Mutex
	ctx                context.Context
	cmd                *exec.Cmd
	logs               []string
	maxLogs            int
	startedAt          time.Time
	lastInterface      string
	lastAction         string
	lastError          string
	lastOutputAt       time.Time
	lastPreprocessMode string
}

func newOCRBridge(maxLogs int) *ocrBridge {
	if maxLogs <= 0 {
		maxLogs = 200
	}
	return &ocrBridge{
		maxLogs: maxLogs,
		logs:    make([]string, 0, maxLogs),
	}
}

func (b *ocrBridge) setContext(ctx context.Context) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ctx = ctx
}

func (b *ocrBridge) Start(opts OCRStartOptions) error {
	b.mu.Lock()
	if b.cmd != nil && b.cmd.Process != nil {
		b.mu.Unlock()
		return errors.New("ocr flow already running")
	}
	b.lastError = ""
	b.lastInterface = ""
	b.lastAction = ""
	b.lastPreprocessMode = ""
	b.startedAt = time.Now()
	b.logs = b.logs[:0]
	b.mu.Unlock()

	exePath, err := findOCRExecutable()
	if err != nil {
		b.setLastError(err.Error())
		return err
	}

	interval := opts.IntervalMS
	if interval <= 0 {
		interval = 1000
	}

	exeDir := filepath.Dir(exePath)
	runnerPath, err := resolveRunnerPath(exeDir)
	if err != nil {
		b.setLastError(err.Error())
		return err
	}
	pythonPath := resolveBundledPythonPath(exeDir)

	credentialFile := strings.TrimSpace(opts.CredentialFile)
	if credentialFile == "" {
		credentialFile = "credentials.json"
	}
	if !filepath.IsAbs(credentialFile) {
		n := filepath.Clean(strings.TrimSpace(credentialFile))
		n = strings.TrimPrefix(n, ".\\")
		n = strings.TrimPrefix(n, "./")
		n = strings.TrimPrefix(n, "genshin_ocr\\")
		n = strings.TrimPrefix(n, "genshin_ocr/")
		credentialFile = filepath.Join(exeDir, n)
	}
	gameID := normalizeOCRGameID(opts.GameID)
	processNames := normalizeProcessNames(opts.ProcessNames)
	if len(processNames) == 0 {
		processNames = defaultProcessNamesByGameID(gameID)
	}

	args := []string{
		"-loop",
		"-interval", fmt.Sprintf("%dms", interval),
		"-json",
		"-auto=true",
		fmt.Sprintf("-test-mode=%t", opts.TestMode),
		"-stop-on-success=true",
		"-runner", runnerPath,
		"-credential-file", credentialFile,
		"-game-id", gameID,
		"-process-names", strings.Join(processNames, ","),
	}
	if pythonPath != "" {
		args = append(args, "-python", pythonPath)
	}

	if strings.TrimSpace(opts.Username) != "" {
		args = append(args, "-username", strings.TrimSpace(opts.Username))
	}
	if strings.TrimSpace(opts.Password) != "" {
		args = append(args, "-password", strings.TrimSpace(opts.Password))
	}

	cmd := exec.Command(exePath, args...)
	cmd.Dir = exeDir
	if pythonPath != "" {
		cmd.Env = append(os.Environ(), "EASYOCR_PYTHON="+pythonPath)
	}
	applyNoWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		b.setLastError(err.Error())
		return fmt.Errorf("open stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		b.setLastError(err.Error())
		return fmt.Errorf("open stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		b.setLastError(err.Error())
		return fmt.Errorf("start ocr process: %w", err)
	}

	b.mu.Lock()
	b.cmd = cmd
	b.mu.Unlock()
	b.appendLog(fmt.Sprintf("[bridge] started: %s %s", exePath, strings.Join(args, " ")))

	go b.readPipe(stdout, false)
	go b.readPipe(stderr, true)
	go b.waitProcess(cmd)

	return nil
}

func (b *ocrBridge) Stop() error {
	b.mu.Lock()
	cmd := b.cmd
	b.mu.Unlock()

	if cmd == nil || cmd.Process == nil {
		return errors.New("ocr flow not running")
	}

	if err := cmd.Process.Kill(); err != nil {
		b.setLastError(err.Error())
		return err
	}
	return nil
}

func (b *ocrBridge) Status() OCRFlowStatus {
	b.mu.Lock()
	defer b.mu.Unlock()

	pid := 0
	running := false
	if b.cmd != nil && b.cmd.Process != nil {
		pid = b.cmd.Process.Pid
		running = true
	}

	status := OCRFlowStatus{
		Running:            running,
		PID:                pid,
		LastInterface:      b.lastInterface,
		LastAction:         b.lastAction,
		LastError:          b.lastError,
		LastPreprocessMode: b.lastPreprocessMode,
	}

	if !b.startedAt.IsZero() {
		status.StartedAt = b.startedAt.Format(time.RFC3339)
	}
	if !b.lastOutputAt.IsZero() {
		status.LastOutputAt = b.lastOutputAt.Format(time.RFC3339)
	}
	return status
}

func (b *ocrBridge) RecentLogs(limit int) []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	if limit <= 0 || limit >= len(b.logs) {
		out := make([]string, len(b.logs))
		copy(out, b.logs)
		return out
	}
	start := len(b.logs) - limit
	out := make([]string, limit)
	copy(out, b.logs[start:])
	return out
}

func (b *ocrBridge) waitProcess(cmd *exec.Cmd) {
	err := cmd.Wait()
	msg := "[bridge] process exited normally"
	if err != nil {
		msg = fmt.Sprintf("[bridge] process exited: %v", err)
		b.setLastError(err.Error())
	}
	b.appendLog(msg)

	b.mu.Lock()
	if b.cmd == cmd {
		b.cmd = nil
	}
	ctx := b.ctx
	b.mu.Unlock()

	if ctx != nil {
		runtime.EventsEmit(ctx, "genshin_ocr_exit", msg)
	}
}

func (b *ocrBridge) readPipe(r io.Reader, isErr bool) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		prefix := "[ocr]"
		if isErr {
			prefix = "[ocr-stderr]"
		}
		out := prefix + " " + line
		b.appendLog(out)
		b.consumeLine(line)
	}
	if err := scanner.Err(); err != nil {
		b.setLastError(err.Error())
		b.appendLog(fmt.Sprintf("[bridge] read pipe error: %v", err))
	}
}

func (b *ocrBridge) consumeLine(line string) {
	type payload struct {
		Decision struct {
			Interface string `json:"interface"`
		} `json:"decision"`
		Action         string `json:"action"`
		PreprocessMode string `json:"preprocess_mode"`
	}

	parsed := payload{}
	if err := json.Unmarshal([]byte(line), &parsed); err == nil {
		b.mu.Lock()
		if strings.TrimSpace(parsed.Decision.Interface) != "" {
			b.lastInterface = strings.TrimSpace(parsed.Decision.Interface)
		}
		if strings.TrimSpace(parsed.Action) != "" {
			b.lastAction = strings.TrimSpace(parsed.Action)
		}
		if strings.TrimSpace(parsed.PreprocessMode) != "" {
			b.lastPreprocessMode = strings.TrimSpace(parsed.PreprocessMode)
		}
		b.lastOutputAt = time.Now()
		ctx := b.ctx
		b.mu.Unlock()

		if ctx != nil {
			runtime.EventsEmit(ctx, "genshin_ocr_output", line)
		}
		return
	}

	b.mu.Lock()
	b.lastOutputAt = time.Now()
	ctx := b.ctx
	b.mu.Unlock()
	if ctx != nil {
		runtime.EventsEmit(ctx, "genshin_ocr_log", line)
	}
}

func (b *ocrBridge) appendLog(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.logs = append(b.logs, line)
	if len(b.logs) > b.maxLogs {
		b.logs = b.logs[len(b.logs)-b.maxLogs:]
	}
}

func (b *ocrBridge) setLastError(msg string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastError = strings.TrimSpace(msg)
}

func findOCRExecutable() (string, error) {
	candidates := make([]string, 0, 8)

	// Prefer paths relative to executable location (robust for packaged app).
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates,
			filepath.Join(exeDir, "genshin_ocr", "genshin_ocr.exe"),
			filepath.Join(exeDir, "genshin_ocr", "genshin_ocr"),
			filepath.Join(exeDir, "..", "genshin_ocr", "genshin_ocr.exe"),
			filepath.Join(exeDir, "..", "genshin_ocr", "genshin_ocr"),
		)
	}

	// Backward-compatible cwd-relative fallback.
	candidates = append(candidates,
		filepath.Join("genshin_ocr", "genshin_ocr.exe"),
		filepath.Join("genshin_ocr", "genshin_ocr"),
		filepath.Join("..", "genshin_ocr", "genshin_ocr.exe"),
		filepath.Join("..", "genshin_ocr", "genshin_ocr"),
	)

	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			abs, errAbs := filepath.Abs(p)
			if errAbs == nil {
				return abs, nil
			}
			return p, nil
		}
	}
	return "", errors.New("bundled genshin_ocr executable not found; expected genshin_ocr/genshin_ocr.exe")
}

func normalizeOCRGameID(gameID string) string {
	switch strings.TrimSpace(gameID) {
	case "GenshinCN", "GenshinOS", "StarRailCN", "StarRailOS", "ZZZCN":
		return strings.TrimSpace(gameID)
	default:
		return "GenshinCN"
	}
}

func defaultProcessNamesByGameID(gameID string) []string {
	switch normalizeOCRGameID(gameID) {
	case "GenshinOS":
		return []string{"GenshinImpact.exe"}
	case "StarRailCN", "StarRailOS":
		return []string{"StarRail.exe"}
	case "ZZZCN":
		return []string{"ZenlessZoneZero.exe"}
	default:
		return []string{"YuanShen.exe"}
	}
}

func normalizeProcessNames(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		v := strings.TrimSpace(p)
		if v == "" {
			continue
		}
		key := strings.ToLower(v)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, v)
	}
	return out
}

func resolveRunnerPath(ocrExeDir string) (string, error) {
	candidates := []string{
		filepath.Join(ocrExeDir, "easyocr_runner.py"),
		filepath.Join(filepath.Dir(ocrExeDir), "easyocr_runner.py"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			abs, errAbs := filepath.Abs(p)
			if errAbs == nil {
				return abs, nil
			}
			return p, nil
		}
	}
	return "", errors.New("easyocr_runner.py not found near bundled genshin_ocr executable")
}

func resolveBundledPythonPath(ocrExeDir string) string {
	candidates := []string{
		filepath.Join(ocrExeDir, ".venv", "Scripts", "python.exe"),
		filepath.Join(ocrExeDir, "python", "python.exe"),
		filepath.Join(filepath.Dir(ocrExeDir), "easyocr_genshin", ".venv", "Scripts", "python.exe"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			abs, errAbs := filepath.Abs(p)
			if errAbs == nil {
				return abs
			}
			return p
		}
	}
	return ""
}

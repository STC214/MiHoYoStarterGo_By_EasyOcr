package logic

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const runtimeRootDirName = "MiHoYoStarterGo"

func IsCDrivePath(p string) bool {
	path := strings.TrimSpace(p)
	if path == "" {
		return false
	}
	path = strings.ReplaceAll(path, "/", "\\")
	return len(path) >= 2 && (path[0] == 'C' || path[0] == 'c') && path[1] == ':'
}

func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Clean(p)
}

func uniqueNonEmpty(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = normalizePath(p)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, p)
	}
	return out
}

func runtimeRootCandidates() []string {
	candidates := []string{
		os.Getenv("MHY_DATA_ROOT"),
		os.Getenv("MHY_RUNTIME_ROOT"),
		os.Getenv("GOPATH"),
		os.Getenv("CONDA_PREFIX"),
		os.Getenv("PYTHONHOME"),
		os.Getenv("NPM_CONFIG_PREFIX"),
	}

	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	return uniqueNonEmpty(candidates)
}

func RuntimeDataRoot() (string, error) {
	for _, base := range runtimeRootCandidates() {
		if IsCDrivePath(base) {
			continue
		}
		root := base
		if !strings.EqualFold(filepath.Base(base), runtimeRootDirName) {
			root = filepath.Join(base, runtimeRootDirName)
		}
		if err := os.MkdirAll(root, 0o755); err == nil {
			return root, nil
		}
	}
	return "", errors.New("no writable non-C runtime root found from MHY_DATA_ROOT/MHY_RUNTIME_ROOT/GOPATH/CONDA_PREFIX/NPM_CONFIG_PREFIX")
}

func RuntimeSubDir(parts ...string) (string, error) {
	root, err := RuntimeDataRoot()
	if err != nil {
		return "", err
	}
	target := root
	if len(parts) > 0 {
		target = filepath.Join(append([]string{root}, parts...)...)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", err
	}
	if IsCDrivePath(target) {
		return "", fmt.Errorf("write path on C drive is forbidden: %s", target)
	}
	return target, nil
}

func EnsureNonCWritePath(path string) error {
	path = normalizePath(path)
	if path == "" {
		return errors.New("empty write path")
	}
	if IsCDrivePath(path) {
		return fmt.Errorf("write path on C drive is forbidden: %s", path)
	}
	return os.MkdirAll(filepath.Dir(path), 0o755)
}

func RuntimeTempFilePath(prefix, ext string) (string, error) {
	tmpDir, err := RuntimeSubDir("tmp")
	if err != nil {
		return "", err
	}
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	name := fmt.Sprintf("%s_%d%s", prefix, time.Now().UnixNano(), ext)
	return filepath.Join(tmpDir, name), nil
}

func ResolveOCRExePath() (string, error) {
	if explicit := normalizePath(os.Getenv("MHY_OCR_EXE")); explicit != "" {
		if IsCDrivePath(explicit) {
			return "", fmt.Errorf("MHY_OCR_EXE points to C drive, blocked: %s", explicit)
		}
		if st, err := os.Stat(explicit); err == nil && !st.IsDir() {
			return explicit, nil
		}
	}

	baseCandidates := append([]string{
		os.Getenv("MHY_OCR_ROOT"),
	}, runtimeRootCandidates()...)

	patterns := []string{
		filepath.Join("PaddleOCR-json_v1.4.1", "PaddleOCR-json.exe"),
		filepath.Join("bin", "PaddleOCR-json_v1.4.1", "PaddleOCR-json.exe"),
		filepath.Join("ocr", "PaddleOCR-json_v1.4.1", "PaddleOCR-json.exe"),
		"PaddleOCR-json.exe",
	}

	for _, base := range uniqueNonEmpty(baseCandidates) {
		if IsCDrivePath(base) {
			continue
		}
		for _, rel := range patterns {
			p := filepath.Join(base, rel)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	return "", errors.New("PaddleOCR-json.exe not found; set MHY_OCR_EXE or MHY_OCR_ROOT to a non-C directory")
}

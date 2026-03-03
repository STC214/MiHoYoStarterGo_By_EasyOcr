//go:build windows

package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

type gameRegistryConfig struct {
	Paths     []string
	ValueName string
	Prefix    string
}

var writebackRegistryConfig = map[string]gameRegistryConfig{
	"GenshinCN": {
		Paths: []string{
			"Software\\miHoYo\\\u539f\u795e",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_CN_h3123967166",
		Prefix:    "MIHOYOSDK_ADL_PROD_CN",
	},
	"GenshinOS": {
		Paths: []string{
			"Software\\miHoYo\\Genshin Impact",
			"Software\\Cognosphere\\Genshin Impact",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_OVERSEA_h1158948810",
		Prefix:    "MIHOYOSDK_ADL_PROD_OVERSEA",
	},
	"StarRailCN": {
		Paths: []string{
			"Software\\miHoYo\\\u5d29\u574f\uff1a\u661f\u7a79\u94c1\u9053",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_CN_h3123967166",
		Prefix:    "MIHOYOSDK_ADL_PROD_CN",
	},
	"StarRailOS": {
		Paths: []string{
			"Software\\Cognosphere\\Star Rail",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_OVERSEA_h1158948810",
		Prefix:    "MIHOYOSDK_ADL_PROD_OVERSEA",
	},
	"ZZZCN": {
		Paths: []string{
			"Software\\miHoYo\\\u7edd\u533a\u96f6",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_CN_h3123967166",
		Prefix:    "MIHOYOSDK_ADL_PROD_CN",
	},
	"ZZZOS": {
		Paths: []string{
			"Software\\Cognosphere\\ZZZ",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_OVERSEA_h1158948810",
		Prefix:    "MIHOYOSDK_ADL_PROD_OVERSEA",
	},
}

func writeBackAccountData(gameID, username string) (string, error) {
	gameID = strings.TrimSpace(gameID)
	if gameID == "" {
		gameID = "GenshinCN"
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return "", fmt.Errorf("empty username; cannot update account record")
	}

	token, err := readTokenFromRegistry(gameID)
	if err != nil {
		return "", fmt.Errorf("read token failed: %w", err)
	}
	fingerprint := getCurrentDeviceFingerprint()
	tokenHex := hex.EncodeToString(token)

	configPath, err := locateConfigPath()
	if err != nil {
		return "", err
	}
	if err := updateAccountInConfig(configPath, gameID, username, tokenHex, fingerprint); err != nil {
		return "", err
	}
	return configPath, nil
}

func locateConfigPath() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory failed: %w", err)
	}

	candidates := []string{
		filepath.Join(wd, "config.json"),
		filepath.Join(wd, "..", "config.json"),
		filepath.Join(wd, "..", "..", "config.json"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			absPath, absErr := filepath.Abs(p)
			if absErr == nil {
				p = absPath
			}
			if isOnCDrive(p) {
				return "", fmt.Errorf("refuse to write config on C drive: %s", p)
			}
			return p, nil
		}
	}
	return "", fmt.Errorf("config.json not found under %s", wd)
}

func isOnCDrive(path string) bool {
	volume := strings.ToUpper(filepath.VolumeName(path))
	return strings.HasPrefix(volume, "C:")
}

func updateAccountInConfig(configPath, gameID, username, tokenHex, fingerprint string) error {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("read config failed: %w", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("parse config failed: %w", err)
	}

	accountsRaw, ok := payload["accounts"]
	if !ok {
		return fmt.Errorf("accounts not found in config")
	}
	accounts, ok := accountsRaw.([]any)
	if !ok {
		return fmt.Errorf("invalid accounts in config")
	}

	found := false
	for idx := range accounts {
		acc, ok := accounts[idx].(map[string]any)
		if !ok {
			continue
		}
		accUser := valueFromAny(acc, "username", "Username")
		accGameID := valueFromAny(acc, "game_id", "gameID", "GameID")
		if strings.TrimSpace(accUser) != username || strings.TrimSpace(accGameID) != gameID {
			continue
		}

		acc["token"] = tokenHex
		acc["device_fingerprint"] = fingerprint
		acc["is_first_login"] = false

		// Keep compatibility if legacy camel-case keys exist.
		if _, exists := acc["Token"]; exists {
			acc["Token"] = tokenHex
		}
		if _, exists := acc["DeviceFingerprint"]; exists {
			acc["DeviceFingerprint"] = fingerprint
		}
		if _, exists := acc["IsFirstLogin"]; exists {
			acc["IsFirstLogin"] = false
		}

		found = true
		break
	}
	if !found {
		return fmt.Errorf("account not found in config: game_id=%s username=%s", gameID, username)
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config failed: %w", err)
	}
	if err := os.WriteFile(configPath, encoded, 0o644); err != nil {
		return fmt.Errorf("write config failed: %w", err)
	}
	return nil
}

func valueFromAny(m map[string]any, keys ...string) string {
	for _, key := range keys {
		v, ok := m[key]
		if !ok {
			continue
		}
		switch vv := v.(type) {
		case string:
			return vv
		default:
			return fmt.Sprintf("%v", vv)
		}
	}
	return ""
}

func readTokenFromRegistry(gameID string) ([]byte, error) {
	cfg, ok := writebackRegistryConfig[gameID]
	if !ok {
		return nil, fmt.Errorf("unknown game id: %s", gameID)
	}

	k, usedPath, err := openRegistryKeyFromCandidates(cfg.Paths, registry.READ)
	if err != nil {
		return nil, err
	}
	defer k.Close()

	valueName, err := resolveRegistryValueName(k, cfg)
	if err != nil {
		return nil, fmt.Errorf("resolve value name in %s failed: %w", usedPath, err)
	}

	token, _, err := k.GetBinaryValue(valueName)
	if err != nil {
		return nil, fmt.Errorf("read registry value failed: %w", err)
	}
	return token, nil
}

func resolveRegistryValueName(k registry.Key, cfg gameRegistryConfig) (string, error) {
	if v := strings.TrimSpace(cfg.ValueName); v != "" {
		if _, _, err := k.GetBinaryValue(v); err == nil {
			return v, nil
		}
	}
	return findRegistryValueByPrefix(k, cfg.Prefix)
}

func openRegistryKeyFromCandidates(paths []string, access uint32) (registry.Key, string, error) {
	var lastErr error
	for _, p := range paths {
		path := strings.TrimSpace(p)
		if path == "" {
			continue
		}
		k, err := registry.OpenKey(registry.CURRENT_USER, path, access)
		if err == nil {
			return k, path, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return 0, "", fmt.Errorf("open registry key failed, candidates=%v: %w", paths, lastErr)
	}
	return 0, "", fmt.Errorf("no registry path candidates configured")
}

func findRegistryValueByPrefix(k registry.Key, prefix string) (string, error) {
	names, err := k.ReadValueNames(0)
	if err != nil {
		return "", fmt.Errorf("read registry value names failed: %w", err)
	}
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			return name, nil
		}
	}
	return "", fmt.Errorf("cannot find registry value prefix %s", prefix)
}

func getCurrentDeviceFingerprint() string {
	cpuID := "UnknownCPU"
	if v := queryPowerShellValue("(Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty ProcessorId)"); v != "" {
		cpuID = v
	}

	boardID := "UnknownBoard"
	if v := queryPowerShellValue("(Get-CimInstance Win32_BaseBoard | Select-Object -First 1 -ExpandProperty SerialNumber)"); v != "" {
		boardID = v
	}

	raw := fmt.Sprintf("%s-%s", cpuID, boardID)
	hash := md5.Sum([]byte(raw))
	return fmt.Sprintf("%x", hash)
}

func queryPowerShellValue(script string) string {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

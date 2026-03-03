package logic

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

type GameRegConfig struct {
	Paths     []string
	ValueName string
	Prefix    string
}

var GamePaths = map[string]GameRegConfig{
	"GenshinCN": {
		Paths: []string{
			`Software\miHoYo\` + "\u539f\u795e",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_CN_h3123967166",
		Prefix:    "MIHOYOSDK_ADL_PROD_CN",
	},
	"GenshinOS": {
		Paths: []string{
			`Software\miHoYo\Genshin Impact`,
			`Software\Cognosphere\Genshin Impact`,
		},
		ValueName: "MIHOYOSDK_ADL_PROD_OVERSEA_h1158948810",
		Prefix:    "MIHOYOSDK_ADL_PROD_OVERSEA",
	},
	"StarRailCN": {
		Paths: []string{
			`Software\miHoYo\` + "\u5d29\u574f\uff1a\u661f\u7a79\u94c1\u9053",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_CN_h3123967166",
		Prefix:    "MIHOYOSDK_ADL_PROD_CN",
	},
	"StarRailOS": {
		Paths: []string{
			`Software\Cognosphere\Star Rail`,
		},
		ValueName: "MIHOYOSDK_ADL_PROD_OVERSEA_h1158948810",
		Prefix:    "MIHOYOSDK_ADL_PROD_OVERSEA",
	},
	"ZZZCN": {
		Paths: []string{
			`Software\miHoYo\` + "\u7edd\u533a\u96f6",
		},
		ValueName: "MIHOYOSDK_ADL_PROD_CN_h3123967166",
		Prefix:    "MIHOYOSDK_ADL_PROD_CN",
	},
	"ZZZOS": {
		Paths: []string{
			`Software\Cognosphere\ZZZ`,
		},
		ValueName: "MIHOYOSDK_ADL_PROD_OVERSEA_h1158948810",
		Prefix:    "MIHOYOSDK_ADL_PROD_OVERSEA",
	},
}

func ReadToken(gameID string) ([]byte, error) {
	config, ok := GamePaths[strings.TrimSpace(gameID)]
	if !ok {
		return nil, fmt.Errorf("unknown game id: %s", gameID)
	}

	k, usedPath, err := openGameRegistryKey(config.Paths, registry.READ)
	if err != nil {
		return nil, err
	}
	defer k.Close()

	actualKey, err := resolveValueName(k, config)
	if err != nil {
		return nil, fmt.Errorf("resolve value name in %s failed: %w", usedPath, err)
	}

	val, _, err := k.GetBinaryValue(actualKey)
	if err != nil {
		return nil, fmt.Errorf("cannot read binary value %s: %w", actualKey, err)
	}
	return val, nil
}

func WriteToken(gameID string, tokenBytes []byte) error {
	config, ok := GamePaths[strings.TrimSpace(gameID)]
	if !ok {
		return fmt.Errorf("unknown game id: %s", gameID)
	}

	k, usedPath, err := openGameRegistryKey(config.Paths, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	actualKey, err := resolveValueName(k, config)
	if err != nil {
		return fmt.Errorf("resolve value name in %s failed: %w", usedPath, err)
	}
	if err := k.SetBinaryValue(actualKey, tokenBytes); err != nil {
		return fmt.Errorf("write token to %s\\%s failed: %w", usedPath, actualKey, err)
	}
	return nil
}

func openGameRegistryKey(paths []string, access uint32) (registry.Key, string, error) {
	var lastErr error
	for _, path := range paths {
		p := strings.TrimSpace(path)
		if p == "" {
			continue
		}
		k, err := registry.OpenKey(registry.CURRENT_USER, p, access)
		if err == nil {
			return k, p, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return 0, "", fmt.Errorf("cannot open registry key from candidates %v: %w", paths, lastErr)
	}
	return 0, "", fmt.Errorf("no registry path candidates configured")
}

func resolveValueName(k registry.Key, cfg GameRegConfig) (string, error) {
	v := strings.TrimSpace(cfg.ValueName)
	if v != "" {
		if _, _, err := k.GetBinaryValue(v); err == nil {
			return v, nil
		}
	}
	prefix := strings.TrimSpace(cfg.Prefix)
	if prefix == "" {
		return "", fmt.Errorf("empty registry value prefix")
	}
	return findActualKeyNameByPrefix(k, prefix)
}

func findActualKeyNameByPrefix(k registry.Key, prefix string) (string, error) {
	names, err := k.ReadValueNames(0)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			return name, nil
		}
	}
	return "", fmt.Errorf("cannot find registry value with prefix %s", prefix)
}

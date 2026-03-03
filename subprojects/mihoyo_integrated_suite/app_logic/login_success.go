package app_logic

import (
	"MiHoYoStarterGo/logic"
	"strings"
)

// ConfirmLoginSuccess forces a one-time writeback:
// read current registry token + hardware fingerprint, then persist into config.
func ConfirmLoginSuccess(acc logic.Account) string {
	if strings.TrimSpace(acc.GameID) == "" || strings.TrimSpace(acc.Username) == "" {
		return "INVALID_ACCOUNT"
	}
	if err := logic.FinalizeAccountData(acc.GameID, acc.Username); err != nil {
		return "WRITEBACK_FAILED: " + err.Error()
	}
	return "SUCCESS"
}

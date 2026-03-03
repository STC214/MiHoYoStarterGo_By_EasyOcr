//go:build !windows

package main

import "fmt"

func writeBackAccountData(gameID, username string) (string, error) {
	return "", fmt.Errorf("writeback is only supported on windows")
}

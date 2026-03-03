//go:build !windows

package main

import "os/exec"

func applyNoWindow(cmd *exec.Cmd) {}

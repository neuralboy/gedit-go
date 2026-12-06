//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
)

func openTTYInput() (*os.File, error) {
	return os.OpenFile("CONIN$", os.O_RDWR, 0)
}

func openTTYOutput() (*os.File, error) {
	return os.OpenFile("CONOUT$", os.O_RDWR, 0)
}

func shellCommand(ctx context.Context, cmdStr string) *exec.Cmd {
	if pwsh, err := exec.LookPath("pwsh"); err == nil {
		return exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-Command", cmdStr)
	}
	if ps, err := exec.LookPath("powershell.exe"); err == nil {
		return exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-Command", cmdStr)
	}
	return exec.CommandContext(ctx, "cmd.exe", "/C", cmdStr)
}

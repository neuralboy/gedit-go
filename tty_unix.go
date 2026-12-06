//go:build !windows

package main

import (
	"context"
	"os"
	"os/exec"
)

func openTTYInput() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

func openTTYOutput() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

func shellCommand(ctx context.Context, cmdStr string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", cmdStr)
}

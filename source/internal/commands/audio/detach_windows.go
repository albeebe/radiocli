// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

//go:build windows

package audio

import (
	"os/exec"
	"syscall"
)

// detach puts the daemon in a process group of its own, so that Ctrl-C in the
// terminal reaches the command that started it and not the daemon as well.
//
// Parameters:
//   - cmd: the command to change, not yet started
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

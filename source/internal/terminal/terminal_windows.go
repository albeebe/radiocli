// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package terminal

import "golang.org/x/sys/windows"

// typed is always false here. Nothing on this system tells a command somebody
// typed from one a batch file ran, and the safe mistake is to ask nobody.
//
// Parameters:
//   - fds: ignored
//
// Returns:
//   - false
func typed(fds []int) bool { return false }

// width reports a console's columns.
//
// Parameters:
//   - fd: the handle to ask about
//
// Returns:
//   - the number of columns, or 0 when it is not a console
func width(fd int) int {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(fd), &info); err != nil {
		return 0
	}
	return int(info.Window.Right-info.Window.Left) + 1
}

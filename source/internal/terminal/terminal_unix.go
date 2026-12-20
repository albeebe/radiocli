//go:build unix

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package terminal

import "golang.org/x/sys/unix"

// getGroup asks a terminal which process group is in its foreground. It is a
// var so tests can answer without a terminal.
var getGroup = func(fd int) (int, error) { return unix.IoctlGetInt(fd, unix.TIOCGPGRP) }

// getSize asks a terminal how big it is. It is a var for the same reason.
var getSize = func(fd int) (*unix.Winsize, error) { return unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ) }

// processIDs reports this process and the group it is in. It is a var so tests
// can pretend to have been typed at a shell.
var processIDs = func() (pid, group int) { return unix.Getpid(), unix.Getpgrp() }

// typed reports whether this process leads its own group, and that group is in
// the foreground of the terminal behind every descriptor.
//
// Parameters:
//   - fds: the descriptors that all have to be the terminal
//
// Returns:
//   - whether a person typed this command and is waiting on it
func typed(fds []int) bool {
	pid, group := processIDs()
	if pid != group {
		return false
	}
	for _, fd := range fds {
		// Fails for anything that is not this process's terminal, /dev/null
		// included, which checking for a character device would let through.
		if front, err := getGroup(fd); err != nil || front != group {
			return false
		}
	}
	return true
}

// width reports a terminal's columns.
//
// Parameters:
//   - fd: the descriptor to ask about
//
// Returns:
//   - the number of columns, or 0 when it is not a terminal
func width(fd int) int {
	size, err := getSize(fd)
	if err != nil {
		return 0
	}
	return int(size.Col)
}

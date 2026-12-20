// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

// Package terminal answers questions about who is on the other end of the
// standard streams.
//
// The question that matters is not whether there is a terminal but whether a
// person typed this command at one. A script started from a terminal hands that
// same terminal to everything it runs, so every ordinary check says yes for a
// command in the middle of a script, and a prompt printed there stops the
// script with nobody expecting it.
//
// What tells the two apart is job control. An interactive shell puts each
// command typed at it in a process group of its own and gives that group the
// terminal. A script's commands stay in the script's group. So a command that
// leads its own group, with that group in the foreground, was typed.
package terminal

import (
	"io"
	"os"
)

// Typed reports whether a person typed this command at a terminal and is there
// to answer a question.
//
// Every stream has to be the terminal. One that is redirected means the output
// is going somewhere other than a person, whatever the others are.
//
// It is always false on Windows, which has no process groups of this kind and
// so no way to tell a person from a batch file.
//
// Parameters:
//   - in: the stream answers would be read from
//   - outs: the streams the command writes to
//
// Returns:
//   - whether it is safe to ask something
func Typed(in io.Reader, outs ...io.Writer) bool {
	streams := []any{in}
	for _, out := range outs {
		streams = append(streams, Unwrap(out))
	}

	fds := make([]int, 0, len(streams))
	for _, stream := range streams {
		file, ok := stream.(*os.File)
		if !ok {
			return false
		}
		fds = append(fds, int(file.Fd()))
	}
	return typed(fds)
}

// Unwrap returns the stream underneath any wrappers.
//
// main wraps both output streams to learn whether a command has said anything,
// and a wrapper is not a terminal. Writing to what this returns goes unnoticed
// by that check, so only something that is not part of the command may do it.
//
// Parameters:
//   - w: the stream, which may be wrapped any number of times
//
// Returns:
//   - the innermost stream, which is w itself when nothing wraps it
func Unwrap(w io.Writer) io.Writer {
	for {
		inner, ok := w.(interface{ Unwrap() io.Writer })
		if !ok {
			return w
		}
		w = inner.Unwrap()
	}
}

// Width reports how many columns the terminal behind a stream has.
//
// Parameters:
//   - w: the stream, which may be wrapped
//
// Returns:
//   - the number of columns, or 0 when the stream is not a terminal
func Width(w io.Writer) int {
	file, ok := Unwrap(w).(*os.File)
	if !ok {
		return 0
	}
	return width(int(file.Fd()))
}

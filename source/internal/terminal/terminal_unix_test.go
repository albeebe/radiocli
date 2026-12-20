//go:build unix

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package terminal

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// wrapped stands in for the witness main puts around the output streams.
type wrapped struct{ io.Writer }

// Unwrap returns the stream underneath.
func (w wrapped) Unwrap() io.Writer { return w.Writer }

// pretend answers for the terminal and the shell for the length of a test.
//
// Parameters:
//   - t: the test the change is tied to
//   - pid: this process
//   - group: the group it is in
//   - front: the group in the foreground, or 0 for no terminal at all
func pretend(t *testing.T, pid, group, front int) {
	t.Helper()

	wasGroup, wasSize, wasIDs := getGroup, getSize, processIDs
	t.Cleanup(func() { getGroup, getSize, processIDs = wasGroup, wasSize, wasIDs })

	processIDs = func() (int, int) { return pid, group }
	getGroup = func(int) (int, error) {
		if front == 0 {
			return 0, errors.New("not a terminal")
		}
		return front, nil
	}
	getSize = func(int) (*unix.Winsize, error) {
		if front == 0 {
			return nil, errors.New("not a terminal")
		}
		return &unix.Winsize{Col: 90}, nil
	}
}

// TestTyped tests the Typed function, and typed beneath it, with 100% coverage.
//
// Coverage: 100% (6 test cases covering all branches)
//
// Test cases:
//   - AtAShell: a command in a foreground group of its own was typed
//   - InAScript: a command sharing a script's group was not, terminal or no
//   - InTheBackground: a command the shell was told not to wait for was not
//   - NoTerminal: a file that is not a terminal is not a person
//   - NotAFile: nor is anything that is not a file
//   - DevNull: the real check refuses /dev/null, which looks like a terminal
//     to a check for a character device
func TestTyped(t *testing.T) {
	file := os.Stderr

	// Verify the ordinary case, through the wrapper every real run has
	t.Run("AtAShell", func(t *testing.T) {
		pretend(t, 100, 100, 100)
		if !Typed(file, wrapped{file}, file) {
			t.Error("a typed command was not recognized")
		}
	})

	// Verify the case this package exists for
	t.Run("InAScript", func(t *testing.T) {
		pretend(t, 101, 100, 100)
		if Typed(file, file) {
			t.Error("a command in a script was taken for a typed one")
		}
	})

	// Verify that a background job, which reading the terminal would stop, is
	// left alone
	t.Run("InTheBackground", func(t *testing.T) {
		pretend(t, 101, 101, 100)
		if Typed(file, file) {
			t.Error("a background command was taken for a typed one")
		}
	})

	// Verify that a stream which is not a terminal is enough to refuse
	t.Run("NoTerminal", func(t *testing.T) {
		pretend(t, 100, 100, 0)
		if Typed(file, file) {
			t.Error("a file was taken for a terminal")
		}
	})

	// Verify that a buffer is refused before anything is asked of it
	t.Run("NotAFile", func(t *testing.T) {
		pretend(t, 100, 100, 100)
		if Typed(file, &bytes.Buffer{}) {
			t.Error("a buffer was taken for a terminal")
		}
	})

	// Verify the real system calls, against something that is always there
	t.Run("DevNull", func(t *testing.T) {
		null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer null.Close()

		if pid, group := processIDs(); pid != os.Getpid() || group == 0 {
			t.Errorf("the real answer is %d in group %d", pid, group)
		}
		processes := processIDs
		processIDs = func() (int, int) { return 100, 100 }
		t.Cleanup(func() { processIDs = processes })
		if Typed(null, null) {
			t.Error("/dev/null was taken for a terminal")
		}
	})
}

// TestUnwrap tests the Unwrap function with 100% coverage.
//
// Coverage: 100% (1 test case covering all branches)
//
// Test cases:
//   - Nested: every wrapper is seen through, and a bare stream is itself
func TestUnwrap(t *testing.T) {
	// Verify both a wrapped stream and one that never was
	t.Run("Nested", func(t *testing.T) {
		bare := &bytes.Buffer{}
		if Unwrap(wrapped{wrapped{bare}}) != bare || Unwrap(bare) != bare {
			t.Error("the stream underneath was not found")
		}
	})
}

// TestWidth tests the Width function, and width beneath it, with 100% coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - Terminal: the columns are reported
//   - NotATerminal: a file has no width, by the real system call
//   - NotAFile: nor has a buffer
func TestWidth(t *testing.T) {
	// Verify that a terminal's answer is passed on
	t.Run("Terminal", func(t *testing.T) {
		pretend(t, 100, 100, 100)
		if got := Width(wrapped{os.Stderr}); got != 90 {
			t.Errorf("got %d columns, want 90", got)
		}
	})

	// Verify that a file is reported as having none
	t.Run("NotATerminal", func(t *testing.T) {
		null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer null.Close()
		if got := Width(null); got != 0 {
			t.Errorf("got %d columns, want none", got)
		}
	})

	// Verify that anything else is too
	t.Run("NotAFile", func(t *testing.T) {
		if got := Width(&bytes.Buffer{}); got != 0 {
			t.Errorf("got %d columns, want none", got)
		}
	})
}

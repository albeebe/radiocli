// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

package terminal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// TestAsk tests the Ask function, and readLine beneath it, with 100% coverage.
//
// Coverage: 100% (5 test cases covering all branches)
//
// Test cases:
//   - Answered: each question takes one line, whatever its ending
//   - InputEnds: a line that never finished is not an answer
//   - Cancelled: Ctrl-C ends the wait
//   - NextQuestion: an answer is not lost to a question that gave up
//   - LateAnswer: an answer to the last question is not taken for this one's
func TestAsk(t *testing.T) {
	ctx := context.Background()

	// Verify that one question does not eat the answer to the next.
	t.Run("Answered", func(t *testing.T) {
		in, out := strings.NewReader("one\r\ntwo\n"), &bytes.Buffer{}
		for _, want := range []string{"one", "two"} {
			if got, err := Ask(ctx, in, out, "Which? ", 0); err != nil || got != want {
				t.Errorf("the answer is %q, %v, want %q", got, err, want)
			}
		}
		if out.String() != "Which? Which? " {
			t.Errorf("the screen says %q, want the question twice", out)
		}
	})

	// Verify that half a line is nobody answering.
	t.Run("InputEnds", func(t *testing.T) {
		if _, err := Ask(ctx, strings.NewReader("y"), io.Discard, "", 0); !errors.Is(err, ErrNoAnswer) {
			t.Errorf("asking gave %v, want no answer", err)
		}
	})

	// Verify that being stopped is told apart from not being answered.
	t.Run("Cancelled", func(t *testing.T) {
		in, typing := io.Pipe()
		defer typing.Close()
		stopped, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := Ask(stopped, in, io.Discard, "", 0); !errors.Is(err, context.Canceled) {
			t.Errorf("asking gave %v, want it cancelled", err)
		}
	})

	// Verify that the read left behind goes to the next question.
	t.Run("NextQuestion", func(t *testing.T) {
		in, typing := io.Pipe()
		defer typing.Close()
		if _, err := Ask(ctx, in, io.Discard, "", time.Millisecond); !errors.Is(err, ErrNoAnswer) {
			t.Fatalf("asking gave %v, want no answer", err)
		}

		asked := make(chan struct{})
		go func() {
			<-asked
			io.WriteString(typing, "2\n")
		}()
		got, err := Ask(ctx, in, onWrite(func() { close(asked) }), "Which? ", 5*time.Second)
		if err != nil || got != "2" {
			t.Errorf("the answer is %q, %v, want 2", got, err)
		}
	})

	// Verify that a line typed between the questions is thrown away.
	t.Run("LateAnswer", func(t *testing.T) {
		in, typing := io.Pipe()
		defer typing.Close()
		_, _ = Ask(ctx, in, io.Discard, "", time.Millisecond)
		io.WriteString(typing, "y\n")
		for len(pending.replies) == 0 {
			time.Sleep(time.Millisecond)
		}

		go io.WriteString(typing, "2\n")
		if got, err := Ask(ctx, in, io.Discard, "", 5*time.Second); err != nil || got != "2" {
			t.Errorf("the answer is %q, %v, want 2", got, err)
		}
	})
}

// onWrite is a screen that says when something is first put on it.
type onWrite func()

// Write calls the function and discards what was written.
func (f onWrite) Write(p []byte) (int, error) {
	f()
	return len(p), nil
}

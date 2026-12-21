// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ErrNoAnswer is returned when a question went unanswered, because the time ran
// out or the input ended.
var ErrNoAnswer = errors.New("nobody answered")

// pending is the read left behind by a question nobody answered, for the next
// question to pick up. Questions are asked one at a time, so nothing guards it.
var pending struct {
	in      io.Reader
	replies chan reply
}

// reply is what came of reading one line.
type reply struct {
	line string
	err  error
}

// Ask prints a question and waits for a line. Call Typed first, to be sure
// there is somebody to ask.
//
// When nobody answers, the read is left behind rather than stopped, because a
// blocked read of a terminal cannot be. The next question takes that read over,
// since one of its own would be second in line and lose its answer to it.
//
// Parameters:
//   - ctx: cancelled by Ctrl-C
//   - in: where the answer is typed
//   - out: where the question is printed
//   - question: the question, with a space after it
//   - limit: how long to wait, or 0 to wait as long as it takes
//
// Returns:
//   - the line, without its ending
//   - error if there was no line
//
// Errors:
//   - ErrNoAnswer: when the time ran out or the input ended
func Ask(ctx context.Context, in io.Reader, out io.Writer, question string, limit time.Duration) (string, error) {
	replies := pending.replies
	if replies != nil && pending.in == in {
		select {
		case <-replies:
			// Typed before this question was on the screen, so it answers the
			// last one, which has given up.
			replies = nil
		default:
		}
	} else {
		replies = nil
	}

	if replies == nil {
		replies = make(chan reply, 1)
		pending.in, pending.replies = in, replies
		go func() {
			line, err := readLine(in)
			replies <- reply{line, err}
		}()
	}

	fmt.Fprint(out, question)

	var expired <-chan time.Time
	if limit > 0 {
		expired = time.After(limit)
	}

	select {
	case r := <-replies:
		pending.in, pending.replies = nil, nil
		if r.err != nil {
			fmt.Fprintln(out)
			return "", ErrNoAnswer
		}
		return r.line, nil
	case <-expired:
		fmt.Fprintln(out)
		return "", ErrNoAnswer
	case <-ctx.Done():
		fmt.Fprintln(out)
		return "", ctx.Err()
	}
}

// readLine reads up to the end of a line and nothing past it.
//
// It reads a byte at a time because whatever follows is not this program's to
// take: after an update the process is replaced, and anything held in a buffer
// would go with it.
//
// Parameters:
//   - in: what to read
//
// Returns:
//   - the line, without its ending
//   - error if the input ended first
func readLine(in io.Reader) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := in.Read(b)
		if n > 0 {
			if b[0] == '\n' {
				return strings.TrimSuffix(string(line), "\r"), nil
			}
			line = append(line, b[0])
		}
		if err != nil {
			return "", err
		}
	}
}

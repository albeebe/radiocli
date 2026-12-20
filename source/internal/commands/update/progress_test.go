// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package update

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// pretendWidth makes every stream a terminal of a given width.
//
// Parameters:
//   - t: the test the change is tied to
//   - columns: the width to report
func pretendWidth(t *testing.T, columns int) {
	t.Helper()

	was := terminalWidth
	terminalWidth = func(io.Writer) int { return columns }
	t.Cleanup(func() { terminalWidth = was })
}

// Test_newProgress tests deciding whether to draw anything.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Wide: a wide terminal gets the full bar and no more
//   - Narrow: a narrower one gets a shorter bar that fits
//   - NoRoom: no terminal, or too small a one, gets none
//   - JSON: nor does anything asking for JSON
func Test_newProgress(t *testing.T) {
	// Verify that the bar does not stretch across a wide screen
	t.Run("Wide", func(t *testing.T) {
		app, _, _ := newApp(t)
		pretendWidth(t, 300)
		if p := newProgress(app); p == nil || p.cells != barCells {
			t.Errorf("expected a full bar, got: %+v", p)
		}
	})

	// Verify that the longest line there is fits, since one that wrapped would
	// be redrawn further down the screen every time
	t.Run("Narrow", func(t *testing.T) {
		app, _, _ := newApp(t)
		pretendWidth(t, 60)
		p := newProgress(app)
		if p == nil {
			t.Fatal("expected a shorter bar")
		}
		p.total, p.done = 99<<20, 99<<20
		if width := 15 + len([]rune(p.line())); width >= 60 {
			t.Errorf("the line is %d columns on a screen of 60: %q", width, p.line())
		}
	})

	// Verify that there is nothing to draw on a pipe
	t.Run("NoRoom", func(t *testing.T) {
		app, _, _ := newApp(t)
		for _, columns := range []int{0, 40} {
			pretendWidth(t, columns)
			if p := newProgress(app); p != nil {
				t.Errorf("expected no bar in %d columns, got: %+v", columns, p)
			}
		}
	})

	// Verify that JSON is left alone even at a terminal
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t)
		pretendWidth(t, 80)
		app.Config.Output = appcontext.OutputJSON
		if p := newProgress(app); p != nil {
			t.Errorf("expected no bar, got: %+v", p)
		}
	})
}

// Test_progress tests drawing a download.
//
// Coverage: 100% (4 test cases covering every branch of the methods)
//
// Test cases:
//   - Fills: the bar is redrawn in place as bytes arrive, and then ended
//   - Unchanged: bytes too few to show draw nothing
//   - UnknownSize: a download of no stated size is counted instead
//   - Nil: a nil display accepts everything and draws nothing
func Test_progress(t *testing.T) {
	// Verify the whole life of a bar, to the character
	t.Run("Fills", func(t *testing.T) {
		out := &bytes.Buffer{}
		p := &progress{out: out, cells: 4}

		p.start(2 << 20)
		_, _ = p.Write(make([]byte, 1<<20))
		_, _ = p.Write(make([]byte, 1<<20))
		p.finish()
		p.step("Checked", "fine")

		want := "\r  Downloading  ░░░░    0%  0.0 of 2.0 MB" +
			"\r  Downloading  ██░░   50%  1.0 of 2.0 MB" +
			"\r  Downloading  ████  100%  2.0 of 2.0 MB\n" +
			"  Checked      fine\n"
		if out.String() != want {
			t.Errorf("expected %q, got: %q", want, out.String())
		}
	})

	// Verify that a terminal is not flooded with identical lines
	t.Run("Unchanged", func(t *testing.T) {
		out := &bytes.Buffer{}
		p := &progress{out: out, cells: 4}
		p.start(2 << 20)
		_, _ = p.Write(make([]byte, 10))
		if n := strings.Count(out.String(), "\r"); n != 1 {
			t.Errorf("expected one drawing, got: %d", n)
		}
	})

	// Verify that no percentage is made up
	t.Run("UnknownSize", func(t *testing.T) {
		out := &bytes.Buffer{}
		p := &progress{out: out, cells: 4}
		p.start(-1)
		_, _ = p.Write(make([]byte, 1<<20))
		if got := out.String(); !strings.HasSuffix(got, "1.0 MB") || strings.Contains(got, "%") {
			t.Errorf("expected a count alone, got: %q", got)
		}
	})

	// Verify that the download can use one without asking
	t.Run("Nil", func(t *testing.T) {
		var p *progress
		p.start(10)
		if n, err := p.Write(make([]byte, 5)); n != 5 || err != nil {
			t.Errorf("expected the bytes to be accepted, got: %d, %v", n, err)
		}
		p.finish()
	})
}

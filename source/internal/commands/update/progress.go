// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package update

import (
	"fmt"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// newProgress starts a progress display, when there is somebody to see one.
//
// A nil progress is the answer for everything else: a pipe, a file, JSON, or a
// terminal too narrow to redraw a line on without it wrapping. Its methods do
// nothing, so the download does not have to know which it has.
//
// Parameters:
//   - app: the dependency container holding the output format and the stream
//     the display is drawn on
//
// Returns:
//   - the display, or nil when plain lines should be printed instead
func newProgress(app *appcontext.App) *progress {
	if app.Config.Output == appcontext.OutputJSON {
		return nil
	}
	cells := min(barCells, terminalWidth(app.Stderr)-barOverhead)
	if cells < minBarCells {
		return nil
	}
	return &progress{out: app.Stderr, cells: cells}
}

// Write counts bytes going past and redraws the bar. It never fails, because a
// display that cannot be drawn is no reason to stop a download.
//
// Parameters:
//   - b: the bytes that arrived
//
// Returns:
//   - the length of b, and a nil error
func (p *progress) Write(b []byte) (int, error) {
	if p != nil {
		p.done += int64(len(b))
		p.draw()
	}
	return len(b), nil
}

// draw redraws the bar in place, when it would look any different. A download
// arrives in thousands of pieces and only changes the picture a few hundred
// times.
func (p *progress) draw() {
	line := p.line()
	if line == p.last {
		return
	}
	p.last = line
	fmt.Fprintf(p.out, "\r  %-13s%s", "Downloading", line)
}

// finish ends the bar's line, so whatever is printed next starts on its own.
func (p *progress) finish() {
	if p != nil && p.last != "" {
		fmt.Fprintln(p.out)
	}
}

// line renders the bar, the percentage and the sizes.
//
// Every part is a fixed width or only grows, so a redraw always covers what was
// there before. A server that does not say how big the file is gets a count of
// what has arrived, because a bar would have to be made up.
//
// Returns:
//   - the line, without the label in front of it
func (p *progress) line() string {
	const mb = 1 << 20
	if p.total <= 0 {
		return fmt.Sprintf("%.1f MB", float64(p.done)/mb)
	}

	done := min(p.done, p.total)
	filled := int(done * int64(p.cells) / p.total)
	return fmt.Sprintf("%s%s  %3d%%  %.1f of %.1f MB",
		strings.Repeat("█", filled), strings.Repeat("░", p.cells-filled),
		done*100/p.total, float64(done)/mb, float64(p.total)/mb)
}

// start draws the empty bar.
//
// Parameters:
//   - total: how many bytes are coming, or 0 when nobody said
func (p *progress) start(total int64) {
	if p != nil {
		p.total = total
		p.draw()
	}
}

// step prints one finished step under the bar.
//
// Parameters:
//   - label: what was done, in a word
//   - detail: what came of it
func (p *progress) step(label, detail string) {
	fmt.Fprintf(p.out, "  %-13s%s\n", label, detail)
}

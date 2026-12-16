// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

// Package hunt implements the "hunt" command, which searches everything the
// scanner can receive for frequencies likely to carry voice.
//
// The searching is the scanner's own Quick Search, set going upward by a key
// press and read many times a second. It is faster than anything else tried on
// an SDS150: a discovery session stays eleven seconds on a signal that never
// stops, and reading the waterfall to decide where to look found less in the same
// time. The measurements are in research/finding-signals.md.
//
// One pass misses about half of what is on the air, and which half is chance. So
// a hunt goes round and round, the voice bands every time and the rest a few at a
// time, and passes by what it already knows. That is why it has a length rather
// than an end, and why a longer one finds more.
//
// Nothing is dropped for looking unlikely. Whether a lead really is voice takes
// listening to, which this does not do, so a guess is given with its reasons and
// the doubtful ones are put last.
//
// The receiver is checked as it goes. It has been seen to go deaf while the
// scanner answered every command as usual, which looks like a quiet day unless it
// is tested against a signal known to be there.
package hunt

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the hunt command bound to app.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "hunt" command, ready to be attached to the tree
func New(app *appcontext.App) *cobra.Command {
	var o options

	cmd := &cobra.Command{
		Use:   "hunt",
		Short: "Search everything for frequencies likely to be voice",
		Long: "Hunt searches every frequency the scanner can receive and lists the ones\n" +
			"something was heard on, likeliest to be voice first.\n\n" +
			"It keeps going round until the time is up, so a longer hunt finds more. The\n" +
			"bands mostly used for voice are searched on every round and the others a few\n" +
			"at a time. Press Ctrl-C to stop early and see what was found so far.\n\n" +
			"Nothing is remembered from one hunt to the next unless --save names a file.\n" +
			"The leads are kept in it, and a later hunt given the same file adds to them.\n\n" +
			"How likely a lead is to be voice is a guess made from its band, its tone and\n" +
			"how it comes and goes. Nobody has listened to it.\n\n" +
			"It stops the scanner scanning while it runs and returns it afterwards. The\n" +
			"speaker plays whatever the search stops on, at the volume already set. No\n" +
			"setting is changed and nothing is stored on the scanner.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if o.length < time.Second {
				return fmt.Errorf("--for %s is too short: want at least 1s", o.length)
			}
			if cmd.Flags().Changed("save") && strings.TrimSpace(o.save) == "" {
				return fmt.Errorf("--save needs the name of a file, such as leads.json")
			}
			return run(cmd.Context(), app, o)
		},
	}

	cmd.Flags().DurationVar(&o.length, "for", defaultFor, "how long to hunt, such as 90s or 5h")
	cmd.Flags().StringVar(&o.save, "save", "", "keep the leads in this file, adding to any already there")
	return cmd
}

// betweenBands does what has to be done regularly: checking the receiver, going
// back to leads, and bringing the file up to date.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//
// Returns:
//   - error if the receiver has stopped, or the scanner cannot be worked
func (h *hunter) betweenBands(ctx context.Context) error {
	if err := h.checkReceiver(ctx); err != nil {
		return err
	}
	if err := h.recheck(ctx); err != nil {
		return err
	}
	if h.path != "" && now().Sub(h.saved) >= saveGap {
		h.save()
	}
	return nil
}

// checkReceiver makes sure a long silence is the world's and not the scanner's.
//
// The proof is a signal known to be there: a weather channel heard at the start,
// or a lead that has been constant during this hunt. One from the saved file is
// not enough, because the scanner may have been carried somewhere else since.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//
// Returns:
//   - error if every one of them is silent, or the scanner cannot be worked
//
// Errors:
//   - errReceiver: when nothing that ought to be heard can be
func (h *hunter) checkReceiver(ctx context.Context) error {
	if now().Sub(h.lastOpen) < quietLimit {
		return nil
	}

	references := append([]device.Frequency{}, h.references...)
	constant := 0
	for _, l := range h.book.Leads {
		if l.live && l.Pattern == patternConstant && constant < constantLeads {
			references = append(references, l.at)
			constant++
		}
	}
	if len(references) == 0 {
		h.unproven = true
		return nil
	}

	for try := 0; try < referenceTries; try++ {
		for _, f := range references {
			v, err := h.check(ctx, f)
			if err != nil {
				return err
			}
			if v.heard {
				return nil
			}
		}
	}
	return errReceiver
}

// findReferences listens to each weather channel, and keeps the ones it hears to
// test the receiver against later.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//
// Returns:
//   - error if the scanner cannot be worked
func (h *hunter) findReferences(ctx context.Context) error {
	for _, f := range weatherChannels {
		if h.over() {
			return nil
		}
		v, err := h.check(ctx, f)
		if err != nil {
			return err
		}
		if v.heard {
			h.references = append(h.references, f)
		}
	}
	return nil
}

// hunt goes round the bands until the time is up.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//
// Returns:
//   - error if it had to stop sooner, which includes ctx being cancelled
func (h *hunter) hunt(ctx context.Context) error {
	if err := h.findReferences(ctx); err != nil {
		return err
	}

	for {
		for _, b := range voiceBands {
			if err := h.turn(ctx, b, h.end); err != nil || h.over() {
				return err
			}
		}
		for i := 0; i < otherTurns; i++ {
			if err := h.turn(ctx, otherBands[h.book.Other], h.end); err != nil || h.over() {
				return err
			}
			h.book.Other = (h.book.Other + 1) % len(otherBands)
		}

		until := now().Add(broadcastTurn)
		if until.After(h.end) {
			until = h.end
		}
		if err := h.turn(ctx, broadcastBands[h.book.Broadcast], until); err != nil || h.over() {
			return err
		}
		h.book.Broadcast = (h.book.Broadcast + 1) % len(broadcastBands)
	}
}

// over reports whether the hunt has run its time.
//
// Returns:
//   - true once the time is up
func (h *hunter) over() bool {
	return !now().Before(h.end)
}

// receiver says whether the receiver can be vouched for.
//
// Parameters:
//   - stopped: whether the hunt ended because it had stopped
//
// Returns:
//   - "working", "stopped" or "unchecked"
func (h *hunter) receiver(stopped bool) string {
	switch {
	case stopped:
		return receiverStopped
	case h.unproven || !h.heardAny:
		return receiverUnchecked
	default:
		return receiverWorking
	}
}

// recheck goes back to the leads, longest unvisited first, to see which are
// always there.
//
// It takes no more than its share of the hunt, counted over the whole of it. A
// lead that is gone back to often enough ends up constant or intermittent.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//
// Returns:
//   - error if the scanner cannot be worked
func (h *hunter) recheck(ctx context.Context) error {
	for !h.over() && h.rechecking < now().Sub(h.began)/recheckShare {
		var due *lead
		for _, l := range h.book.Leads {
			gap := min(mostGap, recheckGap*time.Duration(l.Checked+1))
			if now().Sub(l.tried) >= gap && (due == nil || l.tried.Before(due.tried)) {
				due = l
			}
		}
		if due == nil {
			return nil
		}

		from := now()
		v, err := h.check(ctx, due.at)
		if err != nil {
			return err
		}
		h.rechecking += now().Sub(from)
		due.tried = now()
		due.Checked++
		if v.heard {
			due.Answered++
			due.hear(v)
		}
		due.rate()
	}
	return nil
}

// renderReport writes the answer in whichever form was asked for.
//
// Parameters:
//   - app: the application context the report is written through
//   - r: the report to write
//
// Returns:
//   - error if writing the output fails
func renderReport(app *appcontext.App, r report) error {
	if r.Receiver == receiverUnchecked {
		app.Notef("There was no steady signal to check the receiver against, so a quiet band proves nothing. " +
			"Check the antenna if you expected more.\n")
	}
	if len(r.NotSearched) > 0 {
		app.Notef("Not reached in the time: %s MHz. A longer hunt gets to them.\n", strings.Join(r.NotSearched, ", "))
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, r)
	}
	if len(r.Leads) == 0 {
		app.Notef("Nothing was heard.\n")
		return nil
	}

	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FREQUENCY\tVOICE\tMODE\tTONE\tSIGNAL\tHEARD\tCHECKS\tPATTERN\tWHY")
	for _, l := range r.Leads {
		mode := l.Modulation
		if l.Digital != "" {
			mode = l.Digital
		}
		signal := ""
		if l.Signal != nil {
			signal = fmt.Sprintf("%d dBm", *l.Signal)
		}
		checks := ""
		if l.Checked > 0 {
			checks = fmt.Sprintf("%d of %d", l.Answered, l.Checked)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n", l.Frequency, l.Likelihood, render.Dash(mode),
			render.Dash(strings.Join(l.Tones, ", ")), render.Dash(signal), l.Heard, render.Dash(checks),
			l.Pattern, strings.Join(l.Reasons, ", "))
	}
	return w.Flush()
}

// run hunts, returns the scanner to scanning, and reports what was found.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context the command reads the scanner and the
//     output settings from
//   - o: what was asked for
//
// Returns:
//   - error if the hunt could not start, had to be given up, or could not be
//     saved or written out; what was found is reported first
func run(ctx context.Context, app *appcontext.App, o options) error {
	// Before the scanner is touched, so that a file it cannot use costs nothing.
	path := o.save
	if path != "" {
		var err error
		if path, err = absPath(path); err != nil {
			return fmt.Errorf("finding %q: %w", o.save, err)
		}
	}
	known, err := load(path)
	if err != nil {
		return err
	}

	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	squelch, err := client.Squelch(ctx)
	if err != nil {
		return fmt.Errorf("reading the squelch: %w", err)
	}
	if squelch < minSquelch {
		return fmt.Errorf("the squelch is at %d, which stops the search on static: "+
			"set it to at least %d with \"radiocli squelch set %d\"", squelch, minSquelch, minSquelch)
	}

	h := &hunter{
		app: app, client: client, book: known, path: path,
		from:     map[device.Band]device.Frequency{},
		searched: map[device.Band]bool{},
		silent:   map[device.Frequency]silence{},
	}
	if path != "" {
		if err := h.write(); err != nil {
			return err
		}
		if n := len(known.Leads); n > 0 {
			app.Notef("Carrying on from %s, which holds %d so far.\n", path, n)
		}
	}
	if _, err := menus.Leave(ctx, client); err != nil {
		return err
	}

	app.Notef("Hunting for %s. Press Ctrl-C to stop early.\n", o.length)
	h.began = now()
	h.end = h.began.Add(o.length)
	h.lastOpen = h.began
	failed := h.hunt(ctx)
	elapsed := now().Sub(h.began)
	if ctx.Err() != nil {
		app.Notef("Stopped after %s: you asked it to.\n", elapsed.Round(time.Second))
		failed = nil
	}

	// From here on Ctrl-C has done its job, and what is left is quick.
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), wrapUpBudget)
	defer cancel()
	if _, err := menus.Leave(after, client); err != nil {
		app.Notef("The scanner may not be scanning: %v\nRun \"radiocli scan\" to return it.\n", err)
	}

	r := report{
		Seconds:     math.Round(elapsed.Seconds()),
		Receiver:    h.receiver(failed == errReceiver),
		Leads:       h.book.ranked(),
		NotSearched: h.unsearched(),
		File:        path,
	}
	if path != "" {
		if err := h.write(); err != nil {
			r.File = ""
			if failed == nil {
				failed = err
			} else {
				app.Notef("The leads were not saved: %v\n", err)
			}
		}
	}
	if err := renderReport(app, r); err != nil {
		return err
	}
	return failed
}

// spans writes a set of bands as ranges in megahertz, joining the ones that
// touch.
//
// Parameters:
//   - bands: the bands, in any order
//
// Returns:
//   - the ranges, lowest first, such as "137-150"
func spans(bands []device.Band) []string {
	bands = append([]device.Band{}, bands...)
	sort.Slice(bands, func(i, j int) bool { return bands[i].Lower < bands[j].Lower })

	joined := []device.Band{}
	for _, b := range bands {
		if n := len(joined); n > 0 && joined[n-1].Upper >= b.Lower {
			joined[n-1].Upper = b.Upper
			continue
		}
		joined = append(joined, b)
	}

	out := make([]string, 0, len(joined))
	for _, b := range joined {
		out = append(out, strconv.FormatFloat(b.Lower.MHz(), 'f', -1, 64)+"-"+
			strconv.FormatFloat(b.Upper.MHz(), 'f', -1, 64))
	}
	return out
}

// turn searches one band, then does what is due.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - b: the band to search
//   - until: when to leave it, finished or not
//
// Returns:
//   - error if the receiver has stopped, or the scanner cannot be worked
func (h *hunter) turn(ctx context.Context, b device.Band, until time.Time) error {
	if err := h.search(ctx, b, until); err != nil {
		return err
	}
	return h.betweenBands(ctx)
}

// unsearched lists what this hunt did not get all the way through.
//
// Returns:
//   - the ranges in megahertz, lowest first, empty when there are none
func (h *hunter) unsearched() []string {
	left := []device.Band{}
	for _, kind := range [][]device.Band{voiceBands, otherBands, broadcastBands} {
		for _, b := range kind {
			if !h.searched[b] {
				left = append(left, b)
			}
		}
	}
	return spans(left)
}

// wait sleeps for a while, or until the context is done.
//
// Parameters:
//   - ctx: context that cuts the wait short
//   - d: how long to wait
func wait(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

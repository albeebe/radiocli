// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hunt

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
)

// check parks on one frequency to see whether anything is there, and leaves as
// soon as it knows.
//
// Any tone is left alone. The scanner can still be showing the last one it read
// when it lands, and this does not stay long enough to tell.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - f: the frequency to check
//
// Returns:
//   - what was there
//   - error if the scanner cannot be worked
func (h *hunter) check(ctx context.Context, f device.Frequency) (visit, error) {
	v := visit{at: f}
	if err := h.tune(ctx, f, false); err != nil {
		return v, err
	}
	for began := now(); now().Sub(began) < checkWait; {
		r, err := h.read(ctx)
		if err != nil {
			return v, err
		}
		if !r.searching {
			if err := h.stray(ctx, nil); err != nil {
				return v, err
			}
			if err := h.tune(ctx, f, false); err != nil {
				return v, err
			}
			began = now()
			continue
		}
		if r.open && near(r.at, f) {
			v.take(r)
			v.tones = nil
			h.opened()
			return v, nil
		}
	}
	return v, nil
}

// finish notes that a band has been gone right through.
//
// Parameters:
//   - b: the band
func (h *hunter) finish(b device.Band) {
	delete(h.from, b)
	h.searched[b] = true
	h.strays = 0
}

// near reports whether two readings are of one frequency.
//
// Parameters:
//   - a: one frequency
//   - b: the other
//
// Returns:
//   - true when they are within sameSignal of each other
func near(a, b device.Frequency) bool {
	return a-b <= sameSignal && b-a <= sameSignal
}

// noise reports whether a frequency is one where the scanner hears itself.
//
// Parameters:
//   - f: the frequency to look up
//
// Returns:
//   - true when it fits a noise pattern and is not a weather channel
func noise(f device.Frequency) bool {
	if weather(f) {
		return false
	}
	for _, p := range noisePatterns {
		// How far f is from the nearest frequency the pattern names.
		off := (f-p.offset+p.every/2)%p.every - p.every/2
		if off <= p.width && -off <= p.width {
			return true
		}
	}
	return false
}

// opened notes that the receiver heard something, which proves that it can.
func (h *hunter) opened() {
	h.lastOpen = now()
	h.heardAny = true
	h.unproven = false
}

// read asks the scanner what it is doing, after the pause that keeps the asking
// from slowing the search.
//
// A reading can be lost to a busy port, so it is asked again before giving up.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//
// Returns:
//   - what the scanner said
//   - error if it would not answer, or ctx was cancelled
func (h *hunter) read(ctx context.Context) (reading, error) {
	var last error
	for try := 0; try < failedReads; try++ {
		pause(ctx, pollGap)
		info, err := h.client.ScannerInfo(ctx)
		if ctx.Err() != nil {
			return reading{}, ctx.Err()
		}
		if err != nil {
			last = err
			continue
		}

		r := reading{when: now(), searching: strings.HasPrefix(info.Mode, quickSearch)}
		if !r.searching {
			return r, nil
		}
		if r.at, err = device.ParseFrequency(info.Search.Frequency); err != nil {
			last = err
			continue
		}
		r.modulation = info.Search.Modulation
		r.held = info.Search.Held == "On"
		if r.open = info.Property.Unmuted(); r.open {
			// A tone under 100 Hz comes padded, as in "CTCSS  77.0Hz".
			r.tone = strings.Join(strings.Fields(info.Search.Tone), " ")
			r.digital = info.Property.Decoding()
			if level, err := strconv.Atoi(strings.TrimSpace(info.Property.RSSI)); err == nil && level > noSignal {
				r.signal = &level
			}
		}
		return r, nil
	}
	return reading{}, fmt.Errorf("the scanner stopped answering: %w", last)
}

// search runs up one band, staying a while on whatever stops it.
//
// The scanner does not stop at the top of a band. It searches on into the next,
// or comes round to the bottom, and either one is a reading outside the band.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - b: the band to search
//   - until: when to leave it, finished or not
//
// Returns:
//   - error if the scanner cannot be worked
func (h *hunter) search(ctx context.Context, b device.Band, until time.Time) error {
	start := max(b.Lower, h.from[b])
	if err := h.tune(ctx, start, true); err != nil {
		return err
	}

	var (
		arrived bool             // Whether it has been seen in the band since it was last sent there
		astray  int              // How many readings have been outside it before that
		at      device.Frequency // The frequency of the last reading
		since   time.Time        // When it was first seen there
		reads   int              // How many readings in a row have said so
	)
	// again sends it off from f, forgetting what it was on.
	again := func(f device.Frequency) error {
		start, arrived, astray, at = f, false, 0, 0
		return h.tune(ctx, f, true)
	}

	for now().Before(until) {
		r, err := h.read(ctx)
		if err != nil {
			return err
		}

		switch {
		case !r.searching, r.held && now().Sub(h.started) > holdGrace:
			if err := h.stray(ctx, nil); err != nil {
				return err
			}
			if err := again(max(start, at)); err != nil {
				return err
			}
			continue
		case r.held:
			continue
		case r.at < start-slack || r.at > b.Upper:
			if arrived {
				h.finish(b)
				return nil
			}
			if astray++; astray >= startReads {
				if err := h.stray(ctx, nil); err != nil {
					return err
				}
				if err := again(start); err != nil {
					return err
				}
			}
			continue
		}

		arrived = true
		if r.at != at {
			at, since, reads = r.at, r.when, 1
			continue
		}
		if reads++; reads < stopReads || r.when.Sub(since) < stopTime {
			continue
		}

		if !h.skip(at) {
			v, err := h.stay(ctx, r, since)
			if err != nil {
				return err
			}
			if v.heard || !v.left {
				h.note(v)
			}
			if v.left {
				// The search often pauses for a moment and goes on by itself.
				// Sending it on would only cost time.
				start, at = max(start, at), 0
				continue
			}
		}
		// Never back to where it was sent from, or a signal just below that
		// would stop it there for good.
		next := max(at, start) + hopSize
		if next > b.Upper {
			h.finish(b)
			return nil
		}
		if err := again(next); err != nil {
			return err
		}
	}
	h.from[b] = max(start, at)
	return nil
}

// skip reports whether a frequency that has stopped the search is not worth
// staying on.
//
// Parameters:
//   - f: the frequency
//
// Returns:
//   - true for the scanner's own noise, a lead already heard enough, and a
//     frequency that has lately stopped the search for nothing several times
func (h *hunter) skip(f device.Frequency) bool {
	if noise(f) {
		return true
	}
	if l := h.book.find(f); l != nil && l.Heard >= heardEnough {
		return true
	}
	s := h.silent[f]
	return s.times >= silentEnough && now().Sub(s.last) < silentFor
}

// stay listens to what the search stopped on for as long as there is something
// to learn.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - r: the reading that showed it had stopped
//   - since: when it stopped
//
// Returns:
//   - what was there
//   - error if the scanner cannot be read
func (h *hunter) stay(ctx context.Context, r reading, since time.Time) (visit, error) {
	v := visit{at: r.at, modulation: r.modulation}
	limit := firstStay
	if l := h.book.find(r.at); l != nil && len(l.Tones) > 0 {
		limit = laterStay
	}

	var first, last time.Time // When the receiver opened, and was last open
	for {
		// It went on by itself, or somebody took it elsewhere.
		if !r.searching || !near(r.at, v.at) {
			v.left = true
			return v, nil
		}
		if r.open {
			if !v.heard {
				first = r.when
			}
			last = r.when
			v.take(r)
			h.opened()
		}

		open := r.when.Sub(first)
		switch {
		case !v.heard:
			if r.when.Sub(since) >= silentWait {
				return v, nil
			}
		case r.when.Sub(last) >= closedWait, open >= limit, len(v.tones) > 0 && open >= toneStay:
			return v, nil
		}

		var err error
		if r, err = h.read(ctx); err != nil {
			return v, err
		}
	}
}

// stray deals with the scanner being somewhere other than the search, which is
// what somebody pressing its keys looks like.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - cause: what the scanner refused with, nil when it was only found elsewhere
//
// Returns:
//   - error once it has happened too often to go on, or ctx was cancelled
//
// Errors:
//   - errTaken: when the scanner answers but will not stay in the search
func (h *hunter) stray(ctx context.Context, cause error) error {
	if h.strays++; h.strays > maxStrays {
		if cause != nil && !errors.Is(cause, device.ErrRejected) {
			return fmt.Errorf("the scanner stopped answering: %w", cause)
		}
		return errTaken
	}
	// A failure here shows up again in what is tried next, which counts it.
	_, _ = menus.Leave(ctx, h.client)
	return ctx.Err()
}

// take adds one reading of an open receiver to a visit.
//
// Parameters:
//   - r: the reading
func (v *visit) take(r reading) {
	v.heard = true
	v.modulation = r.modulation
	if r.tone != "" && !slices.Contains(v.tones, r.tone) {
		v.tones = append(v.tones, r.tone)
	}
	if r.digital != "" {
		v.digital = r.digital
	}
	if r.signal != nil && (v.signal == nil || *r.signal > *v.signal) {
		v.signal = r.signal
	}
}

// tune puts the scanner on a frequency, parked or searching upward from it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - f: the frequency
//   - moving: whether to set the search going
//
// Returns:
//   - error if the scanner will not go there
func (h *hunter) tune(ctx context.Context, f device.Frequency, moving bool) error {
	for {
		err := h.client.QuickSearchHold(ctx, f)
		if err == nil && moving {
			err = h.client.PressKey(ctx, device.KeySoft3, device.KeyPress)
		}
		if err == nil {
			h.started = now()
			return nil
		}
		if err := h.stray(ctx, err); err != nil {
			return err
		}
	}
}

// weather reports whether a frequency is a weather channel.
//
// Parameters:
//   - f: the frequency to look up
//
// Returns:
//   - true when it is one
func weather(f device.Frequency) bool {
	return slices.ContainsFunc(weatherChannels, func(w device.Frequency) bool { return near(w, f) })
}

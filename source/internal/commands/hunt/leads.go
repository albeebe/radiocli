// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hunt

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// find looks up the lead for a frequency.
//
// In a broadcast band, anywhere in a station's channel is that station.
//
// Parameters:
//   - f: the frequency
//
// Returns:
//   - the nearest lead that is the same signal, or nil when there is none
func (b *book) find(f device.Frequency) *lead {
	if channel := station(f); channel != 0 {
		for _, l := range b.Leads {
			if station(l.at) == channel {
				return l
			}
		}
		return nil
	}

	var best *lead
	for _, l := range b.Leads {
		if near(l.at, f) && (best == nil || max(l.at-f, f-l.at) < max(best.at-f, f-best.at)) {
			best = l
		}
	}
	return best
}

// hear adds one hearing to a lead.
//
// Parameters:
//   - v: what was heard
func (l *lead) hear(v visit) {
	l.live = true
	l.LastHeard = now().Truncate(time.Second)
	l.Modulation = v.modulation
	for _, tone := range v.tones {
		if !slices.Contains(l.Tones, tone) {
			l.Tones = append(l.Tones, tone)
		}
	}
	if v.digital != "" {
		l.Digital = v.digital
	}
	if v.signal != nil && (l.Signal == nil || *v.signal > *l.Signal) {
		l.Signal = v.signal
	}
}

// load reads a saved file.
//
// A file that cannot be read in full is an error rather than a fresh start,
// because the hunt is about to write over it.
//
// Parameters:
//   - path: the file, empty for none
//
// Returns:
//   - what it holds, empty when there is no such file
//   - error if it is there but is not one of these
func load(path string) (*book, error) {
	b := &book{Version: bookVersion, Leads: []*lead{}}
	if path == "" {
		return b, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the saved leads: %w", err)
	}

	b = &book{}
	if err := json.Unmarshal(data, b); err != nil {
		return nil, fmt.Errorf("%s does not hold saved leads: name another file with --save: %w", path, err)
	}
	if b.Version != bookVersion {
		return nil, fmt.Errorf("%s does not hold leads this version can read: name another file with --save", path)
	}
	if b.Other < 0 || b.Other >= len(otherBands) || b.Broadcast < 0 || b.Broadcast >= len(broadcastBands) {
		b.Other, b.Broadcast = 0, 0
	}
	for i, l := range b.Leads {
		if l == nil {
			return nil, fmt.Errorf("%s is damaged: lead %d is empty", path, i+1)
		}
		if l.at, err = device.ParseFrequency(l.Frequency); err != nil {
			return nil, fmt.Errorf("%s is damaged: lead %d: %w", path, i+1, err)
		}
		if l.Tones == nil {
			l.Tones = []string{}
		}
		l.rate()
	}
	return b, nil
}

// note adds a stop to what is known, and says so when it is something new.
//
// Parameters:
//   - v: what was found there
func (h *hunter) note(v visit) {
	if !v.heard {
		s := h.silent[v.at]
		h.silent[v.at] = silence{times: s.times + 1, last: now()}
		return
	}

	l := h.book.find(v.at)
	isNew := l == nil
	if isNew {
		l = &lead{
			Frequency:  strconv.FormatFloat(v.at.MHz(), 'f', 6, 64) + "MHz",
			Tones:      []string{},
			FirstHeard: now().Truncate(time.Second),
			at:         v.at,
		}
		h.book.Leads = append(h.book.Leads, l)
	}
	l.Heard++
	l.hear(v)
	l.tried = now()
	l.rate()

	if isNew {
		parts := append([]string{l.Frequency}, l.Tones...)
		if l.Digital != "" {
			parts = append(parts, l.Digital)
		}
		h.app.Notef("Heard %s.\n", strings.Join(parts, ", "))
	}
}

// ranked puts the leads in the order they are worth looking at.
//
// Returns:
//   - the leads, likeliest to be voice first, then busiest, then lowest
func (b *book) ranked() []*lead {
	out := append([]*lead{}, b.Leads...)
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.score != y.score {
			return x.score > y.score
		}
		if busy, other := x.Heard+x.Answered, y.Heard+y.Answered; busy != other {
			return busy > other
		}
		return x.at < y.at
	})
	return out
}

// rate works out a lead's pattern, how likely it is to be voice, and why.
//
// The rules are a judgement and have not been checked by listening. Against the
// scanner's own database, leads in the voice bands matched a known channel about
// twice as often as chance would have it, and so did ones with a tone.
func (l *lead) rate() {
	missed := l.Checked - l.Answered
	switch {
	case l.Checked < enoughChecks:
		l.Pattern = patternUnknown
	case missed*constantMiss <= l.Checked:
		l.Pattern = patternConstant
	default:
		l.Pattern = patternIntermittent
	}

	l.score, l.Reasons = 0, []string{}
	because := func(points int, reason string) {
		l.score += points
		l.Reasons = append(l.Reasons, reason)
	}
	voice := slices.ContainsFunc(voiceBands, func(b device.Band) bool { return l.at >= b.Lower && l.at <= b.Upper })

	switch {
	case weather(l.at):
		because(highScore, reasonWeather)
	case voice:
		because(1, reasonVoiceBand)
	case station(l.at) != 0:
		because(0, reasonBroadcast)
	}
	switch {
	case len(l.Tones) >= noisyTones:
		because(-1, reasonToneMoves)
	case len(l.Tones) > 0:
		because(1, reasonTone)
	}
	switch {
	case voiceFormats[l.Digital]:
		because(2, reasonDigital)
	case l.Digital == digitalData:
		because(-2, reasonData)
	}
	if l.Pattern == patternIntermittent {
		because(1, reasonComesGoes)
	}
	if len(l.Reasons) == 0 {
		l.Reasons = append(l.Reasons, reasonNothing)
	}

	switch {
	case l.score >= highScore:
		l.Likelihood = likelihoodHigh
	case l.score >= mediumScore:
		l.Likelihood = likelihoodMedium
	default:
		l.Likelihood = likelihoodLow
	}
}

// save brings the file up to date during a hunt. A failure is mentioned once and
// tried again later, because a full disk is no reason to stop looking.
func (h *hunter) save() {
	h.saved = now()
	err := h.write()
	if err != nil && !h.saveFailed {
		h.app.Notef("The leads could not be saved, and it will be tried again: %v\n", err)
	}
	h.saveFailed = err != nil
}

// station finds the broadcast channel a frequency is part of.
//
// Parameters:
//   - f: the frequency
//
// Returns:
//   - the bottom of the channel, or zero when it is not in a broadcast band
func station(f device.Frequency) device.Frequency {
	for _, s := range stations {
		if f >= s.band.Lower && f < s.band.Upper {
			return f - (f-s.band.Lower)%s.width
		}
	}
	return 0
}

// write puts everything known into the file.
//
// It is written beside the file and moved over it, so that a hunt cut off in the
// middle leaves the last good one.
//
// Returns:
//   - error if it cannot be written
func (h *hunter) write() error {
	out := *h.book
	out.Leads = h.book.ranked()
	data, err := marshalJSON(out, "", "  ")
	if err != nil {
		return fmt.Errorf("saving the leads: %w", err)
	}
	if err := writeTemp(h.path, append(data, '\n')); err != nil {
		return fmt.Errorf("saving the leads: %w", err)
	}
	return nil
}

// writeBeside writes a file whole, or leaves what was there.
//
// Parameters:
//   - path: the file to write
//   - data: what to put in it
//
// Returns:
//   - error if it cannot be written
func writeBeside(path string, data []byte) error {
	temp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

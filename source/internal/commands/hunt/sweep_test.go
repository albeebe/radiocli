// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hunt

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// vhf is the band these tests search, a small one so they are quick.
var vhf = device.Band{Lower: mhz(150), Upper: mhz(160)}

// far is a search well outside that band. It names an ordinary screen, so that
// leaving the search between tries does not wait for the screen to change.
var far = strings.Replace(wrote(quickSearch, mhz(868), "Off", "None", "None", "Mute", "-999"),
	"quick_search", "conventional_scan", 1)

// elsewhere makes the scanner answer as if somebody had taken it out of the
// search, from the given reading on and for as many as it says.
func elsewhere(from, count int) func(string) (string, error, bool) {
	n := 0
	return func(command string) (string, error, bool) {
		if command != "GSI" {
			return "", nil, false
		}
		n++
		return `<ScannerInfo Mode="Scan Mode" V_Screen="conventional_scan"/>`, nil, n >= from && n < from+count
	}
}

// Test_check covers parking on one frequency.
//
// Coverage: 100% (6 test cases covering every path)
//
// Test cases:
//   - There: a signal is heard, its strength taken, and its tone left alone
//   - Silent: an empty frequency is left after the whole wait
//   - Elsewhere: a scanner that wandered off is put back
//   - Taken: one that never stays is given up on
//   - Refused: so is one that will not tune, at the start or when put back
//   - Gone: a scanner that stops answering is an error
func Test_check(t *testing.T) {
	// Verify a signal that is there.
	t.Run("There", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.55), tone: "CTCSS 100.0Hz"})
		began := r.clock
		v, err := hunting(t, r).check(context.Background(), mhz(155.55))
		if err != nil || !v.heard || v.signal == nil || *v.signal != -70 || v.tones != nil || r.clock.Sub(began) > time.Second {
			t.Errorf("found %+v with error %v after %s", v, err, r.clock.Sub(began))
		}
	})

	// Verify that the whole wait is given before calling it silent.
	t.Run("Silent", func(t *testing.T) {
		r := newRadio(t)
		began := r.clock
		v, err := hunting(t, r).check(context.Background(), mhz(155.55))
		if err != nil || v.heard || r.clock.Sub(began) < checkWait {
			t.Errorf("found %+v with error %v after %s", v, err, r.clock.Sub(began))
		}
	})

	// Verify that it goes back and finishes.
	t.Run("Elsewhere", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.55)})
		r.before = elsewhere(1, 1)
		if v, err := hunting(t, r).check(context.Background(), mhz(155.55)); err != nil || !v.heard {
			t.Errorf("found %+v with error %v", v, err)
		}
	})

	// Verify that it does not fight somebody for ever.
	t.Run("Taken", func(t *testing.T) {
		r := newRadio(t)
		r.before = elsewhere(1, 1000)
		if _, err := hunting(t, r).check(context.Background(), mhz(155.55)); err != errTaken {
			t.Errorf("error = %v, want the scanner taken", err)
		}
	})

	// Verify that being refused the frequency ends it, from the second time too.
	t.Run("Refused", func(t *testing.T) {
		for _, allowed := range []int{0, 1} {
			r := newRadio(t)
			wandering := elsewhere(1, 1000)
			tunes := 0
			r.before = func(command string) (string, error, bool) {
				if strings.HasPrefix(command, "QSH,") {
					tunes++
					return "", device.ErrRejected, tunes > allowed
				}
				return wandering(command)
			}
			if _, err := hunting(t, r).check(context.Background(), mhz(155.55)); err != errTaken {
				t.Errorf("error = %v after being allowed %d, want the scanner taken", err, allowed)
			}
		}
	})

	// Verify that silence from the scanner itself is an error.
	t.Run("Gone", func(t *testing.T) {
		r := newRadio(t)
		r.before = refuse("GSI", errHiccup)
		if _, err := hunting(t, r).check(context.Background(), mhz(155.55)); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})
}

// Test_near covers deciding two readings are one signal.
//
// Coverage: 100% (1 test case covering the only path)
//
// Test cases:
//   - Spacing: the closest channels are kept apart, in either order
func Test_near(t *testing.T) {
	// Verify both sides of the line.
	t.Run("Spacing", func(t *testing.T) {
		a := mhz(155.55)
		if !near(a, a+5*device.Kilohertz) || !near(a+5*device.Kilohertz, a) {
			t.Error("a signal read a little off is taken for another")
		}
		if near(a, a+6_250) || near(a+6_250, a) {
			t.Error("neighbouring channels are taken for one")
		}
	})
}

// Test_noise covers knowing the scanner's own noise.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - Own: each pattern is recognised, below and above the frequency it names
//   - Weather: the weather channel that fits a pattern is not noise
//   - Other: an ordinary frequency is not either
func Test_noise(t *testing.T) {
	// Verify one frequency from every pattern.
	t.Run("Own", func(t *testing.T) {
		for _, f := range []float64{168, 168.0125, 455.9875, 456.1625, 455.8375, 460, 462.5, 464.9, 464.8875} {
			if !noise(mhz(f)) {
				t.Errorf("%.4f is not recognised", f)
			}
		}
	})

	// Verify that 162.500 is kept.
	t.Run("Weather", func(t *testing.T) {
		if noise(mhz(162.5)) {
			t.Error("a weather channel is skipped as noise")
		}
	})

	// Verify that real channels are kept.
	t.Run("Other", func(t *testing.T) {
		for _, f := range []float64{25, 155.55, 460.1, 769.10625} {
			if noise(mhz(f)) {
				t.Errorf("%.4f is skipped as noise", f)
			}
		}
	})
}

// Test_read covers reading what the scanner is doing.
//
// Coverage: 100% (5 test cases covering every path)
//
// Test cases:
//   - Muted: a tone shown before the receiver opens is not taken
//   - Level: the level for nothing to measure is not a strength, and a tone is
//     read without its padding
//   - Hiccups: a few lost readings are asked for again
//   - Unreadable: an answer naming no frequency is one of those, and too many
//     end it
//   - Cancelled: Ctrl-C comes back as itself
func Test_read(t *testing.T) {
	says := func(tone, digital, mute, rssi string) func(string) (string, error, bool) {
		return func(command string) (string, error, bool) {
			return wrote(quickSearch, mhz(155.55), "Off", tone, digital, mute, rssi), nil, command == "GSI"
		}
	}

	// Verify that a leftover tone is dropped.
	t.Run("Muted", func(t *testing.T) {
		r := newRadio(t)
		r.before = says("CTCSS 100.0Hz", "P25", "Mute", "-80")
		got, err := hunting(t, r).read(context.Background())
		if err != nil || got.tone != "" || got.digital != "" || got.signal != nil || got.open || got.at != mhz(155.55) {
			t.Errorf("read %+v with error %v", got, err)
		}
	})

	// Verify that the reading is otherwise whole.
	t.Run("Level", func(t *testing.T) {
		r := newRadio(t)
		r.before = says("CTCSS  77.0Hz", "None", "Unmute", "-999")
		got, err := hunting(t, r).read(context.Background())
		if err != nil || got.tone != "CTCSS 77.0Hz" || got.signal != nil || !got.open || got.modulation != "NFM" {
			t.Errorf("read %+v with error %v", got, err)
		}
	})

	// Verify that a hiccup is not the end.
	t.Run("Hiccups", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		left := failedReads - 1
		r.before = func(string) (string, error, bool) {
			left--
			return "", errHiccup, left >= 0
		}
		if _, err := h.read(context.Background()); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	// Verify that nonsense is not believed.
	t.Run("Unreadable", func(t *testing.T) {
		r := newRadio(t)
		r.before = func(string) (string, error, bool) {
			return `<ScannerInfo Mode="Quick Search" V_Screen="quick_search"/>`, nil, true
		}
		if _, err := hunting(t, r).read(context.Background()); !errors.Is(err, device.ErrFrequencyNotANumber) {
			t.Errorf("error = %v, want no frequency", err)
		}
	})

	// Verify that Ctrl-C is told from a failure.
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := hunting(t, newRadio(t)).read(ctx); err != context.Canceled {
			t.Errorf("error = %v, want it cancelled", err)
		}
	})
}

// Test_search covers one pass up a band.
//
// Coverage: 100% (12 test cases covering every path)
//
// Test cases:
//   - Pass: signals are heard in order, and the band is finished
//   - Skips: noise and leads heard enough are gone past without a stay
//   - Pauses: a search that pauses and goes on by itself is left to it
//   - AtTheTop: a signal at the very top ends the band
//   - Continues: a band left part way is taken up again there
//   - Late: readings from the band before are waited out
//   - Parked: a search that stays parked is set going again
//   - Elsewhere: a scanner that wandered off is put back where it was
//   - NeverArrives: one that never gets to the band is given up on
//   - Taken: so is one that keeps being taken out of the search
//   - Refused: and one that will not tune, at whatever point that happens
//   - Gone: a scanner that stops answering is an error, in a stay as well
func Test_search(t *testing.T) {
	later := func(r *radio) time.Time { return r.clock.Add(time.Hour) }
	heard := func(h *hunter) string {
		names := []string{}
		for _, l := range h.book.Leads {
			names = append(names, fmt.Sprintf("%s x%d", l.at, l.Heard))
		}
		return strings.Join(names, ", ")
	}

	// Verify an ordinary pass.
	t.Run("Pass", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(152.1)}, signal{at: mhz(155.55)}, signal{at: mhz(158.2), silent: true})
		h := hunting(t, r)
		if err := h.search(context.Background(), vhf, later(r)); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if got := heard(h); got != "152.1000 MHz x1, 155.5500 MHz x1" || !h.searched[vhf] || len(h.silent) != 1 {
			t.Errorf("heard %q, silent %v, finished %v", got, h.silent, h.searched[vhf])
		}
	})

	// Verify what is passed by.
	t.Run("Skips", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(156)}, signal{at: mhz(155.55)})
		h := hunting(t, r)
		for range 4 {
			if err := h.search(context.Background(), vhf, later(r)); err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
		}
		if got := heard(h); got != "155.5500 MHz x2" {
			t.Errorf("heard %q, want the signal twice and the noise never", got)
		}
	})

	// Verify that a short pause costs nothing and is not held against anything.
	t.Run("Pauses", func(t *testing.T) {
		r := newRadio(t)
		paused := r.clock.Add(300 * time.Millisecond)
		r.signals = []signal{{at: mhz(150.1), silent: true, on: func(at time.Time) bool { return at.Before(paused) }}}
		h := hunting(t, r)
		if err := h.search(context.Background(), vhf, later(r)); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if n := strings.Count(strings.Join(r.sent, " "), "QSH"); n != 1 || len(h.silent) > 0 {
			t.Errorf("sent off %d times with silent %v, want once and nothing", n, h.silent)
		}
	})

	// Verify that it does not go round again from past the end.
	t.Run("AtTheTop", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(160)})
		h := hunting(t, r)
		h.from[vhf] = mhz(159.5)
		if err := h.search(context.Background(), vhf, later(r)); err != nil || !h.searched[vhf] {
			t.Errorf("error = %v, finished %v", err, h.searched[vhf])
		}
	})

	// Verify that the second turn goes on from the first.
	t.Run("Continues", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		if err := h.search(context.Background(), vhf, r.clock.Add(5*time.Second)); err != nil || h.searched[vhf] {
			t.Fatalf("error = %v, finished %v", err, h.searched[vhf])
		}
		if left := h.from[vhf]; left < mhz(153) || left > mhz(154.5) {
			t.Fatalf("left it at %s after five seconds", left)
		}
		if err := h.search(context.Background(), vhf, later(r)); err != nil || !h.searched[vhf] || h.from[vhf] != 0 {
			t.Errorf("error = %v, finished %v, left at %s", err, h.searched[vhf], h.from[vhf])
		}
	})

	// Verify that being told of the last band does not end this one.
	t.Run("Late", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.55)})
		n := 0
		r.before = func(command string) (string, error, bool) {
			if command == "GSI" {
				n++
			}
			return wrote(quickSearch, mhz(868), "Off", "None", "None", "Mute", "-999"), nil, command == "GSI" && n < 5
		}
		h := hunting(t, r)
		if err := h.search(context.Background(), vhf, later(r)); err != nil || heard(h) != "155.5500 MHz x1" {
			t.Errorf("error = %v, heard %q", err, heard(h))
		}
	})

	// Verify that one lost key press does not leave it parked.
	t.Run("Parked", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.55)})
		lost := false
		r.before = func(command string) (string, error, bool) {
			if command == "KEY,C,P" && !lost {
				lost = true
				return "", nil, true
			}
			return "", nil, false
		}
		h := hunting(t, r)
		if err := h.search(context.Background(), vhf, later(r)); err != nil || heard(h) != "155.5500 MHz x1" {
			t.Errorf("error = %v, heard %q", err, heard(h))
		}
	})

	// Verify that it goes on from where it had got to.
	t.Run("Elsewhere", func(t *testing.T) {
		r := newRadio(t)
		r.before = elsewhere(100, 1)
		h := hunting(t, r)
		if err := h.search(context.Background(), vhf, later(r)); err != nil || !h.searched[vhf] {
			t.Fatalf("error = %v, finished %v", err, h.searched[vhf])
		}
		tunes := []string{}
		for _, command := range r.sent {
			if strings.HasPrefix(command, "QSH,") {
				tunes = append(tunes, command)
			}
		}
		if len(tunes) != 2 || tunes[1] <= "QSH,01510000" {
			t.Errorf("sent off with %v, want once more from further up", tunes)
		}
	})

	// Verify that a scanner somewhere else for good is not waited for.
	t.Run("NeverArrives", func(t *testing.T) {
		r := newRadio(t)
		r.before = func(command string) (string, error, bool) {
			return far, nil, command == "GSI"
		}
		if err := hunting(t, r).search(context.Background(), vhf, later(r)); err != errTaken {
			t.Errorf("error = %v, want the scanner taken", err)
		}
	})

	// Verify that it does not fight somebody for ever.
	t.Run("Taken", func(t *testing.T) {
		r := newRadio(t)
		r.before = elsewhere(1, 1000)
		if err := hunting(t, r).search(context.Background(), vhf, later(r)); err != errTaken {
			t.Errorf("error = %v, want the scanner taken", err)
		}
	})

	// Verify each place a search is sent off from.
	t.Run("Refused", func(t *testing.T) {
		for name, test := range map[string]struct {
			allowed int
			signals []signal
			before  func(string) (string, error, bool)
		}{
			"at the start":      {0, nil, nil},
			"after a stop":      {1, []signal{{at: mhz(152.1)}}, nil},
			"after being taken": {1, nil, elsewhere(5, 1)},
			"when never arrived": {1, nil, func(c string) (string, error, bool) {
				return far, nil, c == "GSI"
			}},
		} {
			r := newRadio(t, test.signals...)
			tunes := 0
			r.before = func(command string) (string, error, bool) {
				if strings.HasPrefix(command, "QSH,") {
					tunes++
					return "", device.ErrRejected, tunes > test.allowed
				}
				if test.before != nil {
					return test.before(command)
				}
				return "", nil, false
			}
			if err := hunting(t, r).search(context.Background(), vhf, later(r)); err != errTaken {
				t.Errorf("error = %v %s, want the scanner taken", err, name)
			}
		}
	})

	// Verify that the scanner going away is not taken for a finished band.
	t.Run("Gone", func(t *testing.T) {
		for _, reads := range []int{0, 40} {
			r := newRadio(t, signal{at: mhz(150.1)})
			n := 0
			r.before = func(command string) (string, error, bool) {
				if command == "GSI" {
					n++
				}
				return "", errHiccup, command == "GSI" && n > reads/4
			}
			h := hunting(t, r)
			if err := h.search(context.Background(), vhf, later(r)); !errors.Is(err, errHiccup) || h.searched[vhf] {
				t.Errorf("error = %v, finished %v", err, h.searched[vhf])
			}
		}
	})
}

// Test_skip covers what the search does not stay for.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - Noise: the scanner's own noise
//   - Known: a lead heard twice, and not one heard once
//   - Silent: a frequency that keeps stopping it for nothing, for half an hour
func Test_skip(t *testing.T) {
	// Verify the scanner's own.
	t.Run("Noise", func(t *testing.T) {
		if !hunting(t, newRadio(t)).skip(mhz(168)) {
			t.Error("stays on the scanner's own noise")
		}
	})

	// Verify that the second hearing is still wanted.
	t.Run("Known", func(t *testing.T) {
		h := hunting(t, newRadio(t))
		h.book.Leads = []*lead{{at: mhz(155.55), Heard: 1}, {at: mhz(152.1), Heard: heardEnough}}
		if h.skip(mhz(155.55)) || !h.skip(mhz(152.1)) {
			t.Error("want the lead heard once and not the one heard twice")
		}
	})

	// Verify that it is given another chance.
	t.Run("Silent", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		for n := 1; n <= silentEnough; n++ {
			if h.skip(mhz(155.55)) {
				t.Fatalf("given up on after %d", n-1)
			}
			h.note(visit{at: mhz(155.55)})
		}
		if !h.skip(mhz(155.55)) {
			t.Error("stays on a frequency that never has anything on it")
		}
		r.clock = r.clock.Add(silentFor)
		if h.skip(mhz(155.55)) {
			t.Error("given up on for good")
		}
	})
}

// Test_stay covers how long a stop is given.
//
// Coverage: 100% (6 test cases covering every path)
//
// Test cases:
//   - NoTone: a signal with no tone gets the full three seconds
//   - Tone: one whose tone is read gets a second
//   - KnownTone: one whose tone is known, and is not read again, gets between
//   - Ends: one that stops is left soon after
//   - MovedOn: a search that goes on by itself is not waited for
//   - Gone: a scanner that stops answering is an error
func Test_stay(t *testing.T) {
	stop := func(t *testing.T, r *radio, h *hunter) (visit, time.Duration, error) {
		t.Helper()
		if err := h.tune(context.Background(), mhz(155.55), true); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		first, err := h.read(context.Background())
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		v, err := h.stay(context.Background(), first, first.when)
		return v, r.clock.Sub(first.when), err
	}

	// Verify the length of each kind of stay. The receiver opens after 0.4 s.
	for _, test := range []struct {
		name, tone string
		known      bool
		want       time.Duration
		tones      []string
	}{
		{"NoTone", "", false, firstStay, nil},
		{"Tone", "DCS 703", false, toneStay, []string{"DCS 703"}},
		{"KnownTone", "", true, laterStay, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRadio(t, signal{at: mhz(155.55), tone: test.tone})
			h := hunting(t, r)
			if test.known {
				h.book.Leads = []*lead{{at: mhz(155.55), Tones: []string{"DCS 703"}}}
			}
			v, took, err := stop(t, r, h)
			if err != nil || !v.heard || !reflect.DeepEqual(v.tones, test.tones) {
				t.Errorf("found %+v with error %v", v, err)
			}
			if took < test.want || took > test.want+500*time.Millisecond {
				t.Errorf("stayed %s, want about %s", took, test.want)
			}
		})
	}

	// Verify that the search is not kept by a signal that has gone, while the
	// scanner itself sits waiting for it to come back.
	t.Run("Ends", func(t *testing.T) {
		r := newRadio(t)
		ends := r.clock.Add(700 * time.Millisecond)
		r.before = func(command string) (string, error, bool) {
			mute := "Mute"
			if r.clock.Before(ends) {
				mute = "Unmute"
			}
			return wrote(quickSearch, mhz(155.55), "Off", "None", "None", mute, "-80"), nil, command == "GSI"
		}
		v, took, err := stop(t, r, hunting(t, r))
		if err != nil || !v.heard || v.left || took > 700*time.Millisecond+closedWait+50*time.Millisecond {
			t.Errorf("found %+v with error %v after %s", v, err, took)
		}
	})

	// Verify that there is nothing to wait for.
	t.Run("MovedOn", func(t *testing.T) {
		r := newRadio(t)
		if v, took, err := stop(t, r, hunting(t, r)); err != nil || v.heard || !v.left || took >= silentWait {
			t.Errorf("found %+v with error %v after %s", v, err, took)
		}
	})

	// Verify that a failure is passed on.
	t.Run("Gone", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.55)})
		n := 0
		r.before = func(command string) (string, error, bool) {
			if command == "GSI" {
				n++
			}
			return "", errHiccup, n > 3
		}
		if _, _, err := stop(t, r, hunting(t, r)); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})
}

// Test_stray covers finding the scanner somewhere else.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - Taken: somebody using the scanner is named as the reason
//   - Gone: a scanner that has gone is not blamed on anybody
//   - Cancelled: Ctrl-C is passed on
func Test_stray(t *testing.T) {
	// Verify how many times, and which error.
	for name, test := range map[string]struct{ cause, want error }{
		"Taken": {device.ErrRejected, errTaken}, "Gone": {errHiccup, errHiccup},
	} {
		t.Run(name, func(t *testing.T) {
			h := hunting(t, newRadio(t))
			for n := 1; n <= maxStrays; n++ {
				if err := h.stray(context.Background(), test.cause); err != nil {
					t.Fatalf("gave up after %d: %v", n, err)
				}
			}
			if err := h.stray(context.Background(), test.cause); !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
		})
	}

	// Verify that it is not tried again after Ctrl-C.
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := hunting(t, newRadio(t)).stray(ctx, nil); err != context.Canceled {
			t.Errorf("error = %v, want it cancelled", err)
		}
	})
}

// Test_take covers adding readings to a visit.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Gathers: each tone is kept once, and the strongest level wins
func Test_take(t *testing.T) {
	// Verify what is left after several.
	t.Run("Gathers", func(t *testing.T) {
		weak, strong := -90, -60
		var v visit
		for _, r := range []reading{
			{tone: "DCS 703", signal: &weak}, {tone: "DCS 703", signal: &strong, digital: "P25"},
			{tone: "DCS 023", signal: &weak}, {modulation: "FM"},
		} {
			v.take(r)
		}
		if !v.heard || !reflect.DeepEqual(v.tones, []string{"DCS 703", "DCS 023"}) || *v.signal != strong ||
			v.digital != "P25" || v.modulation != "FM" {
			t.Errorf("came to %+v", v)
		}
	})
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hunt

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// Test_find covers looking a lead up.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - Nearest: the closer of two candidates is the one
//   - Station: in a broadcast band the whole channel is one lead
//   - None: a frequency near nothing has no lead
func Test_find(t *testing.T) {
	b := &book{Leads: []*lead{{at: mhz(155.55)}, {at: mhz(155.55) + 6_250}}}

	// Verify that channels side by side are told apart.
	t.Run("Nearest", func(t *testing.T) {
		if got := b.find(mhz(155.55) + 5_000); got != b.Leads[1] {
			t.Errorf("found %+v, want the one above", got)
		}
		if got := b.find(mhz(155.55) + 1_000); got != b.Leads[0] {
			t.Errorf("found %+v, want the one below", got)
		}
	})

	// Verify that a broadcast is one lead wherever in its channel it stopped.
	t.Run("Station", func(t *testing.T) {
		b := &book{Leads: []*lead{{at: mhz(101.3)}, {at: mhz(54.1)}}}
		if got := b.find(mhz(59.9)); got != b.Leads[1] {
			t.Errorf("found %+v, want the station", got)
		}
		if got := b.find(mhz(60.1)); got != nil {
			t.Errorf("found %+v, want nothing in the next channel", got)
		}
	})

	// Verify that nothing is made up.
	t.Run("None", func(t *testing.T) {
		if got := b.find(mhz(155.6)); got != nil {
			t.Errorf("found %+v, want nothing", got)
		}
	})
}

// Test_hear covers adding a hearing to a lead.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Gathers: a new tone is added, a known one is not, and the strongest wins
func Test_hear(t *testing.T) {
	// Verify what two hearings leave.
	t.Run("Gathers", func(t *testing.T) {
		newRadio(t)
		weak, strong := -90, -60
		l := &lead{Tones: []string{"DCS 703"}}
		l.hear(visit{modulation: "NFM", tones: []string{"DCS 703", "DCS 023"}, digital: "P25", signal: &strong})
		l.hear(visit{modulation: "NFM", signal: &weak})
		if !reflect.DeepEqual(l.Tones, []string{"DCS 703", "DCS 023"}) || *l.Signal != strong || l.Digital != "P25" ||
			!l.live || !l.LastHeard.Equal(now()) {
			t.Errorf("came to %+v", *l)
		}
	})
}

// Test_load covers reading the file.
//
// Coverage: 100% (9 test cases covering every path)
//
// Test cases:
//   - NoPath: without a file there is nothing known
//   - Missing: nor when the file is not there yet
//   - RoundTrip: what was written is read back, ratings included
//   - Moved: a place in the bands that no longer exists starts again
//   - Unreadable: a file that cannot be opened is an error
//   - NotJSON: so is one holding something else
//   - Version: and one with another layout
//   - EmptyLead: and one with a hole in it
//   - BadFrequency: and one with a frequency that is not one
func Test_load(t *testing.T) {
	// Verify the two ways of starting afresh.
	for _, name := range []string{"NoPath", "Missing"} {
		t.Run(name, func(t *testing.T) {
			path := ""
			if name == "Missing" {
				path = filepath.Join(t.TempDir(), "leads.json")
			}
			if b, err := load(path); err != nil || b.Version != bookVersion || b.Leads == nil || len(b.Leads) > 0 {
				t.Errorf("loaded %+v with error %v", b, err)
			}
		})
	}

	// Verify that a hunt can be carried on from.
	t.Run("RoundTrip", func(t *testing.T) {
		h := hunting(t, newRadio(t))
		h.path = filepath.Join(t.TempDir(), "leads.json")
		h.book.Other = 3
		h.note(visit{at: mhz(155.5375), heard: true, modulation: "NFM", tones: []string{"NAC 293h"}, digital: "P25"})
		if err := h.write(); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		b, err := load(h.path)
		if err != nil || b.Other != 3 || len(b.Leads) != 1 {
			t.Fatalf("loaded %+v with error %v", b, err)
		}
		got, want := *b.Leads[0], *h.book.Leads[0]
		if got.live || !got.tried.IsZero() {
			t.Error("a lead from the file passes for one heard in this hunt")
		}
		got.live, got.tried = want.live, want.tried
		if !reflect.DeepEqual(got, want) {
			t.Errorf("read back %+v, want %+v", got, want)
		}
	})

	holding := func(t *testing.T, text string) (string, error) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "leads.json")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := load(path)
		if err == nil && (b.Other != 0 || b.Broadcast != 0 || len(b.Leads) != 1 || b.Leads[0].Tones == nil) {
			t.Errorf("loaded %+v", b)
		}
		return path, err
	}

	// Verify that an impossible place is not used as an index.
	t.Run("Moved", func(t *testing.T) {
		for _, place := range []string{`"other":99`, `"other":-1`, `"broadcast":99`, `"broadcast":-1`} {
			if _, err := holding(t, `{"version":1,`+place+`,"leads":[{"frequency":"155.550000MHz"}]}`); err != nil {
				t.Errorf("expected no error with %s, got: %v", place, err)
			}
		}
	})

	// Verify that a directory is not mistaken for a missing file.
	t.Run("Unreadable", func(t *testing.T) {
		if _, err := load(t.TempDir()); err == nil || !strings.Contains(err.Error(), "reading the saved leads") {
			t.Errorf("error = %v, want it unreadable", err)
		}
	})

	// Verify that nothing it does not understand is taken for a fresh start.
	for _, test := range []struct{ name, text, want string }{
		{"NotJSON", "notes", "does not hold saved leads"},
		{"Version", "{}", "this version can read"},
		{"EmptyLead", `{"version":1,"leads":[null]}`, "lead 1 is empty"},
		{"BadFrequency", `{"version":1,"leads":[{"frequency":"channel 5"}]}`, "lead 1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if path, err := holding(t, test.text); err == nil || !strings.Contains(err.Error(), test.want) ||
				!strings.Contains(err.Error(), path) {
				t.Errorf("error = %v, want it to name the file and say %q", err, test.want)
			}
		})
	}
}

// Test_note covers adding a stop to what is known.
//
// Coverage: 100% (2 test cases covering every path)
//
// Test cases:
//   - Silent: a stop with nothing there is counted and makes no lead
//   - Heard: the second hearing adds to the first
func Test_note(t *testing.T) {
	// Verify that nothing is reported.
	t.Run("Silent", func(t *testing.T) {
		h := hunting(t, newRadio(t))
		h.note(visit{at: mhz(155.55)})
		if h.silent[mhz(155.55)].times != 1 || len(h.book.Leads) > 0 {
			t.Errorf("silent %v and leads %v", h.silent, h.book.Leads)
		}
	})

	// Verify that one signal makes one lead.
	t.Run("Heard", func(t *testing.T) {
		h := hunting(t, newRadio(t))
		h.note(visit{at: mhz(155.55), heard: true, modulation: "NFM"})
		h.note(visit{at: mhz(155.55) + 2_500, heard: true, modulation: "NFM"})
		if len(h.book.Leads) != 1 || h.book.Leads[0].Heard != 2 || h.book.Leads[0].Frequency != "155.550000MHz" {
			t.Errorf("leads %+v", h.book.Leads)
		}
	})
}

// Test_ranked covers the order of the answer.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Order: likelihood first, then how often it was heard, then frequency
func Test_ranked(t *testing.T) {
	// Verify each rule against the one before it.
	t.Run("Order", func(t *testing.T) {
		b := &book{Leads: []*lead{
			{at: 5, score: 1, Heard: 1}, {at: 2, score: 1, Heard: 1}, {at: 9, score: 3}, {at: 7, score: 1, Heard: 1, Answered: 4},
		}}
		got := []device.Frequency{}
		for _, l := range b.ranked() {
			got = append(got, l.at)
		}
		if want := []device.Frequency{9, 7, 2, 5}; !reflect.DeepEqual(got, want) {
			t.Errorf("ranked %v, want %v", got, want)
		}
	})
}

// Test_rate covers judging a lead.
//
// Coverage: 100% (2 test cases covering every path)
//
// Test cases:
//   - Pattern: how many misses still leave a lead constant
//   - Likelihood: what each kind of evidence comes to
func Test_rate(t *testing.T) {
	// Verify that the odd miss is forgiven and more is not.
	t.Run("Pattern", func(t *testing.T) {
		for _, test := range []struct {
			checked, answered int
			want              string
		}{
			{2, 2, patternUnknown}, {3, 3, patternConstant}, {3, 2, patternIntermittent}, {10, 9, patternConstant}, {9, 0, patternIntermittent},
		} {
			l := &lead{at: mhz(155.55), Checked: test.checked, Answered: test.answered}
			if l.rate(); l.Pattern != test.want {
				t.Errorf("%d of %d is %s, want %s", test.answered, test.checked, l.Pattern, test.want)
			}
		}
	})

	// Verify the evidence, and that there is always a reason.
	t.Run("Likelihood", func(t *testing.T) {
		for _, test := range []struct {
			lead    lead
			want    string
			reasons []string
		}{
			{lead{at: mhz(162.55)}, likelihoodHigh, []string{reasonWeather}},
			{lead{at: mhz(155.55)}, likelihoodMedium, []string{reasonVoiceBand}},
			{lead{at: mhz(155.55), Digital: "P25"}, likelihoodHigh, []string{reasonVoiceBand, reasonDigital}},
			{lead{at: mhz(155.55), Digital: digitalData}, likelihoodLow, []string{reasonVoiceBand, reasonData}},
			{lead{at: mhz(155.55), Tones: []string{"a"}, Checked: 3}, likelihoodHigh, []string{reasonVoiceBand, reasonTone, reasonComesGoes}},
			{lead{at: mhz(155.55), Tones: []string{"a", "b", "c"}}, likelihoodLow, []string{reasonVoiceBand, reasonToneMoves}},
			{lead{at: mhz(101.1)}, likelihoodLow, []string{reasonBroadcast}},
			{lead{at: mhz(300.1)}, likelihoodLow, []string{reasonNothing}},
		} {
			l := test.lead
			if l.rate(); l.Likelihood != test.want || !reflect.DeepEqual(l.Reasons, test.reasons) {
				t.Errorf("%s is %s for %v, want %s for %v", l.at, l.Likelihood, l.Reasons, test.want, test.reasons)
			}
		}
	})
}

// Test_save covers keeping the file up to date during a hunt.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Trouble: a failure is mentioned once, and again only after it had worked
func Test_save(t *testing.T) {
	// Verify that a full disk does not fill the screen as well.
	t.Run("Trouble", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		app, _, notes := quiet(t, r)
		h.app = app
		h.path = filepath.Join(t.TempDir(), "leads.json")
		real := writeTemp
		t.Cleanup(func() { writeTemp = real })
		for _, works := range []bool{false, false, true, false} {
			writeTemp = func(string, []byte) error { return errHiccup }
			if works {
				writeTemp = real
			}
			h.save()
		}
		if n := strings.Count(notes.String(), "could not be saved"); n != 2 {
			t.Errorf("mentioned %d times, want 2: %q", n, notes)
		}
		if !h.saved.Equal(r.clock) {
			t.Error("a failed save would be tried again at once")
		}
	})
}

// Test_station covers finding the broadcast channel.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Channels: each kind of broadcast, and the gaps between them
func Test_station(t *testing.T) {
	// Verify the bottom of the channel for each.
	t.Run("Channels", func(t *testing.T) {
		for f, want := range map[float64]float64{54: 54, 65.9: 60, 101.1: 101, 101.2: 101.2, 215.9: 210, 74: 0, 108: 0, 155.55: 0} {
			if got := station(mhz(f)); got != mhz(want) {
				t.Errorf("station(%v) = %s, want %v", f, got, want)
			}
		}
	})
}

// Test_write covers writing the file.
//
// Coverage: 100% (2 test cases covering the failures; the rest is in Test_load)
//
// Test cases:
//   - Encoding: leads that cannot be encoded are an error
//   - Disk: so is a file that cannot be written
func Test_write(t *testing.T) {
	// Verify that the encoder's failure is passed on.
	t.Run("Encoding", func(t *testing.T) {
		real := marshalJSON
		marshalJSON = func(any, string, string) ([]byte, error) { return nil, errHiccup }
		t.Cleanup(func() { marshalJSON = real })
		if err := hunting(t, newRadio(t)).write(); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})

	// Verify that the disk's is too.
	t.Run("Disk", func(t *testing.T) {
		broken(t, 0)
		if err := hunting(t, newRadio(t)).write(); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})
}

// Test_writeBeside covers replacing a file whole.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - Replaces: the new contents take the place of the old, with nothing left over
//   - NoDirectory: nowhere to write is an error
//   - InTheWay: so is something that cannot be replaced, and nothing is left over
func Test_writeBeside(t *testing.T) {
	left := func(t *testing.T, dir string) int {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}

	// Verify the ordinary case.
	t.Run("Replaces", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "leads.json")
		for _, text := range []string{"old", "new"} {
			if err := writeBeside(path, []byte(text)); err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
		}
		if data, _ := os.ReadFile(path); string(data) != "new" || left(t, dir) != 1 {
			t.Errorf("holds %q among %d files", data, left(t, dir))
		}
	})

	// Verify that there is nothing to clean up.
	t.Run("NoDirectory", func(t *testing.T) {
		if err := writeBeside(filepath.Join(t.TempDir(), "no", "leads.json"), nil); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("error = %v, want no such directory", err)
		}
	})

	// Verify that the half that worked is undone.
	t.Run("InTheWay", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "leads.json")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := writeBeside(path, nil); err == nil || left(t, dir) != 1 {
			t.Errorf("error = %v with %d files left", err, left(t, dir))
		}
	})
}

// Test_times checks that the times a hunt writes are whole seconds, so
// that the file reads cleanly.
//
// Coverage: not a function; the times written are checked
//
// Test cases:
//   - Whole: a lead heard part way through a second is dated to the start of it
func Test_times(t *testing.T) {
	// Verify that no fraction gets into the file.
	t.Run("Whole", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		r.clock = r.clock.Add(1500 * time.Millisecond)
		h.note(visit{at: mhz(155.55), heard: true})
		if l := h.book.Leads[0]; l.FirstHeard.Nanosecond() != 0 || l.LastHeard.Nanosecond() != 0 {
			t.Errorf("dated %s to %s", l.FirstHeard, l.LastHeard)
		}
	})
}

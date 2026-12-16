// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hunt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// errHiccup is what a fake scanner fails with when a test tells it to.
var errHiccup = errors.New("the port hiccuped")

// speed is how fast the fake scanner searches, in hertz a second. It is what an
// SDS150 was measured at.
const speed = 780_000

// failWriter is a stream that refuses everything written to it, which is how a
// closed pipe behaves when the output is being read by something else.
type failWriter struct{}

// Write refuses the bytes and says why.
func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("the pipe closed") }

// signal is one transmitter the fake scanner can hear.
type signal struct {
	at      device.Frequency     // Where it is
	tone    string               // What the scanner decodes from it
	digital string               // The digital format it reads as
	silent  bool                 // Whether it stops the search without opening the receiver
	on      func(time.Time) bool // Whether it is transmitting, nil for always
}

// radio is a device.Conn that behaves as a scanner in Quick Search, on a clock of
// its own, so a hunt of hours can be driven in a moment with nothing attached.
type radio struct {
	clock   time.Time        // What time it is
	signals []signal         // What is on the air
	squelch string           // The answer to a question about the squelch
	quick   bool             // Whether it is in Quick Search
	held    bool             // Whether it is parked there
	from    device.Frequency // Where it was sent
	since   time.Time        // When it was sent there
	deafAt  time.Time        // When its receiver dies, zero for never
	sent    []string         // Every command received

	// before sees each command first, and answers it in the scanner's place by
	// returning true.
	before func(command string) (string, error, bool)
}

// newRadio returns a scanner hearing the given signals, and puts the package on
// its clock until the test ends.
func newRadio(t *testing.T, signals ...signal) *radio {
	t.Helper()
	r := &radio{clock: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC), signals: signals, squelch: "5"}
	realNow, realPause := now, pause
	now = func() time.Time { return r.clock }
	pause = func(_ context.Context, d time.Duration) { r.clock = r.clock.Add(d) }
	t.Cleanup(func() { now, pause = realNow, realPause })
	return r
}

// Info describes the connected scanner.
func (r *radio) Info() device.Info { return device.Info{} }

// Execute answers the command the way the scanner would.
func (r *radio) Execute(ctx context.Context, command string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r.sent = append(r.sent, command)
	r.clock = r.clock.Add(8 * time.Millisecond)
	if r.before != nil {
		if reply, err, answered := r.before(command); answered {
			return reply, err
		}
	}

	switch {
	case command == "MSI":
		return `<MSI MenuType="TypeError"/>`, nil
	case command == "GSI":
		return r.state(), nil
	case command == "SQL":
		return r.squelch, nil
	case command == "KEY,A,P":
		r.quick = false
	case command == "KEY,C,P":
		r.held, r.since = !r.held, r.clock
	case strings.HasPrefix(command, "QSH,"):
		n, _ := strconv.Atoi(strings.TrimPrefix(command, "QSH,"))
		r.quick, r.held, r.from, r.since = true, true, device.Frequency(n)*100, r.clock
	}
	return "", nil
}

// ExecuteXML answers the command the way the scanner would.
func (r *radio) ExecuteXML(ctx context.Context, command string) (string, error) {
	return r.Execute(ctx, command)
}

// Send passes the command on and drops the answer.
func (r *radio) Send(ctx context.Context, command string) error {
	_, err := r.Execute(ctx, command)
	return err
}

// Close releases nothing, because there is no port.
func (r *radio) Close() error { return nil }

// state renders what the scanner is doing. A search runs up from where it was
// sent until it meets a signal, which opens the receiver four tenths of a second
// after it stops.
func (r *radio) state() string {
	if !r.quick {
		return `<ScannerInfo Mode="Scan Mode" V_Screen="conventional_scan"/>`
	}

	at, stopped := r.from, r.since
	if !r.held {
		at = r.from + device.Frequency(r.clock.Sub(r.since).Seconds()*speed)/12_500*12_500
	}
	var heard *signal
	deaf := !r.deafAt.IsZero() && !r.clock.Before(r.deafAt)
	for i, s := range r.signals {
		if deaf || s.on != nil && !s.on(r.clock) || s.at < r.from || s.at > at || heard != nil && heard.at < s.at {
			continue
		}
		heard = &r.signals[i]
	}
	if heard != nil {
		at = heard.at
		if !r.held {
			stopped = r.since.Add(time.Duration(float64(heard.at-r.from) / speed * float64(time.Second)))
		}
	}

	mode, hold, tone, digital, mute, rssi := quickSearch, "Off", "None", "None", "Mute", "-999"
	if r.held {
		mode, hold = quickSearch+" Hold", "On"
	}
	if heard != nil && !heard.silent && r.clock.Sub(stopped) >= 400*time.Millisecond {
		mute, rssi = "Unmute", "-70"
		if heard.tone != "" {
			tone = heard.tone
		}
		if heard.digital != "" {
			digital = heard.digital
		}
	}
	return wrote(mode, at, hold, tone, digital, mute, rssi)
}

// wrote writes one answer the way the scanner writes it.
func wrote(mode string, at device.Frequency, hold, tone, digital, mute, rssi string) string {
	return fmt.Sprintf(`<ScannerInfo Mode="%s" V_Screen="quick_search">`+
		`<SrchFrequency Freq=" %.6fMHz" Mod="NFM" Hold="%s" SAD="%s"/>`+
		`<Property P25Status="%s" Mute="%s" Rssi="%s"/></ScannerInfo>`, mode, at.MHz(), hold, tone, digital, mute, rssi)
}

// quiet returns an application context holding a scanner and writing to buffers,
// along with the buffers.
func quiet(t *testing.T, r *radio) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	app := appcontext.New()
	out, notes := &bytes.Buffer{}, &bytes.Buffer{}
	app.Stdout, app.Stderr = out, notes
	client := device.New(r)
	if err := client.SetPace(device.PaceTurbo); err != nil {
		t.Fatalf("setting the pace: %v", err)
	}
	app.SetDevice(client)
	return app, out, notes
}

// hunting returns a hunt an hour long that has just begun, with nothing known.
func hunting(t *testing.T, r *radio) *hunter {
	t.Helper()
	app, _, _ := quiet(t, r)
	client, err := app.Device(context.Background())
	if err != nil {
		t.Fatalf("getting the scanner: %v", err)
	}
	return &hunter{
		app: app, client: client, book: &book{Version: bookVersion},
		began: r.clock, end: r.clock.Add(time.Hour), lastOpen: r.clock,
		from:     map[device.Band]device.Frequency{},
		searched: map[device.Band]bool{},
		silent:   map[device.Frequency]silence{},
	}
}

// mhz makes a frequency from megahertz.
func mhz(f float64) device.Frequency { return device.Frequency(f*10_000+0.5) * 100 }

// refuse makes the scanner fail a command every time it is sent.
func refuse(prefix string, err error) func(string) (string, error, bool) {
	return func(command string) (string, error, bool) {
		return "", err, strings.HasPrefix(command, prefix)
	}
}

// answered decodes the JSON a hunt wrote.
func answered(t *testing.T, out *bytes.Buffer) report {
	t.Helper()
	var r report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("the answer is not JSON: %v\n%s", err, out)
	}
	return r
}

// TestNew covers the command New builds, including the closure it hands cobra.
//
// Coverage: 100% (4 test cases covering every path)
//
// Test cases:
//   - Wiring: the command is named, and hunts for five minutes by default
//   - TooShort: a length under a second is refused
//   - NoFile: --save with nothing after it is refused
//   - Runs: executing the command hunts
func TestNew(t *testing.T) {
	// Verify the name and the defaults.
	t.Run("Wiring", func(t *testing.T) {
		cmd := New(appcontext.New())
		if cmd.Use != "hunt" || cmd.Flags().Lookup("for").DefValue != "5m0s" || cmd.Flags().Lookup("save").DefValue != "" {
			t.Errorf("wired up as %q with %v", cmd.Use, cmd.Flags().FlagUsages())
		}
	})

	for _, test := range []struct{ name, want string }{
		{"TooShort", "--for 10ms is too short"},
		{"NoFile", "--save needs the name of a file"},
	} {
		// Verify that it is refused before the scanner is asked for.
		t.Run(test.name, func(t *testing.T) {
			cmd := New(appcontext.New())
			cmd.SetArgs(map[string][]string{"TooShort": {"--for", "10ms"}, "NoFile": {"--save", " "}}[test.name])
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want it to say %q", err, test.want)
			}
		})
	}

	// Verify that the command hunts.
	t.Run("Runs", func(t *testing.T) {
		app, _, notes := quiet(t, newRadio(t))
		cmd := New(app)
		cmd.SetArgs([]string{"--for", "20s"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if !strings.Contains(notes.String(), "Hunting for 20s") {
			t.Errorf("notes = %q, want the length of the hunt", notes)
		}
	})
}

// Test_betweenBands covers what is done between two bands.
//
// Coverage: 100% (4 test cases covering every path)
//
// Test cases:
//   - Deaf: a dead receiver ends it
//   - Gone: a scanner that stops answering during the checks ends it
//   - Saves: the file is brought up to date once it is due
//   - NotYet: and not before
func Test_betweenBands(t *testing.T) {
	// Verify that a dead receiver is passed on.
	t.Run("Deaf", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		h.references = weatherChannels[:1]
		r.clock = r.clock.Add(quietLimit)
		if err := h.betweenBands(context.Background()); err != errReceiver {
			t.Errorf("error = %v, want the dead receiver", err)
		}
	})

	// Verify that a failed check is passed on.
	t.Run("Gone", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		h.book.Leads = []*lead{{at: mhz(155.55)}}
		r.clock = r.clock.Add(time.Minute)
		r.before = refuse("", errHiccup)
		if err := h.betweenBands(context.Background()); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})

	// Verify when the file is written.
	for name, saved := range map[string]bool{"Saves": true, "NotYet": false} {
		t.Run(name, func(t *testing.T) {
			r := newRadio(t)
			h := hunting(t, r)
			h.path = filepath.Join(t.TempDir(), "leads.json")
			if !saved {
				h.saved = r.clock
			}
			if err := h.betweenBands(context.Background()); err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if _, err := os.Stat(h.path); (err == nil) != saved {
				t.Errorf("the file was written: %v, want %v", err == nil, saved)
			}
		})
	}
}

// Test_checkReceiver covers telling a quiet band from a dead receiver.
//
// Coverage: 100% (7 test cases covering every path)
//
// Test cases:
//   - Recent: nothing is asked while signals are still being heard
//   - NothingToCheck: without a reference it says so rather than guess
//   - Working: one reference heard is enough
//   - Dead: every reference silent three times means the receiver is dead
//   - ConstantLead: a lead that is always there serves as one
//   - OldLead: one only known from the file does not
//   - Gone: a scanner that stops answering is an error
func Test_checkReceiver(t *testing.T) {
	late := func(t *testing.T, signals ...signal) (*radio, *hunter) {
		r := newRadio(t, signals...)
		h := hunting(t, r)
		r.clock = r.clock.Add(quietLimit)
		return r, h
	}

	// Verify that nothing is sent while there is no need.
	t.Run("Recent", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		h.references = weatherChannels
		if err := h.checkReceiver(context.Background()); err != nil || len(r.sent) > 0 {
			t.Errorf("error = %v after sending %v, want nothing at all", err, r.sent)
		}
	})

	// Verify that it does not vouch for what it cannot test.
	t.Run("NothingToCheck", func(t *testing.T) {
		_, h := late(t)
		h.heardAny = true
		if err := h.checkReceiver(context.Background()); err != nil || h.receiver(false) != receiverUnchecked {
			t.Errorf("error = %v and receiver %q, want it unchecked", err, h.receiver(false))
		}
	})

	// Verify that the second of two references is enough.
	t.Run("Working", func(t *testing.T) {
		r, h := late(t, signal{at: mhz(162.55)})
		h.references = []device.Frequency{mhz(162.4), mhz(162.55)}
		h.unproven = true
		if err := h.checkReceiver(context.Background()); err != nil || h.receiver(false) != receiverWorking {
			t.Errorf("error = %v and receiver %q, want it working", err, h.receiver(false))
		}
		if r.clock.Sub(h.lastOpen) > time.Second {
			t.Error("hearing the reference did not count as the receiver opening")
		}
	})

	// Verify that it takes three tries of everything.
	t.Run("Dead", func(t *testing.T) {
		r, h := late(t)
		h.references = []device.Frequency{mhz(162.4), mhz(162.55)}
		if err := h.checkReceiver(context.Background()); err != errReceiver {
			t.Errorf("error = %v, want the dead receiver", err)
		}
		if n := strings.Count(strings.Join(r.sent, " "), "QSH"); n != 2*referenceTries {
			t.Errorf("checked %d times, want %d", n, 2*referenceTries)
		}
	})

	for name, live := range map[string]bool{"ConstantLead": true, "OldLead": false} {
		// Verify that only a lead heard in this hunt counts.
		t.Run(name, func(t *testing.T) {
			_, h := late(t)
			h.book.Leads = []*lead{{at: mhz(155.55), Pattern: patternConstant, live: live}}
			if err := h.checkReceiver(context.Background()); (err == errReceiver) != live {
				t.Errorf("error = %v for a lead heard in this hunt: %v", err, live)
			}
		})
	}

	// Verify that a failure is passed on.
	t.Run("Gone", func(t *testing.T) {
		r, h := late(t)
		h.references = weatherChannels
		r.before = refuse("", errHiccup)
		if err := h.checkReceiver(context.Background()); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})
}

// Test_hunt covers the order bands are gone round in.
//
// Coverage: 100% (7 test cases covering every path)
//
// Test cases:
//   - Rotation: two hours reach everything, the voice bands most often
//   - Carries: a short hunt leaves the next one to go on from where it was
//   - EndsInBroadcast: a turn there stops when the hunt does
//   - Brief: a very short one ends on time
//   - NoReferences: a scanner gone at the start ends it
//   - OtherFails: a failure among the other bands ends it
//   - BroadcastFails: and so does one in a broadcast band
func Test_hunt(t *testing.T) {
	// Verify that nothing is left out, whatever the length of a round.
	t.Run("Rotation", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(162.55)})
		h := hunting(t, r)
		h.end = r.clock.Add(2 * time.Hour)
		if err := h.hunt(context.Background()); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if left := h.unsearched(); len(left) > 0 {
			t.Errorf("never got through %v", left)
		}
		sent := strings.Join(r.sent, " ")
		if voice, other := strings.Count(sent, "QSH,01180000"), strings.Count(sent, "QSH,02250000"); voice < 3*other || other == 0 {
			t.Errorf("searched a voice band %d times and another %d times", voice, other)
		}
	})

	// Verify that the place is kept.
	t.Run("Carries", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		h.end = r.clock.Add(4 * time.Minute)
		if err := h.hunt(context.Background()); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if h.book.Other == 0 {
			t.Error("the next hunt would start the other bands again")
		}
	})

	// Verify that a turn in a broadcast band does not run past the end.
	t.Run("EndsInBroadcast", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		r.before = func(command string) (string, error, bool) {
			if command == "QSH,00540000" && h.end.Sub(r.clock) > broadcastTurn {
				t.Error("the turn began with more left than the test allows for")
			}
			// The last band before it takes 51 seconds.
			if command == "QSH,02250000" {
				h.end = r.clock.Add(time.Minute)
			}
			return "", nil, false
		}
		if err := h.hunt(context.Background()); err != nil || r.clock.Sub(h.end) > time.Second || h.from[broadcastBands[0]] == 0 {
			t.Errorf("error = %v, %s past the end, left at %v", err, r.clock.Sub(h.end), h.from)
		}
	})

	// Verify that looking for the weather channels does not outlast the hunt.
	t.Run("Brief", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		h.end = r.clock.Add(time.Second)
		if err := h.hunt(context.Background()); err != nil || r.clock.Sub(h.began) > 3*time.Second {
			t.Errorf("error = %v after %s, want it over in about a second", err, r.clock.Sub(h.began))
		}
	})

	// Verify that a scanner gone from the start is an error.
	t.Run("NoReferences", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		r.before = refuse("GSI", errHiccup)
		if err := h.hunt(context.Background()); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})

	for name, at := range map[string]string{"OtherFails": "QSH,00250000", "BroadcastFails": "QSH,00540000"} {
		// Verify that losing the scanner part way is an error.
		t.Run(name, func(t *testing.T) {
			r := newRadio(t)
			h := hunting(t, r)
			gone := false
			r.before = func(command string) (string, error, bool) {
				gone = gone || command == at
				return "", errHiccup, gone
			}
			if err := h.hunt(context.Background()); !errors.Is(err, errHiccup) {
				t.Errorf("error = %v, want the hiccup", err)
			}
		})
	}
}

// Test_recheck covers going back to leads.
//
// Coverage: 100% (5 test cases covering every path)
//
// Test cases:
//   - Patterns: one always there ends up constant and one that stopped does not
//   - Share: it stops at its share of the hunt
//   - Spacing: a lead checked often waits longer for the next
//   - NothingDue: a lead just heard is left alone
//   - Gone: a scanner that stops answering is an error
func Test_recheck(t *testing.T) {
	// Verify that the checks tell the two apart.
	t.Run("Patterns", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.55), tone: "CTCSS 100.0Hz"})
		h := hunting(t, r)
		h.book.Leads = []*lead{{at: mhz(155.55)}, {at: mhz(460.1)}}
		for range enoughChecks {
			r.clock = r.clock.Add(enoughChecks * recheckGap)
			if err := h.recheck(context.Background()); err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
		}
		there, gone := h.book.Leads[0], h.book.Leads[1]
		if there.Pattern != patternConstant || there.Answered != enoughChecks || !there.live || len(there.Tones) != 0 {
			t.Errorf("the one always there came out as %+v", *there)
		}
		if gone.Pattern != patternIntermittent || gone.Checked != enoughChecks || gone.Answered != 0 || gone.live {
			t.Errorf("the one that had stopped came out as %+v", *gone)
		}
	})

	// Verify that many silent leads do not take the hunt over.
	t.Run("Share", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		for i := range 100 {
			h.book.Leads = append(h.book.Leads, &lead{at: mhz(150 + float64(i)/10)})
		}
		r.clock = r.clock.Add(recheckGap)
		if err := h.recheck(context.Background()); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if h.rechecking < 12*time.Second || h.rechecking > 20*time.Second {
			t.Errorf("spent %s of the first minute, want about a fifth", h.rechecking)
		}
	})

	// Verify that the wait grows with each check, up to an hour.
	t.Run("Spacing", func(t *testing.T) {
		for checked, gap := range map[int]time.Duration{0: recheckGap, 3: 4 * recheckGap, 500: mostGap} {
			r := newRadio(t)
			h := hunting(t, r)
			h.end = r.clock.Add(24 * time.Hour)
			h.book.Leads = []*lead{{at: mhz(155.55), tried: r.clock, Checked: checked}}
			for _, due := range []bool{false, true} {
				r.clock = h.began.Add(gap - time.Millisecond)
				if due {
					r.clock = h.began.Add(gap)
				}
				if err := h.recheck(context.Background()); err != nil || (h.book.Leads[0].Checked > checked) != due {
					t.Errorf("error = %v, checked %d times after %d and %s", err, h.book.Leads[0].Checked, checked, gap)
				}
			}
		}
	})

	// Verify that nothing is asked when nothing is due.
	t.Run("NothingDue", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		r.clock = r.clock.Add(recheckGap)
		h.book.Leads = []*lead{{at: mhz(155.55), tried: r.clock}}
		if err := h.recheck(context.Background()); err != nil || len(r.sent) > 0 {
			t.Errorf("error = %v after sending %v, want nothing at all", err, r.sent)
		}
	})

	// Verify that a failure is passed on.
	t.Run("Gone", func(t *testing.T) {
		r := newRadio(t)
		h := hunting(t, r)
		h.book.Leads = []*lead{{at: mhz(155.55)}}
		r.clock = r.clock.Add(recheckGap)
		r.before = refuse("", errHiccup)
		if err := h.recheck(context.Background()); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})
}

// Test_renderReport covers both forms of the answer.
//
// Coverage: 100% (4 test cases covering every path)
//
// Test cases:
//   - Table: every column is filled, with a dash for what is not known
//   - Nothing: finding nothing is a note, along with what that proves
//   - JSON: lists are written empty rather than null
//   - BrokenPipe: a stream that refuses the table is an error
func Test_renderReport(t *testing.T) {
	level := -86
	full := report{Receiver: receiverWorking, Leads: []*lead{
		{Frequency: "155.550000MHz", Modulation: "NFM", Digital: "P25", Tones: []string{"NAC 293h"}, Signal: &level, Heard: 2,
			Checked: 4, Answered: 1, Pattern: patternIntermittent, Likelihood: likelihoodHigh, Reasons: []string{"one", "two"}},
		{Frequency: "774.143750MHz", Modulation: "NFM", Heard: 1, Pattern: patternUnknown, Likelihood: likelihoodLow, Reasons: []string{"three"}},
	}}

	// Verify the rows.
	t.Run("Table", func(t *testing.T) {
		app, out, notes := quiet(t, newRadio(t))
		if err := renderReport(app, full); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		want := "" +
			"FREQUENCY      VOICE  MODE  TONE      SIGNAL   HEARD  CHECKS  PATTERN       WHY\n" +
			"155.550000MHz  high   P25   NAC 293h  -86 dBm  2      1 of 4  intermittent  one, two\n" +
			"774.143750MHz  low    NFM   -         -        1      -       unknown       three\n"
		if out.String() != want || notes.Len() > 0 {
			t.Errorf("wrote:\n%s\nwith notes %q, want:\n%s", out, notes, want)
		}
	})

	// Verify that silence comes with its caveats.
	t.Run("Nothing", func(t *testing.T) {
		app, out, notes := quiet(t, newRadio(t))
		if err := renderReport(app, report{Receiver: receiverUnchecked, NotSearched: []string{"25-118"}}); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		for _, want := range []string{"Nothing was heard.", "Check the antenna", "Not reached in the time: 25-118 MHz"} {
			if !strings.Contains(notes.String(), want) {
				t.Errorf("notes = %q, want %q", notes, want)
			}
		}
		if out.Len() > 0 {
			t.Errorf("stdout = %q, want nothing", out)
		}
	})

	// Verify the shape a script reads.
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet(t, newRadio(t))
		app.Config.Output = appcontext.OutputJSON
		if err := renderReport(app, report{Receiver: receiverWorking, Leads: []*lead{}, NotSearched: []string{}}); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if strings.Contains(out.String(), "null") || strings.Contains(out.String(), "file") {
			t.Errorf("wrote %s, want empty lists and no file", out)
		}
	})

	// Verify that a closed pipe is reported.
	t.Run("BrokenPipe", func(t *testing.T) {
		app, _, _ := quiet(t, newRadio(t))
		app.Stdout = failWriter{}
		if err := renderReport(app, full); err == nil {
			t.Error("expected an error from a closed pipe")
		}
	})
}

// Test_run covers a hunt from start to finish.
//
// Coverage: 100% (15 test cases covering every path)
//
// Test cases:
//   - Finds: what is on the air is found, rated and put in order
//   - Remembers: a second hunt adds to the file of the first
//   - Interrupted: Ctrl-C still gives the answer and goes back to scanning
//   - Deaf: a receiver that dies ends the hunt, after the answer
//   - DeafAndUnsaved: and a file that cannot be written as well is a note
//   - NotBackToScanning: failing to resume is a note that says what to do
//   - Unsaved: a file that cannot be written at the end is an error
//   - NoPath: one whose name cannot be resolved is an error
//   - NoDirectory: one that cannot be written at the start is refused then
//   - BadFile: one holding something else is refused and left alone
//   - NoScanner: without a scanner there is nothing to do
//   - NoSquelch: a squelch that cannot be read is an error
//   - SquelchOpen: one that is wide open is refused
//   - Stuck: a scanner that will not leave its menus is an error
//   - BrokenPipe: an answer that cannot be written is an error
func Test_run(t *testing.T) {
	// Verify a whole hunt.
	t.Run("Finds", func(t *testing.T) {
		r := newRadio(t,
			signal{at: mhz(162.55)},
			signal{at: mhz(155.5375), tone: "NAC 293h", digital: "P25"},
			signal{at: mhz(460.1), on: func(at time.Time) bool { return at.Minute()%4 < 2 }},
			signal{at: mhz(168), silent: true}, // One of the scanner's own
			signal{at: mhz(30.7)},
		)
		app, out, notes := quiet(t, r)
		app.Config.Output = appcontext.OutputJSON
		if err := run(context.Background(), app, options{length: 30 * time.Minute}); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		got := answered(t, out)
		if got.Receiver != receiverWorking || got.Seconds < 1800 || got.File != "" || len(got.Leads) != 4 {
			t.Fatalf("answered %+v", got)
		}
		for i, want := range []struct{ frequency, likelihood, pattern string }{
			{"155.537500MHz", likelihoodHigh, patternConstant},
			{"162.550000MHz", likelihoodHigh, patternConstant},
			{"460.100000MHz", likelihoodMedium, patternIntermittent},
			{"30.700000MHz", likelihoodLow, patternConstant},
		} {
			l := got.Leads[i]
			if l.Frequency != want.frequency || l.Likelihood != want.likelihood || l.Pattern != want.pattern {
				t.Errorf("lead %d is %+v, want %+v", i, *l, want)
			}
		}
		if !strings.Contains(notes.String(), "Heard 155.537500MHz, NAC 293h, P25.") {
			t.Errorf("notes = %q, want each new lead", notes)
		}
		if r.quick {
			t.Error("the scanner was left in Quick Search")
		}
	})

	// Verify that the file carries a hunt on.
	t.Run("Remembers", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(155.5375)})
		path := filepath.Join(t.TempDir(), "leads.json")
		for hunt := 1; hunt <= 2; hunt++ {
			app, out, notes := quiet(t, r)
			app.Config.Output = appcontext.OutputJSON
			if err := run(context.Background(), app, options{length: 100 * time.Second, save: path}); err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			got := answered(t, out)
			if len(got.Leads) != 1 || got.Leads[0].Heard != hunt || got.File != path {
				t.Errorf("hunt %d answered %+v", hunt, got)
			}
			if carried := strings.Contains(notes.String(), "which holds 1 so far"); carried != (hunt == 2) {
				t.Errorf("hunt %d noted %q", hunt, notes)
			}
		}
	})

	// Verify that stopping early loses nothing.
	t.Run("Interrupted", func(t *testing.T) {
		r := newRadio(t, signal{at: mhz(162.55)})
		app, out, notes := quiet(t, r)
		ctx, cancel := context.WithCancel(context.Background())
		stop := r.clock.Add(2 * time.Minute)
		r.before = func(string) (string, error, bool) {
			if r.clock.After(stop) {
				cancel()
			}
			return "", nil, false
		}
		if err := run(ctx, app, options{length: time.Hour}); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if !strings.Contains(out.String(), "162.550000MHz") || !strings.Contains(notes.String(), "Stopped after 2m0s: you asked it to.") {
			t.Errorf("answered %q with notes %q", out, notes)
		}
		if r.quick {
			t.Error("the scanner was left in Quick Search")
		}
	})

	for name, unsaved := range map[string]bool{"Deaf": false, "DeafAndUnsaved": true} {
		// Verify that a dead receiver is the error whatever else goes wrong.
		t.Run(name, func(t *testing.T) {
			r := newRadio(t, signal{at: mhz(162.55)})
			r.deafAt = r.clock.Add(3 * time.Minute)
			app, out, notes := quiet(t, r)
			app.Config.Output = appcontext.OutputJSON
			o := options{length: time.Hour}
			if unsaved {
				o.save = filepath.Join(t.TempDir(), "leads.json")
				broken(t, 1)
			}
			if err := run(context.Background(), app, o); err != errReceiver {
				t.Fatalf("error = %v, want the dead receiver", err)
			}
			got := answered(t, out)
			if got.Receiver != receiverStopped || len(got.Leads) != 1 || got.Seconds > 600 || got.File != "" {
				t.Errorf("answered %+v", got)
			}
			if strings.Contains(notes.String(), "The leads were not saved") != unsaved {
				t.Errorf("notes = %q", notes)
			}
		})
	}

	// Verify that a scanner left in the search is mentioned.
	t.Run("NotBackToScanning", func(t *testing.T) {
		r := newRadio(t)
		app, _, notes := quiet(t, r)
		r.before = refuse("KEY,A,P", errHiccup)
		if err := run(context.Background(), app, options{length: time.Second}); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if !strings.Contains(notes.String(), `Run "radiocli scan" to return it.`) {
			t.Errorf("notes = %q, want what to do about it", notes)
		}
	})

	// Verify that losing the file is an error, though the answer is given.
	t.Run("Unsaved", func(t *testing.T) {
		app, out, _ := quiet(t, newRadio(t))
		app.Config.Output = appcontext.OutputJSON
		broken(t, 1)
		err := run(context.Background(), app, options{length: time.Second, save: filepath.Join(t.TempDir(), "leads.json")})
		if !errors.Is(err, errHiccup) || answered(t, out).File != "" {
			t.Errorf("error = %v with %s", err, out)
		}
	})

	// Verify that a name that cannot be resolved is an error.
	t.Run("NoPath", func(t *testing.T) {
		real := absPath
		absPath = func(string) (string, error) { return "", errHiccup }
		t.Cleanup(func() { absPath = real })
		app, _, _ := quiet(t, newRadio(t))
		if err := run(context.Background(), app, options{length: time.Second, save: "leads.json"}); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})

	// Verify that a place it cannot write to is refused before anything moves.
	t.Run("NoDirectory", func(t *testing.T) {
		r := newRadio(t)
		app, _, _ := quiet(t, r)
		err := run(context.Background(), app, options{length: time.Second, save: filepath.Join(t.TempDir(), "no", "leads.json")})
		if !errors.Is(err, os.ErrNotExist) || strings.Contains(strings.Join(r.sent, " "), "QSH") {
			t.Errorf("error = %v after sending %v", err, r.sent)
		}
	})

	// Verify that somebody's other file survives.
	t.Run("BadFile", func(t *testing.T) {
		r := newRadio(t)
		app, _, _ := quiet(t, r)
		path := filepath.Join(t.TempDir(), "notes.txt")
		if err := os.WriteFile(path, []byte("not leads"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := run(context.Background(), app, options{length: time.Second, save: path}); err == nil || len(r.sent) > 0 {
			t.Errorf("error = %v after sending %v", err, r.sent)
		}
		if data, _ := os.ReadFile(path); string(data) != "not leads" {
			t.Errorf("the file now holds %q", data)
		}
	})

	// Verify that a scanner is needed.
	t.Run("NoScanner", func(t *testing.T) {
		if err := run(context.Background(), appcontext.New(), options{length: time.Second}); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("error = %v, want no device", err)
		}
	})

	// Verify what is made of the squelch.
	for name, test := range map[string]struct{ level, want string }{
		"NoSquelch": {"high", "reading the squelch"}, "SquelchOpen": {"1", "radiocli squelch set 2"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRadio(t)
			r.squelch = test.level
			app, _, _ := quiet(t, r)
			if err := run(context.Background(), app, options{length: time.Second}); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want it to say %q", err, test.want)
			}
		})
	}

	// Verify that a scanner that cannot be reached is not searched.
	t.Run("Stuck", func(t *testing.T) {
		r := newRadio(t)
		r.before = refuse("MSI", errHiccup)
		app, _, _ := quiet(t, r)
		if err := run(context.Background(), app, options{length: time.Second}); !errors.Is(err, errHiccup) {
			t.Errorf("error = %v, want the hiccup", err)
		}
	})

	// Verify that an answer nobody received is an error.
	t.Run("BrokenPipe", func(t *testing.T) {
		app, _, _ := quiet(t, newRadio(t, signal{at: mhz(118.5)}))
		app.Stdout = failWriter{}
		if err := run(context.Background(), app, options{length: time.Minute}); err == nil {
			t.Error("expected an error from a closed pipe")
		}
	})
}

// broken makes every write of the file fail after the first few.
func broken(t *testing.T, after int) {
	t.Helper()
	real := writeTemp
	writeTemp = func(path string, data []byte) error {
		if after--; after >= 0 {
			return real(path, data)
		}
		return errHiccup
	}
	t.Cleanup(func() { writeTemp = real })
}

// Test_spans covers writing bands as ranges.
//
// Coverage: 100% (2 test cases covering every path)
//
// Test cases:
//   - Joined: bands that touch become one, whatever order they come in
//   - None: no bands are no ranges, and not a null in the JSON
func Test_spans(t *testing.T) {
	// Verify the joining and the writing of a fraction.
	t.Run("Joined", func(t *testing.T) {
		got := spans([]device.Band{
			{Lower: mhz(849.0125), Upper: mhz(868.9875)},
			{Lower: mhz(150), Upper: mhz(174)}, {Lower: mhz(137), Upper: mhz(150)},
		})
		if want := []string{"137-174", "849.0125-868.9875"}; !reflect.DeepEqual(got, want) {
			t.Errorf("spans() = %v, want %v", got, want)
		}
	})

	// Verify that the list is there with nothing in it.
	t.Run("None", func(t *testing.T) {
		if got := spans(nil); got == nil || len(got) > 0 {
			t.Errorf("spans() = %#v, want an empty list", got)
		}
	})
}

// Test_wait covers the real pause.
//
// Coverage: 100% (2 test cases covering both paths)
//
// Test cases:
//   - Elapses: it waits for as long as it was told
//   - Cancelled: it comes back at once when there is nothing to wait for
func Test_wait(t *testing.T) {
	// Verify that it waits.
	t.Run("Elapses", func(t *testing.T) {
		began := time.Now()
		wait(context.Background(), 5*time.Millisecond)
		if time.Since(began) < 5*time.Millisecond {
			t.Error("it did not wait")
		}
	})

	// Verify that it does not hold up Ctrl-C.
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		began := time.Now()
		wait(ctx, time.Minute)
		if time.Since(began) > time.Second {
			t.Error("it waited though it was cancelled")
		}
	})
}

// Test_bands checks the bands against what the scanner can tune.
//
// Coverage: not a function; the tables are checked for leaving nothing out
//
// Test cases:
//   - Everything: together they are exactly what the scanner receives
func Test_bands(t *testing.T) {
	// Verify that a hunt covers all of it, and nothing it would be refused.
	t.Run("Everything", func(t *testing.T) {
		h := &hunter{}
		if got, want := h.unsearched(), spans(device.Bands); !reflect.DeepEqual(got, want) {
			t.Errorf("a hunt covers %v, want %v", got, want)
		}
	})
}

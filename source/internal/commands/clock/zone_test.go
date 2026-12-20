// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package clock

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// scannerOn returns a connection whose menus lead to the time zone list, then
// show each of the rows given, with the walk to the list before every one.
//
// Parameters:
//   - rows: the highlighted time zone each time the list is opened
//
// Returns:
//   - the connection, with a clock that has daylight saving off
func scannerOn(rows ...string) *clockConn {
	conn := &clockConn{reads: []string{"0,2026,12,20,10,00,00,1"}}
	for _, row := range rows {
		conn.screens = append(conn.screens, clockEntry, zoneSetting, row)
	}
	return conn
}

// Test_newZone covers the zone subcommand, including the closure it hands cobra.
//
// Coverage: 100% (2 test cases covering both of the function's paths)
//
// Test cases:
//   - Wiring: the subcommand is named, carries set, and does not claim to only
//     read, because reading the setting walks the menus
//   - Runs: executing it reports the time zone
func Test_newZone(t *testing.T) {
	t.Run("Wiring", func(t *testing.T) {
		cmd := newZone(appcontext.New())

		if cmd.Name() != "zone" || cmd.Short == "" || cmd.Long == "" {
			t.Errorf("the subcommand is %q, wanted zone with its help", cmd.Name())
		}
		if len(cmd.Commands()) != 1 || cmd.Commands()[0].Name() != "set" {
			t.Error("the set subcommand is not attached")
		}
		if cmd.Annotations[appcontext.OnlyReads] != "" {
			t.Error("the subcommand claims to only read, and it walks the menus")
		}
	})

	t.Run("Runs", func(t *testing.T) {
		app := appcontext.New()
		out := &bytes.Buffer{}
		app.Stdout, app.Stderr = out, &bytes.Buffer{}
		app.SetDevice(device.New(scannerOn("- 5.0 H")))

		cmd := newZone(app)
		cmd.SetArgs([]string{})
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("running the subcommand: %v", err)
		}
		if !strings.Contains(out.String(), "zone:     UTC-05:00") {
			t.Errorf("the subcommand wrote %q, wanted the time zone", out.String())
		}
	})
}

// Test_newZoneSet covers the zone set subcommand and what it refuses.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - Runs: a time zone reaches the scanner
//   - Refuses: something that is not a time zone is refused
//   - Dash: an offset that reads as a flag is refused with how to write it
func Test_newZoneSet(t *testing.T) {
	for _, tc := range []struct {
		name, arg, err string
	}{
		{"Runs", "UTC-5", ""},
		{"Refuses", "Boston", "invalid time zone"},
		{"Dash", "-5", "as \"UTC-5\" rather than"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := appcontext.New()
			app.Stdout, app.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
			app.SetDevice(device.New(scannerOn("- 5.0 H")))

			cmd := newZoneSet(app)
			cmd.SetArgs([]string{tc.arg})
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})

			err := cmd.ExecuteContext(context.Background())
			if tc.err == "" && err != nil {
				t.Fatalf("running the subcommand: %v", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("the subcommand reported %v, wanted %q", err, tc.err)
			}
		})
	}
}

// Test_changeZone covers choosing a time zone and confirming it took.
//
// Coverage: 100% (6 test cases covering every branch)
//
// Test cases:
//   - Success: the scanner is on the time zone afterwards
//   - OpenFails: a menu that will not open is reported
//   - NotListed: a time zone missing from the list is reported
//   - LeaveFails: a scanner that will not leave the menus is reported
//   - ReadBackFails: a setting that cannot be read back is reported
//   - NotTaken: a scanner still on another time zone is reported
func Test_changeZone(t *testing.T) {
	stuck := scannerOn("- 5.0 H")
	stuck.leaveErr = errors.New("the port closed")

	for _, tc := range []struct {
		name string
		conn *clockConn
		err  string
	}{
		{"Success", scannerOn("- 5.0 H", "- 5.0 H"), ""},
		{"OpenFails", &clockConn{menuErr: errors.New("the port closed")}, "opening the settings menu"},
		{"NotListed", scannerOn("- 6.0 H"), "choosing the time zone"},
		{"LeaveFails", stuck, "the port closed"},
		{"ReadBackFails", scannerOn("- 5.0 H", "lost"), "not an offset in hours"},
		{"NotTaken", scannerOn("- 5.0 H", "- 6.0 H"), "still UTC-06:00 after setting it to UTC-05:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := changeZone(context.Background(), device.New(tc.conn), -5*time.Hour)
			if tc.err == "" && err != nil {
				t.Fatalf("changeZone: %v", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("changeZone reported %v, wanted %q", err, tc.err)
			}
		})
	}
}

// Test_localZone covers splitting an offset into a time zone and a flag.
//
// Coverage: 100% (6 test cases covering both branches, in both hemispheres)
//
// Test cases:
//   - Winter and Summer: one place on either side of the change
//   - Southern: daylight saving in December
//   - Never: a place that does not change its clocks
//   - Reversed: a place whose own rules call winter the adjusted time
//   - HalfHour: a change the scanner's flag cannot express
func Test_localZone(t *testing.T) {
	december := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	july := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name, place string
		when        time.Time
		zone        time.Duration
		dst         bool
	}{
		{"Winter", "America/New_York", december, -5 * time.Hour, false},
		{"Summer", "America/New_York", july, -5 * time.Hour, true},
		{"Southern", "Australia/Sydney", december, 10 * time.Hour, true},
		{"Never", "America/Phoenix", july, -7 * time.Hour, false},
		{"Reversed", "Europe/Dublin", december, 0, false},
		{"HalfHour", "Australia/Lord_Howe", december, 11 * time.Hour, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			place, err := time.LoadLocation(tc.place)
			if err != nil {
				t.Fatalf("loading the zone: %v", err)
			}
			zone, dst := localZone(tc.when.In(place))
			if zone != tc.zone || dst != tc.dst {
				t.Errorf("localZone gave %s and %v, wanted %s and %v", zone, dst, tc.zone, tc.dst)
			}
		})
	}
}

// Test_parseOffset covers the forms a time zone may be typed in.
//
// Coverage: 100% (13 test cases covering every branch)
//
// Test cases:
//   - every accepted form, with and without UTC, a colon and minutes
//   - values with no sign, no digits or a name, which are refused
//   - offsets the scanner's list does not hold, which are refused
func Test_parseOffset(t *testing.T) {
	for arg, want := range map[string]time.Duration{
		"UTC-5":     -5 * time.Hour,
		"utc-05:00": -5 * time.Hour,
		"-0500":     -5 * time.Hour,
		"GMT+5:30":  5*time.Hour + 30*time.Minute,
		"UTC":       0,
		"0":         0,
		"UTC+14":    14 * time.Hour,
	} {
		if got, err := parseOffset(arg); err != nil || got != want {
			t.Errorf("parseOffset(%q) gave %s and %v, wanted %s", arg, got, err, want)
		}
	}
	for arg, want := range map[string]string{
		"":         "invalid time zone",
		"5":        "invalid time zone",
		"EST":      "invalid time zone",
		"UTC-5:75": "invalid time zone",
		"UTC+5:45": "no setting for UTC+05:45",
		"UTC-15":   "no setting for UTC-15:00",
	} {
		if _, err := parseOffset(arg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseOffset(%q) reported %v, wanted %q", arg, err, want)
		}
	}
}

// Test_readZone covers reading the setting and leaving the menus after it.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Success: the highlighted row is the setting
//   - NoSetting: a menu without the entry is reported
//   - Blank: a screen with nothing highlighted is reported
//   - LeaveFails: a scanner that will not leave the menus is reported
func Test_readZone(t *testing.T) {
	stuck := scannerOn("- 5.0 H")
	stuck.leaveErr = errors.New("the port closed")

	for _, tc := range []struct {
		name string
		conn *clockConn
		err  string
	}{
		{"Success", scannerOn("- 5.0 H"), ""},
		{"NoSetting", &clockConn{screens: []string{"Upgrade"}}, "looking for \"Set Clock\""},
		{"Blank", scannerOn("- 5.0 H"), "reading the time zone"},
		{"LeaveFails", stuck, "the port closed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.name == "Blank" {
				// Nothing is highlighted, so the read waits until it is called off.
				tc.conn.blank = true
				time.AfterFunc(50*time.Millisecond, cancel)
			}

			got, err := readZone(ctx, device.New(tc.conn))
			if tc.err == "" && (err != nil || got != -5*time.Hour) {
				t.Fatalf("readZone gave %s and %v, wanted -5h", got, err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("readZone reported %v, wanted %q", err, tc.err)
			}
		})
	}
}

// Test_renderZone covers writing the time zone in both formats.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Agrees: settings that come to this computer's offset add no note
//   - Differs: settings that do not are called out
//   - JSON: the three values are written as JSON
//   - JSONFails: an output stream that refuses the JSON is reported
func Test_renderZone(t *testing.T) {
	at(t, "America/New_York", time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC))

	t.Run("Agrees", func(t *testing.T) {
		app := appcontext.New()
		out, notes := &bytes.Buffer{}, &bytes.Buffer{}
		app.Stdout, app.Stderr = out, notes

		if err := renderZone(app, -5*time.Hour, false); err != nil {
			t.Fatalf("renderZone: %v", err)
		}
		want := "zone:     UTC-05:00\ndaylight: no\noffset:   UTC-05:00\n"
		if out.String() != want || notes.Len() != 0 {
			t.Errorf("renderZone wrote %q and noted %q, wanted %q alone", out.String(), notes.String(), want)
		}
	})

	t.Run("Differs", func(t *testing.T) {
		app := appcontext.New()
		notes := &bytes.Buffer{}
		app.Stdout, app.Stderr = &bytes.Buffer{}, notes

		if err := renderZone(app, -5*time.Hour, true); err != nil {
			t.Fatalf("renderZone: %v", err)
		}
		if !strings.Contains(notes.String(), "come to UTC-04:00, and this computer is at UTC-05:00") {
			t.Errorf("the note is %q, wanted both offsets", notes.String())
		}
	})

	t.Run("JSON", func(t *testing.T) {
		app := appcontext.New()
		out := &bytes.Buffer{}
		app.Stdout, app.Stderr = out, &bytes.Buffer{}
		app.Config.Output = appcontext.OutputJSON

		if err := renderZone(app, -5*time.Hour, true); err != nil {
			t.Fatalf("renderZone: %v", err)
		}
		for _, want := range []string{`"zone": "-05:00"`, `"daylightSaving": true`, `"offset": "-04:00"`} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("renderZone wrote %q, wanted %s", out.String(), want)
			}
		}
	})

	t.Run("JSONFails", func(t *testing.T) {
		app := appcontext.New()
		app.Stdout, app.Stderr = failWriter{}, &bytes.Buffer{}
		app.Config.Output = appcontext.OutputJSON

		if err := renderZone(app, 0, false); err == nil {
			t.Error("renderZone reported success, wanted the refused write")
		}
	})
}

// Test_runZone covers reading the setting from a scanner and reporting it.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Success: the time zone is written
//   - NoDevice: a run with no scanner named is refused
//   - ReadFails: a setting that cannot be read is reported
//   - ClockFails: a clock that cannot be read is reported
func Test_runZone(t *testing.T) {
	deaf := scannerOn("- 5.0 H")
	deaf.readErrs = []error{errors.New("the port closed")}

	for _, tc := range []struct {
		name string
		conn *clockConn
		err  string
	}{
		{"Success", scannerOn("- 5.0 H"), ""},
		{"NoDevice", nil, appcontext.ErrNoDevice.Error()},
		{"ReadFails", scannerOn("lost"), "not an offset in hours"},
		{"ClockFails", deaf, "reading the clock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := appcontext.New()
			app.Stdout, app.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
			if tc.conn != nil {
				app.SetDevice(device.New(tc.conn))
			}

			err := runZone(context.Background(), app)
			if tc.err == "" && err != nil {
				t.Fatalf("runZone: %v", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("runZone reported %v, wanted %q", err, tc.err)
			}
		})
	}
}

// Test_runZoneSet covers changing the setting and reporting it.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Changes: a scanner on another time zone is moved
//   - Already: a scanner already there is not walked through the menus again
//   - NoDevice: a run with no scanner named is refused
//   - Fails: a setting that cannot be read is reported
func Test_runZoneSet(t *testing.T) {
	for _, tc := range []struct {
		name  string
		conn  *clockConn
		opens int
		err   string
	}{
		{"Changes", scannerOn("- 6.0 H", "- 5.0 H", "- 5.0 H"), 3, ""},
		{"Already", scannerOn("- 5.0 H"), 1, ""},
		{"NoDevice", nil, 0, appcontext.ErrNoDevice.Error()},
		{"Fails", scannerOn("lost"), 1, "not an offset in hours"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := appcontext.New()
			app.Stdout, app.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
			if tc.conn != nil {
				app.SetDevice(device.New(tc.conn))
			}

			err := runZoneSet(context.Background(), app, -5*time.Hour)
			if tc.err == "" && err != nil {
				t.Fatalf("runZoneSet: %v", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("runZoneSet reported %v, wanted %q", err, tc.err)
			}

			opens := 0
			if tc.conn != nil {
				for _, command := range tc.conn.sent {
					if strings.HasPrefix(command, "MNU,") {
						opens++
					}
				}
			}
			if opens != tc.opens {
				t.Errorf("the menus were opened %d times, wanted %d", opens, tc.opens)
			}
		})
	}
}

// Test_zoneEntry pins the wording against rows read off an SDS150.
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - both signs, one digit and two, and zero, each read back to the same value
func Test_zoneEntry(t *testing.T) {
	for zone, want := range map[time.Duration]string{
		-14 * time.Hour:               "-14.0 H",
		-5 * time.Hour:                "- 5.0 H",
		0:                             "0.0 H",
		5*time.Hour + 30*time.Minute:  "+ 5.5 H",
		13*time.Hour + 30*time.Minute: "+13.5 H",
	} {
		if got := zoneEntry(zone); got != want {
			t.Errorf("zoneEntry(%s) is %q, wanted %q", zone, got, want)
		}
		if got, err := parseEntry(want); err != nil || got != zone {
			t.Errorf("parseEntry(%q) gave %s and %v, wanted %s", want, got, err, zone)
		}
	}
}

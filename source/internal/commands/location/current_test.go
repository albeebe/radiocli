// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package location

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

// The GPS screen as an SDS150 draws it, while looking and once it has a
// position. The degree sign is the control byte the scanner sends.
const (
	acquiring = "GPS Information\n\nStatus: GPS Enabled\n        Acquiring..."
	fixed     = "GPS Information\n\nStatus: Valid\nSatellites: 6\n" +
		"Lat :  38\x0525'59.00   N\nLon : 079\x0550'23.00   W\n" +
		"UTC Date : 20 Dec. 2026\nUTC Time : 15:28.36"
)

// here is the position on the fixed screen.
var here = fix{Latitude: 38.433056, Longitude: -79.839722, Satellites: 6}

// quick shortens the wait between looks at the GPS screen for one test.
func quick(t *testing.T) {
	t.Helper()

	was := fixInterval
	fixInterval = time.Millisecond
	t.Cleanup(func() { fixInterval = was })
}

// walk returns the screens passed through to reach one entry of the GPS menu,
// followed by what is shown after it.
func walk(entry string, then ...string) []string {
	return append([]string{gpsMenu, entry}, then...)
}

// join puts several walks one after another.
func join(walks ...[]string) []string {
	var all []string
	for _, w := range walks {
		all = append(all, w...)
	}
	return all
}

// running returns an App wired to conn, with buffers for its streams.
func running(conn *stubConn) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	app := appcontext.New()
	out, notes := &bytes.Buffer{}, &bytes.Buffer{}
	app.Stdout, app.Stderr = out, notes
	app.SetDevice(device.New(conn))
	return app, out, notes
}

// wants checks an error against the text it should hold, or for being absent.
func wants(t *testing.T, err error, want string) {
	t.Helper()

	if want == "" && err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Fatalf("expected an error holding %q, got: %v", want, err)
	}
}

// Test_newCurrent tests the newCurrent function with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Wiring: the subcommand is named, carries its flag, and does not claim to
//     only read, because it walks the menus
//   - Runs: running the subcommand asks for the scanner
func Test_newCurrent(t *testing.T) {
	cmd := newCurrent(appcontext.New())

	t.Run("Wiring", func(t *testing.T) {
		if cmd.Name() != "current" || cmd.Short == "" || cmd.Long == "" {
			t.Errorf("the subcommand is %q, wanted current with its help", cmd.Name())
		}
		if flag := cmd.Flags().Lookup("timeout"); flag == nil || flag.DefValue != "10m0s" {
			t.Errorf("the --timeout flag is %v, wanted a default of 10m0s", flag)
		}
		if cmd.Annotations[appcontext.OnlyReads] != "" {
			t.Error("the subcommand claims to only read, and it walks the menus")
		}
	})

	t.Run("Runs", func(t *testing.T) {
		cmd.SetContext(context.Background())
		if err := cmd.RunE(cmd, nil); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("expected a missing device, got: %v", err)
		}
	})
}

// Test_awaitFix tests the awaitFix function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Found: the position on the screen is reported and the screen left
//   - NoFix: a receiver that finds nothing is reported, and the screen left
//   - Unreachable: a GPS screen that cannot be opened is reported
//   - Stuck: a scanner that will not leave the screen is reported
func Test_awaitFix(t *testing.T) {
	for _, tc := range []struct {
		name    string
		screens []string
		refused bool
		err     string
	}{
		{"Found", walk(gpsInformation, fixed, gpsMenu), false, ""},
		{"NoFix", walk(gpsInformation, acquiring, gpsMenu), false, errNoFix.Error()},
		{"Unreachable", []string{""}, false, "looking for"},
		{"Stuck", walk(gpsInformation, fixed), true, "leaving the GPS screen"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := &stubConn{screens: tc.screens}
			if tc.refused {
				conn.fail = map[string]error{"KEY,M,P": errors.New("the port is gone")}
			}
			app, _, _ := running(conn)

			got, err := awaitFix(context.Background(), app, device.New(conn), 0)
			wants(t, err, tc.err)
			if tc.err == "" && got != here {
				t.Errorf("got %+v, wanted %+v", got, here)
			}
		})
	}
}

// Test_find tests the find function with 100% coverage.
//
// Coverage: 100% (5 test cases covering all branches)
//
// Test cases:
//   - AlreadyOn: a GPS that is on is left on and the position left alone
//   - WasOff: a GPS that was off goes back off, and the position goes back
//   - NoFix: the same, when the receiver found nothing
//   - EnableFails: a GPS that cannot be switched on is reported and put back
//   - RestoreFails: a scanner that cannot be put back is reported
func Test_find(t *testing.T) {
	before := report{Latitude: 38.4208, Longitude: -79.7972, Range: 10}
	enable := walk(setGPSFunction, gpsEnable)
	back := join(walk(setGPSFunction, gpsDisable), walk(setGPSFunction, gpsDisable))
	const put = "LCR,38.420800,-79.797200,10.0"

	for _, tc := range []struct {
		name    string
		on      bool
		screens []string
		puts    int
		err     string
	}{
		{"AlreadyOn", true, walk(gpsInformation, fixed, gpsMenu), 0, ""},
		{"WasOff", false, join(enable, walk(gpsInformation, fixed, gpsMenu), back), 1, ""},
		{"NoFix", false, join(enable, walk(gpsInformation, acquiring, gpsMenu), back), 1, errNoFix.Error()},
		{"EnableFails", false, join([]string{""}, back), 1, "looking for"},
		{"RestoreFails", false, join(enable, walk(gpsInformation, fixed, gpsMenu)), 0, "was not put back to 38.420800, -79.797200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := &stubConn{screens: tc.screens, values: map[string][]string{"LCR": {"38.420800,-79.797200,10.0"}}}
			app, _, _ := running(conn)

			_, err := find(context.Background(), app, device.New(conn), 0, tc.on, before)
			wants(t, err, tc.err)
			if got := conn.count(put); got != tc.puts {
				t.Errorf("the position was put back %d times, wanted %d", got, tc.puts)
			}
		})
	}
}

// Test_leaveFix tests the leaveFix function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Leaves: a screen that lingers for a moment is waited out
//   - KeyFails: a key that cannot be pressed is reported
//   - ReadFails: a screen that cannot be read is reported
//   - Stays: a screen that never goes is reported
func Test_leaveFix(t *testing.T) {
	stays := make([]string, settleAttempts)
	for i := range stays {
		stays[i] = fixed
	}

	for _, tc := range []struct {
		name string
		conn *stubConn
		err  string
	}{
		{"Leaves", &stubConn{screens: []string{fixed, gpsInformation}}, ""},
		{"KeyFails", &stubConn{fail: map[string]error{"KEY,M,P": errors.New("the port is gone")}}, "the port is gone"},
		{"ReadFails", &stubConn{screens: []string{""}}, "leaving the GPS screen"},
		{"Stays", &stubConn{screens: stays}, "still on its GPS screen"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wants(t, leaveFix(context.Background(), device.New(tc.conn)), tc.err)
		})
	}
}

// Test_parseDegrees tests the parseDegrees function with 100% coverage.
//
// Coverage: 100% (5 test cases covering all branches)
//
// Test cases:
//   - degrees, minutes and seconds in each hemisphere, decimal degrees with a
//     letter and with a sign, and text holding no number
func Test_parseDegrees(t *testing.T) {
	for text, want := range map[string]float64{
		"38\x0525'59.00   N":  38.433056,
		"079\x0550'23.00   W": -79.839722,
		"33\x0551'30.00   S":  -33.858333,
		"38.433056   N":       38.433056,
		"-79.839722":          -79.839722,
	} {
		if got, ok := parseDegrees(text); !ok || got != want {
			t.Errorf("parseDegrees(%q) gave %v and %v, wanted %v", text, got, ok, want)
		}
	}
	if _, ok := parseDegrees("N"); ok {
		t.Error("text with no number in it was read as a position")
	}
}

// Test_parseFix tests the parseFix function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Valid: a position the receiver found is read
//   - Acquiring and Disabled: a receiver without one is not a fix
//   - HalfDrawn: a valid status without both halves of a position is not a fix
func Test_parseFix(t *testing.T) {
	if got, ok := parseFix(fixed); !ok || got != here {
		t.Errorf("got %+v and %v, wanted %+v", got, ok, here)
	}
	for name, screen := range map[string]string{
		"Acquiring": acquiring,
		"Disabled":  "GPS Information\n\nStatus: GPS Disabled",
		"HalfDrawn": "GPS Information\n\nStatus: Valid\nSatellites: 6\nLat :  38\x0525'59.00   N",
	} {
		if _, ok := parseFix(screen); ok {
			t.Errorf("%s: the screen was read as a fix", name)
		}
	}
}

// Test_restore tests the restore function with 100% coverage.
//
// Coverage: 100% (6 test cases covering all branches)
//
// Test cases:
//   - Success: the GPS is off and the position is back
//   - SetGPSFails: a setting that cannot be reached is reported
//   - ConfirmGPSFails: a GPS that is still on is reported
//   - SetFails: a position the scanner will not take is reported
//   - ReadFails: a position that cannot be read back is reported
//   - Elsewhere: a scanner that ended up somewhere else is reported
func Test_restore(t *testing.T) {
	const put = "LCR,38.420800,-79.797200,10.0"
	off := join(walk(setGPSFunction, gpsDisable), walk(setGPSFunction, gpsDisable))
	gone := errors.New("the port is gone")

	for _, tc := range []struct {
		name    string
		screens []string
		fail    map[string]error
		reads   string
		err     string
	}{
		{"Success", off, nil, "38.420800,-79.797200,10.0", ""},
		{"SetGPSFails", []string{""}, nil, "", "looking for"},
		{"ConfirmGPSFails", join(walk(setGPSFunction, gpsDisable), walk(setGPSFunction, gpsEnable)), nil, "", "still shows"},
		{"SetFails", off, map[string]error{put: gone}, "", "setting the position"},
		{"ReadFails", off, map[string]error{"LCR": gone}, "", "reading the location"},
		{"Elsewhere", off, nil, "40.000000,-79.797200,10.0", "rather than"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := &stubConn{screens: tc.screens, fail: tc.fail, values: map[string][]string{"LCR": {tc.reads}}}
			err := restore(context.Background(), device.New(conn),
				report{Latitude: 38.4208, Longitude: -79.7972, Range: 10})
			wants(t, err, tc.err)
		})
	}
}

// Test_runCurrent tests the runCurrent function with 100% coverage.
//
// Coverage: 100% (7 test cases covering all branches)
//
// Test cases:
//   - Text: the position the receiver found is written out
//   - JSON: the same, encoded when JSON was asked for
//   - NoFix: no position is written when the receiver found none
//   - NoTimeout: a wait of no time at all is refused
//   - NoDevice: a run with no scanner named is refused
//   - SettingFails: a GPS setting that cannot be read is reported
//   - PositionFails: a position that cannot be read first is reported
func Test_runCurrent(t *testing.T) {
	quick(t)
	on := walk(setGPSFunction, gpsEnable)
	found := join(on, walk(gpsInformation, acquiring, fixed, gpsMenu))

	for _, tc := range []struct {
		name    string
		screens []string
		fail    map[string]error
		output  appcontext.OutputFormat
		timeout time.Duration
		out     string
		err     string
	}{
		{"Text", found, nil, appcontext.OutputText, time.Minute,
			"position:   38.433056, -79.839722\nsatellites: 6\n", ""},
		{"JSON", found, nil, appcontext.OutputJSON, time.Minute, `"latitude": 38.433056`, ""},
		{"NoFix", join(on, walk(gpsInformation, acquiring, acquiring, gpsMenu)), nil,
			appcontext.OutputJSON, time.Nanosecond, "", errNoFix.Error()},
		{"NoTimeout", nil, nil, appcontext.OutputText, 0, "", "want longer than zero"},
		{"SettingFails", []string{""}, nil, appcontext.OutputText, time.Minute, "", "looking for"},
		{"PositionFails", on, map[string]error{"LCR": errors.New("the port is gone")},
			appcontext.OutputText, time.Minute, "", "reading the location"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, out, _ := running(&stubConn{screens: tc.screens, fail: tc.fail,
				values: map[string][]string{"LCR": {"38.420800,-79.797200,10.0"}}})
			app.Config.Output = tc.output

			wants(t, runCurrent(context.Background(), app, tc.timeout), tc.err)
			if !strings.Contains(out.String(), tc.out) || (tc.out == "" && out.Len() != 0) {
				t.Errorf("wrote %q, wanted %q", out.String(), tc.out)
			}
		})
	}

	t.Run("NoDevice", func(t *testing.T) {
		if err := runCurrent(context.Background(), appcontext.New(), time.Minute); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("expected a missing device, got: %v", err)
		}
	})
}

// Test_watchFix tests the watchFix function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Recovers: a lost reply is waited through, and the wait is noted once
//   - Unplugged: a screen that keeps failing is reported
//   - NoFix: a wait that runs out says so
//   - Cancelled: a wait that is interrupted stops
func Test_watchFix(t *testing.T) {
	quick(t)

	t.Run("Recovers", func(t *testing.T) {
		conn := &stubConn{screens: []string{acquiring, "", acquiring, fixed}}
		app, _, notes := running(conn)

		got, err := watchFix(context.Background(), app, device.New(conn), time.Minute)
		wants(t, err, "")
		if got != here {
			t.Errorf("got %+v, wanted %+v", got, here)
		}
		if strings.Count(notes.String(), "Waiting up to 1m0s") != 1 {
			t.Errorf("expected the wait to be noted once, got: %q", notes.String())
		}
	})

	t.Run("Unplugged", func(t *testing.T) {
		conn := &stubConn{}
		app, _, _ := running(conn)

		_, err := watchFix(context.Background(), app, device.New(conn), time.Minute)
		wants(t, err, "reading the GPS screen")
	})

	t.Run("NoFix", func(t *testing.T) {
		conn := &stubConn{screens: []string{acquiring}}
		app, _, _ := running(conn)

		_, err := watchFix(context.Background(), app, device.New(conn), 0)
		if !errors.Is(err, errNoFix) {
			t.Errorf("expected no fix, got: %v", err)
		}
	})

	t.Run("Cancelled", func(t *testing.T) {
		fixInterval = time.Minute
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		conn := &stubConn{screens: []string{acquiring}}
		app, _, _ := running(conn)

		_, err := watchFix(ctx, app, device.New(conn), time.Minute)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected the wait to be cancelled, got: %v", err)
		}
	})
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// Test_runSwitch covers "on", "off" and "toggle".
//
// Coverage: 100% (9 test cases covering every branch)
//
// Test cases:
//   - OnAndOff: only the key that changes is sent, at each level
//   - Already: a key that is already right is reported and not sent
//   - Toggle: each key goes to what it is not, once however often it is named
//   - All: --all alone covers every key, and after a key everything under it
//   - Above: switching on under a key that is off says so, once for each
//   - Silent: switching the last list off says there is nothing to scan
//   - JSON: every field is given
//   - Refusals: a key that cannot be switched is refused with the reason
//   - Failures: any failed request is reported
func Test_runSwitch(t *testing.T) {
	fast(t)

	// Verify what is sent at each level.
	t.Run("OnAndOff", func(t *testing.T) {
		for _, key := range []string{"5", "5.1", "5.1.2", "5.3.6"} {
			r := newRadio()
			app, _, _ := newApp(t, r)
			out, _ := must(t, app, "off", key)
			has(t, out, key+" is off: ")
			if got := r.wrote(); !slices.Equal(got, []string{key + "=1"}) || !r.off[key] {
				t.Errorf("off %s sent %v", key, got)
			}
			must(t, app, "on", key)
			if got := r.wrote(); !slices.Equal(got, []string{key + "=1", key + "=2"}) || r.off[key] {
				t.Errorf("on %s sent %v", key, got)
			}
		}
	})

	// Verify that nothing is sent when there is nothing to do.
	t.Run("Already", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		out, _ := must(t, app, "on", "5.1.2")
		if out != "5.1.2 is already on: department \"FIRE\", department \"POLICE\"\n" || len(r.wrote()) != 0 {
			t.Errorf("wrote %q having sent %v", out, r.wrote())
		}
	})

	// Verify that naming a key twice does not switch it back.
	t.Run("Toggle", func(t *testing.T) {
		r := newRadio()
		r.off["7"] = true
		app, _, _ := newApp(t, r)
		must(t, app, "toggle", "7", "5.1", "05.1")
		if r.off["7"] || !r.off["5.1"] {
			t.Errorf("left %v, want 7 on and 5.1 off", r.off)
		}
	})

	// Verify what --all reaches.
	t.Run("All", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		must(t, app, "off", "5.3", "--all")
		if got := r.wrote(); !slices.Equal(got, []string{"5.3=1", "5.3.4=1", "5.3.6=1"}) {
			t.Errorf("off 5.3 --all sent %v", got)
		}
		must(t, app, "off", "--all")
		for _, key := range []string{"5", "5.1", "5.1.2", "5.3", "5.3.4", "5.3.6", "7", "7.1"} {
			if !r.off[key] {
				t.Errorf("off --all left %s on", key)
			}
		}
		out, _ := must(t, app, "on", "--all")
		if strings.Count(out, " is on: ") != 8 {
			t.Errorf("on --all wrote %q, want eight keys", out)
		}

		app, _, _ = newApp(t, &radio{})
		refuses(t, app, "nothing being scanned has one", "on", "--all")
	})

	// Verify the warning about a key above.
	t.Run("Above", func(t *testing.T) {
		r := newRadio()
		r.off["5"], r.off["5.1"] = true, true
		app, _, _ := newApp(t, r)
		_, notes := must(t, app, "on", "5.1.2", "5.3")
		has(t, notes, "Quick key 5.1 is off", "Quick key 5 is off")
		if strings.Count(notes, "Quick key 5 is off") != 1 {
			t.Errorf("wrote %q, want each key named once", notes)
		}
	})

	// Verify the warning about nothing being left.
	t.Run("Silent", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		_, notes := must(t, app, "off", "5", "7")
		has(t, notes, "nothing to scan")
	})

	// Verify the fields.
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app, "off", "5.1.2")
		var got []switched
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 {
			t.Fatalf("decoding %q: %v", out, err)
		}
		if got[0].Address != "5.1.2" || got[0].State != stateOff || !got[0].Changed ||
			!slices.Equal(got[0].Controls, []controlled{{kindDepartment, "FIRE"}, {kindDepartment, "POLICE"}}) {
			t.Errorf("got %+v", got[0])
		}
	})

	// Verify each reason a key cannot be switched, and that nothing is sent.
	t.Run("Refusals", func(t *testing.T) {
		r := newRadio()
		r.get("TOWER").empty = true
		app, _, _ := newApp(t, r)
		refuses(t, app, "no quick key was named", "on")
		refuses(t, app, "is not a quick key", "off", "five")
		refuses(t, app, "is not a quick key", "toggle", "five")
		refuses(t, app, "nothing has quick key 8", "on", "8")
		refuses(t, app, "nothing has quick key 5.9", "on", "5.9")
		refuses(t, app, `list "MARLINTON", which is not being scanned`, "on", "9")
		refuses(t, app, `list "MARLINTON", which is not being scanned`, "on", "9.1")
		refuses(t, app, "nothing in it to scan", "on", "5.3.6")
		if len(r.wrote()) != 0 {
			t.Errorf("sent %v, want nothing", r.wrote())
		}
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		everyFailure(t, func(*radio) {}, func(*radio) bool { return false }, "off", "5", "5.1", "5.1.2")

		app, _, _ := newApp(t, nil)
		if _, _, err := do(t, app, "on", "5"); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("reported %v, want no scanner", err)
		}
		app, _, _ = newApp(t, newRadio())
		app.Config.Output, app.Stdout = appcontext.OutputJSON, failWriter{}
		if err := runSwitch(context.Background(), app, []address{"5"}, false, func(bool) bool { return true }); err == nil {
			t.Error("a failed write was not reported")
		}
	})
}

// Test_runOnly covers "only".
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - List: the other lists go off and what is in the list stays as it was
//   - Deep: everything above the key goes on, and each level is narrowed
//   - Several: keys in different lists are both kept
//   - Keyless: what has no key is named, along with the built-in sources
//   - Failures: a key that cannot be switched and any failed request are reported
func Test_runOnly(t *testing.T) {
	fast(t)

	// Verify one list.
	t.Run("List", func(t *testing.T) {
		r := newRadio()
		r.off["5"], r.off["5.1"] = true, true
		app, _, _ := newApp(t, r)
		out, notes := must(t, app, "only", "5")
		if r.off["5"] || !r.off["7"] || !r.off["5.1"] {
			t.Errorf("left %v, want 5 on, 7 off and 5.1 as it was", r.off)
		}
		if out != "5 is on: list \"GREENDALE\"\n7 is off: list \"GREEN BANK\"\n" || notes != "" {
			t.Errorf("wrote %q and %q", out, notes)
		}
	})

	// Verify a department's key.
	t.Run("Deep", func(t *testing.T) {
		r := newRadio()
		r.off["5"], r.off["5.1"] = true, true
		app, _, _ := newApp(t, r)
		_, notes := must(t, app, "only", "5.1.2")
		for key, off := range map[string]bool{"5": false, "5.1": false, "5.1.2": false, "5.3": true, "7": true, "7.1": false, "5.3.4": false} {
			if r.off[key] != off {
				t.Errorf("left %s off = %v, want %v", key, r.off[key], off)
			}
		}
		has(t, notes, `department "ROADS"`, `system "CASS"`)
	})

	// Verify more than one.
	t.Run("Several", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		must(t, app, "only", "7", "5.3")
		if r.off["5"] || r.off["7"] || !r.off["5.1"] || r.off["5.3"] || r.off["7.1"] {
			t.Errorf("left %v, want 5.1 alone off", r.off)
		}
	})

	// Verify what cannot be switched off.
	t.Run("Keyless", func(t *testing.T) {
		r := newRadio()
		r.builtIn = `<FL Name="Full Database" Index="4294967295" Monitor="On"/>`
		r.get("GREEN BANK").key = "None"
		app, _, _ := newApp(t, r)
		_, notes := must(t, app, "only", "5")
		has(t, notes, `"Full Database", list "GREEN BANK"`)
		if strings.Contains(notes, "CASS") || strings.Contains(notes, "OBSERVATORY") {
			t.Errorf("wrote %q, want only the level that was narrowed", notes)
		}
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		everyFailure(t, func(*radio) {}, func(*radio) bool { return false }, "only", "5.1")

		app, _, _ := newApp(t, newRadio())
		refuses(t, app, "is not a quick key", "only", "five")
		refuses(t, app, "nothing has quick key 8", "only", "8")
		app.Config.Output, app.Stdout = appcontext.OutputJSON, failWriter{}
		if err := runOnly(context.Background(), app, []address{"5"}); err == nil {
			t.Error("a failed write was not reported")
		}
	})
}

// Test_confirm covers reading a switch back.
//
// Coverage: 100% (2 test cases covering the paths the commands above do not reach)
//
// Test cases:
//   - Ignored: a scanner that answers OK and changes nothing is caught
//   - Cancelled: a run that is cancelled while waiting stops
func Test_confirm(t *testing.T) {
	fast(t)

	// Verify that OK is not taken for an answer.
	t.Run("Ignored", func(t *testing.T) {
		r := newRadio()
		r.stuck = true
		app, _, _ := newApp(t, r)
		refuses(t, app, "still reports quick key 5.1 as it was", "off", "5.1")
	})

	// Verify that the wait can be interrupted.
	t.Run("Cancelled", func(t *testing.T) {
		r := newRadio()
		r.stuck = true
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		writes := make([]device.QuickKeyState, device.QuickKeyCount)
		writes[5] = device.QuickKeyDisabled
		s := &snapshot{states: map[address][]device.QuickKeyState{}}
		if err := s.confirm(ctx, device.New(fakeConn{reply: r.reply}), "", writes); !errors.Is(err, context.Canceled) {
			t.Errorf("reported %v, want the cancellation", err)
		}
	})
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// TestNew covers the command New builds.
//
// Coverage: 100% (2 test cases covering the command and its subcommands)
//
// Test cases:
//   - Wiring: every subcommand is attached and described
//   - ReadsOnly: only the two that change nothing may run beside another command
func TestNew(t *testing.T) {
	cmd := New(appcontext.New())

	// Verify what is attached.
	t.Run("Wiring", func(t *testing.T) {
		want := "clear forget load off on only save saved search set startup toggle"
		var names []string
		for _, sub := range cmd.Commands() {
			names = append(names, sub.Name())
			if sub.Short == "" || sub.Long == "" || sub.Args == nil {
				t.Errorf("%s is missing its description or its argument rule", sub.Name())
			}
		}
		if cmd.Name() != "quick-keys" || strings.Join(names, " ") != want {
			t.Errorf("%s has %v, want %s", cmd.Name(), names, want)
		}
	})

	// Verify the annotation that lets a command run beside another.
	t.Run("ReadsOnly", func(t *testing.T) {
		if cmd.Annotations[appcontext.OnlyReads] != "true" {
			t.Error("the listing is not marked as only reading")
		}
		for _, sub := range cmd.Commands() {
			if marked := sub.Annotations[appcontext.OnlyReads] == "true"; marked != (sub.Name() == "saved") {
				t.Errorf("%s is marked %v as only reading", sub.Name(), marked)
			}
		}
	})
}

// Test_runList covers the listing.
//
// Coverage: 100% (8 test cases covering every branch of runList, read and
// noteSilent)
//
// Test cases:
//   - Table: every entry is shown with its whole key and its state
//   - Inactive: keys the scanner is not using are told apart and explained
//   - JSON: every field is given
//   - Silent: a scanner with every list off is said to have nothing to scan
//   - BuiltIn: a built-in source being scanned is something to scan
//   - Empty: a scanner with no lists is not an error
//   - Refused: a scanner in a menu is explained
//   - Failures: any failed request, a missing scanner and a closed pipe are reported
func Test_runList(t *testing.T) {
	// Verify the table and the note about the list that cannot be read.
	t.Run("Table", func(t *testing.T) {
		r := newRadio()
		r.off["5.1"] = true
		app, _, _ := newApp(t, r)
		out, notes := must(t, app)
		want := "" +
			"NAME           KIND        QUICK KEY  STATE\n" +
			"GREENDALE      list        5          on\n" +
			"  DURBIN       system      5.1        off\n" +
			"    FIRE       department  5.1.2      on\n" +
			"    POLICE     department  5.1.2      on\n" +
			"    ROADS      department  -          -\n" +
			"  CASS         system      -          -\n" +
			"  ARBOVALE     system      5.3        on\n" +
			"    DISPATCH   department  5.3.4      on\n" +
			"    TOWER      site        5.3.6      on\n" +
			"GREEN BANK     list        7          on\n" +
			"  OBSERVATORY  system      7.1        on\n" +
			"MARLINTON      list        9          not scanned\n"
		if out != want {
			t.Errorf("wrote:\n%s\nwant:\n%s", out, want)
		}
		has(t, notes, "does not say what is in a list that is not scanned")
		if strings.Contains(notes, "inactive") || strings.Contains(notes, "nothing to scan") {
			t.Errorf("wrote %q, want only the one note", notes)
		}
	})

	// Verify a system with nothing in it, and one whose list has no key.
	t.Run("Inactive", func(t *testing.T) {
		r := newRadio()
		r.get("DURBIN").empty = true
		r.get("GREEN BANK").key = "None"
		app, _, _ := newApp(t, r)
		out, notes := must(t, app)
		has(t, out, "DURBIN       system      5.1        inactive", "OBSERVATORY  system      1          inactive")
		has(t, notes, "An inactive key cannot be switched")
	})

	// Verify the fields.
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app)
		var got []entry
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("decoding %q: %v", out, err)
		}
		if len(got) != 12 {
			t.Fatalf("got %d entries, want 12", len(got))
		}
		if !*got[0].Scanned || got[0].In != "" || *got[11].Scanned || got[11].State != stateInactive {
			t.Errorf("the lists came back as %+v and %+v", got[0], got[11])
		}
		want := entry{Kind: kindDepartment, Name: "FIRE", Index: "11", In: "DURBIN", QuickKey: "2", Address: "5.1.2", State: stateOn}
		if got[2] != want {
			t.Errorf("got %+v, want %+v", got[2], want)
		}
		if got[4].State != stateNone || got[4].QuickKey != "" || got[4].Address != "" {
			t.Errorf("got %+v, want no key", got[4])
		}
	})

	// Verify the warning about nothing being on.
	t.Run("Silent", func(t *testing.T) {
		r := newRadio()
		r.off["5"], r.off["7"] = true, true
		app, _, _ := newApp(t, r)
		_, notes := must(t, app)
		has(t, notes, "nothing to scan")
	})

	// Verify that the built-in database counts as something to scan.
	t.Run("BuiltIn", func(t *testing.T) {
		r := newRadio()
		r.off["5"], r.off["7"] = true, true
		r.builtIn = `<FL Name="Full Database" Index="4294967295" Monitor="On"/><FL Name="Search with Scan" Index="4261412864" Monitor="Off"/>`
		app, _, _ := newApp(t, r)
		out, notes := must(t, app)
		if strings.Contains(notes, "nothing to scan") || strings.Contains(out, "Full Database") {
			t.Errorf("wrote %q and %q, want no warning and no built-in source", out, notes)
		}
	})

	// Verify a scanner with nothing on it.
	t.Run("Empty", func(t *testing.T) {
		app, _, _ := newApp(t, &radio{})
		out, notes := must(t, app)
		if out != "" {
			t.Errorf("wrote %q, want nothing", out)
		}
		has(t, notes, "no favorites lists")
		app.Config.Output = appcontext.OutputJSON
		if out, _ := must(t, app); strings.TrimSpace(out) != "[]" {
			t.Errorf("wrote %q, want an empty array", out)
		}
	})

	// Verify what is said when the scanner is in a menu.
	t.Run("Refused", func(t *testing.T) {
		r := newRadio()
		r.page = "top"
		app, _, _ := newApp(t, r)
		refuses(t, app, "run \"radiocli scan\"")
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		everyFailure(t, func(*radio) {}, func(*radio) bool { return false })

		app, _, _ := newApp(t, nil)
		if _, _, err := do(t, app); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("reported %v, want no scanner", err)
		}
		app, _, _ = newApp(t, newRadio())
		app.Stdout = failWriter{}
		if err := runList(context.Background(), app); err == nil || !strings.Contains(err.Error(), "writing the quick keys") {
			t.Errorf("reported %v, want the failed write", err)
		}
	})
}

// Test_find covers looking an entry up.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Found: a name in any case and an index both work, within one kind
//   - Several: a name two entries have is refused with the indexes to use
//   - Missing: the refusal names the lists that could not be looked in
//   - MissingList: a list that is not there is refused
func Test_find(t *testing.T) {
	snap := func(t *testing.T, r *radio) *snapshot {
		t.Helper()
		s, err := read(context.Background(), device.New(fakeConn{reply: r.reply}))
		if err != nil {
			t.Fatalf("reading: %v", err)
		}
		return s
	}

	// Verify the ways to name one.
	t.Run("Found", func(t *testing.T) {
		s := snap(t, newRadio())
		for _, want := range []string{"fire", "11"} {
			if n, err := s.find(kindDepartment, want); err != nil || n.name != "FIRE" {
				t.Errorf("%q found %+v and %v, want FIRE", want, n, err)
			}
		}
		if _, err := s.find(kindSite, "FIRE"); err == nil {
			t.Error("a department was found as a site")
		}
	})

	// Verify a name that is not unique.
	t.Run("Several", func(t *testing.T) {
		r := newRadio()
		r.get("DISPATCH").name = "FIRE"
		_, err := snap(t, r).find(kindDepartment, "FIRE")
		if err == nil {
			t.Fatal("one of two was chosen")
		}
		has(t, err.Error(), `11 (in "DURBIN")`, `31 (in "ARBOVALE")`)

		r = newRadio()
		r.get("GREEN BANK").name = "GREENDALE"
		if _, err := snap(t, r).find(kindList, "GREENDALE"); err == nil || !strings.HasSuffix(err.Error(), ": 1, 2") {
			t.Errorf("reported %v, want the two indexes", err)
		}
	})

	// Verify that a list nobody could look in is owned up to.
	t.Run("Missing", func(t *testing.T) {
		r := newRadio()
		_, err := snap(t, r).find(kindSystem, "NOWHERE")
		if err == nil {
			t.Fatal("something was found")
		}
		has(t, err.Error(), `Not being scanned: "MARLINTON"`, "favorites scan")

		r.get("MARLINTON").monitored = true
		if _, err := snap(t, r).find(kindSystem, "NOWHERE"); err == nil || strings.Contains(err.Error(), "MARLINTON") {
			t.Errorf("reported %v, want no mention of a list that was looked in", err)
		}
	})

	// Verify a list by a name it does not have.
	t.Run("MissingList", func(t *testing.T) {
		if _, err := snap(t, newRadio()).find(kindList, "Full Database"); err == nil || !strings.Contains(err.Error(), "built-in") {
			t.Errorf("reported %v, want the built-in sources explained", err)
		}
	})
}

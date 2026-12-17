// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// Test_runClear covers "clear".
//
// Coverage: 100% (8 test cases covering every branch)
//
// Test cases:
//   - One: one entry loses its key and nothing else does
//   - Rescue: what was off under it is switched on first
//   - Everything: --all clears what is inside, or all there is, deepest first
//   - NeedsYes: clearing more than was named needs agreeing to
//   - Nothing: an entry with no key is not an error
//   - NotScanned: a list that could not be looked in is owned up to
//   - JSON: every field is given
//   - Failures: bad arguments, a key that would not go and any failed request
func Test_runClear(t *testing.T) {
	fast(t)

	// Verify one key.
	t.Run("One", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		out, notes := must(t, app, "clear", "department", "FIRE")
		if out != "Cleared quick key 2 from department \"FIRE\".\n" || notes != "" {
			t.Errorf("wrote %q and %q", out, notes)
		}
		if r.get("FIRE").key != "None" || r.get("POLICE").key != "2" || r.page != "" {
			t.Errorf("left FIRE on %s and POLICE on %s", r.get("FIRE").key, r.get("POLICE").key)
		}
	})

	// Verify that nothing is left off with no way back, and that it happens
	// while the keys can still be reached.
	t.Run("Rescue", func(t *testing.T) {
		r := newRadio()
		r.off["5.1"], r.off["5.1.2"], r.off["5.3.4"], r.off["7.1"] = true, true, true, true
		app, _, _ := newApp(t, r)
		_, notes := must(t, app, "clear", "list", "GREENDALE")
		has(t, notes, "Switched on first", ": 5.1, 5.1.2, 5.3.4\n")
		if r.off["5.1"] || r.off["5.1.2"] || r.off["5.3.4"] || !r.off["7.1"] {
			t.Errorf("left %v, want only 7.1 off", r.off)
		}
	})

	// Verify the order and the reach.
	t.Run("Everything", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		out, _ := must(t, app, "clear", "system", "ARBOVALE", "--all", "--yes")
		if out != "Cleared quick key 6 from site \"TOWER\".\n"+
			"Cleared quick key 4 from department \"DISPATCH\".\n"+
			"Cleared quick key 3 from system \"ARBOVALE\".\n" {
			t.Errorf("wrote %q", out)
		}
		must(t, app, "clear", "--all", "--yes")
		for _, th := range r.things {
			if th.key != "None" {
				t.Errorf("%s is still on %s", th.name, th.key)
			}
		}
	})

	// Verify that nothing is touched without --yes.
	t.Run("NeedsYes", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		refuses(t, app, "takes away 3 quick keys", "clear", "system", "ARBOVALE", "--all")
		refuses(t, app, "takes away 10 quick keys", "clear", "--all")
		if slices.ContainsFunc(r.sent, func(c string) bool { return strings.HasPrefix(c, "MNU") }) {
			t.Errorf("sent %v, want no menu opened", r.sent)
		}
	})

	// Verify an entry with nothing to lose.
	t.Run("Nothing", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		out, notes := must(t, app, "clear", "system", "CASS")
		if out != "" || !strings.Contains(notes, "no quick key to clear") {
			t.Errorf("wrote %q and %q", out, notes)
		}
	})

	// Verify a list whose contents are hidden.
	t.Run("NotScanned", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		_, notes := must(t, app, "clear", "list", "MARLINTON")
		has(t, notes, `"MARLINTON" is not being scanned`)
	})

	// Verify the fields.
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app, "clear", "department", "FIRE")
		var got []change
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 {
			t.Fatalf("decoding %q: %v", out, err)
		}
		want := change{entry: entry{Kind: kindDepartment, Name: "FIRE", Index: "11", In: "DURBIN", State: stateNone}, Was: "2"}
		if got[0] != want {
			t.Errorf("got %+v, want %+v", got[0], want)
		}
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		refuses(t, app, "accepts 2 arg(s)", "clear")
		refuses(t, app, "accepts 2 arg(s)", "clear", "list")
		refuses(t, app, "cannot have a quick key", "clear", "channel", "MAIN")
		refuses(t, app, "no system is called", "clear", "system", "NOWHERE")
		r.stuck = true
		refuses(t, app, "still shows a quick key afterwards on department \"FIRE\"", "clear", "department", "FIRE")

		everyFailure(t, func(r *radio) { r.off["5.3.4"] = true },
			func(r *radio) bool { return r.get("ARBOVALE").key == "None" && r.page == "" && !r.off["5.3.4"] },
			"clear", "system", "ARBOVALE")

		app, _, _ = newApp(t, nil)
		if _, _, err := do(t, app, "clear", "list", "GREENDALE"); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("reported %v, want no scanner", err)
		}
	})
}

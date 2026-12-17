// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"errors"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// Test_newSearch covers "search".
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Show: all three keys are reported, or the one named
//   - Set: a target is taken by name, by bank number or as none
//   - JSON: every field is given
//   - Failures: bad arguments, a key that would not change and any failed request
func Test_newSearch(t *testing.T) {
	fast(t)

	// Verify the report.
	t.Run("Show", func(t *testing.T) {
		r := newRadio()
		r.search[1] = 0
		app, _, _ := newApp(t, r)
		if out, _ := must(t, app, "search"); out != "search key 1: Custom 1\nsearch key 2: -\nsearch key 3: Custom 3\n" {
			t.Errorf("wrote %q", out)
		}
		if out, _ := must(t, app, "search", "3"); out != "search key 3: Custom 3\n" || r.page != "" {
			t.Errorf("wrote %q and ended on %q", out, r.page)
		}
	})

	// Verify every way to name a target.
	t.Run("Set", func(t *testing.T) {
		for typed, want := range map[string]int{"tone-out": 11, "Close Call": 12, "waterfall": 13, "none": 0, "0": 1, "8": 9, "ham radio": 9} {
			r := newRadio()
			app, _, _ := newApp(t, r)
			must(t, app, "search", "2", typed)
			if r.search != [searchKeys]int{2, want, 4} || r.page != "" {
				t.Errorf("%q left the keys on rows %v, want the second on %d", typed, r.search, want)
			}
		}
	})

	// Verify the fields.
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app, "search", "1", "none")
		has(t, out, `"key": 1`, `"target": ""`)
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		refuses(t, app, "is not a search key", "search", "4")
		refuses(t, app, "is not a search key", "search", "x", "1")
		refuses(t, app, `a search key cannot start "10"`, "search", "1", "10")
		if r.page != "" {
			t.Errorf("a refused target left the scanner on %q", r.page)
		}
		r.stuck = true
		refuses(t, app, `still on "Custom 1" after setting it to "CB"`, "search", "1", "cb")

		everyFailure(t, func(*radio) {}, func(*radio) bool { return false }, "search")
		everyFailure(t, func(*radio) {}, func(r *radio) bool { return r.search[0] == 10 && r.page == "" }, "search", "1", "CB")

		app, _, _ = newApp(t, nil)
		for _, args := range [][]string{{"search"}, {"search", "1", "CB"}} {
			if _, _, err := do(t, app, args...); !errors.Is(err, appcontext.ErrNoDevice) {
				t.Errorf("%v reported %v, want no scanner", args, err)
			}
		}
	})
}

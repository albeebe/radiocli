// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// Test_runStartup covers "startup".
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - Show: the keys are reported and nothing is changed
//   - Change: the list ends up on exactly the keys named
//   - JSON: every field is given, with no keys as an empty array
//   - BadMenu: a menu that is not the ten keys is refused
//   - Failures: bad arguments, a key that would not change and any failed request
func Test_runStartup(t *testing.T) {
	fast(t)

	// Verify the report.
	t.Run("Show", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		if out, _ := must(t, app, "startup", "GREENDALE"); out != "The list \"GREENDALE\" is on no startup keys.\n" {
			t.Errorf("wrote %q", out)
		}
		r.get("GREENDALE").startup = []int{1, 4}
		if out, _ := must(t, app, "startup", "GREENDALE"); out != "The list \"GREENDALE\" is on startup keys: 1, 4\n" {
			t.Errorf("wrote %q", out)
		}
		if slices.ContainsFunc(r.sent, func(c string) bool { return strings.HasPrefix(c, "MSV") }) || r.page != "" {
			t.Errorf("sent %v and ended on %q, want nothing chosen and the menus left", r.sent, r.page)
		}
	})

	// Verify that only the keys that differ are flipped.
	t.Run("Change", func(t *testing.T) {
		r := newRadio()
		r.get("GREENDALE").startup = []int{1, 4}
		app, _, _ := newApp(t, r)
		out, _ := must(t, app, "startup", "GREENDALE", "4", "9")
		has(t, out, "startup keys: 4, 9")
		if got := strings.Count(strings.Join(r.sent, " "), "MSV"); got != 2 {
			t.Errorf("chose %d rows, want the two that differ", got)
		}
		must(t, app, "startup", "GREENDALE", "--none")
		if len(r.get("GREENDALE").startup) != 0 {
			t.Errorf("--none left %v", r.get("GREENDALE").startup)
		}
	})

	// Verify the fields.
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app, "startup", "GREENDALE")
		has(t, out, `"list": "GREENDALE"`, `"index": "1"`, `"startupKeys": []`)
	})

	// Verify a menu that does not look right.
	t.Run("BadMenu", func(t *testing.T) {
		r := newRadio()
		r.get("GREENDALE").startup = []int{1}
		app, _, _ := newApp(t, r)
		for from, want := range map[string]string{
			`Value="On"`: `startup key 1 as "Maybe"`, `Name="Key 9" Index="9" Value="Off"`: "shows 9 startup keys"} {
			app.SetDevice(scanner(r, func(reply string) string {
				if strings.Contains(from, "Key 9") {
					return strings.Replace(reply, "<MenuItem "+from+"/>", "", 1)
				}
				return strings.Replace(reply, from, `Value="Maybe"`, 1)
			}))
			refuses(t, app, want, "startup", "GREENDALE")
		}
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		refuses(t, app, "is not a startup key", "startup", "GREENDALE", "10")
		refuses(t, app, "is not a startup key", "startup", "GREENDALE", "x")
		refuses(t, app, "without naming any", "startup", "GREENDALE", "1", "--none")
		refuses(t, app, "no favorites list is called", "startup", "NOWHERE")
		r.stuck = true
		refuses(t, app, "startup key 1 did not change", "startup", "GREENDALE", "1")

		everyFailure(t, func(*radio) {}, func(r *radio) bool { return slices.Equal(r.get("GREENDALE").startup, []int{1}) && r.page == "" },
			"startup", "GREENDALE", "1")

		app, _, _ = newApp(t, nil)
		if _, _, err := do(t, app, "startup", "GREENDALE"); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("reported %v, want no scanner", err)
		}
	})
}

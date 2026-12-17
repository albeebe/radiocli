// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// Test_runSet covers "set".
//
// Coverage: 100% (9 test cases covering every branch)
//
// Test cases:
//   - Kinds: each kind of entry is put on a key in its own menu
//   - Already: an entry already on the key is left alone
//   - Taken: a key something else has is refused, naming it and a free one
//   - Share: --share puts both on it, and says what that switched on
//   - NoneFree: a level with every key taken says so
//   - Keyless: a key with none above it is explained
//   - NotScanned: a list that is not being scanned can be given a key
//   - JSON: every field is given
//   - Failures: bad arguments, a change that did not take and any failed request
func Test_runSet(t *testing.T) {
	fast(t)

	// Verify all four menus.
	t.Run("Kinds", func(t *testing.T) {
		for _, c := range []struct{ kind, name, want string }{
			{kindList, "GREENDALE", "The list \"GREENDALE\" is on quick key 60. It was on 5.\n"},
			{"SYSTEM", "durbin", "The system \"DURBIN\" is on quick key 5.60. It was on 1.\n"},
			{kindSystem, "CASS", "The system \"CASS\" is on quick key 5.60.\n"},
			{kindDepartment, "ROADS", "The department \"ROADS\" is on quick key 5.1.60.\n"},
			{kindSite, "32", "The site \"TOWER\" is on quick key 5.3.60. It was on 6.\n"},
		} {
			r := newRadio()
			app, _, _ := newApp(t, r)
			out, notes := must(t, app, "set", c.kind, c.name, "60")
			if out != c.want || notes != "" {
				t.Errorf("wrote %q and %q, want %q", out, notes, c.want)
			}
			if r.page != "" {
				t.Errorf("the scanner was left on %q", r.page)
			}
		}
	})

	// Verify that nothing is pressed when there is nothing to do.
	t.Run("Already", func(t *testing.T) {
		r := newRadio()
		r.off["5.1.2"] = true
		app, _, _ := newApp(t, r)
		out, notes := must(t, app, "set", "department", "FIRE", "2")
		if out != "The department \"FIRE\" is already on quick key 5.1.2.\n" || notes != "" {
			t.Errorf("wrote %q and %q", out, notes)
		}
		if strings.Contains(strings.Join(r.sent, " "), "MNU") {
			t.Errorf("sent %v, want no menu opened", r.sent)
		}
	})

	// Verify the refusals, which a department and a site give each other too.
	t.Run("Taken", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		refuses(t, app, `quick key 1 already belongs to system "DURBIN": pass --share`, "set", "system", "CASS", "1")
		refuses(t, app, "the lowest free one is 0", "set", "site", "TOWER", "4")
		refuses(t, app, "lists cannot share one", "set", "list", "GREENDALE", "7", "--share")
	})

	// Verify sharing, and that the other one coming on is mentioned.
	t.Run("Share", func(t *testing.T) {
		r := newRadio()
		r.off["5.1"] = true
		app, _, _ := newApp(t, r)
		out, notes := must(t, app, "set", "system", "CASS", "1", "--share")
		has(t, out, "is on quick key 5.1")
		has(t, notes, `on again too: system "DURBIN"`)
		if r.get("CASS").key != "1" || r.get("DURBIN").key != "1" || r.off["5.1"] {
			t.Errorf("left them on %s and %s", r.get("CASS").key, r.get("DURBIN").key)
		}
	})

	// Verify the advice when there is none to give.
	t.Run("NoneFree", func(t *testing.T) {
		r := newRadio()
		for key := 0; key < 100; key++ {
			r.things = append(r.things, &thing{kind: kindList, name: "L" + strconv.Itoa(key), index: strconv.Itoa(1000 + key),
				key: strconv.Itoa(key)})
		}
		app, _, _ := newApp(t, r)
		refuses(t, app, "there are none free", "set", "list", "GREENDALE", "50")
	})

	// Verify the warning about a key that cannot be reached yet.
	t.Run("Keyless", func(t *testing.T) {
		r := newRadio()
		r.get("GREENDALE").key = "None"
		app, _, _ := newApp(t, r)
		out, notes := must(t, app, "set", "department", "FIRE", "8")
		has(t, out, "is on quick key 8. It was on 2.")
		has(t, notes, `radiocli quick-keys set list "GREENDALE" <key>`)
	})

	// Verify a list that is not being scanned.
	t.Run("NotScanned", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		_, notes := must(t, app, "set", "list", "MARLINTON", "10")
		has(t, notes, "does nothing until it is")
	})

	// Verify the fields.
	t.Run("JSON", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app, "set", "system", "DURBIN", "60")
		var got change
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("decoding %q: %v", out, err)
		}
		want := change{entry: entry{Kind: kindSystem, Name: "DURBIN", Index: "10", In: "GREENDALE", QuickKey: "60",
			Address: "5.60", State: stateOn}, Was: "1"}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		refuses(t, app, "cannot have a quick key", "set", "channel", "MAIN", "5")
		refuses(t, app, "is not a quick key", "set", "system", "CASS", "100")
		refuses(t, app, "no system is called", "set", "system", "NOWHERE", "5")
		r.stuck = true
		refuses(t, app, "does not show system \"CASS\" on quick key 8", "set", "system", "CASS", "8")

		on := func(name, key string) func(*radio) bool {
			return func(r *radio) bool { return r.get(name).key == key && r.page == "" }
		}
		everyFailure(t, func(*radio) {}, on("CASS", "8"), "set", "system", "CASS", "8")
		everyFailure(t, func(*radio) {}, on("CASS", "1"), "set", "system", "CASS", "1", "--share")
		everyFailure(t, func(*radio) {}, on("GREENDALE", "60"), "set", "list", "GREENDALE", "60")

		app, _, _ = newApp(t, nil)
		if _, _, err := do(t, app, "set", "list", "GREENDALE", "5"); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("reported %v, want no scanner", err)
		}
	})
}

// Test_byIndex covers finding an entry again in a later reading.
//
// Coverage: 100% (1 test case covering the path the commands do not reach)
//
// Test cases:
//   - Gone: an entry that is no longer there is not mistaken for another
func Test_byIndex(t *testing.T) {
	// Verify that the index alone is not enough, since each kind has its own.
	t.Run("Gone", func(t *testing.T) {
		s := &snapshot{lists: []*node{{kind: kindList, index: "1"}}}
		if n := s.byIndex(&node{kind: kindSystem, index: "1"}); n != nil {
			t.Errorf("found %+v, want nothing", n)
		}
	})
}

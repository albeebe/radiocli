// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package suite

// This file runs late because it creates entries on the scanner, which is the
// slow end of the suite. See harness_test.go.
//
// Everything that switches or assigns a key does it while the suite's own list
// is the only one being scanned. The scanner ignores a switch for a list it is
// not scanning, so "only" and "--all" cannot reach anybody's own keys from here.
//
// "quick-keys clear --all" with nothing named is the exception, because it takes
// the key from every list on the scanner whether it is scanned or not. It is
// never run with --yes.

import (
	"strconv"
	"testing"
)

// keyed is one entry in the quick key listing.
type keyed struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Index    string `json:"index"`
	Scanned  *bool  `json:"scanned"`
	QuickKey string `json:"quickKey"`
	Address  string `json:"address"`
	State    string `json:"state"`
}

// readKeys reads the quick key listing.
func readKeys(t *testing.T) []keyed {
	t.Helper()

	var all []keyed
	mustJSON(t, &all, "quick-keys")
	return all
}

// keyOf reports how one entry is listed, failing the test if it is not.
func keyOf(t *testing.T, kind, name string) keyed {
	t.Helper()

	for _, k := range readKeys(t) {
		if k.Kind == kind && k.Name == name {
			return k
		}
	}
	t.Fatalf("the %s %q is not in the quick key listing", kind, name)
	return keyed{}
}

// wantState checks whether an entry's key is on.
func wantState(t *testing.T, kind, name, want string) {
	t.Helper()

	if got := keyOf(t, kind, name).State; got != want {
		t.Errorf("the %s %q is %q, wanted %q", kind, name, got, want)
	}
}

// freeListKey finds a quick key no list on the scanner has, since two lists
// cannot have one.
func freeListKey(t *testing.T) string {
	t.Helper()

	taken := map[string]bool{}
	for _, k := range readKeys(t) {
		if k.Kind == "list" {
			taken[k.QuickKey] = true
		}
	}
	for n := 0; n < 100; n++ {
		if key := strconv.Itoa(n); !taken[key] {
			return key
		}
	}
	t.Skip("every quick key on the scanner belongs to a list")
	return ""
}

// TestQuickKeys checks the listing against the favorites lists, which hold the
// same keys.
func TestQuickKeys(t *testing.T) {
	needScanner(t)
	mustRun(t, "scan")

	listed := map[string]keyed{}
	for _, k := range readKeys(t) {
		switch k.State {
		case "on", "off", "inactive", "none":
		default:
			t.Errorf("the %s %q has the state %q", k.Kind, k.Name, k.State)
		}
		if (k.QuickKey == "") != (k.State == "none") {
			t.Errorf("the %s %q has the key %q and the state %q", k.Kind, k.Name, k.QuickKey, k.State)
		}
		if k.Kind == "list" {
			if k.Scanned == nil {
				t.Errorf("the list %q does not say whether it is scanned", k.Name)
			}
			listed[k.Index] = k
		}
	}

	for _, l := range readFavorites(t) {
		if _, ok := listed[l.Index]; ok == l.BuiltIn {
			t.Errorf("the list %q is in the quick key listing: %v", l.Name, ok)
		}
	}
}

// TestQuickKeysOn checks what is refused before a key is switched.
func TestQuickKeysOn(t *testing.T) {
	needScanner(t)
	mustRun(t, "scan")

	mustFail(t, "no quick key was named", "quick-keys", "on")
	mustFail(t, "is not a quick key", "quick-keys", "on", "100")
	mustFail(t, "is not a quick key", "quick-keys", "off", "1.2.3.4")
}

// TestQuickKeysSaved checks that setups are read and refused without a scanner.
func TestQuickKeysSaved(t *testing.T) {
	config := scratchConfig(t)

	var none []any
	mustJSON(t, &none, "--config", config, "quick-keys", "saved")
	if len(none) != 0 {
		t.Errorf("a new config folder already holds %d setups", len(none))
	}
	mustFail(t, "no setup is called", "--config", config, "quick-keys", "forget", "nothing")
}

// TestQuickKeysClear checks that nothing is cleared in bulk without --yes.
func TestQuickKeysClear(t *testing.T) {
	made := scratch(t)
	mustRun(t, "scan")
	key := freeListKey(t)

	mustRun(t, "quick-keys", "set", "list", made.list, key)
	t.Cleanup(func() { mustRun(t, "quick-keys", "clear", "list", made.list) })

	mustFail(t, "pass --yes", "quick-keys", "clear", "--all")
	if got := keyOf(t, "list", made.list).QuickKey; got != key {
		t.Errorf("the list is on key %q, wanted it left on %q", got, key)
	}
}

// TestQuickKeysSet walks one list through everything that can be done with its
// keys: assigned at three levels, switched each way, saved and loaded, then
// cleared with something switched off underneath.
func TestQuickKeysSet(t *testing.T) {
	list := ownList(t)
	system := ownSystem(t, list)
	department := ownDepartment(t, system)
	mustRun(t, "channels", "new", department, scratchFrequency, ownChannelName)
	mustRun(t, "favorites", "scan", list)
	config := scratchConfig(t)

	listKey := freeListKey(t)
	systemKey := listKey + ".12"
	departmentKey := systemKey + ".99"

	mustRun(t, "quick-keys", "set", "list", list, listKey)
	mustRun(t, "quick-keys", "set", "system", system, "12")
	mustRun(t, "quick-keys", "set", "department", department, "99")
	if got := keyOf(t, "department", department); got.Address != departmentKey || got.State != "on" {
		t.Fatalf("the department is on %q and %q, wanted %q and on", got.Address, got.State, departmentKey)
	}

	t.Run("switching one key", func(t *testing.T) {
		mustRun(t, "quick-keys", "off", departmentKey)
		wantState(t, "department", department, "off")
		mustRun(t, "quick-keys", "toggle", departmentKey)
		wantState(t, "department", department, "on")
	})

	t.Run("a list that is off is marked", func(t *testing.T) {
		var lists []struct {
			Name        string `json:"name"`
			QuickKeyOff bool   `json:"quickKeyOff"`
		}
		mustRun(t, "quick-keys", "off", listKey)
		mustJSON(t, &lists, "favorites")
		for _, l := range lists {
			if l.QuickKeyOff != (l.Name == list) {
				t.Errorf("the list %q is marked off: %v", l.Name, l.QuickKeyOff)
			}
		}
		mustRun(t, "quick-keys", "on", listKey)
	})

	t.Run("switching everything under a key", func(t *testing.T) {
		mustRun(t, "quick-keys", "off", listKey, "--all")
		wantState(t, "system", system, "off")
		wantState(t, "department", department, "off")
		mustRun(t, "quick-keys", "only", departmentKey)
		wantState(t, "list", list, "on")
		wantState(t, "system", system, "on")
		wantState(t, "department", department, "on")
	})

	t.Run("saving and loading", func(t *testing.T) {
		mustRun(t, "--config", config, "quick-keys", "save", "all on")
		mustFail(t, "pass --replace", "--config", config, "quick-keys", "save", "all on")
		mustRun(t, "quick-keys", "off", systemKey)
		mustRun(t, "--config", config, "quick-keys", "load", "all on")
		wantState(t, "system", system, "on")
		mustRun(t, "--config", config, "quick-keys", "forget", "all on")
	})

	t.Run("clearing a key strands nothing", func(t *testing.T) {
		mustRun(t, "quick-keys", "off", departmentKey)
		mustRun(t, "quick-keys", "clear", "system", system)
		mustRun(t, "quick-keys", "set", "system", system, "12")
		wantState(t, "department", department, "on")
	})

	t.Run("clearing everything inside", func(t *testing.T) {
		mustRun(t, "quick-keys", "clear", "list", list, "--all", "--yes")
		for _, e := range [][2]string{{"list", list}, {"system", system}, {"department", department}} {
			wantState(t, e[0], e[1], "none")
		}
	})
}

// TestQuickKeysStartup checks putting a list on startup keys and taking it off.
//
// What the scanner does with them when it is switched on is not covered: only
// somebody at the radio can switch it on.
func TestQuickKeysStartup(t *testing.T) {
	made := scratch(t)

	for _, c := range []struct {
		name string
		args []string
		want []int
	}{
		{"on two", []string{"1", "4"}, []int{1, 4}},
		{"on one", []string{"4"}, []int{4}},
		{"on none", []string{"--none"}, []int{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mustRun(t, append([]string{"quick-keys", "startup", made.list}, c.args...)...)

			var got struct {
				StartupKeys []int `json:"startupKeys"`
			}
			mustJSON(t, &got, "quick-keys", "startup", made.list)
			if len(got.StartupKeys) != len(c.want) {
				t.Fatalf("the list is on %v, wanted %v", got.StartupKeys, c.want)
			}
			for i, key := range c.want {
				if got.StartupKeys[i] != key {
					t.Errorf("the list is on %v, wanted %v", got.StartupKeys, c.want)
				}
			}
		})
	}
}

// TestQuickKeysSearch changes a search key and puts it back.
func TestQuickKeysSearch(t *testing.T) {
	needWrites(t)

	target := func() string {
		var keys []struct {
			Target string `json:"target"`
		}
		mustJSON(t, &keys, "quick-keys", "search", "3")
		if len(keys) != 1 {
			t.Fatalf("asking for one search key gave %d", len(keys))
		}
		return keys[0].Target
	}

	before := target()
	back := before
	if back == "" {
		back = "none"
	}
	t.Cleanup(func() { mustRun(t, "quick-keys", "search", "3", back) })

	mustRun(t, "quick-keys", "search", "3", "waterfall")
	if got := target(); got != "Waterfall" {
		t.Errorf("search key 3 starts %q, wanted Waterfall", got)
	}
	mustFail(t, "cannot start", "quick-keys", "search", "3", "nowhere")
}

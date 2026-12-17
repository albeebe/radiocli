// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package suite

import "testing"

// skipped is one entry the scanner has been told to skip.
type skipped struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Index   string `json:"index"`
	In      string `json:"in"`
	Avoided string `json:"avoided"`
}

// skippedAs reports how the scanner is skipping an entry, or "off".
func skippedAs(t *testing.T, kind, name string) string {
	t.Helper()

	var all []skipped
	mustJSON(t, &all, "avoid")
	for _, s := range all {
		if s.Kind == kind && s.Name == name {
			return s.Avoided
		}
	}
	return "off"
}

// TestAvoid checks skipping each level of the memory, both ways of doing it, and
// undoing it.
//
// Sites are left out: the entries the suite builds are conventional, and only a
// trunked system has a site.
func TestAvoid(t *testing.T) {
	made := scratch(t)
	mustRun(t, "scan")

	for _, c := range []struct {
		kind, name string
		args       []string
	}{
		{"channel", made.channels[0], []string{"avoid", "channel", made.department, made.channels[0]}},
		{"department", made.department, []string{"avoid", "department", made.department}},
		{"system", made.system, []string{"avoid", "system", made.system}},
	} {
		t.Run("avoid a "+c.kind, func(t *testing.T) {
			off := append(append([]string{}, c.args...), "--off")
			t.Cleanup(func() { mustRun(t, off...) })

			mustRun(t, c.args...)
			if got := skippedAs(t, c.kind, c.name); got != "temporary" {
				t.Errorf("%q is %q, wanted it temporary", c.name, got)
			}

			mustRun(t, append(append([]string{}, c.args...), "--permanent")...)
			if got := skippedAs(t, c.kind, c.name); got != "permanent" {
				t.Errorf("%q is %q, wanted it permanent", c.name, got)
			}

			mustRun(t, off...)
			if got := skippedAs(t, c.kind, c.name); got != "off" {
				t.Errorf("%q is %q, wanted it no longer avoided", c.name, got)
			}
		})
	}
}

// TestAvoidSystem checks what is refused before the scanner is asked to change
// anything.
func TestAvoidSystem(t *testing.T) {
	needScanner(t)

	mustFail(t, "opposite things", "avoid", "system", "any", "--off", "--permanent")
	mustFail(t, "no system has the index", "avoid", "system", "4294967000")
}

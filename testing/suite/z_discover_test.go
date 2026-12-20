// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/15/2026

package suite

// This file runs late on purpose. Go runs tests in the order their files sort,
// and everything in here edits the scanner through its menus, which is the
// slowest thing the suite does. See harness_test.go.

import (
	"strings"
	"testing"
)

// discoverReport is the part of the "discover" JSON the tests look at.
type discoverReport struct {
	Lower   string  `json:"lower"`
	Upper   string  `json:"upper"`
	Seconds float64 `json:"seconds"`
	Found   []struct {
		Frequency string   `json:"frequency"`
		Hits      int      `json:"hits"`
		Known     []string `json:"known"`
	} `json:"found"`
	Checked *bool  `json:"databaseChecked"`
	LeftOut *int   `json:"leftOut"`
	Session string `json:"session"`
}

// TestDiscover checks a short sweep: that it answers, that it leaves the scanner
// scanning, and that the session it made is gone.
//
// It sweeps the weather channels, the one place something is always on the air.
// Hearing nothing is still not a failure, because a scanner indoors may not
// receive any of them.
func TestDiscover(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	var report discoverReport
	res := mustJSON(t, &report, "discover", "162.3-162.6", "--for", "10s",
		"--modulation", "nfm", "--step", "12.5", "--timeout", "30s", "--new")

	if report.Lower != "162.300000MHz" || report.Upper != "162.600000MHz" {
		t.Errorf("swept %s to %s, wanted the range asked for", report.Lower, report.Upper)
	}
	if report.Seconds < 9 {
		t.Errorf("the sweep ran %v seconds, wanted 10", report.Seconds)
	}
	if report.Found == nil {
		t.Error("found is null rather than a list")
	}
	for _, f := range report.Found {
		if !strings.HasPrefix(f.Frequency, "162.") || f.Hits < 1 || f.Known == nil {
			t.Errorf("reported %+v, wanted a frequency in the range with its hits", f)
		}
	}
	if report.Checked == nil {
		t.Error("the report does not say whether a database was used")
	}
	if report.LeftOut == nil {
		t.Error("leftOut is missing, though --new was given")
	}
	if report.Session != "" || strings.Contains(res.stderr, "Deleting the session failed") {
		t.Errorf("the session %q was left on the scanner:\n%s", report.Session, res.stderr)
	}
	if inMenu(t) || holding(t) {
		t.Error("the scanner was not returned to scanning")
	}
}

// TestDiscover_Refused checks what cannot be swept. The last two are refused by
// looking at the scanner, and the rest before it is asked anything.
func TestDiscover_Refused(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	mustFail(t, "is not a range", "discover", "150")
	mustFail(t, "does not go up", "discover", "160-150")
	mustFail(t, "too short", "discover", "150-160", "--for", "0s")
	mustFail(t, "name a range", "discover")
	mustFail(t, "want one of auto, am", "discover", "150-160", "--modulation", "ssb")
	mustFail(t, "want one of auto, 2.5", "discover", "150-160", "--step", "9")
	mustFail(t, "want one of off, 10s", "discover", "150-160", "--timeout", "20s")
	mustFail(t, "keeps its own range", "discover", "150-160", "--resume", "NO SUCH SWEEP")
	mustFail(t, "keeps its own settings", "discover", "--resume", "NO SUCH SWEEP", "--step", "5")
	mustFail(t, "to resume", "discover", "--resume", "NO SUCH SWEEP")
	mustFail(t, "nothing called", "discover", "delete", "NO SUCH SWEEP", "--yes")
	mustFail(t, "Out of Band", "discover", "5-160")

	if inMenu(t) {
		t.Error("a refused range left the scanner in its menus")
	}
}

// discoverSaved is one entry of "discover list".
type discoverSaved struct {
	Name  string   `json:"name"`
	Lower string   `json:"lower"`
	Runs  []string `json:"runs"`
}

// TestDiscover_Kept checks the life of a sweep that is kept: it is listed, can be
// carried on, is not deleted without being told to be, and then is.
//
// It deletes only the sweep it made, by the name that sweep reported.
func TestDiscover_Kept(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	var kept, resumed discoverReport
	mustJSON(t, &kept, "discover", "162.3-162.6", "--for", "2s", "--keep")
	if kept.Session == "" {
		t.Fatal("a kept sweep did not say what it is called")
	}
	deleted := false
	t.Cleanup(func() {
		if !deleted {
			mustRun(t, "discover", "delete", kept.Session, "--yes")
		}
	})

	// stored returns how many runs the sweep has, or -1 when it is not there.
	stored := func() int {
		var all []discoverSaved
		mustJSON(t, &all, "discover", "list")
		for _, s := range all {
			if s.Name == kept.Session {
				return len(s.Runs)
			}
		}
		return -1
	}

	if got := stored(); got != 1 {
		t.Errorf("the kept sweep is listed with %d runs, wanted 1", got)
	}
	mustJSON(t, &resumed, "discover", "--resume", kept.Session, "--for", "2s")
	if resumed.Lower != kept.Lower || resumed.Upper != kept.Upper {
		t.Errorf("resumed %s to %s, wanted %s to %s", resumed.Lower, resumed.Upper, kept.Lower, kept.Upper)
	}

	mustFail(t, "pass --yes", "discover", "delete", kept.Session)
	if got := stored(); got != 1 {
		t.Errorf("after resuming and a refused delete there are %d runs, wanted 1", got)
	}

	mustRun(t, "discover", "delete", kept.Session, "--yes")
	deleted = true
	if got := stored(); got != -1 {
		t.Errorf("the deleted sweep is still listed, with %d runs", got)
	}
	if inMenu(t) || holding(t) {
		t.Error("the scanner was not returned to scanning")
	}
}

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
//
// Keeping a sweep and resuming it is not tested here, because nothing in the tool
// deletes a kept one and the suite leaves nothing behind.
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
	mustFail(t, "Out of Band", "discover", "5-160")

	if inMenu(t) {
		t.Error("a refused range left the scanner in its menus")
	}
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package suite

import (
	"path/filepath"
	"testing"
)

// identifyReport is the part of the "identify" JSON the tests look at.
type identifyReport struct {
	Position *struct {
		Latitude float64 `json:"latitude"`
	} `json:"position"`
	Total   int `json:"total"`
	Matches []struct {
		Match  string `json:"match"`
		Kind   string `json:"kind"`
		Name   string `json:"name"`
		System string `json:"system"`
	} `json:"matches"`
}

// TestIdentify checks lookups that need no scanner.
func TestIdentify(t *testing.T) {
	mustRun(t, "database", "import", "--from", fakeDatabase(t))
	const here = "38.433056,-79.839722"

	// best looks a frequency up and checks its only match.
	best := func(t *testing.T, match, kind, name string, args ...string) {
		t.Helper()
		var report identifyReport
		mustJSON(t, &report, append([]string{"identify", "--position", here}, args...)...)
		if report.Total != 1 || len(report.Matches) != 1 {
			t.Fatalf("found %+v, wanted one match", report)
		}
		if m := report.Matches[0]; m.Match != match || m.Kind != kind || m.Name != name {
			t.Errorf("found %+v, wanted a %s %s called %s", m, match, kind, name)
		}
	}

	t.Run("the same tone is strong", func(t *testing.T) {
		best(t, "strong", "channel", "Dispatch", "155.550", "--tone", "NAC 237h")
	})
	t.Run("another tone is unlikely", func(t *testing.T) {
		best(t, "unlikely", "channel", "Dispatch", "155.550", "--tone", "136.5")
	})
	t.Run("a trunked site is found", func(t *testing.T) {
		best(t, "possible", "site", "Marlinton", "769.10625")
	})
	t.Run("a frequency nobody uses", func(t *testing.T) {
		var report identifyReport
		mustJSON(t, &report, "identify", "400", "--position", here)
		if report.Total != 0 || report.Matches == nil {
			t.Errorf("found %+v, wanted an empty list", report)
		}
	})
	t.Run("bad values are refused", func(t *testing.T) {
		mustFail(t, "is not a tone", "identify", "155.550", "--tone", "131", "--position", here)
		mustFail(t, "is not a position", "identify", "155.550", "--position", "here")
	})
}

// TestIdentify_NoDatabase checks that somebody with no database is told how to
// get one.
func TestIdentify_NoDatabase(t *testing.T) {
	elsewhere := filepath.Join(t.TempDir(), "config.json")
	if err := writeConfig(elsewhere); err != nil {
		t.Fatal(err)
	}
	mustFail(t, "radiocli database import", "identify", "155.550", "--config", elsewhere)
}

// TestIdentify_Scanner checks that the position comes from the scanner when none
// is given.
func TestIdentify_Scanner(t *testing.T) {
	needScanner(t)
	mustRun(t, "database", "import", "--from", fakeDatabase(t))

	var report identifyReport
	mustJSON(t, &report, "identify", "155.550")
	if report.Position == nil {
		t.Skip("the scanner has no position set")
	}
}

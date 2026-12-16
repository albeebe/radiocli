// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// huntReport is the part of the "hunt" JSON the tests look at.
type huntReport struct {
	Seconds  float64 `json:"seconds"`
	Receiver string  `json:"receiver"`
	Leads    []struct {
		Frequency  string   `json:"frequency"`
		Heard      int      `json:"heard"`
		Tones      []string `json:"tones"`
		Pattern    string   `json:"pattern"`
		Likelihood string   `json:"likelihood"`
		Reasons    []string `json:"reasons"`
	} `json:"leads"`
	NotSearched []string `json:"notSearched"`
	File        string   `json:"file"`
}

// TestHunt checks a short hunt: that it answers, that it keeps the file it was
// given, and that it leaves the scanner scanning.
//
// Half a minute reaches the aircraft band and little more, so hearing nothing is
// not a failure.
func TestHunt(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	path := filepath.Join(t.TempDir(), "leads.json")
	var report huntReport
	mustJSON(t, &report, "hunt", "--for", "30s", "--save", path)

	if report.Seconds < 29 {
		t.Errorf("the hunt ran %v seconds, wanted 30", report.Seconds)
	}
	if report.Receiver != "working" && report.Receiver != "unchecked" {
		t.Errorf("the receiver is %q after half a minute", report.Receiver)
	}
	if report.Leads == nil || len(report.NotSearched) == 0 {
		t.Errorf("leads %v and notSearched %v, wanted a list and the bands it did not reach", report.Leads, report.NotSearched)
	}
	for _, l := range report.Leads {
		if !strings.HasSuffix(l.Frequency, "MHz") || l.Heard < 1 || l.Tones == nil || len(l.Reasons) == 0 ||
			l.Pattern == "" || l.Likelihood == "" {
			t.Errorf("reported %+v, wanted every field filled", l)
		}
	}
	if _, err := os.Stat(report.File); err != nil {
		t.Errorf("the leads were not saved: %v", err)
	}
	if inMenu(t) || holding(t) {
		t.Error("the scanner was not returned to scanning")
	}
}

// TestHunt_Refused checks what is turned down before the scanner is moved.
func TestHunt_Refused(t *testing.T) {
	needScanner(t)

	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("not leads"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustFail(t, "too short", "hunt", "--for", "0s")
	mustFail(t, "needs the name of a file", "hunt", "--save", "")
	mustFail(t, "does not hold saved leads", "hunt", "--save", path)
}

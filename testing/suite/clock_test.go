// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/3/2026

package suite

import (
	"strings"
	"testing"
	"time"
)

// clockReport is the shape "clock" prints as JSON.
type clockReport struct {
	Date           string `json:"date"`
	Time           string `json:"time"`
	DaylightSaving bool   `json:"daylightSaving"`
	Valid          bool   `json:"valid"`
}

// zoneReport is the shape "clock zone" prints as JSON.
type zoneReport struct {
	Zone           string `json:"zone"`
	DaylightSaving bool   `json:"daylightSaving"`
	Offset         string `json:"offset"`
}

// when parses the two halves back into a single reading. The scanner reports
// wall clock digits rather than an instant, so they are read in the local zone,
// which is the comparison a person standing next to the scanner makes.
func (c clockReport) when(t *testing.T) time.Time {
	t.Helper()

	when, err := time.ParseInLocation("2006-01-02 15:04:05", c.Date+" "+c.Time, time.Local)
	if err != nil {
		t.Fatalf("the scanner reported %q %q, which is not a date and time: %v", c.Date, c.Time, err)
	}
	return when
}

// TestClock checks the reading. It cannot check the scanner keeps good time,
// only that what it reports is a date and a time.
func TestClock(t *testing.T) {
	needScanner(t)

	var report clockReport
	mustJSON(t, &report, "clock")

	when := report.when(t)
	if when.Year() < 2000 || when.Year() > 2100 {
		t.Errorf("the scanner reports the year %d", when.Year())
	}
	if !report.Valid {
		t.Log("the scanner says its clock is not running, so the reading above means little")
	}

	t.Run("printing it as text", func(t *testing.T) {
		res := mustRun(t, "clock")

		for _, label := range []string{"date:", "time:", "daylight:", "clock:"} {
			if !strings.Contains(res.stdout, label) {
				t.Errorf("the text output has no %q line:\n%s", label, res.stdout)
			}
		}
	})

	t.Run("refusing a value that is not a date", func(t *testing.T) {
		mustFail(t, "", "clock", "set", "the day before yesterday")
	})
}

// TestClockSync checks that syncing leaves the scanner agreeing with this
// computer about the time and about the offset from UTC behind it.
//
// It is a write, but a harmless one: what it sets is correct, so nothing needs
// putting back afterwards.
func TestClockSync(t *testing.T) {
	needWrites(t)

	var after struct {
		clockReport
		Zone string `json:"zone"`
	}
	mustJSON(t, &after, "clock", "sync")

	if !after.Valid {
		t.Skip("the scanner says its clock is not running, so nothing can be checked")
	}

	// The scanner keeps whole seconds and takes a moment to answer, so the
	// tolerance is seconds rather than exact.
	if gap := after.when(t).Sub(time.Now()); gap > 5*time.Second || gap < -5*time.Second {
		t.Errorf("after syncing the scanner is %s from this computer, wanted under 5 seconds",
			gap.Round(time.Second))
	}

	// A scanner following its GPS keeps time by its time zone with the daylight
	// saving hour added, so a sync that leaves the two coming to some other
	// offset is undone the next time the scanner works its time out.
	var zone zoneReport
	mustJSON(t, &zone, "clock", "zone")
	if want := time.Now().Format("-07:00"); zone.Offset != want {
		t.Errorf("after syncing the scanner's settings come to %s, wanted %s", zone.Offset, want)
	}
	if zone.Zone != after.Zone {
		t.Errorf("sync reported the time zone %s, and the scanner is on %s", after.Zone, zone.Zone)
	}
}

// TestClockZone checks the time zone reading and what "zone set" refuses.
func TestClockZone(t *testing.T) {
	needScanner(t)

	var report zoneReport
	mustJSON(t, &report, "clock", "zone")
	for _, offset := range []string{report.Zone, report.Offset} {
		if _, err := time.Parse("-07:00", offset); err != nil {
			t.Errorf("the scanner reported %q, which is not an offset from UTC: %v", offset, err)
		}
	}

	t.Run("refusing a value that is not a time zone", func(t *testing.T) {
		mustFail(t, "invalid time zone", "clock", "zone", "set", "Green Bank")
	})

	t.Run("refusing an offset the scanner does not list", func(t *testing.T) {
		mustFail(t, "no setting for UTC+05:45", "clock", "zone", "set", "UTC+5:45")
	})
}

// TestClockZoneSet checks that the time zone can be changed and reads back
// changed, then puts it back the way it was found.
func TestClockZoneSet(t *testing.T) {
	needWrites(t)

	var before, after zoneReport
	mustJSON(t, &before, "clock", "zone")

	other := "-05:00"
	if before.Zone == other {
		other = "-06:00"
	}
	t.Cleanup(func() { mustRun(t, "clock", "zone", "set", "UTC"+before.Zone) })

	mustRun(t, "clock", "zone", "set", "UTC"+other)
	mustJSON(t, &after, "clock", "zone")

	if after.Zone != other {
		t.Errorf("the time zone reads %q after being set to %q", after.Zone, other)
	}
	if after.DaylightSaving != before.DaylightSaving {
		t.Errorf("setting the time zone changed daylight saving from %v to %v",
			before.DaylightSaving, after.DaylightSaving)
	}
}

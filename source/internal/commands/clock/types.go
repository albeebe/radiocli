// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/12/2026

package clock

import (
	"regexp"
	"time"
)

// clockEntry is the scanner's own wording for its clock menu, in Settings.
const clockEntry = "Set Clock"

// maxZone is the furthest from UTC the scanner's list of time zones goes, in
// either direction.
const maxZone = 14 * time.Hour

// tolerance is how far the scanner may sit from the time it was given before
// the difference is worth reporting. Writing the clock and reading it back
// takes long enough to cross a second boundary, and the scanner keeps no
// resolution finer than a second, so a small difference means nothing.
const tolerance = 3 * time.Second

// zoneSetting is the scanner's own wording for the time zone, in its clock menu.
const zoneSetting = "Set Time Zone"

// zoneStep is the distance between one entry of the scanner's list of time
// zones and the next.
const zoneStep = 30 * time.Minute

// dateLayouts are the forms giving a date alone.
var dateLayouts = []string{
	"2006-01-02",
}

// fullLayouts are the forms giving both a date and a time of day, tried in
// order. Each is parsed in the computer's own zone, because the scanner holds
// wall clock digits rather than an instant.
var fullLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
}

// now reads this computer's clock. It is a variable so a test can put the
// computer in another time zone and at another time of year.
var now = time.Now

// offsetPattern is a time zone as it may be typed: an optional UTC or GMT, then
// a sign, hours, and optionally minutes. Only zero may go without a sign, since
// "5" does not say which side of UTC it is on.
var offsetPattern = regexp.MustCompile(`^(?i:UTC|GMT)?(?:([+-])(\d{1,2})(?::?([0-5]\d))?|0)$|^(?i:UTC|GMT)$`)

// timeLayouts are the forms giving a time of day alone.
var timeLayouts = []string{
	"15:04:05",
	"15:04",
}

// report is the result these commands render.
//
// It is a separate type from device.Clock so the date and the time of day are
// reported as the separate values a person reads them as, and so the clock's
// health reads as words rather than as a flag named after the protocol.
type report struct {
	// Date is the scanner's date, written as the scanner holds it rather than
	// converted to a zone.
	Date string `json:"date"`

	// Time is the scanner's time of day, to the second, which is the finest
	// resolution the scanner keeps.
	Time string `json:"time"`

	// DaylightSaving reports whether the scanner is applying the extra hour.
	DaylightSaving bool `json:"daylightSaving"`

	// Valid reports whether the clock is still running. A scanner left without
	// power long enough loses it, and the digits above mean nothing when this
	// is false.
	Valid bool `json:"valid"`

	// Zone is the scanner's time zone setting as an offset from UTC, without
	// daylight saving. Only a sync reads it, because reading it walks the
	// scanner's menus, so it is empty everywhere else.
	Zone string `json:"zone,omitempty"`
}

// value is a date and time as the user wrote it, remembering which halves were
// actually given. A half that was left out is filled from the scanner rather
// than invented, so setting the date never disturbs the time and setting the
// time never disturbs the date.
type value struct {
	// t is what was parsed, in the computer's own zone. Only the halves the
	// user actually gave are meaningful.
	t time.Time

	// hasDate reports whether the user gave a date.
	hasDate bool

	// hasTime reports whether the user gave a time of day.
	hasTime bool
}

// zoneReport is the result the zone commands render.
type zoneReport struct {
	// Zone is the scanner's time zone setting as an offset from UTC, such as
	// "-05:00", without daylight saving.
	Zone string `json:"zone"`

	// DaylightSaving reports whether the scanner is adding an hour to it.
	DaylightSaving bool `json:"daylightSaving"`

	// Offset is what the two come to, which is the offset from UTC a scanner
	// following its GPS keeps time by.
	Offset string `json:"offset"`
}

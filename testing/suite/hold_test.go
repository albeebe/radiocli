// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package suite

import "testing"

// held is the report every form of hold prints.
type held struct {
	Held       string `json:"held"`
	Mode       string `json:"mode"`
	System     string `json:"system"`
	Department string `json:"department"`
	Channel    string `json:"channel"`
	Receives   string `json:"receives"`
}

// readHeld asks the scanner what it is held on.
func readHeld(t *testing.T) held {
	t.Helper()

	var h held
	mustJSON(t, &h, "hold")
	return h
}

// TestHold checks holding each level of the memory, stepping between channels,
// and letting go.
func TestHold(t *testing.T) {
	needWrites(t)

	made := scratch(t)
	keepScannedLists(t)
	mustRun(t, "favorites", "scan", made.list)
	mustRun(t, "scan")
	t.Cleanup(func() { mustRun(t, "scan") })

	t.Run("hold nothing", func(t *testing.T) {
		if h := readHeld(t); h.Held != "none" {
			t.Errorf("a scanning scanner reported %+v, wanted nothing held", h)
		}
	})

	t.Run("hold a channel and step", func(t *testing.T) {
		mustRun(t, "hold", "channel", made.department, made.channels[0])
		h := readHeld(t)
		if h.Held != "channel" || h.Channel != made.channels[0] || h.Department != made.department {
			t.Fatalf("holding %q reported %+v", made.channels[0], h)
		}

		// The list holds two channels, so a step either way lands on the other.
		mustRun(t, "hold", "next")
		if h := readHeld(t); h.Channel != made.channels[1] {
			t.Errorf("stepping forward landed on %q, wanted %q", h.Channel, made.channels[1])
		}
		mustRun(t, "hold", "previous")
		if h := readHeld(t); h.Channel != made.channels[0] {
			t.Errorf("stepping back landed on %q, wanted %q", h.Channel, made.channels[0])
		}
	})

	t.Run("hold a department", func(t *testing.T) {
		mustRun(t, "hold", "department", made.department)
		if h := readHeld(t); h.Held != "department" || h.Department != made.department {
			t.Errorf("holding %q reported %+v", made.department, h)
		}
	})

	t.Run("hold a system twice", func(t *testing.T) {
		// The scanner's own hold is a toggle, so the second of these is the one
		// that would let go.
		for i := 0; i < 2; i++ {
			mustRun(t, "hold", "system", made.system)
			if h := readHeld(t); h.Held != "system" || h.System != made.system {
				t.Errorf("holding %q, time %d, reported %+v", made.system, i+1, h)
			}
		}
	})

	t.Run("hold released by scan", func(t *testing.T) {
		mustRun(t, "hold", "department", made.department)
		mustRun(t, "scan")
		if h := readHeld(t); h.Held != "none" {
			t.Errorf("the scanner is still held after being told to scan: %+v", h)
		}
	})
}

// TestHoldNext checks that a step is refused when there is nothing to step from.
func TestHoldNext(t *testing.T) {
	needWrites(t)

	mustRun(t, "scan")
	mustFail(t, "not holding a channel", "hold", "next")
	mustFail(t, "not holding a channel", "hold", "previous")
}

// TestHoldSystem checks that an index nothing is stored under is refused. The
// scanner itself answers OK to one and holds something else.
func TestHoldSystem(t *testing.T) {
	needScanner(t)

	mustFail(t, "no system has the index", "hold", "system", "4294967000")
}

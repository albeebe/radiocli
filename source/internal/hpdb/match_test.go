// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import (
	"math"
	"testing"
)

// greenBank is where the matches are measured from.
var greenBank = Position{38.433056, -79.839722}

// at returns an entry a number of miles north of there.
func at(name string, north, radius float64, tone Tone) Entry {
	degrees := north / earthRadius * 180 / math.Pi
	return Entry{name: name, tone: tone, area: &area{
		center: Position{greenBank.Latitude + degrees, greenBank.Longitude}, radius: radius,
	}}
}

// TestDatabase_Rank covers the order matches are put in and how good each is.
//
// Coverage: 100% (4 test cases covering every path)
//
// Test cases:
//   - Ranks: nearby first, then the tone, then the distance
//   - OutsideRadius: the same tone a mile outside its radius is still strong
//   - RadiusCounts: being outside its radius counts against an entry
//   - NoPosition: without a position only the tone is left to go on
func TestDatabase_Rank(t *testing.T) {
	heard, other := Tone{nac, "237"}, Tone{nac, "293"}
	d := &Database{states: map[string]string{}}

	// check compares the order and the grades.
	check := func(t *testing.T, got []Match, want ...[2]string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %d, want %d", len(got), len(want))
		}
		for i, m := range got {
			if m.Name != want[i][0] || m.Match != want[i][1] {
				t.Errorf("%d is %s (%s), want %v", i, m.Name, m.Match, want[i])
			}
		}
	}

	t.Run("Ranks", func(t *testing.T) {
		got := d.Rank([]Entry{
			{name: "nowhere", area: &area{}},
			at("far same", 500, 10, heard),
			{name: "nowhere same", tone: heard, area: &area{}},
			at("near other", 1, 10, other),
			at("near untoned", 2, 10, Tone{}),
			at("near same", 20, 10, heard),
			at("nearer same", 10, 10, heard),
		}, heard, &greenBank)
		check(t, got, [2]string{"nearer same", Strong}, [2]string{"near same", Strong},
			[2]string{"near untoned", Possible}, [2]string{"near other", Unlikely},
			[2]string{"nowhere same", Possible}, [2]string{"far same", Unlikely}, [2]string{"nowhere", Unlikely})
		if *got[0].Distance != 10 || *got[1].Covered || got[6].Distance != nil || got[6].Covered != nil {
			t.Errorf("the distances were %+v", got)
		}
	})
	t.Run("OutsideRadius", func(t *testing.T) {
		got := d.Rank([]Entry{at("five miles", 5, 4, heard), at("too far", 40, 10, heard)}, heard, &greenBank)
		check(t, got, [2]string{"five miles", Strong}, [2]string{"too far", Unlikely})
	})
	t.Run("RadiusCounts", func(t *testing.T) {
		got := d.Rank([]Entry{at("outside", 20, 5, heard), at("inside", 30, 40, heard)}, heard, &greenBank)
		check(t, got, [2]string{"inside", Strong}, [2]string{"outside", Strong})
	})
	t.Run("NoPosition", func(t *testing.T) {
		got := d.Rank([]Entry{at("other", 1, 10, other), at("same", 900, 10, heard)}, heard, nil)
		check(t, got, [2]string{"same", Possible}, [2]string{"other", Unlikely})
	})
}

// Test_area_reach covers measuring to boxes.
//
// Coverage: 100% (2 test cases covering every path)
//
// Test cases:
//   - Inside: a place in a box is at its edge, however far the middle is
//   - Nearest: outside every box, the nearest one is measured to
func Test_area_reach(t *testing.T) {
	country := box{south: 25, north: 49, west: -131, east: -66.75}
	t.Run("Inside", func(t *testing.T) {
		a := &area{boxes: []box{country, {south: 38, north: 39, west: -80, east: -79}}}
		if distance, beyond := a.reach(greenBank); beyond != 0 || distance > 20 || !a.placed() {
			t.Errorf("got %v, %v", distance, beyond)
		}
	})
	t.Run("Nearest", func(t *testing.T) {
		a := &area{boxes: []box{{south: 60, north: 61, west: -80, east: -79}, {south: 39.433056, north: 41, west: -80, east: -79}}}
		if _, beyond := a.reach(greenBank); math.Abs(beyond-69.1) > 0.1 {
			t.Errorf("a degree came to %v miles", beyond)
		}
	})
}

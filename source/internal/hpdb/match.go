// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import (
	"cmp"
	"math"
	"slices"
)

// Rank compares entries with what was heard, and puts the likeliest first.
//
// Nearby entries go before the rest, so that one across the country does not win
// on its tone alone. Within each group the tone decides, then the distance. The
// listed radius counts against an entry it does not reach from, and never rules
// one out: the right answer is sometimes just outside it.
//
// Parameters:
//   - entries: the entries that use the frequency
//   - heard: the tone that was heard, zero when none was decoded
//   - from: where it was heard, nil when that is not known
//
// Returns:
//   - every entry, best first
func (d *Database) Rank(entries []Entry, heard Tone, from *Position) []Match {
	matches := make([]Match, 0, len(entries))
	for _, e := range entries {
		m := Match{
			Kind: e.kind, Name: e.name, Department: e.department, System: e.system,
			SystemType: e.technology, State: d.states[e.state], Service: e.service,
			Tone: e.tone.String(), ToneMatch: e.tone.compare(heard),
			order: math.Inf(1),
		}
		if from != nil && e.area.placed() {
			distance, beyond := e.area.reach(*from)
			rounded, covered := math.Round(distance*10)/10, beyond == 0
			m.Distance, m.Covered = &rounded, &covered
			m.near, m.order = beyond <= nearMiles, distance+beyond
		}
		m.Match = m.grade()
		matches = append(matches, m)
	}

	tones := map[string]int{ToneSame: 0, ToneUnknown: 1, ToneDifferent: 2}
	slices.SortStableFunc(matches, func(a, b Match) int {
		return cmp.Or(
			a.group()-b.group(),
			tones[a.ToneMatch]-tones[b.ToneMatch],
			cmp.Compare(a.order, b.order),
			cmp.Compare(a.State, b.State),
			cmp.Compare(a.System, b.System),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return matches
}

// grade says how well a match fits.
//
// Returns:
//   - Strong, Possible or Unlikely
func (m Match) grade() string {
	switch {
	case m.near && m.ToneMatch == ToneSame:
		return Strong
	case m.near && m.ToneMatch == ToneUnknown, m.Distance == nil && m.ToneMatch == ToneSame:
		return Possible
	default:
		return Unlikely
	}
}

// group says which part of the ranking a match belongs in.
//
// An entry the database gives no place for goes after the nearby ones when its
// tone is the one heard, and otherwise last.
//
// Returns:
//   - 0 when it is nearby, 1 when it is possible all the same, and 2 when not
func (m Match) group() int {
	switch {
	case m.near:
		return 0
	case m.Match == Possible:
		return 1
	default:
		return 2
	}
}

// placed reports whether the database says where an area is. It writes zeros for
// one it does not know.
//
// Returns:
//   - true when there is somewhere to measure to
func (a *area) placed() bool {
	return len(a.boxes) > 0 || a.center != Position{}
}

// reach measures how far an area is from a place.
//
// Parameters:
//   - from: the place
//
// Returns:
//   - the miles to the middle of it
//   - the miles to the edge of it, zero from inside
func (a *area) reach(from Position) (float64, float64) {
	if len(a.boxes) == 0 {
		distance := miles(from, a.center)
		return distance, max(0, distance-a.radius)
	}

	// The nearest box speaks for all of them.
	distance, beyond := math.Inf(1), math.Inf(1)
	for _, b := range a.boxes {
		middle := miles(from, Position{(b.south + b.north) / 2, (b.west + b.east) / 2})
		edge := miles(from, Position{
			min(max(from.Latitude, b.south), b.north),
			min(max(from.Longitude, b.west), b.east),
		})
		if edge < beyond || edge == beyond && middle < distance {
			distance, beyond = middle, edge
		}
	}
	return distance, beyond
}

// miles measures the distance between two places over the surface of the Earth.
//
// Parameters:
//   - a: one place
//   - b: the other
//
// Returns:
//   - the distance in miles
func miles(a, b Position) float64 {
	const radians = math.Pi / 180
	lat, lon := (b.Latitude-a.Latitude)*radians/2, (b.Longitude-a.Longitude)*radians/2
	h := math.Pow(math.Sin(lat), 2) +
		math.Cos(a.Latitude*radians)*math.Cos(b.Latitude*radians)*math.Pow(math.Sin(lon), 2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(h)))
}

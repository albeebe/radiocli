// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package identify

import "github.com/albeebe/radiocli/internal/hpdb"

// defaultLimit is how many matches are listed when nothing says otherwise. A
// common frequency has hundreds across the country, and the likely ones are
// first.
const defaultLimit = 10

// report is the answer, and the shape of the JSON.
type report struct {
	// Frequency is what was looked up, as the scanner writes one.
	Frequency string `json:"frequency"`

	// Tone is the tone it was heard with, absent when none was given.
	Tone string `json:"tone,omitempty"`

	// Position is where distances are measured from, and is null when that is
	// not known.
	Position *hpdb.Position `json:"position"`

	// Published is the day the database was published, as YYYY-MM-DD.
	Published string `json:"published"`

	// Total is how many entries use the frequency, including any left out of
	// Matches by the limit.
	Total int `json:"total"`

	// Matches are the entries, best first.
	Matches []hpdb.Match `json:"matches"`
}

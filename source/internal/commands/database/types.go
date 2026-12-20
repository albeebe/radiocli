// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package database

import (
	"time"

	"github.com/albeebe/radiocli/internal/hpdb"
)

// day is how long a day is, for saying how old something is.
const day = 24 * time.Hour

// now tells the time. It is a var so the tests can say what time it is.
var now = time.Now

// report is the copy on this computer, and the shape of the JSON.
type report struct {
	// Path is the folder the copy is kept in.
	Path string `json:"path"`

	// Info is what the copy holds and where it came from.
	hpdb.Info

	// ImportedDaysAgo is how many whole days ago the copy was made.
	ImportedDaysAgo int `json:"importedDaysAgo"`

	// PublishedDaysAgo is how many whole days ago the database itself was
	// published. It is null when the database does not say.
	PublishedDaysAgo *int `json:"publishedDaysAgo"`
}

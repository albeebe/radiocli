// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package avoid

import (
	"context"
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// The kinds of entry that can be avoided, as they are named in messages and in
// the JSON.
const (
	kindChannel    = "channel"
	kindDepartment = "department"
	kindSite       = "site"
	kindSystem     = "system"
)

// How an entry is being avoided, in this tool's words.
const (
	avoidedOff       = "off"
	avoidedPermanent = "permanent"
	avoidedTemporary = "temporary"
)

// The scanner's own words for the same three states.
const (
	scannerOff       = "Off"
	scannerPermanent = "Avoid"
	scannerTemporary = "T-Avoid"
)

// checkPolls and checkGap bound the wait for a change to show up in the scanner's
// own list. Measured on an SDS150, it is there on the first read.
var (
	checkPolls = 5
	checkGap   = 100 * time.Millisecond
)

// entry is one thing that is avoided, or has just stopped being.
type entry struct {
	// Kind is "system", "department", "site" or "channel".
	Kind string `json:"kind"`

	// Name is what the entry is called, as the scanner spells it.
	Name string `json:"name"`

	// Index is how the scanner names the entry in other requests.
	Index string `json:"index"`

	// In is the name of what holds it: the department for a channel, the system
	// for a department or a site. A system has none.
	In string `json:"in,omitempty"`

	// Avoided is "temporary", "permanent" or "off".
	Avoided string `json:"avoided"`
}

// found is an entry that has been looked up and is ready to be changed.
type found struct {
	// entry is what was found, with the state it was in.
	entry entry

	// target is how to name it to the scanner when changing it.
	target device.Target

	// reread asks the scanner for the entry's state again, in the scanner's own
	// words.
	reread func(ctx context.Context) (string, error)
}

// lookup finds the entry a command line named.
type lookup func(ctx context.Context, client *device.Scanner) (found, error)

// options are the flags every one of the subcommands takes.
type options struct {
	// off stops avoiding the entry.
	off bool

	// permanent avoids it until it is undone rather than until a restart.
	permanent bool
}

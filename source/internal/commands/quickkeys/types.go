// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// The kinds of entry that can have a quick key, as they are typed on the command
// line and named in messages and in the JSON.
const (
	kindDepartment = "department"
	kindList       = "list"
	kindSite       = "site"
	kindSystem     = "system"
)

// What a quick key is doing, in this tool's words.
const (
	// stateInactive is a key that is assigned but that the scanner is not using,
	// so it is neither on nor off and cannot be switched.
	stateInactive = "inactive"

	// stateNone is an entry with no key.
	stateNone = "none"

	stateOff = "off"
	stateOn  = "on"
)

// The menu entries an assignment passes through. They are matched by name, so
// nothing here counts positions on a menu where Delete is close by.
const (
	editSystemOption  = "Edit Sys Option"
	setDepartmentKey  = "Set Department Quick Key"
	setListKey        = "Set FL Quick Key"
	setSiteKey        = "Set Site Quick Key"
	setSystemKey      = "Set System Quick Key"
	setStartupKeys    = "Set FL Startup Key"
	searchForMenu     = "Search for..."
	setSearchKeys     = "Set Search Key"
	searchKeyPrefix   = "Search Key "
	nothingAssigned   = "."
	startupKeyOn      = "On"
	startupKeyOff     = "Off"
	promptKeyInUse    = "Quick Key In Use"
	promptKeyIsShared = "Quick Key Exists"
)

// levels is how deep an address goes: a list, a system in it, and a department or
// site in that.
const levels = 3

// noKey is the key of an entry that has none.
const noKey = -1

// searchKeys is how many search keys the scanner has.
const searchKeys = 3

// searchBanks is how many custom search banks there are. They are the rows after
// the first on the list a search key is chosen from, in bank order.
const searchBanks = 10

// setupsFile is the name of the file the saved setups are kept in, beside the
// config file.
const setupsFile = "quick-keys.json"

// setupsVersion is the layout of that file. It goes up when an older file can no
// longer be read as it stands.
const setupsVersion = 1

// startupKeys is how many startup keys a list can be put on, numbered from 0.
const startupKeys = 10

// checkPolls and checkGap bound the wait for a change to show up when it is read
// back. The scanner answers a write only once it has taken it, so on an SDS150 it
// is there on the first read.
var (
	checkPolls = 5
	checkGap   = 100 * time.Millisecond
)

// savePolls and saveGap bound the wait for the scanner to save a key and go back
// to the menu it was chosen from, which takes it about three quarters of a second.
var (
	savePolls = 60
	saveGap   = 50 * time.Millisecond
)

// kinds are the kinds that can be typed, in the order they nest.
var kinds = []string{kindList, kindSystem, kindDepartment, kindSite}

// address is where a quick key is, as it is typed: "5" is a favorites list's key,
// "5.1" a system's key in that list, and "5.1.2" the key of a department or a site
// in that system. The empty address is the level above the lists.
type address string

// change is one entry whose key was assigned or taken away.
type change struct {
	entry

	// Was is the key it had before, empty when it had none.
	Was string `json:"was,omitempty"`
}

// controlled is one entry a quick key switches.
type controlled struct {
	Kind string `json:"kind"` // "list", "system", "department" or "site"
	Name string `json:"name"` // What it is called
}

// entry is one thing that can have a quick key, as the tool reports it.
type entry struct {
	// Kind is "list", "system", "department" or "site".
	Kind string `json:"kind"`

	// Name is what the entry is called, as the scanner spells it.
	Name string `json:"name"`

	// Index is how the scanner names the entry in other requests.
	Index string `json:"index"`

	// In is the name of what holds it: the list for a system, the system for a
	// department or a site. A list has none.
	In string `json:"in,omitempty"`

	// Scanned reports whether a list is one the scanner is set to scan. It is
	// given for lists only.
	Scanned *bool `json:"scanned,omitempty"`

	// QuickKey is the entry's own key, empty when it has none.
	QuickKey string `json:"quickKey,omitempty"`

	// Address is the whole path to the key, which is what the commands that
	// switch keys take. It is empty when the entry, or anything above it, has no
	// key.
	Address string `json:"address,omitempty"`

	// State is "on", "off", "inactive" or "none".
	State string `json:"state"`
}

// node is one favorites list, system, department or site as it was read.
type node struct {
	kind     string  // One of the kinds above
	name     string  // What it is called
	index    string  // How the scanner names it in other requests
	key      int     // Its quick key, or noKey
	scanned  bool    // Whether the list it is, or is in, is being scanned
	parent   *node   // What holds it, nil for a list
	children []*node // What it holds
}

// searchKey is one of the scanner's three search keys.
type searchKey struct {
	// Key is the number of the key, 1 to 3.
	Key int `json:"key"`

	// Target is what the key starts, as the scanner spells it. It is empty when
	// the key does nothing.
	Target string `json:"target"`
}

// setup is the state of every quick key at the moment it was saved.
type setup struct {
	// Saved is when it was saved.
	Saved time.Time `json:"saved"`

	// Keys is whether each key was on, by its address.
	Keys map[address]bool `json:"keys"`
}

// setupSummary is one saved setup as the listing reports it.
type setupSummary struct {
	Name  string    `json:"name"`  // What it was saved as
	Saved time.Time `json:"saved"` // When it was saved

	// On and Off are the addresses of the keys it switches each way.
	On  []address `json:"on"`
	Off []address `json:"off"`
}

// setups is the file the saved setups are kept in.
//
// The scanner holds one state for each key and no way to keep a second set, so they
// are kept on the computer. They are somebody's own work rather than a copy of
// anything, so the file goes beside the config file and not in the cache.
type setups struct {
	Version int              `json:"version"` // The layout, so an older file can be told apart
	Setups  map[string]setup `json:"setups"`  // The setups, by the name each was saved as
}

// snapshot is everything that can have a quick key, and what every key is doing.
type snapshot struct {
	// lists are the favorites lists, holding what is in them. A list that is not
	// being scanned holds nothing, because the scanner will not say what is in it.
	lists []*node

	// builtIn are the built-in scan sources that are being scanned. They have no
	// quick keys, so nothing here switches them off.
	builtIn []string

	// groups are the addresses that have keys under them, each before the ones
	// inside it, starting with the empty one that the lists are under.
	groups []address

	// states are the hundred key states under each group, by key number.
	states map[address][]device.QuickKeyState
}

// startup is the startup keys of one favorites list.
type startup struct {
	// List is the favorites list's name, and Index how the scanner names it.
	List  string `json:"list"`
	Index string `json:"index"`

	// StartupKeys are the keys it is on, empty when it is on none.
	StartupKeys []int `json:"startupKeys"`
}

// switched is what became of one quick key.
type switched struct {
	// Address is the whole path to the key, such as "5.1".
	Address address `json:"address"`

	// State is "on" or "off".
	State string `json:"state"`

	// Changed reports whether it was switched, rather than being that way already.
	Changed bool `json:"changed"`

	// Controls is everything the key switches.
	Controls []controlled `json:"controls"`
}

// switcher decides whether a key should be on, given whether it is.
type switcher func(on bool) bool

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import (
	"errors"
	"os"
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// The files that make up a database.
const (
	// folderName is the folder the scanner keeps its database in on the card.
	folderName = "HPDB"

	// indexFile lists the states, and says when the database was published.
	indexFile = "hpdb.cfg"

	// infoFile is written beside a copy, and says where it came from. It is
	// written last, so a folder without one is not a finished copy.
	infoFile = "import.json"

	// importedName is the folder a copy is kept in, beside the config file.
	importedName = "database"
)

// How well a match fits what was heard, best first.
const (
	// Strong is an entry nearby with the same tone.
	Strong = "strong"

	// Possible is an entry that nothing rules out: nearby with no tone to
	// compare, or the same tone with no way to tell how far away it is.
	Possible = "possible"

	// Unlikely is everything else that uses the frequency.
	Unlikely = "unlikely"
)

// How the tone of an entry compares with the one that was heard.
const (
	ToneSame      = "same"      // The entry lists the tone that was heard
	ToneUnknown   = "unknown"   // One of the two is missing
	ToneDifferent = "different" // The entry lists another tone
)

// The two kinds of entry a frequency can belong to.
const (
	KindChannel = "channel" // A channel of a conventional system
	KindSite    = "site"    // A site of a trunked system
)

// The kinds of tone, spelled as the scanner spells them where it has been seen
// to print one. It has not for the last two.
const (
	ctcss     = "CTCSS"
	dcs       = "DCS"
	nac       = "NAC"
	colorCode = "Color Code"
	ran       = "RAN"
)

// earthRadius is the mean radius of the Earth in miles.
const earthRadius = 3958.8

// nearMiles is how far outside its listed coverage an entry still counts as
// nearby.
//
// The listed radius is where a user operates rather than how far they carry. An
// entry that was certainly the one heard has been measured a mile outside its
// own radius, and a repeater on a hill carries a good deal further than that.
const nearMiles = 25

// tolerance is how far apart two frequencies can be and still be the same one.
// The database holds frequencies to 50 Hz and the scanner tunes in steps of 100.
const tolerance = 100

// ErrNone is returned when there is no copy of the database to read. It carries
// the way to make one, because the card cannot be reached without restarting
// the scanner and nothing else would say so.
var ErrNone = errors.New(
	"no database has been imported\n\n" +
		"Frequencies are looked up in a copy of the scanner's own database, kept on\n" +
		"this computer. To make the copy:\n\n" +
		"  1. Turn the scanner off, then on again with the cable connected.\n" +
		"  2. When it asks, press \"E\" for Mass Storage.\n" +
		"  3. Run \"radiocli database import\".\n" +
		"  4. Restart the scanner, so other commands can reach it again.\n\n" +
		"If you have a folder made by \"radiocli backup\", no restart is needed. Run\n" +
		"\"radiocli database import --from <folder>\" instead.")

// recordFields are the records that are read, and how many fields each needs to
// be worth reading.
var recordFields = map[string]int{
	"Conventional": 7, "Trunk": 7, "C-Group": 8, "Site": 18,
	"T-Group": 1, "Rectangle": 6, "C-Freq": 9, "T-Freq": 8,
}

// readFile reads a file of the copy. It is a var so tests can drive the failure a
// file that was just written will not produce.
var readFile = os.ReadFile

// rename moves a folder. It is a var so tests can drive a failure part way
// through replacing a copy.
var rename = os.Rename

// serviceTypes names what the database numbers. The numbers it leaves out have
// never been seen in one.
var serviceTypes = map[string]string{
	"1": "Multi-Dispatch", "2": "Law Dispatch", "3": "Fire Dispatch", "4": "EMS Dispatch",
	"6": "Multi-Tac", "7": "Law Tac", "8": "Fire-Tac", "9": "EMS-Tac",
	"11": "Interop", "12": "Hospital", "13": "Ham", "14": "Public Works",
	"15": "Aircraft", "16": "Federal", "17": "Business", "20": "Railroad",
	"21": "Other", "22": "Multi-Talk", "23": "Law Talk", "24": "Fire-Talk",
	"25": "EMS-Talk", "26": "Transportation", "29": "Emergency Ops", "30": "Military",
	"31": "Media", "32": "Schools", "33": "Security", "34": "Utilities",
	"37": "Corrections",
}

// Database is a copy of the scanner's database on this computer.
type Database struct {
	// Info says what the copy holds and where it came from.
	Info Info

	dir    string            // The folder it is in
	states map[string]string // The name of each state, by its number
}

// Entry is one use of a frequency listed in the database.
type Entry struct {
	frequency  device.Frequency // What it transmits on
	kind       string           // KindChannel or KindSite
	name       string           // The channel or the site
	system     string           // The system it is in
	technology string           // What sort of system that is, as the database spells it
	state      string           // The number of the state the system is filed under
	department string           // The department it is in, empty for a site
	service    string           // What it is used for, empty for a site
	tone       Tone             // The tone it is listed with, zero when there is none
	area       *area            // Where it is used
}

// Info describes a copy of the database.
type Info struct {
	// Imported is when the copy was made.
	Imported time.Time `json:"imported"`

	// Published is the day the database itself was published, as YYYY-MM-DD. It
	// is empty when the database does not say.
	Published string `json:"published"`

	// Source is the folder it was copied from.
	Source string `json:"source"`

	// Files and Bytes are how much was copied.
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`

	// Channels is how many conventional channels it lists, Systems how many
	// trunked systems, and Sites how many sites those have.
	Channels int `json:"channels"`
	Systems  int `json:"systems"`
	Sites    int `json:"sites"`
}

// Match is an entry compared with what was heard, and the shape of the JSON.
type Match struct {
	// Match is how well it fits: Strong, Possible or Unlikely.
	Match string `json:"match"`

	// Kind is KindChannel or KindSite.
	Kind string `json:"kind"`

	// Name is the channel, or the site of a trunked system.
	Name string `json:"name"`

	// Department is the department a channel is in. A site has none.
	Department string `json:"department,omitempty"`

	// System is the system it is in, which is often a county.
	System string `json:"system"`

	// SystemType is what sort of system that is, as the database spells it,
	// such as "Conventional" or "P25Standard".
	SystemType string `json:"systemType"`

	// State is the state the system is filed under.
	State string `json:"state"`

	// Service is what a channel is used for. A site has none.
	Service string `json:"service,omitempty"`

	// Tone is the tone it is listed with, absent when there is none.
	Tone string `json:"tone,omitempty"`

	// ToneMatch is how that compares: ToneSame, ToneUnknown or ToneDifferent.
	ToneMatch string `json:"toneMatch"`

	// Distance is how many miles away the middle of its coverage is. It is null
	// when either end is not known.
	Distance *float64 `json:"distance"`

	// Covered is whether the position is inside its listed coverage, and is null
	// when Distance is.
	Covered *bool `json:"covered"`

	near  bool    // Whether it is close enough to be heard
	order float64 // What it is sorted by among its equals, smallest first
}

// Position is a place on the Earth, in degrees.
type Position struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Tone is a tone or code in one form, however it was written.
type Tone struct {
	kind  string // Which kind it is, empty for no tone
	value string // The tone itself, written the same way every time
}

// area is where an entry is used: a circle, or some boxes.
type area struct {
	center Position // The middle of the circle
	radius float64  // How far it reaches, in miles
	boxes  []box    // The boxes, which replace the circle when there are any
}

// box is a part of the Earth between two corners.
type box struct {
	south, north, west, east float64
}

// counts is how much a database lists.
type counts struct {
	channels, systems, sites int
}

// parser reads the records of one file in order. Each belongs to the last one of
// the kind above it, so what came before has to be kept.
type parser struct {
	want   func(device.Frequency) bool // Picks the frequencies to keep
	found  []Entry                     // What was kept
	counts counts                      // What was passed on the way
	parent Entry                       // What the next frequency belongs to
	site   Tone                        // The code of the site being read
}

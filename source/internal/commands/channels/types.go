// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/12/2026

package channels

// deleteChannel is the entry on a channel's own menu that removes it.
const deleteChannel = "Delete Channel"

// The menu entries this walks through, matched by name like every other step.
const (
	editChannel   = "Edit Channel"
	editFrequency = "Edit Frequency"

	// newChannel is the entry that creates one. It sits at the top of the list
	// and is not a channel, so it is skipped.
	newChannel = "New Channel"
)

// The titles of the two screens New Channel can open. Which one the scanner
// offers is decided by the system above the department, and is how this knows
// whether it is being asked for a frequency or a talkgroup.
const (
	inputFrequency = "Input Frequency"
	inputTalkgroup = "Input TGID"
)

// The menu entries creating a channel passes through.
const (
	newChannelEntry = "New Channel"
	editNameEntry   = "Edit Name"
)

// existsPrompt is the word the scanner puts on screen when what has just been
// entered is already somewhere it can reach, and it wants to know whether to
// add it anyway. It labels its own keys: Yes="E" / No=".".
//
// One word rather than the whole sentence, because the sentence is not one
// sentence. A frequency and a talkgroup are announced differently, the wording
// has room to change between firmwares, and the screen wraps the question over
// two lines at a width that depends on what was typed. The word is the part that
// does not move, and the prompt can only appear here: it comes up in answer to
// the entry screen this command has just committed.
const existsPrompt = "Exists"

// The two settings on the priority screen, as the scanner spells them.
const (
	priorityOff = "Off"
	priorityOn  = "On"
)

// refusedPrompt is what the scanner puts under its reason when it will not take
// what was entered: "Bad TGID" for a talkgroup in the wrong form, "Out of Band"
// for a frequency it cannot receive. The reason is quoted rather than matched,
// so a firmware with another one is still reported.
const refusedPrompt = "Press Any Key"

// setPriority is the entry on a channel's own menu that marks it as a priority
// channel, and the title of the screen it opens. A conventional channel and a
// talkgroup both have it.
const setPriority = "Set Priority"

// talkgroupPrefix marks the positional argument as a talkgroup rather than a
// frequency. It is the same spelling the scanner uses when it reports one.
const talkgroupPrefix = "TGID:"

// The tones that are a setting in themselves, as the scanner reports them.
const (
	nacSearch  = "NAC Search"
	toneAll    = "All"
	toneSearch = "Tone Search"
)

// The kinds of tone that carry a value, as the scanner writes them in front of
// it. The first two are also the titles of the screens that list them.
const (
	ctcss = "CTCSS"
	dcs   = "DCS"
	nac   = "NAC"
)

// The screens and rows on the way to a tone. The scanner files it under the
// audio type, which is why nothing on a channel's own menu mentions one.
const (
	analogOnly  = "Analog Only"
	analogTone  = "Set CTCSS/DCS"
	audioType   = "Set Audio Type"
	digitalCode = "Digital Code Option"
	digitalOnly = "Digital Only"
	inputNAC    = "Input P25 NAC"
	searchRow   = "Search"
	setLockout  = "Set Lockout"
	setNAC      = "Set P25 NAC"

	// lockoutPrefix goes in front of "CTCSS" or "DCS" in the title of the
	// screen that lists the ones to lock out.
	lockoutPrefix = "Lockout "
)

// ctcssTones is every CTCSS tone the scanner lists, in hertz, read off an SDS150
// on firmware 1.00.37. Should another firmware drop one, the walk reports the row
// it could not find.
var ctcssTones = []string{
	"67.0", "69.3", "71.9", "74.4", "77.0", "79.7", "82.5", "85.4", "88.5", "91.5",
	"94.8", "97.4", "100.0", "103.5", "107.2", "110.9", "114.8", "118.8", "123.0", "127.3",
	"131.8", "136.5", "141.3", "146.2", "151.4", "156.7", "159.8", "162.2", "165.5", "167.9",
	"171.3", "173.8", "177.3", "179.9", "183.5", "186.2", "189.9", "192.8", "196.6", "199.5",
	"203.5", "206.5", "210.7", "218.1", "225.7", "229.1", "233.6", "241.8", "250.3", "254.1",
}

// dcsCodes is every DCS code the scanner lists, read the same way.
var dcsCodes = []string{
	"006", "007", "015", "017", "021", "023", "025", "026", "031", "032", "036", "043",
	"047", "050", "051", "053", "054", "065", "071", "072", "073", "074", "114", "115",
	"116", "122", "125", "131", "132", "134", "141", "143", "145", "152", "155", "156",
	"162", "165", "172", "174", "205", "212", "214", "223", "225", "226", "243", "244",
	"245", "246", "251", "252", "255", "261", "263", "265", "266", "271", "274", "306",
	"311", "315", "325", "331", "332", "343", "346", "351", "356", "364", "365", "371",
	"411", "412", "413", "423", "431", "432", "445", "446", "452", "454", "455", "462",
	"464", "465", "466", "503", "506", "516", "523", "526", "532", "546", "565", "606",
	"612", "624", "627", "631", "632", "654", "662", "664", "703", "712", "723", "731",
	"732", "734", "743", "754",
}

// channel is one channel as this command reports it.
type channel struct {
	// Name is what the channel is called.
	Name string `json:"name"`

	// Frequency is the channel's frequency as the scanner writes it, on a
	// conventional system. It is a string because that is how the scanner holds
	// it.
	Frequency string `json:"frequency,omitempty"`

	// Talkgroup is what the channel carries instead on a trunked system, where
	// there is no frequency of its own: the system shares a pool of them and
	// hands one out per transmission.
	Talkgroup string `json:"talkgroup,omitempty"`

	// Tone is the tone or code a conventional channel is set to, as the scanner
	// writes it, and "All" when it opens on any signal. It is empty for
	// a talkgroup, which has none, and for a channel read off the menus, where
	// it is unknown.
	Tone string `json:"tone,omitempty"`

	// ToneLockedOut reports whether Tone is one the channel stays closed for,
	// rather than the one it waits for.
	ToneLockedOut bool `json:"toneLockedOut,omitempty"`
}

// menuRow is one row to choose on the way to a setting.
type menuRow struct {
	title string // The heading of the screen the row is on
	name  string // The row, with single spaces between its words
}

// priorityReport is whether one channel is a priority channel, as the priority
// subcommand reports it.
type priorityReport struct {
	// Name is what the channel is called, as the scanner spells it.
	Name string `json:"name"`

	// Index is how the scanner names the channel in other requests.
	Index string `json:"index"`

	// In is the name of the department that holds it.
	In string `json:"in"`

	// Priority reports whether it is a priority channel.
	Priority bool `json:"priority"`
}

// toneChoice is a tone to give a channel, and how to get to it.
type toneChoice struct {
	tone      string    // The tone as the scanner reports it once it is set
	lockedOut bool      // Whether the channel is to stay closed for it
	rows      []menuRow // The rows to choose, from the audio type screen down
	typed     string    // What to type after the last row, empty when it saves by itself
}

// toneReport is the tone one channel is set to, as the tone subcommand reports
// it.
type toneReport struct {
	// Name is what the channel is called, as the scanner spells it.
	Name string `json:"name"`

	// Index is how the scanner names the channel in other requests.
	Index string `json:"index"`

	// In is the name of the department that holds it.
	In string `json:"in"`

	// Tone is the tone or code as the scanner writes it, and "All" when the
	// channel opens on any signal.
	Tone string `json:"tone"`

	// LockedOut reports whether the channel stays closed for Tone, rather than
	// waiting for it.
	LockedOut bool `json:"toneLockedOut"`
}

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

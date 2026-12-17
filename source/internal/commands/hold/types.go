// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hold

import (
	"context"
	"time"

	"github.com/albeebe/radiocli/internal/device"
)

// What a scanner can be held on, as the subcommands and the JSON name it.
const (
	levelChannel    = "channel"
	levelDepartment = "department"
	levelSystem     = "system"

	// levelNone is a scanner held on nothing.
	levelNone = "none"

	// levelOther is a hold that is not on a stored entry, such as one frequency in
	// quick search or a weather channel. The mode says which.
	levelOther = "other"
)

// heldOn is what the scanner writes against an entry it is held on.
const heldOn = "On"

// defaultCount is how far "hold next" and "hold previous" step.
const defaultCount = 1

// levels are the levels a step can move by, in the order they are offered.
var levels = []string{levelChannel, levelDepartment, levelSystem}

// settlePolls and settleGap bound the wait for the scanner to report the entry it
// was just sent to. Measured on an SDS150, it does within a second.
var (
	settlePolls = 40
	settleGap   = 50 * time.Millisecond
)

// mover is one of the scanner's two stepping commands.
type mover func(client *device.Scanner, ctx context.Context, t device.Target, count int) error

// position is where the scanner is in its memory.
type position struct {
	system     device.Named // The system it is in
	department device.Named // The department it is in
	channel    device.Named // The channel it is on, whichever kind it is
	address    string       // What the channel receives, a frequency or a talkgroup
	trunked    bool         // Whether the channel is a talkgroup
}

// report is the result every form of this command renders.
type report struct {
	// Held is what the scanner is held on: "channel", "department", "system",
	// "other" or "none".
	Held string `json:"held"`

	// Mode is the scanner's own name for what it is doing.
	Mode string `json:"mode"`

	// System, Department and Channel are the path to what is held, and stop at the
	// level that is held.
	System     string `json:"system,omitempty"`
	Department string `json:"department,omitempty"`
	Channel    string `json:"channel,omitempty"`

	// Receives is the frequency or talkgroup of a held channel.
	Receives string `json:"receives,omitempty"`
}

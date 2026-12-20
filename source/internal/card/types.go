// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package card

import (
	"errors"
	"os"
)

// DirName is the directory the scanner keeps everything in, at the root of the
// card.
//
// The name is the BCD436HP/BCD536HP's, not this radio's. The SDS series
// inherited the card layout along with the command protocol and kept the old
// name, so looking for "SDS" anything finds nothing.
const DirName = "BCDx36HP"

// infoFile identifies the card and says which radio wrote it.
const infoFile = "scanner.inf"

// ErrNoCard is returned when no scanner card is mounted.
//
// This is the failure people will hit most, and almost always for the same
// reason: the radio was allowed to boot normally. It offers the fix rather
// than only reporting the symptom.
var ErrNoCard = errors.New(
	"no scanner card is mounted\n\n" +
		"The scanner shows a USB prompt for about 15 seconds when it starts, and\n" +
		"boots into scanning if nothing is chosen. To reach the card:\n\n" +
		"  1. Turn the scanner off, then on again with the cable connected.\n" +
		"  2. When it asks, press \"E\" for Mass Storage.\n\n" +
		"The serial port is unavailable while the card is mounted, so no other\n" +
		"radiocli command will reach the scanner until you restart it.")

// MountDirs lists the directories a mounted card is looked for under. It is a
// var so tests, here and in the commands that read a card, can substitute a
// temporary directory.
var MountDirs = volumeDirs

// readDir lists a directory's entries. It is a var so tests can substitute a
// fake for the mount points this platform is searched at.
var readDir = os.ReadDir

// Card is a scanner's memory card, found and identified.
type Card struct {
	// Root is the path to the volume, not to the scanner's directory. The
	// backup copies the scanner's directory, but the volume is what a person
	// recognizes and what they will eject afterwards.
	Root string `json:"root"`

	// Model, Serial and Firmware come from the card's own identity file. They
	// are reported so a backup can be told apart from another radio's, and so
	// restoring the wrong card is a mistake somebody can notice.
	Model    string `json:"model"`
	Serial   string `json:"serial"`
	Firmware string `json:"firmware"`
}

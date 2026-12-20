// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/2/2026

// Package card finds a scanner's memory card on this computer and says which
// radio wrote it.
//
// The card is only reachable when the scanner is started in mass storage mode,
// which replaces the serial port. So a command that reads it can never talk to
// the scanner in the same run, and the two that do, "backup" and "database
// import", share this rather than each looking for the card their own way.
package card

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Describe names the radio a card came from, for a message or a folder name.
//
// Returns:
//   - string naming the model and the serial, the model alone when the serial
//     was not read, and "an unidentified scanner" when neither was
func (c Card) Describe() string {
	if c.Model == "" {
		return "an unidentified scanner"
	}
	if c.Serial == "" {
		return c.Model
	}
	return c.Model + " " + c.Serial
}

// Dir is the path to the scanner's directory on the card.
//
// Returns:
//   - string holding the path to the scanner's directory inside the volume
func (c Card) Dir() string {
	return filepath.Join(c.Root, DirName)
}

// Find locates a mounted scanner card.
//
// It identifies a card by its contents rather than by its volume name, because
// the card is formatted without one: it mounts as "NO NAME" on macOS and as
// whatever the platform invents elsewhere. The scanner's directory is the only
// reliable marker.
//
// Returns:
//   - Card describing the first card found, and which radio wrote it
//   - error if no scanner card is mounted
//
// Errors:
//   - ErrNoCard: if nothing under this platform's mount points holds the
//     scanner's directory
func Find() (Card, error) {
	for _, dir := range MountDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			// A directory that cannot be listed is not an error worth
			// reporting: it is far more likely to be a permissions quirk of
			// somewhere we guessed at than the card the user meant.
			continue
		}
		for _, e := range entries {
			root := filepath.Join(dir, e.Name())
			if c, ok := read(root); ok {
				return c, nil
			}
		}
	}
	return Card{}, ErrNoCard
}

// Open identifies the card at an explicit path.
//
// The path may be the volume or the scanner's directory inside it. Accepting
// both means a user who tab-completed one directory too far still gets what
// they meant.
//
// Parameters:
//   - path: the card's volume, or the scanner's directory inside it
//
// Returns:
//   - Card describing what is at path, and which radio wrote it
//   - error if path holds no scanner card
func Open(path string) (Card, error) {
	if c, ok := read(path); ok {
		return c, nil
	}
	if filepath.Base(path) == DirName {
		if c, ok := read(filepath.Dir(path)); ok {
			return c, nil
		}
	}
	return Card{}, fmt.Errorf("%s does not hold a scanner card: expected a %s directory inside it",
		path, DirName)
}

// read reports whether root is a scanner card, and identifies it.
//
// A card whose identity file is missing or unreadable is still a card, so this
// returns true with whatever it could read rather than rejecting it. Refusing
// to back up a damaged card would withhold the one thing that helps.
//
// Parameters:
//   - root: path to the volume the scanner's directory would sit at the root of
//
// Returns:
//   - Card holding root, and whatever the identity file named, which is left
//     empty when the file is missing or unreadable
//   - bool reporting whether root is a scanner card at all
func read(root string) (Card, bool) {
	dir := filepath.Join(root, DirName)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return Card{}, false
	}

	c := Card{Root: root}
	data, err := os.ReadFile(filepath.Join(dir, infoFile))
	if err != nil {
		return c, true
	}

	// The file is tab separated, one record per line, and the record naming
	// the radio starts with "Scanner". Its remaining fields are positional.
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(fields) < 4 || fields[0] != "Scanner" {
			continue
		}
		c.Model = strings.TrimSpace(fields[1])
		c.Serial = strings.TrimSpace(fields[2])
		c.Firmware = strings.TrimSpace(fields[3])
		break
	}
	return c, true
}

// volumeDirs lists the directories this platform mounts removable media under.
//
// Windows is absent because it mounts volumes as drive letters rather than
// inside a directory, and Open handles an explicit path on every platform,
// so a Windows user passes --source instead.
//
// Returns:
//   - []string naming the directories to look for a mounted card in, and nil
//     on a platform this does not search
func volumeDirs() []string {
	return volumeDirsFor(runtime.GOOS)
}

// volumeDirsFor returns the directories to search on the named operating
// system. It takes the name rather than reading runtime.GOOS so every
// platform's answer can be checked on any one of them.
//
// Parameters:
//   - goos: the operating system to answer for, as runtime.GOOS names it
//
// Returns:
//   - []string naming the directories to look for a mounted card in, and nil
//     on a platform this does not search
func volumeDirsFor(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"/Volumes"}
	case "linux":
		dirs := []string{"/media", "/run/media", "/mnt"}
		// Most desktop Linux mounts under a per-user directory, so add one
		// level down from the two that are usually organized that way.
		for _, base := range []string{"/media", "/run/media"} {
			if entries, err := readDir(base); err == nil {
				for _, e := range entries {
					if e.IsDir() {
						// path rather than filepath: these are Linux paths,
						// and joining them with the separator this machine
						// happens to use would build "\media\alice" when the
						// question is asked from Windows.
						dirs = append(dirs, path.Join(base, e.Name()))
					}
				}
			}
		}
		return dirs
	default:
		return nil
	}
}

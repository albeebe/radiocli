// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

// Package hpdb keeps a copy of the scanner's database on this computer, and
// looks frequencies up in it.
//
// The scanner holds every channel RadioReference lists, with names, positions
// and tones, as plain text on its memory card. The card can only be read in mass
// storage mode, when the scanner takes no commands, and asking for the whole
// database over the cable locks the scanner up. So it is copied once, and the
// copy is read from then on.
//
// There is no index. Reading every file takes a fraction of a second, and an
// index would be one more thing to keep in step with the copy.
package hpdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/card"
	"github.com/albeebe/radiocli/internal/device"
)

// Dir says where the copy is kept, which is beside the config file.
//
// Parameters:
//   - cfg: the settings, which know where the config file is
//
// Returns:
//   - the folder, whether or not there is a copy in it
//   - error if the config file's place cannot be worked out
func Dir(cfg *appcontext.Config) (string, error) {
	config, err := cfg.Location()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(config), importedName), nil
}

// Import copies a database, and replaces the copy already there once the new one
// is known to be whole.
//
// Parameters:
//   - ctx: context for cancellation between files
//   - source: the database folder to copy, as Source returns it
//   - dir: the folder to keep the copy in
//
// Returns:
//   - what was copied
//   - error if it cannot be copied or is not whole, in which case the copy that
//     was there is left as it was
func Import(ctx context.Context, source, dir string) (Info, error) {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Info{}, fmt.Errorf("creating %s: %w", parent, err)
	}
	staging, err := os.MkdirTemp(parent, importedName+"-*")
	if err != nil {
		return Info{}, fmt.Errorf("making room for the copy: %w", err)
	}
	// Once it has been moved into place there is nothing here to remove.
	defer os.RemoveAll(staging)

	info, err := fill(ctx, source, staging)
	if err != nil {
		return Info{}, err
	}
	if err := replace(staging, dir); err != nil {
		return Info{}, fmt.Errorf("replacing the old copy: %w", err)
	}
	return info, nil
}

// Open opens the copy in a folder.
//
// Parameters:
//   - dir: the folder, as Dir returns it
//
// Returns:
//   - the database
//   - error if there is no copy, or it cannot be read
//
// Errors:
//   - ErrNone: when there is no copy in the folder
func Open(dir string) (*Database, error) {
	data, err := os.ReadFile(filepath.Join(dir, infoFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNone
	}
	d := &Database{dir: dir}
	if err == nil {
		err = json.Unmarshal(data, &d.Info)
	}
	if err == nil {
		data, err = os.ReadFile(filepath.Join(dir, indexFile))
	}
	if err != nil {
		return nil, fmt.Errorf("reading the imported database: %w\n"+
			"Run \"radiocli database import\" to replace it", err)
	}
	d.states, _ = index(data)
	return d, nil
}

// Source finds the database in a folder somebody named.
//
// Parameters:
//   - path: a card, the scanner's folder on one, a folder made by the backup
//     command, or the database folder itself
//
// Returns:
//   - the database folder
//   - error if there is none in any of those places
func Source(path string) (string, error) {
	for _, dir := range []string{
		filepath.Join(path, card.DirName, folderName),
		filepath.Join(path, folderName),
		path,
	} {
		if _, err := os.Stat(filepath.Join(dir, indexFile)); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("%s does not hold a scanner's database: want a memory card, or a folder made by "+
		"\"radiocli backup\" without --database=false", path)
}

// Find looks frequencies up.
//
// They are looked up together because each look reads the whole database.
//
// Parameters:
//   - ctx: context for cancellation between files
//   - frequencies: the frequencies to look for
//
// Returns:
//   - the entries for each frequency, in no useful order
//   - error if the copy cannot be read
func (d *Database) Find(ctx context.Context, frequencies ...device.Frequency) (map[device.Frequency][]Entry, error) {
	matches := func(listed, wanted device.Frequency) bool {
		return listed-wanted < tolerance && wanted-listed < tolerance
	}
	found, _, err := read(ctx, d.dir, func(listed device.Frequency) bool {
		return slices.ContainsFunc(frequencies, func(wanted device.Frequency) bool { return matches(listed, wanted) })
	})
	if err != nil {
		return nil, fmt.Errorf("reading the imported database: %w", err)
	}

	out := map[device.Frequency][]Entry{}
	for _, wanted := range frequencies {
		for _, e := range found {
			if matches(e.frequency, wanted) {
				out[wanted] = append(out[wanted], e)
			}
		}
	}
	return out, nil
}

// copyFile copies one file.
//
// Parameters:
//   - from: the file to read
//   - to: the file to write
//
// Returns:
//   - how many bytes it holds
//   - error if it cannot be read or written
func copyFile(from, to string) (int64, error) {
	in, err := os.Open(from)
	if err != nil {
		return 0, err
	}
	defer in.Close()

	out, err := os.Create(to)
	if err != nil {
		return 0, err
	}
	size, err := io.Copy(out, in)
	return size, errors.Join(err, out.Close())
}

// fill copies a database into an empty folder and checks that it is whole.
//
// The check matters because a backup that was interrupted looks like a database
// and is missing the states it had not reached.
//
// Parameters:
//   - ctx: context for cancellation between files
//   - source: the database folder to copy
//   - dir: the folder to copy it into
//
// Returns:
//   - what was copied, which is also written into the folder
//   - error if it cannot be copied, or does not hold every state it lists
func fill(ctx context.Context, source, dir string) (Info, error) {
	info := Info{Imported: time.Now().Truncate(time.Second), Source: source}

	files, err := stateFiles(source)
	if err != nil {
		return Info{}, fmt.Errorf("reading the database: %w", err)
	}
	for _, name := range append(files, indexFile) {
		if err := ctx.Err(); err != nil {
			return Info{}, err
		}
		size, err := copyFile(filepath.Join(source, name), filepath.Join(dir, name))
		if err != nil {
			return Info{}, fmt.Errorf("copying the database: %w", err)
		}
		info.Files++
		info.Bytes += size
	}

	data, err := readFile(filepath.Join(dir, indexFile))
	if err != nil {
		return Info{}, fmt.Errorf("checking the copy: %w", err)
	}
	states, published := index(data)
	missing := 0
	for id := range states {
		// A number that will not parse is the zero of a file that is there.
		n, _ := strconv.Atoi(id)
		if !slices.Contains(files, fmt.Sprintf("s_%06d.hpd", n)) {
			missing++
		}
	}
	if missing > 0 {
		return Info{}, fmt.Errorf("the database in %s is not whole: %d of the %d states it lists are missing. "+
			"A backup that was interrupted looks like this, so copy the card again", source, missing, len(states))
	}

	_, total, err := read(ctx, dir, func(device.Frequency) bool { return false })
	if err != nil {
		return Info{}, fmt.Errorf("checking the copy: %w", err)
	}
	if total.channels == 0 {
		return Info{}, fmt.Errorf("the database in %s lists no channels, so it was not imported", source)
	}
	info.Published = published
	info.Channels, info.Systems, info.Sites = total.channels, total.systems, total.sites

	// Text, times and numbers always encode, so there is no failure to report.
	data, _ = json.MarshalIndent(info, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, infoFile), append(data, '\n'), 0o600); err != nil {
		return Info{}, fmt.Errorf("finishing the copy: %w", err)
	}
	return info, nil
}

// read goes through every file of a database.
//
// Parameters:
//   - ctx: context for cancellation between files
//   - dir: the folder it is in
//   - want: picks the frequencies to keep
//
// Returns:
//   - the entries on those frequencies
//   - how much the database lists
//   - error if a file cannot be read
func read(ctx context.Context, dir string, want func(device.Frequency) bool) ([]Entry, counts, error) {
	files, err := stateFiles(dir)
	if err != nil {
		return nil, counts{}, err
	}
	p := parser{want: want, parent: Entry{area: &area{}}}
	for _, name := range files {
		if err := ctx.Err(); err != nil {
			return nil, counts{}, err
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, counts{}, err
		}
		p.file(data)
	}
	return p.found, p.counts, nil
}

// replace puts a finished copy where the old one is.
//
// A folder cannot be renamed over another, so the old one steps aside first and
// comes back if the new one will not go in.
//
// Parameters:
//   - staging: the finished copy
//   - dir: where it goes
//
// Returns:
//   - error if it could not be put there
func replace(staging, dir string) error {
	old := staging + ".old"
	if err := rename(dir, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := rename(staging, dir); err != nil {
		if back := rename(old, dir); back != nil && !errors.Is(back, fs.ErrNotExist) {
			return fmt.Errorf("%w\nThe old copy is in %s, because it could not be put back: %w", err, old, back)
		}
		return err
	}

	// Only now is the old one spare. Failing to delete it loses nothing.
	_ = os.RemoveAll(old)
	return nil
}

// stateFiles lists the files of a database that hold its records.
//
// Parameters:
//   - dir: the folder it is in
//
// Returns:
//   - the name of each, in order
//   - error if the folder cannot be read
func stateFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		// The pattern is a constant, so it is never malformed.
		if matched, _ := filepath.Match("s_*.hpd", e.Name()); matched {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package database

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/card"
	"github.com/albeebe/radiocli/internal/hpdb"
)

// backup makes a folder like one the backup command writes, holding a small
// database, and returns it.
func backup(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "HPDB")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"hpdb.cfg": "DateModified\t12/06/2026 17:00:02\r\nStateInfo\tStateId=54\tCountryId=1\tWest Virginia\tWV\r\n",
		"s_000054.hpd": "Conventional\tCountyId=2\tStateId=54\tPocahontas\tOff\t\tConventional\r\n" +
			"C-Group\tCGroupId=2\tCountyId=2\tSheriff\tOff\t38.400000\t-79.900000\t4.0\tCircle\r\n" +
			"C-Freq\tCFreqId=2\tCGroupId=2\tDispatch\tOff\t155500000\tFM\tTONE=C136.5\t2\r\n" +
			"C-Freq\tCFreqId=3\tCGroupId=2\tCar to Car\tOff\t155500000\tFM\tTONE=C67.0\t7\r\n" +
			"Trunk\tTrunkId=3\tStateId=54\tWV SIRN\tOff\t\tP25Standard\r\n" +
			"Site\tSiteId=4\tTrunkId=3\tMarlinton\tOff\t38.200000\t-80.000000\t20.0\tAUTO\tStandard\tWide\tCircle\t\t\t\t\t\t1A0\tGlobal\r\n" +
			"T-Freq\tTFreqId=0\tSiteId=4\t\t\t156080000\t1\tSrch\r\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// nowhere takes away every place a config file could be.
func nowhere(t *testing.T) {
	t.Helper()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, "")
	}
}

// quiet returns an application context with a config folder of its own, writing
// to buffers, along with the buffers.
func quiet(t *testing.T) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	app := appcontext.New()
	out, notes := &bytes.Buffer{}, &bytes.Buffer{}
	app.Stdout, app.Stderr = out, notes
	app.Config.Path = filepath.Join(t.TempDir(), "config.json")
	return app, out, notes
}

// TestNew covers the command and its subcommand.
//
// Coverage: 100% (3 test cases covering both closures)
//
// Test cases:
//   - Wiring: the command is marked as one that only reads, and import is not
//   - Runs: an import is followed by a report on it
//   - EmptyFrom: an empty folder name does not go looking for a card
func TestNew(t *testing.T) {
	t.Run("Wiring", func(t *testing.T) {
		cmd := New(appcontext.New())
		if cmd.Name() != "database" || cmd.Annotations[appcontext.OnlyReads] != "true" || len(cmd.Commands()) != 1 ||
			cmd.Commands()[0].Annotations != nil {
			t.Errorf("got %+v", cmd)
		}
	})
	t.Run("Runs", func(t *testing.T) {
		app, out, _ := quiet(t)
		for _, args := range [][]string{{"import", "--from", backup(t)}, {}} {
			out.Reset()
			cmd := New(app)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil || !strings.Contains(out.String(), "channels:  2\n") {
				t.Errorf("%v gave %q, %v", args, out, err)
			}
		}
	})
	t.Run("EmptyFrom", func(t *testing.T) {
		app, _, _ := quiet(t)
		cmd := New(app)
		cmd.SetArgs([]string{"import", "--from", ""})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "--from is empty") {
			t.Errorf("got %v", err)
		}
	})
}

// Test_ago covers writing an age.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Writes: none, one and several days read properly
func Test_ago(t *testing.T) {
	t.Run("Writes", func(t *testing.T) {
		for days, want := range map[int]string{0: "today", 1: "1 day ago", 9: "9 days ago"} {
			if got := ago(days); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	})
}

// Test_describe covers working out the ages.
//
// Coverage: 100% (2 test cases covering both paths)
//
// Test cases:
//   - Ages: both are counted in whole days
//   - Undated: a database that does not say has no age, and a clock set back
//     does not give a negative one
func Test_describe(t *testing.T) {
	today := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	now = func() time.Time { return today }
	t.Cleanup(func() { now = time.Now })

	t.Run("Ages", func(t *testing.T) {
		r := describe("x", hpdb.Info{Imported: today.Add(-50 * time.Hour), Published: "2026-12-06"})
		if r.ImportedDaysAgo != 2 || r.PublishedDaysAgo == nil || *r.PublishedDaysAgo != 14 {
			t.Errorf("got %+v", r)
		}
	})
	t.Run("Undated", func(t *testing.T) {
		r := describe("x", hpdb.Info{Imported: today.Add(50 * time.Hour)})
		if r.ImportedDaysAgo != 0 || r.PublishedDaysAgo != nil {
			t.Errorf("got %+v", r)
		}
	})
}

// Test_renderReport covers both forms of the report.
//
// Coverage: 100% (2 test cases covering every path)
//
// Test cases:
//   - Text: an unknown date is said to be unknown
//   - JSON: every field is at the top level
func Test_renderReport(t *testing.T) {
	t.Run("Text", func(t *testing.T) {
		app, out, _ := quiet(t)
		if err := renderReport(app, report{Path: "here"}); err != nil ||
			!strings.Contains(out.String(), "published: unknown\n") || !strings.Contains(out.String(), "path:      here\n") {
			t.Errorf("got %q, %v", out, err)
		}
	})
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet(t)
		app.Config.Output = appcontext.OutputJSON
		if err := renderReport(app, report{Info: hpdb.Info{Channels: 7}}); err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["channels"] != 7.0 || got["publishedDaysAgo"] != nil {
			t.Errorf("got %v, %v", got, err)
		}
	})
}

// Test_run covers the report's failures.
//
// Coverage: 100% (2 test cases covering both)
//
// Test cases:
//   - None: with nothing imported, the way to import is given
//   - Nowhere: a machine with no place for a config file is reported
func Test_run(t *testing.T) {
	t.Run("None", func(t *testing.T) {
		app, _, _ := quiet(t)
		if err := run(app); !errors.Is(err, hpdb.ErrNone) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("Nowhere", func(t *testing.T) {
		app, _, _ := quiet(t)
		nowhere(t)
		app.Config.Path = ""
		if err := run(app); err == nil {
			t.Error("a copy was found with nowhere to keep one")
		}
	})
}

// Test_runImport covers importing.
//
// Coverage: 100% (5 test cases covering what TestNew does not)
//
// Test cases:
//   - Mounted: a mounted card is found, and restarting the scanner is mentioned
//   - NoCard: no card is reported with the way to reach it
//   - NoDatabase: a folder without one is refused
//   - Nowhere: a machine with no place for a config file is reported
//   - Broken: a database that is not whole is refused
func Test_runImport(t *testing.T) {
	ctx := context.Background()

	// mount has cards looked for in one folder.
	mount := func(t *testing.T, dir string) {
		previous := card.MountDirs
		card.MountDirs = func() []string { return []string{dir} }
		t.Cleanup(func() { card.MountDirs = previous })
	}

	t.Run("Mounted", func(t *testing.T) {
		mounts := t.TempDir()
		volume := filepath.Join(mounts, "NO NAME")
		if err := os.Mkdir(volume, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(backup(t), filepath.Join(volume, card.DirName)); err != nil {
			t.Fatal(err)
		}
		mount(t, mounts)
		app, out, notes := quiet(t)
		if err := runImport(ctx, app, ""); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "systems:   1 trunked, with 1 sites") ||
			!strings.Contains(notes.String(), "Restart the scanner") {
			t.Errorf("wrote %q and said %q", out, notes)
		}
	})
	t.Run("NoCard", func(t *testing.T) {
		mount(t, t.TempDir())
		app, _, _ := quiet(t)
		if err := runImport(ctx, app, ""); !errors.Is(err, card.ErrNoCard) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("NoDatabase", func(t *testing.T) {
		app, _, _ := quiet(t)
		if err := runImport(ctx, app, t.TempDir()); err == nil {
			t.Error("an empty folder was imported")
		}
	})
	t.Run("Nowhere", func(t *testing.T) {
		from := backup(t)
		app, _, _ := quiet(t)
		nowhere(t)
		app.Config.Path = ""
		if err := runImport(ctx, app, from); err == nil {
			t.Error("a copy was made with nowhere to keep it")
		}
	})
	t.Run("Broken", func(t *testing.T) {
		from := backup(t)
		if err := os.Remove(filepath.Join(from, "HPDB", "s_000054.hpd")); err != nil {
			t.Fatal(err)
		}
		app, _, _ := quiet(t)
		if err := runImport(ctx, app, from); err == nil || !strings.Contains(err.Error(), "not whole") {
			t.Errorf("got %v", err)
		}
	})
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

// Package database implements the "database" command, which keeps a copy of the
// scanner's own database on this computer for other commands to look things up in.
//
// The copy has to exist because the original is out of reach. The card it is on
// can only be read while the scanner is in mass storage mode and takes no
// commands, so nothing can consult it while talking to the radio. The data is
// RadioReference's, so it cannot be shipped with the tool either.
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/card"
	"github.com/albeebe/radiocli/internal/hpdb"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the database command, with its import subcommand attached, bound
// to app.
//
// Parameters:
//   - app: the application context the command reads its output settings from
//
// Returns:
//   - the "database" command
func New(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use: "database",
		// Never talks to the scanner, so it may run while another command has the
		// radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "Report the imported radio database and its age",
		Long: "Database reports the copy of the scanner's radio database kept on this\n" +
			"computer: when it was imported, when it was published, and what it holds.\n\n" +
			"\"identify\" and \"discover\" use the copy to put names to frequencies. Make one\n" +
			"with \"radiocli database import\". It does not update itself: update the\n" +
			"scanner with Uniden's Sentinel software, then import again.\n\n" +
			"It needs no scanner.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(app)
		},
	}
	cmd.AddCommand(newImport(app))
	return cmd
}

// newImport returns the "database import" subcommand.
//
// Parameters:
//   - app: the application context the command reads its output settings from
//
// Returns:
//   - the "database import" subcommand
func newImport(app *appcontext.App) *cobra.Command {
	var from string

	cmd := &cobra.Command{
		Use:   "import",
		Short: "Copy the radio database from the scanner's memory card",
		Long: "Import copies the radio database off the scanner's memory card, about 55 MB,\n" +
			"and replaces any copy imported before. The old copy stays in use until the new\n" +
			"one is complete. The card is only read.\n\n" +
			"The card is only reachable when the scanner is started in mass storage mode:\n" +
			"restart it with the cable connected and press \"E\" at the USB prompt. Restart\n" +
			"it again afterwards, because no other command can reach it until then.\n\n" +
			"With --from it reads a folder made by \"radiocli backup\" instead, and the\n" +
			"scanner is not needed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("from") && from == "" {
				return fmt.Errorf("--from is empty: want a memory card, or a folder made by \"radiocli backup\"")
			}
			return runImport(cmd.Context(), app, from)
		},
	}
	cmd.Flags().StringVar(&from, "from", "",
		"card or backup folder to copy from, skipping the search for a mounted card")
	return cmd
}

// ago writes how long ago something was.
//
// Parameters:
//   - days: how many whole days
//
// Returns:
//   - the age, such as "3 days ago"
func ago(days int) string {
	switch days {
	case 0:
		return "today"
	case 1:
		return "1 day ago"
	default:
		return fmt.Sprintf("%d days ago", days)
	}
}

// describe works out how old a copy is.
//
// Parameters:
//   - path: the folder it is in
//   - info: what is known about it
//
// Returns:
//   - the report on it
func describe(path string, info hpdb.Info) report {
	r := report{Path: path, Info: info, ImportedDaysAgo: daysSince(info.Imported)}
	if published, err := time.ParseInLocation(time.DateOnly, info.Published, time.Local); err == nil {
		days := daysSince(published)
		r.PublishedDaysAgo = &days
	}
	return r
}

// daysSince counts the whole days since a time.
//
// Parameters:
//   - then: the time
//
// Returns:
//   - the days, never fewer than zero, since a clock can be set back
func daysSince(then time.Time) int {
	return max(0, int(now().Sub(then)/day))
}

// renderReport writes what is known about the copy.
//
// Parameters:
//   - app: the application context the output is written through
//   - r: what to write
//
// Returns:
//   - error if the JSON could not be written
func renderReport(app *appcontext.App, r report) error {
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, r)
	}
	published := "unknown"
	if r.PublishedDaysAgo != nil {
		published = fmt.Sprintf("%s (%s)", r.Published, ago(*r.PublishedDaysAgo))
	}
	app.Printf("imported:  %s (%s)\n", r.Imported.Local().Format("2006-01-02 15:04"), ago(r.ImportedDaysAgo))
	app.Printf("published: %s\n", published)
	app.Printf("channels:  %d\n", r.Channels)
	app.Printf("systems:   %d trunked, with %d sites\n", r.Systems, r.Sites)
	app.Printf("source:    %s\n", r.Source)
	app.Printf("path:      %s\n", r.Path)
	return nil
}

// run reports the copy on this computer.
//
// Parameters:
//   - app: the application context the settings and the output are taken from
//
// Returns:
//   - error if there is no copy, it cannot be read, or the report cannot be
//     written
//
// Errors:
//   - hpdb.ErrNone: when nothing has been imported
func run(app *appcontext.App) error {
	dir, err := hpdb.Dir(app.Config)
	if err != nil {
		return err
	}
	d, err := hpdb.Open(dir)
	if err != nil {
		return err
	}
	return renderReport(app, describe(dir, d.Info))
}

// runImport copies a database and reports what was copied.
//
// Parameters:
//   - ctx: context for cancellation, which leaves any earlier copy as it was
//   - app: the application context the settings and the output are taken from
//   - from: the card or folder to copy, empty to look for a mounted card
//
// Returns:
//   - error if there is no card or no database on it, it cannot be copied, or the
//     report cannot be written
//
// Errors:
//   - card.ErrNoCard: when from is empty and no card is mounted
func runImport(ctx context.Context, app *appcontext.App, from string) error {
	mounted := from == ""
	if mounted {
		found, err := card.Find()
		if err != nil {
			return err
		}
		from = found.Root
	}
	source, err := hpdb.Source(from)
	if err != nil {
		return err
	}
	dir, err := hpdb.Dir(app.Config)
	if err != nil {
		return err
	}

	app.Notef("Copying the database from %s\n", source)
	info, err := hpdb.Import(ctx, source, dir)
	if err != nil {
		return err
	}
	if mounted {
		app.Notef("Restart the scanner to use the serial port again.\n")
	}
	return renderReport(app, describe(dir, info))
}

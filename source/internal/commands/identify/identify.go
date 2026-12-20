// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

// Package identify implements the "identify" command, which lists who is likely
// to be using a frequency.
//
// A frequency alone is not an answer, because each one is reused all over the
// country. The tone and the position narrow it down, and even then the answer is
// a likelihood. So every match says how good it is rather than the first being
// presented as the truth.
//
// The names come from the copy "database import" makes. The scanner is only ever
// asked where it is, and only when nobody said.
package identify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/hpdb"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the identify command bound to app.
//
// Parameters:
//   - app: the application context the command reads the scanner and the output
//     settings from
//
// Returns:
//   - the "identify" command
func New(app *appcontext.App) *cobra.Command {
	var limit int
	var position, tone string

	cmd := &cobra.Command{
		Use: "identify <frequency>",
		// Only asks the scanner where it is, so it may run while another
		// command has the radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "List who is likely to be using a frequency",
		Long: "Identify looks a frequency up in the radio database and lists who uses it,\n" +
			"likeliest first, with how good each match is. Run \"radiocli database import\"\n" +
			"once before using it.\n\n" +
			"Frequencies are reused all over the country, so give the tone if you know it.\n" +
			"It is taken as \"discover\" prints it, such as \"CTCSS 136.5Hz\" or \"NAC 237h\".\n\n" +
			"Distances are measured from --position, or from the position the scanner is\n" +
			"set to. With --position no scanner is needed. With neither, the matches are\n" +
			"listed without distances.\n\n" +
			"It changes nothing on the scanner.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			frequency, err := device.ParseFrequency(args[0])
			if err != nil {
				return fmt.Errorf("%w: want one such as 155.550", err)
			}
			if limit < 0 {
				return fmt.Errorf("--limit %d is less than nothing: want 0 for every match, or more", limit)
			}
			var heard hpdb.Tone
			if cmd.Flags().Changed("tone") {
				if heard, err = hpdb.ParseTone(tone); err != nil {
					return err
				}
			}
			var from *hpdb.Position
			if cmd.Flags().Changed("position") {
				latitude, longitude, err := device.ParsePosition(position)
				if err != nil {
					return err
				}
				from = &hpdb.Position{Latitude: latitude, Longitude: longitude}
			}
			return run(cmd.Context(), app, frequency, heard, from, limit)
		},
	}

	cmd.Flags().IntVar(&limit, "limit", defaultLimit, "most matches to list, or 0 for all of them")
	cmd.Flags().StringVar(&position, "position", "",
		"latitude and longitude to measure from, such as 38.433056,-79.839722")
	cmd.Flags().StringVar(&tone, "tone", "", "tone it was heard with, such as 136.5 or \"NAC 237h\"")
	return cmd
}

// locate asks the scanner where it is.
//
// Having no scanner is not a failure, because the database answers without one.
// One that was named, or is there and will not answer, is.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context the scanner is taken from
//
// Returns:
//   - the position, nil when there is none to be had
//   - error if there is a scanner and it cannot be asked
func locate(ctx context.Context, app *appcontext.App) (*hpdb.Position, error) {
	client, err := app.Device(ctx)
	if errors.Is(err, device.ErrNoScanners) {
		app.Notef("There is no scanner to take a position from, so distances are unknown. Pass --position.\n")
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	at, err := client.Location(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the scanner's position: %w", err)
	}
	if at.Latitude == 0 && at.Longitude == 0 {
		app.Notef("The scanner has no position set, so distances are unknown. Pass --position.\n")
		return nil, nil
	}
	return &hpdb.Position{Latitude: at.Latitude, Longitude: at.Longitude}, nil
}

// renderReport writes the matches.
//
// Parameters:
//   - app: the application context the output is written through
//   - r: what to write
//
// Returns:
//   - error if the JSON or the table could not be written
func renderReport(app *appcontext.App, r report) error {
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, r)
	}
	if r.Total == 0 {
		app.Notef("Nothing in the database uses %s.\n", r.Frequency)
		return nil
	}

	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "MATCH\tNAME\tWHERE\tSERVICE\tTONE\tDISTANCE\tCOVERED")
	for _, m := range r.Matches {
		where, service := []string{m.State, m.System}, m.Service
		if m.Kind == hpdb.KindSite {
			service = "Trunked site"
		} else {
			where = append(where, m.Department)
		}
		distance, covered := "", ""
		if m.Distance != nil {
			distance, covered = fmt.Sprintf("%.1f mi", *m.Distance), render.YesNo(*m.Covered)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", m.Match, m.Name, strings.Join(where, " / "),
			render.Dash(service), render.Dash(m.Tone), render.Dash(distance), render.Dash(covered))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if more := r.Total - len(r.Matches); more > 0 {
		app.Notef("%d more not shown. Pass --limit 0 for all of them.\n", more)
	}
	return nil
}

// run looks a frequency up and reports who uses it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context the scanner, the settings and the output are
//     taken from
//   - frequency: what to look up
//   - heard: the tone it was heard with, zero for none
//   - from: where to measure from, nil to ask the scanner
//   - limit: the most matches to list, zero for all
//
// Returns:
//   - error if there is no database, it cannot be read, the scanner cannot be
//     asked, or the report cannot be written
//
// Errors:
//   - hpdb.ErrNone: when no database has been imported
func run(ctx context.Context, app *appcontext.App, frequency device.Frequency, heard hpdb.Tone, from *hpdb.Position, limit int) error {
	// Before the scanner, so that somebody with no database is told how to get
	// one whether or not a scanner is attached.
	dir, err := hpdb.Dir(app.Config)
	if err != nil {
		return err
	}
	database, err := hpdb.Open(dir)
	if err != nil {
		return err
	}
	if from == nil {
		if from, err = locate(ctx, app); err != nil {
			return err
		}
	}

	entries, err := database.Find(ctx, frequency)
	if err != nil {
		return err
	}
	matches := database.Rank(entries[frequency], heard, from)
	r := report{
		Frequency: fmt.Sprintf("%.6fMHz", frequency.MHz()),
		Tone:      heard.String(),
		Position:  from,
		Published: database.Info.Published,
		Total:     len(matches),
		Matches:   matches,
	}
	if limit > 0 && len(matches) > limit {
		r.Matches = matches[:limit]
	}
	return renderReport(app, r)
}

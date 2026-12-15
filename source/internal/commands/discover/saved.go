// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/15/2026

package discover

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// group files each run under the session that made it.
//
// Parameters:
//   - sessions: the sessions the scanner holds
//   - runs: the runs it holds
//
// Returns:
//   - an entry for each session, then one for each run that belongs to none
func group(sessions []catalog.DiscoverySession, runs []string) []saved {
	all := []saved{}
	filed := map[string]bool{}
	for _, s := range sessions {
		entry := saved{Name: s.Name, Lower: s.Lower, Upper: s.Upper, Runs: []string{}}
		for _, run := range runsOf(runs, s.Name) {
			entry.Runs = append(entry.Runs, run)
			filed[run] = true
		}
		all = append(all, entry)
	}
	for _, run := range runs {
		if !filed[run] {
			all = append(all, saved{Name: run, Runs: []string{run}})
		}
	}
	return all
}

// newDelete returns the "discover delete" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "delete" subcommand
func newDelete(app *appcontext.App) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "delete <name> --yes",
		Short: "Delete a sweep left on the scanner",
		Long: "Delete removes a discovery session and every run of it from the scanner.\n" +
			"Given the name of one run, it removes that run and nothing else.\n\n" +
			"Run \"radiocli discover list\" for the names. The whole name is needed, as\n" +
			"it is listed. Recordings a run made are not looked for.\n\n" +
			"It cannot be undone, so it refuses without --yes. It stops the scanner\n" +
			"scanning while it works, and returns it afterwards.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd.Context(), app, args[0], yes)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "go ahead and delete it")
	return cmd
}

// newList returns the "discover list" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "list" subcommand
func newList(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the sweeps left on the scanner",
		Long: "List shows the conventional discovery sessions stored on the scanner, with\n" +
			"the range each one sweeps and the runs it has made. That includes any made\n" +
			"from the scanner's own menus.\n\n" +
			"A run whose session has been deleted is listed by itself, with no range.\n\n" +
			"The runs can only be read from the scanner's menus, so this stops it\n" +
			"scanning for a moment. It changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Context(), app)
		},
	}
}

// readSaved reads every session and run stored on the scanner, and leaves it in
// its menus.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//
// Returns:
//   - the sessions. One the scanner left out of its own list has only a name
//   - the runs, by their full names
//   - error if either cannot be read
func readSaved(ctx context.Context, client *device.Scanner) ([]catalog.DiscoverySession, []string, error) {
	sessions, err := catalog.ReadDiscoverySessions(ctx, client)
	if err != nil && !errors.Is(err, catalog.ErrIncomplete) {
		return nil, nil, err
	}
	if err != nil {
		// The menu has them all, though only their names.
		if err := toSessions(ctx, client); err != nil {
			return nil, nil, err
		}
		names, err := fullNames(ctx, client)
		if err != nil {
			return nil, nil, fmt.Errorf("reading the discovery sessions: %w", err)
		}
		listed := map[string]bool{newSessionEntry: true}
		for _, s := range sessions {
			listed[s.Name] = true
		}
		for _, name := range names {
			if !listed[name] {
				sessions = append(sessions, catalog.DiscoverySession{Name: name})
			}
		}
	}

	_, empty, err := toRuns(ctx, client)
	if err != nil || empty {
		return sessions, nil, err
	}
	runs, err := fullNames(ctx, client)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the results: %w", err)
	}
	return sessions, runs, nil
}

// renderSaved writes what is stored on the scanner.
//
// Parameters:
//   - app: the application context the output is written through
//   - all: the sessions and runs to write
//
// Returns:
//   - error if the JSON or the table could not be written
func renderSaved(app *appcontext.App, all []saved) error {
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, all)
	}
	if len(all) == 0 {
		app.Notef("The scanner holds no sweeps.\n")
		return nil
	}

	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tLOWER\tUPPER\tRUNS")
	for _, s := range all {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", s.Name, render.Dash(s.Lower), render.Dash(s.Upper),
			render.Dash(strings.Join(s.Runs, ", ")))
	}
	return w.Flush()
}

// runDelete deletes a session and its runs, or one run.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context the scanner and the output are taken from
//   - name: the session or run to delete, spelled as it is listed
//   - yes: whether the user confirmed it
//
// Returns:
//   - error if it was not confirmed, the scanner has nothing by that name, or
//     any of it is still there afterwards
func runDelete(ctx context.Context, app *appcontext.App, name string, yes bool) (err error) {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	defer func() { err = settleUp(ctx, client, err) }()

	sessions, runs, err := readSaved(ctx, client)
	if err != nil {
		return err
	}
	doomed := runsOf(runs, name)
	kind := "discovery run"
	for _, s := range sessions {
		if s.Name == name {
			kind = "discovery session"
		}
	}
	if kind != "discovery session" && len(doomed) == 0 {
		return fmt.Errorf("nothing called %q is on the scanner: run \"radiocli discover list\" for the names", name)
	}
	if !yes {
		what := strings.Join(doomed, ", ")
		if kind == "discovery session" {
			what = "it and its results"
		}
		return fmt.Errorf("deleting the %s %q removes %s from the scanner, and cannot be undone: pass --yes",
			kind, name, what)
	}

	if err := removeRuns(ctx, client, name); err != nil {
		return err
	}
	if kind == "discovery session" {
		if err := removeSession(ctx, client, name); err != nil {
			return err
		}
	}
	return render.Changed(app, render.Mutation{Action: "deleted", Kind: kind, Name: name}, "deleted "+name)
}

// runList reports every session and run stored on the scanner.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context the scanner and the output are taken from
//
// Returns:
//   - error if the scanner cannot be read or returned to scanning, or the report
//     cannot be written
func runList(ctx context.Context, app *appcontext.App) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	sessions, runs, err := readSaved(ctx, client)
	if err := settleUp(ctx, client, err); err != nil {
		return err
	}
	return renderSaved(app, group(sessions, runs))
}

// settleUp returns the scanner to scanning once a command is done with its
// menus, whether or not the command worked or was cancelled.
//
// Parameters:
//   - ctx: context the command was given, which may already be cancelled
//   - client: the scanner to return
//   - cause: why the command failed, nil when it did not
//
// Returns:
//   - cause, or the failure to return the scanner when there was no cause
func settleUp(ctx context.Context, client *device.Scanner, cause error) error {
	ctx, cancel := wrapUp(ctx)
	defer cancel()

	if err := resume(ctx, client); err != nil && cause == nil {
		return err
	}
	return cause
}

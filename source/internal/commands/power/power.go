// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

// Package power implements the "power" command, which holds the one thing the
// tool can do to the scanner's power: turn it off.
//
// There is no way back over the cable. Turning the scanner on takes a press of
// its own button, so "power off" wants --yes the way a delete does, even though
// nothing stored is lost. An agent or a script that runs it by accident has ended
// its own access to the scanner until somebody walks over to it.
package power

import (
	"context"
	"errors"
	"fmt"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the power command, with its off subcommand attached, bound to app.
//
// On its own it prints its help. There is nothing to report: a scanner that can
// answer is on.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that holds the off subcommand
func New(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "power",
		Short: "Turn the scanner off",
		Long: "Power holds the command that turns the scanner off. Run \"radiocli power off\".\n\n" +
			"There is no command to turn it on. A scanner that is off does not answer, so\n" +
			"that takes a press of its power button.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(newOff(app))
	return cmd
}

// newOff returns the "power off" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that turns the scanner off, carrying the --yes flag that has
//     to be passed for it to act
func newOff(app *appcontext.App) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "off --yes",
		Short: "Turn the scanner off",
		Long: "Off turns the scanner off.\n\n" +
			"Nothing in this tool can turn it back on. That takes a press of the power\n" +
			"button on the scanner itself, so --yes is required: without it the command\n" +
			"changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOff(cmd.Context(), app, yes)
		},
	}

	cmd.Flags().BoolVar(&yes, "yes", false, "go ahead and turn it off")
	return cmd
}

// runOff tells the scanner to turn itself off.
//
// A scanner on its way down may not get as far as answering, so silence is
// reported as what it is rather than as a failure. Anything else that goes wrong
// is an error.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - yes: whether turning it off was confirmed
//
// Returns:
//   - error if it was not confirmed, if the scanner cannot be reached or refuses,
//     or if the JSON cannot be written
func runOff(ctx context.Context, app *appcontext.App, yes bool) error {
	if !yes {
		return errors.New("turning the scanner off ends this tool's access to it until somebody " +
			"presses its power button: pass --yes")
	}

	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	r := report{Acknowledged: true}
	if err := client.PowerOff(ctx); err != nil {
		if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("turning the scanner off: %w", err)
		}
		r.Acknowledged = false
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, r)
	}

	if !r.Acknowledged {
		app.Notef("The scanner was told to turn off and did not answer. Check its screen.\n")
		return nil
	}
	app.Notef("The scanner is turning off. Press its power button to turn it on again.\n")
	return nil
}

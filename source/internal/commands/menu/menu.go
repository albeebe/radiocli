// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/2/2026

// Package menu implements the "menu" command, which reports the menu the
// scanner is showing, and its subcommands, which move around inside the menus.
//
// The bare command reads. Opening, leaving, and setting a value all drive the
// scanner's own interface, and opening a menu stops it scanning, so each of
// those is a separate verb rather than a flag.
package menu

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/spf13/cobra"
)

// selectType is what the scanner calls a menu of entries to choose from, as
// opposed to a screen that takes a value.
const selectType = "TypeSelect"

// New returns the menu command, with its subcommands attached, bound to app.
//
// Parameters:
//   - app: the application context the command and its subcommands read the
//     scanner and the output settings from
//
// Returns:
//   - the "menu" command, with its "open", "back", "close" and "set"
//     subcommands attached
func New(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use: "menu",
		// Only looks at what the scanner is doing, so it may run while another
		// command has the radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "Report the menu the scanner is showing",
		Long: "Menu reports the menu the scanner is currently showing, with its entries.\n\n" +
			"Reporting the menu changes nothing. The subcommands do: opening a menu takes\n" +
			"the scanner out of scanning, and most other commands are refused while it is\n" +
			"in one, so remember to close it again.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return show(cmd.Context(), app)
		},
	}

	cmd.AddCommand(newOpen(app), newBack(app), newClose(app), newSet(app))
	return cmd
}

// newBack returns the "menu back" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "back" subcommand
func newBack(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "back",
		Short: "Go up one level within the menus",
		Long: "Back climbs one level within the menus, without leaving them.\n\n" +
			"To leave the menus entirely and return to scanning, use \"radiocli menu close\".",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := app.Device(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.MenuBack(cmd.Context()); err != nil {
				return fmt.Errorf("going back: %w", err)
			}
			return show(cmd.Context(), app)
		},
	}
}

// newClose returns the "menu close" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "close" subcommand
func newClose(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "close",
		Short: "Leave the menus and return to scanning",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := app.Device(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.CloseMenu(cmd.Context()); err != nil {
				return fmt.Errorf("closing the menu: %w", err)
			}
			app.Notef("The scanner has left the menus.\n")
			return nil
		},
	}
}

// newOpen returns the "menu open" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "open" subcommand
func newOpen(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "open <menu> [index]",
		Short: "Open one of the scanner's menus",
		Long: "Open puts the scanner into one of its menus.\n\n" +
			"The index selects which system, department, site, channel, or search bank the\n" +
			"menu opens on, and is ignored by menus that do not need one.\n\n" +
			"This stops the scanner scanning. Most other commands are refused while it is\n" +
			"in a menu, so run \"radiocli menu close\" when finished.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, ok := menus.Lookup(args[0])
			if !ok {
				return fmt.Errorf("no menu is called %q: want %s", args[0], strings.Join(menus.Names(), ", "))
			}

			index := ""
			if len(args) == 2 {
				index = args[1]
			}

			client, err := app.Device(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.OpenMenu(cmd.Context(), id, index); err != nil {
				return fmt.Errorf("opening the %s menu: %w", args[0], err)
			}

			// Report what was landed on, so a menu that opened somewhere
			// unexpected is visible without a second command.
			return show(cmd.Context(), app)
		},
	}
}

// newSet returns the "menu set" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "set" subcommand
func newSet(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "set <value>",
		Short: "Set the value of the menu item the scanner is on",
		Long: "Set answers the screen the scanner is currently on, and accepts the answer.\n\n" +
			"On a screen that takes text or a number, the value is entered as it is given.\n" +
			"On a menu, it chooses an entry, by its index or its name, as turning to the\n" +
			"entry and pressing enter would. A bare number is always an index.\n\n" +
			"Check with \"radiocli menu\" first that the scanner is where you mean.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := app.Device(cmd.Context())
			if err != nil {
				return err
			}
			value, err := resolve(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if err := client.SetMenuValue(cmd.Context(), value); err != nil {
				return fmt.Errorf("setting the menu value to %q: %w", args[0], err)
			}
			return show(cmd.Context(), app)
		},
	}
}

// resolve turns what was typed into what the scanner needs to be sent.
//
// On a menu of entries that is the entry's index, and it matters that a name is
// never sent in its place: the scanner answers OK to a name and chooses the
// first entry. A scanner that says it is not in a menu may be on one of the few
// it will not describe, where an index works and a name cannot be looked up.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, showing the screen to answer
//   - typed: the value as it was given
//
// Returns:
//   - the value to send
//   - error if the screen cannot be read, or is a menu with no such entry
func resolve(ctx context.Context, client *device.Scanner, typed string) (string, error) {
	info, err := client.MenuInfo(ctx)
	if err != nil && !errors.Is(err, device.ErrNotInMenu) {
		return "", fmt.Errorf("reading the menu: %w", err)
	}
	if err == nil && info.Type != selectType {
		return typed, nil
	}

	if _, err := strconv.Atoi(typed); err == nil {
		return typed, nil
	}
	for _, item := range info.Items {
		if strings.EqualFold(strings.TrimSpace(item.Name), strings.TrimSpace(typed)) {
			return item.Index, nil
		}
	}
	return "", fmt.Errorf("no entry called %q is listed here: "+
		"run \"radiocli menu\" for the entries, and choose one by its name or index", typed)
}

// show reads the menu the scanner is on and renders it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context the scanner and the output are taken from
//
// Returns:
//   - error if the scanner cannot be opened, the menu cannot be read, or the
//     result cannot be written
func show(ctx context.Context, app *appcontext.App) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	return menus.Show(ctx, app, client)
}

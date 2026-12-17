// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newStartup returns the "quick-keys startup" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that shows or sets a list's startup keys
func newStartup(app *appcontext.App) *cobra.Command {
	var none bool

	cmd := &cobra.Command{
		Use:   "startup <list> [key]...",
		Short: "Show or set a favorites list's startup keys",
		Long: "Startup shows which startup keys a favorites list is on, and sets them when any\n" +
			"are named.\n\n" +
			"A startup key is a number from 0 to 9 that is held while the scanner is switched\n" +
			"on, to choose which lists it scans. A list can be on several of them, and lists\n" +
			"can share one.\n\n" +
			"Naming keys puts the list on exactly those and takes it off the others. --none\n" +
			"takes it off all of them.\n\n" +
			"The scanner keeps these in its menus and nowhere else, so even showing them\n" +
			"stops it scanning for a moment.",
		Args: cobra.RangeArgs(1, startupKeys+1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if none && len(args) > 1 {
				return errors.New("--none takes the list off every startup key: pass it without naming any")
			}
			var keys []int
			for _, typed := range args[1:] {
				key, err := strconv.Atoi(typed)
				if err != nil || key < 0 || key >= startupKeys {
					return fmt.Errorf("%q is not a startup key: want a number from 0 to %d", typed, startupKeys-1)
				}
				keys = append(keys, key)
			}
			return runStartup(cmd.Context(), app, args[0], keys, none || len(keys) > 0)
		},
	}

	cmd.Flags().BoolVar(&none, "none", false, "take the list off every startup key")
	return cmd
}

// readStartup reads the startup keys off the menu the scanner is on.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, showing a list's startup keys
//
// Returns:
//   - the keys that are on, and none when no key is
//   - error if the menu cannot be read, or does not hold the ten keys
func readStartup(ctx context.Context, client *device.Scanner) ([]int, error) {
	if err := menus.Settle(ctx, client); err != nil {
		return nil, err
	}
	info, err := client.MenuInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the startup keys: %w", err)
	}

	on := []int{}
	if len(info.Items) != startupKeys {
		return nil, fmt.Errorf("the scanner shows %d startup keys, want %d: run \"radiocli scan\", then try again",
			len(info.Items), startupKeys)
	}
	for key, item := range info.Items {
		switch item.Value {
		case startupKeyOn:
			on = append(on, key)
		case startupKeyOff:
		default:
			return nil, fmt.Errorf("the scanner shows startup key %d as %q, want %q or %q",
				key, item.Value, startupKeyOn, startupKeyOff)
		}
	}
	return on, nil
}

// runStartup shows a list's startup keys, changing them first when asked.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - name: the list's name or index
//   - keys: the keys to put it on, ignored unless change is set
//   - change: whether to change them rather than only show them
//
// Returns:
//   - error if the scanner cannot be reached or read, if the list is not found, if
//     the menus cannot be walked, or if the keys are not as asked afterwards
func runStartup(ctx context.Context, app *appcontext.App, name string, keys []int, change bool) error {
	client, s, err := start(ctx, app)
	if err != nil {
		return err
	}
	n, err := s.find(kindList, name)
	if err != nil {
		return err
	}

	on, err := visitStartup(ctx, client, n, keys, change)
	if _, left := menus.Leave(ctx, client); err == nil {
		err = left
	}
	if err != nil {
		return err
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, startup{List: n.name, Index: n.index, StartupKeys: on})
	}
	if len(on) == 0 {
		app.Printf("The %s is on no startup keys.\n", n.label())
		return nil
	}
	names := make([]string, 0, len(on))
	for _, key := range on {
		names = append(names, strconv.Itoa(key))
	}
	app.Printf("The %s is on startup keys: %s\n", n.label(), strings.Join(names, ", "))
	return nil
}

// visitStartup walks to a list's startup keys and reads them, changing them first
// when asked. It leaves the scanner in the menu.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to walk
//   - n: the list
//   - keys: the keys to put it on, ignored unless change is set
//   - change: whether to change them
//
// Returns:
//   - the keys that are on
//   - error if the menus cannot be walked, or the keys are not as asked afterwards
func visitStartup(ctx context.Context, client *device.Scanner, n *node, keys []int, change bool) ([]int, error) {
	if err := open(ctx, client, n); err != nil {
		return nil, err
	}
	if err := menus.Select(ctx, client, setStartupKeys); err != nil {
		return nil, fmt.Errorf("looking for %q: %w", setStartupKeys, err)
	}
	on, err := readStartup(ctx, client)
	if err != nil || !change {
		return on, err
	}

	// Choosing a row flips it, so only the ones that differ are chosen.
	for key := 0; key < startupKeys; key++ {
		if slices.Contains(on, key) == slices.Contains(keys, key) {
			continue
		}
		if err := client.SetMenuValue(ctx, strconv.Itoa(key)); err != nil {
			return nil, fmt.Errorf("changing startup key %d: %w", key, err)
		}
		if err := menus.Settle(ctx, client); err != nil {
			return nil, err
		}
	}

	if on, err = readStartup(ctx, client); err != nil {
		return nil, err
	}
	for key := 0; key < startupKeys; key++ {
		if slices.Contains(on, key) != slices.Contains(keys, key) {
			return nil, fmt.Errorf("startup key %d did not change: run \"radiocli quick-keys startup\" "+
				"to see what the list is on", key)
		}
	}
	return on, nil
}

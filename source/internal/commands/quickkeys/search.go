// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newSearch returns the "quick-keys search" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that shows or sets the search keys
func newSearch(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "search [key] [target]",
		Short: "Show or set what the three search keys start",
		Long: "Search shows what each of the scanner's three search keys starts, or sets one of\n" +
			"them.\n\n" +
			"The key is 1, 2 or 3. The target is a custom search bank, by its number from 0 to\n" +
			"9 or its name, or \"tone-out\", \"close-call\", \"waterfall\", or \"none\" for nothing.\n\n" +
			"The scanner keeps these in its menus and nowhere else, so even showing them\n" +
			"stops it scanning for a moment.",
		Args: cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runSearchShow(cmd.Context(), app, 1, searchKeys)
			}
			key, err := strconv.Atoi(args[0])
			if err != nil || key < 1 || key > searchKeys {
				return fmt.Errorf("%q is not a search key: want a number from 1 to %d", args[0], searchKeys)
			}
			if len(args) == 1 {
				return runSearchShow(cmd.Context(), app, key, key)
			}
			return runSearchSet(cmd.Context(), app, key, args[1])
		},
	}
}

// openSearchKey walks to the list one search key is chosen from.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to walk
//   - key: the search key
//
// Returns:
//   - the menu it arrived on
//   - error if the menus cannot be walked or read
func openSearchKey(ctx context.Context, client *device.Scanner, key int) (device.MenuInfo, error) {
	if err := client.OpenMenu(ctx, device.MenuTop, ""); err != nil {
		return device.MenuInfo{}, fmt.Errorf("opening the main menu: %w", err)
	}
	for _, row := range []string{searchForMenu, setSearchKeys, searchKeyPrefix + strconv.Itoa(key)} {
		if err := menus.Select(ctx, client, row); err != nil {
			return device.MenuInfo{}, fmt.Errorf("looking for %q: %w", row, err)
		}
	}
	if err := menus.Settle(ctx, client); err != nil {
		return device.MenuInfo{}, err
	}
	info, err := client.MenuInfo(ctx)
	if err != nil {
		return device.MenuInfo{}, fmt.Errorf("reading search key %d: %w", key, err)
	}
	return info, nil
}

// pickTarget finds the row of the scanner's list that a typed target means.
//
// Parameters:
//   - info: the list a search key is chosen from
//   - typed: what was typed
//
// Returns:
//   - the row
//   - error if no row matches, saying what there is to choose from
func pickTarget(info device.MenuInfo, typed string) (device.MenuItem, error) {
	want := strings.ToLower(strings.TrimSpace(typed))
	if want == "none" {
		want = nothingAssigned
	}

	var names []string
	for _, item := range info.Items {
		name := strings.ToLower(strings.TrimSpace(item.Name))
		if name == want || name == strings.ReplaceAll(want, "-", " ") {
			return item, nil
		}
		if name != nothingAssigned {
			names = append(names, fmt.Sprintf("%q", item.Name))
		}
	}
	// A number is a bank, unless a bank was given that number for a name.
	if bank, err := strconv.Atoi(want); err == nil && bank >= 0 && bank < searchBanks && bank+1 < len(info.Items) {
		return info.Items[bank+1], nil
	}
	return device.MenuItem{}, fmt.Errorf("a search key cannot start %q: want a bank number from 0 to %d, \"none\", or %s",
		typed, searchBanks-1, strings.Join(names, ", "))
}

// renderSearch reports search keys.
//
// Parameters:
//   - app: application context holding the output format and the stream to write to
//   - keys: the keys to report
//
// Returns:
//   - error if the output cannot be written
func renderSearch(app *appcontext.App, keys []searchKey) error {
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, keys)
	}
	for _, k := range keys {
		app.Printf("search key %d: %s\n", k.Key, render.Dash(k.Target))
	}
	return nil
}

// runSearchSet changes what one search key starts, and confirms it took.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - key: the search key
//   - target: what it should start, as it was typed
//
// Returns:
//   - error if the scanner cannot be reached, if the menus cannot be walked, if the
//     target is not one the scanner offers, or if the key is not on it afterwards
func runSearchSet(ctx context.Context, app *appcontext.App, key int, target string) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	now, want, err := setSearchKey(ctx, client, key, target)
	if _, left := menus.Leave(ctx, client); err == nil {
		err = left
	}
	if err != nil {
		return err
	}
	if now != want {
		return fmt.Errorf("search key %d is still on %q after setting it to %q", key, now, want)
	}
	return renderSearch(app, []searchKey{{Key: key, Target: now}})
}

// runSearchShow reports what a run of search keys start.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - from: the first search key to report
//   - to: the last one
//
// Returns:
//   - error if the scanner cannot be reached, or the menus cannot be walked
func runSearchShow(ctx context.Context, app *appcontext.App, from, to int) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	var keys []searchKey
	for key := from; key <= to && err == nil; key++ {
		var info device.MenuInfo
		if info, err = openSearchKey(ctx, client, key); err == nil {
			keys = append(keys, searchKey{Key: key, Target: targetName(info.Value)})
		}
	}
	if _, left := menus.Leave(ctx, client); err == nil {
		err = left
	}
	if err != nil {
		return err
	}
	return renderSearch(app, keys)
}

// setSearchKey chooses what a search key starts and reads it back. It leaves the
// scanner in the menu.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - key: the search key
//   - target: what it should start, as it was typed
//
// Returns:
//   - now: what it starts afterwards
//   - want: what it was asked to start, as the scanner spells it
//   - err: error if the menus cannot be walked, or the scanner does not offer it
func setSearchKey(ctx context.Context, client *device.Scanner, key int, target string) (now, want string, err error) {
	info, err := openSearchKey(ctx, client, key)
	if err != nil {
		return "", "", err
	}
	row, err := pickTarget(info, target)
	if err != nil {
		return "", "", err
	}
	if err := client.SetMenuValue(ctx, row.Index); err != nil {
		return "", "", fmt.Errorf("choosing %q: %w", row.Name, err)
	}
	if err := menus.Settle(ctx, client); err != nil {
		return "", "", err
	}

	if info, err = openSearchKey(ctx, client, key); err != nil {
		return "", "", err
	}
	return targetName(info.Value), targetName(row.Name), nil
}

// targetName writes what a search key starts the way this tool reports it.
//
// Parameters:
//   - row: the scanner's own row
//
// Returns:
//   - the row as the scanner spells it, or nothing when the key is unassigned
func targetName(row string) string {
	if row = strings.TrimSpace(row); row == nothingAssigned {
		return ""
	}
	return row
}

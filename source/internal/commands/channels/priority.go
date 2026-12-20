// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package channels

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newPriority returns the "channels priority" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output
//     streams and scanner connection from
//
// Returns:
//   - *cobra.Command that reports whether a channel is a priority channel, or
//     changes it when on or off is given
func newPriority(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "priority <department> <channel> [on|off]",
		Short: "Report or set whether a channel is a priority channel",
		Long: "Priority reports whether one channel is marked as a priority channel, and with\n" +
			"on or off changes it.\n\n" +
			"The scanner can break off from what it is doing to check its priority\n" +
			"channels. It only does so while priority scan is switched on, which is a\n" +
			"setting of its own, in the scanner's Priority Scan menu. This command marks\n" +
			"the channel and leaves that setting alone.\n\n" +
			"The department comes first because channel names are not unique: a scanner can\n" +
			"hold several channels called DISPATCH, one per department, and naming the\n" +
			"channel alone would not say which.\n\n" +
			"The channel is read back after a change to confirm it. Both forms stop the\n" +
			"scanner scanning, and return it to scanning when they are done.",
		Args: cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			want := ""
			if len(args) == 3 {
				var err error
				if want, err = parsePriority(args[2]); err != nil {
					return err
				}
			}
			return runPriority(cmd.Context(), app, args[0], args[1], want)
		},
	}
}

// choosePriority picks On or Off on the priority screen and confirms it took.
//
// The row is chosen by its index, because the scanner answers OK to a name and
// takes the first row whatever the name was. Choosing one saves it and returns
// to the channel's menu, so the screen is opened again to read it back.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, already showing the priority screen
//   - info: the priority screen as it was read
//   - want: the row to choose, as the scanner spells it
//
// Returns:
//   - error if the screen has no such row, if the scanner refuses it, or if it
//     does not hold the new setting afterwards
func choosePriority(ctx context.Context, client *device.Scanner, info device.MenuInfo, want string) error {
	index := ""
	for _, item := range info.Items {
		if strings.EqualFold(strings.TrimSpace(item.Name), want) {
			index = item.Index
			break
		}
	}
	if index == "" {
		return fmt.Errorf("the scanner's %q screen has no %q to choose: nothing was changed",
			setPriority, want)
	}

	if err := client.SetMenuValue(ctx, index); err != nil {
		return fmt.Errorf("setting the priority: %w", err)
	}

	after, err := showPriority(ctx, client)
	if err != nil {
		return fmt.Errorf("reading the priority back: %w", err)
	}
	if !strings.EqualFold(after.Value, want) {
		return fmt.Errorf("the scanner accepted the change but still reports the priority as %q", after.Value)
	}
	return nil
}

// parsePriority reads the on or off given on the command line.
//
// Parameters:
//   - arg: the setting as it was typed
//
// Returns:
//   - the setting as the scanner spells it
//   - error if it is neither on nor off
func parsePriority(arg string) (string, error) {
	switch {
	case strings.EqualFold(arg, priorityOn):
		return priorityOn, nil
	case strings.EqualFold(arg, priorityOff):
		return priorityOff, nil
	}
	return "", fmt.Errorf("invalid priority %q: want on or off", arg)
}

// priority reads whether one channel is a priority channel, changing it first
// when asked to.
//
// The protocol's channel lists do not carry this, so the channel's own menu is
// opened by its index. The scanner is left in the menus for the caller to take
// out.
//
// A channel already set as asked is not written to again.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read from or change
//   - index: the index of the channel
//   - want: the setting to give it as the scanner spells it, or empty to only
//     read it
//
// Returns:
//   - true if it is a priority channel, after any change
//   - error if the channel's menu cannot be opened, if the screen cannot be
//     read, or if the change does not take
func priority(ctx context.Context, client *device.Scanner, index, want string) (bool, error) {
	if err := client.OpenMenu(ctx, device.MenuChannel, index); err != nil {
		return false, fmt.Errorf("opening the channel's menu: %w", err)
	}

	info, err := showPriority(ctx, client)
	if err != nil {
		return false, err
	}

	if want == "" || strings.EqualFold(info.Value, want) {
		return strings.EqualFold(info.Value, priorityOn), nil
	}
	if err := choosePriority(ctx, client, info, want); err != nil {
		return false, err
	}
	return want == priorityOn, nil
}

// runPriority reports whether a channel is a priority channel, changing it
// first when asked to.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context, for configuration and output
//   - department: the department holding the channel, by name or by index
//   - name: the channel, by name or by index
//   - want: the setting to give it as the scanner spells it, or empty to only
//     read it
//
// Returns:
//   - error if the scanner cannot be reached, if the department or the channel
//     is not found, if the setting cannot be read or changed, if the scanner
//     cannot be taken out of the menus, or if the output cannot be written
func runPriority(ctx context.Context, app *appcontext.App, department, name, want string) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	// Both are looked up before a menu is opened, so a name the scanner does
	// not have is reported without interrupting it.
	d, _, err := catalog.FindDepartment(ctx, client, department)
	if err != nil {
		return err
	}
	c, err := catalog.FindChannel(ctx, client, d.Index, name)
	if err != nil {
		return err
	}

	on, err := priority(ctx, client, c.Index, want)
	if _, left := menus.Leave(ctx, client); err == nil {
		err = left
	}
	if err != nil {
		return err
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, priorityReport{Name: c.Name, Index: c.Index, In: d.Name, Priority: on})
	}

	word := priorityOff
	if on {
		word = priorityOn
	}
	app.Printf("priority: %s\n", strings.ToLower(word))
	return nil
}

// showPriority opens the priority screen from a channel's menu and reads it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, already showing a channel's menu
//
// Returns:
//   - device.MenuInfo holding the screen, with On or Off as its value
//   - error if the screen cannot be reached or read, or if what opened does not
//     say whether the channel is a priority channel
func showPriority(ctx context.Context, client *device.Scanner) (device.MenuInfo, error) {
	if err := menus.Select(ctx, client, setPriority); err != nil {
		return device.MenuInfo{}, fmt.Errorf("looking for %q on the channel's menu: %w", setPriority, err)
	}
	if err := menus.Settle(ctx, client); err != nil {
		return device.MenuInfo{}, err
	}

	info, err := client.MenuInfo(ctx)
	if err != nil {
		return device.MenuInfo{}, fmt.Errorf("reading the %q screen: %w", setPriority, err)
	}

	// Anything else read as off would be a wrong answer rather than a missing
	// one, and choosing a row on some other screen would change the wrong thing.
	if !strings.EqualFold(strings.TrimSpace(info.Title), setPriority) {
		return device.MenuInfo{}, fmt.Errorf("the scanner opened %q instead of %q", info.Title, setPriority)
	}
	info.Value = strings.TrimSpace(info.Value)
	if _, err := parsePriority(info.Value); err != nil {
		return device.MenuInfo{}, errors.New("the scanner did not say whether this is a priority channel")
	}
	return info, nil
}

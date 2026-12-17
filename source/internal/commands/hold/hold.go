// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

// Package hold implements the "hold" command, which keeps the scanner on one
// stored channel, department or system, and steps from there.
//
// Two things about the scanner shape it. Its hold is a toggle, so asking twice
// lets go. And it answers OK to an index nothing is stored under, then holds
// something else. So anything already held is released first, the entry is looked
// up before it is sent, and what the scanner says it is holding afterwards is what
// gets reported.
//
// Holding a channel and holding anything larger are different states. A held
// channel stops the scan. A held system or department confines it: the scanner
// goes on scanning inside, and its mode goes on saying "Scan Mode".
package hold

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the hold command, with its channel, department, system, next and
// previous subcommands attached, bound to app.
//
// Parameters:
//   - app: application context the command reads its settings, output streams and
//     scanner connection from
//
// Returns:
//   - *cobra.Command that reports what the scanner is held on
func New(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use: "hold",
		// Only looks at what the scanner is doing, so it may run while another
		// command has the radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "Report what the scanner is held on",
		Long: "Hold reports whether the scanner is being kept on one channel, department or\n" +
			"system, and which.\n\n" +
			"Use its subcommands to hold something from your favorites lists, and to step\n" +
			"from a held channel to the ones around it. Run \"radiocli scan\" to let go. To\n" +
			"hold a frequency that is not stored, use \"radiocli tune\".\n\n" +
			"Reporting changes nothing and does not stop the scanner scanning.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd.Context(), app)
		},
	}

	cmd.AddCommand(newChannel(app), newDepartment(app), newSystem(app), newNext(app), newPrevious(app))
	return cmd
}

// newChannel returns the "hold channel" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that holds one channel
func newChannel(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "channel <department> <channel>",
		Short: "Stay on one channel",
		Long: "Channel stops the scan and keeps the scanner on one stored channel.\n\n" +
			"The department comes first because channel names are not unique: a scanner can\n" +
			"hold several channels called DISPATCH, one per department, and naming the\n" +
			"channel alone would not say which.\n\n" +
			"Anything already held is released first. Run \"radiocli hold next\" to step to\n" +
			"the channel after it, and \"radiocli scan\" to go back to scanning.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChannel(cmd.Context(), app, args[0], args[1])
		},
	}
}

// newDepartment returns the "hold department" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that confines the scan to one department
func newDepartment(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "department <department>",
		Short: "Scan only one department",
		Long: "Department keeps the scanner inside one department. It goes on scanning, but\n" +
			"only the channels in there.\n\n" +
			"Anything already held is released first. Run \"radiocli scan\" to go back to\n" +
			"scanning everything.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDepartment(cmd.Context(), app, args[0])
		},
	}
}

// newNext returns the "hold next" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that steps forward from the held channel
func newNext(app *appcontext.App) *cobra.Command {
	return newStep(app, "next", "Step forward from the held channel",
		"Next moves a scanner that is holding a channel to the one after it, and holds\n"+
			"that instead. After the last channel it goes round to the first.",
		(*device.Scanner).Next)
}

// newPrevious returns the "hold previous" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that steps back from the held channel
func newPrevious(app *appcontext.App) *cobra.Command {
	return newStep(app, "previous", "Step back from the held channel",
		"Previous moves a scanner that is holding a channel to the one before it, and\n"+
			"holds that instead. Before the first channel it goes round to the last.",
		(*device.Scanner).Previous)
}

// newStep builds "hold next" and "hold previous", which differ in direction alone.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//   - name: what the subcommand is called
//   - short: the one line description
//   - long: what the subcommand does, before the part they share
//   - move: the step to take
//
// Returns:
//   - *cobra.Command carrying the --count flag
func newStep(app *appcontext.App, name, short, long string, move mover) *cobra.Command {
	var count int

	cmd := &cobra.Command{
		Use:   name + " [channel|department|system]",
		Short: short,
		Long: long + "\n\n" +
			"Give department or system to move by that much instead, which holds a channel\n" +
			"in the one it lands in.\n\n" +
			"The scanner has to be holding a channel already. Run \"radiocli hold channel\"\n" +
			"first. Channels that are being avoided are stepped onto like any other.",
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		ValidArgs: levels,
		RunE: func(cmd *cobra.Command, args []string) error {
			level := levelChannel
			if len(args) == 1 {
				level = args[0]
			}
			return runStep(cmd.Context(), app, level, count, move)
		},
	}

	cmd.Flags().IntVar(&count, "count", defaultCount, "how many to move by, from 1 to 8")
	return cmd
}

// newSystem returns the "hold system" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that confines the scan to one system
func newSystem(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "system <system>",
		Short: "Scan only one system",
		Long: "System keeps the scanner inside one system. It goes on scanning, but only the\n" +
			"channels in there.\n\n" +
			"Anything already held is released first. Run \"radiocli scan\" to go back to\n" +
			"scanning everything.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSystem(cmd.Context(), app, args[0])
		},
	}
}

// apply holds one entry and waits for the scanner to say it is holding it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the output format and the streams
//   - client: the scanner to hold
//   - t: the entry to hold
//   - what: the entry as a phrase, for the messages
//   - held: reports whether a reading shows the entry held
//
// Returns:
//   - error if the scanner cannot be returned to scanning first, refuses the
//     hold, or ends up on something else
func apply(ctx context.Context, app *appcontext.App, client *device.Scanner, t device.Target, what string,
	held func(device.ScannerInfo) bool) error {

	if err := menus.Scanning(ctx, client); err != nil {
		return err
	}
	if err := client.Hold(ctx, t); err != nil {
		return fmt.Errorf("holding %s: %w", what, err)
	}

	info, ok, err := wait(ctx, client, held)
	if err != nil {
		return err
	}
	if !ok {
		// The scanner is on something nobody asked for, so it is put back rather
		// than left there with an error on the screen.
		if err := menus.Scanning(ctx, client); err != nil {
			return fmt.Errorf("the scanner did not hold %s, and would not return to scanning: %w", what, err)
		}
		return fmt.Errorf("the scanner did not hold %s, and has been returned to scanning: "+
			"check that its favorites list is being scanned, with \"radiocli favorites\"", what)
	}
	return show(app, describe(info))
}

// describe turns what the scanner says it is doing into the report.
//
// Parameters:
//   - info: what the scanner says it is doing
//
// Returns:
//   - the report, naming the narrowest thing that is held
func describe(info device.ScannerInfo) report {
	r := report{Held: levelNone, Mode: strings.TrimSpace(info.Mode)}
	at := where(info)

	switch {
	case info.Holding() && at.channel.Held == heldOn:
		r.Held = levelChannel
		r.System, r.Department, r.Channel = at.system.Name, at.department.Name, at.channel.Name
		r.Receives = at.address
	case info.Holding():
		r.Held = levelOther
	case at.department.Held == heldOn:
		r.Held = levelDepartment
		r.System, r.Department = at.system.Name, at.department.Name
	case at.system.Held == heldOn:
		r.Held = levelSystem
		r.System = at.system.Name
	}
	return r
}

// runChannel holds one channel.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - department: the name or index of the department that holds the channel
//   - channel: the channel's name or index
//
// Returns:
//   - error if the scanner cannot be reached, if the channel is not found, or if
//     the scanner does not end up holding it
func runChannel(ctx context.Context, app *appcontext.App, department, channel string) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	d, _, err := catalog.FindDepartment(ctx, client, department)
	if err != nil {
		return err
	}
	c, err := catalog.FindChannel(ctx, client, d.Index, channel)
	if err != nil {
		return err
	}

	target := device.ConventionalChannel(c.Index)
	if c.Talkgroup != "" {
		target = device.TalkgroupChannel(c.Index)
	}
	return apply(ctx, app, client, target, fmt.Sprintf("channel %q", c.Name), func(i device.ScannerInfo) bool {
		at := where(i).channel
		return i.Holding() && at.Held == heldOn && at.Index == c.Index
	})
}

// runDepartment confines the scan to one department.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - want: the department's name or index
//
// Returns:
//   - error if the scanner cannot be reached, if the department is not found, or
//     if the scanner does not end up holding it
func runDepartment(ctx context.Context, app *appcontext.App, want string) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	d, s, err := catalog.FindDepartment(ctx, client, want)
	if err != nil {
		return err
	}
	return apply(ctx, app, client, device.Department(d.Index, s.Index), fmt.Sprintf("department %q", d.Name),
		func(i device.ScannerInfo) bool {
			return i.Department.Held == heldOn && i.Department.Index == d.Index
		})
}

// runGet reports what the scanner is held on.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//
// Returns:
//   - error if the scanner cannot be reached or read, or if the JSON cannot be
//     written
func runGet(ctx context.Context, app *appcontext.App) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	info, err := client.ScannerInfo(ctx)
	if err != nil {
		return fmt.Errorf("asking the scanner what it is doing: %w", err)
	}
	return show(app, describe(info))
}

// runStep moves from the held channel to another and holds that.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - level: what to move by, one of levels
//   - count: how many to move by
//   - move: the step to take
//
// Returns:
//   - error if the scanner cannot be reached, is not holding a channel, refuses
//     the step, or stays where it was
func runStep(ctx context.Context, app *appcontext.App, level string, count int, move mover) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	info, err := client.ScannerInfo(ctx)
	if err != nil {
		return fmt.Errorf("asking the scanner what it is doing: %w", err)
	}
	if describe(info).Held != levelChannel {
		return errors.New("the scanner is not holding a channel, so there is nothing to step from: " +
			"run \"radiocli hold channel <department> <channel>\" first")
	}

	from := where(info)
	var target device.Target
	switch level {
	case levelSystem:
		target = device.System(from.system.Index)
	case levelDepartment:
		target = device.Department(from.department.Index, from.system.Index)
	default:
		target = device.ConventionalChannel(from.channel.Index)
		if from.trunked {
			target = device.TalkgroupChannel(from.channel.Index)
		}
	}

	if err := move(client, ctx, target, count); err != nil {
		return fmt.Errorf("stepping by %s: %w", level, err)
	}

	info, ok, err := wait(ctx, client, func(i device.ScannerInfo) bool {
		at := where(i).channel
		return i.Holding() && at.Held == heldOn && at.Index != from.channel.Index
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the scanner is still on %q: there may be no other %s to step to",
			from.channel.Name, level)
	}
	return show(app, describe(info))
}

// runSystem confines the scan to one system.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - want: the system's name or index
//
// Returns:
//   - error if the scanner cannot be reached, if the system is not found, or if
//     the scanner does not end up holding it
func runSystem(ctx context.Context, app *appcontext.App, want string) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	s, err := catalog.FindSystem(ctx, client, want)
	if err != nil {
		return err
	}
	return apply(ctx, app, client, device.System(s.Index), fmt.Sprintf("system %q", s.Name),
		func(i device.ScannerInfo) bool {
			return i.System.Held == heldOn && i.System.Index == s.Index
		})
}

// show writes the report in whichever format was asked for.
//
// Parameters:
//   - app: application context holding the output format and the streams
//   - r: what to report
//
// Returns:
//   - error if the JSON cannot be written
func show(app *appcontext.App, r report) error {
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, r)
	}

	switch r.Held {
	case levelNone:
		app.Notef("The scanner is not holding anything.\n")
		return nil
	case levelOther:
		app.Printf("holding:    %s\n", r.Mode)
		return nil
	}

	app.Printf("holding:    %s\n", r.Held)
	app.Printf("system:     %s\n", render.Dash(r.System))
	if r.Held == levelSystem {
		return nil
	}
	app.Printf("department: %s\n", render.Dash(r.Department))
	if r.Held == levelDepartment {
		return nil
	}
	app.Printf("channel:    %s\n", render.Dash(r.Channel))
	app.Printf("receives:   %s\n", render.Dash(r.Receives))
	return nil
}

// wait reads what the scanner is doing until it is what was asked for.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to ask
//   - done: reports whether a reading is the one being waited for
//
// Returns:
//   - the reading that satisfied done, or the last one
//   - true if done was satisfied before the polls ran out
//   - error if the scanner cannot be asked, or if the context ends
func wait(ctx context.Context, client *device.Scanner, done func(device.ScannerInfo) bool) (device.ScannerInfo, bool, error) {
	var info device.ScannerInfo
	for poll := 0; poll < settlePolls; poll++ {
		var err error
		if info, err = client.ScannerInfo(ctx); err != nil {
			return info, false, fmt.Errorf("asking the scanner what it is holding: %w", err)
		}
		if done(info) {
			return info, true, nil
		}

		select {
		case <-ctx.Done():
			return info, false, ctx.Err()
		case <-time.After(settleGap):
		}
	}
	return info, false, nil
}

// where reads the scanner's position out of its report, taking the channel from
// whichever of the two elements carries one.
//
// Parameters:
//   - info: what the scanner says it is doing
//
// Returns:
//   - the system, department and channel it is on, each empty when it named none
func where(info device.ScannerInfo) position {
	at := position{
		system:     info.System,
		department: info.Department,
		channel: device.Named{
			Name: info.Frequency.Name, Index: info.Frequency.Index, Held: info.Frequency.Held,
		},
		address: info.Frequency.Frequency,
	}
	if info.Talkgroup.Index != "" {
		at.trunked = true
		at.channel = device.Named{
			Name: info.Talkgroup.Name, Index: info.Talkgroup.Index, Held: info.Talkgroup.Held,
		}
		at.address = info.Talkgroup.ID
	}
	return at
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package clock

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newZone returns the "clock zone" subcommand, with its set subcommand
// attached.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output
//     streams and scanner connection from
//
// Returns:
//   - *cobra.Command that reports the scanner's time zone when it runs,
//     carrying the set subcommand that changes it
func newZone(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "zone",
		Short: "Report the scanner's time zone",
		Long: "Zone reports the time zone the scanner is set to, whether it is adding an hour\n" +
			"for daylight saving, and the offset from UTC the two come to. A scanner with\n" +
			"its GPS on works out its time from that offset, so a wrong one puts its clock\n" +
			"out again however often the time is corrected.\n\n" +
			"The setting is not in the scanner's remote protocol. It lives in a menu, so\n" +
			"even this reading walks into Settings and back out, which stops the scan for\n" +
			"a moment and releases anything the scanner was holding.\n\n" +
			"Run \"radiocli clock sync\" to match this computer, or \"radiocli clock zone set\"\n" +
			"to choose a time zone yourself.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runZone(cmd.Context(), app)
		},
	}

	cmd.AddCommand(newZoneSet(app))
	return cmd
}

// newZoneSet returns the "clock zone set" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output
//     streams and scanner connection from
//
// Returns:
//   - *cobra.Command that changes the scanner's time zone to the one it is
//     given
func newZoneSet(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set <offset>",
		Short: "Set the scanner's time zone",
		Long: "Set changes the time zone the scanner is set to, written as an offset from UTC\n" +
			"such as \"UTC-5\" or \"UTC+5:30\". The scanner takes every half hour from UTC-14\n" +
			"to UTC+14.\n\n" +
			"Give the offset without daylight saving, because the scanner adds that hour\n" +
			"itself when its daylight saving flag is on. The flag is left as it is.\n\n" +
			"This walks the scanner's menus, which stops the scan for a moment and releases\n" +
			"anything the scanner was holding. To set the time zone, daylight saving and the\n" +
			"time together from this computer, use \"radiocli clock sync\".",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Parsed before the scanner is opened, so a typo costs nothing.
			zone, err := parseOffset(args[0])
			if err != nil {
				return err
			}
			return runZoneSet(cmd.Context(), app, zone)
		},
	}

	// "-5" is the natural thing to type and reads as a flag, so the refusal has
	// to say how to write it instead.
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return fmt.Errorf("%w\nWrite a time zone behind UTC as \"UTC-5\" rather than \"-5\"", err)
	})
	return cmd
}

// changeZone chooses a time zone on the scanner and confirms it took.
//
// The scanner is left scanning.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - client: the scanner to change
//   - zone: the offset to choose, which settable has to accept
//
// Returns:
//   - error if the setting cannot be reached or chosen, the menus cannot be
//     left, or the scanner is on another time zone afterwards
func changeZone(ctx context.Context, client *device.Scanner, zone time.Duration) error {
	if err := toZone(ctx, client); err != nil {
		return err
	}
	if err := menus.Select(ctx, client, zoneEntry(zone)); err != nil {
		return fmt.Errorf("choosing the time zone: %w\n"+
			"Run \"radiocli scan\" to return the scanner to scanning", err)
	}
	if _, err := menus.Leave(ctx, client); err != nil {
		return err
	}

	// Read back rather than trust the press. Choosing a value closes the list,
	// so this walks in again to look.
	got, err := readZone(ctx, client)
	if err != nil {
		return err
	}
	if got != zone {
		return fmt.Errorf("the scanner's time zone is still %s after setting it to %s",
			utc(got), utc(zone))
	}
	return nil
}

// effective adds the daylight saving hour to a time zone, which is the sum a
// scanner following its GPS keeps time by.
//
// Parameters:
//   - zone: the scanner's time zone setting
//   - dst: whether the scanner is applying daylight saving
//
// Returns:
//   - time.Duration holding the offset from UTC the two come to
func effective(zone time.Duration, dst bool) time.Duration {
	if dst {
		return zone + time.Hour
	}
	return zone
}

// formatOffset writes an offset from UTC the way ISO 8601 does.
//
// Parameters:
//   - d: the offset from UTC
//
// Returns:
//   - string such as "-05:00"
func formatOffset(d time.Duration) string {
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	return fmt.Sprintf("%s%02d:%02d", sign, int(d.Hours()), int(d.Minutes())%60)
}

// localZone splits the offset a time is at into the two settings the scanner
// keeps it as: a time zone, and whether an hour is added for daylight saving.
//
// Standard time is found by comparing January with July rather than by asking
// whether daylight saving is in force, because a few zones define their winter
// time as the adjusted one. A zone that moves its clocks by anything other than
// an hour cannot be expressed with the scanner's flag, so its whole offset is
// given as the time zone.
//
// Parameters:
//   - t: the moment to look at, in the zone to describe
//
// Returns:
//   - time.Duration holding the offset from UTC without daylight saving
//   - true if an hour of daylight saving is in force at t
func localZone(t time.Time) (time.Duration, bool) {
	total := offsetAt(t)
	standard := min(
		offsetAt(time.Date(t.Year(), time.January, 1, 12, 0, 0, 0, t.Location())),
		offsetAt(time.Date(t.Year(), time.July, 1, 12, 0, 0, 0, t.Location())),
	)

	if total-standard == time.Hour {
		return standard, true
	}
	return total, false
}

// matchZone changes the time zone only when the scanner is on another one,
// since choosing the value it already has costs two more walks through the
// menus.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - client: the scanner to read and change
//   - zone: the offset the scanner should end up on
//
// Returns:
//   - time.Duration holding the offset the scanner was on before
//   - error if the setting cannot be read or changed
func matchZone(ctx context.Context, client *device.Scanner, zone time.Duration) (time.Duration, error) {
	was, err := readZone(ctx, client)
	if err != nil || was == zone {
		return was, err
	}
	return was, changeZone(ctx, client, zone)
}

// offsetAt reads how far from UTC a time is in its own zone.
//
// Parameters:
//   - t: the time to look at
//
// Returns:
//   - time.Duration holding the offset from UTC, daylight saving included
func offsetAt(t time.Time) time.Duration {
	_, seconds := t.Zone()
	return time.Duration(seconds) * time.Second
}

// parseEntry reads the scanner's own wording for a time zone.
//
// Parameters:
//   - entry: the row as the scanner draws it, such as "- 5.0 H"
//
// Returns:
//   - time.Duration holding the offset from UTC
//   - error if the row is not worded as a time zone
func parseEntry(entry string) (time.Duration, error) {
	digits := strings.TrimSuffix(strings.ReplaceAll(entry, " ", ""), "H")
	hours, err := strconv.ParseFloat(digits, 64)
	if err != nil {
		return 0, fmt.Errorf("the scanner's time zone shows %q, which is not an offset in hours", entry)
	}
	return time.Duration(hours * float64(time.Hour)), nil
}

// parseOffset reads a time zone as the user wrote it.
//
// Parameters:
//   - arg: the offset as it was typed, such as "UTC-5"
//
// Returns:
//   - time.Duration holding the offset from UTC
//   - error if it is not an offset, or is one the scanner has no setting for
func parseOffset(arg string) (time.Duration, error) {
	parts := offsetPattern.FindStringSubmatch(strings.TrimSpace(arg))
	if parts == nil {
		return 0, fmt.Errorf("invalid time zone %q: want an offset from UTC such as "+
			"\"UTC-5\" or \"UTC+5:30\"", arg)
	}

	// The pattern only lets digits through, and an empty group means zero.
	hours, _ := strconv.Atoi(parts[2])
	minutes, _ := strconv.Atoi(parts[3])
	zone := time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	if parts[1] == "-" {
		zone = -zone
	}

	if !settable(zone) {
		return 0, fmt.Errorf("the scanner has no setting for %s: it takes every half hour "+
			"from UTC-14:00 to UTC+14:00", utc(zone))
	}
	return zone, nil
}

// readZone reads the scanner's time zone and returns it to scanning.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - client: the scanner to read
//
// Returns:
//   - time.Duration holding the offset from UTC, without daylight saving
//   - error if the setting cannot be reached, read or understood, or the menus
//     cannot be left
func readZone(ctx context.Context, client *device.Scanner) (time.Duration, error) {
	if err := toZone(ctx, client); err != nil {
		return 0, err
	}

	// The list opens with the current value highlighted, which is the whole of
	// how the scanner reports it.
	shown, err := menus.Highlighted(ctx, client)
	if err != nil {
		return 0, fmt.Errorf("reading the time zone: %w", err)
	}

	// Left without pressing anything, so reading the setting cannot change it.
	if _, err := menus.Leave(ctx, client); err != nil {
		return 0, err
	}
	return parseEntry(shown)
}

// renderZone writes the time zone, and says so when it does not come to the
// offset this computer is at.
//
// Parameters:
//   - app: application context holding the output format and the streams to
//     write to
//   - zone: the scanner's time zone setting
//   - dst: whether the scanner is applying daylight saving
//
// Returns:
//   - error if the JSON cannot be written
func renderZone(app *appcontext.App, zone time.Duration, dst bool) error {
	total := effective(zone, dst)

	if app.Config.Output == appcontext.OutputJSON {
		if err := render.JSON(app.Stdout, zoneReport{
			Zone:           formatOffset(zone),
			DaylightSaving: dst,
			Offset:         formatOffset(total),
		}); err != nil {
			return err
		}
	} else {
		app.Printf("zone:     %s\n", utc(zone))
		app.Printf("daylight: %s\n", render.YesNo(dst))
		app.Printf("offset:   %s\n", utc(total))
	}

	if here := offsetAt(now()); here != total {
		app.Notef("\nThe scanner's settings come to %s, and this computer is at %s.\n"+
			"With its GPS on, the scanner's clock will be out by the difference.\n"+
			"Run \"radiocli clock sync\" to match this computer.\n", utc(total), utc(here))
	}
	return nil
}

// reportZone reads the daylight saving flag and renders it with the time zone.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - app: application context holding the output format and the streams to
//     write to
//   - client: the scanner to read
//   - zone: the time zone the scanner is set to
//
// Returns:
//   - error if the clock cannot be read or the JSON cannot be written
func reportZone(ctx context.Context, app *appcontext.App, client *device.Scanner, zone time.Duration) error {
	c, err := client.Clock(ctx)
	if err != nil {
		return fmt.Errorf("reading the clock: %w", err)
	}
	return renderZone(app, zone, c.DaylightSaving)
}

// runZone reads the time zone and renders it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - app: application context holding the scanner connection, the output
//     format and the streams to write to
//
// Returns:
//   - error if the scanner cannot be reached, the setting or the clock cannot
//     be read, or the JSON cannot be written
func runZone(ctx context.Context, app *appcontext.App) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	zone, err := readZone(ctx, client)
	if err != nil {
		return err
	}
	return reportZone(ctx, app, client, zone)
}

// runZoneSet changes the time zone and reports what the scanner holds
// afterwards.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - app: application context holding the scanner connection, the output
//     format and the streams to write to
//   - zone: the offset to choose
//
// Returns:
//   - error if the scanner cannot be reached, the setting cannot be read or
//     changed, or the JSON cannot be written
func runZoneSet(ctx context.Context, app *appcontext.App, zone time.Duration) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	if _, err := matchZone(ctx, client, zone); err != nil {
		return err
	}
	return reportZone(ctx, app, client, zone)
}

// settable reports whether the scanner's list of time zones holds an offset.
//
// Parameters:
//   - zone: the offset from UTC
//
// Returns:
//   - true if it is a whole number of half hours within fourteen hours of UTC
func settable(zone time.Duration) bool {
	return zone.Abs() <= maxZone && zone%zoneStep == 0
}

// toZone puts the scanner on its list of time zones.
//
// Parameters:
//   - ctx: context for cancellation and timeouts while talking to the scanner
//   - client: the scanner to walk through the menus
//
// Returns:
//   - error if the settings menu cannot be opened, or a step of the walk cannot
//     be found
func toZone(ctx context.Context, client *device.Scanner) error {
	if err := client.OpenMenu(ctx, device.MenuSettings, ""); err != nil {
		return fmt.Errorf("opening the settings menu: %w", err)
	}
	for _, entry := range []string{clockEntry, zoneSetting} {
		if err := menus.Select(ctx, client, entry); err != nil {
			return fmt.Errorf("looking for %q: %w\n"+
				"Run \"radiocli scan\" to return the scanner to scanning", entry, err)
		}
	}
	return nil
}

// utc writes an offset the way a person names a time zone by it.
//
// Parameters:
//   - d: the offset from UTC
//
// Returns:
//   - string such as "UTC-05:00"
func utc(d time.Duration) string {
	return "UTC" + formatOffset(d)
}

// zoneEntry writes an offset the way the scanner's own list does, which pads a
// single digit with a space and gives zero no sign.
//
// Parameters:
//   - zone: the offset from UTC
//
// Returns:
//   - string such as "- 5.0 H"
func zoneEntry(zone time.Duration) string {
	if zone == 0 {
		return "0.0 H"
	}
	sign := "+"
	if zone < 0 {
		sign = "-"
	}
	return fmt.Sprintf("%s%4.1f H", sign, zone.Abs().Hours())
}

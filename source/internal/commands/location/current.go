// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package location

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newCurrent returns the "location current" subcommand.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "location current" subcommand, carrying its --timeout flag
func newCurrent(app *appcontext.App) *cobra.Command {
	var timeout time.Duration

	cmd := &cobra.Command{
		Use:   "current",
		Short: "Find where the scanner is now, using its GPS",
		Long: "Current asks the scanner's GPS where it is and reports the answer. It only ever\n" +
			"reports a position the GPS has found: if there is none in time, it fails rather\n" +
			"than giving the position the scanner was set to.\n\n" +
			"If the GPS is off it is switched on for this, then switched off again and the\n" +
			"position the scanner was using is put back, so what it scans does not change.\n\n" +
			"A GPS that was already on usually answers within seconds. One that was off can\n" +
			"take several minutes, and longer indoors. The scanner sits in its GPS menu and\n" +
			"does not scan until this finishes, and anything it was holding is released.\n\n" +
			"To leave the GPS on so later answers are quick, run \"radiocli location gps\".",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCurrent(cmd.Context(), app, timeout)
		},
	}

	cmd.Flags().DurationVar(&timeout, "timeout", defaultTimeout,
		"how long to wait for the GPS to find its position, such as 90s or 5m")
	return cmd
}

// awaitFix watches the scanner's GPS screen until it shows a position, and
// takes the scanner back out of the menus.
//
// The screen is the only thing that says whether a position came from the
// receiver. The protocol reports the position the scanner is using, which looks
// the same whether the receiver found it or somebody typed it, and it refuses
// to answer while the menus are open. So the position is read off the screen.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context holding the stream notes are written to
//   - client: the scanner to watch, with its GPS switched on
//   - timeout: how long to watch for, where zero looks once
//
// Returns:
//   - the position the receiver found
//   - error wrapping errNoFix if there was none in time, or another error if
//     the screen cannot be reached or read, or the menus cannot be left
func awaitFix(ctx context.Context, app *appcontext.App, client *device.Scanner, timeout time.Duration) (fix, error) {
	if err := toGPSEntry(ctx, client, gpsInformation); err != nil {
		return fix{}, err
	}

	found, err := watchFix(ctx, app, client, timeout)

	// Left even when the wait was interrupted, so that stopping this does not
	// leave the scanner silent in a menu.
	if left := leaveFix(context.WithoutCancel(ctx), client); left != nil {
		return fix{}, errors.Join(err, left)
	}
	return found, err
}

// checkTimeout refuses a wait that could never succeed.
//
// Parameters:
//   - timeout: how long was asked for
//
// Returns:
//   - error if it is not longer than nothing
func checkTimeout(timeout time.Duration) error {
	if timeout <= 0 {
		return fmt.Errorf("--timeout is %s: want longer than zero, such as 90s or 5m", timeout)
	}
	return nil
}

// find waits for the receiver, switching the GPS on for it when it was off and
// putting the scanner back afterwards whether or not there was an answer.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context holding the stream notes are written to
//   - client: the scanner to ask
//   - timeout: how long to wait for the receiver
//   - on: whether the GPS is already on, and so is to be left on
//   - before: the position and range to put back when it was off
//
// Returns:
//   - the position the receiver found
//   - error if the GPS cannot be switched on, found nothing, or the scanner
//     could not be put back
func find(ctx context.Context, app *appcontext.App, client *device.Scanner, timeout time.Duration, on bool, before report) (found fix, err error) {
	if !on {
		// Put back even when this is interrupted, which is why it does not
		// stop with ctx.
		defer func() {
			if back := restore(context.WithoutCancel(ctx), client, before); back != nil {
				err = errors.Join(err, fmt.Errorf("the scanner was not put back to %.6f, %.6f with its GPS off: %w",
					before.Latitude, before.Longitude, back))
			}
		}()

		if err := setGPS(ctx, client, gpsEnable); err != nil {
			return fix{}, err
		}
	}
	return awaitFix(ctx, app, client, timeout)
}

// leaveFix takes the scanner off its GPS screen and back to scanning.
//
// The scanner says it is in no menu while that screen is up, so leaving the
// menus from there presses nothing and reports success with the scanner still
// on it. Going back one level first lands on the GPS menu, which it does own up
// to. The screen is checked because the press is acted on a moment after it is
// acknowledged.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to take back to scanning
//
// Returns:
//   - error if a key cannot be pressed, the screen cannot be read or will not
//     go away, or the menus cannot be left
func leaveFix(ctx context.Context, client *device.Scanner) error {
	if err := client.PressKey(ctx, device.KeyMenu, device.KeyPress); err != nil {
		return fmt.Errorf("leaving the GPS screen: %w", err)
	}

	for range settleAttempts {
		shown, err := screenText(ctx, client)
		if err != nil {
			return fmt.Errorf("leaving the GPS screen: %w", err)
		}
		// Compared as the title, since the menu behind it has an entry whose
		// name ends the same way.
		if !strings.HasPrefix(strings.TrimSpace(shown), gpsScreen) {
			_, err := menus.Leave(ctx, client)
			return err
		}
	}
	return fmt.Errorf("the scanner is still on its GPS screen\n" +
		"Run \"radiocli menu close\" to return it to scanning")
}

// parseDegrees reads one half of a position off the scanner's GPS screen.
//
// The scanner draws degrees, minutes and seconds or decimal degrees, depending
// on its Location Format setting, and its degree sign is a control byte rather
// than a character. So the numbers are what is read, however many there are,
// each worth a sixtieth of the one before.
//
// Parameters:
//   - text: what follows the label, such as "42\x0553'12.20   N"
//
// Returns:
//   - the angle in degrees, negative south and west
//   - whether there was a number to read
func parseDegrees(text string) (float64, bool) {
	numbers := numberPattern.FindAllString(text, 3)

	degrees, unit := 0.0, 1.0
	for _, number := range numbers {
		// The pattern only matches what this accepts.
		value, _ := strconv.ParseFloat(number, 64)
		degrees += value / unit
		unit *= 60
	}

	// Six places is what the scanner reports a position to everywhere else, and
	// a hundredth of a second of arc is coarser than that.
	degrees = math.Round(degrees*1e6) / 1e6
	if strings.ContainsAny(text, "SW-") {
		degrees = -degrees
	}
	return degrees, len(numbers) > 0
}

// parseFix reads the scanner's GPS screen.
//
// Parameters:
//   - screen: the screen's lines
//
// Returns:
//   - the position on it
//   - whether the receiver has found one, which takes both halves of it as well
//     as the status, so a screen caught part way through a redraw does not count
func parseFix(screen string) (fix, bool) {
	var found fix
	var valid, latitude, longitude bool

	for _, line := range strings.Split(screen, "\n") {
		label, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)

		switch strings.TrimSpace(label) {
		case "Status":
			valid = value == gpsValid
		case "Satellites":
			// Left at zero if it cannot be read, since the position is what
			// was asked for.
			found.Satellites, _ = strconv.Atoi(value)
		case "Lat":
			found.Latitude, latitude = parseDegrees(value)
		case "Lon":
			found.Longitude, longitude = parseDegrees(value)
		}
	}
	return found, valid && latitude && longitude
}

// restore switches the GPS back off and puts the position back.
//
// The position goes second, because a GPS that is still on writes over it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to put back
//   - before: the position and range it was using
//
// Returns:
//   - error if the GPS cannot be switched off, or the position did not go back
func restore(ctx context.Context, client *device.Scanner, before report) error {
	if err := setGPS(ctx, client, gpsDisable); err != nil {
		return err
	}
	if err := confirmGPS(ctx, client, gpsDisable); err != nil {
		return err
	}

	if err := client.SetLocation(ctx, device.Location{
		Latitude:  before.Latitude,
		Longitude: before.Longitude,
		Range:     before.Range,
	}); err != nil {
		return fmt.Errorf("setting the position: %w", err)
	}

	after, err := read(ctx, client)
	if err != nil {
		return err
	}
	return confirmPosition(after, before.Latitude, before.Longitude)
}

// runCurrent finds where the scanner is and reports it, leaving the scanner set
// up as it was.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context holding the scanner and the streams to
//     write to
//   - timeout: how long to wait for the receiver
//
// Returns:
//   - error if the timeout is not a wait, the scanner cannot be reached, the
//     receiver found nothing in time, or the scanner could not be put back
func runCurrent(ctx context.Context, app *appcontext.App, timeout time.Duration) error {
	if err := checkTimeout(timeout); err != nil {
		return err
	}

	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	// The setting is read first because doing so leaves the menus, and the
	// scanner will not report its position from inside them.
	shown, err := readGPS(ctx, client)
	if err != nil {
		return err
	}
	before, err := read(ctx, client)
	if err != nil {
		return err
	}

	found, err := find(ctx, app, client, timeout, strings.EqualFold(shown, gpsEnable), before)
	if err != nil {
		return err
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, found)
	}
	app.Printf("latitude:   %.6f\n", found.Latitude)
	app.Printf("longitude:  %.6f\n", found.Longitude)
	app.Printf("position:   %.6f, %.6f\n", found.Latitude, found.Longitude)
	app.Printf("satellites: %d\n", found.Satellites)
	return nil
}

// watchFix reads the GPS screen until it shows a position.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context holding the stream notes are written to
//   - client: the scanner, already on its GPS screen
//   - timeout: how long to watch for, where zero looks once
//
// Returns:
//   - the position the receiver found
//   - error wrapping errNoFix if there was none in time, or another error if
//     the screen keeps failing to be read or the context ends
func watchFix(ctx context.Context, app *appcontext.App, client *device.Scanner, timeout time.Duration) (fix, error) {
	deadline := time.Now().Add(timeout)
	noted, failures := false, 0

	for {
		shown, err := screenText(ctx, client)
		if err != nil {
			// One lost reply is not worth giving up minutes of waiting for,
			// and a scanner that has been unplugged fails every one.
			if failures++; failures >= fixFailures || ctx.Err() != nil {
				return fix{}, fmt.Errorf("reading the GPS screen: %w", err)
			}
		} else {
			failures = 0
			if found, ok := parseFix(shown); ok {
				return found, nil
			}
		}

		if !time.Now().Before(deadline) {
			return fix{}, fmt.Errorf("%w within %s: it can take several minutes, and longer indoors\n"+
				"Move the scanner near a window or outdoors, or wait longer with --timeout", errNoFix, timeout)
		}
		if !noted {
			app.Notef("Waiting up to %s for the GPS to find its position. This can take several minutes.\n", timeout)
			noted = true
		}

		select {
		case <-ctx.Done():
			return fix{}, ctx.Err()
		case <-time.After(fixInterval):
		}
	}
}

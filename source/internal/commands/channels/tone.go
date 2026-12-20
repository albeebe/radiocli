// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package channels

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/albeebe/radiocli/internal/textinput"
	"github.com/spf13/cobra"
)

// newTone returns the "channels tone" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output
//     streams and scanner connection from
//
// Returns:
//   - *cobra.Command that reports the tone a channel is set to, or changes it
//     when one is given, carrying the --lock-out flag
func newTone(app *appcontext.App) *cobra.Command {
	var lockOut bool

	cmd := &cobra.Command{
		Use:   "tone <department> <channel> [tone]",
		Short: "Report or set the tone a channel waits for",
		Long: "Tone reports the tone or code one channel is set to, and with a tone changes it.\n\n" +
			"A channel with a tone set stays closed until it hears that tone, which keeps\n" +
			"out everybody else on a shared frequency. The wrong tone keeps out everybody,\n" +
			"and nothing on the scanner says so.\n\n" +
			"The tone is written the way \"radiocli channels\" reports it, in any case:\n\n" +
			"  all             open on any signal\n" +
			"  \"CTCSS 100.0\"   one CTCSS tone, in hertz\n" +
			"  \"DCS 023\"       one DCS code\n" +
			"  \"NAC 293\"       one P25 network access code, in hexadecimal\n" +
			"  \"tone search\"   analog, searching for the CTCSS or DCS in use\n" +
			"  \"NAC search\"    digital, searching for the code in use\n\n" +
			"The scanner keeps the tone and the audio type as one setting, so a CTCSS or DCS\n" +
			"also makes the channel analog only, and a NAC makes it digital only.\n\n" +
			"Pass --lock-out with a CTCSS or DCS to keep the channel closed for that tone\n" +
			"and open for the rest.\n\n" +
			"Only a frequency has a tone, so a talkgroup is refused. Reporting does not\n" +
			"interrupt the scanner. Changing stops it scanning, and returns it to scanning\n" +
			"when it is done. The channel is read back afterwards to confirm it.",
		Args: cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 2 {
				if lockOut {
					return errors.New("--lock-out needs a tone to lock out, such as \"CTCSS 100.0\"")
				}
				return runTone(cmd.Context(), app, args[0], args[1], nil)
			}

			want, err := parseTone(args[2], lockOut)
			if err != nil {
				return err
			}
			return runTone(cmd.Context(), app, args[0], args[1], &want)
		},
	}

	cmd.Flags().BoolVar(&lockOut, "lock-out", false,
		"keep the channel closed for this tone, rather than waiting for it")
	return cmd
}

// analogChoice builds the way to one CTCSS tone or DCS code.
//
// Parameters:
//   - kind: which of the two it is, as the scanner spells it
//   - row: the row that holds it
//   - lockOut: whether the channel is to stay closed for it
//
// Returns:
//   - toneChoice that requires the tone, or locks it out
func analogChoice(kind, row string, lockOut bool) toneChoice {
	rows := []menuRow{{audioType, analogOnly}}
	if lockOut {
		rows = append(rows, menuRow{analogTone, setLockout}, menuRow{setLockout, kind},
			menuRow{lockoutPrefix + kind, row})
	} else {
		rows = append(rows, menuRow{analogTone, kind}, menuRow{kind, row})
	}
	return toneChoice{tone: kind + " " + row, lockedOut: lockOut, rows: rows}
}

// chooseRow picks one row of the menu the scanner is showing.
//
// The row is sent by its index, because the scanner answers OK to a name and
// takes the first row whatever the name was. The title is checked first, since
// an index chosen on some other screen would change the wrong thing.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, already showing the menu
//   - title: the heading the menu has to carry, or empty to take any
//   - want: the row to choose, with single spaces between its words
//
// Returns:
//   - error if the menu cannot be read, if it is another menu, if it has no
//     such row, or if the scanner refuses the choice
func chooseRow(ctx context.Context, client *device.Scanner, title, want string) error {
	info, err := showing(ctx, client, title)
	if err != nil {
		return err
	}

	names := make([]string, 0, len(info.Items))
	for _, item := range info.Items {
		// Spacing is the scanner's own business: it writes "Analog  Only" with
		// two spaces, and pads the tones to line their decimal points up.
		name := strings.Join(strings.Fields(item.Name), " ")
		if strings.EqualFold(name, want) {
			if err := client.SetMenuValue(ctx, item.Index); err != nil {
				return fmt.Errorf("choosing %q: %w", want, err)
			}
			return nil
		}
		names = append(names, name)
	}
	return fmt.Errorf("the scanner has no %q on its %q screen: it has %s",
		want, strings.TrimSpace(info.Title), strings.Join(names, ", "))
}

// holds reports whether a channel is already set to this tone.
//
// Parameters:
//   - c: the channel as the scanner reported it
//
// Returns:
//   - true if it has the same tone, and the same answer to whether that tone is
//     locked out
func (t toneChoice) holds(c catalog.Channel) bool {
	return strings.EqualFold(c.Tone, t.tone) && c.ToneLockedOut == t.lockedOut
}

// parseCTCSS reads the frequency of a CTCSS tone.
//
// Only a tone the scanner lists is taken. Rounding to the nearest would set one
// nobody asked for, and finding out from the scanner's own list is too late: see
// setTone.
//
// Parameters:
//   - value: the frequency in hertz, with or without its unit, in upper case
//
// Returns:
//   - the tone as the scanner's list writes it, such as "100.0Hz"
//   - error if it is not a frequency, or the scanner has no such tone
func parseCTCSS(value string) (string, error) {
	hertz, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(value, "HZ")), 64)
	if err != nil {
		return "", fmt.Errorf("invalid CTCSS tone %q: want hertz, such as \"CTCSS 100.0\"", value)
	}
	tone := strconv.FormatFloat(hertz, 'f', -1, 64)
	if !strings.Contains(tone, ".") {
		tone += ".0"
	}
	if !slices.Contains(ctcssTones, tone) {
		return "", fmt.Errorf("the scanner has no CTCSS tone %q: want one of %s",
			value, strings.Join(ctcssTones, ", "))
	}
	return tone + "Hz", nil
}

// parseDCS reads a DCS code.
//
// Only a code the scanner lists is taken, for the reason parseCTCSS gives.
//
// Parameters:
//   - value: the code, with or without its leading zeros
//
// Returns:
//   - the code as the scanner's list writes it, such as "023"
//   - error if the scanner has no such code
func parseDCS(value string) (string, error) {
	code := strings.Repeat("0", max(0, 3-len(value))) + value
	if !slices.Contains(dcsCodes, code) {
		return "", fmt.Errorf("the scanner has no DCS code %q: want one of %s",
			value, strings.Join(dcsCodes, ", "))
	}
	return code, nil
}

// parseNAC reads a P25 network access code.
//
// Parameters:
//   - value: the code in hexadecimal, with or without the h the scanner ends it
//     with, in upper case
//
// Returns:
//   - the code as the scanner writes it, three digits without the h
//   - error if it is not up to three hexadecimal digits
func parseNAC(value string) (string, error) {
	digits := strings.TrimSuffix(value, "H")
	code, err := strconv.ParseUint(digits, 16, 12)
	if err != nil || len(digits) > 3 {
		return "", fmt.Errorf("invalid NAC %q: want up to three hexadecimal digits, such as \"NAC 293\"", value)
	}
	return fmt.Sprintf("%03X", code), nil
}

// parseTone reads the tone given on the command line.
//
// It takes the scanner's own spelling, so what the listing prints can be given
// straight back, and lets the unit and the case go.
//
// Parameters:
//   - arg: the tone as it was typed
//   - lockOut: whether the channel is to stay closed for it
//
// Returns:
//   - toneChoice holding the tone as the scanner will report it, and the way to
//     it through the menus
//   - error if it is not a tone, or is one that cannot be locked out
func parseTone(arg string, lockOut bool) (toneChoice, error) {
	typed := strings.ToUpper(strings.Join(strings.Fields(arg), " "))
	kind, value, _ := strings.Cut(typed, " ")

	var choice toneChoice
	switch {
	case typed == strings.ToUpper(toneAll):
		choice = toneChoice{tone: toneAll, rows: []menuRow{{audioType, toneAll}}}
	case typed == strings.ToUpper(toneSearch):
		choice = toneChoice{tone: toneSearch, rows: []menuRow{{audioType, analogOnly}, {analogTone, searchRow}}}
	case typed == strings.ToUpper(nacSearch):
		choice = toneChoice{tone: nacSearch, rows: []menuRow{{audioType, digitalOnly}, {digitalCode, searchRow}}}

	case kind == ctcss:
		row, err := parseCTCSS(value)
		if err != nil {
			return toneChoice{}, err
		}
		return analogChoice(ctcss, row, lockOut), nil
	case kind == dcs:
		row, err := parseDCS(value)
		if err != nil {
			return toneChoice{}, err
		}
		return analogChoice(dcs, row, lockOut), nil
	case kind == nac:
		code, err := parseNAC(value)
		if err != nil {
			return toneChoice{}, err
		}
		choice = toneChoice{tone: nac + " " + code + "h", typed: code,
			rows: []menuRow{{audioType, digitalOnly}, {digitalCode, setNAC}}}

	default:
		return toneChoice{}, fmt.Errorf("invalid tone %q: want all, \"CTCSS 100.0\", \"DCS 023\", "+
			"\"NAC 293\", \"tone search\" or \"NAC search\"", arg)
	}

	if lockOut {
		return toneChoice{}, fmt.Errorf("%q cannot be locked out: want a CTCSS or a DCS", choice.tone)
	}
	return choice, nil
}

// runTone reports the tone a channel is set to, changing it first when asked.
//
// Reporting takes the tone from the department's channel list, which the scanner
// answers while it goes on scanning. Only a change opens a menu, and a channel
// already set as asked is not written to.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: the application context, for configuration and output
//   - department: the department holding the channel, by name or by index
//   - name: the channel, by name or by index
//   - want: the tone to give it, or nil to only report the one it has
//
// Returns:
//   - error if the scanner cannot be reached, if the department or the channel
//     is not found, if the channel is a talkgroup, if the tone cannot be changed
//     or does not take, or if the output cannot be written
func runTone(ctx context.Context, app *appcontext.App, department, name string, want *toneChoice) error {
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
	if c.Talkgroup != "" {
		return fmt.Errorf("%q is a talkgroup, and only a frequency has a tone", c.Name)
	}

	if want != nil && !want.holds(c) {
		err := setTone(ctx, client, c.Index, *want)
		if _, left := menus.Leave(ctx, client); err == nil {
			err = left
		}
		if err != nil {
			return fmt.Errorf("%w\nThe channel may have been left searching for a tone: "+
				"run \"radiocli channels tone\" to see what it is set to", err)
		}

		// The scanner answers OK to a choice it goes on to ignore, so only the
		// channel itself says whether this worked.
		if c, err = catalog.FindChannel(ctx, client, d.Index, c.Index); err != nil {
			return fmt.Errorf("reading the tone back: %w", err)
		}
		if !want.holds(c) {
			return fmt.Errorf("the scanner accepted the change but still reports the tone as %q", shownTone(c))
		}
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, toneReport{Name: c.Name, Index: c.Index, In: d.Name,
			Tone: c.Tone, LockedOut: c.ToneLockedOut})
	}
	app.Printf("tone: %s\n", render.Dash(shownTone(c)))
	return nil
}

// setTone walks a channel's menu to a tone and chooses it.
//
// The scanner saves as it goes. Choosing Analog Only or Digital Only sets the
// channel to search at once, before anything below it is chosen, so a walk that
// stops short can leave the channel searching. That is why a tone is checked
// against the scanner's lists before this is called. The scanner is left in the
// menus for the caller to take out.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - index: the index of the channel
//   - want: the tone to give it
//
// Returns:
//   - error if a menu on the way cannot be opened or is not the one expected, or
//     if the scanner refuses the tone
func setTone(ctx context.Context, client *device.Scanner, index string, want toneChoice) error {
	if err := client.OpenMenu(ctx, device.MenuChannel, index); err != nil {
		return fmt.Errorf("opening the channel's menu: %w", err)
	}

	// A channel's menu is titled with the channel's own name, so there is no
	// fixed heading to hold it to.
	if err := chooseRow(ctx, client, "", audioType); err != nil {
		return err
	}
	for _, row := range want.rows {
		if err := chooseRow(ctx, client, row.title, row.name); err != nil {
			return err
		}
	}

	if want.typed != "" {
		if _, err := showing(ctx, client, inputNAC); err != nil {
			return err
		}
		if err := textinput.Set(ctx, client, want.typed); err != nil {
			return fmt.Errorf("entering the NAC: %w", err)
		}
	}
	return menus.Settle(ctx, client)
}

// showing reads the screen the scanner is on, once it has finished opening it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, in its menus
//   - title: the heading the screen has to carry, or empty to take any
//
// Returns:
//   - device.MenuInfo holding the screen
//   - error if the scanner cannot be read, or is showing something else
func showing(ctx context.Context, client *device.Scanner, title string) (device.MenuInfo, error) {
	if err := menus.Settle(ctx, client); err != nil {
		return device.MenuInfo{}, err
	}
	info, err := client.MenuInfo(ctx)
	if err != nil {
		return device.MenuInfo{}, fmt.Errorf("reading the menu on the way to the tone: %w", err)
	}
	if got := strings.TrimSpace(info.Title); title != "" && !strings.EqualFold(got, title) {
		return device.MenuInfo{}, fmt.Errorf("the scanner opened %q instead of %q", got, title)
	}
	return info, nil
}

// shownTone is a channel's tone as this command writes it.
//
// Parameters:
//   - c: the channel as the scanner reported it
//
// Returns:
//   - string holding the tone, marked when it is locked out
func shownTone(c catalog.Channel) string {
	return channel{Tone: c.Tone, ToneLockedOut: c.ToneLockedOut}.tone()
}

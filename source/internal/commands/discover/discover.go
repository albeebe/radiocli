// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/15/2026

// Package discover implements the "discover" command, which sweeps a range of
// frequencies and reports the ones that were in use.
//
// The sweeping is the scanner's own Conventional Discovery mode. It listens far
// faster than this tool could step a frequency at a time over the cable, and it
// keeps count of what it stopped on. What it lacks is a way to be asked: a
// session has to be created and configured in the menus, and its results are
// read back out of them.
//
// Three of its defaults are wrong for this, and all three are changed on every
// session. It leaves out frequencies already in its database, it records audio
// to the memory card, and it stays for good on a signal that never ends. See
// compareSetting.
//
// The times a run reports are no use here. They count recorded audio, stop at
// the recording limit, and are zero when nothing is recorded. So how long each
// frequency was busy is measured by this tool, from what the scanner says it is
// doing while the sweep runs.
//
// A session is a thing stored on the scanner, and so is each run of one, and
// deleting the session leaves its runs behind. This deletes both, whatever ended
// the sweep, and checks the title of the screen before it deletes anything.
package discover

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/albeebe/radiocli/internal/textinput"
	"github.com/spf13/cobra"
)

// New returns the discover command bound to app.
//
// Parameters:
//   - app: the application context the command reads the scanner and the
//     output settings from
//
// Returns:
//   - the "discover" command
func New(app *appcontext.App) *cobra.Command {
	var length time.Duration
	var keep bool

	cmd := &cobra.Command{
		Use:   "discover <lower>-<upper>",
		Short: "Sweep a range and list the frequencies in use",
		Long: "Discover sweeps a range of frequencies and lists the ones that were in use,\n" +
			"marking those already in a favorites list you are scanning.\n\n" +
			"The range is two frequencies in megahertz, such as 150-160. Only activity\n" +
			"during the sweep is found, so a longer sweep finds more. Press Ctrl-C to stop\n" +
			"early and see what was found so far.\n\n" +
			"It stops the scanner scanning while it runs and returns it afterwards. The\n" +
			"discovery session it creates on the scanner is deleted at the end, unless\n" +
			"--keep is given. Your favorites lists are only read.\n\n" +
			"It finds conventional channels. A trunked system shows up as the separate\n" +
			"frequencies it transmits on, with nothing to say they belong together.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			lower, upper, err := parseRange(args[0])
			if err != nil {
				return err
			}
			if length < time.Second {
				return fmt.Errorf("--for %s is too short: want at least 1s", length)
			}
			return run(cmd.Context(), app, lower, upper, length, keep)
		},
	}

	cmd.Flags().DurationVar(&length, "for", defaultFor, "how long to sweep, such as 90s or 1h")
	cmd.Flags().BoolVar(&keep, "keep", false, "leave the session and its results on the scanner")
	return cmd
}

// abandon tidies up after a run that failed, and hands back why it failed.
//
// Parameters:
//   - ctx: context the run was given, which may already be cancelled
//   - app: the application context notes are written through
//   - client: the scanner to tidy
//   - session: the session the run may have created
//   - cause: what went wrong
//
// Returns:
//   - cause, unchanged
func abandon(ctx context.Context, app *appcontext.App, client *device.Scanner, session string, cause error) error {
	ctx, cancel := wrapUp(ctx)
	defer cancel()

	if err := remove(ctx, client, session); err != nil {
		app.Notef("The session %q may still be on the scanner: %v\n", session, err)
	}
	if err := resume(ctx, client); err != nil {
		app.Notef("The scanner may not be scanning: %v\nRun \"radiocli scan\" to return it.\n", err)
	}
	return cause
}

// awaitTitle waits for a value to have been accepted, which shows as the screen
// with the given title opening.
//
// A value the scanner will not take opens a warning instead, and that carries no
// title at all. So when the title never comes, what is on screen is the reason.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to watch
//   - title: the heading of the screen expected next
//
// Returns:
//   - error if the scanner cannot be read, the context is cancelled, or some
//     other screen is showing once the polls run out
func awaitTitle(ctx context.Context, client *device.Scanner, title string) error {
	for poll := 0; poll < titlePolls; poll++ {
		info, err := client.MenuInfo(ctx)
		if err != nil {
			return fmt.Errorf("waiting for %q: %w", title, err)
		}
		if strings.TrimSpace(info.Title) == title {
			return nil
		}
		if err := pause(ctx, screenGap); err != nil {
			return err
		}
	}

	shown, err := client.Display(ctx)
	if err != nil {
		return fmt.Errorf("reading the screen: %w", err)
	}
	return fmt.Errorf("the scanner answered %q", strings.Join(strings.Fields(shown.String()), " "))
}

// combine puts the scanner's summary together with what was measured while it
// ran and what is already stored.
//
// The summary is the scanner's own log, and it holds hits too short for the
// readings to have caught. It can also miss one: a signal is not always logged
// when the sweep ends in the middle of it. So anything measured that the
// summary lacks is added, as the one hit it is known to have had.
//
// Parameters:
//   - rows: the summary, one row for each frequency
//   - s: what was measured during the sweep
//   - known: the channels already being scanned
//
// Returns:
//   - every frequency found, busiest first
func combine(rows []string, s sweep, known channelMap) []found {
	hits := map[int64]int{}
	for f := range s.heard {
		hits[f] = 1
	}
	for _, row := range rows {
		if n, f, ok := parseRow(row); ok {
			hits[int64(f)] = n
		}
	}

	out := []found{}
	for f, n := range hits {
		entry := found{
			Frequency: written(device.Frequency(f)),
			Hits:      n,
			Known:     append([]string{}, known.names[f]...),
		}
		if h := s.heard[f]; h != nil {
			entry.HeardSeconds = math.Round(h.duration.Seconds()*10) / 10
			entry.Tone = h.tone
			entry.Signal = h.signal
		}
		out = append(out, entry)
	}

	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.HeardSeconds != b.HeardSeconds {
			return a.HeardSeconds > b.HeardSeconds
		}
		if a.Hits != b.Hits {
			return a.Hits > b.Hits
		}
		return a.Frequency < b.Frequency
	})
	return out
}

// create makes a discovery session and gives it its range and settings.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to create it on
//   - session: what to call it
//   - lower: the bottom of the range
//   - upper: the top of the range
//
// Returns:
//   - error if the menus cannot be walked, the scanner does not receive the
//     range, or the session it stored is not the one asked for
func create(ctx context.Context, client *device.Scanner, session string, lower, upper device.Frequency) error {
	if err := toSessions(ctx, client); err != nil {
		return err
	}
	if err := menus.Select(ctx, client, newSessionEntry); err != nil {
		return fmt.Errorf("creating the discovery session: %w", err)
	}
	if err := textinput.Set(ctx, client, session); err != nil {
		return fmt.Errorf("naming the discovery session: %w", err)
	}
	if err := awaitTitle(ctx, client, session); err != nil {
		return fmt.Errorf("naming the discovery session: %w", err)
	}

	if err := menus.Select(ctx, client, limitsEntry); err != nil {
		return fmt.Errorf("opening the range: %w", err)
	}
	for _, limit := range []struct {
		value device.Frequency
		next  string // The screen that opens once the limit is taken
	}{{lower, upperLimitTitle}, {upper, session}} {
		if err := textinput.Set(ctx, client, digits(limit.value)); err != nil {
			return fmt.Errorf("setting the range: %w", err)
		}
		if err := awaitTitle(ctx, client, limit.next); err != nil {
			return fmt.Errorf("the scanner will not sweep to or from %s MHz: %w", digits(limit.value), err)
		}
	}

	for _, setting := range []struct{ entry, value string }{
		{compareEntry, compareSetting},
		{recordEntry, recordSetting},
		{timeOutEntry, timeOutSetting},
	} {
		if err := menus.Select(ctx, client, setting.entry); err != nil {
			return fmt.Errorf("opening %q: %w", setting.entry, err)
		}
		if err := menus.Select(ctx, client, setting.value); err != nil {
			return fmt.Errorf("setting %q: %w", setting.entry, err)
		}
		if err := awaitTitle(ctx, client, session); err != nil {
			return fmt.Errorf("setting %q: %w", setting.entry, err)
		}
	}

	return verify(ctx, client, session, lower, upper)
}

// digits writes a frequency as the scanner's limit screens hold one: megahertz,
// to six places, with no unit.
//
// Parameters:
//   - f: the frequency to write
//
// Returns:
//   - the frequency as digits and a point
func digits(f device.Frequency) string {
	return strconv.FormatFloat(f.MHz(), 'f', 6, 64)
}

// knownChannels reads the frequency of every channel the scanner is set up to
// scan, along with those of every trunked site.
//
// Only what the protocol will report is read. The rest of a list it cuts short
// can be walked to in the menus, but the menus give names without frequencies,
// and a name is nothing to compare against.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//
// Returns:
//   - the channels, and the lists that were cut short
//   - error if any of it cannot be read
func knownChannels(ctx context.Context, client *device.Scanner) (channelMap, error) {
	known := channelMap{names: map[int64][]string{}}

	// whole reports whether a read can be carried on from, noting the list when
	// it can but is not all there.
	whole := func(err error, name string) bool {
		if errors.Is(err, catalog.ErrIncomplete) {
			known.short = append(known.short, name)
			return true
		}
		return err == nil
	}
	add := func(frequency string, path ...string) {
		f, err := device.ParseFrequency(frequency)
		if err != nil {
			return
		}
		known.names[int64(f)] = append(known.names[int64(f)], strings.Join(path, " / "))
	}

	lists, err := catalog.ReadFavorites(ctx, client)
	if !whole(err, "the favorites lists") {
		return known, err
	}
	for _, list := range lists {
		if !list.Monitored || list.BuiltIn {
			continue
		}

		systems, err := catalog.ReadSystems(ctx, client, list.Index)
		if !whole(err, list.Name) {
			return known, err
		}
		for _, system := range systems {
			departments, err := catalog.ReadDepartments(ctx, client, system.Index)
			if !whole(err, system.Name) {
				return known, err
			}
			for _, department := range departments {
				channels, err := catalog.ReadChannels(ctx, client, department.Index)
				if !whole(err, system.Name+" / "+department.Name) {
					return known, err
				}
				for _, channel := range channels {
					add(channel.Frequency, system.Name, department.Name, channel.Name)
				}
			}

			// Only a trunked system has sites. Asked for a conventional one's,
			// the scanner answers with a list of something else.
			if strings.EqualFold(system.Kind, conventionalKind) {
				continue
			}
			sites, err := catalog.ReadSites(ctx, client, system.Index)
			if !whole(err, system.Name+" sites") {
				return known, err
			}
			for _, site := range sites {
				frequencies, err := catalog.ReadSiteFrequencies(ctx, client, site.Index)
				if !whole(err, system.Name+" / "+site.Name) {
					return known, err
				}
				for _, f := range frequencies {
					add(f.Frequency, system.Name, site.Name)
				}
			}
		}
	}
	return known, nil
}

// note adds one reading to what a sweep has seen.
//
// Parameters:
//   - info: what the scanner said it was doing
//   - since: how long since the reading before, which is how long this one
//     stands for
//
// Returns:
//   - true the first time a signal is heard on a frequency
func (s *sweep) note(info device.ScannerInfo, since time.Duration) bool {
	if n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(info.Discovery.Hits), "Hits:")); err == nil {
		s.logged = max(s.logged, n)
	}

	// Either one alone misses some of a transmission: the bars lag the audio at
	// the start of one, and the audio drops out during it.
	if !info.Property.Receiving() && !info.Property.Unmuted() {
		return false
	}
	f, err := device.ParseFrequency(info.Discovery.Frequency)
	if err != nil {
		return false
	}

	h, seen := s.heard[int64(f)]
	if !seen {
		h = &heard{}
		s.heard[int64(f)] = h
	}
	h.duration += since
	// The scanner pads a short tone, as "CTCSS  67.0Hz", to line its screen up.
	if tone := strings.Join(strings.Fields(info.Discovery.Tone), " "); tone != "" && !strings.EqualFold(tone, "None") {
		h.tone = tone
	}
	if rssi, err := strconv.Atoi(strings.TrimSpace(info.Property.RSSI)); err == nil && rssi != noSignal {
		if h.signal == nil || rssi > *h.signal {
			h.signal = &rssi
		}
	}
	return !seen
}

// opened waits for a menu to open, or for the notice the scanner shows in place
// of one that would have nothing in it.
//
// The notice has no title, and neither does a scanner that is still busy, so the
// screen is read to tell them apart.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to watch
//   - notice: what the screen says when there is nothing to list
//
// Returns:
//   - the menu that opened
//   - true when the notice is showing instead
//   - error if the scanner cannot be read, or shows neither once the polls run
//     out
func opened(ctx context.Context, client *device.Scanner, notice string) (device.MenuInfo, bool, error) {
	for poll := 0; poll < titlePolls; poll++ {
		info, err := client.MenuInfo(ctx)
		if err != nil {
			return device.MenuInfo{}, false, err
		}
		if strings.TrimSpace(info.Title) != "" {
			return info, false, nil
		}

		shown, err := client.Display(ctx)
		if err != nil {
			return device.MenuInfo{}, false, err
		}
		if strings.Contains(shown.String(), notice) {
			return device.MenuInfo{}, true, nil
		}
		if err := pause(ctx, screenGap); err != nil {
			return device.MenuInfo{}, false, err
		}
	}
	return device.MenuInfo{}, false, fmt.Errorf("the scanner did not finish opening the menu")
}

// parseRange reads "<lower>-<upper>" into two frequencies.
//
// Parameters:
//   - text: the range as it was typed, such as "150-160"
//
// Returns:
//   - the bottom of the range
//   - the top of the range
//   - error if the text is not two frequencies with the lower one first
func parseRange(text string) (device.Frequency, device.Frequency, error) {
	low, high, ok := strings.Cut(text, "-")
	if !ok {
		return 0, 0, fmt.Errorf("%q is not a range: want two frequencies in megahertz, such as 150-160", text)
	}

	lower, _, err := device.ParseEnteredFrequency(low)
	if err != nil {
		return 0, 0, fmt.Errorf("reading the bottom of the range: %w", err)
	}
	upper, _, err := device.ParseEnteredFrequency(high)
	if err != nil {
		return 0, 0, fmt.Errorf("reading the top of the range: %w", err)
	}
	if lower >= upper {
		return 0, 0, fmt.Errorf("%q does not go up: want the lower frequency first, such as 150-160", text)
	}
	return lower, upper, nil
}

// parseRow reads one row of a run's summary.
//
// Parameters:
//   - row: the row as the scanner writes it, such as " 31s   87hit 156.080000"
//
// Returns:
//   - how many times the scanner stopped on the frequency
//   - the frequency
//   - false when the row is not one of these
func parseRow(row string) (int, device.Frequency, bool) {
	parts := summaryRow.FindStringSubmatch(row)
	if parts == nil {
		return 0, 0, false
	}

	hits, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	f, err := device.ParseFrequency(parts[2])
	if err != nil {
		return 0, 0, false
	}
	return hits, f, true
}

// pause waits, or stops waiting when the context ends.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - d: how long to wait
//
// Returns:
//   - error if the context ended first
func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// remove deletes a session and every run of it.
//
// The runs go first. They outlive their session, and without it nothing on the
// scanner says where they came from. A session that was never created is nothing
// to delete rather than a failure.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to delete them from
//   - session: the session's name
//
// Returns:
//   - error if the menus cannot be walked, a screen is not the one expected, or
//     the session is still there afterwards
func remove(ctx context.Context, client *device.Scanner, session string) error {
	found, whole, err := stored(ctx, client, session)
	if err != nil || (found == nil && whole) {
		return err
	}

	for {
		name, err := toRun(ctx, client, session)
		if err != nil {
			return err
		}
		if name == "" {
			break
		}
		if err := removeOpen(ctx, client, name, deleteRunEntry); err != nil {
			return err
		}
	}

	if err := toSessions(ctx, client); err != nil {
		return err
	}
	if err := menus.Select(ctx, client, session); err != nil {
		return fmt.Errorf("looking for the session: %w", err)
	}
	if err := removeOpen(ctx, client, session, deleteSessionEntry); err != nil {
		return err
	}

	found, _, err = stored(ctx, client, session)
	if err != nil {
		return err
	}
	if found != nil {
		return fmt.Errorf("the scanner still lists it after being told to delete it")
	}
	return nil
}

// removeOpen deletes the session or run whose menu is open, having checked the
// menu is headed with its name.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner, showing the menu of what is to be deleted
//   - name: what the menu has to be headed with
//   - entry: the entry that deletes it
//
// Returns:
//   - error if another menu is open, or the deletion cannot be asked for or
//     confirmed
func removeOpen(ctx context.Context, client *device.Scanner, name, entry string) error {
	if err := awaitTitle(ctx, client, name); err != nil {
		return fmt.Errorf("nothing was deleted, because %q did not open: %w", name, err)
	}
	if err := menus.Select(ctx, client, entry); err != nil {
		return fmt.Errorf("deleting %q: %w", name, err)
	}
	if err := menus.ConfirmDelete(ctx, client); err != nil {
		return fmt.Errorf("deleting %q: %w", name, err)
	}

	// The scanner drops whatever it is told while it is still deleting. After a
	// run it can land on its Review Discovery menu, which it denies being a menu
	// at all, and that is as finished as any other.
	if _, _, err := opened(ctx, client, noRunsNotice); err != nil && !errors.Is(err, device.ErrNotInMenu) {
		return fmt.Errorf("deleting %q: %w", name, err)
	}
	return nil
}

// renderReport writes what the sweep found.
//
// Parameters:
//   - app: the application context the output is written through
//   - r: what was found
//
// Returns:
//   - error if the JSON or the table could not be written
func renderReport(app *appcontext.App, r report) error {
	if len(r.Unchecked) > 0 {
		app.Notef("The scanner would not list all of %s, so a frequency in there may show as not known.\n",
			strings.Join(r.Unchecked, ", "))
	}
	if r.Session != "" {
		app.Notef("The session %q is still on the scanner, under Discovery.\n", r.Session)
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, r)
	}
	if len(r.Found) == 0 {
		app.Notef("Nothing was heard.\n")
		return nil
	}

	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FREQUENCY\tHITS\tHEARD\tTONE\tSIGNAL\tKNOWN AS")
	for _, f := range r.Found {
		signal := ""
		if f.Signal != nil {
			signal = fmt.Sprintf("%d dBm", *f.Signal)
		}
		fmt.Fprintf(w, "%s\t%d\t%.1fs\t%s\t%s\t%s\n", f.Frequency, f.Hits, f.HeardSeconds,
			render.Dash(f.Tone), render.Dash(signal), render.Dash(strings.Join(f.Known, ", ")))
	}
	return w.Flush()
}

// results reads the summary of a session's run.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//   - session: the session that was run
//   - s: what was seen during the sweep, which says how many rows to expect
//
// Returns:
//   - the rows of the summary, empty when the run heard nothing
//   - error if the run is not there or its summary cannot be opened or read
func results(ctx context.Context, client *device.Scanner, session string, s sweep) ([]string, error) {
	if s.logged == 0 && len(s.heard) == 0 {
		return nil, nil
	}

	name, err := toRun(ctx, client, session)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, fmt.Errorf("the scanner holds no results for the session")
	}
	for _, entry := range []string{reviewRunEntry, summaryEntry} {
		if err := menus.Select(ctx, client, entry); err != nil {
			return nil, fmt.Errorf("opening the results: %w", err)
		}
	}

	info, empty, err := opened(ctx, client, noHitsNotice)
	if err != nil {
		return nil, fmt.Errorf("reading the results: %w", err)
	}
	if empty {
		return nil, nil
	}
	if len(info.Items) >= s.logged {
		rows := make([]string, 0, len(info.Items))
		for _, item := range info.Items {
			rows = append(rows, item.Name)
		}
		return rows, nil
	}

	// The scanner cuts a long menu short when it lists one, so the rest has to
	// be read off the screen a row at a time.
	rows, err := menus.Entries(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("reading the results: %w", err)
	}
	return rows, nil
}

// resume takes the scanner out of wherever it is and back to scanning.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to return to scanning
//
// Returns:
//   - error if it cannot be taken out of discovery or out of the menus
func resume(ctx context.Context, client *device.Scanner) error {
	if err := stop(ctx, client); err != nil {
		return err
	}
	_, err := menus.Leave(ctx, client)
	return err
}

// run sweeps a range and reports what was in use.
//
// Parameters:
//   - ctx: context for cancellation, which ends the sweep early rather than
//     abandoning it
//   - app: the application context the scanner and the output are taken from
//   - lower: the bottom of the range
//   - upper: the top of the range
//   - length: how long to sweep
//   - keep: leave the session on the scanner afterwards
//
// Returns:
//   - error if the scanner cannot be reached, the session cannot be created or
//     run, its results cannot be read, or the report cannot be written
func run(ctx context.Context, app *appcontext.App, lower, upper device.Frequency, length time.Duration, keep bool) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	known, err := knownChannels(ctx, client)
	if err != nil {
		return err
	}

	session := now().Format(sessionLayout)
	if err := create(ctx, client, session, lower, upper); err != nil {
		return abandon(ctx, app, client, session, err)
	}
	if err := start(ctx, client, session); err != nil {
		return abandon(ctx, app, client, session, err)
	}

	app.Notef("Sweeping %s to %s for %s. Press Ctrl-C to stop early.\n", written(lower), written(upper), length)
	swept, err := watch(ctx, app, client, length)
	if err != nil {
		return abandon(ctx, app, client, session, err)
	}
	if swept.early != "" {
		app.Notef("Stopped after %s: %s.\n", swept.elapsed.Round(time.Second), swept.early)
	}

	// From here on Ctrl-C has done its job, and what is left is quick.
	after, cancel := wrapUp(ctx)
	defer cancel()

	if err := stop(after, client); err != nil {
		return abandon(after, app, client, session, err)
	}
	rows, err := results(after, client, session, swept)
	if err != nil {
		return abandon(after, app, client, session, err)
	}

	r := report{
		Lower:     written(lower),
		Upper:     written(upper),
		Seconds:   math.Round(swept.elapsed.Seconds()),
		Found:     combine(rows, swept, known),
		Unchecked: append([]string{}, known.short...),
		Session:   session,
	}

	// The answer is in hand by now, so nothing that goes wrong in tidying up is
	// allowed to lose it.
	if !keep {
		if err := remove(after, client, session); err != nil {
			app.Notef("Deleting the session failed: %v\n", err)
		} else {
			r.Session = ""
		}
	}
	if err := resume(after, client); err != nil {
		app.Notef("The scanner may not be scanning: %v\nRun \"radiocli scan\" to return it.\n", err)
	}
	return renderReport(app, r)
}

// runOf picks a session's run out of a list of runs.
//
// Parameters:
//   - names: the runs the scanner holds
//   - session: the session wanted
//
// Returns:
//   - the name of the first run of that session, empty when there is none
func runOf(names []string, session string) string {
	for _, name := range names {
		if strings.HasPrefix(name, session+runSuffix) {
			return name
		}
	}
	return ""
}

// start runs a session, and waits for the scanner to be running it.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to run it on
//   - session: the session's name
//
// Returns:
//   - error if the scanner cannot leave its menus, will not start the session,
//     or has not started it once the polls run out
func start(ctx context.Context, client *device.Scanner, session string) error {
	if _, err := menus.Leave(ctx, client); err != nil {
		return err
	}
	if err := client.JumpToMode(ctx, device.ScanModeConventionalDiscovery, session); err != nil {
		return fmt.Errorf("starting the sweep: %w", err)
	}
	return until(ctx, client, "the scanner did not start sweeping", device.ScannerInfo.Discovering)
}

// stop ends a sweep if one is running, and waits for it to have ended.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to stop
//
// Returns:
//   - error if the scanner cannot be asked what it is doing, will not go back
//     to scanning, or is still sweeping once the polls run out
func stop(ctx context.Context, client *device.Scanner) error {
	info, err := client.ScannerInfo(ctx)
	if err != nil {
		return fmt.Errorf("asking the scanner what it is doing: %w", err)
	}
	if !info.Discovering() {
		return nil
	}

	if err := client.JumpToMode(ctx, device.ScanModeScan, ""); err != nil {
		return fmt.Errorf("stopping the sweep: %w", err)
	}
	return until(ctx, client, "the scanner did not stop sweeping", func(info device.ScannerInfo) bool {
		return !info.Discovering()
	})
}

// stored finds a session in the scanner's own list of them.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to ask
//   - session: the session's name
//
// Returns:
//   - the session, or nil when the list does not hold it
//   - whether the list was whole. The scanner cuts it off after a handful of
//     sessions, and then a missing one may still be there
//   - error if the list cannot be read
func stored(ctx context.Context, client *device.Scanner, session string) (*catalog.DiscoverySession, bool, error) {
	all, err := catalog.ReadDiscoverySessions(ctx, client)
	whole := !errors.Is(err, catalog.ErrIncomplete)
	if err != nil && whole {
		return nil, false, err
	}
	for _, s := range all {
		if s.Name == session {
			return &s, whole, nil
		}
	}
	return nil, whole, nil
}

// toRun opens the menu of a session's run.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to drive
//   - session: the session whose run to open
//
// Returns:
//   - the run's name, empty when the session has none
//   - error if the menus cannot be walked or the runs cannot be read
func toRun(ctx context.Context, client *device.Scanner, session string) (string, error) {
	if err := client.OpenMenu(ctx, device.MenuTop, ""); err != nil {
		return "", fmt.Errorf("opening the menus: %w", err)
	}
	for _, entry := range []string{discoveryEntry, reviewEntry, resultsEntry} {
		if err := menus.Select(ctx, client, entry); err != nil {
			return "", fmt.Errorf("looking for the results: %w", err)
		}
	}

	info, empty, err := opened(ctx, client, noRunsNotice)
	if err != nil {
		return "", fmt.Errorf("reading the results: %w", err)
	}
	if empty {
		return "", nil
	}

	names := make([]string, 0, len(info.Items))
	for _, item := range info.Items {
		names = append(names, strings.TrimSpace(item.Name))
	}
	name := runOf(names, session)
	if name == "" {
		// The listing may have been cut short, and the screen never is.
		if names, err = menus.Entries(ctx, client); err != nil {
			return "", fmt.Errorf("reading the results: %w", err)
		}
		if name = runOf(names, session); name == "" {
			return "", nil
		}
	}

	if err := menus.Select(ctx, client, name); err != nil {
		return "", fmt.Errorf("opening the results: %w", err)
	}
	return name, awaitTitle(ctx, client, name)
}

// toSessions opens the list of discovery sessions.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to drive
//
// Returns:
//   - error if the menus cannot be walked
func toSessions(ctx context.Context, client *device.Scanner) error {
	if err := client.OpenMenu(ctx, device.MenuTop, ""); err != nil {
		return fmt.Errorf("opening the menus: %w", err)
	}
	for _, entry := range []string{discoveryEntry, conventionalEntry} {
		if err := menus.Select(ctx, client, entry); err != nil {
			return fmt.Errorf("looking for the discovery sessions: %w", err)
		}
	}
	return nil
}

// until waits for the scanner to be doing something.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to watch
//   - failure: what to say when it never happens
//   - done: reports whether it has happened
//
// Returns:
//   - error if the context is cancelled, or it has not happened once the polls
//     run out
func until(ctx context.Context, client *device.Scanner, failure string, done func(device.ScannerInfo) bool) error {
	for poll := 0; poll < stopPolls; poll++ {
		if info, err := client.ScannerInfo(ctx); err == nil && done(info) {
			return nil
		}
		if err := pause(ctx, screenGap); err != nil {
			return err
		}
	}
	return errors.New(failure)
}

// verify checks that the scanner stored the session that was asked for.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to ask
//   - session: the session's name
//   - lower: the bottom of the range it should have
//   - upper: the top of the range it should have
//
// Returns:
//   - error if the session is missing, has another range, or would leave out
//     frequencies the scanner already knows
func verify(ctx context.Context, client *device.Scanner, session string, lower, upper device.Frequency) error {
	s, whole, err := stored(ctx, client, session)
	if err != nil {
		return err
	}
	if s == nil && !whole {
		// The scanner holds more sessions than it will list, and this is one it
		// left out. Every screen on the way here answered as it should have,
		// which is what there is to go on.
		return nil
	}
	if s == nil {
		return fmt.Errorf("the scanner does not list the session it was asked to create")
	}

	low, lowErr := device.ParseFrequency(s.Lower)
	high, highErr := device.ParseFrequency(s.Upper)
	if lowErr != nil || highErr != nil || low != lower || high != upper {
		return fmt.Errorf("the scanner set the range to %s-%s rather than %s-%s",
			s.Lower, s.Upper, written(lower), written(upper))
	}
	if s.ComparesDatabase {
		return fmt.Errorf("the scanner did not switch %q off: frequencies it already knows would be left out",
			compareEntry)
	}
	return nil
}

// watch follows a sweep until its time is up, measuring what it stops on.
//
// Being stopped early is an answer rather than a failure, whether by Ctrl-C or
// by somebody pressing a key on the scanner: what was found up to then is still
// worth having.
//
// Parameters:
//   - ctx: context whose cancellation ends the sweep
//   - app: the application context each new frequency is announced through
//   - client: the scanner, already sweeping
//   - length: how long to follow it
//
// Returns:
//   - what was seen
//   - error if the scanner stopped answering
func watch(ctx context.Context, app *appcontext.App, client *device.Scanner, length time.Duration) (sweep, error) {
	s := sweep{heard: map[int64]*heard{}}
	began := time.Now()
	last := began
	failed := 0

	for {
		s.elapsed = time.Since(began)
		if s.elapsed >= length {
			return s, nil
		}

		info, err := client.ScannerInfo(ctx)
		at := time.Now()
		switch {
		case ctx.Err() != nil:
			s.early = "you asked it to"
			return s, nil
		case err != nil:
			if failed++; failed >= failedReads {
				return s, fmt.Errorf("the scanner stopped answering during the sweep: %w", err)
			}
		case !info.Discovering():
			s.early = "the scanner left discovery"
			return s, nil
		default:
			failed = 0
			if s.note(info, at.Sub(last)) {
				app.Notef("Heard %s.\n", strings.TrimSpace(info.Discovery.Frequency))
			}
		}
		last = at

		// A cancelled wait is caught at the top of the next reading.
		_ = pause(ctx, pollGap)
	}
}

// wrapUp gives the work after a sweep a clock of its own, so that the Ctrl-C
// which ended the sweep does not end that as well.
//
// Parameters:
//   - ctx: the context the run was given
//
// Returns:
//   - a context that outlives ctx, for up to wrapUpBudget
//   - the function that releases it
func wrapUp(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), wrapUpBudget)
}

// written writes a frequency the way the scanner does.
//
// Parameters:
//   - f: the frequency to write
//
// Returns:
//   - the frequency in megahertz with its unit, such as "156.080000MHz"
func written(f device.Frequency) string {
	return digits(f) + "MHz"
}

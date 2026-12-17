// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newOff returns the "quick-keys off" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that switches keys off
func newOff(app *appcontext.App) *cobra.Command {
	return newSwitch(app, "off", "Switch quick keys off",
		"Off switches quick keys off, so the scanner skips what they control.\n\n"+
			"With --all, everything under the keys named is switched off too, and with\n"+
			"--all on its own every quick key is.",
		func(bool) bool { return false })
}

// newOn returns the "quick-keys on" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that switches keys on
func newOn(app *appcontext.App) *cobra.Command {
	return newSwitch(app, "on", "Switch quick keys on",
		"On switches quick keys on, so the scanner scans what they control.\n\n"+
			"With --all, everything under the keys named is switched on too, and with --all\n"+
			"on its own every quick key is. The keys above one are left as they are, and it\n"+
			"says so when one of those is off.",
		func(bool) bool { return true })
}

// newOnly returns the "quick-keys only" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that switches some keys on and the ones beside them off
func newOnly(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "only <key>...",
		Short: "Switch some quick keys on and the rest off",
		Long: "Only switches on the quick keys named and everything above them, and switches off\n" +
			"the other keys at each of those levels.\n\n" +
			"\"only 5\" leaves list 5 as the one list that is on. \"only 5.1\" does that too, and\n" +
			"leaves system 1 as the one system in it that is on. What is under the keys named\n" +
			"stays as it was.\n\n" +
			"Anything with no quick key cannot be switched off, so it is still scanned. It is\n" +
			"named when that happens. The scanner keeps scanning throughout.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			keys, err := parseAddresses(args)
			if err != nil {
				return err
			}
			return runOnly(cmd.Context(), app, keys)
		},
	}
}

// newSwitch builds "quick-keys on" and "quick-keys off", which differ only in what
// they switch keys to.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//   - word: the subcommand's name
//   - short: the one line description
//   - long: what the subcommand does, before the part they share
//   - to: what a key is switched to
//
// Returns:
//   - *cobra.Command carrying the --all flag
func newSwitch(app *appcontext.App, word, short, long string, to switcher) *cobra.Command {
	var all bool

	cmd := &cobra.Command{
		Use:   word + " [key]...",
		Short: short,
		Long: long + "\n\n" +
			"A key is its whole path: 5 is a list, 5.1 a system in it, and 5.1.2 a department\n" +
			"or site in that. Run \"radiocli quick-keys\" to see them.\n\n" +
			"The scanner keeps scanning. The keys are read back afterwards to confirm the\n" +
			"change. The scanner refuses this while it is in a menu, on the weather channels\n" +
			"or searching.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !all {
				return fmt.Errorf("no quick key was named: name one, such as \"radiocli quick-keys %s 5\", "+
					"or pass --all for every one", word)
			}
			keys, err := parseAddresses(args)
			if err != nil {
				return err
			}
			return runSwitch(cmd.Context(), app, keys, all, to)
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "switch everything under the keys as well, or every key when none is named")
	return cmd
}

// newToggle returns the "quick-keys toggle" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that switches each key to what it is not
func newToggle(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "toggle <key>...",
		Short: "Switch quick keys to what they are not",
		Long: "Toggle switches each quick key named on if it is off, and off if it is on, as\n" +
			"typing its number on the scanner's keypad does.\n\n" +
			"The scanner keeps scanning. The keys are read back afterwards to confirm the\n" +
			"change. The scanner refuses this while it is in a menu, on the weather channels\n" +
			"or searching.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			keys, err := parseAddresses(args)
			if err != nil {
				return err
			}
			return runSwitch(cmd.Context(), app, keys, false, func(on bool) bool { return !on })
		},
	}
}

// apply switches keys, and reads them back to be sure of it.
//
// Only the keys that have to change are sent. A 0 in a write leaves that key
// alone, so the rest cannot be disturbed by a state that was read a moment ago.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - want: whether each key should be on, by its address
//
// Returns:
//   - the addresses that were switched, in order
//   - error if the scanner refuses, or does not show the change afterwards
func (s *snapshot) apply(ctx context.Context, client *device.Scanner, want map[address]bool) ([]address, error) {
	var changed []address
	for _, group := range s.groups {
		writes := make([]device.QuickKeyState, device.QuickKeyCount)
		var here []address
		for a, on := range want {
			state := device.QuickKeyDisabled
			if on {
				state = device.QuickKeyEnabled
			}
			if a.group() == group && s.stateAt(a) != state {
				writes[a.key()] = state
				here = append(here, a)
			}
		}
		if len(here) == 0 {
			continue
		}

		if err := write(ctx, client, group, writes); err != nil {
			return changed, refused("switching the quick keys", err)
		}
		if err := s.confirm(ctx, client, group, writes); err != nil {
			return changed, err
		}
		changed = append(changed, here...)
	}
	slices.SortFunc(changed, compare)
	return changed, nil
}

// confirm reads the keys under an address until they are as they were set.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//   - group: the address the keys are under
//   - writes: what was sent, in which an absent state means a key left alone
//
// Returns:
//   - error if they cannot be read, or are not as they were set once the polls run
//     out
func (s *snapshot) confirm(ctx context.Context, client *device.Scanner, group address, writes []device.QuickKeyState) error {
	var wrong []string
	for poll := 0; poll < checkPolls; poll++ {
		if err := s.readStates(ctx, client, group); err != nil {
			return err
		}
		wrong = nil
		for key, state := range writes {
			if state != device.QuickKeyAbsent && s.states[group][key] != state {
				wrong = append(wrong, string(group.with(key)))
			}
		}
		if len(wrong) == 0 {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(checkGap):
		}
	}
	return fmt.Errorf("the scanner accepted the change but still reports quick key %s as it was: "+
		"run \"radiocli quick-keys\" to see what is on", strings.Join(wrong, ", "))
}

// keys lists every key that can be switched.
//
// Returns:
//   - the addresses, in order
func (s *snapshot) keys() []address {
	var out []address
	for _, group := range s.groups {
		for key, state := range s.states[group] {
			if state != device.QuickKeyAbsent {
				out = append(out, group.with(key))
			}
		}
	}
	slices.SortFunc(out, compare)
	return out
}

// noteAbove warns about keys that were switched on underneath one that is off,
// which changes nothing the scanner does.
//
// Parameters:
//   - app: application context holding the stream to write to
//   - on: the keys that were asked to be on
func (s *snapshot) noteAbove(app *appcontext.App, on []address) {
	var said []address
	for _, a := range on {
		for above := a.group(); above != ""; above = above.group() {
			if s.stateAt(above) == device.QuickKeyDisabled && !slices.Contains(said, above) {
				said = append(said, above)
				app.Notef("Quick key %s is off, so nothing under it is scanned until it is on.\n", above)
			}
		}
	}
}

// renderSwitched reports what became of the keys.
//
// Parameters:
//   - app: application context holding the output format and the stream to write to
//   - s: the snapshot, as it is after the change
//   - named: the keys that were asked for
//   - changed: the keys that were switched
//
// Returns:
//   - error if the output cannot be written
func renderSwitched(app *appcontext.App, s *snapshot, named, changed []address) error {
	// Something switched without being named, as "only" does, is reported too.
	shown := slices.Concat(named, changed)
	slices.SortFunc(shown, compare)
	shown = slices.Compact(shown)

	out := make([]switched, 0, len(shown))
	for _, a := range shown {
		r := switched{Address: a, State: stateOff, Changed: slices.Contains(changed, a), Controls: []controlled{}}
		if s.stateAt(a) == device.QuickKeyEnabled {
			r.State = stateOn
		}
		for _, n := range s.at(a) {
			r.Controls = append(r.Controls, controlled{Kind: n.kind, Name: n.name})
		}
		out = append(out, r)
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, out)
	}
	for _, r := range out {
		names := make([]string, 0, len(r.Controls))
		for _, c := range r.Controls {
			names = append(names, fmt.Sprintf("%s %q", c.Kind, c.Name))
		}
		already := ""
		if !r.Changed {
			already = "already "
		}
		app.Printf("%s is %s%s: %s\n", r.Address, already, r.State, strings.Join(names, ", "))
	}
	return nil
}

// runOnly switches some keys on and the ones beside them off.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - keys: the keys to leave on
//
// Returns:
//   - error if the scanner cannot be reached or read, if a key cannot be switched,
//     or if the output cannot be written
func runOnly(ctx context.Context, app *appcontext.App, keys []address) error {
	client, s, err := start(ctx, app)
	if err != nil {
		return err
	}

	// Each key keeps itself and everything above it. Every level one of those is
	// on is narrowed to the ones kept there.
	var kept, narrowed []address
	for _, a := range keys {
		if err := s.usable(a); err != nil {
			return err
		}
		for at := a; at != ""; at = at.group() {
			kept = append(kept, at)
			if !slices.Contains(narrowed, at.group()) {
				narrowed = append(narrowed, at.group())
			}
		}
	}
	want := map[address]bool{}
	for _, a := range s.keys() {
		if slices.Contains(narrowed, a.group()) {
			want[a] = slices.Contains(kept, a)
		}
	}

	changed, err := s.apply(ctx, client, want)
	if err != nil {
		return err
	}
	if err := renderSwitched(app, s, keys, changed); err != nil {
		return err
	}

	var still []string
	for _, name := range s.builtIn {
		still = append(still, fmt.Sprintf("%q", name))
	}
	for _, n := range s.all() {
		above := address("")
		if n.parent != nil {
			above = n.parent.address()
		}
		if n.scanned && n.key == noKey && slices.Contains(narrowed, above) && (n.parent == nil || above != "") {
			still = append(still, n.label())
		}
	}
	if len(still) > 0 {
		app.Notef("Still scanned, because it has no quick key to switch off: %s\n", strings.Join(still, ", "))
	}
	return nil
}

// runSwitch switches the keys named, and with all the ones under them.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - keys: the keys named, which may be none when all is set
//   - all: whether to include everything under them, or every key when none is named
//   - to: what each key is switched to
//
// Returns:
//   - error if the scanner cannot be reached or read, if a key cannot be switched,
//     or if the output cannot be written
func runSwitch(ctx context.Context, app *appcontext.App, keys []address, all bool, to switcher) error {
	client, s, err := start(ctx, app)
	if err != nil {
		return err
	}

	for _, a := range keys {
		if err := s.usable(a); err != nil {
			return err
		}
	}
	named := keys
	if all {
		for _, a := range s.keys() {
			inside := len(keys) == 0 || slices.ContainsFunc(keys, func(above address) bool { return a.under(above) })
			if inside && !slices.Contains(named, a) {
				named = append(named, a)
			}
		}
		if len(named) == 0 {
			return errors.New("no quick key can be switched: nothing being scanned has one. " +
				"Assign one with \"radiocli quick-keys set\"")
		}
	}

	want := map[address]bool{}
	var on []address
	for _, a := range named {
		want[a] = to(s.stateAt(a) == device.QuickKeyEnabled)
		if want[a] {
			on = append(on, a)
		}
	}
	changed, err := s.apply(ctx, client, want)
	if err != nil {
		return err
	}
	if err := renderSwitched(app, s, named, changed); err != nil {
		return err
	}
	s.noteAbove(app, on)
	s.noteSilent(app)
	return nil
}

// start opens the scanner and takes a snapshot of its keys.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection
//
// Returns:
//   - the scanner
//   - the snapshot
//   - error if the scanner cannot be reached or read
func start(ctx context.Context, app *appcontext.App) (*device.Scanner, *snapshot, error) {
	client, err := app.Device(ctx)
	if err != nil {
		return nil, nil, err
	}
	s, err := read(ctx, client)
	return client, s, err
}

// usable checks that a key can be switched, and says why when it cannot.
//
// The scanner would answer OK either way and do nothing, so this is the only
// warning there is.
//
// Parameters:
//   - a: the key's address
//
// Returns:
//   - error if nothing has the key, or the scanner is not using it
func (s *snapshot) usable(a address) error {
	if s.stateAt(a) != device.QuickKeyAbsent {
		return nil
	}

	for _, l := range s.lists {
		if top := l.address(); top != "" && !l.scanned && (a == top || a.under(top)) {
			return fmt.Errorf("quick key %s is for %s, which is not being scanned, so the scanner will not switch it: "+
				"include the list with \"radiocli favorites scan\", then try again", top, l.label())
		}
	}
	if on := s.at(a); len(on) > 0 {
		return fmt.Errorf("quick key %s is for %s, which the scanner is not using: "+
			"it has nothing in it to scan yet", a, on[0].label())
	}
	return fmt.Errorf("nothing has quick key %s: run \"radiocli quick-keys\" to see the ones in use", a)
}

// write sends the states of the keys under one address.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - group: the address the keys are under
//   - states: the hundred states, in which an absent one leaves the key alone
//
// Returns:
//   - error if the exchange fails or the scanner refuses it
func write(ctx context.Context, client *device.Scanner, group address, states []device.QuickKeyState) error {
	switch at := group.numbers(); len(at) {
	case 0:
		return client.SetFavoriteQuickKeys(ctx, states)
	case 1:
		return client.SetSystemQuickKeys(ctx, at[0], states)
	default:
		return client.SetDepartmentQuickKeys(ctx, at[0], at[1], states)
	}
}

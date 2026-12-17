// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

// Package quickkeys implements the "quick-keys" command, which shows, assigns and
// switches the scanner's quick keys, along with its startup keys and search keys.
//
// A quick key is a number from 0 to 99 that switches part of the scanner's memory
// on and off. Lists, systems, and departments and sites each have their own
// hundred, so a key inside a list is only known by its whole path. That path is
// the address this command prints and takes: 5 is a list, 5.1 a system in it, and
// 5.1.2 a department or site in that.
//
// The protocol covers half of this. It reads which key everything is on, and it
// reads and switches the keys themselves. It cannot assign one, so that is done in
// the scanner's menus. The startup and search keys are only in the menus.
//
// The scanner is quiet about several things here, and each of them shaped the
// command:
//
//   - A switch it cannot make is answered OK and ignored. So every key is looked
//     up first, and read back afterwards.
//   - It does not report what is in a list it is not scanning. Such a list is
//     shown as not scanned rather than as empty.
//   - A system that is switched off when its list loses its key stays off, with
//     nothing left that could switch it on. The same goes for a department when
//     its system loses its key. So clearing a key switches on what is under it
//     first.
package quickkeys

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the quick-keys command, with its subcommands attached, bound to app.
//
// Parameters:
//   - app: application context the command reads its settings, output streams and
//     scanner connection from
//
// Returns:
//   - *cobra.Command that lists every quick key and whether it is on
func New(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use: "quick-keys",
		// Only reads the scanner's lists and key states, so it may run while
		// another command has the radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "Show every quick key and whether it is on",
		Long: "Quick-keys lists your favorites lists, the systems in them, and the departments\n" +
			"and sites in those, with the quick key each one is on and whether that key is\n" +
			"switched on.\n\n" +
			"A quick key is a number from 0 to 99 that switches part of the scanner's memory\n" +
			"on and off. It is written as a path: 5 is a list, 5.1 is a system in that list,\n" +
			"and 5.1.2 is a department or site in that system.\n\n" +
			"Use its subcommands to switch keys, to assign them, and to change the startup\n" +
			"keys and search keys. Listing changes nothing and does not stop the scanner\n" +
			"scanning.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Context(), app)
		},
	}

	cmd.AddCommand(
		newOn(app), newOff(app), newToggle(app), newOnly(app),
		newSet(app), newClear(app),
		newSave(app), newLoad(app), newSaved(app), newForget(app),
		newStartup(app), newSearch(app),
	)
	return cmd
}

// address returns the whole path to an entry's key.
//
// Returns:
//   - the address, or an empty one when the entry or anything above it has no key
func (n *node) address() address {
	if n.key == noKey {
		return ""
	}
	if n.parent == nil {
		return address("").with(n.key)
	}
	above := n.parent.address()
	if above == "" {
		return ""
	}
	return above.with(n.key)
}

// all lists every entry, each followed by what is in it.
//
// Returns:
//   - the entries, in the scanner's order
func (s *snapshot) all() []*node {
	var out []*node
	for _, l := range s.lists {
		out = append(out, l.tree()...)
	}
	return out
}

// at finds what a key switches.
//
// Parameters:
//   - a: the key's address
//
// Returns:
//   - the entries on that key, none when nothing is
func (s *snapshot) at(a address) []*node {
	var out []*node
	for _, n := range s.all() {
		if a != "" && n.address() == a {
			out = append(out, n)
		}
	}
	return out
}

// depth is how many levels are above an entry.
//
// Returns:
//   - 0 for a list, 1 for a system, and 2 for a department or a site
func (n *node) depth() int {
	depth := 0
	for at := n.parent; at != nil; at = at.parent {
		depth++
	}
	return depth
}

// describe writes an entry the way the tool reports it.
//
// Parameters:
//   - n: the entry
//
// Returns:
//   - the entry, with its key and what the key is doing
func (s *snapshot) describe(n *node) entry {
	e := entry{Kind: n.kind, Name: n.name, Index: n.index, Address: string(n.address()), State: s.state(n)}
	if n.parent != nil {
		e.In = n.parent.name
	} else {
		e.Scanned = &n.scanned
	}
	if n.key != noKey {
		e.QuickKey = strconv.Itoa(n.key)
	}
	return e
}

// find looks up the entry a command line named.
//
// Parameters:
//   - kind: what kind of entry it is
//   - want: its name, whatever the case, or its index
//
// Returns:
//   - the entry
//   - error if nothing of that kind has the name or index, if several have the
//     name, or if it is one of the scanner's built-in sources
func (s *snapshot) find(kind, want string) (*node, error) {
	var matched []*node
	for _, n := range s.all() {
		if n.kind != kind {
			continue
		}
		if catalog.IsIndex(want) && n.index == want {
			return n, nil
		}
		if strings.EqualFold(n.name, want) {
			matched = append(matched, n)
		}
	}

	switch {
	case len(matched) == 1:
		return matched[0], nil
	case len(matched) > 1:
		where := make([]string, 0, len(matched))
		for _, n := range matched {
			where = append(where, n.index+n.within())
		}
		return nil, fmt.Errorf("%d %ss are called %q: name one by its index instead: %s",
			len(matched), kind, want, strings.Join(where, ", "))
	case kind == kindList:
		return nil, fmt.Errorf("no favorites list is called %q: run \"radiocli favorites\" to see them. "+
			"The scanner's built-in sources have no quick keys", want)
	}

	var unread []string
	for _, l := range s.lists {
		if !l.scanned {
			unread = append(unread, fmt.Sprintf("%q", l.name))
		}
	}
	if len(unread) == 0 {
		return nil, fmt.Errorf("no %s is called %q: run \"radiocli quick-keys\" to see them", kind, want)
	}
	return nil, fmt.Errorf("no %s is called %q in the lists being scanned: the scanner does not say what is in "+
		"a list until it scans it, so include its list with \"radiocli favorites scan\" first. Not being scanned: %s",
		kind, want, strings.Join(unread, ", "))
}

// label names an entry in a message.
//
// Returns:
//   - the kind and the name, such as `system "GREENDALE"`
func (n *node) label() string { return fmt.Sprintf("%s %q", n.kind, n.name) }

// list finds the favorites list an entry is in.
//
// Returns:
//   - the list, which is the entry itself when it is one
func (n *node) list() *node {
	for n.parent != nil {
		n = n.parent
	}
	return n
}

// noteSilent says so when every list is switched off, because the scanner then
// sits there with nothing to scan.
//
// Parameters:
//   - app: application context holding the stream to write to
func (s *snapshot) noteSilent(app *appcontext.App) {
	if len(s.builtIn) > 0 {
		return
	}
	found := false
	for _, l := range s.lists {
		if !l.scanned {
			continue
		}
		if s.state(l) != stateOff {
			return
		}
		found = true
	}
	if found {
		app.Notef("\nEvery list being scanned is switched off, so the scanner has nothing to scan.\n")
	}
}

// parseKey reads a key number as it was typed.
//
// Parameters:
//   - typed: what was typed
//
// Returns:
//   - the key
//   - error if it is not a whole number from 0 to 99
func parseKey(typed string) (int, error) {
	key, err := strconv.Atoi(typed)
	if err != nil || key < 0 || key >= device.QuickKeyCount {
		return 0, fmt.Errorf("%q is not a quick key: want a number from 0 to %d", typed, device.QuickKeyCount-1)
	}
	return key, nil
}

// quickKey reads the key the scanner reports an entry on.
//
// Parameters:
//   - reported: the key as the scanner writes it, empty when there is none
//
// Returns:
//   - the key, or noKey when there is none
func quickKey(reported string) int {
	key, err := parseKey(strings.TrimSpace(reported))
	if err != nil {
		return noKey
	}
	return key
}

// read takes a snapshot of every entry and every key.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//
// Returns:
//   - the snapshot
//   - error if the scanner's lists or its key states cannot be read
func read(ctx context.Context, client *device.Scanner) (*snapshot, error) {
	s := &snapshot{states: map[address][]device.QuickKeyState{}}
	if err := s.readStates(ctx, client, ""); err != nil {
		return nil, err
	}

	lists, err := catalog.ReadFavorites(ctx, client)
	if err != nil {
		return nil, err
	}
	for _, l := range lists {
		if l.BuiltIn {
			if l.Monitored {
				s.builtIn = append(s.builtIn, l.Name)
			}
			continue
		}

		list := &node{kind: kindList, name: l.Name, index: l.Index, key: quickKey(l.QuickKey), scanned: l.Monitored}
		s.lists = append(s.lists, list)
		// The scanner answers for a list it is not scanning as though it were
		// empty, so there is nothing to be learned by asking.
		if !l.Monitored {
			continue
		}
		if err := readSystems(ctx, client, list); err != nil {
			return nil, err
		}
	}

	// Systems can share a key, and then they share the keys under it too, so the
	// groups are gathered before they are read rather than read as they are met.
	for _, n := range s.all() {
		a := n.address()
		if a == "" || a.depth() == levels || !n.scanned || slices.Contains(s.groups, a) {
			continue
		}
		if err := s.readStates(ctx, client, a); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// readStates reads what the keys under one address are doing.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//   - group: the address the keys are under
//
// Returns:
//   - error if the scanner will not report them
func (s *snapshot) readStates(ctx context.Context, client *device.Scanner, group address) error {
	var states []device.QuickKeyState
	var err error
	switch at := group.numbers(); len(at) {
	case 0:
		states, err = client.FavoriteQuickKeys(ctx)
	case 1:
		states, err = client.SystemQuickKeys(ctx, at[0])
	default:
		states, err = client.DepartmentQuickKeys(ctx, at[0], at[1])
	}
	if err != nil {
		return refused("reading the quick keys", err)
	}

	if !slices.Contains(s.groups, group) {
		s.groups = append(s.groups, group)
	}
	s.states[group] = states
	return nil
}

// readSystems reads the systems in a list, and the departments and sites in those.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read
//   - list: the list to read into
//
// Returns:
//   - error if any of it cannot be read
func readSystems(ctx context.Context, client *device.Scanner, list *node) error {
	add := func(parent *node, kind, name, index, key string) *node {
		n := &node{kind: kind, name: name, index: index, key: quickKey(key), scanned: true, parent: parent}
		parent.children = append(parent.children, n)
		return n
	}

	systems, err := catalog.ReadSystems(ctx, client, list.index)
	if err != nil {
		return err
	}
	for _, s := range systems {
		system := add(list, kindSystem, s.Name, s.Index, s.QuickKey)

		departments, err := catalog.ReadDepartments(ctx, client, s.Index)
		if err != nil {
			return err
		}
		for _, d := range departments {
			add(system, kindDepartment, d.Name, d.Index, d.QuickKey)
		}

		sites, err := catalog.ReadSites(ctx, client, s.Index)
		if err != nil {
			return err
		}
		for _, site := range sites {
			add(system, kindSite, site.Name, site.Index, site.QuickKey)
		}
	}
	return nil
}

// refused explains the one refusal the scanner gives for quick keys, and passes any
// other failure on.
//
// Parameters:
//   - doing: what was being done
//   - err: what went wrong
//
// Returns:
//   - error saying what to do about it
func refused(doing string, err error) error {
	if errors.Is(err, device.ErrRejected) {
		return fmt.Errorf("the scanner will not answer for its quick keys while it is in a menu, on the weather "+
			"channels or searching: run \"radiocli scan\", then try again: %w", err)
	}
	return fmt.Errorf("%s: %w", doing, err)
}

// runList reports every entry and its key.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//
// Returns:
//   - error if the scanner cannot be reached or read, or if the output cannot be
//     written
func runList(ctx context.Context, app *appcontext.App) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}
	s, err := read(ctx, client)
	if err != nil {
		return err
	}

	entries := make([]entry, 0)
	for _, n := range s.all() {
		entries = append(entries, s.describe(n))
	}
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, entries)
	}
	if len(entries) == 0 {
		app.Notef("The scanner reports no favorites lists, so there is nothing to have a quick key.\n")
		return nil
	}

	unread, inactive := false, false
	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tKIND\tQUICK KEY\tSTATE")
	for _, n := range s.all() {
		e := s.describe(n)
		key := e.Address
		if key == "" {
			key = e.QuickKey
		}
		state := e.State
		switch {
		case !n.scanned:
			state, unread = "not scanned", true
		case state == stateNone:
			state = ""
		case state == stateInactive:
			inactive = true
		}
		fmt.Fprintf(w, "%s%s\t%s\t%s\t%s\n", strings.Repeat("  ", n.depth()), render.Dash(e.Name), e.Kind,
			render.Dash(key), render.Dash(state))
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("writing the quick keys: %w", err)
	}

	if unread {
		app.Notef("\nThe scanner does not say what is in a list that is not scanned, so only the list itself is shown.\n")
	}
	if inactive {
		app.Notef("\nAn inactive key cannot be switched: something above it has no quick key, or it has nothing in it to scan.\n")
	}
	s.noteSilent(app)
	return nil
}

// state says what an entry's key is doing.
//
// Parameters:
//   - n: the entry
//
// Returns:
//   - "on", "off", "inactive" or "none"
func (s *snapshot) state(n *node) string {
	if n.key == noKey {
		return stateNone
	}
	switch s.stateAt(n.address()) {
	case device.QuickKeyEnabled:
		return stateOn
	case device.QuickKeyDisabled:
		return stateOff
	}
	return stateInactive
}

// stateAt looks up what one key is doing.
//
// Parameters:
//   - a: the key's address
//
// Returns:
//   - the state the scanner reports, which is absent when it reports none
func (s *snapshot) stateAt(a address) device.QuickKeyState {
	states, ok := s.states[a.group()]
	if a == "" || !ok {
		return device.QuickKeyAbsent
	}
	return states[a.key()]
}

// tree lists an entry and everything in it.
//
// Returns:
//   - the entry, then each thing in it followed by what is in that
func (n *node) tree() []*node {
	out := []*node{n}
	for _, c := range n.children {
		out = append(out, c.tree()...)
	}
	return out
}

// within says what an entry is in, for a message.
//
// Returns:
//   - the parent in brackets with a space before it, or nothing for a list
func (n *node) within() string {
	if n.parent == nil {
		return ""
	}
	return fmt.Sprintf(" (in %q)", n.parent.name)
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newSet returns the "quick-keys set" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that puts an entry on a quick key
func newSet(app *appcontext.App) *cobra.Command {
	var share bool

	cmd := &cobra.Command{
		Use:   "set <list|system|department|site> <name> <key>",
		Short: "Put something on a quick key",
		Long: "Set puts a favorites list, system, department or site on a quick key, or moves it\n" +
			"to a different one. The key is a single number from 0 to 99.\n\n" +
			"The scanner switches the key on as it does this. A key can be shared by systems\n" +
			"in one list, or by departments and sites in one system, and then it switches\n" +
			"them all together. Pass --share to allow that. Lists cannot share a key.\n\n" +
			"A key works only when everything above it has one too: a system cannot be\n" +
			"switched until its list has a key.\n\n" +
			"This walks the scanner's menus, which stops it scanning for a moment, and reads\n" +
			"the key back afterwards.",
		Args: cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := parseKind(args[0])
			if err != nil {
				return err
			}
			key, err := parseKey(args[2])
			if err != nil {
				return err
			}
			return runSet(cmd.Context(), app, kind, args[1], key, share)
		},
	}

	cmd.Flags().BoolVar(&share, "share", false, "use the key even if something beside it already has it")
	return cmd
}

// byIndex finds the entry that was changed in a later reading.
//
// Parameters:
//   - n: the entry, from an earlier reading
//
// Returns:
//   - the same entry as it is in this one, or nil when it is not there
func (s *snapshot) byIndex(n *node) *node {
	for _, now := range s.all() {
		if now.kind == n.kind && now.index == n.index {
			return now
		}
	}
	return nil
}

// free finds the lowest key nothing beside an entry is on.
//
// Parameters:
//   - n: the entry looking for a key
//
// Returns:
//   - what to say about it at the end of a refusal
func (s *snapshot) free(n *node) string {
	for key := 0; key < device.QuickKeyCount; key++ {
		if len(s.sharing(n, key)) == 0 {
			return fmt.Sprintf("the lowest free one is %d", key)
		}
	}
	return "there are none free"
}

// noteKeyless says so when a key cannot be switched yet, because something above
// it has none.
//
// Parameters:
//   - app: application context holding the stream to write to
//   - n: the entry whose key was assigned
func (s *snapshot) noteKeyless(app *appcontext.App, n *node) {
	for above := n.parent; above != nil; above = above.parent {
		if above.key == noKey {
			app.Notef("It cannot be switched until the %s has a quick key as well: "+
				"radiocli quick-keys set %s %s <key>\n", above.label(), above.kind, strconv.Quote(above.name))
		}
	}
	if !n.list().scanned {
		app.Notef("The list is not being scanned, so its key does nothing until it is.\n")
	}
}

// parseKind reads a kind of entry as it was typed.
//
// Parameters:
//   - typed: what was typed
//
// Returns:
//   - the kind
//   - error if it is not one of the four
func parseKind(typed string) (string, error) {
	kind := strings.ToLower(typed)
	if !slices.Contains(kinds, kind) {
		return "", fmt.Errorf("%q cannot have a quick key: want %s", typed, strings.Join(kinds, ", "))
	}
	return kind, nil
}

// runSet puts one entry on a key and confirms it took.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - kind: what kind of entry it is
//   - name: the entry's name or index
//   - key: the key to put it on
//   - share: whether to use the key even if something beside it has it
//
// Returns:
//   - error if the scanner cannot be reached or read, if the entry is not found, if
//     the key is taken, if the menus cannot be walked, or if the key is not there
//     afterwards
func runSet(ctx context.Context, app *appcontext.App, kind, name string, key int, share bool) error {
	client, s, err := start(ctx, app)
	if err != nil {
		return err
	}
	n, err := s.find(kind, name)
	if err != nil {
		return err
	}

	beside := s.sharing(n, key)
	if len(beside) > 0 && n.key != key {
		taken := fmt.Sprintf("quick key %d already belongs to %s", key, beside[0].label())
		if kind == kindList {
			return fmt.Errorf("%s, and lists cannot share one: pick another, and %s", taken, s.free(n))
		}
		if !share {
			return fmt.Errorf("%s: pass --share to switch them together, or pick another, and %s", taken, s.free(n))
		}
	}
	var wasOff []string
	for _, other := range beside {
		if s.state(other) == stateOff {
			wasOff = append(wasOff, other.label())
		}
	}

	was := change{Was: s.describe(n).QuickKey}
	if n.key != key {
		if err := assign(ctx, client, n, key, share); err != nil {
			return fmt.Errorf("putting %s on quick key %d: %w", n.label(), key, err)
		}
		if s, err = read(ctx, client); err != nil {
			return err
		}
		now := s.byIndex(n)
		if now == nil || now.key != key {
			return fmt.Errorf("the scanner does not show %s on quick key %d afterwards: "+
				"run \"radiocli quick-keys\" to see what it is on", n.label(), key)
		}
		n = now
	} else {
		wasOff = nil
	}

	was.entry = s.describe(n)
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, was)
	}

	at := was.Address
	if at == "" {
		at = was.QuickKey
	}
	switch {
	case was.Was == was.QuickKey:
		app.Printf("The %s is already on quick key %s.\n", n.label(), at)
	case was.Was == "":
		app.Printf("The %s is on quick key %s.\n", n.label(), at)
	default:
		app.Printf("The %s is on quick key %s. It was on %s.\n", n.label(), at, was.Was)
	}
	if len(wasOff) > 0 {
		app.Notef("Assigning a key switches it on, so this is on again too: %s\n", strings.Join(wasOff, ", "))
	}
	s.noteKeyless(app, n)
	return nil
}

// sharing finds what else is on a key that one switch would change together with an
// entry.
//
// Departments and sites draw on the same hundred keys. The scanner warns about two
// departments on one key and says nothing about a department and a site, but both
// are switched together all the same.
//
// Parameters:
//   - n: the entry
//   - key: the key
//
// Returns:
//   - the entries beside it that are on that key
func (s *snapshot) sharing(n *node, key int) []*node {
	beside := s.lists
	if n.parent != nil {
		beside = n.parent.children
	}
	var out []*node
	for _, other := range beside {
		if other != n && other.key == key {
			out = append(out, other)
		}
	}
	return out
}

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

// newClear returns the "quick-keys clear" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that takes quick keys away
func newClear(app *appcontext.App) *cobra.Command {
	var all, yes bool

	cmd := &cobra.Command{
		Use:   "clear [<list|system|department|site> <name>]",
		Short: "Take something off its quick key",
		Long: "Clear takes a favorites list, system, department or site off its quick key. It is\n" +
			"then scanned whenever what it is in is scanned.\n\n" +
			"With --all it clears everything inside as well, and with --all on its own it\n" +
			"clears every quick key. Both of those need --yes.\n\n" +
			"Anything under the key that is switched off is switched on first. The scanner\n" +
			"would otherwise go on skipping it, with no key left to switch it on again.\n\n" +
			"This walks the scanner's menus, a few seconds for each key, and stops it scanning\n" +
			"while it does. Nothing but the quick key is removed.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && all {
				return nil
			}
			return cobra.ExactArgs(2)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runClear(cmd.Context(), app, "", "", all, yes)
			}
			kind, err := parseKind(args[0])
			if err != nil {
				return err
			}
			return runClear(cmd.Context(), app, kind, args[1], all, yes)
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "clear everything inside as well, or every quick key when nothing is named")
	cmd.Flags().BoolVar(&yes, "yes", false, "go ahead and clear them, with --all")
	return cmd
}

// rescue switches on everything that clearing a key would leave off for good.
//
// A key can only be reached through the ones above it, so once those are gone the
// scanner goes on skipping whatever was off and offers no way to say otherwise.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - targets: the entries about to lose their keys
//
// Returns:
//   - the keys that were switched on, in order
//   - error if they cannot be switched
func (s *snapshot) rescue(ctx context.Context, client *device.Scanner, targets []*node) ([]address, error) {
	want := map[address]bool{}
	for _, n := range targets {
		for _, inside := range n.tree()[1:] {
			if s.state(inside) == stateOff {
				want[inside.address()] = true
			}
		}
	}

	rescued, err := s.apply(ctx, client, want)
	if err != nil {
		return nil, fmt.Errorf("nothing was cleared: %w", err)
	}
	return rescued, nil
}

// runClear takes entries off their keys and confirms they are off.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - kind: what kind of entry was named, empty when none was
//   - name: the entry's name or index
//   - all: whether to clear everything inside it too, or everything there is
//   - yes: whether the caller has agreed to clearing more than one
//
// Returns:
//   - error if the scanner cannot be reached or read, if the entry is not found, if
//     all was passed without yes, if the menus cannot be walked, or if a key is
//     still there afterwards
func runClear(ctx context.Context, app *appcontext.App, kind, name string, all, yes bool) error {
	client, s, err := start(ctx, app)
	if err != nil {
		return err
	}

	within := s.lists
	if kind != "" {
		n, err := s.find(kind, name)
		if err != nil {
			return err
		}
		within = []*node{n}
	}
	var targets []*node
	for _, n := range within {
		for _, inside := range n.tree() {
			if inside.key != noKey && (all || inside == n) {
				targets = append(targets, inside)
			}
		}
	}
	// What is inside goes first, while its own key can still be found by the
	// path to it.
	slices.Reverse(targets)

	if len(targets) > 0 && all && !yes {
		return fmt.Errorf("this takes away %d quick keys and cannot be undone: pass --yes to go ahead", len(targets))
	}

	rescued, err := s.rescue(ctx, client, targets)
	if err != nil {
		return err
	}

	cleared := make([]change, 0, len(targets))
	for i, n := range targets {
		if err := assign(ctx, client, n, noKey, false); err != nil {
			return fmt.Errorf("clearing the quick key of %s, with %d of %d done: %w", n.label(), i, len(targets), err)
		}
		cleared = append(cleared, change{entry: entry{Kind: n.kind, Name: n.name, Index: n.index}, Was: strconv.Itoa(n.key)})
	}

	if len(targets) > 0 {
		if s, err = read(ctx, client); err != nil {
			return err
		}
	}
	var left []string
	for i, n := range targets {
		now := s.byIndex(n)
		if now == nil || now.key != noKey {
			left = append(left, n.label())
			continue
		}
		cleared[i].entry = s.describe(now)
	}
	if len(left) > 0 {
		return fmt.Errorf("the scanner still shows a quick key afterwards on %s: "+
			"run \"radiocli quick-keys\" to see it", strings.Join(left, ", "))
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, cleared)
	}
	if len(targets) == 0 {
		app.Notef("There is no quick key to clear.\n")
		return nil
	}
	for _, c := range cleared {
		app.Printf("Cleared quick key %s from %s %q.\n", c.Was, c.Kind, c.Name)
	}
	if len(rescued) > 0 {
		names := make([]string, 0, len(rescued))
		for _, a := range rescued {
			names = append(names, string(a))
		}
		app.Notef("Switched on first, so that nothing is left off with no key to switch it on: %s\n",
			strings.Join(names, ", "))
	}
	for _, n := range targets {
		if n.kind == kindList && !n.scanned {
			app.Notef("The list %q is not being scanned, so what is in it could not be checked. If something in it "+
				"was switched off, it stays off until the list has a quick key again.\n", n.name)
		}
	}
	return nil
}

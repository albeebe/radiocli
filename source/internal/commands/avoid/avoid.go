// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

// Package avoid implements the "avoid" command, which tells the scanner to skip
// a system, department, site or channel, and lists what it is skipping.
//
// The scanner's reply to an avoid cannot be trusted on its own. It answers OK to
// an index nothing is stored under, and changes nothing. So the entry is looked
// up first, which refuses an index that does not exist, and read back afterwards,
// which is what the success message is based on.
//
// Temporary is the default because the mistake is cheaper. A channel avoided
// permanently and forgotten about is silent for good, and nothing on the scanner's
// screen says why.
package avoid

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// New returns the avoid command, with its system, department, site and channel
// subcommands attached, bound to app.
//
// Parameters:
//   - app: application context the command reads its settings, output streams and
//     scanner connection from
//
// Returns:
//   - *cobra.Command that lists what is avoided
func New(app *appcontext.App) *cobra.Command {
	cmd := &cobra.Command{
		Use: "avoid",
		// Only reads the scanner's lists, so it may run while another
		// command has the radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "List what the scanner is told to skip",
		Long: "Avoid lists every system, department, site and channel in your favorites lists\n" +
			"that the scanner has been told to skip, and whether that is until it restarts\n" +
			"or until it is undone.\n\n" +
			"Use its subcommands to skip something, or with --off to stop skipping it.\n\n" +
			"What is avoided in the scanner's built-in database is not listed, and neither\n" +
			"are frequencies avoided during a search. Listing changes nothing and does not\n" +
			"stop the scanner scanning.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Context(), app)
		},
	}

	cmd.AddCommand(newSystem(app), newDepartment(app), newSite(app), newChannel(app))
	return cmd
}

// newChannel returns the "avoid channel" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that avoids one channel, or stops avoiding it
func newChannel(app *appcontext.App) *cobra.Command {
	return newKind(app, "channel <department> <channel>", "Skip one channel",
		"Channel tells the scanner to skip one channel.\n\n"+
			"The department comes first because channel names are not unique: a scanner can\n"+
			"hold several channels called DISPATCH, one per department, and naming the\n"+
			"channel alone would not say which.", 2,
		func(args []string) lookup { return findChannel(args[0], args[1]) })
}

// newDepartment returns the "avoid department" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that avoids one department, or stops avoiding it
func newDepartment(app *appcontext.App) *cobra.Command {
	return newKind(app, "department <department>", "Skip one department",
		"Department tells the scanner to skip one department and every channel in it.", 1,
		func(args []string) lookup { return findDepartment(args[0]) })
}

// newKind builds one of the four subcommands, which differ in what they look up
// and in nothing else.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//   - use: the usage line, without its flags
//   - short: the one line description
//   - long: what the subcommand does, before the part they all share
//   - count: how many arguments it takes
//   - look: turns the arguments into a way to find the entry
//
// Returns:
//   - *cobra.Command carrying the --off and --permanent flags
func newKind(app *appcontext.App, use, short, long string, count int, look func([]string) lookup) *cobra.Command {
	var opts options

	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long: long + "\n\n" +
			"It is skipped until the scanner restarts, unless --permanent is given, which\n" +
			"skips it until it is undone. --off undoes either one.\n\n" +
			"The scanner keeps scanning. Its list is read back afterwards to confirm the\n" +
			"change. The scanner refuses this while it is in a menu.",
		Args: cobra.ExactArgs(count),
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.off && opts.permanent {
				return errors.New("--off and --permanent ask for opposite things: pass one of them")
			}
			return runSet(cmd.Context(), app, look(args), opts)
		},
	}

	cmd.Flags().BoolVar(&opts.off, "off", false, "stop skipping it")
	cmd.Flags().BoolVar(&opts.permanent, "permanent", false, "skip it until it is undone, not only until a restart")
	return cmd
}

// newSite returns the "avoid site" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that avoids one site, or stops avoiding it
func newSite(app *appcontext.App) *cobra.Command {
	return newKind(app, "site <site>", "Skip one site of a trunked system",
		"Site tells the scanner to skip one site of a trunked system. Only trunked\n"+
			"systems have sites.", 1,
		func(args []string) lookup { return findSite(args[0]) })
}

// newSystem returns the "avoid system" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that avoids one system, or stops avoiding it
func newSystem(app *appcontext.App) *cobra.Command {
	return newKind(app, "system <system>", "Skip one system",
		"System tells the scanner to skip one system and everything in it.", 1,
		func(args []string) lookup { return findSystem(args[0]) })
}

// avoided turns the scanner's word for a state into this tool's.
//
// Parameters:
//   - word: the state as the scanner writes it
//
// Returns:
//   - "off", "temporary" or "permanent", or the scanner's own word when it is
//     none of the three it is known to use
func avoided(word string) string {
	switch word {
	case scannerOff:
		return avoidedOff
	case scannerTemporary:
		return avoidedTemporary
	case scannerPermanent:
		return avoidedPermanent
	}
	return word
}

// collect reads everything that is avoided in the favorites lists.
//
// Something inside an avoided system is listed only when it is avoided itself.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to read from
//
// Returns:
//   - the avoided entries, each system followed by what is avoided inside it
//   - error if any of the lists cannot be read
func collect(ctx context.Context, client *device.Scanner) ([]entry, error) {
	var all []entry
	add := func(kind, name, index, in, word string) {
		if state := avoided(word); state != avoidedOff {
			all = append(all, entry{Kind: kind, Name: name, Index: index, In: in, Avoided: state})
		}
	}

	systems, err := catalog.EverySystem(ctx, client)
	if err != nil {
		return nil, err
	}
	for _, s := range systems {
		add(kindSystem, s.Name, s.Index, "", s.Avoid)

		sites, err := catalog.ReadSites(ctx, client, s.Index)
		if err != nil {
			return nil, err
		}
		for _, site := range sites {
			add(kindSite, site.Name, site.Index, s.Name, site.Avoid)
		}

		departments, err := catalog.ReadDepartments(ctx, client, s.Index)
		if err != nil {
			return nil, err
		}
		for _, d := range departments {
			add(kindDepartment, d.Name, d.Index, s.Name, d.Avoid)

			channels, err := catalog.ReadChannels(ctx, client, d.Index)
			if err != nil {
				return nil, err
			}
			for _, c := range channels {
				add(kindChannel, c.Name, c.Index, d.Name, c.Avoid)
			}
		}
	}
	return all, nil
}

// findChannel returns a lookup for one channel of a department.
//
// Parameters:
//   - department: the department's name or index
//   - channel: the channel's name or index
//
// Returns:
//   - lookup that finds it
func findChannel(department, channel string) lookup {
	return func(ctx context.Context, client *device.Scanner) (found, error) {
		d, _, err := catalog.FindDepartment(ctx, client, department)
		if err != nil {
			return found{}, err
		}
		c, err := catalog.FindChannel(ctx, client, d.Index, channel)
		if err != nil {
			return found{}, err
		}

		target := device.ConventionalChannel(c.Index)
		if c.Talkgroup != "" {
			target = device.TalkgroupChannel(c.Index)
		}
		return found{
			entry:  entry{Kind: kindChannel, Name: c.Name, Index: c.Index, In: d.Name, Avoided: avoided(c.Avoid)},
			target: target,
			reread: func(ctx context.Context) (string, error) {
				now, err := catalog.FindChannel(ctx, client, d.Index, c.Index)
				return now.Avoid, err
			},
		}, nil
	}
}

// findDepartment returns a lookup for one department.
//
// Parameters:
//   - want: the department's name or index
//
// Returns:
//   - lookup that finds it
func findDepartment(want string) lookup {
	return func(ctx context.Context, client *device.Scanner) (found, error) {
		d, s, err := catalog.FindDepartment(ctx, client, want)
		if err != nil {
			return found{}, err
		}
		return found{
			entry:  entry{Kind: kindDepartment, Name: d.Name, Index: d.Index, In: s.Name, Avoided: avoided(d.Avoid)},
			target: device.Department(d.Index, s.Index),
			reread: func(ctx context.Context) (string, error) {
				now, _, err := catalog.FindDepartment(ctx, client, d.Index)
				return now.Avoid, err
			},
		}, nil
	}
}

// findSite returns a lookup for one site.
//
// Parameters:
//   - want: the site's name or index
//
// Returns:
//   - lookup that finds it
func findSite(want string) lookup {
	return func(ctx context.Context, client *device.Scanner) (found, error) {
		site, s, err := catalog.FindSite(ctx, client, want)
		if err != nil {
			return found{}, err
		}
		return found{
			entry:  entry{Kind: kindSite, Name: site.Name, Index: site.Index, In: s.Name, Avoided: avoided(site.Avoid)},
			target: device.SiteTarget(site.Index),
			reread: func(ctx context.Context) (string, error) {
				now, _, err := catalog.FindSite(ctx, client, site.Index)
				return now.Avoid, err
			},
		}, nil
	}
}

// findSystem returns a lookup for one system.
//
// Parameters:
//   - want: the system's name or index
//
// Returns:
//   - lookup that finds it
func findSystem(want string) lookup {
	return func(ctx context.Context, client *device.Scanner) (found, error) {
		s, err := catalog.FindSystem(ctx, client, want)
		if err != nil {
			return found{}, err
		}
		return found{
			entry:  entry{Kind: kindSystem, Name: s.Name, Index: s.Index, Avoided: avoided(s.Avoid)},
			target: device.System(s.Index),
			reread: func(ctx context.Context) (string, error) {
				now, err := catalog.FindSystem(ctx, client, s.Index)
				return now.Avoid, err
			},
		}, nil
	}
}

// runList reports everything that is avoided.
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

	all, err := collect(ctx, client)
	if err != nil {
		return err
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, all)
	}
	if len(all) == 0 {
		app.Notef("Nothing in your favorites lists is being avoided.\n")
		return nil
	}

	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "KIND\tNAME\tIN\tAVOIDED")
	for _, e := range all {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Kind, render.Dash(e.Name), render.Dash(e.In), e.Avoided)
	}
	return w.Flush()
}

// runSet avoids one entry, or stops avoiding it, and confirms it took.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - look: finds the entry to change
//   - opts: what to change it to
//
// Returns:
//   - error if the scanner cannot be reached, if the entry is not found, if the
//     scanner refuses, or if its list does not show the change afterwards
func runSet(ctx context.Context, app *appcontext.App, look lookup, opts options) error {
	client, err := app.Device(ctx)
	if err != nil {
		return err
	}

	f, err := look(ctx, client)
	if err != nil {
		return err
	}

	mode, want := device.AvoidTemporary, avoidedTemporary
	switch {
	case opts.off:
		mode, want = device.AvoidStop, avoidedOff
	case opts.permanent:
		mode, want = device.AvoidPermanent, avoidedPermanent
	}

	if err := client.Avoid(ctx, f.target, mode); err != nil {
		if errors.Is(err, device.ErrRejected) {
			return fmt.Errorf("the scanner would not change %s %q, which it refuses while it is in a menu: "+
				"run \"radiocli scan\", then try again", f.entry.Kind, f.entry.Name)
		}
		return fmt.Errorf("changing %s %q: %w", f.entry.Kind, f.entry.Name, err)
	}

	if f.entry.Avoided, err = settled(ctx, f, want); err != nil {
		return fmt.Errorf("reading %s %q back: %w", f.entry.Kind, f.entry.Name, err)
	}
	if f.entry.Avoided != want {
		return fmt.Errorf("the scanner accepted the change to %s %q but still reports it as %q: "+
			"run \"radiocli avoid\" to see what it is skipping", f.entry.Kind, f.entry.Name, f.entry.Avoided)
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, f.entry)
	}
	switch want {
	case avoidedOff:
		app.Printf("No longer avoiding %s %q.\n", f.entry.Kind, f.entry.Name)
	case avoidedPermanent:
		app.Printf("Avoiding %s %q until it is undone.\n", f.entry.Kind, f.entry.Name)
	default:
		app.Printf("Avoiding %s %q until the scanner restarts.\n", f.entry.Kind, f.entry.Name)
	}
	return nil
}

// settled reads an entry's state until it is the one asked for.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - f: the entry to read
//   - want: the state to wait for
//
// Returns:
//   - the last state read, which is want when the change took
//   - error if the entry cannot be read, or if the context ends
func settled(ctx context.Context, f found, want string) (string, error) {
	state := ""
	for poll := 0; poll < checkPolls; poll++ {
		word, err := f.reread(ctx)
		if err != nil {
			return "", err
		}
		if state = avoided(word); state == want {
			return state, nil
		}

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(checkGap):
		}
	}
	return state, nil
}

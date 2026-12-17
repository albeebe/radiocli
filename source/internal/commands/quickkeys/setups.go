// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/render"
	"github.com/spf13/cobra"
)

// newForget returns the "quick-keys forget" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings and output streams
//     from
//
// Returns:
//   - *cobra.Command that deletes a saved setup
func newForget(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "forget <name>",
		Short: "Delete a saved setup",
		Long: "Forget deletes a setup that \"quick-keys save\" stored on this computer.\n\n" +
			"It needs no scanner, and changes nothing on one.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runForget(app, args[0])
		},
	}
}

// newLoad returns the "quick-keys load" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that switches every key back to how it was saved
func newLoad(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use:   "load <name>",
		Short: "Switch the quick keys to a saved setup",
		Long: "Load switches every quick key to how it was when \"quick-keys save\" stored it.\n\n" +
			"A setup knows keys by their numbers. A key in it that the scanner is not using\n" +
			"now is passed over and named, and a key that is not in it is left as it is and\n" +
			"named too.\n\n" +
			"The scanner keeps scanning. The keys are read back afterwards to confirm the\n" +
			"change.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLoad(cmd.Context(), app, args[0])
		},
	}
}

// newSave returns the "quick-keys save" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings, output streams
//     and scanner connection from
//
// Returns:
//   - *cobra.Command that stores how every key is switched
func newSave(app *appcontext.App) *cobra.Command {
	var replace bool

	cmd := &cobra.Command{
		Use:   "save <name>",
		Short: "Remember which quick keys are on",
		Long: "Save stores which quick keys are on and which are off, under a name, so that\n" +
			"\"quick-keys load\" can switch them all back later.\n\n" +
			"It is stored on this computer, beside the config file, because the scanner has\n" +
			"nowhere to keep it. It covers the keys in the lists being scanned, and does not\n" +
			"cover which lists those are or what is on each key.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(args[0]) == "" {
				return errors.New("the name is empty: want a name to save the setup under")
			}
			return runSave(cmd.Context(), app, args[0], replace)
		},
	}

	cmd.Flags().BoolVar(&replace, "replace", false, "save over a setup that already has the name")
	return cmd
}

// newSaved returns the "quick-keys saved" subcommand.
//
// Parameters:
//   - app: application context the subcommand reads its settings and output streams
//     from
//
// Returns:
//   - *cobra.Command that lists the saved setups
func newSaved(app *appcontext.App) *cobra.Command {
	return &cobra.Command{
		Use: "saved",
		// Only reads a file on this computer, so it may run while another
		// command has the radio. See appcontext.OnlyReads.
		Annotations: map[string]string{appcontext.OnlyReads: "true"},
		Short:       "List the saved setups",
		Long: "Saved lists the setups that \"quick-keys save\" stored on this computer, and what\n" +
			"each one switches on and off.\n\n" +
			"It needs no scanner.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSaved(app)
		},
	}
}

// get finds a saved setup.
//
// Parameters:
//   - name: the name it was saved as
//
// Returns:
//   - the setup
//   - error if there is none by that name
func (f *setups) get(name string) (setup, error) {
	if got, ok := f.Setups[name]; ok {
		return got, nil
	}
	if len(f.Setups) == 0 {
		return setup{}, fmt.Errorf("no setup is called %q: none have been saved. "+
			"Save one with \"radiocli quick-keys save\"", name)
	}
	var names []string
	for _, have := range slices.Sorted(maps.Keys(f.Setups)) {
		names = append(names, fmt.Sprintf("%q", have))
	}
	return setup{}, fmt.Errorf("no setup is called %q: the saved ones are %s", name, strings.Join(names, ", "))
}

// join writes addresses for a person to read.
//
// Parameters:
//   - all: the addresses
//
// Returns:
//   - the addresses with commas between them
func join(all []address) string {
	out := make([]string, 0, len(all))
	for _, a := range all {
		out = append(out, string(a))
	}
	return strings.Join(out, ", ")
}

// readSetups reads the saved setups.
//
// A file that cannot be understood is an error rather than an empty start. Saving
// over it would throw away setups that might still be rescued.
//
// Parameters:
//   - app: application context saying where the config file is
//
// Returns:
//   - the setups, which are empty when nothing has been saved yet
//   - the path of the file
//   - error if the file cannot be located, read or understood
func readSetups(app *appcontext.App) (*setups, string, error) {
	config, err := app.Config.Location()
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(filepath.Dir(config), setupsFile)

	f := &setups{Version: setupsVersion, Setups: map[string]setup{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, path, nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("reading the saved setups: %w", err)
	}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, "", fmt.Errorf("%s is damaged: fix it, or delete it to start again: %w", path, err)
	}
	if f.Version != setupsVersion {
		return nil, "", fmt.Errorf("%s was written by a different version of radiocli: "+
			"update radiocli, or delete it to start again", path)
	}
	if f.Setups == nil {
		f.Setups = map[string]setup{}
	}
	return f, path, nil
}

// runForget deletes a saved setup.
//
// Parameters:
//   - app: application context holding the output format and the streams to write to
//   - name: the name it was saved as
//
// Returns:
//   - error if there is none by that name, or the file cannot be read or written
func runForget(app *appcontext.App, name string) error {
	f, path, err := readSetups(app)
	if err != nil {
		return err
	}
	if _, err := f.get(name); err != nil {
		return err
	}
	delete(f.Setups, name)
	if err := f.write(path); err != nil {
		return err
	}
	return render.Changed(app, render.Mutation{Action: "deleted", Kind: "quick key setup", Name: name}, "deleted "+name)
}

// runLoad switches every key to how it was saved.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - name: the name the setup was saved as
//
// Returns:
//   - error if there is none by that name, if the scanner cannot be reached or read,
//     if none of its keys are in use, if the keys cannot be switched, or if the
//     output cannot be written
func runLoad(ctx context.Context, app *appcontext.App, name string) error {
	f, _, err := readSetups(app)
	if err != nil {
		return err
	}
	want, err := f.get(name)
	if err != nil {
		return err
	}
	client, s, err := start(ctx, app)
	if err != nil {
		return err
	}

	// A map of its own, because a key the scanner is not using would be answered
	// OK and then fail the read back.
	use := map[address]bool{}
	var missing, extra []address
	for _, a := range slices.SortedFunc(maps.Keys(want.Keys), compare) {
		if s.stateAt(a) == device.QuickKeyAbsent {
			missing = append(missing, a)
			continue
		}
		use[a] = want.Keys[a]
	}
	for _, a := range s.keys() {
		if _, ok := want.Keys[a]; !ok {
			extra = append(extra, a)
		}
	}
	if len(use) == 0 {
		return fmt.Errorf("the scanner is not using any of the quick keys in %q: "+
			"include their lists with \"radiocli favorites scan\", then try again", name)
	}

	changed, err := s.apply(ctx, client, use)
	if err != nil {
		return err
	}
	if err := renderSwitched(app, s, slices.SortedFunc(maps.Keys(use), compare), changed); err != nil {
		return err
	}
	if len(missing) > 0 {
		app.Notef("Passed over, because the scanner is not using these quick keys now: %s\n", join(missing))
	}
	if len(extra) > 0 {
		app.Notef("Left as they are, because the setup does not include them: %s\n", join(extra))
	}
	s.noteSilent(app)
	return nil
}

// runSave stores how every key is switched.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - app: application context holding the scanner connection, the output format
//     and the streams to write to
//   - name: the name to save it as
//   - replace: whether to save over one that already has the name
//
// Returns:
//   - error if the name is taken, if the scanner cannot be reached or read, if there
//     is no key to save, or if the file cannot be read or written
func runSave(ctx context.Context, app *appcontext.App, name string, replace bool) error {
	f, path, err := readSetups(app)
	if err != nil {
		return err
	}
	if _, ok := f.Setups[name]; ok && !replace {
		return fmt.Errorf("a setup called %q is already saved: pass --replace to save over it", name)
	}
	_, s, err := start(ctx, app)
	if err != nil {
		return err
	}

	keep := setup{Saved: time.Now().Truncate(time.Second), Keys: map[address]bool{}}
	for _, a := range s.keys() {
		keep.Keys[a] = s.stateAt(a) == device.QuickKeyEnabled
	}
	if len(keep.Keys) == 0 {
		return errors.New("there is nothing to save: nothing being scanned has a quick key. " +
			"Assign one with \"radiocli quick-keys set\"")
	}
	f.Setups[name] = keep
	if err := f.write(path); err != nil {
		return err
	}

	summary := summarize(name, keep)
	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, summary)
	}
	app.Printf("Saved %q: %d on, %d off.\n", name, len(summary.On), len(summary.Off))
	return nil
}

// runSaved lists the saved setups.
//
// Parameters:
//   - app: application context holding the output format and the streams to write to
//
// Returns:
//   - error if the file cannot be read, or the output cannot be written
func runSaved(app *appcontext.App) error {
	f, _, err := readSetups(app)
	if err != nil {
		return err
	}
	out := make([]setupSummary, 0, len(f.Setups))
	for _, name := range slices.Sorted(maps.Keys(f.Setups)) {
		out = append(out, summarize(name, f.Setups[name]))
	}

	if app.Config.Output == appcontext.OutputJSON {
		return render.JSON(app.Stdout, out)
	}
	if len(out) == 0 {
		app.Notef("No quick key setups have been saved.\n")
		return nil
	}
	w := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSAVED\tON\tOFF")
	for _, s := range out {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", s.Name, s.Saved.Local().Format("2006-01-02 15:04"),
			render.Dash(join(s.On)), render.Dash(join(s.Off)))
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("writing the saved setups: %w", err)
	}
	return nil
}

// summarize writes a setup the way the tool reports it.
//
// Parameters:
//   - name: the name it is saved as
//   - s: the setup
//
// Returns:
//   - the setup with its keys split into the ones it switches on and off
func summarize(name string, s setup) setupSummary {
	out := setupSummary{Name: name, Saved: s.Saved, On: []address{}, Off: []address{}}
	for _, a := range slices.SortedFunc(maps.Keys(s.Keys), compare) {
		if s.Keys[a] {
			out.On = append(out.On, a)
		} else {
			out.Off = append(out.Off, a)
		}
	}
	return out
}

// write saves the setups.
//
// The file is written whole under another name and then moved into place, so that
// being interrupted cannot leave half of one behind.
//
// Parameters:
//   - path: the file to write
//
// Returns:
//   - error if it cannot be written
func (f *setups) write(path string) error {
	// Text, times and numbers always encode, so there is no failure to report.
	data, _ := json.MarshalIndent(f, "", "  ")

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("saving the setups: %w", err)
	}
	next := path + ".new"
	if err := os.WriteFile(next, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("saving the setups: %w", err)
	}
	if err := os.Rename(next, path); err != nil {
		return fmt.Errorf("saving the setups: %w", err)
	}
	return nil
}

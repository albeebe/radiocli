// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

package audio

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/audioin"
	"github.com/albeebe/radiocli/internal/terminal"
)

// chooseInput settles which sound input the scanner is on, asking when the
// remembered one is missing or was never named, and remembers the answer.
//
// It asks even when there is only one. On a laptop that one is the built-in
// microphone, and settling on it unasked would play the room. Only the person
// who ran the cable knows where it goes, so nothing is guessed from the names
// either.
//
// Parameters:
//   - ctx: context that ends the question when it is cancelled
//   - app: the application context whose config is read and written, and whose
//     streams the question is asked on
//
// Returns:
//   - error if no input could be settled on, listing the inputs when there was
//     nobody to ask; nil once app.Config.AudioInput is attached
func chooseInput(ctx context.Context, app *appcontext.App) error {
	problem := "no sound input has been chosen"
	if name := app.Config.AudioInput; name != "" {
		_, err := resolveSource(name)
		if !errors.Is(err, audioin.ErrNoSource) {
			return err
		}
		problem = fmt.Sprintf("the sound input %q is not attached", name)
	}

	sources, err := listSources()
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return fmt.Errorf("%s, and this computer has none to choose from: "+
			"connect a sound card or an audio interface", problem)
	}

	if !typedByPerson(app.Stdin, app.Stdout, app.Stderr) {
		var names strings.Builder
		for _, s := range sources {
			fmt.Fprintf(&names, "\n  %s", s.Name)
		}
		return fmt.Errorf("%s: name the one the scanner is plugged into with\n"+
			"  radiocli config set audio-input \"<sound input>\"\n"+
			"The sound inputs are:%s", problem, names.String())
	}

	if app.Config.AudioInput != "" {
		app.Notef("The sound input %q is not attached.\n", app.Config.AudioInput)
	}
	app.Notef("Which sound input is the scanner plugged into?\n")
	for i, s := range sources {
		app.Notef("  %d. %s\n", i+1, s.Name)
	}

	question := fmt.Sprintf("Choose 1-%d: ", len(sources))
	if len(sources) == 1 {
		question = "Type 1 to use it, or press Ctrl-C to stop: "
	}

	var at int
	for at < 1 || at > len(sources) {
		answer, err := terminal.Ask(ctx, app.Stdin, app.Stderr, question, 0)
		if err != nil {
			return fmt.Errorf("choosing a sound input: %w", err)
		}
		// Anything that is not a number is 0, which is asked about again.
		at, _ = strconv.Atoi(strings.TrimSpace(answer))
	}

	// Two inputs can share a name, and then the name cannot say which was meant.
	// Better found out now than remembered.
	name, err := resolveSource(sources[at-1].Name)
	if err != nil {
		return err
	}
	if err := app.Config.Update(func(c *appcontext.Config) { c.AudioInput = name }); err != nil {
		return fmt.Errorf("remembering the sound input: %w", err)
	}
	app.Notef("Remembered. To change it, run \"radiocli config set audio-input\".\n\n")
	return nil
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/audioin"
	"github.com/albeebe/radiocli/internal/terminal"
)

// Test_chooseInput tests the chooseInput function with 100% coverage.
//
// Coverage: 100% (11 test cases covering all branches)
//
// Test cases:
//   - Attached: a remembered input that is there is used without asking
//   - CannotTell: a remembered name that is refused for another reason
//   - Chosen: the answer is remembered, after asking again about a bad one
//   - Missing: a remembered input that is gone is asked about again
//   - OnlyOne: a single input is still asked about
//   - Script: nobody is asked, and the error lists the names
//   - NoInputs: there is nothing to choose from
//   - CannotList: the audio system cannot be asked
//   - NoAnswer: the input ends before an answer
//   - SharedName: an input that cannot be told from another is not remembered
//   - CannotSave: the config file cannot be written
func Test_chooseInput(t *testing.T) {
	both := []audioin.Source{{Name: "Cubilux CB5 Line In"}, {Name: "MacBook Pro Microphone"}}

	// person returns an App with nothing remembered and somebody at the
	// terminal, who types answers, and the screen they see.
	person := func(t *testing.T, found []audioin.Source, answers string) (*appcontext.App, *bytes.Buffer) {
		t.Helper()
		app := listenerApp(t)
		app.Config.AudioInput = ""
		app.Stdin = strings.NewReader(answers)
		screen := &bytes.Buffer{}
		app.Stderr = screen
		typedByPerson = func(io.Reader, ...io.Writer) bool { return true }
		fakeSources(t, found, nil)
		return app, screen
	}

	// remembered checks what the config file holds, which is what counts.
	remembered := func(t *testing.T, app *appcontext.App, want string) {
		t.Helper()
		saved, err := app.Config.Saved()
		if err != nil {
			t.Fatal(err)
		}
		if saved.AudioInput != want {
			t.Errorf("the file holds %q, want %q", saved.AudioInput, want)
		}
	}

	t.Run("Attached", func(t *testing.T) {
		app, screen := person(t, both, "")
		app.Config.AudioInput = both[0].Name
		if err := chooseInput(context.Background(), app); err != nil || screen.Len() > 0 {
			t.Errorf("choosing gave %v and said %q, want silence", err, screen)
		}
	})

	t.Run("CannotTell", func(t *testing.T) {
		app, _ := person(t, both, "1\n")
		app.Config.AudioInput = both[0].Name
		resolveSource = func(string) (string, error) { return "", audioin.ErrAmbiguousSource }
		if err := chooseInput(context.Background(), app); !errors.Is(err, audioin.ErrAmbiguousSource) {
			t.Errorf("choosing gave %v, want the name refused", err)
		}
	})

	t.Run("Chosen", func(t *testing.T) {
		app, screen := person(t, both, "\nmic\n0\n3\n 2 \n")
		if err := chooseInput(context.Background(), app); err != nil {
			t.Fatalf("choosing: %v", err)
		}
		if app.Config.AudioInput != both[1].Name {
			t.Errorf("this run uses %q, want %q", app.Config.AudioInput, both[1].Name)
		}
		remembered(t, app, both[1].Name)
		if !strings.Contains(screen.String(), "  1. Cubilux CB5 Line In\n  2. MacBook Pro Microphone\n") {
			t.Errorf("the screen says %q, want both numbered", screen)
		}
		if got := strings.Count(screen.String(), "Choose 1-2: "); got != 5 {
			t.Errorf("it was asked %d times, want 5", got)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		app, screen := person(t, both, "1\n")
		app.Config.AudioInput = "Unplugged"
		resolveSource = func(name string) (string, error) {
			if name == "Unplugged" {
				return "", audioin.ErrNoSource
			}
			return name, nil
		}
		if err := chooseInput(context.Background(), app); err != nil {
			t.Fatalf("choosing: %v", err)
		}
		if !strings.Contains(screen.String(), `"Unplugged" is not attached`) {
			t.Errorf("the screen says %q, want why it is asking", screen)
		}
		remembered(t, app, both[0].Name)
	})

	t.Run("OnlyOne", func(t *testing.T) {
		app, screen := person(t, both[1:], "1\n")
		if err := chooseInput(context.Background(), app); err != nil {
			t.Fatalf("choosing: %v", err)
		}
		if !strings.Contains(screen.String(), "Type 1 to use it") {
			t.Errorf("the screen says %q, want it asked about", screen)
		}
	})

	t.Run("Script", func(t *testing.T) {
		app, screen := person(t, both, "1\n")
		typedByPerson = func(io.Reader, ...io.Writer) bool { return false }
		err := chooseInput(context.Background(), app)
		if err == nil || !strings.Contains(err.Error(), "config set audio-input") ||
			!strings.Contains(err.Error(), "\n  Cubilux CB5 Line In\n  MacBook Pro Microphone") {
			t.Errorf("choosing gave %v, want the setting and every name", err)
		}
		if screen.Len() > 0 {
			t.Errorf("a script was asked %q", screen)
		}
		remembered(t, app, "")
	})

	t.Run("NoInputs", func(t *testing.T) {
		app, _ := person(t, nil, "1\n")
		if err := chooseInput(context.Background(), app); err == nil || !strings.Contains(err.Error(), "none to choose from") {
			t.Errorf("choosing gave %v, want it to say there are none", err)
		}
	})

	t.Run("CannotList", func(t *testing.T) {
		app, _ := person(t, nil, "")
		fakeSources(t, nil, errors.New("no audio system"))
		if err := chooseInput(context.Background(), app); err == nil {
			t.Error("an input was chosen with none listed")
		}
	})

	t.Run("NoAnswer", func(t *testing.T) {
		app, _ := person(t, both, "")
		if err := chooseInput(context.Background(), app); !errors.Is(err, terminal.ErrNoAnswer) {
			t.Errorf("choosing gave %v, want no answer", err)
		}
	})

	t.Run("SharedName", func(t *testing.T) {
		app, _ := person(t, both, "1\n")
		resolveSource = func(string) (string, error) { return "", audioin.ErrAmbiguousSource }
		if err := chooseInput(context.Background(), app); !errors.Is(err, audioin.ErrAmbiguousSource) {
			t.Errorf("choosing gave %v, want the name refused", err)
		}
		remembered(t, app, "")
	})

	t.Run("CannotSave", func(t *testing.T) {
		app, _ := person(t, both, "1\n")
		app.Config.Path = t.TempDir()
		if err := chooseInput(context.Background(), app); err == nil || !strings.Contains(err.Error(), "remembering") {
			t.Errorf("choosing gave %v, want the failure to save", err)
		}
	})
}

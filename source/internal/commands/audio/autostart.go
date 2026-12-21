// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

package audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/audiofeed"
	"github.com/albeebe/radiocli/internal/broker"
)

// buildDaemonCommand returns the command that runs "radiocli daemon" for the
// scanner and sound input this invocation is using.
//
// The program is the one running now, so the daemon always speaks the same
// protocol as the command that started it.
//
// Parameters:
//   - app: the application context holding the scanner, the remembered sound
//     input and the config file, which are all passed on
//   - channel: the side of the cable to take, as audiofeed.ParseChannel gave it
//
// Returns:
//   - the command, not yet started
//   - error if the path of the running program cannot be found
func buildDaemonCommand(app *appcontext.App, channel string) (*exec.Cmd, error) {
	exe, err := executable()
	if err != nil {
		return nil, fmt.Errorf("finding the program to start a daemon with: %w", err)
	}

	args := []string{"daemon", "--exit-with-parent",
		"--device", app.Config.Device,
		"--audio", app.Config.AudioInput,
		"--audio-channel", channel}
	if app.Config.Path != "" {
		args = append(args, "--config", app.Config.Path)
	}
	return exec.Command(exe, args...), nil
}

// openOrStart opens the audio to listen to, starting a daemon first when there
// is none and a sound input is remembered to start one with.
//
// Parameters:
//   - ctx: context that ends the audio, and any wait for a daemon, when it is
//     cancelled
//   - app: the application context holding the scanner and the remembered input
//   - input: the sound input to open directly, empty to go through a daemon
//   - channel: the side of the cable to take, as audiofeed.ParseChannel gave it
//
// Returns:
//   - a channel of frames, closed when the audio ends
//   - the name of the sound input the audio is coming from
//   - a function releasing the audio and any daemon started for it, nil when
//     there is an error
//   - error if the audio cannot be reached and no daemon could be started
//
// Errors:
//   - broker.ErrNoDaemon: when there is no daemon and no sound input remembered
func openOrStart(ctx context.Context, app *appcontext.App, input, channel string) (
	<-chan audiofeed.Frame, string, func(), error) {

	frames, _, source, closeAudio, err := openAudio(ctx, app, input, channel, false)
	if err == nil {
		return frames, source, closeAudio, nil
	}
	if !errors.Is(err, broker.ErrNoDaemon) {
		return nil, "", nil, err
	}
	if app.Config.AudioInput == "" {
		return nil, "", nil, fmt.Errorf("%w.\n"+
			"Or remember the sound input, and \"audio listen\" starts a daemon itself:\n"+
			"  radiocli config set audio-input \"<sound input>\"", err)
	}

	d, err := startDaemon(ctx, app, channel)
	if err != nil {
		return nil, "", nil, err
	}

	frames, _, source, closeAudio, err = openAudio(ctx, app, "", channel, false)
	if err != nil {
		d.stop()
		// The daemon comes up without audio when the input is not attached, and
		// says so only in its own output, so that is where the reason is.
		return nil, "", nil, fmt.Errorf("%w\nThe daemon started for this said:\n%s", err, d.said())
	}

	return frames, source, func() {
		// In this order, because the daemon goes only once nothing is connected.
		closeAudio()
		d.stop()
	}, nil
}

// startDaemon starts a daemon holding the scanner and the remembered sound
// input, and waits until it answers.
//
// The daemon runs with --exit-with-parent and this process holds its stdin
// open. However this process ends, the pipe closes with it, and the daemon goes
// once nothing else is connected. It is put out of reach of the terminal's
// Ctrl-C for the same reason: that would end it under anything else that had
// joined it.
//
// Parameters:
//   - ctx: context that ends the wait when it is cancelled
//   - app: the application context holding the scanner and the remembered input
//   - channel: the side of the cable to take, as audiofeed.ParseChannel gave it
//
// Returns:
//   - the running daemon, for the caller to stop
//   - error if it could not be started, stopped before it answered, or did not
//     answer in time, or if ctx was cancelled first
func startDaemon(ctx context.Context, app *appcontext.App, channel string) (*ownDaemon, error) {
	cmd, err := daemonCommand(app, channel)
	if err != nil {
		return nil, err
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("starting a daemon: %w", err)
	}

	// A file rather than a pipe back here. The daemon can outlive this process
	// when something else is using it, and writing to a pipe nobody holds the
	// other end of would kill it.
	log, err := os.CreateTemp("", "radiocli-daemon-*.log")
	if err != nil {
		stdin.Close()
		return nil, fmt.Errorf("starting a daemon: %w", err)
	}
	defer log.Close()
	cmd.Stderr = log
	detach(cmd)

	d := &ownDaemon{cmd: cmd, stdin: stdin, log: log.Name(), exited: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		stdin.Close()
		os.Remove(d.log)
		return nil, fmt.Errorf("starting a daemon: %w", err)
	}
	go func() {
		_ = cmd.Wait()
		close(d.exited)
	}()

	app.Notef("Starting a daemon to hold %q. It stops when nothing is using it.\n", app.Config.AudioInput)

	deadline := time.After(daemonReadyTimeout)
	for {
		// Asked for its greeting rather than for audio, so that looking does
		// not open the sound card.
		if client, err := broker.Dial(app.Config.Device); err == nil {
			client.Close()
			return d, nil
		}

		select {
		case <-ctx.Done():
			d.stop()
			return nil, ctx.Err()
		case <-d.exited:
			d.stop()
			return nil, fmt.Errorf("the daemon started for this stopped at once:\n%s", d.said())
		case <-deadline:
			// Killed rather than asked, since it never got as far as answering
			// and so nothing else can be using it.
			_ = cmd.Process.Kill()
			d.stop()
			return nil, fmt.Errorf("the daemon started for this did not answer within %s:\n%s",
				daemonReadyTimeout, d.said())
		case <-time.After(daemonPollInterval):
		}
	}
}

// said returns what the daemon had written when it was last looked at.
//
// Returns:
//   - the daemon's own messages, without the space around them
func (d *ownDaemon) said() string {
	if d.heard == "" {
		text, _ := os.ReadFile(d.log)
		d.heard = strings.TrimSpace(string(text))
	}
	return d.heard
}

// stop lets go of the daemon, and gives it a moment to leave.
//
// It is never killed here. A daemon still running after the wait is one that
// something else has joined, and it goes by itself when that has finished.
func (d *ownDaemon) stop() {
	d.stdin.Close()
	select {
	case <-d.exited:
	case <-time.After(daemonStopTimeout):
	}

	// Read before the file goes, because the caller may still want to say why.
	d.said()
	os.Remove(d.log)
}

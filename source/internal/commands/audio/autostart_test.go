// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/21/2026

package audio

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/audiofeed"
	"github.com/albeebe/radiocli/internal/broker"
)

// helperEnv names the environment variable that tells TestHelperProcess which
// stand-in daemon to play.
const helperEnv = "RADIOCLI_TEST_DAEMON_MODE"

// listenerApp returns an App with a scanner named, a sound input remembered,
// and a socket directory and timings of its own.
//
// Parameters:
//   - t: the test everything is put back at the end of
//
// Returns:
//   - the App
func listenerApp(t *testing.T) *appcontext.App {
	t.Helper()
	sockets(t)

	ready, poll, stop := daemonReadyTimeout, daemonPollInterval, daemonStopTimeout
	t.Cleanup(func() {
		daemonReadyTimeout, daemonPollInterval, daemonStopTimeout = ready, poll, stop
	})
	daemonReadyTimeout = 10 * time.Second
	daemonPollInterval = 5 * time.Millisecond
	daemonStopTimeout = 10 * time.Second

	resolve, typed := resolveSource, typedByPerson
	t.Cleanup(func() { resolveSource, typedByPerson = resolve, typed })
	resolveSource = func(name string) (string, error) { return name, nil }
	typedByPerson = func(io.Reader, ...io.Writer) bool { return false }

	app, _, _ := recorderApp()
	app.Config.Path = filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(app.Config.Path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.Config.Device = "/dev/example-autostart"
	app.Config.AudioInput = "Cubilux CB5 Line In"
	return app
}

// noLogsLeft fails the test if a daemon's log file was left behind.
//
// Parameters:
//   - t: the test whose temporary directory is looked in
func noLogsLeft(t *testing.T) {
	t.Helper()
	left, _ := filepath.Glob(filepath.Join(os.TempDir(), "radiocli-daemon-*.log"))
	if len(left) > 0 {
		t.Errorf("%q was left behind", left)
	}
}

// stubDaemon has a daemon started as something else, and puts the real one back
// at the end of the test.
//
// Parameters:
//   - t: the test the real command is restored at the end of
//   - build: what to start instead
func stubDaemon(t *testing.T, build func() (*exec.Cmd, error)) {
	t.Helper()
	original := daemonCommand
	t.Cleanup(func() { daemonCommand = original })
	daemonCommand = func(*appcontext.App, string) (*exec.Cmd, error) { return build() }
}

// stubMode has a daemon started as this test binary, playing one stand-in.
//
// Parameters:
//   - t: the test the real command is restored at the end of
//   - mode: which stand-in, as TestHelperProcess reads it
func stubMode(t *testing.T, mode string) {
	t.Helper()
	stubDaemon(t, func() (*exec.Cmd, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperEnv+"="+mode)
		return cmd, nil
	})
}

// TestHelperProcess is not a test. It is the stand-in daemon the tests here
// start, and does nothing in an ordinary run.
func TestHelperProcess(t *testing.T) {
	switch os.Getenv(helperEnv) {
	case "refuses":
		os.Stderr.WriteString("in use by another radiocli")
		os.Exit(1)
	case "leaves":
		// Goes when its starter does, as a daemon nothing else has joined.
		os.Stderr.WriteString("No audio: no such input")
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	case "stays":
		// Outlasts its starter, as a daemon something else has joined.
		time.Sleep(time.Minute)
		os.Exit(0)
	}
}

// Test_buildDaemonCommand tests the buildDaemonCommand function with 100%
// coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - Named: the scanner, the input and the channel are all passed on
//   - Config: a config file that was named is passed on too
//   - NoProgram: the running program cannot be found
func Test_buildDaemonCommand(t *testing.T) {
	want := []string{"daemon", "--exit-with-parent", "--device", "/dev/example-autostart",
		"--audio", "Cubilux CB5 Line In", "--audio-channel", "left"}

	// Verify that the daemon is told everything this command knows.
	t.Run("Named", func(t *testing.T) {
		app := listenerApp(t)
		app.Config.Path = ""

		cmd, err := buildDaemonCommand(app, "left")
		if err != nil {
			t.Fatalf("building the command: %v", err)
		}
		if got := cmd.Args[1:]; !slices.Equal(got, want) {
			t.Errorf("the arguments are %q, want %q", got, want)
		}
	})

	// Verify that the daemon reads the same settings as this command.
	t.Run("Config", func(t *testing.T) {
		app := listenerApp(t)
		app.Config.Path = "scanner.json"

		cmd, err := buildDaemonCommand(app, "left")
		if err != nil {
			t.Fatalf("building the command: %v", err)
		}
		if got, want := cmd.Args[1:], append(slices.Clone(want), "--config", "scanner.json"); !slices.Equal(got, want) {
			t.Errorf("the arguments are %q, want %q", got, want)
		}
	})

	// Verify that not knowing what to run is reported.
	t.Run("NoProgram", func(t *testing.T) {
		original := executable
		t.Cleanup(func() { executable = original })
		executable = func() (string, error) { return "", errors.New("no path") }

		if _, err := buildDaemonCommand(listenerApp(t), "left"); err == nil || !strings.Contains(err.Error(), "no path") {
			t.Errorf("building gave %v, want the failure to find the program", err)
		}
	})
}

// Test_openOrStart tests the openOrStart function with 100% coverage.
//
// Coverage: 100% (6 test cases covering all branches)
//
// Test cases:
//   - AlreadyRunning: a daemon that is there is used and none is started
//   - NothingChosen: no daemon is started without an input to give it
//   - InputFails: a failure that is not a missing daemon starts nothing
//   - CannotStart: a daemon that will not start is reported
//   - Starts: a daemon is started, listened to, and let go of
//   - NoAudio: a daemon with no audio is reported with its own reason
func Test_openOrStart(t *testing.T) {
	audio := broker.Response{Type: broker.TypeAudio, Format: formatPCM, Rate: 48000,
		Channels: 1, Source: "Line In"}
	refuse := func() (*exec.Cmd, error) { return nil, errors.New("a daemon was started") }

	// Verify that a daemon somebody else started is simply used.
	t.Run("AlreadyRunning", func(t *testing.T) {
		app := listenerApp(t)
		stubDaemon(t, refuse)
		daemon{hello: hello(), reply: audio}.serve(t, app.Config.Device)

		_, _, done, err := openOrStart(context.Background(), app, "", audiofeed.ChannelAuto)
		if err != nil {
			t.Fatalf("opening the audio: %v", err)
		}
		done()
	})

	// Verify that not settling on an input ends it there.
	t.Run("NothingChosen", func(t *testing.T) {
		app := listenerApp(t)
		app.Config.AudioInput = ""
		fakeSources(t, nil, errors.New("no audio system"))
		stubDaemon(t, refuse)

		_, _, _, err := openOrStart(context.Background(), app, "", audiofeed.ChannelAuto)
		if err == nil || !strings.Contains(err.Error(), "no audio system") {
			t.Errorf("opening gave %v, want the failure to choose", err)
		}
	})

	// Verify that --input failing is not answered by starting a daemon.
	t.Run("InputFails", func(t *testing.T) {
		app := listenerApp(t)
		stubDaemon(t, refuse)
		fakeStart(t, "", errors.New("the input is already open"))

		_, _, _, err := openOrStart(context.Background(), app, "Line In", audiofeed.ChannelAuto)
		if err == nil || !strings.Contains(err.Error(), "already open") {
			t.Errorf("opening gave %v, want the input's own failure", err)
		}
	})

	// Verify that the reason a daemon would not start is what is reported.
	t.Run("CannotStart", func(t *testing.T) {
		app := listenerApp(t)
		stubDaemon(t, refuse)

		_, _, _, err := openOrStart(context.Background(), app, "", audiofeed.ChannelAuto)
		if err == nil || !strings.Contains(err.Error(), "a daemon was started") {
			t.Errorf("opening gave %v, want the failure to start", err)
		}
	})

	// Verify the whole path, ending with nothing left behind.
	t.Run("Starts", func(t *testing.T) {
		app := listenerApp(t)
		serveOnStart(t, app, daemon{hello: hello(), reply: audio})

		_, source, done, err := openOrStart(context.Background(), app, "", audiofeed.ChannelAuto)
		if err != nil {
			t.Fatalf("opening the audio: %v", err)
		}
		if source != "Line In" {
			t.Errorf("the audio is from %q, want what the daemon named", source)
		}
		done()
		noLogsLeft(t)
	})

	// Verify that a daemon holding no audio is reported with what it said, since
	// the refusal alone does not say the input is missing.
	t.Run("NoAudio", func(t *testing.T) {
		app := listenerApp(t)
		serveOnStart(t, app, daemon{hello: hello(),
			reply: broker.Response{Type: broker.TypeError, Error: "not holding a sound input"}})

		_, _, _, err := openOrStart(context.Background(), app, "", audiofeed.ChannelAuto)
		if err == nil || !strings.Contains(err.Error(), "No audio: no such input") {
			t.Errorf("opening gave %v, want the daemon's own reason", err)
		}
		noLogsLeft(t)
	})
}

// serveOnStart has starting a daemon bring up d, beside a process that leaves
// when it is let go of.
//
// Parameters:
//   - t: the test it is all cleaned up at the end of
//   - app: the App naming the scanner d is reached by
//   - d: what answers once the daemon has been started
func serveOnStart(t *testing.T, app *appcontext.App, d daemon) {
	t.Helper()
	stubMode(t, "leaves")
	build := daemonCommand
	stubDaemon(t, func() (*exec.Cmd, error) {
		d.serve(t, app.Config.Device)
		return build(app, "")
	})
}

// Test_startDaemon tests the startDaemon function with 100% coverage.
//
// Coverage: 100% (6 test cases covering what Test_openOrStart does not)
//
// Test cases:
//   - StdinTaken: the pipe that keeps the daemon alive cannot be made
//   - NoLog: there is nowhere to put what the daemon says
//   - WillNotRun: the program cannot be run
//   - Refuses: a daemon that stops at once is reported with its reason
//   - NeverAnswers: a daemon that never answers is killed
//   - Cancelled: being stopped ends the wait
func Test_startDaemon(t *testing.T) {
	// Verify that a daemon is not started without the pipe.
	t.Run("StdinTaken", func(t *testing.T) {
		stubDaemon(t, func() (*exec.Cmd, error) {
			return &exec.Cmd{Path: os.Args[0], Stdin: strings.NewReader("")}, nil
		})
		if _, err := startDaemon(context.Background(), listenerApp(t), ""); err == nil {
			t.Error("a daemon was started with no pipe to hold")
		}
	})

	// Verify that having nowhere to write is reported.
	t.Run("NoLog", func(t *testing.T) {
		app := listenerApp(t)
		stubMode(t, "leaves")
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

		if _, err := startDaemon(context.Background(), app, ""); err == nil {
			t.Error("a daemon was started with nowhere to write")
		}
	})

	// Verify that a program that will not run is reported and tidied up after.
	t.Run("WillNotRun", func(t *testing.T) {
		app := listenerApp(t)
		stubDaemon(t, func() (*exec.Cmd, error) { return exec.Command("/nonexistent/radiocli"), nil })

		if _, err := startDaemon(context.Background(), app, ""); err == nil {
			t.Error("a program that does not exist was started")
		}
		noLogsLeft(t)
	})

	// Verify that a daemon refused the scanner passes on why.
	t.Run("Refuses", func(t *testing.T) {
		app := listenerApp(t)
		stubMode(t, "refuses")

		_, err := startDaemon(context.Background(), app, "")
		if err == nil || !strings.Contains(err.Error(), "in use by another radiocli") {
			t.Errorf("starting gave %v, want what the daemon said", err)
		}
		noLogsLeft(t)
	})

	// Verify that a daemon which never answers is not left holding the scanner.
	t.Run("NeverAnswers", func(t *testing.T) {
		app := listenerApp(t)
		daemonReadyTimeout = 20 * time.Millisecond
		stubMode(t, "stays")

		began := time.Now()
		_, err := startDaemon(context.Background(), app, "")
		if err == nil || !strings.Contains(err.Error(), "did not answer") {
			t.Errorf("starting gave %v, want it to have given up", err)
		}
		if time.Since(began) >= daemonStopTimeout {
			t.Error("the daemon was waited for rather than killed")
		}
	})

	// Verify that stopping the command does not wait for the daemon to answer.
	t.Run("Cancelled", func(t *testing.T) {
		app := listenerApp(t)
		stubMode(t, "leaves")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		if _, err := startDaemon(ctx, app, ""); !errors.Is(err, context.Canceled) {
			t.Errorf("starting gave %v, want it cancelled", err)
		}
	})
}

// Test_ownDaemon_stop tests the stop method with 100% coverage.
//
// Coverage: 100% (1 test case covering what Test_openOrStart does not)
//
// Test cases:
//   - StillInUse: a daemon something else has joined is left running
func Test_ownDaemon_stop(t *testing.T) {
	// Verify that letting go is not killing, since what joined the daemon may
	// be halfway through a recording.
	t.Run("StillInUse", func(t *testing.T) {
		app := listenerApp(t)
		daemonStopTimeout = 100 * time.Millisecond
		daemon{hello: hello()}.serve(t, app.Config.Device)
		stubMode(t, "stays")

		d, err := startDaemon(context.Background(), app, "")
		if err != nil {
			t.Fatalf("starting the daemon: %v", err)
		}
		t.Cleanup(func() {
			_ = d.cmd.Process.Kill()
			<-d.exited
		})

		d.stop()
		select {
		case <-d.exited:
			t.Error("the daemon was ended while something else was using it")
		default:
		}
	})
}

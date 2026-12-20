// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package update

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// offering is a computer where v0.1.1 is out, v0.1.0 is installed, and a person
// has just typed "radiocli status -v".
type offering struct {
	app      *appcontext.App
	screen   *bytes.Buffer // What the person sees
	exe      string        // The installed program
	ran      []string      // What was run to install the update
	replaced []string      // The program and arguments that took over
}

// newOffering builds an offering, with nothing real left for it to reach.
//
// Parameters:
//   - t: the test every change is tied to
//   - typed: what the person types, across all the questions
//
// Returns:
//   - the offering, which records what the code under test does
func newOffering(t *testing.T, typed string) *offering {
	t.Helper()

	pretendPlatform(t, "darwin", "arm64")
	pretendVersion(t, "v0.1.0")
	releaseServer(t, "v0.1.1", "")
	for _, name := range append([]string{"TERM"}, unattended...) {
		t.Setenv(name, "")
	}

	app, _, screen := newApp(t)
	app.Stdin = strings.NewReader(typed)
	// Resolved, because that is how the code under test reports it, and the
	// temporary directory on a Mac is behind a link.
	exe, err := filepath.EvalSymlinks(installedProgram(t))
	if err != nil {
		t.Fatal(err)
	}
	o := &offering{app: app, screen: screen, exe: exe}
	pretendExecutable(t, o.exe)

	cache := t.TempDir()
	wasCache, wasTyped, wasRun, wasReplace, wasArgs :=
		userCacheDir, typedByPerson, runProgram, replaceProcess, os.Args
	t.Cleanup(func() {
		userCacheDir, typedByPerson, runProgram, replaceProcess, os.Args =
			wasCache, wasTyped, wasRun, wasReplace, wasArgs
	})
	userCacheDir = func() (string, error) { return cache, nil }
	typedByPerson = func(io.Reader, ...io.Writer) bool { return true }
	runProgram = func(argv []string) error { o.ran = argv; return nil }
	replaceProcess = func(exe string, argv, _ []string) error {
		o.replaced = append([]string{exe}, argv...)
		return nil
	}
	os.Args = []string{"radiocli", "status", "-v"}
	return o
}

// TestOffer tests offering an update in front of a command.
//
// Coverage: 100% (15 test cases covering all branches)
//
// Test cases:
//   - Continues: the update is installed and the command handed to it
//   - Stops: the update is installed and the command is not run
//   - InputEnds: no answer about continuing is not a yes
//   - Declined: saying no runs the command and says how to stop the question
//   - NobodyAnswers: silence runs the command
//   - CtrlC: Ctrl-C at the first question gives up on the command
//   - CtrlCInstalling: so does Ctrl-C during the install
//   - CtrlCAfterwards: and at the last question
//   - InstallFails: a failed update can still go on to the command
//   - NeedsSudo: the sudo line is shown before it is run
//   - CannotInstall: an update that cannot be started runs the command
//   - CannotRestart: a new version that will not start is reported
//   - OnceADay: a second command the same day is not asked
//   - NothingNewer: somebody up to date is told nothing
//   - Unwelcome: an unattended command asks GitHub nothing
func TestOffer(t *testing.T) {
	// Verify the whole path, including that the command is carried over as typed
	t.Run("Continues", func(t *testing.T) {
		o := newOffering(t, "y\n\n")

		if err := Offer(context.Background(), o.app, "status"); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if want := []string{o.exe, "update"}; !slices.Equal(o.ran, want) {
			t.Errorf("expected %q to be run, got: %q", want, o.ran)
		}
		if want := []string{o.exe, "radiocli", "status", "-v"}; !slices.Equal(o.replaced, want) {
			t.Errorf("expected %q to take over, got: %q", want, o.replaced)
		}
		for _, part := range []string{
			"radiocli v0.1.1 is available. You have v0.1.0.",
			`Continue with "radiocli status -v"? [Y/n]`,
		} {
			if !strings.Contains(o.screen.String(), part) {
				t.Errorf("expected %q on the screen, got: %q", part, o.screen.String())
			}
		}
	})

	// Verify that updating and leaving it there is possible
	t.Run("Stops", func(t *testing.T) {
		o := newOffering(t, "yes\nn\n")

		if err := Offer(context.Background(), o.app, "status"); !errors.Is(err, appcontext.ErrDeclined) {
			t.Errorf("expected the command to be stopped, got: %v", err)
		}
		if o.ran == nil || o.replaced != nil {
			t.Errorf("expected only the install to run, got: %q then %q", o.ran, o.replaced)
		}
	})

	// Verify that a terminal which went away does not start anything
	t.Run("InputEnds", func(t *testing.T) {
		o := newOffering(t, "y\n")

		if err := Offer(context.Background(), o.app, "status"); !errors.Is(err, appcontext.ErrDeclined) {
			t.Errorf("expected the command to be stopped, got: %v", err)
		}
	})

	// Verify that Return alone is a no, since it is what an impatient person hits
	t.Run("Declined", func(t *testing.T) {
		o := newOffering(t, "\n")

		if err := Offer(context.Background(), o.app, "status"); err != nil {
			t.Fatalf("expected the command to go ahead, got: %v", err)
		}
		if o.ran != nil {
			t.Errorf("expected nothing to be installed, got: %q", o.ran)
		}
		if !strings.Contains(o.screen.String(), "config set update-check false") {
			t.Errorf("expected to be told how to stop this, got: %q", o.screen.String())
		}
	})

	// Verify that an agent which got this far is not held for ever
	t.Run("NobodyAnswers", func(t *testing.T) {
		o := newOffering(t, "")
		silence, hold := io.Pipe()
		t.Cleanup(func() { hold.Close() })
		o.app.Stdin = silence
		was := answerTimeout
		answerTimeout = time.Millisecond
		t.Cleanup(func() { answerTimeout = was })

		if err := Offer(context.Background(), o.app, "status"); err != nil {
			t.Fatalf("expected the command to go ahead, got: %v", err)
		}
		if !strings.Contains(o.screen.String(), "No answer, so carrying on with v0.1.0.") {
			t.Errorf("expected the silence to be explained, got: %q", o.screen.String())
		}
	})

	// Verify that Ctrl-C is not mistaken for a no, which would run the command.
	// Each case cancels at the moment the question it names is printed.
	t.Run("CtrlC", func(t *testing.T) {
		o := newOffering(t, "")
		ctx, cancel := context.WithCancel(context.Background())
		o.app.Stdin = cancelled(t, cancel)

		if err := Offer(ctx, o.app, "status"); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the command to be given up on, got: %v", err)
		}
	})
	t.Run("CtrlCInstalling", func(t *testing.T) {
		o := newOffering(t, "y\n\n")
		ctx, cancel := context.WithCancel(context.Background())
		runProgram = func([]string) error { cancel(); return errors.New("interrupted") }

		if err := Offer(ctx, o.app, "status"); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the command to be given up on, got: %v", err)
		}
	})
	t.Run("CtrlCAfterwards", func(t *testing.T) {
		o := newOffering(t, "")
		ctx, cancel := context.WithCancel(context.Background())
		o.app.Stdin = io.MultiReader(strings.NewReader("y\n"), cancelled(t, cancel))

		if err := Offer(ctx, o.app, "status"); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the command to be given up on, got: %v", err)
		}
	})

	// Verify that a failed update carries on in this process, which is still the
	// version that works
	t.Run("InstallFails", func(t *testing.T) {
		o := newOffering(t, "y\ny\n")
		runProgram = func([]string) error { return errors.New("exit status 1") }

		if err := Offer(context.Background(), o.app, "status"); err != nil {
			t.Fatalf("expected the command to go ahead, got: %v", err)
		}
		if o.replaced != nil {
			t.Errorf("expected this process to carry on, got: %q", o.replaced)
		}
		if !strings.Contains(o.screen.String(), "this is still v0.1.0") {
			t.Errorf("expected the failure to be explained, got: %q", o.screen.String())
		}
	})

	// Verify that nobody is asked for a password without seeing what it is for
	t.Run("NeedsSudo", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the offer is never made on Windows, which has no sudo")
		}
		o := newOffering(t, "y\n\n")
		pretendUnwritable(t)
		pretendSudo(t, "/usr/bin/sudo", nil)
		var before string
		runProgram = func(argv []string) error {
			before, o.ran = o.screen.String(), argv
			return nil
		}

		if err := Offer(context.Background(), o.app, "status"); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if want := []string{"/usr/bin/sudo", o.exe, "update"}; !slices.Equal(o.ran, want) {
			t.Errorf("expected %q to be run, got: %q", want, o.ran)
		}
		if !strings.Contains(before, "/usr/bin/sudo "+o.exe+" update") {
			t.Errorf("expected the line before it ran, got: %q", before)
		}
	})

	// Verify that not being able to update does not cost somebody their command
	t.Run("CannotInstall", func(t *testing.T) {
		o := newOffering(t, "y\n")
		pretendUnwritable(t)
		pretendSudo(t, "", errors.New("not found"))

		if err := Offer(context.Background(), o.app, "status"); err != nil {
			t.Fatalf("expected the command to go ahead, got: %v", err)
		}
		if !strings.Contains(o.screen.String(), "Could not install it") {
			t.Errorf("expected the reason, got: %q", o.screen.String())
		}
	})

	// Verify that the command is not quietly lost
	t.Run("CannotRestart", func(t *testing.T) {
		o := newOffering(t, "y\n\n")
		replaceProcess = func(string, []string, []string) error { return errors.New("bad file") }

		err := Offer(context.Background(), o.app, "status")
		if err == nil || !strings.Contains(err.Error(), "run the command again") {
			t.Errorf("expected the failure to be reported, got: %v", err)
		}
	})

	// Verify that saying no holds for the rest of the day
	t.Run("OnceADay", func(t *testing.T) {
		o := newOffering(t, "n\n")
		_ = Offer(context.Background(), o.app, "status")
		o.screen.Reset()

		if err := Offer(context.Background(), o.app, "status"); err != nil || o.screen.Len() != 0 {
			t.Errorf("expected silence, got: %v and %q", err, o.screen.String())
		}
	})

	// Verify that the daily look is silent when there is nothing to offer
	t.Run("NothingNewer", func(t *testing.T) {
		o := newOffering(t, "")
		pretendVersion(t, "v0.1.1")

		if err := Offer(context.Background(), o.app, "status"); err != nil || o.screen.Len() != 0 {
			t.Errorf("expected silence, got: %v and %q", err, o.screen.String())
		}
	})

	// Verify that nothing reaches the network for a command nobody typed
	t.Run("Unwelcome", func(t *testing.T) {
		o := newOffering(t, "")
		typedByPerson = func(io.Reader, ...io.Writer) bool { return false }
		serve(t, func(http.ResponseWriter, *http.Request) { t.Error("GitHub was asked") })

		if err := Offer(context.Background(), o.app, "status"); err != nil || o.screen.Len() != 0 {
			t.Errorf("expected silence, got: %v and %q", err, o.screen.String())
		}
	})
}

// cancelReader cancels when it is first read, and then never answers.
type cancelReader struct {
	cancel context.CancelFunc
	in     io.Reader
}

// Read cancels and blocks.
func (c cancelReader) Read(b []byte) (int, error) {
	c.cancel()
	return c.in.Read(b)
}

// cancelled is a person who presses Ctrl-C at the question.
//
// Parameters:
//   - t: the test the blocked read is released at the end of
//   - cancel: what Ctrl-C does
//
// Returns:
//   - the input to read from
func cancelled(t *testing.T, cancel context.CancelFunc) io.Reader {
	t.Helper()

	silence, hold := io.Pipe()
	t.Cleanup(func() { hold.Close() })
	return cancelReader{cancel: cancel, in: silence}
}

// pretendSudo fixes where sudo is found.
//
// Parameters:
//   - t: the test the change is tied to
//   - path: where it is
//   - err: the failure to find it, or nil
func pretendSudo(t *testing.T, path string, err error) {
	t.Helper()

	was := lookPath
	lookPath = func(string) (string, error) { return path, err }
	t.Cleanup(func() { lookPath = was })
}

// pretendUnwritable makes the install directory belong to somebody else.
//
// Parameters:
//   - t: the test the change is tied to
func pretendUnwritable(t *testing.T) {
	t.Helper()

	was := createTemp
	createTemp = func(string, string) (*os.File, error) { return nil, os.ErrPermission }
	t.Cleanup(func() { createTemp = was })
}

// Test_agreed tests reading a yes or no.
//
// Coverage: 100% (1 test case covering all branches)
//
// Test cases:
//   - Answers: only a yes is a yes, and Return means what it was said to
func Test_agreed(t *testing.T) {
	// Verify every shape of answer against both defaults
	t.Run("Answers", func(t *testing.T) {
		for _, answer := range []string{"y", "Y", " yes "} {
			if !agreed(answer, false) {
				t.Errorf("%q was not taken for a yes", answer)
			}
		}
		for _, answer := range []string{"n", "no", "what"} {
			if agreed(answer, true) {
				t.Errorf("%q was taken for a yes", answer)
			}
		}
		if agreed("", false) || !agreed("", true) {
			t.Error("Return alone did not mean the default")
		}
	})
}

// Test_commandLine tests writing a command back out.
//
// Coverage: 100% (1 test case covering all branches)
//
// Test cases:
//   - Quotes: only the arguments that need quotes get them
func Test_commandLine(t *testing.T) {
	// Verify that a name with a space reads as one argument
	t.Run("Quotes", func(t *testing.T) {
		got := commandLine([]string{"radiocli", "systems", "Green Bank", ""})
		if want := `radiocli systems "Green Bank" ""`; got != want {
			t.Errorf("expected %q, got: %q", want, got)
		}
	})
}

// Test_due tests deciding whether a day has passed.
//
// Coverage: 100% (5 test cases covering all branches)
//
// Test cases:
//   - Daily: a look is due at first, not again that day, and again the next
//   - ClockWentBack: a date in the future does not silence this until then
//   - Damaged: a file that cannot be read back counts as never having looked
//   - NoCache: with nowhere to write it down, it is never due
//   - Unwritable: nor when the writing fails
func Test_due(t *testing.T) {
	// Verify the day is counted from the last look
	t.Run("Daily", func(t *testing.T) {
		newOffering(t, "")
		start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
		if !due(start) {
			t.Error("the first look was not due")
		}
		if due(start.Add(23 * time.Hour)) {
			t.Error("a second look was due the same day")
		}
		if !due(start.Add(24 * time.Hour)) {
			t.Error("the next day's look was not due")
		}
	})

	// Verify that a clock set right again is not punished for it
	t.Run("ClockWentBack", func(t *testing.T) {
		newOffering(t, "")
		start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
		due(start.AddDate(10, 0, 0))
		if !due(start) {
			t.Error("a look was put off for ten years")
		}
	})

	// Verify that a damaged file repairs itself
	t.Run("Damaged", func(t *testing.T) {
		newOffering(t, "")
		dir, _ := userCacheDir()
		if err := os.Mkdir(filepath.Join(dir, "radiocli"), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "radiocli", "update-check.json"), "{", 0o600)
		if !due(time.Now()) || due(time.Now()) {
			t.Error("expected one look and then none")
		}
	})

	// Verify that a computer which cannot remember is not asked every time
	t.Run("NoCache", func(t *testing.T) {
		newOffering(t, "")
		userCacheDir = func() (string, error) { return "", errors.New("no home") }
		if due(time.Now()) {
			t.Error("a look was due with nowhere to write it down")
		}
	})

	// Verify the same where the directory cannot be made
	t.Run("Unwritable", func(t *testing.T) {
		newOffering(t, "")
		file := installedProgram(t)
		userCacheDir = func() (string, error) { return file, nil }
		if due(time.Now()) {
			t.Error("a look was due that could not be written down")
		}
	})
}

// Test_newer tests looking for a release worth offering.
//
// Coverage: 100% (5 test cases covering all branches)
//
// Test cases:
//   - Available: a newer release is named
//   - Current: the same release is not
//   - Uploading: nor is one whose files are not all there yet
//   - Unsupported: nor is any, on a platform with no build
//   - Offline: nor when GitHub does not answer in time
func Test_newer(t *testing.T) {
	// Verify the ordinary answer
	t.Run("Available", func(t *testing.T) {
		newOffering(t, "")
		if tag, ok := newer(context.Background()); !ok || tag != "v0.1.1" {
			t.Errorf("expected v0.1.1, got: %q, %t", tag, ok)
		}
	})

	// Verify that there is nothing to say to somebody up to date
	t.Run("Current", func(t *testing.T) {
		newOffering(t, "")
		pretendVersion(t, "v0.1.1")
		if tag, ok := newer(context.Background()); ok {
			t.Errorf("expected nothing, got: %q", tag)
		}
	})

	// Verify that nobody is offered something that would then be refused. The
	// server publishes only the Mac file.
	t.Run("Uploading", func(t *testing.T) {
		newOffering(t, "")
		pretendPlatform(t, "linux", "amd64")
		if tag, ok := newer(context.Background()); ok {
			t.Errorf("expected nothing, got: %q", tag)
		}
	})

	// Verify that a platform with no build is never asked
	t.Run("Unsupported", func(t *testing.T) {
		newOffering(t, "")
		pretendPlatform(t, "plan9", "386")
		if tag, ok := newer(context.Background()); ok {
			t.Errorf("expected nothing, got: %q", tag)
		}
	})

	// Verify that a slow connection holds a command up only so long
	t.Run("Offline", func(t *testing.T) {
		newOffering(t, "")
		serve(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		was := offerTimeout
		offerTimeout = 10 * time.Millisecond
		t.Cleanup(func() { offerTimeout = was })
		if tag, ok := newer(context.Background()); ok {
			t.Errorf("expected nothing, got: %q", tag)
		}
	})
}

// Test_readLine tests reading one line.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Stops: nothing past the line is taken, whichever ending it has
//   - Ends: input that stops first is an error
func Test_readLine(t *testing.T) {
	// Verify that what follows is left for whoever reads next
	t.Run("Stops", func(t *testing.T) {
		in := strings.NewReader("y\r\nrest")
		line, err := readLine(in)
		if err != nil || line != "y" {
			t.Errorf("expected y, got: %q, %v", line, err)
		}
		if rest, _ := io.ReadAll(in); string(rest) != "rest" {
			t.Errorf("expected the rest untouched, got: %q", rest)
		}
	})

	// Verify that Ctrl-D is not an answer
	t.Run("Ends", func(t *testing.T) {
		if line, err := readLine(strings.NewReader("y")); err == nil {
			t.Errorf("expected an error, got: %q", line)
		}
	})
}

// Test_runProgram tests running a real program.
//
// Coverage: 100% (1 test case covering all branches)
//
// Test cases:
//   - Reports: whether the program succeeded comes back
func Test_runProgram(t *testing.T) {
	// Verify against this test binary, which is the one program sure to exist.
	// What it prints is thrown away, or it would be read as this run's result.
	t.Run("Reports", func(t *testing.T) {
		null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		wasOut, wasErr := os.Stdout, os.Stderr
		os.Stdout, os.Stderr = null, null
		t.Cleanup(func() { os.Stdout, os.Stderr = wasOut, wasErr; null.Close() })

		if err := runProgram([]string{os.Args[0], "-test.run=^$"}); err != nil {
			t.Errorf("expected success, got: %v", err)
		}
		if err := runProgram([]string{filepath.Join(t.TempDir(), "missing")}); err == nil {
			t.Error("expected the missing program to be reported")
		}
	})
}

// Test_updater tests working out how to install.
//
// Coverage: 100% (1 test case, with the rest covered by TestOffer)
//
// Test cases:
//   - Unlocatable: a program that cannot find itself is reported
func Test_updater(t *testing.T) {
	// Verify that the failure is passed on
	t.Run("Unlocatable", func(t *testing.T) {
		was := executablePath
		executablePath = func() (string, error) { return "", errors.New("gone") }
		t.Cleanup(func() { executablePath = was })
		if _, _, err := updater(); err == nil {
			t.Error("expected the failure to be reported")
		}
	})
}

// Test_welcome tests deciding who may be asked.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - Person: somebody who typed a command may be
//   - Refused: each reason not to is enough by itself
//   - Unattended: so is each variable that says nobody is reading
func Test_welcome(t *testing.T) {
	// Verify that the rest of these fail for the reason they name
	t.Run("Person", func(t *testing.T) {
		if o := newOffering(t, ""); !welcome(o.app, "status") {
			t.Error("a person was not welcome")
		}
	})

	// Verify each reason on its own
	t.Run("Refused", func(t *testing.T) {
		for name, change := range map[string]func(*appcontext.App){
			"turned off":        func(a *appcontext.App) { a.Config.UpdateCheck = false },
			"in a daemon":       func(a *appcontext.App) { a.InDaemon = true },
			"json":              func(a *appcontext.App) { a.Config.Output = appcontext.OutputJSON },
			"dumb terminal":     func(*appcontext.App) { t.Setenv("TERM", "dumb") },
			"development build": func(*appcontext.App) { pretendVersion(t, devVersion) },
			"not typed": func(*appcontext.App) {
				typedByPerson = func(io.Reader, ...io.Writer) bool { return false }
			},
		} {
			o := newOffering(t, "")
			change(o.app)
			if welcome(o.app, "status") {
				t.Errorf("%s: an offer was welcome", name)
			}
		}
		o := newOffering(t, "")
		for command := range noOffer {
			if welcome(o.app, command) {
				t.Errorf("an offer was welcome in front of %s", command)
			}
		}
	})

	// Verify every variable in the list
	t.Run("Unattended", func(t *testing.T) {
		for _, name := range unattended {
			o := newOffering(t, "")
			t.Setenv(name, "1")
			if welcome(o.app, "status") {
				t.Errorf("an offer was welcome with %s set", name)
			}
		}
	})
}

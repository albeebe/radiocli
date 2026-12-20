// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/buildinfo"
	"github.com/albeebe/radiocli/internal/terminal"
)

// Offer looks for a newer release once a day, before a command runs, and offers
// to install it.
//
// It is the one thing a command package exports besides New. It has to run
// before every command rather than as one, and it belongs beside the code that
// knows what a release is.
//
// A script or an agent must never notice it, so it says nothing and asks GitHub
// nothing unless a person typed the command and is there to answer: see welcome
// for how that is decided. Nothing that goes wrong here stops the command
// either. Being offline is not a reason to fail to read a battery level.
//
// Installing is done by running this same program again as "radiocli update",
// through sudo where the directory calls for it. That keeps one way to install
// rather than two, and means only that step ever runs as root: the command the
// person typed carries on as them.
//
// Everything here is written underneath the witness main wraps around the
// streams. The command has not started yet, and one that has printed nothing can
// still be handed to a daemon when the scanner turns out to be busy.
//
// Parameters:
//   - ctx: cancelled by Ctrl-C, which gives up on the command as well
//   - app: the dependency container holding the settings and the streams
//   - command: the top-level command about to run, such as "status"
//
// Returns:
//   - nil when the command should go ahead. After an update the person chose to
//     continue from, this does not return, because the new version has taken
//     over the process.
//
// Errors:
//   - appcontext.ErrDeclined when the person chose not to continue
//   - context.Canceled when they pressed Ctrl-C
func Offer(ctx context.Context, app *appcontext.App, command string) error {
	if !welcome(app, command) || !due(now()) {
		return nil
	}
	tag, ok := newer(ctx)
	if !ok {
		return nil
	}

	out := terminal.Unwrap(app.Stderr)
	fmt.Fprintf(out, "radiocli %s is available. You have %s.\n", tag, buildinfo.Version)
	answer, err := ask(ctx, app.Stdin, out, "Install it now? [y/N] ", answerTimeout)
	switch {
	case errors.Is(err, errNoAnswer):
		fmt.Fprintf(out, "No answer, so carrying on with %s.\n\n", buildinfo.Version)
		return nil
	case err != nil:
		return err
	case !agreed(answer, false):
		fmt.Fprint(out, "Run \"radiocli update\" when you want it. To stop being asked, run "+
			"\"radiocli config set update-check false\".\n\n")
		return nil
	}

	exe, argv, err := updater()
	if err != nil {
		fmt.Fprintf(out, "Could not install it: %s\n\n", err)
		return nil
	}
	if argv[0] != exe {
		fmt.Fprintf(out, "\n%s belongs to another user, so this needs your password:\n\n  %s\n",
			filepath.Dir(exe), commandLine(argv))
	}
	fmt.Fprintln(out)

	failed := runProgram(argv)
	if err := ctx.Err(); err != nil {
		return err
	}
	if failed != nil {
		fmt.Fprintf(out, "\nThe update did not finish, so this is still %s.\n", buildinfo.Version)
	}

	original := commandLine(append([]string{"radiocli"}, os.Args[1:]...))
	answer, err = ask(ctx, app.Stdin, out, fmt.Sprintf("\nContinue with \"%s\"? [Y/n] ", original), 0)
	if errors.Is(err, errNoAnswer) || err == nil && !agreed(answer, true) {
		return appcontext.ErrDeclined
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(out)

	if failed != nil {
		return nil
	}
	if err := replaceProcess(exe, os.Args, os.Environ()); err != nil {
		return fmt.Errorf("starting the new version: %w: run the command again", err)
	}
	return nil
}

// agreed reads an answer to a yes or no question.
//
// Parameters:
//   - answer: what was typed
//   - fallback: what pressing Return alone means
//
// Returns:
//   - whether it was a yes. Anything that is neither is a no.
func agreed(answer string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "":
		return fallback
	case "y", "yes":
		return true
	}
	return false
}

// ask prints a question and waits for a line.
//
// When nobody answers, the read is left behind rather than stopped, because a
// blocked read of a terminal cannot be. It can swallow one line typed later.
// No command this runs in front of reads the terminal.
//
// Parameters:
//   - ctx: cancelled by Ctrl-C
//   - in: where the answer is typed
//   - out: where the question is printed
//   - question: the question, with a space after it
//   - limit: how long to wait, or 0 to wait as long as it takes
//
// Returns:
//   - the line, without its ending
//   - error if there was no line
//
// Errors:
//   - errNoAnswer when the time ran out or the input ended
func ask(ctx context.Context, in io.Reader, out io.Writer, question string, limit time.Duration) (string, error) {
	fmt.Fprint(out, question)

	type reply struct {
		line string
		err  error
	}
	replies := make(chan reply, 1)
	go func() {
		line, err := readLine(in)
		replies <- reply{line, err}
	}()

	var expired <-chan time.Time
	if limit > 0 {
		expired = time.After(limit)
	}

	select {
	case r := <-replies:
		if r.err != nil {
			fmt.Fprintln(out)
			return "", errNoAnswer
		}
		return r.line, nil
	case <-expired:
		fmt.Fprintln(out)
		return "", errNoAnswer
	case <-ctx.Done():
		fmt.Fprintln(out)
		return "", ctx.Err()
	}
}

// commandLine writes an argument list the way somebody would type it.
//
// Parameters:
//   - argv: the program and its arguments
//
// Returns:
//   - the line, with quotes around any argument that needs them to be read back
func commandLine(argv []string) string {
	words := make([]string, len(argv))
	for i, arg := range argv {
		words[i] = arg
		if arg == "" || strings.ContainsAny(arg, " \t\r\n\"'\\$`&|;<>()*?\x1b") {
			words[i] = strconv.Quote(arg)
		}
	}
	return strings.Join(words, " ")
}

// due reports whether a day has passed since the last look, and writes down
// that this is one.
//
// It is written before looking rather than after, so a computer with no
// connection waits for the timeout once a day rather than on every command.
// Where it cannot be written the answer is no, because otherwise it would be yes
// every time.
//
// Parameters:
//   - at: the time now
//
// Returns:
//   - whether to look for a release
func due(at time.Time) bool {
	dir, err := userCacheDir()
	if err != nil {
		return false
	}
	path := filepath.Join(dir, "radiocli", "update-check.json")

	// A file that is missing or damaged reads as never having looked. One dated
	// in the future is from a clock that was wrong, and is treated the same.
	var last lastCheck
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &last)
	}
	if since := at.Sub(last.Checked); since >= 0 && since < offerEvery {
		return false
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false
	}
	// A time in this century always encodes.
	data, _ := json.Marshal(lastCheck{Checked: at})
	return os.WriteFile(path, append(data, '\n'), 0o600) == nil
}

// newer asks whether there is a release worth offering.
//
// A release without this computer's file, or without its checksums, is not one:
// files are uploaded after a release is published, and offering it in between
// would lead straight to a refusal.
//
// Parameters:
//   - ctx: cancels the request
//
// Returns:
//   - the tag of the newer release
//   - false when there is none, or no telling in the time allowed
func newer(ctx context.Context) (string, bool) {
	want, err := assetFor(goos, goarch)
	if err != nil {
		return "", false
	}

	ctx, cancel := context.WithTimeout(ctx, offerTimeout)
	defer cancel()
	rel, err := fetchRelease(ctx, "")
	if err != nil || stateOf(buildinfo.Version, rel.TagName) != stateAvailable {
		return "", false
	}
	for _, name := range []string{want.archive, checksumsAsset} {
		if _, err := findAsset(rel, name); err != nil {
			return "", false
		}
	}
	return rel.TagName, true
}

// readLine reads up to the end of a line and nothing past it.
//
// It reads a byte at a time because whatever follows is not this program's to
// take: after an update the process is replaced, and anything held in a buffer
// would go with it.
//
// Parameters:
//   - in: what to read
//
// Returns:
//   - the line, without its ending
//   - error if the input ended first
func readLine(in io.Reader) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := in.Read(b)
		if n > 0 {
			if b[0] == '\n' {
				return strings.TrimSuffix(string(line), "\r"), nil
			}
			line = append(line, b[0])
		}
		if err != nil {
			return "", err
		}
	}
}

// updater works out the command that installs the update.
//
// Returns:
//   - the program that will be replaced
//   - the command to run, which starts with sudo when that program's directory
//     cannot be written to
//   - error if the program cannot be found, or needs a sudo that is not there
func updater() (string, []string, error) {
	exe, err := executable()
	if err != nil {
		return "", nil, err
	}
	if writable(filepath.Dir(exe)) == nil {
		return exe, []string{exe, "update"}, nil
	}

	sudo, err := lookPath("sudo")
	if err != nil {
		return "", nil, fmt.Errorf("%w: %s, and there is no sudo here. "+
			"Run \"radiocli update\" as a user who can", errNotWritable, filepath.Dir(exe))
	}
	return exe, []string{sudo, exe, "update"}, nil
}

// welcome decides whether an offer could bother anybody but a person.
//
// The terminal is the real test. The environment is asked as well because some
// agents drive a real terminal and look exactly like somebody typing, and they
// say what they are in a variable.
//
// Parameters:
//   - app: the dependency container holding the settings and the streams
//   - command: the top-level command about to run
//
// Returns:
//   - whether to go looking for a release
func welcome(app *appcontext.App, command string) bool {
	if !app.Config.UpdateCheck || app.InDaemon || app.Config.Output != appcontext.OutputText ||
		noOffer[command] || os.Getenv("TERM") == "dumb" {
		return false
	}
	if _, ok := parseVersion(buildinfo.Version); !ok {
		return false
	}
	for _, name := range unattended {
		if os.Getenv(name) != "" {
			return false
		}
	}
	return typedByPerson(app.Stdin, app.Stdout, app.Stderr)
}

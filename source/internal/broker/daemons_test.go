// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package broker

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/buildinfo"
)

// useSockets fixes which sockets are found for the length of a test.
//
// Parameters:
//   - t: the test the change is tied to
//   - err: the failure to report, or nil
//   - paths: the sockets to report
func useSockets(t *testing.T, err error, paths ...string) {
	t.Helper()

	previous := listSockets
	listSockets = func() ([]string, error) { return paths, err }
	t.Cleanup(func() { listSockets = previous })
}

// TestDaemons tests the Daemons function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Running: a real daemon is found, with its port and version
//   - NotRunning: a missing socket and an abandoned one are both passed over
//   - Unlistable: not being able to look is reported
//   - Partial: one bad answer is reported without losing the good one
func TestDaemons(t *testing.T) {
	// Verify against the real server, so the two ends agree on the greeting.
	t.Run("Running", func(t *testing.T) {
		dir := shortDir(t)
		useSocketDir(t, dir)
		path := filepath.Join(dir, "s")
		useSockets(t, nil, path)

		ctx, stop := context.WithCancel(context.Background())
		served := make(chan error, 1)
		app := daemonApp(t, func(context.Context, []string) error { return nil })
		go func() { served <- Serve(ctx, app, "/dev/scanner", Options{}) }()
		defer func() {
			stop()
			if err := <-served; err != nil {
				t.Errorf("the daemon failed: %v", err)
			}
		}()
		waitForSocket(t, path)

		got, err := Daemons()
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		want := Daemon{Port: "/dev/scanner", Version: buildinfo.Version}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("got %+v, want only %+v", got, want)
		}
	})

	// Verify that what a killed daemon leaves behind is not taken for one.
	t.Run("NotRunning", func(t *testing.T) {
		dir := shortDir(t)
		abandoned := filepath.Join(dir, "s")
		listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: abandoned, Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		listener.SetUnlinkOnClose(false)
		listener.Close()
		useSockets(t, nil, abandoned, filepath.Join(dir, "missing"))

		got, err := Daemons()
		if err != nil || len(got) != 0 {
			t.Fatalf("got %+v and %v, want nothing", got, err)
		}
	})

	// Verify that a failed search is not mistaken for finding none.
	t.Run("Unlistable", func(t *testing.T) {
		broken := errors.New("no permission")
		useSockets(t, broken)

		if _, err := Daemons(); !errors.Is(err, broken) {
			t.Fatalf("expected the failure to be reported, got: %v", err)
		}
	})

	// Verify that one daemon misbehaving does not hide another.
	t.Run("Partial", func(t *testing.T) {
		var answered atomic.Bool
		scriptedDaemon(t, func(conn net.Conn) {
			if !answered.Swap(true) {
				sendLines(conn, Response{Type: TypeDone})
				return
			}
			sendLines(conn, Response{Type: TypeHello, Version: "v0.1.0"})
		})
		path := socketPath("")
		useSockets(t, nil, path, path)

		got, err := Daemons()
		if err == nil {
			t.Error("expected the bad answer to be reported")
		}
		if len(got) != 1 || got[0].Version != "v0.1.0" {
			t.Errorf("expected the good answer to survive, got: %+v", got)
		}
	})
}

// Test_greeting tests the greeting function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - OtherProtocol: a daemon this build cannot drive still says who it is
//   - NobodyThere: a socket that is not there is reported
//   - Silent: a daemon that has seized up is given up on
//   - NotADaemon: something that opens any other way is refused
func Test_greeting(t *testing.T) {
	// Verify that the old daemons, which are the ones worth hearing about, are
	// not refused for being old.
	t.Run("OtherProtocol", func(t *testing.T) {
		scriptedDaemon(t, func(conn net.Conn) {
			sendLines(conn, Response{Type: TypeHello, Version: "v0.1.0", Protocol: Version - 1})
		})

		got, err := greeting(socketPath(""))
		if err != nil || got != (Daemon{Version: "v0.1.0"}) {
			t.Fatalf("got %+v and %v, want v0.1.0 with no port", got, err)
		}
	})

	// Verify that a missing socket is an error the caller can recognize.
	t.Run("NobodyThere", func(t *testing.T) {
		if _, err := greeting(filepath.Join(shortDir(t), "s")); err == nil {
			t.Fatal("expected the missing socket to be reported")
		}
	})

	// Verify that a daemon which accepts and says nothing cannot hang a caller.
	t.Run("Silent", func(t *testing.T) {
		previous := greetingTimeout
		greetingTimeout = 10 * time.Millisecond
		t.Cleanup(func() { greetingTimeout = previous })
		scriptedDaemon(t, func(conn net.Conn) {
			// Blocks until the caller gives up and hangs up.
			_, _ = conn.Read(make([]byte, 1))
		})

		if _, err := greeting(socketPath("")); err == nil {
			t.Fatal("expected the silence to be reported")
		}
	})

	// Verify that only a greeting counts as one.
	t.Run("NotADaemon", func(t *testing.T) {
		scriptedDaemon(t, func(conn net.Conn) {
			sendLines(conn, Response{Type: TypeDone})
		})

		if _, err := greeting(socketPath("")); err == nil {
			t.Fatal("expected the wrong opening to be refused")
		}
	})
}

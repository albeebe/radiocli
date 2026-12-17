// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package power

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// fakeConn is a scanner connection that answers from the test rather than from a
// serial port.
type fakeConn struct {
	exec    func(command string) (string, error)
	execXML func(command string) (string, error)
}

// Info reports which scanner is on the other end, which no test here reads.
func (c *fakeConn) Info() device.Info { return device.Info{} }

// Execute answers a plain command.
func (c *fakeConn) Execute(ctx context.Context, command string) (string, error) {
	return c.exec(command)
}

// ExecuteXML answers a command that replies with a document.
func (c *fakeConn) ExecuteXML(ctx context.Context, command string) (string, error) {
	return c.execXML(command)
}

// Send writes a command without waiting for a reply, which no test here uses.
func (c *fakeConn) Send(ctx context.Context, command string) error { return nil }

// Close releases the connection, which costs nothing here.
func (c *fakeConn) Close() error { return nil }

// newApp builds an App writing to buffers of the test's own, with a scanner that
// answers from conn.
func newApp(conn device.Conn) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	app := appcontext.New()
	var out, errs bytes.Buffer
	app.Stdout, app.Stderr = &out, &errs
	if conn != nil {
		app.SetDevice(device.New(conn))
	}
	return app, &out, &errs
}

// unreachable makes app fail to find a scanner.
func unreachable(app *appcontext.App) {
	app.FindDevices = nil
	app.Config.Device = "/dev/nothing-here"
}

// failWriter is a stream that refuses everything written to it.
type failWriter struct{}

// Write refuses the bytes.
func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("the pipe is closed") }

// TestNew covers the command New builds, including the closures it hands cobra.
//
// Coverage: 100% (2 test cases covering both commands)
//
// Test cases:
//   - Help: the command on its own prints its help and touches nothing
//   - Off: the subcommand is attached and refuses without --yes
func TestNew(t *testing.T) {
	// Verify that the bare command is harmless.
	t.Run("Help", func(t *testing.T) {
		app, _, _ := newApp(nil)
		cmd := New(app)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(nil)
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("power: %v", err)
		}
		if !strings.Contains(out.String(), "power off") {
			t.Errorf("wrote %q, want the help", out.String())
		}
	})

	// Verify that turning it off has to be confirmed.
	t.Run("Off", func(t *testing.T) {
		app, _, _ := newApp(nil)
		cmd := New(app)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs([]string{"off"})
		err := cmd.ExecuteContext(context.Background())
		if err == nil || !strings.Contains(err.Error(), "pass --yes") {
			t.Fatalf("error = %v, want it to ask for --yes", err)
		}
	})
}

// Test_runOff tests the runOff function with 100% coverage.
//
// Coverage: 100% (6 test cases covering all branches)
//
// Test cases:
//   - NoDevice: a scanner that cannot be reached is reported
//   - Answered: POF is sent and the way back is named
//   - Silent: a scanner that does not answer is a note, not a failure
//   - Refused: a refusal is an error
//   - JSON: the result is an object
//   - WriteError: JSON that cannot be written is reported
func Test_runOff(t *testing.T) {
	answer := func(err error, sent *[]string) *fakeConn {
		return &fakeConn{exec: func(command string) (string, error) {
			if sent != nil {
				*sent = append(*sent, command)
			}
			return "", err
		}}
	}

	// Verify that having no scanner is reported.
	t.Run("NoDevice", func(t *testing.T) {
		app, _, _ := newApp(nil)
		unreachable(app)
		if err := runOff(context.Background(), app, true); err == nil {
			t.Fatal("a missing scanner was not reported")
		}
	})

	// Verify that the command goes out once.
	t.Run("Answered", func(t *testing.T) {
		var sent []string
		app, out, errs := newApp(answer(nil, &sent))
		if err := runOff(context.Background(), app, true); err != nil {
			t.Fatalf("runOff: %v", err)
		}
		if len(sent) != 1 || sent[0] != "POF" {
			t.Errorf("sent %q, want POF", sent)
		}
		if out.Len() != 0 || !strings.Contains(errs.String(), "Press its power button") {
			t.Errorf("wrote %q and %q, want a note naming the way back", out, errs)
		}
	})

	// Verify that silence is described rather than failed.
	t.Run("Silent", func(t *testing.T) {
		app, _, errs := newApp(answer(context.DeadlineExceeded, nil))
		if err := runOff(context.Background(), app, true); err != nil {
			t.Fatalf("runOff: %v", err)
		}
		if !strings.Contains(errs.String(), "did not answer") {
			t.Errorf("wrote %q, want the silence named", errs)
		}
	})

	// Verify that a refusal is an error.
	t.Run("Refused", func(t *testing.T) {
		app, _, _ := newApp(answer(device.ErrRejected, nil))
		if err := runOff(context.Background(), app, true); !errors.Is(err, device.ErrRejected) {
			t.Fatalf("error = %v, want the refusal", err)
		}
	})

	// Verify the object a script gets.
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := newApp(answer(nil, nil))
		app.Config.Output = appcontext.OutputJSON
		if err := runOff(context.Background(), app, true); err != nil {
			t.Fatalf("runOff: %v", err)
		}
		if !strings.Contains(out.String(), `"acknowledged": true`) {
			t.Errorf("wrote %q, want it acknowledged", out)
		}
	})

	// Verify that a closed stream is reported.
	t.Run("WriteError", func(t *testing.T) {
		app, _, _ := newApp(answer(nil, nil))
		app.Config.Output = appcontext.OutputJSON
		app.Stdout = failWriter{}
		if err := runOff(context.Background(), app, true); err == nil {
			t.Fatal("a failed write was not reported")
		}
	})
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hold

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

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

// fast shortens the wait for the scanner to settle, for the length of one test.
func fast(t *testing.T) {
	t.Helper()
	polls, gap := settlePolls, settleGap
	t.Cleanup(func() { settlePolls, settleGap = polls, gap })
	settlePolls, settleGap = 2, time.Millisecond
}

// place is one channel and everything above it.
type place struct{ system, department, channel string }

// places are the channels the fake scanner holds, in the order it steps through
// them. Those in system 20 are talkgroups.
var places = []place{{"10", "11", "12"}, {"10", "13", "14"}, {"20", "21", "22"}}

// radio is a scanner that holds and steps the way the real one does, including
// releasing what is held when it is asked to hold it again.
type radio struct {
	at      int             // Which of places it is on
	held    map[string]bool // Which indexes it is held on
	sent    []string        // The commands it was given
	holdErr error           // What it answers a hold or a step with, when not nil
	ignore  bool            // Whether it answers OK to those and does nothing
	gone    bool            // Whether its port has gone
	jumpErr error           // What it answers a jump with, when not nil
	mode    string          // The mode it reports, when it is not scanning
}

// newRadio returns a scanner that is scanning.
func newRadio() *radio { return &radio{held: map[string]bool{}} }

// conn returns a connection to the scanner.
func (r *radio) conn() *fakeConn {
	return &fakeConn{exec: r.command, execXML: r.document}
}

// command answers a command that changes something.
func (r *radio) command(command string) (string, error) {
	if command == "STS" {
		return "0,,", nil
	}
	r.sent = append(r.sent, command)
	f := strings.Split(command, ",")

	if f[0] == "JPM" {
		if r.jumpErr != nil {
			return "", r.jumpErr
		}
		r.mode = ""
		delete(r.held, places[r.at].channel)
		return "", nil
	}
	if r.holdErr != nil || r.ignore {
		return "", r.holdErr
	}

	if f[0] == "HLD" {
		if r.held[f[2]] {
			delete(r.held, f[2])
			return "", nil
		}
		for i, p := range places {
			if f[2] == p.system || f[2] == p.department || f[2] == p.channel {
				r.at = i
				break
			}
		}
		r.held[f[2]] = true
		return "", nil
	}

	delete(r.held, places[r.at].channel)
	step := 1
	if f[0] == "PRV" {
		step = len(places) - 1
	}
	r.at = (r.at + step) % len(places)
	r.held[places[r.at].channel] = true
	return "", nil
}

// document answers a command that reports something.
func (r *radio) document(command string) (string, error) {
	if r.gone {
		return "", errors.New("the port is gone")
	}
	switch command {
	case "MSI":
		return `<MenuInfo Name="" MenuType="TypeError"/>`, nil
	case "GLT,FL":
		return `<GLT><FL Name="List" Index="1"/></GLT>`, nil
	case "GLT,SYS,1":
		return `<GLT><SYS Name="S10" Index="10"/><SYS Name="S20" Index="20"/></GLT>`, nil
	case "GLT,DEPT,10":
		return `<GLT><DEPT Name="D11" Index="11"/><DEPT Name="D13" Index="13"/></GLT>`, nil
	case "GLT,DEPT,20":
		return `<GLT><DEPT Name="D21" Index="21"/></GLT>`, nil
	case "GLT,CFREQ,11":
		return `<GLT><CFREQ Name="C12" Index="12" Freq="155.0"/></GLT>`, nil
	case "GLT,TGID,21":
		return `<GLT><TGID Name="C22" Index="22" TGID="9051"/></GLT>`, nil
	case "GSI":
		return r.report(), nil
	}
	return "<GLT></GLT>", nil
}

// report describes where the scanner is.
func (r *radio) report() string {
	word := func(index string) string {
		if r.held[index] {
			return "On"
		}
		return "Off"
	}
	p := places[r.at]

	mode := r.mode
	if mode == "" {
		mode = "Scan Mode"
		if r.held[p.channel] {
			mode = "Scan Hold"
		}
	}
	channel := fmt.Sprintf(`<ConvFrequency Name="C%[1]s" Index=%[1]q Freq=" 155.0MHz" Hold=%[2]q/>`, p.channel, word(p.channel))
	if p.system == "20" {
		channel = fmt.Sprintf(`<TGID Name="C%[1]s" Index=%[1]q TGID="TGID:9051" Hold=%[2]q/>`, p.channel, word(p.channel))
	}
	return fmt.Sprintf(`<ScannerInfo Mode=%[1]q V_Screen="conventional_scan">`+
		`<System Name="S%[2]s" Index=%[2]q Hold=%[3]q/><Department Name="D%[4]s" Index=%[4]q Hold=%[5]q/>%[6]s</ScannerInfo>`,
		mode, p.system, word(p.system), p.department, word(p.department), channel)
}

// execute runs the command as it would be typed, and returns what it wrote.
func execute(r *radio, args ...string) (string, string, error) {
	app, out, errs := newApp(r.conn())
	cmd := New(app)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), errs.String(), err
}

// TestNew covers the command New builds, including the closures it hands cobra.
//
// Coverage: 100% (7 test cases covering the report and every subcommand)
//
// Test cases:
//   - Nothing: a scanner that is scanning is held on nothing
//   - Channel: a channel is held and reported with its path
//   - Talkgroup: a trunked channel is held by its own keyword
//   - Levels: a department and a system are held and reported as far as they go
//   - Again: holding what is already held leaves it held
//   - Steps: next and previous move by each level, from either kind of channel
//   - BadLevel: a level that cannot be stepped by is refused
func TestNew(t *testing.T) {
	fast(t)

	// Verify the bare command on a scanning scanner.
	t.Run("Nothing", func(t *testing.T) {
		out, errs, err := execute(newRadio())
		if err != nil || out != "" || !strings.Contains(errs, "not holding anything") {
			t.Fatalf("wrote %q and %q with error %v, want a note alone", out, errs, err)
		}
	})

	// Verify a conventional channel.
	t.Run("Channel", func(t *testing.T) {
		out, _, err := execute(newRadio(), "channel", "D11", "C12")
		want := "holding:    channel\nsystem:     S10\ndepartment: D11\nchannel:    C12\nreceives:   155.0MHz\n"
		if err != nil || out != want {
			t.Fatalf("wrote %q with error %v, want %q", out, err, want)
		}
	})

	// Verify a trunked channel.
	t.Run("Talkgroup", func(t *testing.T) {
		r := newRadio()
		out, _, err := execute(r, "channel", "D21", "C22")
		if err != nil || !strings.Contains(out, "receives:   9051") {
			t.Fatalf("wrote %q with error %v, want the talkgroup", out, err)
		}
		if got := strings.Join(r.sent, " "); got != "HLD,TGID,22," {
			t.Errorf("sent %q, want the talkgroup keyword", got)
		}
	})

	// Verify the two larger levels.
	t.Run("Levels", func(t *testing.T) {
		out, _, err := execute(newRadio(), "department", "D13")
		if want := "holding:    department\nsystem:     S10\ndepartment: D13\n"; err != nil || out != want {
			t.Errorf("wrote %q with error %v, want %q", out, err, want)
		}
		out, _, err = execute(newRadio(), "system", "S20")
		if want := "holding:    system\nsystem:     S20\n"; err != nil || out != want {
			t.Errorf("wrote %q with error %v, want %q", out, err, want)
		}
	})

	// Verify that the scanner's toggle does not show through.
	t.Run("Again", func(t *testing.T) {
		r := newRadio()
		for i := 0; i < 2; i++ {
			if _, _, err := execute(r, "system", "S10"); err != nil {
				t.Fatalf("holding it, time %d: %v", i+1, err)
			}
			if !r.held["10"] {
				t.Fatalf("the system is not held after time %d", i+1)
			}
		}
	})

	// Verify what each step sends.
	t.Run("Steps", func(t *testing.T) {
		for _, c := range []struct {
			at   int
			args []string
			want string
		}{
			{0, []string{"next"}, "NXT,CFREQ,12,,1"},
			{2, []string{"next", "channel"}, "NXT,TGID,22,,1"},
			{0, []string{"previous", "department", "--count", "2"}, "PRV,DEPT,11,10,2"},
			{0, []string{"next", "system"}, "NXT,SYS,10,,1"},
		} {
			r := newRadio()
			r.at = c.at
			r.held[places[c.at].channel] = true
			if _, _, err := execute(r, c.args...); err != nil {
				t.Fatalf("%v: %v", c.args, err)
			}
			if got := strings.Join(r.sent, " "); got != c.want {
				t.Errorf("%v sent %q, want %q", c.args, got, c.want)
			}
		}
	})

	// Verify that an unknown level is refused.
	t.Run("BadLevel", func(t *testing.T) {
		if _, _, err := execute(newRadio(), "next", "site"); err == nil {
			t.Fatal("stepping by site was accepted")
		}
	})
}

// Test_apply tests the failures of the apply function, whose success is covered
// through New.
//
// Coverage: 100% (5 test cases covering the paths New does not)
//
// Test cases:
//   - NotScanning: a scanner that will not return to scanning is reported
//   - Refused: a refused hold is reported
//   - Elsewhere: a scanner that holds something else is put back and reported
//   - Abandoned: one that will not be put back is reported as well
//   - AskError: losing the scanner after the hold is reported
func Test_apply(t *testing.T) {
	fast(t)
	ctx := context.Background()
	never := func(device.ScannerInfo) bool { return false }

	// Verify that the scanner has to be scanning first.
	t.Run("NotScanning", func(t *testing.T) {
		r := newRadio()
		r.mode, r.jumpErr = "Custom Search", errors.New("no")
		app, _, _ := newApp(r.conn())
		if err := apply(ctx, app, device.New(r.conn()), device.System("10"), "it", never); err == nil {
			t.Fatal("a scanner that would not scan was not reported")
		}
	})

	// Verify that a refusal is reported.
	t.Run("Refused", func(t *testing.T) {
		r := newRadio()
		r.holdErr = device.ErrRejected
		app, _, _ := newApp(r.conn())
		err := apply(ctx, app, device.New(r.conn()), device.System("10"), "it", never)
		if !errors.Is(err, device.ErrRejected) {
			t.Fatalf("error = %v, want the refusal", err)
		}
	})

	// Verify that nothing is left held by mistake.
	t.Run("Elsewhere", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(r.conn())
		err := apply(ctx, app, device.New(r.conn()), device.ConventionalChannel("12"), "it", never)
		if err == nil || !strings.Contains(err.Error(), "has been returned to scanning") {
			t.Fatalf("error = %v, want it to say the scanner was put back", err)
		}
		if len(r.held) != 0 {
			t.Errorf("the scanner is still held on %v", r.held)
		}
	})

	// Verify that failing to put it back is said.
	t.Run("Abandoned", func(t *testing.T) {
		r := newRadio()
		r.jumpErr = errors.New("no")
		app, _, _ := newApp(r.conn())
		err := apply(ctx, app, device.New(r.conn()), device.ConventionalChannel("12"), "it", never)
		if err == nil || !strings.Contains(err.Error(), "would not return to scanning") {
			t.Fatalf("error = %v, want it to say the scanner was not put back", err)
		}
	})

	// Verify that losing the scanner is reported.
	t.Run("AskError", func(t *testing.T) {
		r := newRadio()
		conn := r.conn()
		conn.exec = func(command string) (string, error) {
			r.gone = strings.HasPrefix(command, "HLD")
			return r.command(command)
		}
		app, _, _ := newApp(conn)
		err := apply(ctx, app, device.New(conn), device.System("10"), "it", never)
		if err == nil || !strings.Contains(err.Error(), "the port is gone") {
			t.Fatalf("error = %v, want the lost port", err)
		}
	})
}

// Test_run tests the failures every worker shares.
//
// Coverage: 100% (3 test cases covering the refusals in each worker)
//
// Test cases:
//   - NoDevice: a scanner that cannot be reached is reported by every worker
//   - Gone: a scanner that will not answer is reported by every worker
//   - NoChannel: a channel the department does not hold is refused
func Test_run(t *testing.T) {
	fast(t)
	ctx := context.Background()
	workers := map[string]func(*appcontext.App) error{
		"get":        func(app *appcontext.App) error { return runGet(ctx, app) },
		"channel":    func(app *appcontext.App) error { return runChannel(ctx, app, "D11", "C12") },
		"department": func(app *appcontext.App) error { return runDepartment(ctx, app, "D11") },
		"system":     func(app *appcontext.App) error { return runSystem(ctx, app, "S10") },
		"step": func(app *appcontext.App) error {
			return runStep(ctx, app, levelChannel, 1, (*device.Scanner).Next)
		},
	}

	// Verify that having no scanner is reported.
	t.Run("NoDevice", func(t *testing.T) {
		for name, work := range workers {
			app, _, _ := newApp(nil)
			unreachable(app)
			if err := work(app); err == nil {
				t.Errorf("%s did not report a missing scanner", name)
			}
		}
	})

	// Verify that a silent scanner is reported.
	t.Run("Gone", func(t *testing.T) {
		for name, work := range workers {
			r := newRadio()
			r.gone = true
			app, _, _ := newApp(r.conn())
			if err := work(app); err == nil {
				t.Errorf("%s did not report a scanner that would not answer", name)
			}
		}
	})

	// Verify that nothing is sent for a channel that is not there.
	t.Run("NoChannel", func(t *testing.T) {
		r := newRadio()
		if _, _, err := execute(r, "channel", "D11", "99"); err == nil || len(r.sent) != 0 {
			t.Fatalf("error = %v having sent %q, want a refusal and nothing sent", err, r.sent)
		}
	})
}

// Test_runStep tests the failures of the runStep function, whose success is
// covered through New.
//
// Coverage: 100% (4 test cases covering the paths New does not)
//
// Test cases:
//   - NotHolding: a scanner that is scanning has nothing to step from
//   - OutOfRange: a count the scanner cannot take is refused
//   - Stayed: a scanner that does not move is reported
//   - AskError: losing the scanner after the step is reported
func Test_runStep(t *testing.T) {
	fast(t)

	// Verify that a channel has to be held.
	t.Run("NotHolding", func(t *testing.T) {
		_, _, err := execute(newRadio(), "next")
		if err == nil || !strings.Contains(err.Error(), "not holding a channel") {
			t.Fatalf("error = %v, want it to say nothing is held", err)
		}
	})

	// Verify that the range is named.
	t.Run("OutOfRange", func(t *testing.T) {
		r := newRadio()
		r.held["12"] = true
		_, _, err := execute(r, "next", "--count", "9")
		if err == nil || !strings.Contains(err.Error(), "want 1 to 8") {
			t.Fatalf("error = %v, want the range named", err)
		}
	})

	// Verify that an OK that moved nothing is not a success.
	t.Run("Stayed", func(t *testing.T) {
		r := newRadio()
		r.held["12"], r.ignore = true, true
		_, _, err := execute(r, "next")
		if err == nil || !strings.Contains(err.Error(), `still on "C12"`) {
			t.Fatalf("error = %v, want it to say where the scanner is", err)
		}
	})

	// Verify that losing the scanner is reported.
	t.Run("AskError", func(t *testing.T) {
		r := newRadio()
		r.held["12"] = true
		conn := r.conn()
		conn.exec = func(command string) (string, error) {
			r.gone = true
			return "", nil
		}
		app, _, _ := newApp(conn)
		if err := runStep(context.Background(), app, levelChannel, 1, (*device.Scanner).Next); err == nil {
			t.Fatal("a lost scanner was not reported")
		}
	})
}

// Test_show tests the parts of the show function New does not reach.
//
// Coverage: 100% (2 test cases covering the remaining formats)
//
// Test cases:
//   - Other: a hold on something that is not stored is named by its mode
//   - JSON: the report is an object
func Test_show(t *testing.T) {
	// Verify a hold that is not on a stored entry.
	t.Run("Other", func(t *testing.T) {
		r := newRadio()
		r.mode = "Quick Search Hold"
		out, _, err := execute(r)
		if err != nil || out != "holding:    Quick Search Hold\n" {
			t.Fatalf("wrote %q with error %v, want the mode", out, err)
		}
	})

	// Verify the object a script gets.
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := newApp(newRadio().conn())
		app.Config.Output = appcontext.OutputJSON
		if err := runGet(context.Background(), app); err != nil {
			t.Fatalf("runGet: %v", err)
		}
		if !strings.Contains(out.String(), `"held": "none"`) {
			t.Errorf("wrote %q, want nothing held", out)
		}
	})
}

// Test_wait tests the wait function's one path its callers do not reach.
//
// Coverage: 100% (1 test case covering the cancelled path)
//
// Test cases:
//   - Cancelled: the wait ends when the context does
func Test_wait(t *testing.T) {
	// Verify that a cancelled wait stops.
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, err := wait(ctx, device.New(newRadio().conn()), func(device.ScannerInfo) bool { return false })
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want the cancellation", err)
		}
	})
}

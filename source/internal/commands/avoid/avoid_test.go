// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package avoid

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

// fast shortens the wait for a change to show up, for the length of one test.
func fast(t *testing.T) {
	t.Helper()
	polls, gap := checkPolls, checkGap
	t.Cleanup(func() { checkPolls, checkGap = polls, gap })
	checkPolls, checkGap = 2, time.Millisecond
}

// radio is a scanner with one list in it. The list holds a conventional system
// and a trunked one, so that every kind of entry is there to be avoided.
type radio struct {
	state map[string]string // How each index is avoided, in the scanner's words
	sent  []string          // The avoid commands it was given
	err   error             // What it answers an avoid with, when not nil
	stuck bool              // Whether it answers OK and changes nothing
	fail  string            // The request that fails, when not empty
}

// newRadio returns a scanner avoiding nothing.
func newRadio() *radio { return &radio{state: map[string]string{}} }

// conn returns a connection to the scanner.
func (r *radio) conn() *fakeConn {
	word := func(index string) string {
		if w := r.state[index]; w != "" {
			return w
		}
		return "Off"
	}
	return &fakeConn{
		exec: func(command string) (string, error) {
			r.sent = append(r.sent, command)
			if r.err != nil || r.stuck {
				return "", r.err
			}
			f := strings.Split(command, ",")
			r.state[f[2]] = map[string]string{"1": "Avoid", "2": "T-Avoid", "3": "Off"}[f[4]]
			return "", nil
		},
		execXML: func(command string) (string, error) {
			if command == r.fail {
				return "", errors.New("the port is gone")
			}
			body := map[string]string{
				"GLT,FL":       `<FL Name="List" Index="1"/>`,
				"GLT,SYS,1":    `<SYS Name="Town" Index="10" Avoid="%[1]s"/><SYS Name="Trunk" Index="20" Avoid="%[2]s"/>`,
				"GLT,DEPT,10":  `<DEPT Name="Fire" Index="11" Avoid="%[3]s"/>`,
				"GLT,DEPT,20":  `<DEPT Name="Police" Index="21" Avoid="%[4]s"/>`,
				"GLT,SITE,20":  `<SITE Name="Hill" Index="22" Avoid="%[5]s"/>`,
				"GLT,CFREQ,11": `<CFREQ Name="Main" Index="12" Freq="155.0" Avoid="%[6]s"/>`,
				"GLT,TGID,21":  `<TGID Name="Patrol" Index="23" TGID="9051" Avoid="%[7]s"/>`,
			}[command]
			for i, index := range []string{"10", "20", "11", "21", "22", "12", "23"} {
				body = strings.ReplaceAll(body, fmt.Sprintf("%%[%d]s", i+1), word(index))
			}
			return "<GLT>" + body + "</GLT>", nil
		},
	}
}

// TestNew covers the command New builds, including the closures it hands cobra.
//
// Coverage: 100% (3 test cases covering the list and all four subcommands)
//
// Test cases:
//   - Lists: the command on its own lists what is avoided, and only reads
//   - Kinds: each subcommand sends the keyword and index of its own kind
//   - Contradiction: --off with --permanent is refused before anything is sent
func TestNew(t *testing.T) {
	fast(t)

	// Verify that the bare command lists.
	t.Run("Lists", func(t *testing.T) {
		app, _, errs := newApp(newRadio().conn())
		cmd := New(app)
		cmd.SetArgs(nil)
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("avoid: %v", err)
		}
		if !strings.Contains(errs.String(), "Nothing in your favorites lists") {
			t.Errorf("wrote %q, want it to say nothing is avoided", errs)
		}
		if cmd.Annotations[appcontext.OnlyReads] != "true" {
			t.Error("the listing is not marked as only reading")
		}
	})

	// Verify what each kind sends.
	t.Run("Kinds", func(t *testing.T) {
		for _, c := range []struct {
			args []string
			want string
		}{
			{[]string{"system", "Town"}, "AVD,SYS,10,,2"},
			{[]string{"department", "Fire", "--permanent"}, "AVD,DEPT,11,10,1"},
			{[]string{"site", "Hill", "--off"}, "AVD,SITE,22,,3"},
			{[]string{"channel", "Fire", "Main"}, "AVD,CFREQ,12,,2"},
			{[]string{"channel", "Police", "Patrol"}, "AVD,TGID,23,,2"},
		} {
			r := newRadio()
			app, _, _ := newApp(r.conn())
			cmd := New(app)
			cmd.SetArgs(c.args)
			if err := cmd.ExecuteContext(context.Background()); err != nil {
				t.Fatalf("%v: %v", c.args, err)
			}
			if len(r.sent) != 1 || r.sent[0] != c.want {
				t.Errorf("%v sent %q, want %q", c.args, r.sent, c.want)
			}
		}
	})

	// Verify that opposite flags are refused.
	t.Run("Contradiction", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(r.conn())
		cmd := New(app)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs([]string{"system", "Town", "--off", "--permanent"})
		if err := cmd.ExecuteContext(context.Background()); err == nil || len(r.sent) != 0 {
			t.Fatalf("error = %v having sent %q, want a refusal and nothing sent", err, r.sent)
		}
	})
}

// Test_avoided tests the avoided function with 100% coverage.
//
// Coverage: 100% (1 test case covering every word)
//
// Test cases:
//   - Words: the three known words are translated and any other is passed on
func Test_avoided(t *testing.T) {
	// Verify every word, known or not.
	t.Run("Words", func(t *testing.T) {
		for word, want := range map[string]string{
			"Off": "off", "T-Avoid": "temporary", "Avoid": "permanent", "New": "New",
		} {
			if got := avoided(word); got != want {
				t.Errorf("avoided(%q) = %q, want %q", word, got, want)
			}
		}
	})
}

// Test_collect tests the collect function with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Everything: every kind of entry is found, with what holds it
//   - ReadErrors: a failure in any of the lists is passed on
func Test_collect(t *testing.T) {
	// Verify that all four kinds are reported.
	t.Run("Everything", func(t *testing.T) {
		r := newRadio()
		r.state = map[string]string{"10": "Avoid", "22": "T-Avoid", "21": "Avoid", "23": "T-Avoid"}
		all, err := collect(context.Background(), device.New(r.conn()))
		if err != nil {
			t.Fatalf("collect: %v", err)
		}
		want := "[{system Town 10  permanent} {site Hill 22 Trunk temporary} " +
			"{department Police 21 Trunk permanent} {channel Patrol 23 Police temporary}]"
		if got := fmt.Sprint(all); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})

	// Verify that no failure is swallowed into a short list.
	t.Run("ReadErrors", func(t *testing.T) {
		for _, command := range []string{"GLT,FL", "GLT,SITE,10", "GLT,DEPT,10", "GLT,CFREQ,11"} {
			r := newRadio()
			r.fail = command
			if _, err := collect(context.Background(), device.New(r.conn())); err == nil {
				t.Errorf("a failure of %s was not reported", command)
			}
		}
	})
}

// Test_find tests the failures of the four lookups, whose successes are covered
// through New.
//
// Coverage: 100% (1 test case covering the refusal in each)
//
// Test cases:
//   - Missing: an entry that is not there is refused at every level
func Test_find(t *testing.T) {
	// Verify that each lookup reports what it could not find.
	t.Run("Missing", func(t *testing.T) {
		for name, look := range map[string]lookup{
			"department of a channel": findChannel("nope", "Main"),
			"channel":                 findChannel("Fire", "nope"),
			"department":              findDepartment("nope"),
			"site":                    findSite("nope"),
			"system":                  findSystem("nope"),
		} {
			if _, err := look(context.Background(), device.New(newRadio().conn())); err == nil {
				t.Errorf("a missing %s was not reported", name)
			}
		}
	})
}

// Test_runList tests the runList function with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - NoDevice: a scanner that cannot be reached is reported
//   - ReadError: a list that cannot be read is reported
//   - Table: the entries are written as a table
//   - JSON: nothing avoided is an empty array rather than null
func Test_runList(t *testing.T) {
	// Verify that having no scanner is reported.
	t.Run("NoDevice", func(t *testing.T) {
		app, _, _ := newApp(nil)
		unreachable(app)
		if err := runList(context.Background(), app); err == nil {
			t.Fatal("a missing scanner was not reported")
		}
	})

	// Verify that a failed read is reported.
	t.Run("ReadError", func(t *testing.T) {
		r := newRadio()
		r.fail = "GLT,FL"
		app, _, _ := newApp(r.conn())
		if err := runList(context.Background(), app); err == nil {
			t.Fatal("a failed read was not reported")
		}
	})

	// Verify the table.
	t.Run("Table", func(t *testing.T) {
		r := newRadio()
		r.state["12"] = "T-Avoid"
		app, out, _ := newApp(r.conn())
		if err := runList(context.Background(), app); err != nil {
			t.Fatalf("runList: %v", err)
		}
		if want := "KIND     NAME  IN    AVOIDED\nchannel  Main  Fire  temporary\n"; out.String() != want {
			t.Errorf("wrote %q, want %q", out, want)
		}
	})

	// Verify that an empty answer is still a list.
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := newApp(newRadio().conn())
		app.Config.Output = appcontext.OutputJSON
		if err := runList(context.Background(), app); err != nil {
			t.Fatalf("runList: %v", err)
		}
		if strings.TrimSpace(out.String()) != "[]" {
			t.Errorf("wrote %q, want an empty array", out)
		}
	})
}

// Test_runSet tests the runSet function with 100% coverage.
//
// Coverage: 100% (8 test cases covering all branches)
//
// Test cases:
//   - NoDevice: a scanner that cannot be reached is reported
//   - NotFound: an entry that is not there is refused with nothing sent
//   - Text: each of the three changes says what it did
//   - JSON: the entry is reported as it now is
//   - Refused: a refusal points at the menu it comes from
//   - Failed: any other failure is passed on
//   - Ignored: an OK that changed nothing is an error
//   - ReadBackError: a change that cannot be confirmed is reported
func Test_runSet(t *testing.T) {
	fast(t)
	ctx := context.Background()

	// Verify that having no scanner is reported.
	t.Run("NoDevice", func(t *testing.T) {
		app, _, _ := newApp(nil)
		unreachable(app)
		if err := runSet(ctx, app, findSystem("Town"), options{}); err == nil {
			t.Fatal("a missing scanner was not reported")
		}
	})

	// Verify that nothing is sent for an entry that is not there.
	t.Run("NotFound", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(r.conn())
		if err := runSet(ctx, app, findSystem("99"), options{}); err == nil || len(r.sent) != 0 {
			t.Fatalf("error = %v having sent %q, want a refusal and nothing sent", err, r.sent)
		}
	})

	// Verify each sentence.
	t.Run("Text", func(t *testing.T) {
		for want, opts := range map[string]options{
			"Avoiding system \"Town\" until the scanner restarts.\n": {},
			"Avoiding system \"Town\" until it is undone.\n":         {permanent: true},
			"No longer avoiding system \"Town\".\n":                  {off: true},
		} {
			app, out, _ := newApp(newRadio().conn())
			if err := runSet(ctx, app, findSystem("Town"), opts); err != nil {
				t.Fatalf("runSet: %v", err)
			}
			if out.String() != want {
				t.Errorf("wrote %q, want %q", out, want)
			}
		}
	})

	// Verify that the object carries the new state.
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := newApp(newRadio().conn())
		app.Config.Output = appcontext.OutputJSON
		if err := runSet(ctx, app, findSystem("Town"), options{}); err != nil {
			t.Fatalf("runSet: %v", err)
		}
		if !strings.Contains(out.String(), `"avoided": "temporary"`) {
			t.Errorf("wrote %q, want the new state", out)
		}
	})

	// Verify that a refusal names the fix.
	t.Run("Refused", func(t *testing.T) {
		r := newRadio()
		r.err = device.ErrRejected
		app, _, _ := newApp(r.conn())
		err := runSet(ctx, app, findSystem("Town"), options{})
		if err == nil || !strings.Contains(err.Error(), "radiocli scan") {
			t.Fatalf("error = %v, want the fix named", err)
		}
	})

	// Verify that another failure is not blamed on a menu.
	t.Run("Failed", func(t *testing.T) {
		r := newRadio()
		r.err = errors.New("the port is gone")
		app, _, _ := newApp(r.conn())
		if err := runSet(ctx, app, findSystem("Town"), options{}); !errors.Is(err, r.err) {
			t.Fatalf("error = %v, want the failure itself", err)
		}
	})

	// Verify that the scanner's OK is not taken at its word.
	t.Run("Ignored", func(t *testing.T) {
		r := newRadio()
		r.stuck = true
		app, out, _ := newApp(r.conn())
		err := runSet(ctx, app, findSystem("Town"), options{})
		if err == nil || !strings.Contains(err.Error(), `still reports it as "off"`) || out.Len() != 0 {
			t.Fatalf("error = %v having written %q, want the mismatch and no success", err, out)
		}
	})

	// Verify that failing to read it back is reported.
	t.Run("ReadBackError", func(t *testing.T) {
		r := newRadio()
		conn := r.conn()
		answer := conn.exec
		conn.exec = func(command string) (string, error) {
			r.fail = "GLT,FL"
			return answer(command)
		}
		app, _, _ := newApp(conn)
		err := runSet(ctx, app, findSystem("Town"), options{})
		if err == nil || !strings.Contains(err.Error(), "back") {
			t.Fatalf("error = %v, want the failed read", err)
		}
	})
}

// Test_settled tests the settled function's one path runSet does not reach.
//
// Coverage: 100% (1 test case covering the cancelled path)
//
// Test cases:
//   - Cancelled: the wait ends when the context does
func Test_settled(t *testing.T) {
	// Verify that a cancelled wait stops.
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		f := found{reread: func(context.Context) (string, error) { return "Off", nil }}
		if _, err := settled(ctx, f, avoidedTemporary); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want the cancellation", err)
		}
	})
}

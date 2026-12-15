// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/15/2026

package discover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
)

// stocked returns a scanner holding this session with two runs, somebody else's
// session with none, and a run whose session is gone.
func stocked() *radio {
	r := newRadio()
	r.sessions = []string{"CASS", session}
	r.limits = [2]string{"150.000000", "160.000000"}
	r.runs = []string{"MARLINTON_RUN0001", session + "_RUN0002", session + "_RUN0003"}
	return r
}

// cutShort makes a scanner leave all but its first session out of the list.
func cutShort(r *radio) *radio {
	r.before = func(command string) (string, error, bool) {
		return `<GLT><CNV_DISCOV Name="CASS" Lower=" 150.000000MHz" Upper=" 160.000000MHz"/>` +
			`<Footer No="1" EOT="0"/></GLT>`, nil, command == "GLT,CNV_DISCOV"
	}
	return r
}

// Test_newDelete covers the delete subcommand and the closure it hands cobra.
//
// Coverage: 100% (1 test case covering the closure)
//
// Test cases:
//   - Runs: the name and the confirmation reach the scanner
func Test_newDelete(t *testing.T) {
	quick(t)

	// Verify the command deletes what it is given
	t.Run("Runs", func(t *testing.T) {
		r := stocked()
		app, out, _ := quiet(t, r)
		cmd := New(app)
		cmd.SetArgs([]string{"delete", session, "--yes"})
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("running the command: %v", err)
		}
		if len(r.sessions) != 1 || out.String() != "deleted "+session+"\n" {
			t.Errorf("left %v and wrote %q", r.sessions, out)
		}
	})
}

// Test_newList covers the list subcommand and the closure it hands cobra.
//
// Coverage: 100% (1 test case covering the closure)
//
// Test cases:
//   - Runs: executing it writes the table
func Test_newList(t *testing.T) {
	quick(t)

	// Verify the command lists what is there
	t.Run("Runs", func(t *testing.T) {
		app, out, _ := quiet(t, stocked())
		cmd := New(app)
		cmd.SetArgs([]string{"list"})
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("running the command: %v", err)
		}
		if !strings.Contains(out.String(), session+"_RUN0002, "+session+"_RUN0003") {
			t.Errorf("wrote %q", out)
		}
	})
}

// Test_group covers filing runs under their sessions.
//
// Coverage: 100% (1 test case covering every branch)
//
// Test cases:
//   - Files: each run goes under its session, and one without stands alone
func Test_group(t *testing.T) {
	// Verify nothing is lost and nothing is listed twice
	t.Run("Files", func(t *testing.T) {
		got := group([]catalog.DiscoverySession{{Name: "CASS", Lower: "1", Upper: "2"}, {Name: "DURBIN"}},
			[]string{"MARLINTON_RUN0001", "CASS_RUN0002"})
		want := []saved{
			{Name: "CASS", Lower: "1", Upper: "2", Runs: []string{"CASS_RUN0002"}},
			{Name: "DURBIN", Runs: []string{}},
			{Name: "MARLINTON_RUN0001", Runs: []string{"MARLINTON_RUN0001"}},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, wanted %+v", got, want)
		}
	})
}

// Test_readSaved covers reading what the scanner holds.
//
// Coverage: 100% (3 test cases, the last failing at every command in turn)
//
// Test cases:
//   - NoRuns: a scanner with sessions and no runs is not an error
//   - CutShort: the menu supplies the sessions the list left out
//   - Interrupted: a port lost at any point is reported
func Test_readSaved(t *testing.T) {
	quick(t)

	// Verify the notice shown in place of an empty list is understood
	t.Run("NoRuns", func(t *testing.T) {
		r := stocked()
		r.runs = nil
		sessions, runs, err := readSaved(context.Background(), connect(t, r))
		if err != nil || len(sessions) != 2 || len(runs) != 0 {
			t.Errorf("got %v and %v, %v", sessions, runs, err)
		}
	})

	// Verify a session missing from the list is still found, once
	t.Run("CutShort", func(t *testing.T) {
		sessions, runs, err := readSaved(context.Background(), connect(t, cutShort(stocked())))
		if err != nil {
			t.Fatalf("readSaved: %v", err)
		}
		if len(sessions) != 2 || sessions[0].Lower == "" || sessions[1].Name != session || sessions[1].Lower != "" {
			t.Errorf("got %+v", sessions)
		}
		if len(runs) != 3 {
			t.Errorf("got the runs %v", runs)
		}
	})

	// Verify losing the port is reported wherever it happens
	t.Run("Interrupted", func(t *testing.T) {
		whole := cutShort(stocked())
		if _, _, err := readSaved(context.Background(), connect(t, whole)); err != nil {
			t.Fatalf("readSaved: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			r := cutShort(stocked())
			listing, count := r.before, 0
			r.before = func(command string) (string, error, bool) {
				if count++; count >= n {
					return "", errHiccup, true
				}
				return listing(command)
			}
			if _, _, err := readSaved(context.Background(), connect(t, r)); !errors.Is(err, errHiccup) {
				t.Errorf("losing the port at command %d, %q, gave: %v", n, whole.sent[n-1], err)
			}
		}
	})
}

// Test_renderSaved covers writing what the scanner holds.
//
// Coverage: 100% (3 test cases covering every branch)
//
// Test cases:
//   - Table: a missing range reads as a dash
//   - JSON: nothing held is an empty array
//   - Nothing: the table is replaced by a note
func Test_renderSaved(t *testing.T) {
	// Verify the table
	t.Run("Table", func(t *testing.T) {
		app, out, _ := quiet(t, newRadio())
		if err := renderSaved(app, []saved{{Name: "CASS", Runs: []string{}}}); err != nil {
			t.Fatalf("renderSaved: %v", err)
		}
		if want := "NAME  LOWER  UPPER  RUNS\nCASS  -      -      -\n"; out.String() != want {
			t.Errorf("wrote %q, wanted %q", out, want)
		}
	})

	// Verify a script can always range over the answer
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		if err := renderSaved(app, group(nil, nil)); err != nil || strings.TrimSpace(out.String()) != "[]" {
			t.Errorf("wrote %q, %v", out, err)
		}
	})

	// Verify nothing held is said rather than shown as a bare heading
	t.Run("Nothing", func(t *testing.T) {
		app, out, notes := quiet(t, newRadio())
		if err := renderSaved(app, nil); err != nil || out.Len() != 0 || !strings.Contains(notes.String(), "no sweeps") {
			t.Errorf("wrote %q and said %q, %v", out, notes, err)
		}
	})
}

// Test_runDelete covers deleting by name.
//
// Coverage: 100% (6 test cases covering every branch)
//
// Test cases:
//   - Session: the session and all its runs go, and nothing else
//   - Run: one run goes, and its session stays
//   - Refused: no confirmation and an unknown name change nothing
//   - JSON: what went is reported in the shared shape
//   - NoScanner: a scanner that cannot be reached is reported
//   - Interrupted: a port lost at any point is reported
func Test_runDelete(t *testing.T) {
	quick(t)

	// Verify a session takes its runs with it and nobody else's
	t.Run("Session", func(t *testing.T) {
		r := stocked()
		app, _, _ := quiet(t, r)
		if err := runDelete(context.Background(), app, session, true); err != nil {
			t.Fatalf("runDelete: %v", err)
		}
		if !reflect.DeepEqual(r.sessions, []string{"CASS"}) || !reflect.DeepEqual(r.runs, []string{"MARLINTON_RUN0001"}) ||
			r.screen != "scan" {
			t.Errorf("left %v and %v, showing %q", r.sessions, r.runs, r.screen)
		}
	})

	// Verify one run can go by itself
	t.Run("Run", func(t *testing.T) {
		r := stocked()
		app, _, _ := quiet(t, r)
		if err := runDelete(context.Background(), app, session+"_RUN0003", true); err != nil {
			t.Fatalf("runDelete: %v", err)
		}
		if len(r.sessions) != 2 || !reflect.DeepEqual(r.runs, []string{"MARLINTON_RUN0001", session + "_RUN0002"}) {
			t.Errorf("left %v and %v", r.sessions, r.runs)
		}
	})

	// Verify a refusal changes nothing and says what would have gone
	t.Run("Refused", func(t *testing.T) {
		for _, c := range []struct {
			name, want string
			yes        bool
		}{
			{session, "removes it and its results", false},
			{session + "_RUN0003", "removes " + session + "_RUN0003 from", false},
			{"DURBIN", "discover list", true},
		} {
			r := stocked()
			app, _, _ := quiet(t, r)
			err := runDelete(context.Background(), app, c.name, c.yes)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%q gave %v, wanted it to mention %q", c.name, err, c.want)
			}
			if len(r.sessions) != 2 || len(r.runs) != 3 || r.screen != "scan" {
				t.Errorf("%q left %v and %v, showing %q", c.name, r.sessions, r.runs, r.screen)
			}
		}
	})

	// Verify the answer for a script
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet(t, stocked())
		app.Config.Output = appcontext.OutputJSON
		if err := runDelete(context.Background(), app, session, true); err != nil {
			t.Fatalf("runDelete: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("reading %q: %v", out, err)
		}
		if got["action"] != "deleted" || got["kind"] != "discovery session" || got["name"] != session {
			t.Errorf("got %v", got)
		}
	})

	// Verify there being no scanner is reported
	t.Run("NoScanner", func(t *testing.T) {
		if err := runDelete(context.Background(), unplugged(), session, true); err == nil {
			t.Error("expected an error with no scanner")
		}
	})

	// Verify losing the port is reported wherever it happens
	t.Run("Interrupted", func(t *testing.T) {
		whole := stocked()
		app, _, _ := quiet(t, whole)
		if err := runDelete(context.Background(), app, session, true); err != nil {
			t.Fatalf("runDelete: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			app, out, _ := quiet(t, failing(stocked(), "", n))
			if err := runDelete(context.Background(), app, session, true); err == nil && out.Len() == 0 {
				t.Errorf("losing the port at command %d, %q, was not reported", n, whole.sent[n-1])
			}
		}
	})
}

// Test_runList covers listing.
//
// Coverage: 100% (3 test cases covering every branch)
//
// Test cases:
//   - Lists: everything held is written and the scanner goes back to scanning
//   - NoScanner: a scanner that cannot be reached is reported
//   - Fails: a list that cannot be read is reported
func Test_runList(t *testing.T) {
	quick(t)

	// Verify the listing
	t.Run("Lists", func(t *testing.T) {
		r := stocked()
		app, out, _ := quiet(t, r)
		app.Config.Output = appcontext.OutputJSON
		if err := runList(context.Background(), app); err != nil {
			t.Fatalf("runList: %v", err)
		}
		var got []saved
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("reading %q: %v", out, err)
		}
		if len(got) != 3 || len(got[1].Runs) != 2 || got[2].Name != "MARLINTON_RUN0001" || r.screen != "scan" {
			t.Errorf("got %+v, showing %q", got, r.screen)
		}
	})

	// Verify there being no scanner is reported
	t.Run("NoScanner", func(t *testing.T) {
		if err := runList(context.Background(), unplugged()); err == nil {
			t.Error("expected an error with no scanner")
		}
	})

	// Verify a failed read is reported
	t.Run("Fails", func(t *testing.T) {
		app, _, _ := quiet(t, failing(stocked(), "", 1))
		if err := runList(context.Background(), app); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
}

// Test_settleUp covers returning the scanner.
//
// Coverage: 100% (1 test case covering both branches)
//
// Test cases:
//   - Reports: the first thing to go wrong is the one reported
func Test_settleUp(t *testing.T) {
	quick(t)

	// Verify a failed return never hides why the command failed
	t.Run("Reports", func(t *testing.T) {
		cause := errors.New("no such sweep")
		lost := func() *radio { return failing(newRadio(), "", 1) }
		if err := settleUp(context.Background(), connect(t, lost()), cause); err != cause {
			t.Errorf("expected the cause, got: %v", err)
		}
		if err := settleUp(context.Background(), connect(t, lost()), nil); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed return, got: %v", err)
		}
	})
}

// unplugged returns an application context whose scanner is not there.
func unplugged() *appcontext.App {
	app := appcontext.New()
	app.Stdout, app.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
	app.Config.Device = "/dev/does-not-exist"
	return app
}

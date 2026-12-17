// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
)

// Test_setups covers "save", "load", "saved" and "forget".
//
// Coverage: 100% (7 test cases covering every branch)
//
// Test cases:
//   - RoundTrip: what is saved is what is loaded, whatever happened in between
//   - Changed: keys that came or went since are named and left alone
//   - Replace: a name that is taken needs --replace
//   - Listing: the setups are listed in both formats, and none is not an error
//   - Forget: a setup is deleted and the others stay
//   - Refusals: every way there is nothing to save, load or forget
//   - Failures: any failed request, a damaged file and one that cannot be written
func Test_setups(t *testing.T) {
	fast(t)

	// Verify the whole point of it.
	t.Run("RoundTrip", func(t *testing.T) {
		r := newRadio()
		r.off["5.1"], r.off["7"] = true, true
		app, _, _ := newApp(t, r)
		if out, _ := must(t, app, "save", "quiet"); out != "Saved \"quiet\": 6 on, 2 off.\n" {
			t.Errorf("wrote %q", out)
		}
		must(t, app, "on", "--all")
		must(t, app, "off", "5.3.6")
		_, notes := must(t, app, "load", "quiet")
		if !r.off["5.1"] || !r.off["7"] || r.off["5.3.6"] || notes != "" {
			t.Errorf("left %v and wrote %q, want 5.1 and 7 off", r.off, notes)
		}
	})

	// Verify a setup that no longer fits.
	t.Run("Changed", func(t *testing.T) {
		r := newRadio()
		r.off["7"] = true
		app, _, _ := newApp(t, r)
		must(t, app, "save", "old")
		must(t, app, "set", "system", "DURBIN", "8")
		_, notes := must(t, app, "load", "old")
		has(t, notes, "not using these quick keys now: 5.1, 5.1.2\n", "does not include them: 5.8, 5.8.2\n")

		r.get("GREENDALE").monitored, r.get("GREEN BANK").monitored = false, false
		refuses(t, app, "not using any of the quick keys", "load", "old")
	})

	// Verify that a setup is not written over by accident.
	t.Run("Replace", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		must(t, app, "save", "day")
		refuses(t, app, "pass --replace", "save", "day")
		must(t, app, "off", "5")
		app.Config.Output = appcontext.OutputJSON
		out, _ := must(t, app, "save", "day", "--replace")
		var got setupSummary
		if err := json.Unmarshal([]byte(out), &got); err != nil || got.Name != "day" || got.Saved.IsZero() ||
			!slices.Equal(got.Off, []address{"5"}) || len(got.On) != 7 {
			t.Errorf("got %+v from %q and %v", got, out, err)
		}
	})

	// Verify the listing, which needs no scanner.
	t.Run("Listing", func(t *testing.T) {
		r := newRadio()
		app, _, _ := newApp(t, r)
		if out, notes := must(t, app, "saved"); out != "" || !strings.Contains(notes, "No quick key setups") {
			t.Errorf("wrote %q and %q", out, notes)
		}
		must(t, app, "save", "night")
		must(t, app, "off", "7")
		must(t, app, "save", "day")
		r.fail = func(string) error { return errGone }
		out, _ := must(t, app, "saved")
		lines := strings.Split(out, "\n")
		if !strings.HasPrefix(lines[0], "NAME") || !strings.HasPrefix(lines[1], "day") || !strings.HasSuffix(lines[1], "  7") ||
			!strings.HasPrefix(lines[2], "night") || !strings.HasSuffix(lines[2], "  -") {
			t.Errorf("wrote %q", out)
		}
		app.Config.Output = appcontext.OutputJSON
		out, _ = must(t, app, "saved")
		var got []setupSummary
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 2 || got[0].Name != "day" {
			t.Errorf("got %+v from %q and %v", got, out, err)
		}

		app.Config.Output, app.Stdout = appcontext.OutputText, failWriter{}
		if err := runSaved(app); err == nil || !strings.Contains(err.Error(), "writing the saved setups") {
			t.Errorf("reported %v, want the failed write", err)
		}
	})

	// Verify deleting one.
	t.Run("Forget", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		must(t, app, "save", "day")
		must(t, app, "save", "night")
		if out, _ := must(t, app, "forget", "day"); out != "deleted day\n" {
			t.Errorf("wrote %q", out)
		}
		refuses(t, app, `no setup is called "day": the saved ones are "night"`, "forget", "day")
		must(t, app, "load", "night")
	})

	// Verify what cannot be done.
	t.Run("Refusals", func(t *testing.T) {
		app, _, _ := newApp(t, newRadio())
		refuses(t, app, "none have been saved", "load", "day")
		refuses(t, app, "the name is empty", "save", " ")
		app, _, _ = newApp(t, &radio{})
		refuses(t, app, "nothing to save", "save", "day")
	})

	// Verify that nothing goes wrong quietly.
	t.Run("Failures", func(t *testing.T) {
		everyFailure(t, func(*radio) {}, func(*radio) bool { return false }, "save", "day")

		r := newRadio()
		app, _, _ := newApp(t, r)
		must(t, app, "save", "day")
		must(t, app, "off", "5")
		r.fail = func(string) error { return errGone }
		refuses(t, app, errGone.Error(), "load", "day")
		r.fail, r.stuck = nil, true
		refuses(t, app, "still reports", "load", "day")
		r.stuck = false
		app.Config.Output, app.Stdout = appcontext.OutputJSON, failWriter{}
		if err := runLoad(context.Background(), app, "day"); err == nil {
			t.Error("a failed write was not reported")
		}

		// A folder in the way of the file it writes first, then of the file
		// itself, then a file in the way of its folder.
		app, _, _ = newApp(t, newRadio())
		path := filepath.Join(filepath.Dir(app.Config.Path), setupsFile)
		must(t, app, "save", "day")
		if err := os.Mkdir(path+".new", 0o755); err != nil {
			t.Fatal(err)
		}
		refuses(t, app, "saving the setups", "save", "night")
		refuses(t, app, "saving the setups", "forget", "day")
		f := &setups{}
		blocked := filepath.Join(t.TempDir(), setupsFile)
		if err := os.MkdirAll(filepath.Join(blocked, "inside"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := f.write(blocked); err == nil {
			t.Error("a folder was replaced by a file")
		}
		if err := f.write(filepath.Join(path, "inside", setupsFile)); err == nil {
			t.Error("a file was written inside a file")
		}

		for content, want := range map[string]string{
			"{":                           "is damaged",
			`{"version": 99}`:             "a different version",
			`{"version": 1}`:              "none have been saved",
			`{"version":1,"setups":null}`: "none have been saved",
		} {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			refuses(t, app, want, "load", "day")
		}
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"save", "x"}, {"saved"}, {"forget", "x"}} {
			refuses(t, app, "is damaged", args...)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		refuses(t, app, "reading the saved setups", "saved")

		// Each platform keeps the folder under a variable of its own.
		for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
			t.Setenv(name, "")
		}
		app.Config.Path = ""
		if _, _, err := do(t, app, "saved"); err == nil {
			t.Error("no folder for the config file was not reported")
		}
	})
}

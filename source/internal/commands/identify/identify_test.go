// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package identify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/hpdb"
)

// errPort is what a fake scanner fails with when a test tells it to.
var errPort = errors.New("the port hiccuped")

// failWriter is a stream that refuses everything written to it.
type failWriter struct{}

// Write refuses the bytes and says why.
func (failWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe closed") }

// fakeConn is a scanner that only knows where it is.
type fakeConn struct {
	position string // What it answers, empty to fail
}

// Info describes the connected scanner.
func (fakeConn) Info() device.Info { return device.Info{} }

// Execute answers with the position, or fails when there is none.
func (c fakeConn) Execute(context.Context, string) (string, error) {
	if c.position == "" {
		return "", errPort
	}
	return c.position, nil
}

// ExecuteXML answers as Execute does.
func (c fakeConn) ExecuteXML(ctx context.Context, command string) (string, error) {
	return c.Execute(ctx, command)
}

// Send does nothing.
func (fakeConn) Send(context.Context, string) error { return nil }

// Close releases nothing, because there is no port.
func (fakeConn) Close() error { return nil }

// backup makes a folder like one the backup command writes, holding a small
// database, and returns it.
func backup(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "HPDB")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"hpdb.cfg": "DateModified\t12/06/2026 17:00:02\r\nStateInfo\tStateId=54\tCountryId=1\tWest Virginia\tWV\r\n",
		"s_000054.hpd": "Conventional\tCountyId=2\tStateId=54\tPocahontas\tOff\t\tConventional\r\n" +
			"C-Group\tCGroupId=2\tCountyId=2\tSheriff\tOff\t38.400000\t-79.900000\t4.0\tCircle\r\n" +
			"C-Freq\tCFreqId=2\tCGroupId=2\tDispatch\tOff\t155500000\tFM\tTONE=C136.5\t2\r\n" +
			"C-Freq\tCFreqId=3\tCGroupId=2\tCar to Car\tOff\t155500000\tFM\tTONE=C67.0\t7\r\n" +
			"Trunk\tTrunkId=3\tStateId=54\tWV SIRN\tOff\t\tP25Standard\r\n" +
			"Site\tSiteId=4\tTrunkId=3\tMarlinton\tOff\t38.200000\t-80.000000\t20.0\tAUTO\tStandard\tWide\tCircle\t\t\t\t\t\t1A0\tGlobal\r\n" +
			"T-Freq\tTFreqId=0\tSiteId=4\t\t\t156080000\t1\tSrch\r\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// quiet returns an application context with a database imported and no scanner,
// writing to buffers, along with the buffers.
func quiet(t *testing.T) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	app := appcontext.New()
	out, notes := &bytes.Buffer{}, &bytes.Buffer{}
	app.Stdout, app.Stderr = out, notes
	app.Config.Path = filepath.Join(t.TempDir(), "config.json")
	app.FindDevices = func(context.Context, *slog.Logger) ([]device.Info, []string, error) { return nil, nil, nil }

	dir, err := hpdb.Dir(app.Config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hpdb.Import(context.Background(), filepath.Join(backup(t), "HPDB"), dir); err != nil {
		t.Fatal(err)
	}
	return app, out, notes
}

// execute runs the command as it would be typed.
func execute(app *appcontext.App, args ...string) error {
	cmd := New(app)
	cmd.SetArgs(args)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	return cmd.Execute()
}

// TestNew covers the command and its closure.
//
// Coverage: 100% (3 test cases covering the closure)
//
// Test cases:
//   - Wiring: the command is marked as one that only reads
//   - Runs: a tone and a position find the likeliest user with no scanner
//   - Refused: what cannot be looked up is refused
func TestNew(t *testing.T) {
	t.Run("Wiring", func(t *testing.T) {
		if cmd := New(appcontext.New()); cmd.Name() != "identify" || cmd.Annotations[appcontext.OnlyReads] != "true" {
			t.Errorf("got %+v", cmd)
		}
	})
	t.Run("Runs", func(t *testing.T) {
		app, out, notes := quiet(t)
		if err := execute(app, "155.5", "--tone", "CTCSS 136.5Hz", "--position", "38.433056,-79.839722"); err != nil {
			t.Fatal(err)
		}
		want := "MATCH     NAME        WHERE                                 SERVICE       TONE           DISTANCE  COVERED\n" +
			"strong    Dispatch    West Virginia / Pocahontas / Sheriff  Law Dispatch  CTCSS 136.5Hz  4.0 mi    yes\n" +
			"unlikely  Car to Car  West Virginia / Pocahontas / Sheriff  Law Tac       CTCSS 67.0Hz   4.0 mi    yes\n"
		if out.String() != want || notes.Len() != 0 {
			t.Errorf("expected:\n%s\ngot:\n%s\nand %q", want, out, notes)
		}
	})
	t.Run("Refused", func(t *testing.T) {
		app, _, _ := quiet(t)
		for want, args := range map[string][]string{
			"want one such as 155.550": {"abc"},
			"less than nothing":        {"155.5", "--limit", "-1"},
			"is not a tone":            {"155.5", "--tone", ""},
			"is not a position":        {"155.5", "--position", "here"},
		} {
			if err := execute(app, args...); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%v gave %v", args, err)
			}
		}
	})
}

// Test_locate covers asking the scanner where it is.
//
// Coverage: 100% (5 test cases covering every path)
//
// Test cases:
//   - Asks: the scanner's position is used
//   - NoScanner: no scanner is a note rather than a failure
//   - Several: not knowing which scanner is a failure
//   - Silent: a scanner that does not answer is a failure
//   - Unset: a scanner with no position is a note
func Test_locate(t *testing.T) {
	ctx := context.Background()

	t.Run("Asks", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.SetDevice(device.New(fakeConn{"38.433056,-79.839722,10.0"}))
		at, err := locate(ctx, app)
		if err != nil || at == nil || *at != (hpdb.Position{Latitude: 38.433056, Longitude: -79.839722}) {
			t.Errorf("got %v, %v", at, err)
		}
	})
	t.Run("NoScanner", func(t *testing.T) {
		app, _, notes := quiet(t)
		if at, err := locate(ctx, app); at != nil || err != nil || !strings.Contains(notes.String(), "no scanner") {
			t.Errorf("got %v, %v, saying %q", at, err, notes)
		}
	})
	t.Run("Several", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.FindDevices = func(context.Context, *slog.Logger) ([]device.Info, []string, error) {
			return make([]device.Info, 2), nil, nil
		}
		if _, err := locate(ctx, app); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("Silent", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.SetDevice(device.New(fakeConn{}))
		if _, err := locate(ctx, app); !errors.Is(err, errPort) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("Unset", func(t *testing.T) {
		app, _, notes := quiet(t)
		app.SetDevice(device.New(fakeConn{"0.000000,0.000000,0.0"}))
		if at, err := locate(ctx, app); at != nil || err != nil || !strings.Contains(notes.String(), "no position set") {
			t.Errorf("got %v, %v, saying %q", at, err, notes)
		}
	})
}

// Test_renderReport covers writing the matches.
//
// Coverage: 100% (3 test cases covering what TestNew does not)
//
// Test cases:
//   - Site: a trunked site is named with its system, with no distance to give
//   - Empty: a frequency nobody uses is said to be one
//   - CannotWrite: a closed pipe is reported
func Test_renderReport(t *testing.T) {
	site := report{Total: 1, Matches: []hpdb.Match{{Match: hpdb.Possible, Kind: hpdb.KindSite, Name: "Marlinton", System: "WV SIRN", State: "West Virginia"}}}
	t.Run("Site", func(t *testing.T) {
		app, out, _ := quiet(t)
		if err := renderReport(app, site); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(strings.Fields(out.String()), " "); !strings.HasSuffix(got,
			"possible Marlinton West Virginia / WV SIRN Trunked site - - -") {
			t.Errorf("got %q", got)
		}
	})
	t.Run("Empty", func(t *testing.T) {
		app, out, notes := quiet(t)
		if err := renderReport(app, report{Frequency: "1MHz"}); err != nil || out.Len() != 0 ||
			!strings.Contains(notes.String(), "Nothing in the database uses 1MHz") {
			t.Errorf("wrote %q and said %q, %v", out, notes, err)
		}
	})
	t.Run("CannotWrite", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.Stdout = failWriter{}
		if err := renderReport(app, site); err == nil {
			t.Error("output that went nowhere was not reported")
		}
	})
}

// Test_run covers a lookup from end to end.
//
// Coverage: 100% (5 test cases covering what TestNew does not)
//
// Test cases:
//   - Limits: the limit cuts the list and says how much is left
//   - JSON: without a position the answer holds nulls, and the full count
//   - NoDatabase: the way to get one is given before any scanner is looked for
//   - Nowhere: a machine with no place for a config file is reported
//   - Fails: a scanner or a database that cannot be read is reported
func Test_run(t *testing.T) {
	ctx := context.Background()
	const frequency = device.Frequency(155_500_000)
	here := &hpdb.Position{Latitude: 38.433056, Longitude: -79.839722}

	t.Run("Limits", func(t *testing.T) {
		app, out, notes := quiet(t)
		if err := run(ctx, app, frequency, hpdb.Tone{}, here, 1); err != nil ||
			strings.Count(out.String(), "\n") != 2 || !strings.Contains(notes.String(), "1 more not shown") {
			t.Errorf("wrote %q and said %q, %v", out, notes, err)
		}
	})
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet(t)
		app.Config.Output = appcontext.OutputJSON
		if err := run(ctx, app, frequency, hpdb.Tone{}, nil, 1); err != nil {
			t.Fatal(err)
		}
		var got report
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Frequency != "155.500000MHz" || got.Position != nil ||
			got.Published != "2026-12-06" || got.Total != 2 || len(got.Matches) != 1 || got.Matches[0].Distance != nil {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("NoDatabase", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.Config.Path = filepath.Join(t.TempDir(), "config.json")
		app.FindDevices = func(context.Context, *slog.Logger) ([]device.Info, []string, error) {
			t.Error("a scanner was looked for")
			return nil, nil, nil
		}
		if err := run(ctx, app, frequency, hpdb.Tone{}, nil, 1); !errors.Is(err, hpdb.ErrNone) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("Nowhere", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.Config.Path = ""
		for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
			t.Setenv(name, "")
		}
		if err := run(ctx, app, frequency, hpdb.Tone{}, here, 1); err == nil {
			t.Error("a database was found with nowhere to keep one")
		}
	})
	t.Run("Fails", func(t *testing.T) {
		app, _, _ := quiet(t)
		app.SetDevice(device.New(fakeConn{}))
		if err := run(ctx, app, frequency, hpdb.Tone{}, nil, 1); !errors.Is(err, errPort) {
			t.Errorf("got %v", err)
		}
		stopped, cancel := context.WithCancel(ctx)
		cancel()
		if err := run(stopped, app, frequency, hpdb.Tone{}, here, 1); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
}

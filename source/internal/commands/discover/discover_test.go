// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/15/2026

package discover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/hpdb"
)

// errHiccup is what a fake scanner fails with when a test tells it to.
var errHiccup = errors.New("the port hiccuped")

// failWriter is a stream that refuses everything written to it, which is how a
// closed pipe behaves when the output is being read by something else.
type failWriter struct{}

// Write refuses the bytes and says why.
func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("the pipe closed") }

// radio is a device.Conn that behaves as a scanner with its discovery menus, so
// a whole run can be driven with nothing attached.
//
// It keeps the sessions and runs it has been told to make, which is what lets a
// test ask whether any were left behind.
type radio struct {
	screen   string            // Which screen is showing, as named in rows
	cursor   int               // Which row the knob is on
	open     string            // The session or run whose menu is open
	sessions []string          // The sessions stored, oldest first
	runs     []string          // The runs stored, oldest first
	limits   [2]string         // The range of the newest session
	compare  string            // Whether the newest session compares with the database
	settings map[string]string // What the newest session's other settings hold, by attribute
	summary  []string          // The rows every run's summary holds
	heard    []string          // The readings a sweep gives, the last one repeating
	reads    int               // How many readings the sweep has given
	location string            // Where it says it is
	docs     map[string]string // The document answering each list request, by command
	sent     []string          // Every command received

	// before sees each command first, and answers it in the scanner's place by
	// returning true.
	before func(command string) (string, error, bool)
}

// newRadio returns a scanner with nothing stored, hearing one frequency.
func newRadio() *radio {
	return &radio{
		screen:  "scan",
		compare: "On",
		settings: map[string]string{
			"Mod": "Auto", "Step": "Auto", "TimeOutTimer": "Off",
		},
		summary: []string{"  0s    3hit 156.080000", "  0s    9hit 155.500000"},
		heard:   []string{reading("155.500000", "CTCSS 136.5Hz", 2, "3", "-70", "Unmute")},
		docs: map[string]string{
			"GLT,FL": `<GLT><FL Index="1" Name="Green Bank" Monitor="On"/>` +
				`<FL Index="2" Name="Cass" Monitor="Off"/></GLT>`,
			"GLT,SYS,1": `<GLT><SYS Index="10" Name="Pocahontas County" Type="Conventional"/>` +
				`<SYS Index="11" Name="WV SIRN" Type="P25 Trunk"/></GLT>`,
			"GLT,DEPT,10":  `<GLT><DEPT Index="20" Name="Sheriff"/></GLT>`,
			"GLT,CFREQ,20": `<GLT><CFREQ Index="30" Name="Dispatch" Freq=" 155.500000MHz"/><CFREQ Index="31" Name="Blank"/></GLT>`,
			"GLT,SITE,11":  `<GLT><SITE Index="40" Name="Marlinton"/></GLT>`,
			"GLT,SFREQ,40": `<GLT><SFREQ Index="0" Freq="769.106250"/></GLT>`,
		},
	}
}

// reading renders what the scanner reports at one instant of a sweep.
func reading(frequency, tone string, hits int, bars, rssi, mute string) string {
	return fmt.Sprintf(`<ScannerInfo Mode="Scan Mode" V_Screen="discovery_conventional">`+
		`<ConventionalDiscovery Lower=" 150.000000MHz" Upper=" 160.000000MHz" Freq=" %sMHz" SAD="%s" HitCount="Hits:%d"/>`+
		`<Property Sig="%s" Rssi="%s" Mute="%s"/></ScannerInfo>`, frequency, tone, hits, bars, rssi, mute)
}

// Info describes the connected scanner.
func (r *radio) Info() device.Info { return device.Info{} }

// Execute answers the command the way the scanner would.
func (r *radio) Execute(ctx context.Context, command string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r.sent = append(r.sent, command)
	if r.before != nil {
		if reply, err, answered := r.before(command); answered {
			return reply, err
		}
	}
	return r.reply(command), nil
}

// ExecuteXML answers the command the way the scanner would.
func (r *radio) ExecuteXML(ctx context.Context, command string) (string, error) {
	return r.Execute(ctx, command)
}

// Send passes the command on and drops the answer.
func (r *radio) Send(ctx context.Context, command string) error {
	_, err := r.Execute(ctx, command)
	return err
}

// Close releases nothing, because there is no port.
func (r *radio) Close() error { return nil }

// reply answers one command.
func (r *radio) reply(command string) string {
	switch {
	case command == "GSI":
		if r.screen != "discovery" {
			return `<ScannerInfo Mode="Scan Mode" V_Screen="scan"/>`
		}
		at := min(r.reads, len(r.heard)-1)
		r.reads++
		return r.heard[at]
	case command == "LCR":
		return r.location
	case command == "MSI":
		return r.menu()
	case command == "STS":
		return "0," + r.display()
	case command == "GLT,CNV_DISCOV":
		doc := "<GLT>"
		for _, s := range r.sessions {
			doc += fmt.Sprintf(`<CNV_DISCOV Name="%s" Lower=" %sMHz" Upper=" %sMHz" CompareDB="%s" `+
				`Mod="%s" Step="%s" TimeOutTimer="%s"/>`, s, r.limits[0], r.limits[1], r.compare,
				r.settings["Mod"], r.settings["Step"], r.settings["TimeOutTimer"])
		}
		return doc + "</GLT>"
	case strings.HasPrefix(command, "GLT,"):
		if doc, held := r.docs[command]; held {
			return doc
		}
		return "<GLT></GLT>"
	case strings.HasPrefix(command, "MNU,"):
		r.show("top")
	case strings.HasPrefix(command, "MSV,,"):
		r.accept(strings.TrimPrefix(command, "MSV,,"))
	case strings.HasPrefix(command, "JPM,CDIS_MODE,"):
		r.show("discovery")
		r.runs = append(r.runs, strings.TrimPrefix(command, "JPM,CDIS_MODE,")+"_RUN0004")
	case strings.HasPrefix(command, "JPM,SCN_MODE,"):
		r.show("scan")
	case command == "KEY,>,P":
		r.cursor = (r.cursor + 1) % max(1, len(r.rows()))
	case command == "KEY,<,P":
		r.cursor = (r.cursor + len(r.rows()) - 1) % max(1, len(r.rows()))
	case command == "KEY,L,P":
		r.show("scan")
	case command == "KEY,E,P":
		r.enter()
	}
	return ""
}

// accept takes a value on a text entry screen, or an index on a list.
func (r *radio) accept(value string) {
	switch r.screen {
	case "sessions", "runs":
		r.cursor, _ = strconv.Atoi(value)
		r.enter()
	case "name":
		r.sessions = append(r.sessions, value)
		r.open = value
		r.show("session")
	case "lower":
		r.limits[0] = value
		r.show("upper")
	case "upper":
		r.limits[1] = value
		r.show("session")
	}
}

// display renders the rows on screen, with the one the knob is on reversed.
func (r *radio) display() string {
	if notice := map[string]string{
		"noruns": "No Discovery Results",
		"nohits": "No Run Results",
		"band":   "Out of Band",
	}[r.screen]; notice != "" {
		return notice + ","
	}
	rows := r.rows()
	if len(rows) == 0 {
		return " ,"
	}
	row := rows[r.cursor]
	if len(row) > 24 {
		// The marks the scanner leaves on a name too long for the screen.
		row = row[:22] + "\x06\x07"
	}
	return row + "," + strings.Repeat("*", len(row))
}

// enter presses the row the knob is on.
func (r *radio) enter() {
	rows := r.rows()
	if len(rows) == 0 {
		return
	}
	row := rows[r.cursor]

	switch r.screen + "/" + row {
	case "top/Discovery":
		r.show("discoveries")
	case "discoveries/Conventional Discovery":
		r.show("sessions")
	case "discoveries/Review Discovery":
		r.show("review")
	case "review/Conv Discovery Results":
		r.show("runs")
		if len(r.runs) == 0 {
			r.show("noruns")
		}
	case "sessions/New Session":
		r.show("name")
	case "session/Set Limit Frequencies":
		r.show("lower")
	case "session/Set Compare to Database":
		r.show("compare")
	case "session/Set Record Duration":
		r.show("record")
	case "session/Set Time-Out Timer":
		r.show("timeout")
	case "session/Set Modulation":
		r.show("modulation")
	case "session/Set Step":
		r.show("step")
	case "run/Resume this Run":
		r.show("resume")
	case "resume/Do you want to resume?":
		r.show("discovery")
	case "run/Review Run Results":
		r.show("results")
	case "results/Summary":
		r.show("summary")
		if len(r.summary) == 0 {
			r.show("nohits")
		}
	case "session/Delete Session":
		r.show("deletesession")
	case "run/Delete this Run":
		r.show("deleterun")
	case "deletesession/Confirm Delete?":
		r.sessions = drop(r.sessions, r.open)
		r.show("sessions")
	case "deleterun/Confirm Delete?":
		r.runs = drop(r.runs, r.open)
		r.show("review")
	default:
		switch r.screen {
		case "sessions":
			r.open = row
			r.show("session")
		case "runs":
			r.open = row
			r.show("run")
		case "compare":
			r.compare = row
			r.show("session")
		case "record":
			r.show("session")
		case "timeout":
			r.settings["TimeOutTimer"] = row
			r.show("session")
		case "modulation":
			r.settings["Mod"] = row
			r.show("session")
		case "step":
			r.settings["Step"] = map[string]string{"Auto": "Auto", "12.5 kHz": "12500"}[row]
			r.show("session")
		}
	}
}

// menu renders the screen as the reply to a menu request. The scanner denies
// that its Review Discovery menu is a menu, and gives a notice no title.
func (r *radio) menu() string {
	switch r.screen {
	case "scan", "discovery", "review":
		return `<MSI MenuType="TypeError"/>`
	case "noruns", "nohits", "band":
		return `<MSI ></MSI>`
	case "name":
		return `<MSI Name="Input Session Name" MenuType="TypeInput" Value="">` +
			`<MenuInput MaxLength="32" EnableKeys="ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789- "/></MSI>`
	case "lower", "upper":
		title := map[string]string{"lower": "Set Lower Limit", "upper": "Set Upper Limit"}[r.screen]
		return `<MSI Name="` + title + `" MenuType="TypeInput" Value="0.000000">` +
			`<MenuInput MaxLength="11" EnableKeys="0123456789."/></MSI>`
	}

	title := r.screen
	if r.screen == "session" || r.screen == "run" {
		title = r.open
	}
	doc := `<MSI Name="` + title + `" MenuType="TypeSelect">`
	for i, row := range r.rows() {
		doc += fmt.Sprintf(`<MenuItem Name="%s" Index="%d"/>`, row, i)
	}
	return doc + "</MSI>"
}

// rows are the entries of the screen showing.
func (r *radio) rows() []string {
	switch r.screen {
	case "top":
		return []string{"Manage Favorites", "Discovery"}
	case "discoveries":
		return []string{"Conventional Discovery", "Review Discovery"}
	case "review":
		return []string{"Trunk Discovery Results", "Conv Discovery Results"}
	case "sessions":
		return append([]string{"New Session"}, r.sessions...)
	case "runs":
		return r.runs
	case "session":
		return []string{"Set Limit Frequencies", "Set Compare to Database", "Set Record Duration",
			"Set Time-Out Timer", "Set Modulation", "Set Step", "Delete Session"}
	case "compare":
		return []string{"On", "Off"}
	case "record":
		return []string{"None", "30 sec"}
	case "timeout":
		return []string{"Off", "10 sec"}
	case "run":
		return []string{"Review Run Results", "Resume this Run", "Delete this Run"}
	case "modulation":
		return []string{"Auto", "AM", "NFM"}
	case "step":
		return []string{"Auto", "12.5 kHz"}
	case "resume":
		return []string{"Do you want to resume?"}
	case "results":
		return []string{"Summary", "Detail"}
	case "summary":
		return r.summary
	case "deletesession", "deleterun":
		return []string{"Confirm Delete?"}
	}
	return nil
}

// show puts a screen up with the knob on its first row.
func (r *radio) show(screen string) { r.screen, r.cursor = screen, 0 }

// drop returns names without one of them.
func drop(names []string, gone string) []string {
	kept := []string{}
	for _, name := range names {
		if name != gone {
			kept = append(kept, name)
		}
	}
	return kept
}

// failing makes a scanner fail every command from the moment it is sent one
// starting with prefix for the nth time, counting from one.
func failing(r *radio, prefix string, n int) *radio {
	seen := 0
	r.before = func(command string) (string, error, bool) {
		if strings.HasPrefix(command, prefix) && seen < n {
			seen++
		}
		return "", errHiccup, seen >= n
	}
	return r
}

// quick removes the waits between readings for the length of a test, and fixes
// the time a session is named after.
func quick(t *testing.T) {
	t.Helper()
	poll, screen, clock := pollGap, screenGap, now
	pollGap, screenGap = time.Millisecond, 0
	now = func() time.Time { return time.Date(2026, 12, 15, 11, 43, 55, 0, time.UTC) }
	t.Cleanup(func() { pollGap, screenGap, now = poll, screen, clock })
}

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

// withDatabase imports that database for an application context to use.
func withDatabase(t *testing.T, app *appcontext.App) string {
	t.Helper()
	dir, err := hpdb.Dir(app.Config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hpdb.Import(context.Background(), filepath.Join(backup(t), "HPDB"), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// connect returns a scanner that sends keys without waiting between them.
func connect(t *testing.T, r *radio) *device.Scanner {
	t.Helper()
	client := device.New(r)
	if err := client.SetPace(device.PaceTurbo); err != nil {
		t.Fatalf("setting the pace: %v", err)
	}
	return client
}

// quiet returns an application context holding a scanner and writing to buffers,
// along with the buffers.
func quiet(t *testing.T, r *radio) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	app := appcontext.New()
	out, notes := &bytes.Buffer{}, &bytes.Buffer{}
	app.Stdout, app.Stderr = out, notes
	app.SetDevice(connect(t, r))
	// A folder of its own, so no test sees a database somebody really imported.
	app.Config.Path = filepath.Join(t.TempDir(), "config.json")
	return app, out, notes
}

// session is what the fixed clock names one.
const session = "RC 1215-114355"

// The range the tests sweep.
const (
	lower = device.Frequency(150_000_000)
	upper = device.Frequency(160_000_000)
)

// asked is what the command line asks for when only a range is given.
func asked(length time.Duration) options {
	return options{
		lower: lower, upper: upper, length: length,
		modulation: "Auto", step: steps[0], timeOut: timeOuts[1],
	}
}

// TestNew covers the discover command and the closure it hands cobra.
//
// Coverage: 100% (5 test cases covering the closure)
//
// Test cases:
//   - Wiring: the command is named, documented and carries its flags
//   - Refused: what cannot be swept is refused before the scanner is asked
//   - Resumes: a sweep left on the scanner is carried on
//   - TooShort: a sweep too short to mean anything is refused
//   - Runs: executing the command reports what was heard
func TestNew(t *testing.T) {
	// Verify the command carries the name, the help text and the flags
	t.Run("Wiring", func(t *testing.T) {
		cmd := New(appcontext.New())
		if cmd.Name() != "discover" || cmd.Short == "" || cmd.Long == "" {
			t.Errorf("the command is %q with short help %q", cmd.Name(), cmd.Short)
		}
		for _, flag := range []string{"for", "keep", "modulation", "new", "resume", "step", "timeout"} {
			if cmd.Flags().Lookup(flag) == nil {
				t.Errorf("the --%s flag is not registered", flag)
			}
		}
	})

	// execute runs the command with args against r.
	execute := func(t *testing.T, r *radio, args ...string) (string, error) {
		app, out, _ := quiet(t, r)
		cmd := New(app)
		cmd.SetArgs(args)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := cmd.ExecuteContext(context.Background())
		return out.String(), err
	}

	// Verify what cannot be swept never reaches the scanner
	t.Run("Refused", func(t *testing.T) {
		for _, c := range []struct {
			args []string
			want string
		}{
			{nil, "name a range"},
			{[]string{"150"}, "is not a range"},
			{[]string{"150-160", "--modulation", "ssb"}, "--modulation"},
			{[]string{"150-160", "--step", "9"}, "--step"},
			{[]string{"150-160", "--timeout", "20s"}, "--timeout"},
			{[]string{"--resume", " "}, "needs the name"},
			{[]string{"150-160", "--resume", session}, "keeps its own range"},
			{[]string{"--resume", session, "--modulation", "fm"}, "leave out --modulation"},
			{[]string{"--resume", session, "--step", "5"}, "leave out --step"},
			{[]string{"--resume", session, "--timeout", "off"}, "leave out --timeout"},
		} {
			r := newRadio()
			_, err := execute(t, r, c.args...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v gave %v, wanted it to mention %q", c.args, err, c.want)
			}
			if len(r.sent) != 0 {
				t.Errorf("%v sent the scanner %v", c.args, r.sent)
			}
		}
	})

	// Verify a sweep left on the scanner can be named instead of a range
	t.Run("Resumes", func(t *testing.T) {
		quick(t)
		r := newRadio()
		r.runs = []string{session + "_RUN0002"}
		out, err := execute(t, r, "--resume", session, "--for", "1s")
		if err != nil || !strings.Contains(out, "155.500000MHz") {
			t.Errorf("wrote %q, %v", out, err)
		}
	})

	// Verify a sweep of no length is refused
	t.Run("TooShort", func(t *testing.T) {
		_, err := execute(t, newRadio(), "150-160", "--for", "0s")
		if err == nil || !strings.Contains(err.Error(), "too short") {
			t.Errorf("expected the length to be refused, got: %v", err)
		}
	})

	// Verify a run reports what was heard
	t.Run("Runs", func(t *testing.T) {
		quick(t)
		out, err := execute(t, newRadio(), "150-160", "--for", "1s")
		if err != nil {
			t.Fatalf("running the command: %v", err)
		}
		if !strings.Contains(out, "155.500000MHz") {
			t.Errorf("the command wrote %q, wanted the frequency heard", out)
		}
	})
}

// Test_abandon covers tidying up after a failure.
//
// Coverage: 100% (3 test cases covering every branch)
//
// Test cases:
//   - Tidies: the session goes, even when the run was cancelled
//   - NothingMade: a sweep that was there before is never deleted
//   - CannotTidy: what may have been left is named, and the cause survives
func Test_abandon(t *testing.T) {
	cause := errors.New("the sweep failed")

	// Verify the session is deleted on a clock of its own
	t.Run("Tidies", func(t *testing.T) {
		quick(t)
		r := newRadio()
		r.sessions = []string{session}
		app, _, notes := quiet(t, r)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		if err := abandon(ctx, app, connect(t, r), session, cause); err != cause {
			t.Errorf("expected the cause back, got: %v", err)
		}
		if len(r.sessions) != 0 || notes.Len() != 0 {
			t.Errorf("left %v and said %q", r.sessions, notes)
		}
	})

	// Verify nothing is deleted when the run created nothing
	t.Run("NothingMade", func(t *testing.T) {
		r := newRadio()
		r.sessions, r.runs = []string{session}, []string{session + "_RUN0001"}
		r.show("runs")
		app, _, notes := quiet(t, r)
		if err := abandon(context.Background(), app, connect(t, r), "", cause); err != cause {
			t.Errorf("expected the cause back, got: %v", err)
		}
		if len(r.sessions) != 1 || len(r.runs) != 1 || r.screen != "scan" || notes.Len() != 0 {
			t.Errorf("left %v and %v on %q, and said %q", r.sessions, r.runs, r.screen, notes)
		}
	})

	// Verify a scanner that will not be tidied is described
	t.Run("CannotTidy", func(t *testing.T) {
		r := failing(newRadio(), "", 1)
		app, _, notes := quiet(t, r)

		if err := abandon(context.Background(), app, connect(t, r), session, cause); err != cause {
			t.Errorf("expected the cause back, got: %v", err)
		}
		if !strings.Contains(notes.String(), session) || !strings.Contains(notes.String(), "may not be scanning") {
			t.Errorf("the notes were %q, wanted both problems named", notes)
		}
	})
}

// Test_awaitTitle covers waiting for a screen to open.
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - Opens: the screen wanted is recognised
//   - ReadFails: a scanner that cannot be asked is reported
//   - Cancelled: a cancelled context ends the wait
//   - Refused: what the scanner is showing instead is quoted
//   - ScreenFails: a screen that cannot be read is reported
func Test_awaitTitle(t *testing.T) {
	quick(t)

	// Verify the screen wanted is recognised
	t.Run("Opens", func(t *testing.T) {
		r := newRadio()
		r.show("upper")
		if err := awaitTitle(context.Background(), connect(t, r), upperLimitTitle); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	// Verify a scanner that cannot be asked is reported
	t.Run("ReadFails", func(t *testing.T) {
		err := awaitTitle(context.Background(), connect(t, failing(newRadio(), "", 1)), "x")
		if !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})

	// Verify a cancelled context ends the wait
	t.Run("Cancelled", func(t *testing.T) {
		r := newRadio()
		r.show("band")
		ctx, cancel := context.WithCancel(context.Background())
		r.before = func(string) (string, error, bool) {
			cancel()
			return "", nil, false
		}
		screenGap = time.Minute
		defer func() { screenGap = 0 }()
		if err := awaitTitle(ctx, connect(t, r), "x"); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the cancelled context, got: %v", err)
		}
	})

	// Verify the reason the scanner gives is passed on
	t.Run("Refused", func(t *testing.T) {
		r := newRadio()
		r.show("band")
		err := awaitTitle(context.Background(), connect(t, r), "x")
		if err == nil || !strings.Contains(err.Error(), `"Out of Band"`) {
			t.Errorf("expected what the screen says, got: %v", err)
		}
	})

	// Verify a screen that cannot be read is reported
	t.Run("ScreenFails", func(t *testing.T) {
		r := newRadio()
		r.show("band")
		err := awaitTitle(context.Background(), connect(t, failing(r, "STS", 1)), "x")
		if !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
}

// Test_combine covers putting the summary together with what was measured.
//
// Coverage: 100% (2 test cases covering every branch)
//
// Test cases:
//   - Merges: both sources are used, busiest first
//   - Empty: nothing heard gives an empty list rather than a missing one
func Test_combine(t *testing.T) {
	// Verify both sources count and the order is busiest first
	t.Run("Merges", func(t *testing.T) {
		signal := -70
		s := sweep{heard: map[int64]*heard{
			155_500_000: {duration: 1260 * time.Millisecond, tone: "NAC 370h", signal: &signal},
			152_000_000: {duration: 40 * time.Millisecond},
		}}
		known := channelMap{names: map[int64][]string{155_500_000: {"Green Bank / Sheriff / Dispatch"}}}

		got := combine([]string{
			"  0s    3hit 158.000000",
			"  0s    3hit 156.080000",
			"not a row",
			"  0s    9hit 155.500000",
			"  0s    5hit 157.000000",
		}, s, known)

		want := []found{
			{Frequency: "155.500000MHz", Hits: 9, HeardSeconds: 1.3, Tone: "NAC 370h", Signal: &signal,
				Known: []string{"Green Bank / Sheriff / Dispatch"}},
			{Frequency: "157.000000MHz", Hits: 5, Known: []string{}},
			{Frequency: "156.080000MHz", Hits: 3, Known: []string{}},
			{Frequency: "158.000000MHz", Hits: 3, Known: []string{}},
			{Frequency: "152.000000MHz", Hits: 1, Known: []string{}},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("expected %+v, got %+v", want, got)
		}
	})

	// Verify nothing heard is an empty list
	t.Run("Empty", func(t *testing.T) {
		if got := combine(nil, sweep{}, channelMap{}); got == nil || len(got) != 0 {
			t.Errorf("expected an empty list, got %#v", got)
		}
	})
}

// Test_create covers making a session.
//
// Coverage: 100% (4 test cases, the last failing at every command in turn)
//
// Test cases:
//   - Creates: the session holds the range asked for
//   - Settings: the modulation, step and time-out chosen reach it
//   - OutOfBand: a limit the scanner refuses is named with its reason
//   - Interrupted: a port lost at any point is reported
func Test_create(t *testing.T) {
	quick(t)

	// Verify the session is stored as asked
	t.Run("Creates", func(t *testing.T) {
		r := newRadio()
		if err := create(context.Background(), connect(t, r), session, asked(0)); err != nil {
			t.Fatalf("create: %v", err)
		}
		if !reflect.DeepEqual(r.sessions, []string{session}) || r.compare != "Off" ||
			r.limits != [2]string{"150.000000", "160.000000"} {
			t.Errorf("the scanner holds %v, %v, comparing %s", r.sessions, r.limits, r.compare)
		}
	})

	// Verify the settings that were chosen reach the session
	t.Run("Settings", func(t *testing.T) {
		r := newRadio()
		o := asked(0)
		o.modulation, o.step, o.timeOut = "NFM", steps[8], timeOuts[0]
		if err := create(context.Background(), connect(t, r), session, o); err != nil {
			t.Fatalf("create: %v", err)
		}
		want := map[string]string{"Mod": "NFM", "Step": "12500", "TimeOutTimer": "Off"}
		if !reflect.DeepEqual(r.settings, want) {
			t.Errorf("expected %v, got %v", want, r.settings)
		}
	})

	// Verify a limit the scanner will not take is explained
	t.Run("OutOfBand", func(t *testing.T) {
		r := newRadio()
		r.before = func(command string) (string, error, bool) {
			if command != "MSV,,160.000000" {
				return "", nil, false
			}
			r.show("band")
			return "", nil, true
		}
		err := create(context.Background(), connect(t, r), session, asked(0))
		if err == nil || !strings.Contains(err.Error(), "160.000000 MHz") || !strings.Contains(err.Error(), "Out of Band") {
			t.Errorf("expected the limit and the reason, got: %v", err)
		}
	})

	// Verify losing the port is reported wherever it happens
	t.Run("Interrupted", func(t *testing.T) {
		whole := newRadio()
		if err := create(context.Background(), connect(t, whole), session, asked(0)); err != nil {
			t.Fatalf("create: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			err := create(context.Background(), connect(t, failing(newRadio(), "", n)), session, asked(0))
			if !errors.Is(err, errHiccup) {
				t.Errorf("losing the port at command %d, %q, gave: %v", n, whole.sent[n-1], err)
			}
		}
	})
}

// Test_digits covers writing a frequency for a limit screen.
//
// Coverage: 100% (1 test case covering the only path)
//
// Test cases:
//   - Writes: six places and no unit
func Test_digits(t *testing.T) {
	// Verify the form the scanner takes
	t.Run("Writes", func(t *testing.T) {
		if got := digits(162_550_000); got != "162.550000" {
			t.Errorf("digits wrote %q", got)
		}
	})
}

// Test_findRun covers working out which run to resume.
//
// Coverage: 100% (3 test cases, the last failing at every command in turn)
//
// Test cases:
//   - Finds: a session with one run, or a run by its own name, is enough
//   - Refuses: no runs, an unknown name and an ambiguous one are each explained
//   - Interrupted: a port lost at any point is reported
func Test_findRun(t *testing.T) {
	quick(t)

	// holding returns a scanner with runs stored.
	holding := func(runs ...string) *radio {
		r := newRadio()
		r.runs = runs
		return r
	}

	// Verify either name finds the run
	t.Run("Finds", func(t *testing.T) {
		for _, name := range []string{session, session + "_RUN0002"} {
			r := holding("MINE_RUN0001", session+"_RUN0002")
			got, err := findRun(context.Background(), connect(t, r), name)
			if err != nil || got != session+"_RUN0002" {
				t.Errorf("%q found %q, %v", name, got, err)
			}
		}
	})

	// Verify what cannot be resumed is explained
	t.Run("Refuses", func(t *testing.T) {
		for want, r := range map[string]*radio{
			"holds no discovery results": holding(),
			"holds MINE_RUN0001":         holding("MINE_RUN0001"),
			"more than once":             holding(session+"_RUN0001", session+"_RUN0002"),
		} {
			_, err := findRun(context.Background(), connect(t, r), session)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("expected %q, got: %v", want, err)
			}
		}
	})

	// Verify losing the port is reported wherever it happens. Walking the rows
	// does without a listing that cannot be read, so it is lost for good.
	t.Run("Interrupted", func(t *testing.T) {
		whole := holding(session+"_RUN0001", "MINE_RUN0002")
		if _, err := findRun(context.Background(), connect(t, whole), session); err != nil {
			t.Fatalf("findRun: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			r := failing(holding(session+"_RUN0001", "MINE_RUN0002"), "", n)
			if _, err := findRun(context.Background(), connect(t, r), session); !errors.Is(err, errHiccup) {
				t.Errorf("losing the port at command %d, %q, gave: %v", n, whole.sent[n-1], err)
			}
		}
	})
}

// Test_knownChannels covers reading what is already scanned.
//
// Coverage: 100% (3 test cases, the last failing every read in turn)
//
// Test cases:
//   - Reads: channels and site frequencies are keyed by frequency
//   - CutShort: lists the scanner would not finish are named
//   - Fails: any read that fails is reported
func Test_knownChannels(t *testing.T) {
	// Verify only scanned lists are read, and both kinds of frequency count
	t.Run("Reads", func(t *testing.T) {
		r := newRadio()
		got, err := knownChannels(context.Background(), connect(t, r))
		if err != nil {
			t.Fatalf("knownChannels: %v", err)
		}
		want := map[int64][]string{
			155_500_000: {"Pocahontas County / Sheriff / Dispatch"},
			769_106_250: {"WV SIRN / Marlinton"},
		}
		if !reflect.DeepEqual(got.names, want) || len(got.short) != 0 {
			t.Errorf("expected %v, got %v with %v cut short", want, got.names, got.short)
		}
		for _, command := range r.sent {
			if command == "GLT,SYS,2" {
				t.Error("a list that is not scanned was read")
			}
			if command == "GLT,SITE,10" {
				t.Error("a conventional system was asked for its sites")
			}
		}
	})

	// Verify a list cut short is carried on from and named
	t.Run("CutShort", func(t *testing.T) {
		r := newRadio()
		for command, doc := range r.docs {
			r.docs[command] = strings.Replace(doc, "</GLT>", `<Footer No="1" EOT="0"/></GLT>`, 1)
		}
		got, err := knownChannels(context.Background(), connect(t, r))
		if err != nil {
			t.Fatalf("knownChannels: %v", err)
		}
		want := []string{"the favorites lists", "Green Bank", "Pocahontas County",
			"Pocahontas County / Sheriff", "WV SIRN sites", "WV SIRN / Marlinton"}
		if !reflect.DeepEqual(got.short, want) {
			t.Errorf("expected %v to be cut short, got %v", want, got.short)
		}
	})

	// Verify each read that can fail is reported
	t.Run("Fails", func(t *testing.T) {
		whole := newRadio()
		if _, err := knownChannels(context.Background(), connect(t, whole)); err != nil {
			t.Fatalf("knownChannels: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			_, err := knownChannels(context.Background(), connect(t, failing(newRadio(), "", n)))
			if !errors.Is(err, errHiccup) {
				t.Errorf("failing %q gave: %v", whole.sent[n-1], err)
			}
		}
	})
}

// Test_sweep_note covers adding one reading to a sweep.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Measures: time adds up, and the tone and strongest signal are kept
//   - Unmuted: audio with no bars still counts as a signal
//   - Quiet: the logged count is kept though nothing is being received
//   - NoFrequency: a reading that does not say where it is counts for nothing
func Test_sweep_note(t *testing.T) {
	// info builds one reading.
	info := func(frequency, tone, hits, bars, rssi, mute string) device.ScannerInfo {
		return device.ScannerInfo{
			Discovery: device.Discovery{Frequency: frequency, Tone: tone, Hits: hits},
			Property:  device.Property{Signal: bars, RSSI: rssi, Mute: mute},
		}
	}

	// Verify a run of readings is added up
	t.Run("Measures", func(t *testing.T) {
		s := sweep{heard: map[int64]*heard{}}
		if !s.note(info(" 155.500000MHz", "CTCSS  67.0Hz", "Hits:1", "2", "-80", "Mute"), time.Second) {
			t.Error("the first reading was not announced")
		}
		for _, rssi := range []string{"-70", "-90", "-999", ""} {
			if s.note(info(" 155.500000MHz", "None", "Hits:1", "2", rssi, "Mute"), time.Second) {
				t.Error("a frequency was announced twice")
			}
		}
		h := s.heard[155_500_000]
		if h == nil || h.duration != 5*time.Second || h.tone != "CTCSS 67.0Hz" || h.signal == nil || *h.signal != -70 {
			t.Errorf("measured %+v", h)
		}
	})

	// Verify audio counts when no bars are showing yet
	t.Run("Unmuted", func(t *testing.T) {
		s := sweep{heard: map[int64]*heard{}}
		if !s.note(info("155.5", "", "Hits:1", "0", "-999", "Unmute"), time.Second) {
			t.Error("audio with no bars was not counted")
		}
	})

	// Verify a quiet reading still says how many have been logged
	t.Run("Quiet", func(t *testing.T) {
		s := sweep{heard: map[int64]*heard{}}
		if s.note(info("155.5", "None", "Hits:4", "0", "-999", "Mute"), time.Second) || s.logged != 4 || len(s.heard) != 0 {
			t.Errorf("a quiet reading left %+v", s)
		}
	})

	// Verify a reading with no frequency is passed over
	t.Run("NoFrequency", func(t *testing.T) {
		s := sweep{heard: map[int64]*heard{}}
		if s.note(info("", "None", "", "3", "-70", "Unmute"), time.Second) || len(s.heard) != 0 {
			t.Errorf("a reading with no frequency left %+v", s)
		}
	})
}

// Test_offered covers listing the values of a setting.
//
// Coverage: 100% (1 test case covering the only path)
//
// Test cases:
//   - Lists: every value is there, as it is typed
func Test_offered(t *testing.T) {
	// Verify the list
	t.Run("Lists", func(t *testing.T) {
		if got := offered(timeOuts); got != "off, 10s, 30s, 60s" {
			t.Errorf("offered %q", got)
		}
	})
}

// Test_opened covers waiting for a menu, or for the notice in its place.
//
// Coverage: 100% (6 test cases covering every branch)
//
// Test cases:
//   - Menu: a menu that opened is returned
//   - Notice: the notice is told apart from a menu
//   - ReadFails: a scanner that cannot be asked is reported
//   - ScreenFails: a screen that cannot be read is reported
//   - Cancelled: a cancelled context ends the wait
//   - Neither: a scanner that shows neither is reported
func Test_opened(t *testing.T) {
	quick(t)

	// on returns a scanner showing a screen.
	on := func(screen string) *radio {
		r := newRadio()
		r.show(screen)
		return r
	}

	// Verify a menu is returned
	t.Run("Menu", func(t *testing.T) {
		info, empty, err := opened(context.Background(), connect(t, on("summary")), noHitsNotice)
		if err != nil || empty || len(info.Items) != 2 {
			t.Errorf("got %+v, %v, %v", info, empty, err)
		}
	})

	// Verify the notice is recognised
	t.Run("Notice", func(t *testing.T) {
		_, empty, err := opened(context.Background(), connect(t, on("nohits")), noHitsNotice)
		if err != nil || !empty {
			t.Errorf("got %v, %v", empty, err)
		}
	})

	// Verify a scanner that cannot be asked is reported
	t.Run("ReadFails", func(t *testing.T) {
		if _, _, err := opened(context.Background(), connect(t, failing(on("nohits"), "", 1)), "x"); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})

	// Verify a screen that cannot be read is reported
	t.Run("ScreenFails", func(t *testing.T) {
		if _, _, err := opened(context.Background(), connect(t, failing(on("nohits"), "STS", 1)), "x"); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})

	// Verify a cancelled context ends the wait
	t.Run("Cancelled", func(t *testing.T) {
		screenGap = time.Minute
		defer func() { screenGap = 0 }()
		r := on("nohits")
		ctx, cancel := context.WithCancel(context.Background())
		r.before = func(command string) (string, error, bool) {
			if command == "STS" {
				cancel()
			}
			return "", nil, false
		}
		if _, _, err := opened(ctx, connect(t, r), "x"); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the cancelled context, got: %v", err)
		}
	})

	// Verify a scanner that shows neither is reported
	t.Run("Neither", func(t *testing.T) {
		if _, _, err := opened(context.Background(), connect(t, on("nohits")), "x"); err == nil {
			t.Error("a menu that never opened was not reported")
		}
	})
}

// Test_parseModulation covers reading the way to listen.
//
// Coverage: 100% (2 test cases covering both branches)
//
// Test cases:
//   - Reads: any case will do
//   - Refuses: one the scanner lacks is refused, naming those it has
func Test_parseModulation(t *testing.T) {
	// Verify the scanner's spelling comes back
	t.Run("Reads", func(t *testing.T) {
		for typed, want := range map[string]string{"auto": "Auto", " nfm ": "NFM", "FMB": "FMB"} {
			if got, err := parseModulation(typed); err != nil || got != want {
				t.Errorf("%q gave %q, %v", typed, got, err)
			}
		}
	})

	// Verify anything else is refused with the choices
	t.Run("Refuses", func(t *testing.T) {
		if _, err := parseModulation("ssb"); err == nil || !strings.Contains(err.Error(), "nfm") {
			t.Errorf("expected the choices, got: %v", err)
		}
	})
}

// Test_parseRange covers reading the range as it was typed.
//
// Coverage: 100% (2 test cases covering every branch)
//
// Test cases:
//   - Reads: a range becomes its two ends
//   - Refuses: anything else is refused with a reason
func Test_parseRange(t *testing.T) {
	// Verify both ends are read
	t.Run("Reads", func(t *testing.T) {
		low, high, err := parseRange("150-160.5")
		if err != nil || low != lower || high != 160_500_000 {
			t.Errorf("got %v, %v, %v", low, high, err)
		}
	})

	// Verify what is not a range is refused
	t.Run("Refuses", func(t *testing.T) {
		for text, reason := range map[string]string{
			"150":     "is not a range",
			"-160":    "the bottom",
			"150-x":   "the top",
			"160-150": "does not go up",
			"150-150": "does not go up",
		} {
			if _, _, err := parseRange(text); err == nil || !strings.Contains(err.Error(), reason) {
				t.Errorf("%q gave %v, wanted it to mention %q", text, err, reason)
			}
		}
	})
}

// Test_parseRow covers reading one row of a summary.
//
// Coverage: 100% (2 test cases covering every branch)
//
// Test cases:
//   - Reads: rows captured from an SDS150 are read
//   - Refuses: anything else is passed over
func Test_parseRow(t *testing.T) {
	// Verify real rows are read
	t.Run("Reads", func(t *testing.T) {
		hits, f, ok := parseRow(" 31s   87hit 156.080000")
		if !ok || hits != 87 || f != 156_080_000 {
			t.Errorf("got %d, %v, %v", hits, f, ok)
		}
	})

	// Verify rows that cannot be read are passed over
	t.Run("Refuses", func(t *testing.T) {
		for _, row := range []string{"", "Summary", "1s 99999999999999999999hit 156.080000", "1s 1hit " + strings.Repeat("9", 400) + ".0"} {
			if _, _, ok := parseRow(row); ok {
				t.Errorf("%q was read as a row", row)
			}
		}
	})
}

// Test_parseStep covers reading the distance between frequencies.
//
// Coverage: 100% (2 test cases covering both branches)
//
// Test cases:
//   - Reads: numbers are compared as numbers, with or without the unit
//   - Refuses: one the scanner lacks is refused
func Test_parseStep(t *testing.T) {
	// Verify each way of writing one
	t.Run("Reads", func(t *testing.T) {
		for typed, want := range map[string]string{
			"auto": "Auto", "Auto": "Auto", "12.5": "12500", "12.50 kHz": "12500", "8.33": "8333", "5kHz": "5000",
		} {
			if got, err := parseStep(typed); err != nil || got.stored != want {
				t.Errorf("%q gave %+v, %v", typed, got, err)
			}
		}
	})

	// Verify anything else is refused
	t.Run("Refuses", func(t *testing.T) {
		for _, typed := range []string{"", "9", "wide"} {
			if got, err := parseStep(typed); err == nil {
				t.Errorf("%q was taken as %+v", typed, got)
			}
		}
	})
}

// Test_parseTimeOut covers reading how long to stay on one signal.
//
// Coverage: 100% (2 test cases covering both branches)
//
// Test cases:
//   - Reads: lengths are compared as lengths
//   - Refuses: one the scanner lacks is refused
func Test_parseTimeOut(t *testing.T) {
	// Verify each way of writing one
	t.Run("Reads", func(t *testing.T) {
		for typed, want := range map[string]string{"off": "Off", "OFF": "Off", "10s": "10 sec", "1m": "60 sec"} {
			if got, err := parseTimeOut(typed); err != nil || got.stored != want {
				t.Errorf("%q gave %+v, %v", typed, got, err)
			}
		}
	})

	// Verify anything else is refused
	t.Run("Refuses", func(t *testing.T) {
		for _, typed := range []string{"", "20s", "0s", "long"} {
			if got, err := parseTimeOut(typed); err == nil {
				t.Errorf("%q was taken as %+v", typed, got)
			}
		}
	})
}

// Test_pause covers waiting.
//
// Coverage: 100% (2 test cases covering both branches)
//
// Test cases:
//   - Waits: the wait ends by itself
//   - Cancelled: a cancelled context ends it
func Test_pause(t *testing.T) {
	// Verify the wait ends
	t.Run("Waits", func(t *testing.T) {
		if err := pause(context.Background(), 0); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	// Verify a cancelled context ends it
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := pause(ctx, time.Minute); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the cancelled context, got: %v", err)
		}
	})
}

// Test_remove covers deleting a session and its runs.
//
// Coverage: 100% (6 test cases, the last failing at every command in turn)
//
// Test cases:
//   - Removes: the session and all its runs go, and nobody else's
//   - NothingThere: a session that was never made is not a failure
//   - Survives: a session still listed afterwards is reported
//   - RunSurvives: a run that will not go is reported rather than retried for ever
//   - LongNames: names the screen cuts to the same thing are told apart
//   - Interrupted: a port lost at any point is reported
func Test_remove(t *testing.T) {
	quick(t)

	// full returns a scanner holding this session and somebody else's.
	full := func() *radio {
		r := newRadio()
		r.sessions = []string{"MINE", session}
		r.runs = []string{"MINE_RUN0001", session + "_RUN0002", session + "_RUN0003"}
		return r
	}

	// Verify only this session and its runs are deleted
	t.Run("Removes", func(t *testing.T) {
		r := full()
		if err := remove(context.Background(), connect(t, r), session); err != nil {
			t.Fatalf("remove: %v", err)
		}
		if !reflect.DeepEqual(r.sessions, []string{"MINE"}) || !reflect.DeepEqual(r.runs, []string{"MINE_RUN0001"}) {
			t.Errorf("left %v and %v", r.sessions, r.runs)
		}
	})

	// Verify a session that was never created leaves the menus alone
	t.Run("NothingThere", func(t *testing.T) {
		r := newRadio()
		if err := remove(context.Background(), connect(t, r), session); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
		if len(r.sent) != 1 {
			t.Errorf("the scanner was sent %v, wanted only the list read", r.sent)
		}
	})

	// Verify a deletion that did not take is reported
	t.Run("Survives", func(t *testing.T) {
		r := full()
		r.before = func(command string) (string, error, bool) {
			if command == "KEY,E,P" && r.screen == "deletesession" {
				r.show("sessions")
				return "", nil, true
			}
			return "", nil, false
		}
		err := remove(context.Background(), connect(t, r), session)
		if err == nil || !strings.Contains(err.Error(), "still lists") {
			t.Errorf("expected the survivor to be reported, got: %v", err)
		}
	})

	// Verify a run that will not go does not keep it trying for ever
	t.Run("RunSurvives", func(t *testing.T) {
		r := full()
		r.before = func(command string) (string, error, bool) {
			if command == "KEY,E,P" && r.screen == "deleterun" {
				r.show("review")
				return "", nil, true
			}
			return "", nil, false
		}
		err := remove(context.Background(), connect(t, r), session)
		if err == nil || !strings.Contains(err.Error(), "still lists") {
			t.Errorf("expected the survivor to be reported, got: %v", err)
		}
		if len(r.sessions) != 2 {
			t.Errorf("the session went while its run stayed: %v", r.sessions)
		}
	})

	// Verify names that look the same on screen are told apart
	t.Run("LongNames", func(t *testing.T) {
		const one, two = "POCAHONTAS COUNTY SHERIFF 001", "POCAHONTAS COUNTY SHERIFF 002"
		r := newRadio()
		r.sessions = []string{one, two}
		r.runs = []string{one + "_RUN0001", two + "_RUN0002"}
		if err := remove(context.Background(), connect(t, r), two); err != nil {
			t.Fatalf("remove: %v", err)
		}
		if !reflect.DeepEqual(r.sessions, []string{one}) || !reflect.DeepEqual(r.runs, []string{one + "_RUN0001"}) {
			t.Errorf("left %v and %v", r.sessions, r.runs)
		}
	})

	// Verify losing the port is reported wherever it happens
	t.Run("Interrupted", func(t *testing.T) {
		whole := full()
		if err := remove(context.Background(), connect(t, whole), session); err != nil {
			t.Fatalf("remove: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			err := remove(context.Background(), connect(t, failing(full(), "", n)), session)
			if !errors.Is(err, errHiccup) {
				t.Errorf("losing the port at command %d, %q, gave: %v", n, whole.sent[n-1], err)
			}
		}
	})
}

// Test_removeOpen covers the check made before anything is deleted.
//
// Coverage: 100% (1 test case, with the rest covered by Test_remove)
//
// Test cases:
//   - WrongMenu: nothing is deleted from a menu headed with another name
func Test_removeOpen(t *testing.T) {
	quick(t)

	// Verify somebody else's session is never deleted
	t.Run("WrongMenu", func(t *testing.T) {
		r := newRadio()
		r.sessions, r.open = []string{"MINE"}, "MINE"
		r.show("session")
		err := removeOpen(context.Background(), connect(t, r), session, deleteSessionEntry)
		if err == nil || !strings.Contains(err.Error(), "nothing was deleted") {
			t.Errorf("expected the wrong menu to be refused, got: %v", err)
		}
		if len(r.sessions) != 1 {
			t.Error("a session was deleted from under another name")
		}
	})
}

// Test_prepareLookup covers getting ready to look frequencies up.
//
// Coverage: 100% (6 test cases covering every path)
//
// Test cases:
//   - Ready: the database and the scanner's position are both to hand
//   - NoDatabase: having none is not mentioned, and the scanner is not asked
//   - Nowhere: a machine with no place for one has none
//   - Damaged: one that cannot be opened is mentioned
//   - NotAnswering: a scanner that does not say where it is is mentioned
//   - Unset: a scanner with no position is mentioned
func Test_prepareLookup(t *testing.T) {
	ctx := context.Background()

	t.Run("Ready", func(t *testing.T) {
		r := newRadio()
		r.location = "38.433056,-79.839722,10.0"
		app, _, notes := quiet(t, r)
		withDatabase(t, app)
		look := prepareLookup(ctx, app, connect(t, r))
		if look == nil || look.from.Latitude != 38.433056 || look.from.Longitude != -79.839722 || notes.Len() != 0 {
			t.Errorf("got %+v, saying %q", look, notes)
		}
	})
	t.Run("NoDatabase", func(t *testing.T) {
		r := newRadio()
		app, _, notes := quiet(t, r)
		if look := prepareLookup(ctx, app, connect(t, r)); look != nil || notes.Len() != 0 || len(r.sent) != 0 {
			t.Errorf("got %+v, saying %q and sending %v", look, notes, r.sent)
		}
	})
	t.Run("Nowhere", func(t *testing.T) {
		r := newRadio()
		app, _, _ := quiet(t, r)
		app.Config.Path = ""
		for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
			t.Setenv(name, "")
		}
		if look := prepareLookup(ctx, app, connect(t, r)); look != nil {
			t.Errorf("got %+v", look)
		}
	})
	t.Run("Damaged", func(t *testing.T) {
		r := newRadio()
		app, _, notes := quiet(t, r)
		if err := os.Remove(filepath.Join(withDatabase(t, app), "hpdb.cfg")); err != nil {
			t.Fatal(err)
		}
		if look := prepareLookup(ctx, app, connect(t, r)); look != nil || !strings.Contains(notes.String(), "will not be looked up") {
			t.Errorf("got %+v, saying %q", look, notes)
		}
	})
	t.Run("NotAnswering", func(t *testing.T) {
		r := newRadio()
		app, _, notes := quiet(t, r)
		withDatabase(t, app)
		if look := prepareLookup(ctx, app, connect(t, failing(r, "LCR", 1))); look != nil || !strings.Contains(notes.String(), "did not say where") {
			t.Errorf("got %+v, saying %q", look, notes)
		}
	})
	t.Run("Unset", func(t *testing.T) {
		r := newRadio()
		r.location = "0.000000,0.000000,0.0"
		app, _, notes := quiet(t, r)
		withDatabase(t, app)
		if look := prepareLookup(ctx, app, connect(t, r)); look != nil || !strings.Contains(notes.String(), "no position set") {
			t.Errorf("got %+v, saying %q", look, notes)
		}
	})
}

// Test_renderReport covers writing the answer.
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - Table: every column is filled, with a dash where there is nothing
//   - JSON: the answer is written as data
//   - Empty: nothing heard is said rather than shown as an empty table
//   - NothingNew: hearing only known channels is said differently
//   - CannotWrite: output that cannot be written is reported
func Test_renderReport(t *testing.T) {
	signal := -62
	full := report{
		Lower: "150.000000MHz", Upper: "160.000000MHz", Seconds: 300,
		Found: []found{
			{Frequency: "155.955000MHz", Hits: 4, HeardSeconds: 6, Tone: "NAC 370h", Signal: &signal, Known: []string{"A", "B"}},
			{Frequency: "156.120000MHz", Hits: 3, Known: []string{}},
		},
		Unchecked: []string{"Green Bank"},
		Session:   session,
	}

	// Verify the table and the notes beside it
	t.Run("Table", func(t *testing.T) {
		app, out, notes := quiet(t, newRadio())
		if err := renderReport(app, full); err != nil {
			t.Fatalf("renderReport: %v", err)
		}
		want := "FREQUENCY      HITS  HEARD  TONE      SIGNAL   KNOWN AS\n" +
			"155.955000MHz  4     6.0s   NAC 370h  -62 dBm  A, B\n" +
			"156.120000MHz  3     0.0s   -         -        -\n"
		if out.String() != want {
			t.Errorf("expected:\n%s\ngot:\n%s", want, out)
		}
		if !strings.Contains(notes.String(), "Green Bank") || !strings.Contains(notes.String(), session) {
			t.Errorf("the notes were %q", notes)
		}
	})

	// Verify the answer is written as data when asked for
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet(t, newRadio())
		app.Config.Output = appcontext.OutputJSON
		if err := renderReport(app, full); err != nil {
			t.Fatalf("renderReport: %v", err)
		}
		var got report
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || !reflect.DeepEqual(got, full) {
			t.Errorf("read back %+v, %v", got, err)
		}
	})

	// Verify nothing heard is said
	t.Run("Empty", func(t *testing.T) {
		app, out, notes := quiet(t, newRadio())
		if err := renderReport(app, report{}); err != nil {
			t.Fatalf("renderReport: %v", err)
		}
		if out.Len() != 0 || !strings.Contains(notes.String(), "Nothing was heard") {
			t.Errorf("wrote %q and said %q", out, notes)
		}
	})

	// Verify hearing only known channels is not called hearing nothing
	t.Run("NothingNew", func(t *testing.T) {
		app, _, notes := quiet(t, newRadio())
		out := 2
		if err := renderReport(app, report{LeftOut: &out}); err != nil {
			t.Fatalf("renderReport: %v", err)
		}
		if !strings.Contains(notes.String(), "Left out 2 ") || !strings.Contains(notes.String(), "Nothing new") {
			t.Errorf("said %q", notes)
		}
	})

	// Verify a closed pipe is reported
	t.Run("CannotWrite", func(t *testing.T) {
		app, _, _ := quiet(t, newRadio())
		app.Stdout = failWriter{}
		if err := renderReport(app, full); err == nil {
			t.Error("output that went nowhere was not reported")
		}
	})
}

// Test_results covers reading a run's summary.
//
// Coverage: 100% (6 test cases, the last failing at every command in turn)
//
// Test cases:
//   - Reads: the rows come from the scanner's own listing
//   - CutShort: rows the listing leaves out are read off the screen
//   - NothingHeard: a silent run is not looked for
//   - NothingLogged: a run with no summary has no rows
//   - NoRun: a run that is missing is reported
//   - Interrupted: a port lost at any point is reported
func Test_results(t *testing.T) {
	quick(t)

	// ran returns a scanner holding one run, and what was seen during it.
	ran := func() (*radio, sweep) {
		r := newRadio()
		r.runs = []string{session + "_RUN0002"}
		return r, sweep{logged: 2}
	}

	// Verify the listing is used when it is whole
	t.Run("Reads", func(t *testing.T) {
		r, s := ran()
		rows, err := results(context.Background(), connect(t, r), session, s)
		if err != nil || !reflect.DeepEqual(rows, r.summary) {
			t.Errorf("got %v, %v", rows, err)
		}
	})

	// cutShort makes the scanner leave the last row out of its listing.
	cutShort := func(r *radio) {
		r.before = func(command string) (string, error, bool) {
			if command != "MSI" || r.screen != "summary" {
				return "", nil, false
			}
			return `<MSI Name="x"><MenuItem Name="` + r.summary[0] + `" Index="0"/></MSI>`, nil, true
		}
	}

	// Verify the screen fills in what the listing left out
	t.Run("CutShort", func(t *testing.T) {
		r, s := ran()
		cutShort(r)
		rows, err := results(context.Background(), connect(t, r), session, s)
		if err != nil || len(rows) != 2 {
			t.Errorf("got %v, %v", rows, err)
		}
	})

	// Verify a silent run costs nothing
	t.Run("NothingHeard", func(t *testing.T) {
		r, _ := ran()
		rows, err := results(context.Background(), connect(t, r), session, sweep{})
		if err != nil || len(rows) != 0 || len(r.sent) != 0 {
			t.Errorf("got %v, %v after %v", rows, err, r.sent)
		}
	})

	// Verify a run with nothing in its summary gives no rows
	t.Run("NothingLogged", func(t *testing.T) {
		r, _ := ran()
		r.summary = nil
		rows, err := results(context.Background(), connect(t, r), session, sweep{heard: map[int64]*heard{1: {}}})
		if err != nil || len(rows) != 0 {
			t.Errorf("got %v, %v", rows, err)
		}
	})

	// Verify a run that is not there is reported
	t.Run("NoRun", func(t *testing.T) {
		r, s := ran()
		r.runs = nil
		if _, err := results(context.Background(), connect(t, r), session, s); err == nil {
			t.Error("a missing run was not reported")
		}
	})

	// Verify losing the port is reported wherever it happens
	t.Run("Interrupted", func(t *testing.T) {
		whole, s := ran()
		cutShort(whole)
		if _, err := results(context.Background(), connect(t, whole), session, s); err != nil {
			t.Fatalf("results: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			r, s := ran()
			cutShort(r)
			short, count := r.before, 0
			r.before = func(command string) (string, error, bool) {
				if count++; count >= n {
					return "", errHiccup, true
				}
				return short(command)
			}
			// Walking the rows also asks for a listing at every step, and does
			// without one that cannot be read.
			if _, err := results(context.Background(), connect(t, r), session, s); !errors.Is(err, errHiccup) &&
				whole.sent[n-1] != "MSI" {
				t.Errorf("losing the port at command %d, %q, gave: %v", n, whole.sent[n-1], err)
			}
		}
	})
}

// Test_resume covers going back to scanning.
//
// Coverage: 100% (2 test cases covering both branches)
//
// Test cases:
//   - Resumes: a scanner in its menus is taken out of them
//   - Fails: a scanner that cannot be asked is reported
func Test_resume(t *testing.T) {
	quick(t)

	// Verify the scanner ends up scanning
	t.Run("Resumes", func(t *testing.T) {
		r := newRadio()
		r.show("top")
		if err := resume(context.Background(), connect(t, r)); err != nil || r.screen != "scan" {
			t.Errorf("left on %q: %v", r.screen, err)
		}
	})

	// Verify a scanner that cannot be asked is reported
	t.Run("Fails", func(t *testing.T) {
		if err := resume(context.Background(), connect(t, failing(newRadio(), "", 1))); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
}

// Test_resumeRun covers carrying on a run.
//
// Coverage: 100% (5 test cases, the last failing at every command in turn)
//
// Test cases:
//   - Resumes: the question is answered and the run goes on
//   - Gone: a run that is no longer there is reported
//   - NeverAsks: a scanner that does not ask is not told yes
//   - Cancelled: a cancelled context ends the wait
//   - Interrupted: a port lost at any point is reported
func Test_resumeRun(t *testing.T) {
	quick(t)
	const name = session + "_RUN0002"

	// holding returns a scanner with the run stored.
	holding := func() *radio {
		r := newRadio()
		r.runs = []string{name}
		return r
	}
	// silent makes a scanner ignore the entry that resumes.
	silent := func(r *radio) *radio {
		r.before = func(command string) (string, error, bool) {
			return "", nil, command == "KEY,E,P" && r.screen == "run"
		}
		return r
	}

	// Verify the run goes on
	t.Run("Resumes", func(t *testing.T) {
		r := holding()
		if err := resumeRun(context.Background(), connect(t, r), name); err != nil || r.screen != "discovery" {
			t.Errorf("showing %q: %v", r.screen, err)
		}
	})

	// Verify a run that has gone is reported
	t.Run("Gone", func(t *testing.T) {
		err := resumeRun(context.Background(), connect(t, newRadio()), name)
		if err == nil || !strings.Contains(err.Error(), "no longer lists") {
			t.Errorf("expected the missing run, got: %v", err)
		}
	})

	// Verify enter is not pressed on some other screen
	t.Run("NeverAsks", func(t *testing.T) {
		err := resumeRun(context.Background(), connect(t, silent(holding())), name)
		if err == nil || !strings.Contains(err.Error(), "did not ask") {
			t.Errorf("expected the missing question, got: %v", err)
		}
	})

	// Verify a cancelled context ends the wait
	t.Run("Cancelled", func(t *testing.T) {
		r := holding()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		chosen := false
		r.before = func(command string) (string, error, bool) {
			if command == "KEY,E,P" && r.screen == "run" {
				chosen = true
				screenGap = time.Minute
				return "", nil, true
			}
			if chosen {
				cancel()
			}
			return "", nil, false
		}
		defer func() { screenGap = 0 }()
		if err := resumeRun(ctx, connect(t, r), name); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the cancelled context, got: %v", err)
		}
	})

	// Verify losing the port is reported wherever it happens
	t.Run("Interrupted", func(t *testing.T) {
		whole := holding()
		if err := resumeRun(context.Background(), connect(t, whole), name); err != nil {
			t.Fatalf("resumeRun: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			if err := resumeRun(context.Background(), connect(t, failing(holding(), "", n)), name); err == nil {
				t.Errorf("losing the port at command %d, %q, was not reported", n, whole.sent[n-1])
			}
		}
	})
}

// Test_run covers a sweep from end to end.
//
// Coverage: 100% (13 test cases covering every branch)
//
// Test cases:
//   - Sweeps: the answer is right, and nothing is left on the scanner
//   - LooksUp: an imported database puts a name to what was heard
//   - LookupFails: losing the database costs the names and no more
//   - Keeps: the session and its results stay when asked for
//   - Resumes: an earlier sweep is carried on and left where it was
//   - ResumeHiccups: one lost command never deletes the sweep being resumed
//   - NewOnly: frequencies already being scanned are left out and counted
//   - Interrupted: cancelling still gives an answer and still tidies up
//   - NoScanner: a scanner that cannot be reached is reported
//   - KnownFails: channels that cannot be read stop it before anything is made
//   - SweepFails: a scanner that stops answering is reported and tidied
//   - CannotTidy: the answer survives a session that cannot be deleted
//   - Hiccups: one lost command anywhere never leaves something behind unsaid
func Test_run(t *testing.T) {
	quick(t)
	const length = 5 * time.Millisecond

	// Verify the whole answer, and that the scanner is as it was
	t.Run("Sweeps", func(t *testing.T) {
		r := newRadio()
		app, out, notes := quiet(t, r)
		app.Config.Output = appcontext.OutputJSON
		if err := run(context.Background(), app, asked(length)); err != nil {
			t.Fatalf("run: %v", err)
		}

		var got report
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("reading %q: %v", out, err)
		}
		if got.Lower != "150.000000MHz" || got.Upper != "160.000000MHz" || got.Session != "" || len(got.Found) != 2 {
			t.Fatalf("got %+v", got)
		}
		first := got.Found[0]
		if first.Frequency != "155.500000MHz" || first.Hits != 9 || first.Tone != "CTCSS 136.5Hz" ||
			first.Signal == nil || *first.Signal != -70 ||
			!reflect.DeepEqual(first.Known, []string{"Pocahontas County / Sheriff / Dispatch"}) {
			t.Errorf("the first was %+v", first)
		}
		if len(r.sessions) != 0 || len(r.runs) != 0 || r.screen != "scan" {
			t.Errorf("left %v and %v, showing %q", r.sessions, r.runs, r.screen)
		}
		if strings.Count(notes.String(), "Heard 155.500000MHz.") != 1 {
			t.Errorf("the notes were %q, wanted the frequency announced once", notes)
		}
	})

	// Verify an imported database puts a name to what was heard
	t.Run("LooksUp", func(t *testing.T) {
		r := newRadio()
		r.location = "38.433056,-79.839722,10.0"
		r.summary = append(r.summary, "  0s    1hit 151.000000")
		app, out, _ := quiet(t, r)
		withDatabase(t, app)
		if err := run(context.Background(), app, asked(length)); err != nil {
			t.Fatalf("run: %v", err)
		}
		got := strings.Join(strings.Fields(out.String()), " ")
		for _, want := range []string{
			"KNOWN AS DATABASE MATCH 155.500000MHz",
			"Pocahontas County / Sheriff / Dispatch Pocahontas / Sheriff / Dispatch (strong)",
			"- WV SIRN / Marlinton (possible) 151.000000MHz",
			"- - - -",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("wanted %q in:\n%s", want, out)
			}
		}
	})

	// Verify losing the database during a sweep costs the names and no more
	t.Run("LookupFails", func(t *testing.T) {
		r := newRadio()
		r.location = "38.433056,-79.839722,10.0"
		app, out, notes := quiet(t, r)
		dir := withDatabase(t, app)
		r.before = func(command string) (string, error, bool) {
			if strings.HasPrefix(command, "JPM,CDIS_MODE") {
				_ = os.RemoveAll(dir)
			}
			return "", nil, false
		}
		if err := run(context.Background(), app, asked(length)); err != nil {
			t.Fatalf("run: %v", err)
		}
		if !strings.Contains(notes.String(), "were not looked up") || strings.Contains(out.String(), "DATABASE MATCH") ||
			!strings.Contains(out.String(), "155.500000MHz") {
			t.Errorf("wrote %q and said %q", out, notes)
		}
	})

	// Verify --keep leaves the session where it can be found
	t.Run("Keeps", func(t *testing.T) {
		r := newRadio()
		app, _, notes := quiet(t, r)
		o := asked(length)
		o.keep = true
		if err := run(context.Background(), app, o); err != nil {
			t.Fatalf("run: %v", err)
		}
		if len(r.sessions) != 1 || len(r.runs) != 1 || r.screen != "scan" {
			t.Errorf("left %v and %v, showing %q", r.sessions, r.runs, r.screen)
		}
		if !strings.Contains(notes.String(), session) {
			t.Errorf("the notes were %q, wanted the session named", notes)
		}
	})

	// Verify a resumed sweep is added to, and never deleted
	t.Run("Resumes", func(t *testing.T) {
		r := newRadio()
		r.sessions, r.runs = []string{session}, []string{session + "_RUN0002"}
		app, out, _ := quiet(t, r)
		app.Config.Output = appcontext.OutputJSON
		if err := run(context.Background(), app, options{resume: session, length: length}); err != nil {
			t.Fatalf("run: %v", err)
		}
		var got report
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("reading %q: %v", out, err)
		}
		if got.Lower != "150.000000MHz" || got.Upper != "160.000000MHz" || got.Session != session+"_RUN0002" ||
			len(got.Found) != 2 {
			t.Errorf("got %+v", got)
		}
		if len(r.sessions) != 1 || len(r.runs) != 1 || r.screen != "scan" {
			t.Errorf("left %v and %v, showing %q", r.sessions, r.runs, r.screen)
		}
	})

	// Verify one lost command while resuming never deletes what was there
	t.Run("ResumeHiccups", func(t *testing.T) {
		for n := 1; n <= 80; n++ {
			r := newRadio()
			r.sessions, r.runs = []string{session}, []string{session + "_RUN0002"}
			count := 0
			r.before = func(string) (string, error, bool) {
				count++
				return "", errHiccup, count == n
			}
			app, _, _ := quiet(t, r)
			_ = run(context.Background(), app, options{resume: session, length: length})
			if len(r.sessions) != 1 || len(r.runs) != 1 {
				t.Fatalf("losing command %d deleted a sweep that was there before", n)
			}
		}
	})

	// Verify only what is new is reported when that was asked for
	t.Run("NewOnly", func(t *testing.T) {
		app, out, notes := quiet(t, newRadio())
		o := asked(length)
		o.newOnly = true
		if err := run(context.Background(), app, o); err != nil {
			t.Fatalf("run: %v", err)
		}
		if strings.Contains(out.String(), "155.500000MHz") || !strings.Contains(out.String(), "156.080000MHz") ||
			!strings.Contains(notes.String(), "Left out 1 ") {
			t.Errorf("wrote %q and said %q", out, notes)
		}
	})

	// Verify cancelling ends the sweep and nothing else
	t.Run("Interrupted", func(t *testing.T) {
		r := newRadio()
		app, out, notes := quiet(t, r)
		ctx, cancel := context.WithCancel(context.Background())
		r.before = func(string) (string, error, bool) {
			if r.reads > 2 {
				cancel()
			}
			return "", nil, false
		}
		if err := run(ctx, app, asked(time.Minute)); err != nil {
			t.Fatalf("run: %v", err)
		}
		if !strings.Contains(out.String(), "155.500000MHz") || !strings.Contains(notes.String(), "Stopped after") {
			t.Errorf("wrote %q and said %q", out, notes)
		}
		if len(r.sessions) != 0 || len(r.runs) != 0 {
			t.Errorf("left %v and %v", r.sessions, r.runs)
		}
	})

	// Verify a missing scanner is reported
	t.Run("NoScanner", func(t *testing.T) {
		app := appcontext.New()
		app.Config.Device = "/dev/no-such-scanner"
		if err := run(context.Background(), app, asked(length)); err == nil {
			t.Error("a scanner that is not there was not reported")
		}
	})

	// Verify nothing is created when the channels cannot be read
	t.Run("KnownFails", func(t *testing.T) {
		r := failing(newRadio(), "", 1)
		app, _, _ := quiet(t, r)
		if err := run(context.Background(), app, asked(length)); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
		if len(r.sent) != 1 {
			t.Errorf("the scanner was sent %v after refusing the first", r.sent)
		}
	})

	// Verify a scanner that stops answering for a while ends the sweep, and is
	// tidied once it is back
	t.Run("SweepFails", func(t *testing.T) {
		r := newRadio()
		app, _, _ := quiet(t, r)
		lost := 0
		r.before = func(string) (string, error, bool) {
			if r.reads == 0 || lost == failedReads {
				return "", nil, false
			}
			lost++
			return "", errHiccup, true
		}
		err := run(context.Background(), app, asked(time.Minute))
		if err == nil || !strings.Contains(err.Error(), "stopped answering") {
			t.Errorf("expected the sweep to fail, got: %v", err)
		}
		if len(r.sessions) != 0 || len(r.runs) != 0 {
			t.Errorf("left %v and %v", r.sessions, r.runs)
		}
	})

	// Verify the answer is given though the port goes while tidying up
	t.Run("CannotTidy", func(t *testing.T) {
		r := newRadio()
		app, out, notes := quiet(t, r)
		gone := false
		r.before = func(string) (string, error, bool) {
			gone = gone || r.screen == "deleterun"
			return "", errHiccup, gone
		}
		if err := run(context.Background(), app, asked(length)); err != nil {
			t.Fatalf("run: %v", err)
		}
		if !strings.Contains(out.String(), "155.500000MHz") {
			t.Errorf("wrote %q, wanted the answer", out)
		}
		for _, want := range []string{"Deleting the session failed", session, "may not be scanning"} {
			if !strings.Contains(notes.String(), want) {
				t.Errorf("the notes were %q, wanted %q", notes, want)
			}
		}
	})

	// Verify one command lost at any point never leaves a session unmentioned
	t.Run("Hiccups", func(t *testing.T) {
		whole := newRadio()
		app, _, _ := quiet(t, whole)
		if err := run(context.Background(), app, asked(length)); err != nil {
			t.Fatalf("run: %v", err)
		}
		for n := 1; n <= len(whole.sent); n++ {
			r := newRadio()
			count := 0
			r.before = func(string) (string, error, bool) {
				count++
				return "", errHiccup, count == n
			}
			app, _, notes := quiet(t, r)
			err := run(context.Background(), app, asked(length))
			if len(r.sessions)+len(r.runs) > 0 && !strings.Contains(notes.String(), session) {
				t.Errorf("losing command %d, %q, left %v and %v and said %q with error %v",
					n, whole.sent[n-1], r.sessions, r.runs, notes, err)
			}
		}
	})
}

// Test_runsOf covers picking out the runs a name means.
//
// Coverage: 100% (1 test case covering both branches)
//
// Test cases:
//   - Picks: a session means all its runs, a run means itself, and no more
func Test_runsOf(t *testing.T) {
	// Verify a run of another session is never taken for this one's
	t.Run("Picks", func(t *testing.T) {
		names := []string{"MINE_RUN0001", session + "_RUN0002", session + "_RUN0003", session + "_RUN KEEP"}
		for name, want := range map[string][]string{
			session:              names[1:3],
			session + "_RUN0003": names[2:3],
			"RC":                 nil,
		} {
			if got := runsOf(names, name); len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
				t.Errorf("%q meant %v, wanted %v", name, got, want)
			}
		}
	})
}

// Test_start covers beginning a sweep.
//
// Coverage: 100% (3 test cases covering every branch)
//
// Test cases:
//   - Starts: the session runs
//   - CannotLeave: a scanner stuck in its menus is reported
//   - Refused: a scanner that will not start it is reported
func Test_start(t *testing.T) {
	quick(t)

	// Verify the session is the one started
	t.Run("Starts", func(t *testing.T) {
		r := newRadio()
		if err := start(context.Background(), connect(t, r), session); err != nil || r.screen != "discovery" {
			t.Errorf("showing %q: %v", r.screen, err)
		}
	})

	// Verify each thing that can fail is reported
	t.Run("CannotLeave", func(t *testing.T) {
		if err := start(context.Background(), connect(t, failing(newRadio(), "", 1)), session); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
	t.Run("Refused", func(t *testing.T) {
		if err := start(context.Background(), connect(t, failing(newRadio(), "JPM", 1)), session); !errors.Is(err, errHiccup) {
			t.Errorf("expected the refused jump, got: %v", err)
		}
	})
}

// Test_stop covers ending a sweep.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Stops: a sweep is ended
//   - NotSweeping: a scanner that is not sweeping is left alone
//   - Refused: a scanner that will not stop is reported
//   - CannotAsk: a scanner that cannot be asked is reported
func Test_stop(t *testing.T) {
	quick(t)

	// sweeping returns a scanner in the middle of a sweep.
	sweeping := func() *radio {
		r := newRadio()
		r.show("discovery")
		return r
	}

	// Verify a sweep is ended
	t.Run("Stops", func(t *testing.T) {
		r := sweeping()
		if err := stop(context.Background(), connect(t, r)); err != nil || r.screen != "scan" {
			t.Errorf("showing %q: %v", r.screen, err)
		}
	})

	// Verify a scanner that is not sweeping is not told to scan
	t.Run("NotSweeping", func(t *testing.T) {
		r := newRadio()
		if err := stop(context.Background(), connect(t, r)); err != nil || len(r.sent) != 1 {
			t.Errorf("sent %v: %v", r.sent, err)
		}
	})

	// Verify each thing that can fail is reported
	t.Run("Refused", func(t *testing.T) {
		if err := stop(context.Background(), connect(t, failing(sweeping(), "JPM", 1))); !errors.Is(err, errHiccup) {
			t.Errorf("expected the refused jump, got: %v", err)
		}
	})
	t.Run("CannotAsk", func(t *testing.T) {
		if err := stop(context.Background(), connect(t, failing(sweeping(), "", 1))); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
}

// Test_stored covers finding a session in the scanner's list.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Found: the session is returned
//   - Missing: a whole list without it says so
//   - CutShort: a list cut short says it may still be there
//   - Fails: a list that cannot be read is reported
func Test_stored(t *testing.T) {
	// answering returns a scanner that gives one document for its sessions.
	answering := func(doc string) *radio {
		r := newRadio()
		r.before = func(string) (string, error, bool) { return doc, nil, true }
		return r
	}

	// Verify the session is returned
	t.Run("Found", func(t *testing.T) {
		r := answering(`<GLT><CNV_DISCOV Name="A"/><CNV_DISCOV Name="B"/></GLT>`)
		s, whole, err := stored(context.Background(), connect(t, r), "B")
		if err != nil || !whole || s == nil || s.Name != "B" {
			t.Errorf("got %+v, %v, %v", s, whole, err)
		}
	})

	// Verify a missing session is told apart from a cut list
	t.Run("Missing", func(t *testing.T) {
		s, whole, err := stored(context.Background(), connect(t, answering(`<GLT></GLT>`)), "B")
		if err != nil || !whole || s != nil {
			t.Errorf("got %+v, %v, %v", s, whole, err)
		}
	})
	t.Run("CutShort", func(t *testing.T) {
		r := answering(`<GLT><CNV_DISCOV Name="A"/><Footer No="1" EOT="0"/></GLT>`)
		s, whole, err := stored(context.Background(), connect(t, r), "B")
		if err != nil || whole || s != nil {
			t.Errorf("got %+v, %v, %v", s, whole, err)
		}
	})

	// Verify a list that cannot be read is reported
	t.Run("Fails", func(t *testing.T) {
		if _, _, err := stored(context.Background(), connect(t, failing(newRadio(), "", 1)), "B"); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
}

// Test_toRun covers opening a run the scanner's listing leaves out.
//
// Coverage: 100% (2 test cases, with the rest covered by Test_remove)
//
// Test cases:
//   - CutShort: a run missing from the listing is found on the screen
//   - ScreenFails: a screen that cannot be read is reported
func Test_toRun(t *testing.T) {
	quick(t)

	// hidden returns a scanner whose listing of runs leaves this one out.
	hidden := func() *radio {
		r := newRadio()
		r.runs = []string{"MINE_RUN0001", session + "_RUN0002"}
		r.before = func(command string) (string, error, bool) {
			return `<MSI Name="runs"><MenuItem Name="MINE_RUN0001" Index="0"/></MSI>`, nil,
				command == "MSI" && r.screen == "runs"
		}
		return r
	}

	// Verify the screen is read when the listing is not enough
	t.Run("CutShort", func(t *testing.T) {
		name, err := toRun(context.Background(), connect(t, hidden()), session)
		if err != nil || name != session+"_RUN0002" {
			t.Errorf("got %q, %v", name, err)
		}
	})

	// Verify a screen that cannot be read is reported
	t.Run("ScreenFails", func(t *testing.T) {
		r := hidden()
		listing := r.before
		r.before = func(command string) (string, error, bool) {
			if command == "STS" && r.screen == "runs" {
				return "", errHiccup, true
			}
			return listing(command)
		}
		if _, err := toRun(context.Background(), connect(t, r), session); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed read, got: %v", err)
		}
	})
}

// Test_unknown covers leaving out what is already being scanned.
//
// Coverage: 100% (1 test case covering both branches)
//
// Test cases:
//   - Filters: only what is in no list stays, and none is an empty list
func Test_unknown(t *testing.T) {
	// Verify the filter
	t.Run("Filters", func(t *testing.T) {
		known := found{Frequency: "155.500000MHz", Known: []string{"Green Bank"}}
		fresh := found{Frequency: "156.080000MHz", Known: []string{}}
		if got := unknown([]found{known, fresh}); len(got) != 1 || got[0].Frequency != fresh.Frequency {
			t.Errorf("kept %+v", got)
		}
		if got := unknown([]found{known}); got == nil || len(got) != 0 {
			t.Errorf("expected an empty list, got %#v", got)
		}
	})
}

// Test_until covers waiting for the scanner to do something.
//
// Coverage: 100% (3 test cases covering every branch)
//
// Test cases:
//   - Happens: the wait ends when it does
//   - Cancelled: a cancelled context ends the wait
//   - Never: the failure given is what comes back
func Test_until(t *testing.T) {
	quick(t)
	never := func(device.ScannerInfo) bool { return false }

	// Verify the wait ends when the scanner does it
	t.Run("Happens", func(t *testing.T) {
		if err := until(context.Background(), connect(t, newRadio()), "x", device.ScannerInfo.Scanning); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	// Verify a cancelled context ends the wait
	t.Run("Cancelled", func(t *testing.T) {
		screenGap = time.Minute
		defer func() { screenGap = 0 }()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := until(ctx, connect(t, newRadio()), "x", never); !errors.Is(err, context.Canceled) {
			t.Errorf("expected the cancelled context, got: %v", err)
		}
	})

	// Verify a thing that never happens is reported in the words given
	t.Run("Never", func(t *testing.T) {
		if err := until(context.Background(), connect(t, newRadio()), "it never did", never); err == nil ||
			err.Error() != "it never did" {
			t.Errorf("expected the failure given, got: %v", err)
		}
	})
}

// Test_verify covers checking what the scanner stored.
//
// Coverage: 100% (6 test cases covering every branch)
//
// Test cases:
//   - Right: a session as asked for passes
//   - CutShort: a session the scanner left out of its list passes
//   - Missing: a session it does not have is reported
//   - WrongRange: another range is reported
//   - WrongSetting: a modulation, step or time-out that did not take is reported
//   - Compares: a session that would leave known frequencies out is reported
func Test_verify(t *testing.T) {
	// check verifies a session stored with a range and setting.
	check := func(t *testing.T, r *radio) error {
		return verify(context.Background(), connect(t, r), session, asked(0))
	}
	// holding returns a scanner with the session stored.
	holding := func(low, high, compare string) *radio {
		r := newRadio()
		r.sessions, r.limits, r.compare = []string{session}, [2]string{low, high}, compare
		r.settings["TimeOutTimer"] = "10 sec"
		return r
	}

	// Verify the session asked for passes
	t.Run("Right", func(t *testing.T) {
		if err := check(t, holding("150.000000", "160.000000", "Off")); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	// Verify a list cut short is not taken for a failure
	t.Run("CutShort", func(t *testing.T) {
		r := newRadio()
		r.before = func(string) (string, error, bool) {
			return `<GLT><CNV_DISCOV Name="A"/><Footer No="1" EOT="0"/></GLT>`, nil, true
		}
		if err := check(t, r); err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	// Verify each way it can be wrong is reported
	t.Run("Missing", func(t *testing.T) {
		if err := check(t, newRadio()); err == nil || !strings.Contains(err.Error(), "does not list") {
			t.Errorf("expected the missing session, got: %v", err)
		}
	})
	t.Run("WrongRange", func(t *testing.T) {
		for _, r := range []*radio{holding("0.000000", "160.000000", "Off"), holding("150.000000", "", "Off")} {
			if err := check(t, r); err == nil || !strings.Contains(err.Error(), "rather than") {
				t.Errorf("expected the wrong range, got: %v", err)
			}
		}
	})
	t.Run("WrongSetting", func(t *testing.T) {
		r := holding("150.000000", "160.000000", "Off")
		r.settings["Step"] = "5000"
		if err := check(t, r); err == nil || !strings.Contains(err.Error(), stepEntry) {
			t.Errorf("expected the setting to be named, got: %v", err)
		}
	})
	t.Run("Compares", func(t *testing.T) {
		if err := check(t, holding("150.000000", "160.000000", "On")); err == nil || !strings.Contains(err.Error(), compareEntry) {
			t.Errorf("expected the setting to be named, got: %v", err)
		}
	})
}

// Test_watch covers following a sweep.
//
// Coverage: 100% (3 test cases, with the rest covered by Test_run)
//
// Test cases:
//   - LeftDiscovery: somebody ending it on the scanner ends the wait
//   - Recovers: a lost reading or two does not end it
//   - GivesUp: a scanner that stops answering is reported
func Test_watch(t *testing.T) {
	quick(t)

	// Verify a sweep ended on the scanner is still an answer
	t.Run("LeftDiscovery", func(t *testing.T) {
		r := newRadio()
		app, _, _ := quiet(t, r)
		s, err := watch(context.Background(), app, connect(t, r), time.Minute)
		if err != nil || !strings.Contains(s.early, "left discovery") {
			t.Errorf("got %+v, %v", s, err)
		}
	})

	// Verify a lost reading is ridden out
	t.Run("Recovers", func(t *testing.T) {
		r := newRadio()
		r.show("discovery")
		count := 0
		r.before = func(string) (string, error, bool) {
			count++
			return "", errHiccup, count < failedReads
		}
		app, _, _ := quiet(t, r)
		s, err := watch(context.Background(), app, connect(t, r), 200*time.Millisecond)
		if err != nil || len(s.heard) != 1 {
			t.Errorf("got %+v, %v", s, err)
		}
	})

	// Verify a scanner that has gone is reported
	t.Run("GivesUp", func(t *testing.T) {
		r := failing(newRadio(), "", 1)
		app, _, _ := quiet(t, r)
		if _, err := watch(context.Background(), app, connect(t, r), time.Minute); !errors.Is(err, errHiccup) {
			t.Errorf("expected the failed reads, got: %v", err)
		}
	})
}

// Test_wrapUp covers the clock the tidying up runs on.
//
// Coverage: 100% (1 test case covering the only path)
//
// Test cases:
//   - Outlives: a cancelled run does not cancel it, and it still ends
func Test_wrapUp(t *testing.T) {
	// Verify it starts fresh and has an end
	t.Run("Outlives", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		after, release := wrapUp(ctx)
		defer release()
		if err := after.Err(); err != nil {
			t.Errorf("the tidying up was cancelled with the run: %v", err)
		}
		if _, bounded := after.Deadline(); !bounded {
			t.Error("the tidying up has no limit")
		}
	})
}

// Test_written covers writing a frequency with its unit.
//
// Coverage: 100% (1 test case covering the only path)
//
// Test cases:
//   - Writes: the form is the scanner's own
func Test_written(t *testing.T) {
	// Verify the unit is attached
	t.Run("Writes", func(t *testing.T) {
		if got := written(156_080_000); got != "156.080000MHz" {
			t.Errorf("written gave %q", got)
		}
	})
}

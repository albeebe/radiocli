// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package channels

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/catalog"
	"github.com/albeebe/radiocli/internal/device"
)

// toneScreens is the rows of every screen on the way to a tone, by its title,
// spaced the way an SDS150 spaces them. "channel" stands for the channel's menu.
var toneScreens = map[string][]string{
	"channel":       {"Edit Name", "Edit Frequency", audioType},
	audioType:       {"All", digitalOnly, "Analog  Only"},
	analogTone:      {"Search", ctcss, dcs, setLockout},
	digitalCode:     {"Search", setNAC},
	setLockout:      {ctcss, dcs},
	ctcss:           {" 67.0Hz", "100.0Hz"},
	dcs:             {"023", "754"},
	"Lockout CTCSS": {" 67.0Hz", "100.0Hz"},
	"Lockout DCS":   {"023", "754"},
}

// toneRadio answers as a scanner holding one department with one channel in it,
// and saves a tone the way an SDS150 does: searching as soon as the audio type is
// chosen, then whatever is picked below it.
type toneRadio struct {
	tone      string         // The tone the channel holds, as the scanner writes it
	locked    string         // Whether it is locked out, "On" or "Off"
	talkgroup bool           // Whether the channel is a talkgroup instead
	stuck     bool           // Whether a change is accepted and then ignored
	fails     map[string]int // Which time a command is sent that it fails, counting from one

	screen string         // The title of the screen showing, empty when scanning
	sent   map[string]int // How many times each command has been sent
}

// newToneRadio returns a radio whose channel holds the tone given.
func newToneRadio(tone string) *toneRadio {
	return &toneRadio{tone: tone, locked: "Off", fails: map[string]int{}, sent: map[string]int{}}
}

// choose acts on one value the scanner was sent on the screen it is showing.
func (r *toneRadio) choose(value string) {
	if r.screen == inputNAC {
		r.save("NAC "+value+"h", "Off")
		return
	}

	index, _ := strconv.Atoi(value)
	row := toneScreens[r.screen][index]
	switch r.screen {
	case "channel":
		r.screen = row
	case audioType:
		switch index {
		case 0:
			r.save(toneAll, "Off")
		case 1:
			r.save(nacSearch, "Off")
			r.screen = digitalCode
		case 2:
			r.save(toneSearch, "Off")
			r.screen = analogTone
		}
	case analogTone, digitalCode:
		switch row {
		case "Search":
			r.screen = "channel"
		case setNAC:
			r.screen = inputNAC
		default:
			r.screen = row
		}
	case setLockout:
		r.screen = "Lockout " + row
	case ctcss, dcs:
		r.save(r.screen+" "+row, "Off")
	default:
		r.save(strings.TrimPrefix(r.screen, "Lockout ")+" "+row, "On")
	}
}

// client returns a scanner that this radio answers for.
func (r *toneRadio) client() *device.Scanner {
	return device.New(fakeConn{reply: r.reply})
}

// reply answers one command the way the scanner would.
func (r *toneRadio) reply(command string) (string, error) {
	r.sent[command]++
	if r.fails[command] == r.sent[command] {
		return "", errPort
	}

	switch command {
	case "GLT,FL":
		return `<GLT><FL Name="LIST" Index="1" Monitor="On"/></GLT>`, nil
	case "GLT,SYS,1":
		return `<GLT><SYS Name="SYSTEM" Index="2" Avoid="Off" Type="Conventional"/></GLT>`, nil
	case "GLT,DEPT,2":
		return `<GLT><DEPT Name="CASS FIRE" Index="3" Avoid="Off"/></GLT>`, nil
	case "GLT,CFREQ,3":
		if r.talkgroup {
			return `<GLT></GLT>`, nil
		}
		return fmt.Sprintf(`<GLT><CFREQ Name="DISPATCH" Index="4" Freq="153.980" SAS="%s" SAL="%s" Avoid="Off"/></GLT>`,
			r.tone, r.locked), nil
	case "GLT,TGID,3":
		return `<GLT><TGID Name="DISPATCH" Index="4" TGID="9051" Avoid="Off"/></GLT>`, nil
	case "GSI":
		return `<ScannerInfo Mode="Scan Mode" V_Screen="scan"/>`, nil
	case "MSI":
		switch r.screen {
		case "":
			return `<MSI MenuType="TypeError"/>`, nil
		case inputNAC:
			return `<MSI Name="Input P25 NAC" MenuType="TypeInput" Value="000">` +
				`<MenuInput MaxLength="3" EnableKeys="0123456789ABCDEF"/></MSI>`, nil
		}
		var rows strings.Builder
		for i, name := range toneScreens[r.screen] {
			fmt.Fprintf(&rows, `<MenuItem Name="%s" Index="%d"/>`, name, i)
		}
		return fmt.Sprintf(`<MSI Name="%s" MenuType="TypeSelect">%s</MSI>`, r.screen, rows.String()), nil
	case "MNU,SCAN_CHANNEL,4":
		r.screen = "channel"
	case "KEY,L,P":
		r.screen = ""
	}
	if value, ok := strings.CutPrefix(command, "MSV,,"); ok {
		r.choose(value)
	}
	return "", nil
}

// save stores a tone on the channel and returns to its menu.
func (r *toneRadio) save(tone, locked string) {
	if !r.stuck {
		r.tone, r.locked = tone, locked
	}
	r.screen = "channel"
}

// wrote reports whether anything has been chosen or typed.
func (r *toneRadio) wrote() bool {
	for command := range r.sent {
		if strings.HasPrefix(command, "MSV") {
			return true
		}
	}
	return false
}

// Test_newTone covers the tone subcommand and the closure it hands cobra.
//
// Coverage: 100% (5 test cases covering every path of the closure)
//
// Test cases:
//   - Wiring: the subcommand is named and takes two or three arguments
//   - Reads: leaving the tone off reports it and opens no menu
//   - Sets: giving a tone changes it, and --lock-out locks it out
//   - LockOutAlone: --lock-out with no tone never reaches the scanner
//   - BadTone: something that is not a tone never reaches the scanner
func Test_newTone(t *testing.T) {
	// run executes the subcommand against a radio and returns what it printed
	run := func(r *toneRadio, args ...string) (string, error) {
		app, out, _ := quiet()
		app.SetDevice(r.client())

		cmd := newTone(app)
		cmd.SetArgs(args)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := cmd.ExecuteContext(context.Background())
		return out.String(), err
	}

	// Verify the subcommand is named and refuses too few and too many arguments
	t.Run("Wiring", func(t *testing.T) {
		cmd := newTone(appcontext.New())

		if cmd.Name() != "tone" {
			t.Errorf("the subcommand is %q, wanted %q", cmd.Name(), "tone")
		}
		for count, allowed := range map[int]bool{1: false, 2: true, 3: true, 4: false} {
			if err := cmd.Args(cmd, make([]string, count)); (err == nil) != allowed {
				t.Errorf("with %d arguments it reported %v, wanted allowed to be %t", count, err, allowed)
			}
		}
	})

	// Verify two arguments report the tone without interrupting the scanner
	t.Run("Reads", func(t *testing.T) {
		r := newToneRadio("CTCSS  67.0Hz")
		out, err := run(r, "CASS FIRE", "DISPATCH")
		if err != nil || out != "tone: CTCSS 67.0Hz\n" {
			t.Fatalf("it wrote %q and reported %v", out, err)
		}
		if r.sent["MNU,SCAN_CHANNEL,4"] != 0 {
			t.Error("reading the tone opened a menu")
		}
	})

	// Verify the flag is what decides between the two opposite settings
	t.Run("Sets", func(t *testing.T) {
		r := newToneRadio(toneAll)
		if out, err := run(r, "CASS FIRE", "DISPATCH", "ctcss 100"); err != nil || out != "tone: CTCSS 100.0Hz\n" {
			t.Fatalf("it wrote %q and reported %v", out, err)
		}
		out, err := run(r, "CASS FIRE", "DISPATCH", "ctcss 100", "--lock-out")
		if err != nil || out != "tone: CTCSS 100.0Hz (locked out)\n" {
			t.Fatalf("it wrote %q and reported %v", out, err)
		}
	})

	// Verify each mistake on the command line is refused before the scanner is
	// asked anything
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"LockOutAlone": {[]string{"CASS FIRE", "DISPATCH", "--lock-out"}, "--lock-out needs a tone"},
		"BadTone":      {[]string{"CASS FIRE", "DISPATCH", "100.0"}, "invalid tone"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newToneRadio(toneAll)
			if _, err := run(r, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("it reported %v, wanted %q", err, c.want)
			}
			if len(r.sent) != 0 {
				t.Errorf("the scanner was sent %v", r.sent)
			}
		})
	}
}

// Test_analogChoice covers the way to a CTCSS tone or a DCS code.
//
// Coverage: 100% (2 test cases covering both branches)
//
// Test cases:
//   - Required: the tone is picked from its own list
//   - LockedOut: the tone is picked from the lockout list instead
func Test_analogChoice(t *testing.T) {
	// Verify a tone to wait for is reached through its own list
	t.Run("Required", func(t *testing.T) {
		want := toneChoice{tone: "DCS 023", rows: []menuRow{{audioType, analogOnly}, {analogTone, dcs}, {dcs, "023"}}}
		if got := analogChoice(dcs, "023", false); !reflect.DeepEqual(got, want) {
			t.Errorf("it gave %+v, wanted %+v", got, want)
		}
	})

	// Verify a tone to lock out is reached through the lockout screens
	t.Run("LockedOut", func(t *testing.T) {
		want := toneChoice{tone: "CTCSS 100.0Hz", lockedOut: true, rows: []menuRow{{audioType, analogOnly},
			{analogTone, setLockout}, {setLockout, ctcss}, {"Lockout CTCSS", "100.0Hz"}}}
		if got := analogChoice(ctcss, "100.0Hz", true); !reflect.DeepEqual(got, want) {
			t.Errorf("it gave %+v, wanted %+v", got, want)
		}
	})
}

// Test_chooseRow covers picking one row of the menu showing.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Chosen: the row is found whatever its spacing, and sent by its index
//   - WrongScreen: a menu that is not the one expected is left alone
//   - NoRow: a menu without the row is left alone, and its rows are named
//   - Refused: a scanner that will not take the index is reported
func Test_chooseRow(t *testing.T) {
	ctx := context.Background()

	// Verify the scanner's extra spaces do not hide a row
	t.Run("Chosen", func(t *testing.T) {
		r := newToneRadio(toneAll)
		r.screen = audioType
		if err := chooseRow(ctx, r.client(), audioType, analogOnly); err != nil {
			t.Fatalf("choosing the row: %v", err)
		}
		if r.sent["MSV,,2"] != 1 || r.screen != analogTone {
			t.Errorf("it sent %v and the scanner is on %q", r.sent, r.screen)
		}
	})

	// Verify nothing is chosen on a screen nobody asked for
	t.Run("WrongScreen", func(t *testing.T) {
		r := newToneRadio(toneAll)
		r.screen = digitalCode
		err := chooseRow(ctx, r.client(), audioType, analogOnly)
		if err == nil || !strings.Contains(err.Error(), `opened "Digital Code Option" instead of "Set Audio Type"`) {
			t.Fatalf("it reported %v, wanted the wrong screen", err)
		}
		if r.wrote() {
			t.Error("it chose something anyway")
		}
	})

	// Verify the rows that are there are named when the one wanted is not
	t.Run("NoRow", func(t *testing.T) {
		r := newToneRadio(toneAll)
		r.screen = dcs
		err := chooseRow(ctx, r.client(), dcs, "025")
		if err == nil || !strings.Contains(err.Error(), `no "025" on its "DCS" screen: it has 023, 754`) {
			t.Fatalf("it reported %v, wanted the missing row", err)
		}
		if r.wrote() {
			t.Error("it chose something anyway")
		}
	})

	// Verify a refused choice is reported
	t.Run("Refused", func(t *testing.T) {
		r := newToneRadio(toneAll)
		r.screen = dcs
		r.fails["MSV,,0"] = 1
		if err := chooseRow(ctx, r.client(), dcs, "023"); !errors.Is(err, errPort) {
			t.Fatalf("it reported %v, wanted the failed write", err)
		}
	})
}

// Test_toneChoice_holds covers comparing a channel against a tone.
//
// Coverage: 100% (1 test case covering both halves of the comparison)
//
// Test cases:
//   - Compares: the tone and whether it is locked out both have to match
func Test_toneChoice_holds(t *testing.T) {
	// Verify the same tone locked out is not taken for the one required
	t.Run("Compares", func(t *testing.T) {
		want := toneChoice{tone: "DCS 023"}
		for _, c := range []struct {
			channel catalog.Channel
			same    bool
		}{
			{catalog.Channel{Tone: "DCS 023"}, true},
			{catalog.Channel{Tone: "DCS 023", ToneLockedOut: true}, false},
			{catalog.Channel{Tone: "DCS 025"}, false},
		} {
			if got := want.holds(c.channel); got != c.same {
				t.Errorf("%+v gave %t, wanted %t", c.channel, got, c.same)
			}
		}
	})
}

// Test_parseCTCSS covers reading a CTCSS tone.
//
// Coverage: 100% (3 test cases covering every branch)
//
// Test cases:
//   - Tones: every tone on the scanner's list is read, with and without a unit
//   - NotANumber: something that is not a frequency is refused
//   - NotListed: a frequency the scanner has no tone for is refused, not rounded
func Test_parseCTCSS(t *testing.T) {
	// Verify every listed tone comes back as the scanner writes it
	t.Run("Tones", func(t *testing.T) {
		for _, tone := range ctcssTones {
			for _, typed := range []string{tone, tone + "HZ", tone + " HZ", strings.TrimSuffix(tone, ".0")} {
				if got, err := parseCTCSS(typed); err != nil || got != tone+"Hz" {
					t.Errorf("%q gave %q and %v", typed, got, err)
				}
			}
		}
	})

	// Verify what is not a number is refused
	t.Run("NotANumber", func(t *testing.T) {
		for _, typed := range []string{"", "HZ", "DISPATCH"} {
			if _, err := parseCTCSS(typed); err == nil || !strings.Contains(err.Error(), "invalid CTCSS tone") {
				t.Errorf("%q gave %v", typed, err)
			}
		}
	})

	// Verify a near miss is not turned into a tone nobody asked for
	t.Run("NotListed", func(t *testing.T) {
		for _, typed := range []string{"100.04", "104", "-100", "NAN", "INF"} {
			if _, err := parseCTCSS(typed); err == nil || !strings.Contains(err.Error(), "has no CTCSS tone") {
				t.Errorf("%q gave %v", typed, err)
			}
		}
	})
}

// Test_parseDCS covers reading a DCS code.
//
// Coverage: 100% (2 test cases covering every branch)
//
// Test cases:
//   - Codes: a code is read with or without its leading zeros
//   - Refused: a code the scanner does not list is refused
func Test_parseDCS(t *testing.T) {
	// Verify the leading zeros are put back
	t.Run("Codes", func(t *testing.T) {
		for typed, want := range map[string]string{"023": "023", "23": "023", "6": "006", "754": "754"} {
			if got, err := parseDCS(typed); err != nil || got != want {
				t.Errorf("%q gave %q and %v, wanted %q", typed, got, err, want)
			}
		}
	})

	// Verify nothing else is taken
	t.Run("Refused", func(t *testing.T) {
		for _, typed := range []string{"", "777", "0023", "D23"} {
			if _, err := parseDCS(typed); err == nil || !strings.Contains(err.Error(), "has no DCS code") {
				t.Errorf("%q gave %v", typed, err)
			}
		}
	})
}

// Test_parseNAC covers reading a P25 network access code.
//
// Coverage: 100% (2 test cases covering every branch)
//
// Test cases:
//   - Codes: a code is read with or without its leading zeros and its h
//   - Refused: anything that is not three hexadecimal digits is refused
func Test_parseNAC(t *testing.T) {
	// Verify the code comes back as the scanner writes it
	t.Run("Codes", func(t *testing.T) {
		for typed, want := range map[string]string{"293": "293", "8A1H": "8A1", "5": "005", "0": "000", "FFF": "FFF"} {
			if got, err := parseNAC(typed); err != nil || got != want {
				t.Errorf("%q gave %q and %v, wanted %q", typed, got, err, want)
			}
		}
	})

	// Verify nothing else is taken
	t.Run("Refused", func(t *testing.T) {
		for _, typed := range []string{"", "H", "1000", "0293", "XYZ"} {
			if _, err := parseNAC(typed); err == nil {
				t.Errorf("%q was accepted", typed)
			}
		}
	})
}

// Test_parseTone covers reading a tone off the command line.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Tones: every kind is read, in any case and spacing
//   - LockedOut: a CTCSS and a DCS can be locked out
//   - NotLockable: the kinds that cannot be locked out are refused
//   - Refused: anything that is not a tone is refused
func Test_parseTone(t *testing.T) {
	// Verify each kind comes back as the scanner will report it
	t.Run("Tones", func(t *testing.T) {
		for typed, want := range map[string]string{
			"all": toneAll, "ALL": toneAll, "Tone  Search": toneSearch, "nac search": nacSearch,
			"CTCSS  67.0Hz": "CTCSS 67.0Hz", "ctcss 100": "CTCSS 100.0Hz", " dcs 23 ": "DCS 023",
			"NAC 293h": "NAC 293h", "nac 8a1": "NAC 8A1h",
		} {
			if got, err := parseTone(typed, false); err != nil || got.tone != want || got.lockedOut {
				t.Errorf("%q gave %+v and %v, wanted %q", typed, got, err, want)
			}
		}
	})

	// Verify the two that can be locked out are marked as it
	t.Run("LockedOut", func(t *testing.T) {
		for _, typed := range []string{"CTCSS 100.0", "DCS 023"} {
			if got, err := parseTone(typed, true); err != nil || !got.lockedOut {
				t.Errorf("%q gave %+v and %v", typed, got, err)
			}
		}
	})

	// Verify the flag is not quietly dropped where the scanner has no such setting
	t.Run("NotLockable", func(t *testing.T) {
		for _, typed := range []string{"all", "tone search", "NAC search", "NAC 293"} {
			if _, err := parseTone(typed, true); err == nil || !strings.Contains(err.Error(), "cannot be locked out") {
				t.Errorf("%q gave %v", typed, err)
			}
		}
	})

	// Verify a bare number is refused, since it could be any of the three
	t.Run("Refused", func(t *testing.T) {
		for _, typed := range []string{"", "100.0", "RAN 5", "CTCSS", "DCS 9", "NAC XYZ"} {
			if _, err := parseTone(typed, false); err == nil {
				t.Errorf("%q was accepted", typed)
			}
		}
	})
}

// Test_runTone covers the subcommand from the names it is given to what it
// prints.
//
// Coverage: 100% (11 test cases covering every branch)
//
// Test cases:
//   - Sets: every kind of tone is set and read back
//   - AlreadySet: a channel already set as asked is not written to
//   - JSON: the channel is reported as an object
//   - NoDevice: a run with no scanner named is refused
//   - NoDepartment: an unknown department is refused without opening a menu
//   - NoChannel: an unknown channel is refused without opening a menu
//   - Talkgroup: a talkgroup is refused without opening a menu
//   - Failed: a failure part way still takes the scanner out of the menus
//   - Stuck: a scanner that cannot be taken out of the menus is reported
//   - Unread: a tone that cannot be read back is reported
//   - Ignored: a change the scanner accepts and drops is reported
func Test_runTone(t *testing.T) {
	ctx := context.Background()

	// tone reads a tone these tests know to be good
	tone := func(t *testing.T, typed string, lockOut bool) *toneChoice {
		t.Helper()
		want, err := parseTone(typed, lockOut)
		if err != nil {
			t.Fatalf("reading %q: %v", typed, err)
		}
		return &want
	}

	// Verify the walk to each kind ends on the right tone, and out of the menus
	t.Run("Sets", func(t *testing.T) {
		for _, c := range []struct {
			typed   string
			lockOut bool
			want    string
		}{
			{"all", false, "All"},
			{"tone search", false, "Tone Search"},
			{"NAC search", false, "NAC Search"},
			{"CTCSS 67", false, "CTCSS 67.0Hz"},
			{"CTCSS 100", true, "CTCSS 100.0Hz (locked out)"},
			{"DCS 754", false, "DCS 754"},
			{"DCS 754", true, "DCS 754 (locked out)"},
			{"NAC 5", false, "NAC 005h"},
		} {
			app, out, _ := quiet()
			r := newToneRadio("DCS 023")
			app.SetDevice(r.client())
			if err := runTone(ctx, app, "cass fire", "dispatch", tone(t, c.typed, c.lockOut)); err != nil {
				t.Errorf("setting %q: %v", c.typed, err)
			}
			if out.String() != "tone: "+c.want+"\n" || r.screen != "" {
				t.Errorf("setting %q wrote %q and left the scanner on %q", c.typed, out.String(), r.screen)
			}
		}
	})

	// Verify a channel that needs no change is not interrupted
	t.Run("AlreadySet", func(t *testing.T) {
		app, _, _ := quiet()
		r := newToneRadio("DCS 023")
		app.SetDevice(r.client())
		if err := runTone(ctx, app, "CASS FIRE", "DISPATCH", tone(t, "DCS 023", false)); err != nil {
			t.Fatalf("running it: %v", err)
		}
		if r.sent["MNU,SCAN_CHANNEL,4"] != 0 {
			t.Error("it opened the channel's menu")
		}
	})

	// Verify the object carries the scanner's own names rather than the typed ones
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet()
		app.Config.Output = appcontext.OutputJSON
		app.SetDevice(newToneRadio(toneAll).client())
		if err := runTone(ctx, app, "cass fire", "dispatch", tone(t, "DCS 023", true)); err != nil {
			t.Fatalf("running it: %v", err)
		}

		var got toneReport
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("reading what it wrote: %v", err)
		}
		want := toneReport{Name: "DISPATCH", Index: "4", In: "CASS FIRE", Tone: "DCS 023", LockedOut: true}
		if got != want {
			t.Errorf("it reported %+v, wanted %+v", got, want)
		}
	})

	// Verify a run with nothing to talk to is refused
	t.Run("NoDevice", func(t *testing.T) {
		app, _, _ := quiet()
		if err := runTone(ctx, app, "CASS FIRE", "DISPATCH", nil); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Fatalf("it reported %v, wanted a missing device", err)
		}
	})

	// Verify a channel that cannot be given a tone never opens a menu
	for name, c := range map[string]struct {
		department, channel string
		talkgroup           bool
		want                string
	}{
		"NoDepartment": {"NOPE", "DISPATCH", false, `"NOPE"`},
		"NoChannel":    {"CASS FIRE", "NOPE", false, `"NOPE"`},
		"Talkgroup":    {"CASS FIRE", "DISPATCH", true, "is a talkgroup"},
	} {
		t.Run(name, func(t *testing.T) {
			app, _, _ := quiet()
			r := newToneRadio(toneAll)
			r.talkgroup = c.talkgroup
			app.SetDevice(r.client())
			err := runTone(ctx, app, c.department, c.channel, tone(t, "DCS 023", false))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("it reported %v, wanted %q", err, c.want)
			}
			if r.sent["MNU,SCAN_CHANNEL,4"] != 0 {
				t.Error("it opened the channel's menu")
			}
		})
	}

	// Verify a walk that stopped short says the channel may have changed
	t.Run("Failed", func(t *testing.T) {
		app, out, _ := quiet()
		r := newToneRadio(toneAll)
		r.fails["MSV,,1"] = 1
		app.SetDevice(r.client())
		err := runTone(ctx, app, "CASS FIRE", "DISPATCH", tone(t, "CTCSS 100", false))
		if !errors.Is(err, errPort) || !strings.Contains(err.Error(), "left searching") {
			t.Fatalf("it reported %v, wanted the failed write and the warning", err)
		}
		if r.screen != "" || out.Len() != 0 {
			t.Errorf("the scanner was left on %q and it wrote %q", r.screen, out.String())
		}
	})

	// Verify each failure after the walk is passed back
	for name, c := range map[string]struct {
		command string
		time    int
		want    string
	}{
		"Stuck":  {"KEY,L,P", 1, ""},
		"Unread": {"GLT,CFREQ,3", 2, "reading the tone back"},
	} {
		t.Run(name, func(t *testing.T) {
			app, _, _ := quiet()
			r := newToneRadio(toneAll)
			r.fails[c.command] = c.time
			app.SetDevice(r.client())
			err := runTone(ctx, app, "CASS FIRE", "DISPATCH", tone(t, "DCS 023", false))
			if !errors.Is(err, errPort) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("it reported %v, wanted the failure of %s", err, c.command)
			}
		})
	}

	// Verify a change that did not take is not reported as one
	t.Run("Ignored", func(t *testing.T) {
		app, _, _ := quiet()
		r := newToneRadio(toneAll)
		r.stuck = true
		app.SetDevice(r.client())
		err := runTone(ctx, app, "CASS FIRE", "DISPATCH", tone(t, "DCS 023", false))
		if err == nil || !strings.Contains(err.Error(), `still reports the tone as "All"`) {
			t.Fatalf("it reported %v, wanted the change that did not take", err)
		}
	})
}

// Test_setTone covers the walk to a tone, where it can stop.
//
// Coverage: 100% (5 test cases covering every failure, with the rest covered by
// Test_runTone)
//
// Test cases:
//   - NotOpened: a channel whose menu will not open is reported
//   - NoAudioType: a channel's menu that cannot be read is reported
//   - RowRefused: a row further down that is refused is reported
//   - NoNACScreen: a code is not typed into some other screen
//   - NotTyped: a code the scanner will not take is reported
func Test_setTone(t *testing.T) {
	code := toneChoice{typed: "293", rows: []menuRow{{audioType, digitalOnly}, {digitalCode, setNAC}}}

	// Verify each exchange that can fail on the way is passed back
	for name, c := range map[string]struct {
		command string
		time    int
	}{
		"NotOpened":   {"MNU,SCAN_CHANNEL,4", 1},
		"NoAudioType": {"MSI", 1},
		"RowRefused":  {"MSV,,1", 1},
		"NotTyped":    {"MSV,,293", 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := newToneRadio(toneAll)
			r.fails[c.command] = c.time
			if err := setTone(context.Background(), r.client(), "4", code); !errors.Is(err, errPort) {
				t.Fatalf("it reported %v, wanted the failure of %s", err, c.command)
			}
		})
	}

	// Verify the code is only ever typed into the screen that asks for one
	t.Run("NoNACScreen", func(t *testing.T) {
		r := newToneRadio(toneAll)
		wrong := toneChoice{typed: "293", rows: []menuRow{{audioType, digitalOnly}}}
		err := setTone(context.Background(), r.client(), "4", wrong)
		if err == nil || !strings.Contains(err.Error(), `instead of "Input P25 NAC"`) {
			t.Fatalf("it reported %v, wanted the wrong screen", err)
		}
		if r.sent["MSV,,293"] != 0 {
			t.Error("it typed the code anyway")
		}
	})
}

// Test_showing covers reading the screen the scanner is on.
//
// Coverage: 100% (4 test cases covering every branch)
//
// Test cases:
//   - Shown: the screen asked for is returned
//   - AnyTitle: leaving the title out takes whatever is showing
//   - Unsettled: a scanner that stops answering is reported
//   - Unread: a screen that cannot be read is reported
func Test_showing(t *testing.T) {
	ctx := context.Background()

	// Verify the screen is returned, whether or not its title was named
	for name, title := range map[string]string{"Shown": dcs, "AnyTitle": ""} {
		t.Run(name, func(t *testing.T) {
			r := newToneRadio(toneAll)
			r.screen = dcs
			if info, err := showing(ctx, r.client(), title); err != nil || info.Title != dcs {
				t.Fatalf("it gave %q and %v", info.Title, err)
			}
		})
	}

	// Verify a failure of either reading of the screen is passed back
	for name, reading := range map[string]int{"Unsettled": 1, "Unread": 2} {
		t.Run(name, func(t *testing.T) {
			r := newToneRadio(toneAll)
			r.screen = dcs
			r.fails["MSI"] = reading
			if _, err := showing(ctx, r.client(), dcs); !errors.Is(err, errPort) {
				t.Fatalf("it reported %v, wanted the failed reading", err)
			}
		})
	}
}

// Test_shownTone covers writing a channel's tone.
//
// Coverage: 100% (1 test case covering its only path)
//
// Test cases:
//   - Marked: a locked out tone is written as one
func Test_shownTone(t *testing.T) {
	// Verify the mark is carried over from what the scanner reported
	t.Run("Marked", func(t *testing.T) {
		if got := shownTone(catalog.Channel{Tone: "DCS 023", ToneLockedOut: true}); got != "DCS 023 (locked out)" {
			t.Errorf("it gave %q", got)
		}
	})
}

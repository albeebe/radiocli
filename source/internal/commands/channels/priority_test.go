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
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// errPort is what a broken exchange reports in these tests.
var errPort = errors.New("the port closed")

// priorityRows is the two rows of the priority screen, with the indexes an
// SDS150 gives them.
const priorityRows = `<MenuItem Name="On" Index="0"/><MenuItem Name="Off" Index="1"/>`

// priorityRadio answers as a scanner holding one department with one channel in
// it, whose menu leads to the priority screen.
type priorityRadio struct {
	value string         // The setting the channel holds
	entry string         // The row highlighted on the channel's menu
	title string         // The heading of the screen that row opens
	rows  string         // The rows of that screen
	stuck bool           // Whether a setting is accepted and then ignored
	fails map[string]int // Which time a command is sent that it fails, counting from one

	screen string         // The screen showing: "", "channel" or "priority"
	sent   map[string]int // How many times each command has been sent
}

// newPriorityRadio returns a radio whose channel holds the setting given, and
// whose screens are the ones an SDS150 shows.
func newPriorityRadio(value string) *priorityRadio {
	return &priorityRadio{value: value, entry: setPriority, title: setPriority, rows: priorityRows,
		fails: map[string]int{}, sent: map[string]int{}}
}

// client returns a scanner that this radio answers for.
func (r *priorityRadio) client() *device.Scanner {
	return device.New(fakeConn{reply: r.reply})
}

// reply answers one command the way the scanner would.
func (r *priorityRadio) reply(command string) (string, error) {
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
		return `<GLT><CFREQ Name="DISPATCH" Index="4" Freq="153.980" Avoid="Off"/></GLT>`, nil
	case "GSI":
		return `<ScannerInfo Mode="Scan Mode" V_Screen="scan"/>`, nil
	case "STS":
		return "0," + r.entry + ",****************", nil
	case "MSI":
		switch r.screen {
		case "channel":
			return `<MSI Name="DISPATCH" MenuType="TypeSelect"/>`, nil
		case "priority":
			return fmt.Sprintf(`<MSI Name="%s" MenuType="TypeSelect" Value="%s">%s</MSI>`,
				r.title, r.value, r.rows), nil
		}
		return `<MSI MenuType="TypeError"/>`, nil
	case "MNU,SCAN_CHANNEL,4":
		r.screen = "channel"
	case "KEY,E,P":
		r.screen = "priority"
	case "KEY,L,P":
		r.screen = ""
	case "MSV,,0", "MSV,,1":
		if !r.stuck {
			r.value = map[string]string{"MSV,,0": priorityOn, "MSV,,1": priorityOff}[command]
		}
		r.screen = "channel"
	}
	return "", nil
}

// Test_newPriority covers the priority subcommand and the closure it hands
// cobra.
//
// Coverage: 100% (4 test cases covering every path of the closure)
//
// Test cases:
//   - Wiring: the subcommand is named and takes two or three arguments
//   - Reads: leaving the setting off reports it and changes nothing
//   - Sets: giving a setting changes it
//   - BadSetting: a setting that is neither on nor off never reaches the scanner
func Test_newPriority(t *testing.T) {
	// run executes the subcommand against a radio and returns what it printed
	run := func(r *priorityRadio, args ...string) (string, error) {
		app, out, _ := quiet()
		app.SetDevice(r.client())

		cmd := newPriority(app)
		cmd.SetArgs(args)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := cmd.ExecuteContext(context.Background())
		return out.String(), err
	}

	// Verify the subcommand is named and refuses too few and too many arguments
	t.Run("Wiring", func(t *testing.T) {
		cmd := newPriority(appcontext.New())

		if cmd.Name() != "priority" {
			t.Errorf("the subcommand is %q, wanted %q", cmd.Name(), "priority")
		}
		for count, allowed := range map[int]bool{1: false, 2: true, 3: true, 4: false} {
			if err := cmd.Args(cmd, make([]string, count)); (err == nil) != allowed {
				t.Errorf("with %d arguments it reported %v, wanted allowed to be %t", count, err, allowed)
			}
		}
	})

	// Verify two arguments report the setting without writing anything
	t.Run("Reads", func(t *testing.T) {
		r := newPriorityRadio(priorityOn)
		out, err := run(r, "CASS FIRE", "DISPATCH")
		if err != nil {
			t.Fatalf("running the subcommand: %v", err)
		}
		if out != "priority: on\n" {
			t.Errorf("it wrote %q", out)
		}
		if r.sent["MSV,,0"]+r.sent["MSV,,1"] != 0 {
			t.Error("reading the setting wrote to the scanner")
		}
	})

	// Verify the third argument changes it, in whatever case it is typed
	t.Run("Sets", func(t *testing.T) {
		r := newPriorityRadio(priorityOff)
		out, err := run(r, "CASS FIRE", "DISPATCH", "ON")
		if err != nil {
			t.Fatalf("running the subcommand: %v", err)
		}
		if out != "priority: on\n" || r.value != priorityOn {
			t.Errorf("it wrote %q and left the channel %q", out, r.value)
		}
	})

	// Verify a typo is refused before the scanner is asked anything
	t.Run("BadSetting", func(t *testing.T) {
		r := newPriorityRadio(priorityOff)
		if _, err := run(r, "CASS FIRE", "DISPATCH", "maybe"); err == nil ||
			!strings.Contains(err.Error(), "want on or off") {
			t.Fatalf("it reported %v, wanted the setting refused", err)
		}
		if len(r.sent) != 0 {
			t.Errorf("the scanner was sent %v", r.sent)
		}
	})
}

// Test_choosePriority covers picking a row of the priority screen and reading
// it back.
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - Chosen: the row is chosen by the index the screen gives it
//   - NoRow: a screen without the row is left alone
//   - Refused: a scanner that will not take the index is reported
//   - Unread: a screen that cannot be read back is reported
//   - Ignored: a change the scanner accepts and drops is reported
func Test_choosePriority(t *testing.T) {
	// choose runs the function from the priority screen, where it starts
	choose := func(t *testing.T, r *priorityRadio, want string) error {
		t.Helper()
		r.screen = "priority"
		client := r.client()
		info, err := client.MenuInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the screen: %v", err)
		}
		return choosePriority(context.Background(), client, info, want)
	}

	// Verify the index comes from the screen and not from the row's position
	t.Run("Chosen", func(t *testing.T) {
		r := newPriorityRadio(priorityOn)
		r.rows = `<MenuItem Name="Off" Index="1"/><MenuItem Name="On" Index="0"/>`
		if err := choose(t, r, priorityOff); err != nil {
			t.Fatalf("choosing Off: %v", err)
		}
		if r.value != priorityOff {
			t.Errorf("the channel holds %q, wanted %q", r.value, priorityOff)
		}
	})

	// Verify nothing is written when the row is not there
	t.Run("NoRow", func(t *testing.T) {
		r := newPriorityRadio(priorityOff)
		r.rows = `<MenuItem Name="Off" Index="1"/>`
		if err := choose(t, r, priorityOn); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
			t.Fatalf("it reported %v, wanted the missing row", err)
		}
		if r.sent["MSV,,0"]+r.sent["MSV,,1"] != 0 {
			t.Error("it wrote to the scanner anyway")
		}
	})

	// Verify a refused write is reported
	t.Run("Refused", func(t *testing.T) {
		r := newPriorityRadio(priorityOff)
		r.fails["MSV,,0"] = 1
		if err := choose(t, r, priorityOn); !errors.Is(err, errPort) {
			t.Fatalf("it reported %v, wanted the failed write", err)
		}
	})

	// Verify a failed read back is reported rather than taken as success
	t.Run("Unread", func(t *testing.T) {
		r := newPriorityRadio(priorityOff)
		r.fails["KEY,E,P"] = 1
		if err := choose(t, r, priorityOn); !errors.Is(err, errPort) ||
			!strings.Contains(err.Error(), "reading the priority back") {
			t.Fatalf("it reported %v, wanted the failed read back", err)
		}
	})

	// Verify a change that did not take is not reported as one
	t.Run("Ignored", func(t *testing.T) {
		r := newPriorityRadio(priorityOff)
		r.stuck = true
		if err := choose(t, r, priorityOn); err == nil || !strings.Contains(err.Error(), "still reports") {
			t.Fatalf("it reported %v, wanted the change that did not take", err)
		}
	})
}

// Test_parsePriority covers reading the setting off the command line.
//
// Coverage: 100% (2 test cases covering every branch)
//
// Test cases:
//   - Settings: on and off are read in any case
//   - Refused: anything else is refused
func Test_parsePriority(t *testing.T) {
	// Verify both settings come back as the scanner spells them
	t.Run("Settings", func(t *testing.T) {
		for arg, want := range map[string]string{"on": priorityOn, "ON": priorityOn,
			"off": priorityOff, "Off": priorityOff} {
			if got, err := parsePriority(arg); err != nil || got != want {
				t.Errorf("%q gave %q and %v, wanted %q", arg, got, err, want)
			}
		}
	})

	// Verify nothing else is guessed at
	t.Run("Refused", func(t *testing.T) {
		for _, arg := range []string{"", "yes", "1"} {
			if _, err := parsePriority(arg); err == nil {
				t.Errorf("%q was accepted", arg)
			}
		}
	})
}

// Test_priority covers reading and changing one channel's setting.
//
// Coverage: 100% (6 test cases covering every branch)
//
// Test cases:
//   - Reads: the setting the channel holds is returned
//   - Sets: a new setting is written and returned
//   - AlreadySet: a channel already set as asked is not written to
//   - NotOpened: a channel whose menu will not open is reported
//   - Unread: a priority screen that cannot be opened is reported
//   - NotTaken: a change that does not take is reported
func Test_priority(t *testing.T) {
	ctx := context.Background()

	// Verify both settings are read
	t.Run("Reads", func(t *testing.T) {
		for value, want := range map[string]bool{priorityOn: true, priorityOff: false} {
			if got, err := priority(ctx, newPriorityRadio(value).client(), "4", ""); err != nil || got != want {
				t.Errorf("a channel set to %q gave %t and %v", value, got, err)
			}
		}
	})

	// Verify both settings are written
	t.Run("Sets", func(t *testing.T) {
		for from, to := range map[string]string{priorityOn: priorityOff, priorityOff: priorityOn} {
			r := newPriorityRadio(from)
			got, err := priority(ctx, r.client(), "4", to)
			if err != nil || got != (to == priorityOn) || r.value != to {
				t.Errorf("changing %q to %q gave %t and %v, and left it %q", from, to, got, err, r.value)
			}
		}
	})

	// Verify a channel that needs no change is not written to
	t.Run("AlreadySet", func(t *testing.T) {
		r := newPriorityRadio(priorityOn)
		if got, err := priority(ctx, r.client(), "4", priorityOn); err != nil || !got {
			t.Fatalf("it gave %t and %v", got, err)
		}
		if r.sent["MSV,,0"]+r.sent["MSV,,1"] != 0 {
			t.Error("it wrote to the scanner")
		}
	})

	// Verify each failure on the way is passed back
	for name, command := range map[string]string{"NotOpened": "MNU,SCAN_CHANNEL,4",
		"Unread": "KEY,E,P", "NotTaken": "MSV,,0"} {
		t.Run(name, func(t *testing.T) {
			r := newPriorityRadio(priorityOff)
			r.fails[command] = 1
			if _, err := priority(ctx, r.client(), "4", priorityOn); !errors.Is(err, errPort) {
				t.Fatalf("it reported %v, wanted the failure of %s", err, command)
			}
		})
	}
}

// Test_runPriority covers the subcommand from the names it is given to what it
// prints.
//
// Coverage: 100% (8 test cases covering every branch)
//
// Test cases:
//   - Text: both settings are printed as a line
//   - JSON: the channel is reported as an object
//   - NoDevice: a run with no scanner named is refused
//   - NoDepartment: an unknown department is refused without opening a menu
//   - NoChannel: an unknown channel is refused without opening a menu
//   - Failed: a failure part way still takes the scanner out of the menus
//   - Stuck: a scanner that cannot be taken out of the menus is reported
//   - BadPipe: output that cannot be written is reported
func Test_runPriority(t *testing.T) {
	ctx := context.Background()

	// Verify the line printed for each setting
	t.Run("Text", func(t *testing.T) {
		for value, want := range map[string]string{priorityOn: "priority: on\n", priorityOff: "priority: off\n"} {
			app, out, _ := quiet()
			r := newPriorityRadio(value)
			app.SetDevice(r.client())
			if err := runPriority(ctx, app, "cass fire", "dispatch", ""); err != nil {
				t.Fatalf("running it: %v", err)
			}
			if out.String() != want {
				t.Errorf("it wrote %q, wanted %q", out.String(), want)
			}
			if r.screen != "" {
				t.Errorf("the scanner was left on the %s screen", r.screen)
			}
		}
	})

	// Verify the object carries the scanner's own names rather than the typed ones
	t.Run("JSON", func(t *testing.T) {
		app, out, _ := quiet()
		app.Config.Output = appcontext.OutputJSON
		app.SetDevice(newPriorityRadio(priorityOff).client())
		if err := runPriority(ctx, app, "cass fire", "dispatch", priorityOn); err != nil {
			t.Fatalf("running it: %v", err)
		}

		var got priorityReport
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("reading what it wrote: %v", err)
		}
		if want := (priorityReport{Name: "DISPATCH", Index: "4", In: "CASS FIRE", Priority: true}); got != want {
			t.Errorf("it reported %+v, wanted %+v", got, want)
		}
	})

	// Verify a run with nothing to talk to is refused
	t.Run("NoDevice", func(t *testing.T) {
		app, _, _ := quiet()
		if err := runPriority(ctx, app, "CASS FIRE", "DISPATCH", ""); !errors.Is(err, appcontext.ErrNoDevice) {
			t.Fatalf("it reported %v, wanted a missing device", err)
		}
	})

	// Verify a name the scanner does not have never opens a menu
	for name, args := range map[string][2]string{"NoDepartment": {"NOPE", "DISPATCH"},
		"NoChannel": {"CASS FIRE", "NOPE"}} {
		t.Run(name, func(t *testing.T) {
			app, _, _ := quiet()
			r := newPriorityRadio(priorityOff)
			app.SetDevice(r.client())
			if err := runPriority(ctx, app, args[0], args[1], priorityOn); err == nil ||
				!strings.Contains(err.Error(), `"NOPE"`) {
				t.Fatalf("it reported %v, wanted the name refused", err)
			}
			if r.sent["MNU,SCAN_CHANNEL,4"] != 0 {
				t.Error("it opened the channel's menu")
			}
		})
	}

	// Verify the first failure is the one reported, with the menus left
	t.Run("Failed", func(t *testing.T) {
		app, out, _ := quiet()
		r := newPriorityRadio(priorityOff)
		r.fails["MSV,,0"] = 1
		app.SetDevice(r.client())
		if err := runPriority(ctx, app, "CASS FIRE", "DISPATCH", priorityOn); !errors.Is(err, errPort) {
			t.Fatalf("it reported %v, wanted the failed write", err)
		}
		if r.screen != "" || out.Len() != 0 {
			t.Errorf("the scanner was left on %q and it wrote %q", r.screen, out.String())
		}
	})

	// Verify a scanner left in the menus is not reported as a success
	t.Run("Stuck", func(t *testing.T) {
		app, _, _ := quiet()
		r := newPriorityRadio(priorityOff)
		r.fails["KEY,L,P"] = 1
		app.SetDevice(r.client())
		if err := runPriority(ctx, app, "CASS FIRE", "DISPATCH", ""); !errors.Is(err, errPort) {
			t.Fatalf("it reported %v, wanted the menus it could not leave", err)
		}
	})

	// Verify a closed pipe is reported
	t.Run("BadPipe", func(t *testing.T) {
		app, _, _ := quiet()
		app.Config.Output = appcontext.OutputJSON
		app.Stdout = failWriter{}
		app.SetDevice(newPriorityRadio(priorityOff).client())
		if err := runPriority(ctx, app, "CASS FIRE", "DISPATCH", ""); err == nil {
			t.Fatal("it reported success with nowhere to write")
		}
	})
}

// Test_showPriority covers opening the priority screen and reading it.
//
// Coverage: 100% (6 test cases covering every branch)
//
// Test cases:
//   - Shown: the screen is returned with its setting
//   - NoEntry: a channel's menu without the entry is reported
//   - Unsettled: a scanner that stops answering is reported
//   - Unread: a screen that cannot be read is reported
//   - OtherScreen: a screen that is not the priority one is refused
//   - NoSetting: a screen that names no setting is refused rather than read as off
func Test_showPriority(t *testing.T) {
	// show runs the function from the channel's menu, where it starts
	show := func(r *priorityRadio) (device.MenuInfo, error) {
		r.screen = "channel"
		return showPriority(context.Background(), r.client())
	}

	// Verify the setting is returned without the space around it
	t.Run("Shown", func(t *testing.T) {
		info, err := show(newPriorityRadio(" On "))
		if err != nil || info.Value != priorityOn {
			t.Fatalf("it gave %q and %v", info.Value, err)
		}
	})

	// Verify a menu without the entry is reported by the entry's name
	t.Run("NoEntry", func(t *testing.T) {
		r := newPriorityRadio(priorityOn)
		r.entry = "Edit Name"
		if _, err := show(r); err == nil || !strings.Contains(err.Error(), `looking for "Set Priority"`) {
			t.Fatalf("it reported %v, wanted the missing entry", err)
		}
	})

	// Verify a failure of either reading of the screen is passed back
	for name, reading := range map[string]int{"Unsettled": 1, "Unread": 2} {
		t.Run(name, func(t *testing.T) {
			r := newPriorityRadio(priorityOn)
			r.fails["MSI"] = reading
			if _, err := show(r); !errors.Is(err, errPort) {
				t.Fatalf("it reported %v, wanted the failed reading", err)
			}
		})
	}

	// Verify another screen is not mistaken for this one
	t.Run("OtherScreen", func(t *testing.T) {
		r := newPriorityRadio(priorityOn)
		r.title = "Set Alert"
		if _, err := show(r); err == nil || !strings.Contains(err.Error(), `opened "Set Alert"`) {
			t.Fatalf("it reported %v, wanted the wrong screen", err)
		}
	})

	// Verify a missing setting is an error rather than off
	t.Run("NoSetting", func(t *testing.T) {
		if _, err := show(newPriorityRadio("")); err == nil || !strings.Contains(err.Error(), "did not say") {
			t.Fatalf("it reported %v, wanted the missing setting", err)
		}
	})
}

// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// errGone is the failure the fake scanner gives when a test asks for one.
var errGone = errors.New("the port is gone")

// fakeConn is a scanner connection that answers from the test rather than from a
// serial port.
type fakeConn struct {
	reply func(command string) (string, error)
}

// Info reports which scanner is on the other end, which no test here reads.
func (c fakeConn) Info() device.Info { return device.Info{} }

// Execute answers a plain command.
func (c fakeConn) Execute(ctx context.Context, command string) (string, error) {
	return c.reply(command)
}

// ExecuteXML answers a command that replies with a document.
func (c fakeConn) ExecuteXML(ctx context.Context, command string) (string, error) {
	return c.reply(command)
}

// Send writes a command without waiting for a reply, which no test here uses.
func (c fakeConn) Send(ctx context.Context, command string) error { return nil }

// Close releases the connection, which costs nothing here.
func (c fakeConn) Close() error { return nil }

// failWriter is an output that cannot be written to.
type failWriter struct{}

// Write fails.
func (failWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe closed") }

// thing is one entry in the fake scanner's memory.
type thing struct {
	kind, name, index string
	key               string // Its quick key, "None" when it has none
	in                *thing // What holds it
	monitored         bool   // Whether a list is being scanned
	empty             bool   // Whether it has nothing in it to scan
	startup           []int  // The startup keys a list is on
}

// address is the path to the thing's key, empty when there is no whole one.
func (th *thing) address() string {
	if th.key == "None" {
		return ""
	}
	if th.in == nil {
		return th.key
	}
	if above := th.in.address(); above != "" {
		return above + "." + th.key
	}
	return ""
}

// radio is a scanner that behaves as an SDS150 was measured to: it keeps quick key
// states, ignores a switch it cannot make, hides what is in a list it is not
// scanning, asks before sharing a key, and refuses its quick keys in a menu.
type radio struct {
	things  []*thing
	builtIn string          // Extra rows for the list of favorites lists
	off     map[string]bool // The addresses that are switched off
	search  [searchKeys]int // The row each search key is on

	page   string // The menu on screen, empty when it is scanning
	on     *thing // The entry the menu belongs to
	picked int    // The row chosen, while it asks about sharing a key
	target int    // The search key being set
	cursor int    // The row the knob is on

	stuck  bool                       // Whether changes are answered OK and ignored
	title  string                     // What an opened list's menu is called, when it is the wrong one
	screen string                     // What is on the screen after a key is chosen, when it never finishes
	sent   []string                   // Every command it was given
	fail   func(command string) error // Decides whether a command fails, when set
}

// newRadio returns a scanner with two lists being scanned and one that is not.
//
// GREENDALE is on key 5. It holds DURBIN on 1, with FIRE and POLICE sharing 2 and
// ROADS on no key; CASS on no key; and the trunked ARBOVALE on 3, with its
// department DISPATCH on 4 and its site TOWER on 6. GREEN BANK is on 7 and holds
// OBSERVATORY on 1. MARLINTON is on 9 and is not being scanned.
func newRadio() *radio {
	r := &radio{off: map[string]bool{}, search: [searchKeys]int{2, 3, 4}}
	add := func(kind, name, index, key string, in *thing) *thing {
		th := &thing{kind: kind, name: name, index: index, key: key, in: in, monitored: true}
		r.things = append(r.things, th)
		return th
	}
	list := add(kindList, "GREENDALE", "1", "5", nil)
	durbin := add(kindSystem, "DURBIN", "10", "1", list)
	add(kindDepartment, "FIRE", "11", "2", durbin)
	add(kindDepartment, "POLICE", "12", "2", durbin)
	add(kindDepartment, "ROADS", "13", "None", durbin)
	add(kindSystem, "CASS", "20", "None", list)
	trunk := add(kindSystem, "ARBOVALE", "30", "3", list)
	add(kindDepartment, "DISPATCH", "31", "4", trunk)
	add(kindSite, "TOWER", "32", "6", trunk)
	bank := add(kindList, "GREEN BANK", "2", "7", nil)
	add(kindSystem, "OBSERVATORY", "40", "1", bank)
	add(kindList, "MARLINTON", "3", "9", nil).monitored = false
	return r
}

// get returns one of the radio's entries.
func (r *radio) get(name string) *thing {
	for _, th := range r.things {
		if th.name == name {
			return th
		}
	}
	return nil
}

// reply answers one command the way the scanner would.
func (r *radio) reply(command string) (string, error) {
	r.sent = append(r.sent, command)
	if r.fail != nil {
		if err := r.fail(command); err != nil {
			return "", err
		}
	}

	f := strings.Split(command, ",")
	switch f[0] {
	case "FQK":
		return r.keys("", f[1:])
	case "SQK":
		return r.keys(f[1], f[2:])
	case "DQK":
		return r.keys(f[1]+"."+f[2], f[3:])
	case "GLT":
		return r.list(f[1:]), nil
	case "GSI":
		return `<ScannerInfo Mode="Scan Mode" V_Screen="scan"/>`, nil
	case "MNU":
		r.page, r.cursor = map[string]string{"TOP": "top", "SCAN_SYSTEM": kindSystem,
			"SCAN_DEPARTMENT": kindDepartment, "SCAN_SITE": kindSite}[f[1]], 0
		for _, th := range r.things {
			if th.kind != kindList && th.index == f[2] {
				r.on = th
			}
		}
	case "STS":
		return r.display(), nil
	case "MSI":
		return r.menu(), nil
	case "MSV":
		row, _ := strconv.Atoi(f[2])
		r.choose(row)
	case "KEY":
		switch f[1] {
		case ">":
			r.cursor = (r.cursor + 1) % max(1, len(r.rows()))
		case "E":
			r.enter()
		default:
			r.page = ""
		}
	}
	return "", nil
}

// present reports whether the scanner is using the key at an address.
func (r *radio) present(address string) bool {
	return slices.ContainsFunc(r.things, func(th *thing) bool {
		top := th
		for top.in != nil {
			top = top.in
		}
		return th.address() == address && top.monitored && !th.empty
	})
}

// keys answers a read or a write of the keys under an address.
func (r *radio) keys(group string, writes []string) (string, error) {
	if r.page != "" {
		return "", device.ErrRejected
	}
	var states []string
	for key := 0; key < device.QuickKeyCount; key++ {
		at := strings.TrimPrefix(group+"."+strconv.Itoa(key), ".")
		if len(writes) > 0 && writes[key] != "0" && r.present(at) && !r.stuck {
			r.off[at] = writes[key] == "1"
		}
		switch {
		case !r.present(at):
			states = append(states, "0")
		case r.off[at]:
			states = append(states, "1")
		default:
			states = append(states, "2")
		}
	}
	if len(writes) > 0 {
		return "", nil
	}
	return strings.Join(states, ","), nil
}

// list answers a request for part of the scanner's memory.
func (r *radio) list(of []string) string {
	doc := ""
	if of[0] == "FL" {
		doc = r.builtIn
	}
	for _, th := range r.things {
		tag := map[string]string{kindList: "FL", kindSystem: "SYS", kindDepartment: "DEPT", kindSite: "SITE"}[th.kind]
		if tag != of[0] || th.in != nil && th.in.index != of[1] {
			continue
		}
		monitor := "Off"
		if th.monitored {
			monitor = "On"
		}
		doc += fmt.Sprintf(`<%s Name="%s" Index="%s" Monitor="%s" Q_Key="%s"/>`, tag, th.name, th.index, monitor, th.key)
	}
	return "<GLT>" + doc + "</GLT>"
}

// rows are the rows of the menu on screen.
func (r *radio) rows() []string {
	switch r.page {
	case "top":
		return []string{"Manage Favorites", searchForMenu}
	case "lists":
		rows := []string{"New Favorites List"}
		for _, th := range r.things {
			if th.kind == kindList {
				rows = append(rows, th.name)
			}
		}
		return rows
	case kindList:
		return []string{"Rename", setListKey, setStartupKeys}
	case kindSystem:
		return []string{"Rename", editSystemOption}
	case "options":
		return []string{setSystemKey}
	case kindDepartment:
		return []string{setDepartmentKey}
	case kindSite:
		return []string{setSiteKey}
	case "startup":
		return []string{"Key 0", "Key 1", "Key 2", "Key 3", "Key 4", "Key 5", "Key 6", "Key 7", "Key 8", "Key 9"}
	case "searching":
		return []string{setSearchKeys}
	case "search keys":
		return []string{"Search Key 1", "Search Key 2", "Search Key 3"}
	case "targets":
		return []string{".", "Custom 0", "Custom 1", "Custom 2", "Custom 3", "Custom 4", "Custom 5",
			"Custom 6", "Custom 7", "HAM Radio", "CB", "Tone Out", "Close Call", "Waterfall"}
	case "keys":
		rows := []string{nothingAssigned}
		for key := 0; key < device.QuickKeyCount; key++ {
			rows = append(rows, strconv.Itoa(key))
		}
		return rows
	}
	return nil
}

// display renders the screen, with the row the knob is on highlighted.
func (r *radio) display() string {
	switch r.page {
	case "in use":
		return "00,Quick Key In Use.,,Select Another.,"
	case "shared":
		return "00,Quick Key Exists,,Accept? (Y/N),"
	case "busy":
		return "0," + r.screen + ",****************"
	case "":
		return "0,Scanning,****************"
	}
	return "0," + r.rows()[r.cursor] + ",****************"
}

// menu renders the menu the scanner says it is on.
func (r *radio) menu() string {
	if r.page == "" {
		return `<MSI MenuType="TypeError"/>`
	}
	title, value := r.page, ""
	if r.page == kindList {
		title = r.on.name
		if r.title != "" {
			title = r.title
		}
	}
	items := ""
	for i, row := range r.rows() {
		state := ""
		if r.page == "startup" {
			state = startupKeyOff
			if slices.Contains(r.on.startup, i) {
				state = startupKeyOn
			}
		}
		items += fmt.Sprintf(`<MenuItem Name="%s" Index="%d" Value="%s"/>`, row, i, state)
	}
	if r.page == "targets" {
		value = r.rows()[r.search[r.target]]
	}
	return fmt.Sprintf(`<MSI Name="%s" MenuType="TypeSelect" Value="%s">%s</MSI>`, title, value, items)
}

// enter presses the row the knob is on, or answers the question on screen.
func (r *radio) enter() {
	if r.page == "shared" {
		r.assign(r.picked)
		return
	}
	row := r.rows()[r.cursor]
	was := r.cursor
	r.cursor = 0
	switch {
	case row == "Manage Favorites":
		r.page = "lists"
	case row == searchForMenu:
		r.page = "searching"
	case row == setSearchKeys:
		r.page = "search keys"
	case r.page == "search keys":
		r.page, r.target = "targets", was
	case row == editSystemOption:
		r.page = "options"
	case row == setStartupKeys:
		r.page = "startup"
	case r.page == "lists":
		r.page, r.on = kindList, r.get(row)
	case strings.HasSuffix(row, "Quick Key"):
		r.page = "keys"
	}
}

// choose picks a row by its number.
func (r *radio) choose(row int) {
	switch r.page {
	case "targets":
		if !r.stuck {
			r.search[r.target] = row
		}
		r.page, r.cursor = "search keys", r.target
	case "startup":
		if r.stuck {
			return
		}
		if at := slices.Index(r.on.startup, row); at >= 0 {
			r.on.startup = slices.Delete(r.on.startup, at, at+1)
		} else {
			r.on.startup = append(r.on.startup, row)
		}
	case "keys":
		if r.screen != "" {
			r.page = "busy"
			return
		}
		for _, th := range r.things {
			if row == 0 || th == r.on || th.in != r.on.in || th.key != strconv.Itoa(row-1) {
				continue
			}
			if th.kind == kindList {
				r.page = "in use"
				return
			}
			if th.kind == r.on.kind {
				r.page, r.picked = "shared", row
				return
			}
		}
		r.assign(row)
	}
}

// assign puts the open entry on the key in a row, which switches that key on, and
// goes back to the menu it was chosen from.
func (r *radio) assign(row int) {
	if !r.stuck {
		r.on.key = "None"
		if row > 0 {
			r.on.key = strconv.Itoa(row - 1)
			r.off[r.on.address()] = false
		}
	}
	r.page, r.cursor = r.on.kind, 0
	switch r.on.kind {
	case kindSystem:
		r.page = "options"
	case kindList:
		r.cursor = 1
	}
}

// wrote lists the writes of quick key states the radio was sent, each as the
// address switched and what to.
func (r *radio) wrote() []string {
	var out []string
	for _, command := range r.sent {
		f := strings.Split(command, ",")
		if len(f) <= device.QuickKeyCount {
			continue
		}
		for key, state := range f[len(f)-device.QuickKeyCount:] {
			if state != "0" {
				at := append(slices.Clone(f[1:len(f)-device.QuickKeyCount]), strconv.Itoa(key))
				out = append(out, strings.Join(at, ".")+"="+state)
			}
		}
	}
	return out
}

// scanner returns a scanner answering as r does, with each reply passed through edit
// on its way.
func scanner(r *radio, edit func(string) string) *device.Scanner {
	return device.New(fakeConn{reply: func(command string) (string, error) {
		reply, err := r.reply(command)
		return edit(reply), err
	}})
}

// newApp builds an App writing to buffers of the test's own, with r for a scanner
// and a config file in a folder that is thrown away.
func newApp(t *testing.T, r *radio) (*appcontext.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	app := appcontext.New()
	out, errs := &bytes.Buffer{}, &bytes.Buffer{}
	app.Stdout, app.Stderr = out, errs
	app.Config.Path = filepath.Join(t.TempDir(), "radiocli", "config.json")
	app.FindDevices = nil
	if r != nil {
		app.SetDevice(device.New(fakeConn{reply: r.reply}))
	}
	return app, out, errs
}

// fast shortens every wait in this package, for the length of one test.
func fast(t *testing.T) {
	t.Helper()
	a, b, c, d := checkPolls, checkGap, savePolls, saveGap
	t.Cleanup(func() { checkPolls, checkGap, savePolls, saveGap = a, b, c, d })
	checkPolls, checkGap, savePolls, saveGap = 2, time.Millisecond, 3, time.Millisecond
}

// do runs the command as it would be typed, and returns what it wrote to each
// stream.
func do(t *testing.T, app *appcontext.App, args ...string) (string, string, error) {
	t.Helper()
	out, errs := app.Stdout.(*bytes.Buffer), app.Stderr.(*bytes.Buffer)
	out.Reset()
	errs.Reset()
	cmd := New(app)
	cmd.SetArgs(args)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	err := cmd.ExecuteContext(context.Background())
	return out.String(), errs.String(), err
}

// must runs the command and fails the test if it does not work.
func must(t *testing.T, app *appcontext.App, args ...string) (string, string) {
	t.Helper()
	out, notes, err := do(t, app, args...)
	if err != nil {
		t.Fatalf("quick-keys %v: %v", args, err)
	}
	return out, notes
}

// refuses runs the command and fails the test unless it is refused in words that
// include want.
func refuses(t *testing.T, app *appcontext.App, want string, args ...string) {
	t.Helper()
	if _, _, err := do(t, app, args...); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("quick-keys %v reported %v, want it to say %q", args, err, want)
	}
}

// has fails the test unless text includes every one of wants.
func has(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("wrote %q, want %q in it", text, want)
		}
	}
}

// everyFailure runs the command once for each request it makes, with that request
// failing, and expects the failure to be reported each time.
//
// prepare is given each fresh scanner before its run. A request whose failure may
// be absorbed is allowed only when the command still does everything it was asked,
// which ok decides.
func everyFailure(t *testing.T, prepare func(*radio), ok func(*radio) bool, args ...string) {
	t.Helper()
	clean := newRadio()
	prepare(clean)
	app, _, _ := newApp(t, clean)
	must(t, app, args...)

	for n := 1; n <= len(clean.sent); n++ {
		r := newRadio()
		prepare(r)
		count, failed := 0, ""
		r.fail = func(command string) error {
			if count++; count == n {
				failed = command
				return errGone
			}
			return nil
		}
		app, _, _ := newApp(t, r)
		if _, _, err := do(t, app, args...); err == nil && !ok(r) {
			t.Errorf("quick-keys %v did not work and said nothing, with request %d, %.20q, failing", args, n, failed)
		} else if err != nil && !errors.Is(err, errGone) {
			t.Errorf("quick-keys %v reported %q with request %d, %.20q, failing, want the cause in it", args, err, n, failed)
		}
	}
}

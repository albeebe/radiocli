// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/12/2026

package device

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// answeringXML returns a scanner whose XML commands answer with doc.
//
// Parameters:
//   - doc: the document the scanner reports
//
// Returns:
//   - a Scanner answering every XML command with doc
func answeringXML(doc string) *Scanner {
	return New(&stubConn{execXML: func(string) (string, error) { return doc, nil }})
}

// TestCloseMenu tests the CloseMenu method with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Success: the leave command is sent
//   - Error: a refusal is reported
func TestCloseMenu(t *testing.T) {
	// Verify that the command that returns to the previous mode is sent.
	t.Run("Success", func(t *testing.T) {
		c := &stubConn{}
		if err := New(c).CloseMenu(context.Background()); err != nil {
			t.Fatalf("closing the menu: %v", err)
		}
		if c.last() != "MSB,,RETURN_PREVOUS_MODE" {
			t.Errorf("sent %q, want MSB,,RETURN_PREVOUS_MODE", c.last())
		}
	})

	// Verify that a refusal is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{exec: func(string) (string, error) { return "", ErrRejected }}
		if err := New(c).CloseMenu(context.Background()); !errors.Is(err, ErrRejected) {
			t.Fatalf("got %v, want ErrRejected", err)
		}
	})
}

// TestHolding tests the Holding method with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Held: every mode named for holding reports itself held
//   - Moving: a mode that is working through a list does not
func TestHolding(t *testing.T) {
	// Verify that matching the suffix catches every hold the scanner names.
	t.Run("Held", func(t *testing.T) {
		for _, mode := range []string{"Scan Hold", "Trunk Scan Hold", "Custom Search Hold", " WX Hold "} {
			if !(ScannerInfo{Mode: mode}).Holding() {
				t.Errorf("mode %q does not report itself holding", mode)
			}
		}
	})

	// Verify that a scanner working through a list is not holding.
	t.Run("Moving", func(t *testing.T) {
		for _, mode := range []string{"Scan Mode", "Trunk Scan", "WX Scan", ""} {
			if (ScannerInfo{Mode: mode}).Holding() {
				t.Errorf("mode %q reports itself holding", mode)
			}
		}
	})
}

// TestList tests the List method with 100% coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - NoIndexes: a list that needs no index is asked for by keyword alone
//   - WithIndexes: the indexes are appended in the order they were given
//   - Error: a failed exchange is reported
func TestList(t *testing.T) {
	// Verify that a list needing no index carries none.
	t.Run("NoIndexes", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) { return "<GLT/>", nil }}
		if _, err := New(c).List(context.Background(), ListFavorites); err != nil {
			t.Fatalf("listing: %v", err)
		}
		if c.last() != "GLT,FL" {
			t.Errorf("sent %q, want GLT,FL", c.last())
		}
	})

	// Verify that the indexes are appended in order.
	t.Run("WithIndexes", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) { return "<GLT/>", nil }}
		if _, err := New(c).List(context.Background(), ListDepartments, "12"); err != nil {
			t.Fatalf("listing: %v", err)
		}
		if c.last() != "GLT,DEPT,12" {
			t.Errorf("sent %q, want GLT,DEPT,12", c.last())
		}
	})

	// Verify that a failed exchange is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) { return "", errors.New("the port is gone") }}
		if _, err := New(c).List(context.Background(), ListFavorites); err == nil {
			t.Fatal("a failed exchange reported nothing")
		}
	})
}

// TestMenuBack tests the MenuBack method with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Success: the bare back command is sent, which climbs one level
//   - Error: a refusal is reported
func TestMenuBack(t *testing.T) {
	// Verify that the bare form is sent, since that is the one that climbs.
	t.Run("Success", func(t *testing.T) {
		c := &stubConn{}
		if err := New(c).MenuBack(context.Background()); err != nil {
			t.Fatalf("going back: %v", err)
		}
		if c.last() != "MSB,," {
			t.Errorf("sent %q, want MSB,,", c.last())
		}
	})

	// Verify that a refusal is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{exec: func(string) (string, error) { return "", ErrRejected }}
		if err := New(c).MenuBack(context.Background()); !errors.Is(err, ErrRejected) {
			t.Fatalf("got %v, want ErrRejected", err)
		}
	})
}

// TestMenuInfo tests the MenuInfo method with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Success: the menu, its items and its input screen are read
//   - Error: a failed exchange is reported
//   - ParseError: a document that is not XML is reported
//   - NotInMenu: the scanner's own no menu answer becomes ErrNotInMenu
func TestMenuInfo(t *testing.T) {
	// Verify that the menu and everything in it is read, document kept.
	t.Run("Success", func(t *testing.T) {
		const doc = `<MenuInfo Name="Settings" Index="SETTINGS" MenuType="TypeSelect" Value="On" Selected="1">` +
			`<MenuItem Name="Set Clock" Index="CLOCK"/>` +
			`<MenuItem Name="Set Backlight" Index="BACKLIGHT"/>` +
			`<MenuInput MaxLength="16" EnableKeys="ABC"/>` +
			`</MenuInfo>`

		c := &stubConn{execXML: func(string) (string, error) { return doc, nil }}
		info, err := New(c).MenuInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the menu: %v", err)
		}
		if c.last() != "MSI" {
			t.Errorf("sent %q, want MSI", c.last())
		}
		if info.Title != "Settings" || info.Index != "SETTINGS" || info.Value != "On" || info.Selected != "1" {
			t.Errorf("got %+v, want the menu's own heading and value", info)
		}
		if len(info.Items) != 2 || info.Items[1].Name != "Set Backlight" {
			t.Fatalf("got %+v, want both entries", info.Items)
		}
		if info.Input.MaxLength != 16 || info.Input.EnableKeys != "ABC" {
			t.Errorf("got %+v, want the entry screen described", info.Input)
		}
		if info.XML != doc {
			t.Error("the document the menu was parsed from was not kept")
		}
	})

	// Verify that a failed exchange is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) { return "", errors.New("the port is gone") }}
		if _, err := New(c).MenuInfo(context.Background()); err == nil {
			t.Fatal("a failed exchange reported nothing")
		}
	})

	// Verify that a document that will not parse is reported.
	t.Run("ParseError", func(t *testing.T) {
		_, err := answeringXML("<MenuInfo").MenuInfo(context.Background())
		if err == nil || !strings.Contains(err.Error(), `parsing the response to "MSI"`) {
			t.Fatalf("got %v, want a parsing complaint", err)
		}
	})

	// Verify that the scanner's own no menu answer is a normal answer.
	t.Run("NotInMenu", func(t *testing.T) {
		_, err := answeringXML(`<MenuInfo MenuType="TypeError"/>`).MenuInfo(context.Background())
		if !errors.Is(err, ErrNotInMenu) {
			t.Fatalf("got %v, want ErrNotInMenu", err)
		}
	})
}

// TestOpenMenu tests the OpenMenu method with 100% coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - NoIndex: a menu needing no index still carries the empty field
//   - WithIndex: a menu opened on an entry carries that entry's index
//   - Error: a refusal is reported
func TestOpenMenu(t *testing.T) {
	// Verify that the empty index field is still sent.
	t.Run("NoIndex", func(t *testing.T) {
		c := &stubConn{}
		if err := New(c).OpenMenu(context.Background(), MenuTop, ""); err != nil {
			t.Fatalf("opening the menu: %v", err)
		}
		if c.last() != "MNU,TOP," {
			t.Errorf("sent %q, want MNU,TOP,", c.last())
		}
	})

	// Verify that an index goes out where the menu expects it.
	t.Run("WithIndex", func(t *testing.T) {
		c := &stubConn{}
		if err := New(c).OpenMenu(context.Background(), MenuSystem, "12"); err != nil {
			t.Fatalf("opening the menu: %v", err)
		}
		if c.last() != "MNU,SCAN_SYSTEM,12" {
			t.Errorf("sent %q, want MNU,SCAN_SYSTEM,12", c.last())
		}
	})

	// Verify that a refusal is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{exec: func(string) (string, error) { return "", ErrRejected }}
		if err := New(c).OpenMenu(context.Background(), MenuTop, ""); !errors.Is(err, ErrRejected) {
			t.Fatalf("got %v, want ErrRejected", err)
		}
	})
}

// TestScannerInfoCommand tests the ScannerInfo method with 100% coverage.
//
// Coverage: 100% (4 test cases covering all branches)
//
// Test cases:
//   - Success: the database position, the signal and the weather are read
//   - NoMenu: a document carrying no menu leaves the menu empty
//   - Error: a failed exchange is reported
//   - ParseError: a document that is not XML is reported
func TestScannerInfoCommand(t *testing.T) {
	// Verify that every part of the document lands where it belongs.
	t.Run("Success", func(t *testing.T) {
		const doc = `<ScannerInfo Mode="Scan Hold" V_Screen="scan">` +
			`<System Name="Green Bank" Index="1"/>` +
			`<Department Name="Fire" Index="2"/>` +
			`<Channel Name="Dispatch" Index="3"/>` +
			`<MenuSummary name="Top Menu" index="TOP"/>` +
			`<Property Rssi="-50" Sig="3" VOL="12" SQL="7" Mute="Unmute"/>` +
			`<SearchRange Lower="150.0000MHz" Upper="160.0000MHz" Mod="FM" Step="Auto"/>` +
			`<WxMode Mode="Weather Alert"/>` +
			`<WxChannel CH_No="7" Hold="Off" Freq=" 162.525000MHz" Mod="FM"/>` +
			`</ScannerInfo>`

		c := &stubConn{execXML: func(string) (string, error) { return doc, nil }}
		info, err := New(c).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if c.last() != "GSI" {
			t.Errorf("sent %q, want GSI", c.last())
		}
		if info.Mode != "Scan Hold" || info.Screen != "scan" {
			t.Errorf("got mode %q and screen %q, want the scan hold", info.Mode, info.Screen)
		}
		if info.System.Name != "Green Bank" || info.Department.Name != "Fire" || info.Channel.Name != "Dispatch" {
			t.Errorf("got %+v, want the database position", info)
		}
		if info.Menu.Name != "Top Menu" || info.Menu.Index != "TOP" {
			t.Errorf("got menu %+v, want the menu summary read", info.Menu)
		}
		if info.Property.RSSI != "-50" || info.Property.Mute != "Unmute" {
			t.Errorf("got %+v, want the signal and mute state", info.Property)
		}
		if info.SearchRange.Lower != "150.0000MHz" || info.SearchRange.Step != "Auto" {
			t.Errorf("got %+v, want the search range", info.SearchRange)
		}
		if info.Weather.Mode != "Weather Alert" || info.Weather.Channel.Number != "7" {
			t.Errorf("got %+v, want the two weather elements folded into one", info.Weather)
		}
		if info.Weather.Channel.Frequency != "162.525000MHz" {
			t.Errorf("got %q, want the scanner's leading space stripped", info.Weather.Channel.Frequency)
		}
		if info.XML != doc {
			t.Error("the document the info was parsed from was not kept")
		}
	})

	// Verify that a document carrying no menu leaves the menu empty rather than
	// failing.
	t.Run("NoMenu", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Scan Mode"/>`).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Menu != (Named{}) {
			t.Errorf("got menu %+v, want nothing", info.Menu)
		}
	})

	// Verify that a failed exchange is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) { return "", errors.New("the port is gone") }}
		if _, err := New(c).ScannerInfo(context.Background()); err == nil {
			t.Fatal("a failed exchange reported nothing")
		}
	})

	// Verify that a document that will not parse is reported.
	t.Run("ParseError", func(t *testing.T) {
		_, err := answeringXML("<ScannerInfo").ScannerInfo(context.Background())
		if err == nil || !strings.Contains(err.Error(), `parsing the response to "GSI"`) {
			t.Fatalf("got %v, want a parsing complaint", err)
		}
	})
}

// TestScannerInfoReadsAConventionalChannel tests the elements a conventional
// system reports while it is receiving, with 100% coverage of the tidying done
// to them.
//
// The document is a real one, read off an SDS150 on firmware 1.00.37 with the
// names changed. It is here in full because these attribute spellings were
// guessed wrongly once already: there is no Channel element on this firmware,
// the channel arrives as ConvFrequency, and an identifier the radio has not
// decoded is filled in with the words "TGID None" rather than being left out.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Receiving: the channel, the frequency and the mute state are read
//   - NoneMeansNone: the scanner's words for an absent identifier read as empty
func TestScannerInfoReadsAConventionalChannel(t *testing.T) {
	const doc = `<ScannerInfo Mode="Scan Mode" V_Screen="conventional_scan">` +
		`<MonitorList Name="Pocahontas County" Index="2" ListType="FL" Q_Key="0" N_Tag="None" DB_Counter="1"/>` +
		`<System Name="PUBLIC SAFETY" Index="10" Avoid="Off" SystemType="Conventional" Hold="Off"/>` +
		`<Department Name="POLICE DEPARTMENT" Index="13" Avoid="Off" Hold="Off"/>` +
		`<ConvFrequency Name="DISPATCH" Index="15" Avoid="Off" Freq=" 155.550000MHz" Mod="NFM"` +
		` Hold="Off" SvcType="Custom 1" P_Ch="Off" SAS="All" SAD="None" RecSlot="Slot None"` +
		` LVL="0" IFX="Off" TGID="TGID None" U_Id="UID None"/>` +
		`<Property F="Off" VOL="13" SQL="5" Sig="0" Att="Off" Rec="Off" KeyLock="Off"` +
		` P25Status="None" Mute="Unmute" Backlight="100" A_Led="Blue" Dir="Up" Rssi="-87"/>` +
		`</ScannerInfo>`

	// Verify that the hierarchy above the channel and the channel itself are
	// read, and that the frequency loses the space the scanner writes it with.
	t.Run("Receiving", func(t *testing.T) {
		info, err := answeringXML(doc).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}

		if info.List.Name != "Pocahontas County" || info.List.Type != "FL" {
			t.Errorf("got list %+v, want the favorites list", info.List)
		}
		if info.Frequency.Name != "DISPATCH" || info.Frequency.Modulation != "NFM" {
			t.Errorf("got %+v, want the conventional channel", info.Frequency)
		}
		if info.Frequency.Frequency != "155.550000MHz" {
			t.Errorf("got %q, want the scanner's leading space stripped", info.Frequency.Frequency)
		}
		if info.Property.Recording != "Off" {
			t.Errorf("got %q, want the scanner's own recorder reported", info.Property.Recording)
		}

		// The gate is open before the signal reading catches up, which is why
		// these two are asked separately.
		if !info.Property.Unmuted() {
			t.Error("the scanner is passing audio and Unmuted said otherwise")
		}
		if info.Property.Receiving() {
			t.Error("no bars are showing yet and Receiving said there were")
		}

		// A conventional system sends no Channel element at all, so anything
		// wanting the channel has to go through Tuned.
		if info.Channel.Name != "" {
			t.Errorf("got a channel %q, want none: this firmware sends no Channel element", info.Channel.Name)
		}
		name, value, unit := info.Tuned()
		if name != "DISPATCH" || value != "155.550000MHz" || unit != "" {
			t.Errorf("got %q, %q and %q, want the conventional channel", name, value, unit)
		}
	})

	// Verify that the words the scanner writes for an identifier it has not
	// decoded do not reach a caller as a value.
	t.Run("NoneMeansNone", func(t *testing.T) {
		info, err := answeringXML(doc).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Frequency.Talkgroup != "" || info.Frequency.UnitID != "" {
			t.Errorf("got talkgroup %q and unit %q, want both empty",
				info.Frequency.Talkgroup, info.Frequency.UnitID)
		}
	})
}

// TestPresent tests the present function with 100% coverage.
//
// Every input here is a form read off an SDS150 on firmware 1.00.37, except the
// active unit id, which no traffic came through to demonstrate while this was
// written and which follows the same rules as the talkgroup beside it.
//
// The trunked spellings are the reason this exists in its current shape. A
// version that stripped only the word "None" reported a talkgroup of
// "TGID: ---" for as long as a trunked scanner sat waiting, and passed the
// prefix through as part of the number when one finally arrived.
//
// Coverage: 100% (all branches)
func TestPresent(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"conventional with nothing decoded", "TGID None", ""},
		{"unit with nothing decoded", "UID None", ""},
		{"trunked and waiting", "TGID: ---", ""},
		{"trunked and receiving", "TGID:10003", "10003"},
		{"trunked with a space", "TGID: 10003", "10003"},
		{"a unit id", "UID:1234", "1234"},
		{"dashes on their own", "---", ""},
		{"nothing at all", "   ", ""},
		{"a bare value", "10003", "10003"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := present(c.in); got != c.want {
				t.Errorf("present(%q) is %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// TestTuned tests the Tuned method with 100% coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - Trunked: a talkgroup is preferred, since only one of the two is ever sent
//   - Conventional: a frequency is used when there is no talkgroup
//   - Neither: the Channel element is the last resort, and is normally empty
func TestTuned(t *testing.T) {
	t.Run("Trunked", func(t *testing.T) {
		info := ScannerInfo{Talkgroup: Talkgroup{Name: "Fireground", ID: "24944", UnitID: "32"}}
		name, value, unit := info.Tuned()
		if name != "Fireground" || value != "24944" || unit != "32" {
			t.Errorf("got %q, %q and %q, want the talkgroup", name, value, unit)
		}
	})

	t.Run("Conventional", func(t *testing.T) {
		info := ScannerInfo{Frequency: ConvFrequency{Name: "Dispatch", Frequency: "155.550000MHz"}}
		name, value, unit := info.Tuned()
		if name != "Dispatch" || value != "155.550000MHz" || unit != "" {
			t.Errorf("got %q, %q and %q, want the frequency", name, value, unit)
		}
	})

	t.Run("Neither", func(t *testing.T) {
		info := ScannerInfo{Channel: Named{Name: "Dispatch"}}
		name, value, unit := info.Tuned()
		if name != "Dispatch" || value != "" || unit != "" {
			t.Errorf("got %q, %q and %q, want the name alone", name, value, unit)
		}
	})
}

// TestDiscovering tests the Discovering method with 100% coverage.
//
// Coverage: 100% (2 test cases covering the only path)
//
// Test cases:
//   - Running: a reading taken during a run is recognised, and its details read
//   - Scanning: an ordinary scan is not taken for one
func TestDiscovering(t *testing.T) {
	// Verify a reading captured from an SDS150 in the middle of a run.
	t.Run("Running", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) {
			return `<ScannerInfo Mode="Scan Mode" V_Screen="discovery_conventional">` +
				`<ConventionalDiscovery Lower=" 150.000000MHz" Upper=" 160.000000MHz" Mod="FM" Step="Auto" ` +
				`Freq=" 154.355000MHz" IFX="Off" SAD="CTCSS 136.5Hz" RecSlot="" PastTime="00:00:59  0day(s)" ` +
				`HitCount="Hits:5" TGID="" U_Id=""/></ScannerInfo>`, nil
		}}
		info, err := New(c).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		want := Discovery{Lower: " 150.000000MHz", Upper: " 160.000000MHz", Frequency: " 154.355000MHz", Tone: "CTCSS 136.5Hz", Hits: "Hits:5"}
		if !info.Discovering() || info.Discovery != want {
			t.Errorf("expected a run with %+v, got %v with %+v", want, info.Discovering(), info.Discovery)
		}
	})

	// Verify an ordinary scan is not one.
	t.Run("Scanning", func(t *testing.T) {
		if (ScannerInfo{Mode: "Scan Mode", Screen: "conventional_scan"}).Discovering() {
			t.Error("an ordinary scan reports itself discovering")
		}
	})
}

// TestScannerInfo_Search tests that ScannerInfo reads the frequency a search is
// on.
//
// Coverage: not a path of its own; the element is checked as it was captured
// from an SDS150
//
// Test cases:
//   - Decoded: a frequency and a tone are read without their padding
//   - Nothing: no tone reads as empty rather than as the word None
func TestScannerInfo_Search(t *testing.T) {
	read := func(t *testing.T, tone string) SearchFrequency {
		t.Helper()
		c := &stubConn{execXML: func(string) (string, error) {
			return `<ScannerInfo Mode="Quick Search" V_Screen="quick_search">` +
				`<SrchFrequency Avoid="Off" Freq=" 464.450000MHz" Mod="NFM" Hold="Off" IFX="Off" ` +
				`SAD="` + tone + `" RecSlot="Slot None" TGID="TGID None" U_Id="UID None"/></ScannerInfo>`, nil
		}}
		info, err := New(c).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		return info.Search
	}

	// Verify that everything is read, tidied.
	t.Run("Decoded", func(t *testing.T) {
		want := SearchFrequency{Frequency: "464.450000MHz", Modulation: "NFM", Held: "Off", Tone: "DCS 703"}
		if got := read(t, "DCS 703"); got != want {
			t.Errorf("read %+v, wanted %+v", got, want)
		}
	})

	// Verify that the scanner's word for no tone does not pass for one.
	t.Run("Nothing", func(t *testing.T) {
		if got := read(t, "None").Tone; got != "" {
			t.Errorf("tone = %q, wanted none", got)
		}
	})
}

// TestScanning tests the Scanning method with 100% coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - Scanning: both names for working the favorites lists count
//   - Otherwise: every other mode does not, weather included
//   - Discovery: a discovery sweep does not, though it reports a scan's mode
func TestScanning(t *testing.T) {
	// Verify that both names for the same activity count.
	t.Run("Scanning", func(t *testing.T) {
		for _, mode := range []string{"Scan Mode", "Trunk Scan", " scan mode "} {
			if !(ScannerInfo{Mode: mode}).Scanning() {
				t.Errorf("mode %q does not report itself scanning", mode)
			}
		}
	})

	// Verify that the modes that sweep something of their own do not count.
	t.Run("Otherwise", func(t *testing.T) {
		for _, mode := range []string{"Custom Search", "Close Call", "WX Scan", "Scan Hold", ""} {
			if (ScannerInfo{Mode: mode}).Scanning() {
				t.Errorf("mode %q reports itself scanning", mode)
			}
		}
	})

	// Verify that discovery does not count, though it reports a scan's mode.
	t.Run("Discovery", func(t *testing.T) {
		for _, screen := range []string{"discovery_conventional", "discovery_trunk"} {
			if (ScannerInfo{Mode: "Scan Mode", Screen: screen}).Scanning() {
				t.Errorf("the %s screen reports itself scanning", screen)
			}
		}
	})
}

// TestSetMenuValue tests the SetMenuValue method with 100% coverage.
//
// Coverage: 100% (3 test cases covering all branches)
//
// Test cases:
//   - Success: the value is written to the selected item
//   - Comma: a comma in the value goes out as a tab
//   - Error: a refusal is reported
func TestSetMenuValue(t *testing.T) {
	// Verify that the value goes out after the command.
	t.Run("Success", func(t *testing.T) {
		c := &stubConn{}
		if err := New(c).SetMenuValue(context.Background(), "On"); err != nil {
			t.Fatalf("setting the value: %v", err)
		}
		if c.last() != "MSV,,On" {
			t.Errorf("sent %q, want MSV,,On", c.last())
		}
	})

	// Verify that a comma is not left to be read as another field.
	t.Run("Comma", func(t *testing.T) {
		c := &stubConn{}
		if err := New(c).SetMenuValue(context.Background(), "Fire, EMS"); err != nil {
			t.Fatalf("setting the value: %v", err)
		}
		if c.last() != "MSV,,Fire\t EMS" {
			t.Errorf("sent %q, want the comma as a tab", c.last())
		}
	})

	// Verify that a refusal is reported.
	t.Run("Error", func(t *testing.T) {
		c := &stubConn{exec: func(string) (string, error) { return "", ErrRejected }}
		if err := New(c).SetMenuValue(context.Background(), "On"); !errors.Is(err, ErrRejected) {
			t.Fatalf("got %v, want ErrRejected", err)
		}
	})
}

// TestScannerInfoReadsAConventionalAccessCode checks that a P25 conventional
// channel reports its network access code.
//
// A conventional channel can be digital, and when it is the code lives in the
// same two attributes an analog channel keeps its tone squelch in. Reading it
// only off the trunked element, which is where it was found first, left every
// P25 conventional recording without one while cheerfully saying it was P25.
//
// Coverage: 3 test cases covering both spellings and the analog case
//
// Test cases:
//   - Decoded: the code the radio actually heard is reported
//   - Programmed: with nothing decoded yet, the channel's setting stands in
//   - Analog: a tone squelch is not an access code
func TestScannerInfoReadsAConventionalAccessCode(t *testing.T) {
	doc := func(sas, sad string) string {
		return `<ScannerInfo Mode="Scan Mode" V_Screen="conventional_scan">` +
			`<System Name="Rockingham" Index="1" SystemType="Conventional"/>` +
			`<Department Name="Municipalities - Londonderry" Index="2"/>` +
			`<ConvFrequency Name="Police Operations" Index="3" Freq=" 155.865000MHz" Mod="NFM"` +
			` SAS="` + sas + `" SAD="` + sad + `" TGID="TGID None" U_Id="UID None"/>` +
			`<Property Sig="4" P25Status="P25" Mute="Unmute" Rssi="-86"/>` +
			`</ScannerInfo>`
	}

	// Verify the ordinary digital case: the radio decoded a code and it is
	// reported alongside the frequency.
	t.Run("Decoded", func(t *testing.T) {
		info, err := answeringXML(doc("NAC 293h", "NAC 293h")).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if h := info.Heard(); h.NAC != "293h" {
			t.Errorf("got NAC %q, want it read off the conventional channel", h.NAC)
		}
	})

	// Verify that a channel programmed for a code the radio has not heard yet
	// still reports what it is looking for, rather than nothing.
	t.Run("Programmed", func(t *testing.T) {
		info, err := answeringXML(doc("NAC 293h", "None")).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if h := info.Heard(); h.NAC != "293h" {
			t.Errorf("got NAC %q, want the programmed code when nothing was decoded", h.NAC)
		}
	})

	// Verify that an analog channel's tone squelch is not mistaken for an
	// access code, which is the whole reason the prefix is checked.
	t.Run("Analog", func(t *testing.T) {
		info, err := answeringXML(doc("All", "None")).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if h := info.Heard(); h.NAC != "" {
			t.Errorf("got NAC %q from an analog channel, want none", h.NAC)
		}
	})
}

// TestScannerInfoReadsATrunkedTalkgroup tests the elements a trunked system
// reports, with 100% coverage of the tidying done to them.
//
// The receiving document follows a real P25 capture from 2026-08-23, with the
// names changed. It exists because the first version of the tidying cleaned
// the conventional element's identifiers and missed the trunked element's, so
// a real recording was labelled "TGID:10003" rather than "10003". The helper
// that strips the prefix was fully tested on its own; what no test did was
// hand a whole trunked document to ScannerInfo and read the result, which is
// the only place the wiring between the two can fail.
//
// Coverage: 100% (2 test cases covering both trunked spellings)
//
// Test cases:
//   - Receiving: the talkgroup reads as the bare number, through Heard
//   - Waiting: the "TGID: ---" a trunked scanner writes while it scans reads
//     as no talkgroup at all
func TestScannerInfoReadsATrunkedTalkgroup(t *testing.T) {
	const receiving = `<ScannerInfo Mode="Scan Mode" V_Screen="trunk_scan">` +
		`<MonitorList Name="Full Database" Index="4294967295" ListType="FullDb" DB_Counter="6"/>` +
		`<System Name="Cass" Index="20" Avoid="Off" SystemType="P25 Standard" Hold="Off"/>` +
		`<Department Name="Fire" Index="21" Avoid="Off" Hold="Off"/>` +
		`<TGID Name="Fire Dispatch" Index="4294967295" Avoid="Off" TGID="TGID:10003"` +
		` SetSlot="Slot Any" RecSlot="Slot None" N_Tag="None" Hold="Off" P_Ch="Off" LVL="0" U_Id="UID None"/>` +
		`<Site Name="Cass" Index="20034" Avoid="Off" Hold="Off" Mod="NFM"/>` +
		`<SiteFrequency Freq=" 859.487500MHz" IFX="Off" SAS="NAC 8A1h" SAD="None"/>` +
		`<Property F="Off" VOL="13" SQL="5" Sig="5" Att="Off" Rec="Off" KeyLock="Off"` +
		` P25Status="None" Mute="Unmute" Backlight="100" A_Led="Off" Dir="Up" Rssi="-87"/>` +
		`</ScannerInfo>`

	// Verify the talkgroup arrives as the number, all the way out at Heard,
	// which is what labels a recording.
	t.Run("Receiving", func(t *testing.T) {
		info, err := answeringXML(receiving).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Talkgroup.ID != "10003" {
			t.Errorf("got talkgroup ID %q, want the scanner's prefix stripped", info.Talkgroup.ID)
		}
		// Both, deliberately. The talkgroup says who was talking and the
		// frequency says where the radio was, which on a trunked system is a
		// voice channel handed out for this call and a different one next time.
		// It comes off the site rather than off the channel, because a trunked
		// document has no ConvFrequency in it at all.
		h := info.Heard()
		if h.Talkgroup != "10003" || h.Frequency != "859.487500MHz" {
			t.Errorf("got talkgroup %q and frequency %q, want the bare number and the site's frequency",
				h.Talkgroup, h.Frequency)
		}
		if h.Modulation != "NFM" {
			t.Errorf("got modulation %q, want the site's, since there is no channel to read it from",
				h.Modulation)
		}
		if h.NAC != "8A1h" {
			t.Errorf("got NAC %q, want it read out of the site's sub-audio field", h.NAC)
		}
		if h.Channel != "Fire Dispatch" || h.Site != "Cass" {
			t.Errorf("got channel %q at site %q, want the talkgroup's name and its site", h.Channel, h.Site)
		}
		if h.Unit != "" {
			t.Errorf("got unit %q, want none: the scanner wrote UID None", h.Unit)
		}
	})

	// Verify the spelling a trunked scanner writes while working through its
	// lists does not read as a talkgroup. It did once: "TGID: ---" is not
	// empty, so the raw value passed the is-this-trunked test and was reported
	// as though the scanner had decoded it.
	t.Run("Waiting", func(t *testing.T) {
		waiting := strings.Replace(receiving, `Name="Fire Dispatch" `, ``, 1)
		waiting = strings.Replace(waiting, `TGID="TGID:10003"`, `TGID="TGID: ---"`, 1)
		waiting = strings.Replace(waiting, `Mute="Unmute"`, `Mute="Mute"`, 1)

		info, err := answeringXML(waiting).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Talkgroup.ID != "" {
			t.Errorf("got talkgroup ID %q, want empty while the scanner is only waiting", info.Talkgroup.ID)
		}
		h := info.Heard()
		if h.Talkgroup != "" {
			t.Errorf("got talkgroup %q, want none: nothing has been decoded", h.Talkgroup)
		}
	})
}

// TestScannerInfoReadsEitherMenuSpelling covers both spellings of the menu
// attributes, because the scanner uses one on some screens and the other on
// others.
//
// The capitalised pair used to be lost entirely. ScannerInfo's own Menu field
// and the outer MenuSummary field both name the MenuSummary element, and the
// decoder hands the element to the shallower of the two, so the capitalised
// field never saw it and the lowercase field did not match it either. A menu
// reported that way came back blank, and the check that was meant to fall back
// to the lowercase spelling was reached every single time instead of only when
// it was needed.
func TestScannerInfoReadsEitherMenuSpelling(t *testing.T) {
	// Verify that the capitalised spelling is read.
	t.Run("Capitalised", func(t *testing.T) {
		const doc = `<ScannerInfo Mode="Menu tree" V_Screen="menu_selection">` +
			`<MenuSummary Name="Set Your Location" Index="LOC"/>` +
			`</ScannerInfo>`

		info, err := New(&stubConn{execXML: func(string) (string, error) { return doc, nil }}).
			ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Menu.Name != "Set Your Location" || info.Menu.Index != "LOC" {
			t.Errorf("got menu %+v, want the capitalised Name and Index to be read", info.Menu)
		}
	})

	// Verify that the lowercase spelling is still read.
	t.Run("Lowercase", func(t *testing.T) {
		const doc = `<ScannerInfo Mode="Menu tree" V_Screen="menu_selection">` +
			`<MenuSummary name="Top Menu" index="TOP"/>` +
			`</ScannerInfo>`

		info, err := New(&stubConn{execXML: func(string) (string, error) { return doc, nil }}).
			ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Menu.Name != "Top Menu" || info.Menu.Index != "TOP" {
			t.Errorf("got menu %+v, want the lowercase name and index to be read", info.Menu)
		}
	})

	// Verify that the capitalised spelling wins when the scanner sends both.
	t.Run("BothSpellings", func(t *testing.T) {
		const doc = `<ScannerInfo Mode="Menu tree" V_Screen="menu_selection">` +
			`<MenuSummary Name="Upper" Index="U" name="lower" index="L"/>` +
			`</ScannerInfo>`

		info, err := New(&stubConn{execXML: func(string) (string, error) { return doc, nil }}).
			ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Menu.Name != "Upper" || info.Menu.Index != "U" {
			t.Errorf("got menu %+v, want the capitalised pair to win", info.Menu)
		}
	})

	// Verify that an index with no name is still read, which the old fallback
	// would have thrown away because it only ever looked at the name.
	t.Run("IndexOnly", func(t *testing.T) {
		const doc = `<ScannerInfo Mode="Menu tree" V_Screen="menu_selection">` +
			`<MenuSummary Index="LOC"/>` +
			`</ScannerInfo>`

		info, err := New(&stubConn{execXML: func(string) (string, error) { return doc, nil }}).
			ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("reading the scanner info: %v", err)
		}
		if info.Menu.Index != "LOC" {
			t.Errorf("got menu %+v, want the capitalised Index to be read on its own", info.Menu)
		}
	})
}

// TestHeard tests the Heard method with 100% coverage.
//
// It is the shape the "receiving" command renders and the recorder reads back
// over a socket, so the two agreeing on it is the whole point of it living
// here.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - Conventional: the frequency is reported and the talkgroup left empty
//   - Trunked: the talkgroup is reported and the frequency left empty
func TestHeard(t *testing.T) {
	t.Run("Conventional", func(t *testing.T) {
		info := ScannerInfo{
			Mode:       "Scan Mode",
			List:       MonitorList{Name: "Pocahontas County"},
			System:     Named{Name: "PUBLIC SAFETY"},
			Department: Named{Name: "POLICE DEPARTMENT"},
			Frequency:  ConvFrequency{Name: "MARLINTON DISPATCH", Frequency: "155.550000MHz", Modulation: "NFM"},
			Property:   Property{Mute: "Unmute", Signal: "0", RSSI: "-87"},
		}

		h := info.Heard()
		if !h.Receiving || h.Channel != "MARLINTON DISPATCH" || h.Frequency != "155.550000MHz" {
			t.Errorf("got %+v, want the conventional channel", h)
		}
		if h.Talkgroup != "" {
			t.Errorf("got talkgroup %q, want none on a conventional system", h.Talkgroup)
		}
		if h.List != "Pocahontas County" || h.Mode != "Scan Mode" || h.RSSI != "-87" {
			t.Errorf("got %+v, want the rest of the reading carried over", h)
		}
	})

	t.Run("Trunked", func(t *testing.T) {
		info := ScannerInfo{
			Site:      Site{Name: "Bald Knob"},
			Talkgroup: Talkgroup{Name: "FIREGROUND", ID: "24944", UnitID: "32"},
			Property:  Property{Mute: "Mute"},
		}

		h := info.Heard()
		if h.Talkgroup != "24944" || h.Site != "Bald Knob" || h.Unit != "32" {
			t.Errorf("got %+v, want the talkgroup", h)
		}
		if h.Frequency != "" {
			t.Errorf("got frequency %q, want none on a trunked system", h.Frequency)
		}
		if h.Receiving {
			t.Error("the scanner is muted and Receiving said otherwise")
		}
	})
}

// TestUnitIDComesFromItsOwnElement covers the transmitting radio on a trunked
// call, which the scanner reports as an element beside the talkgroup rather
// than as an attribute of it.
//
// The document below is what an SDS150 sent on 2026-08-23 during a live P25
// call, trimmed to the elements that matter. Modelling the unit as a U_Id
// attribute on TGID, the way the conventional element carries it, read empty on
// every real document, so no trunked recording ever named the radio.
//
// Coverage: 3 test cases covering the element, its absence, and the fallback
//
// Test cases:
//   - Live: a call in progress reports the radio from the UnitID element
//   - Between: the bare element the scanner sends between calls reports nothing
//   - Attribute: a document carrying the unit the way the specification
//     describes is still read, since another model may send one
func TestUnitIDComesFromItsOwnElement(t *testing.T) {
	// Verify a live P25 call names the transmitting radio.
	t.Run("Live", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Trunk Scan">` +
			`<System Name="City of Manchester" SystemType="P25 Trunk"/>` +
			`<Department Name="Fire"/>` +
			`<TGID Name="Fire Dispatch" TGID="TGID:10003"/>` +
			`<UnitID Name="UID:101" U_Id="UID:101"/>` +
			`<Property Sig="3" Mute="Unmute"/></ScannerInfo>`).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("parsing: %v", err)
		}

		if _, value, unit := info.Tuned(); value != "10003" || unit != "101" {
			t.Errorf("Tuned() gave talkgroup %q unit %q, want \"10003\" and \"101\"", value, unit)
		}
		if h := info.Heard(); h.Unit != "101" {
			t.Errorf("Heard().Unit = %q, want \"101\"", h.Unit)
		}
	})

	// Verify the bare element the scanner sends between calls is not mistaken
	// for a radio. It arrives with no attributes at all rather than carrying
	// the "UID None" the conventional element uses.
	t.Run("Between", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Trunk Scan">` +
			`<TGID TGID="TGID: ---"/><UnitID/>` +
			`<Property Sig="0" Mute="Mute"/></ScannerInfo>`).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("parsing: %v", err)
		}

		if h := info.Heard(); h.Unit != "" {
			t.Errorf("Heard().Unit = %q, want it empty between calls", h.Unit)
		}
	})

	// Verify a conventional channel reports the radio too. P25 without trunking
	// is still P25: the document reports a frequency rather than a talkgroup,
	// and Mod reports the demodulator rather than the programming, so nothing
	// about such a channel looks digital from here. Reading the element only on
	// the trunked side would drop the radio on every conventional digital
	// channel, which is where it was first noticed.
	t.Run("Conventional", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Scan Mode">` +
			`<System Name="PUBLIC SAFETY"/><Department Name="POLICE DEPARTMENT"/>` +
			`<ConvFrequency Name="DISPATCH" Freq=" 155.550000MHz" Mod="NFM" TGID="TGID None" U_Id="UID None"/>` +
			`<UnitID Name="UID:1234" U_Id="UID:1234"/>` +
			`<Property Sig="4" Mute="Unmute"/></ScannerInfo>`).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("parsing: %v", err)
		}

		h := info.Heard()
		if h.Unit != "1234" {
			t.Errorf("Heard().Unit = %q, want \"1234\" from the element", h.Unit)
		}
		if h.Frequency != "155.550000MHz" {
			t.Errorf("Heard().Frequency = %q, want the channel unchanged", h.Frequency)
		}
	})

	// Verify the attribute the specification describes is still honoured, so a
	// model that does send it is not ignored on the strength of one radio.
	t.Run("Attribute", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Trunk Scan">` +
			`<TGID Name="Fire Dispatch" TGID="TGID:10003" U_Id="UID:77"/><UnitID/>` +
			`<Property Sig="3" Mute="Unmute"/></ScannerInfo>`).ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("parsing: %v", err)
		}

		if h := info.Heard(); h.Unit != "77" {
			t.Errorf("Heard().Unit = %q, want \"77\" from the attribute", h.Unit)
		}
	})
}

// TestDecoding tests the Decoding method with 100% coverage.
//
// It is the only field that says whether a transmission was digital.
// Modulation cannot: it reports the demodulator's state, so a channel
// programmed Auto and carrying P25 reads "NFM" exactly like an analog one.
// Measured on 2026-08-23, a conventional analog channel and a trunked P25 call
// differed here and nowhere else that mattered.
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - P25: a digital format is reported as it was written
//   - DMR: the values run past P25, which is why the field is not named for it
//   - None: the scanner's word for analog becomes empty
//   - Absent: an attribute the document never sent is empty too
//   - Spaced: surrounding whitespace does not make "None" look like a format
func TestDecoding(t *testing.T) {
	for _, c := range []struct {
		name string
		in   string
		want string
	}{
		{"P25", "P25", "P25"},
		{"DMR", "DMR", "DMR"},
		{"None", "None", ""},
		{"Absent", "", ""},
		{"Spaced", "  None  ", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := (Property{Digital: c.in}).Decoding(); got != c.want {
				t.Errorf("Decoding() = %q, want %q", got, c.want)
			}
		})
	}
}

// TestHeardCarriesTheDigitalFormat covers the format reaching Heard, using the
// two documents that were captured minutes apart on 2026-08-23: an analog
// conventional channel and a trunked P25 call.
func TestHeardCarriesTheDigitalFormat(t *testing.T) {
	// Verify an analog conventional channel reports no format. Note the
	// modulation says NFM on both of these, which is the whole reason this
	// field is needed.
	t.Run("Analog", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Scan Mode">` +
			`<ConvFrequency Name="DISPATCH" Freq=" 155.550000MHz" Mod="NFM" U_Id="UID None"/>` +
			`<Property Sig="0" Mute="Unmute" P25Status="None"/></ScannerInfo>`).
			ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("parsing: %v", err)
		}

		h := info.Heard()
		if h.Digital != "" {
			t.Errorf("Heard().Digital = %q, want it empty for analog", h.Digital)
		}
		if h.Modulation != "NFM" {
			t.Errorf("Heard().Modulation = %q, want NFM regardless", h.Modulation)
		}
	})

	// Verify a P25 call reports the format alongside the radio it came from.
	t.Run("Digital", func(t *testing.T) {
		info, err := answeringXML(`<ScannerInfo Mode="Trunk Scan">` +
			`<TGID Name="Fire Dispatch" TGID="TGID:10003"/>` +
			`<UnitID Name="UID:101" U_Id="UID:101"/>` +
			`<Property Sig="3" Mute="Unmute" P25Status="P25"/></ScannerInfo>`).
			ScannerInfo(context.Background())
		if err != nil {
			t.Fatalf("parsing: %v", err)
		}

		h := info.Heard()
		if h.Digital != "P25" || h.Unit != "101" {
			t.Errorf("Heard() gave digital %q unit %q, want \"P25\" and \"101\"", h.Digital, h.Unit)
		}
	})
}

// TestHearing tests the Hearing method with 100% coverage.
//
// It is the reading the recorder takes, and what it adds over ScannerInfo is
// the transmitting radio on a conventional digital channel, which the protocol
// reply does not carry and the screen does.
//
// Coverage: 100% (5 test cases covering every branch)
//
// Test cases:
//   - FromTheScreen: a conventional digital call gets its unit off the display
//   - ReplyWins: a unit already in the reply costs no second command
//   - Analog: an analog transmission does not reach for the screen
//   - Silent: neither does a scanner that is not receiving
//   - ScreenFails: a screen that cannot be read costs the unit and nothing else
func TestHearing(t *testing.T) {
	// digital is a conventional P25 document, with and without a unit id in it.
	digital := func(unit string) string {
		return `<ScannerInfo Mode="Scan Mode" V_Screen="conventional_scan">` +
			`<System Name="Rockingham" Index="1" SystemType="Conventional"/>` +
			`<Department Name="Londonderry" Index="2"/>` +
			`<ConvFrequency Name="Police Operations" Index="3" Freq=" 155.865000MHz" Mod="NFM"` +
			` SAS="NAC 293h" SAD="NAC 293h" TGID="TGID None" U_Id="` + unit + `"/>` +
			`<Property Sig="4" P25Status="P25" Mute="Unmute" Rssi="-86"/>` +
			`</ScannerInfo>`
	}

	// answering builds a scanner that replies to GSI with doc and to GST with
	// a screen, recording which commands it was asked for.
	answering := func(doc, screen string, screenErr error) (*Scanner, *stubConn) {
		c := &stubConn{
			execXML: func(string) (string, error) { return doc, nil },
			exec: func(string) (string, error) {
				if screenErr != nil {
					return "", screenErr
				}
				return screen, nil
			},
		}
		return New(c), c
	}

	// A GST reply: the display form, two lines of text and attributes, then the
	// status fields the parser needs.
	screen := "00,UID:640006      RSSI: -98dBm,,PUBLIC SAFETY,," +
		"0,SCAN,0,0,0,0,0,0,0,0,0,0"

	// Verify the case this exists for: the reply says the radio decoded
	// nothing, and the screen names it.
	t.Run("FromTheScreen", func(t *testing.T) {
		s, c := answering(digital("UID None"), screen, nil)

		h, err := s.Hearing(context.Background())
		if err != nil {
			t.Fatalf("Hearing: %v", err)
		}
		if h.Unit != "640006" {
			t.Errorf("got unit %q, want it read off the screen", h.Unit)
		}
		if len(c.commands) == 0 {
			t.Error("the screen was never asked for")
		}
	})

	// Verify that a reply carrying a unit is enough, so a trunked call costs
	// one command rather than two.
	t.Run("ReplyWins", func(t *testing.T) {
		s, c := answering(digital("UID:101"), screen, nil)

		h, err := s.Hearing(context.Background())
		if err != nil {
			t.Fatalf("Hearing: %v", err)
		}
		if h.Unit != "101" {
			t.Errorf("got unit %q, want the reply's own", h.Unit)
		}
		for _, sent := range c.commands {
			if sent == "GST" {
				t.Error("the screen was asked for when the reply already had the unit")
			}
		}
	})

	// Verify that an analog transmission does not pay for a screen reading,
	// since there is no identifier to find on one.
	t.Run("Analog", func(t *testing.T) {
		analog := `<ScannerInfo Mode="Scan Mode" V_Screen="conventional_scan">` +
			`<ConvFrequency Name="Fire" Index="3" Freq=" 153.980000MHz" Mod="NFM"` +
			` SAS="CTCSS 103.5Hz" TGID="TGID None" U_Id="UID None"/>` +
			`<Property Sig="4" P25Status="None" Mute="Unmute" Rssi="-87"/>` +
			`</ScannerInfo>`
		s, c := answering(analog, screen, nil)

		if _, err := s.Hearing(context.Background()); err != nil {
			t.Fatalf("Hearing: %v", err)
		}
		for _, sent := range c.commands {
			if sent == "GST" {
				t.Error("the screen was asked for on an analog transmission")
			}
		}
	})

	// Verify that a quiet scanner is not polled twice either. Between
	// transmissions is most of an evening.
	t.Run("Silent", func(t *testing.T) {
		quiet := strings.Replace(digital("UID None"), `Mute="Unmute"`, `Mute="Mute"`, 1)
		s, c := answering(quiet, screen, nil)

		if _, err := s.Hearing(context.Background()); err != nil {
			t.Fatalf("Hearing: %v", err)
		}
		for _, sent := range c.commands {
			if sent == "GST" {
				t.Error("the screen was asked for with nothing coming in")
			}
		}
	})

	// Verify that a scanner which cannot be asked at all is reported, since
	// that is a real failure rather than a missing extra.
	t.Run("ReplyFails", func(t *testing.T) {
		c := &stubConn{execXML: func(string) (string, error) {
			return "", errors.New("the scanner would not answer")
		}}

		if _, err := New(c).Hearing(context.Background()); err == nil {
			t.Error("Hearing succeeded with a scanner that would not answer")
		}
	})

	// Verify that a screen which cannot be read costs the identifier and not
	// the reading, since everything else in it is still true.
	t.Run("ScreenFails", func(t *testing.T) {
		s, _ := answering(digital("UID None"), "", errors.New("the scanner would not answer"))

		h, err := s.Hearing(context.Background())
		if err != nil {
			t.Fatalf("Hearing gave %v, want the reading anyway", err)
		}
		if h.Unit != "" {
			t.Errorf("got unit %q, want none", h.Unit)
		}
		if h.Channel != "Police Operations" {
			t.Errorf("got channel %q, want the reading to have survived", h.Channel)
		}
	})
}

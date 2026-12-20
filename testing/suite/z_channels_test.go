// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/9/2026

package suite

// This file runs late on purpose. Go runs tests in the order their files sort,
// and everything in here edits the scanner through its menus,
// which is the slowest thing the suite does. Named to sort after the quick
// tests so a run reports most of its answers early. See harness_test.go.

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// channel is one row of the channels listing. A channel carries one of the two
// addresses, never both: a frequency on a conventional system, a talkgroup on a
// trunked one.
type channel struct {
	Name      string `json:"name"`
	Frequency string `json:"frequency"`
	Talkgroup string `json:"talkgroup"`
	Tone      string `json:"tone"`
}

// frequencyOrTalkgroup reports whether a value is one of the two things a
// channel can carry.
//
// A conventional channel gives a number of megahertz, written with or without
// the unit depending on which command is reporting it. A channel on a trunked
// system gives a talkgroup, which is not a number of megahertz at all.
func frequencyOrTalkgroup(value string) bool {
	if strings.HasPrefix(value, "TGID:") {
		return true
	}

	_, err := strconv.ParseFloat(strings.TrimSuffix(value, "MHz"), 64)
	return err == nil
}

// aDepartment picks a department to read from, for the tests that only read.
// It takes whatever is on the scanner, the same way and for the same reason as
// aList.
func aDepartment(t *testing.T) department {
	t.Helper()

	departments := readDepartments(t, aSystem(t).Name)
	if len(departments) == 0 {
		t.Skip("this scanner holds no departments to read: run without -writes=false to have the suite " +
			"build its own and test against those")
	}
	return departments[0]
}

// readChannels reads the channels inside one department.
func readChannels(t *testing.T, args ...string) []channel {
	t.Helper()

	var channels []channel
	mustJSON(t, &channels, append([]string{"channels"}, args...)...)
	return channels
}

// TestChannels checks the bottom level of the scanner's memory.
//
// This is a write even though it only reads, because it is the one listing
// command that has to walk the scanner's own menus: the protocol will not
// report a channel's frequency, so the tool goes and looks at the screen. The
// scanner stops scanning while it does.
func TestChannels(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	// The suite's own department, so this reads the same two channels on any
	// scanner, including one with nothing else on it.
	own := scratch(t)
	parent := own.department

	channels := readChannels(t, parent)
	if len(channels) != len(own.channels) {
		t.Fatalf("the department holds %d channels, wanted the %d the suite created",
			len(channels), len(own.channels))
	}

	for i, want := range own.channels {
		if channels[i].Name != want {
			t.Errorf("channel %d is %q, wanted %q", i, channels[i].Name, want)
		}

		// Each channel reporting its own frequency is the thing a walk
		// through the menus gets wrong when it stops on the wrong row.
		if !strings.HasPrefix(channels[i].Frequency, own.frequencies[i]) {
			t.Errorf("the channel %q reports %q, wanted %q",
				want, channels[i].Frequency, own.frequencies[i])
		}

		// The scanner sets a new channel to open on any signal, so that is what
		// one nobody has changed reports.
		if channels[i].Tone != "All" {
			t.Errorf("the channel %q reports the tone %q, wanted %q", want, channels[i].Tone, "All")
		}
	}

	for _, c := range channels {
		if c.Name == "" {
			t.Errorf("a channel in %q was reported with no name: %+v", parent, c)
		}

		// "New Channel" is the entry that creates one. It sits at the top of
		// the scanner's own list and must never be reported as a channel.
		if strings.EqualFold(c.Name, "New Channel") {
			t.Errorf("the entry that creates a channel was listed as a channel")
		}

		// A frequency is either a frequency or a talkgroup. Both are strings,
		// and a talkgroup is not a number of megahertz at all.
		if f := c.Frequency; f != "" && !frequencyOrTalkgroup(f) {
			t.Errorf("the channel %q reports %q, which is neither a frequency nor a talkgroup",
				c.Name, f)
		}
	}

	t.Run("listing names only", func(t *testing.T) {
		named := readChannels(t, parent, "--names")

		// The quick form reads the same list without going after each
		// frequency, so it has to agree about what is there.
		if len(named) != len(channels) {
			t.Errorf("the department holds %d channels, but --names reports %d",
				len(channels), len(named))
		}
		for i := range named {
			if i < len(channels) && named[i].Name != channels[i].Name {
				t.Errorf("channel %d is %q with frequencies and %q without",
					i, channels[i].Name, named[i].Name)
			}
			if named[i].Frequency != "" {
				t.Errorf("--names reported a frequency for %q", named[i].Name)
			}
			if named[i].Tone != "" {
				t.Errorf("--names reported a tone for %q", named[i].Name)
			}
		}
	})

	t.Run("printing it as text", func(t *testing.T) {
		res := mustRun(t, "channels", parent)

		for _, heading := range []string{"NAME", "RECEIVES", "TONE"} {
			if !strings.Contains(res.stdout, heading) {
				t.Errorf("the table has no %s column:\n%s", heading, res.stdout)
			}
		}
	})

	t.Run("a department that does not exist", func(t *testing.T) {
		mustFail(t, "no department is called", "channels", "NO SUCH DEPARTMENT")
	})
}

// TestChannelsNew creates channels and deletes them again, inside a favorites
// list made for the test and removed at the end.
//
// The frequency comes before the name, because that is the order the scanner
// asks in: it opens a frequency screen before the channel exists at all.
func TestChannelsNew(t *testing.T) {
	needWrites(t)

	list := ownList(t)
	system := ownSystem(t, list)
	department := ownDepartment(t, system)

	res := mustRun(t, "channels", "new", department, "155.550", ownChannelName)
	if !strings.Contains(res.stdout, ownChannelName) {
		t.Errorf("creating the channel did not report its name:\n%s", res.stdout)
	}

	found := readChannels(t, department)
	if len(found) != 1 {
		t.Fatalf("the department holds %d channels after creating one", len(found))
	}
	if !strings.HasPrefix(found[0].Frequency, "155.55") {
		t.Errorf("the channel was created on %q, wanted 155.550 MHz", found[0].Frequency)
	}

	t.Run("deleting it again", func(t *testing.T) {
		mustFail(t, "pass --yes", "channels", "delete", department, ownChannelName)

		mustRun(t, "channels", "delete", department, ownChannelName, "--yes")
		if channels := readChannels(t, department); len(channels) != 0 {
			t.Errorf("the department still holds %d channels after deleting the only one",
				len(channels))
		}
	})

	t.Run("a channel the department does not hold", func(t *testing.T) {
		mustFail(t, "no channel called", "channels", "delete", department, "NO SUCH CHANNEL", "--yes")
	})
}

// TestChannelsRename renames a channel and checks it keeps its frequency.
//
// Keeping the frequency is the point of the command. A name can always be
// corrected by deleting the channel and creating it again, but that loses the
// frequency and every per-channel setting along with it, so a rename that
// disturbed either would be no better than the thing it replaces.
func TestChannelsRename(t *testing.T) {
	needWrites(t)

	list := ownList(t)
	system := ownSystem(t, list)
	department := ownDepartment(t, system)

	mustRun(t, "channels", "new", department, "155.550", ownChannelName)

	// A name holding a character the knob has to be turned to, which is how the
	// names this command was written to correct went wrong in the first place.
	renamed := ownChannelName + " ("

	res := mustRun(t, "channels", "rename", department, ownChannelName, renamed)
	if !strings.Contains(res.stdout, renamed) {
		t.Errorf("renaming the channel did not report its new name:\n%s", res.stdout)
	}

	found := readChannels(t, department)
	if len(found) != 1 {
		t.Fatalf("the department holds %d channels after renaming the only one", len(found))
	}
	if found[0].Name != renamed {
		t.Errorf("the channel is %q after renaming, wanted %q", found[0].Name, renamed)
	}
	if !strings.HasPrefix(found[0].Frequency, "155.55") {
		t.Errorf("the channel reports %q after renaming, wanted the 155.550 MHz it was created on",
			found[0].Frequency)
	}

	t.Run("renaming it back", func(t *testing.T) {
		mustRun(t, "channels", "rename", department, renamed, ownChannelName)

		after := readChannels(t, department)
		if len(after) != 1 || after[0].Name != ownChannelName {
			t.Fatalf("renaming back left %+v, wanted the one channel %q", after, ownChannelName)
		}
		if !strings.HasPrefix(after[0].Frequency, "155.55") {
			t.Errorf("the channel reports %q after a second rename, wanted 155.550 MHz",
				after[0].Frequency)
		}
	})

	t.Run("the name it already has", func(t *testing.T) {
		// Answered without touching the scanner, so this checks the answer
		// rather than that it was a no-op, which nothing here can see.
		mustRun(t, "channels", "rename", department, ownChannelName, ownChannelName)

		if after := readChannels(t, department); len(after) != 1 || after[0].Name != ownChannelName {
			t.Errorf("renaming to the name it already has changed the department: %+v", after)
		}
	})

	t.Run("a channel the department does not hold", func(t *testing.T) {
		mustFail(t, "no channel called",
			"channels", "rename", department, "NO SUCH CHANNEL", "SOMETHING ELSE")
	})
}

// TestChannelsPriority marks a channel as a priority channel and unmarks it.
//
// Two channels, because the setting is reached through a menu: opening the wrong
// channel's would read as correct with only one to open.
func TestChannelsPriority(t *testing.T) {
	made := scratch(t)
	t.Cleanup(func() { mustRun(t, "scan") })

	marked := func(t *testing.T, args ...string) bool {
		t.Helper()
		var got struct {
			Name     string `json:"name"`
			In       string `json:"in"`
			Priority bool   `json:"priority"`
		}
		mustJSON(t, &got, append([]string{"channels", "priority", made.department}, args...)...)
		if got.Name != args[0] || got.In != made.department {
			t.Errorf("asked about %q in %q and was told about %+v", args[0], made.department, got)
		}
		return got.Priority
	}

	first, second := made.channels[0], made.channels[1]
	t.Cleanup(func() { mustRun(t, "channels", "priority", made.department, first, "off") })

	if marked(t, first) {
		t.Errorf("%q is a priority channel before being made one", first)
	}

	t.Run("switching it on", func(t *testing.T) {
		if !marked(t, first, "on") || !marked(t, first) {
			t.Errorf("%q is not a priority channel after switching it on", first)
		}
		if marked(t, second) {
			t.Errorf("switching on %q switched on %q as well", first, second)
		}
	})

	t.Run("switching it off", func(t *testing.T) {
		if marked(t, first, "off") || marked(t, first) {
			t.Errorf("%q is still a priority channel after switching it off", first)
		}
	})

	t.Run("printing it as text", func(t *testing.T) {
		if res := mustRun(t, "channels", "priority", made.department, first); res.stdout != "priority: off\n" {
			t.Errorf("it printed %q", res.stdout)
		}
	})

	t.Run("a setting that is neither on nor off", func(t *testing.T) {
		mustFail(t, "want on or off", "channels", "priority", made.department, first, "maybe")
	})

	t.Run("a channel the department does not hold", func(t *testing.T) {
		mustFail(t, "no channel is called", "channels", "priority", made.department, "NO SUCH CHANNEL")
	})
}

// TestChannelsTone gives a channel each kind of tone and takes it away again.
//
// Only a real scanner can prove the walk, because it saves a search the moment
// the audio type is chosen: a walk that stopped there would leave the channel
// changed, and changed to the wrong thing.
func TestChannelsTone(t *testing.T) {
	made := scratch(t)
	t.Cleanup(func() { mustRun(t, "scan") })

	type report struct {
		Name      string `json:"name"`
		In        string `json:"in"`
		Tone      string `json:"tone"`
		LockedOut bool   `json:"toneLockedOut"`
	}
	tone := func(t *testing.T, args ...string) report {
		t.Helper()
		var got report
		mustJSON(t, &got, append([]string{"channels", "tone", made.department}, args...)...)
		if got.Name != args[0] || got.In != made.department {
			t.Errorf("asked about %q in %q and was told about %+v", args[0], made.department, got)
		}
		return got
	}

	first, second := made.channels[0], made.channels[1]
	t.Cleanup(func() { mustRun(t, "channels", "tone", made.department, first, "all") })

	if got := tone(t, first); got.Tone != "All" || got.LockedOut {
		t.Errorf("%q is set to %+v before being given a tone", first, got)
	}

	// The scanner pads a tone under 100 Hz, and writes a short NAC with its
	// leading zeros, so each has one that would be read back wrongly.
	for _, c := range []struct{ typed, want string }{
		{"CTCSS 67", "CTCSS 67.0Hz"},
		{"ctcss 100.0hz", "CTCSS 100.0Hz"},
		{"DCS 23", "DCS 023"},
		{"NAC 5", "NAC 005h"},
		{"NAC 293h", "NAC 293h"},
		{"tone search", "Tone Search"},
		{"NAC search", "NAC Search"},
	} {
		t.Run("setting "+c.typed, func(t *testing.T) {
			if got := tone(t, first, c.typed); got.Tone != c.want || got.LockedOut {
				t.Errorf("it reports %+v, wanted %q", got, c.want)
			}
		})
	}

	t.Run("locking one out", func(t *testing.T) {
		if got := tone(t, first, "DCS 023", "--lock-out"); got.Tone != "DCS 023" || !got.LockedOut {
			t.Errorf("it reports %+v, wanted DCS 023 locked out", got)
		}
		if res := mustRun(t, "channels", made.department); !strings.Contains(res.stdout, "DCS 023 (locked out)") {
			t.Errorf("the listing does not mark the tone as locked out:\n%s", res.stdout)
		}
	})

	t.Run("leaving the other channel alone", func(t *testing.T) {
		if got := tone(t, second); got.Tone != "All" {
			t.Errorf("%q is set to %q, though only %q was changed", second, got.Tone, first)
		}
	})

	t.Run("a tone the scanner does not have", func(t *testing.T) {
		before := tone(t, first)
		mustFail(t, "has no CTCSS tone", "channels", "tone", made.department, first, "CTCSS 104.0")
		mustFail(t, "has no DCS code", "channels", "tone", made.department, first, "DCS 777")
		mustFail(t, "invalid tone", "channels", "tone", made.department, first, "100.0")
		if after := tone(t, first); after != before {
			t.Errorf("a refused tone changed the channel from %+v to %+v", before, after)
		}
	})

	t.Run("taking it off again", func(t *testing.T) {
		if res := mustRun(t, "channels", "tone", made.department, first, "all"); res.stdout != "tone: All\n" {
			t.Errorf("it printed %q", res.stdout)
		}
	})

	t.Run("a channel the department does not hold", func(t *testing.T) {
		mustFail(t, "no channel is called", "channels", "tone", made.department, "NO SUCH CHANNEL")
	})
}

// TestChannelsDelete_SimilarNames checks that a channel whose name is the start
// of another channel's name is still told apart from it.
//
// This is a regression test with a story. The walk that steps through a menu
// treats a row as the entry it is looking for when the row is a prefix of that
// name, because the display cuts long names short. That rule matched "TEST CH"
// against a walk looking for "TEST CH 2", so reading the second channel landed
// on the first and reported its frequency. Two channels on different
// frequencies read as though they were on the same one, and deleting either
// would have removed the wrong channel.
func TestChannelsDelete_SimilarNames(t *testing.T) {
	needWrites(t)

	list := ownList(t)
	system := ownSystem(t, list)
	department := ownDepartment(t, system)

	// Three names, each the start of the next, on frequencies far enough apart
	// that no rounding could confuse them.
	made := []struct{ name, frequency string }{
		{ownChannelName, "155.550"},
		{ownChannelName + " 2", "154.100"},
		{ownChannelName + " 3", "462.5625"},
	}
	for _, c := range made {
		mustRun(t, "channels", "new", department, c.frequency, c.name)
	}

	found := readChannels(t, department)
	if len(found) != len(made) {
		t.Fatalf("created %d channels but the department holds %d", len(made), len(found))
	}

	for i, c := range made {
		if found[i].Name != c.name {
			t.Errorf("channel %d is %q, wanted %q", i, found[i].Name, c.name)
		}

		// The frequency is the tell. Every channel reading the same one is
		// what the bug looked like.
		if !strings.HasPrefix(found[i].Frequency, c.frequency) {
			t.Errorf("the channel %q reports %q, wanted %q",
				c.name, found[i].Frequency, c.frequency)
		}
	}

	t.Run("deleting the shortest name leaves the others", func(t *testing.T) {
		mustRun(t, "channels", "delete", department, made[0].name, "--yes")

		after := readChannels(t, department)
		if len(after) != len(made)-1 {
			t.Fatalf("deleting one channel of %d left %d", len(made), len(after))
		}
		for _, c := range after {
			if c.Name == made[0].name {
				t.Errorf("the channel %q is still there after deleting it", made[0].name)
			}
		}
	})
}

// longDepartmentChannels is how many channels the long department test builds.
//
// The scanner sends a list in pages of roughly a kilobyte, and a CFREQ row runs
// to something over a hundred bytes, so a page holds around seven. Twelve is comfortably past that on the
// firmware this was measured against, without paying for forty creates.
const longDepartmentChannels = 12

// TestChannels_LongDepartment checks that a department with more channels than
// one protocol reply holds is reported in full.
//
// This is a regression test with a story. A favorites list was built from
// scratch with all 40 CB channels in it, every create reported success, and
// listing the department back reported seven. Nothing said the other
// thirty-three had been left out: not the table, not the JSON, not stderr, and
// the exit code was zero. It reads exactly like a department holding seven
// channels, and the only reason the other thirty-three were not created a
// second time is that somebody cross-checked against a different command.
//
// The cause was reading only the first page of the scanner's answer. Every page
// is read now. See research/protocol.md.
//
// A firmware with larger pages would make this a weaker test rather than a
// wrong one: the assertion is that the listing agrees with what was created,
// which has to hold however many pages there were.
//
// It builds its own list because it deletes nothing and changes a lot, and it
// is slow: twelve creates, each walking the menus.
func TestChannels_LongDepartment(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	list := ownList(t)
	system := ownSystem(t, list)
	department := ownDepartment(t, system)

	// Short names make the rows smaller, so it takes more of them to run past one
	// page. Twelve is still enough.
	//
	// --allow-duplicate because these frequencies are ordinary ones and this is
	// somebody's radio: whether the scanner already has one of them in reach is
	// not this test's business, and being asked about it is not a failure here.
	wanted := make([]string, 0, longDepartmentChannels)
	frequencies := make([]string, 0, longDepartmentChannels)
	for i := range longDepartmentChannels {
		name := fmt.Sprintf("CH %02d", i+1)
		frequency := fmt.Sprintf("154.%03d", 400+i*25)

		mustRun(t, "channels", "new", department, frequency, name, "--allow-duplicate")
		wanted = append(wanted, name)
		frequencies = append(frequencies, frequency)
	}

	// Names only first, because the count is the whole of the bug and this is
	// the cheap way to it.
	named := readChannels(t, department, "--names")
	if len(named) != len(wanted) {
		t.Fatalf("created %d channels and the department reports %d: "+
			"the listing stops where the scanner's reply did",
			len(wanted), len(named))
	}
	for i, want := range wanted {
		if named[i].Name != want {
			t.Errorf("channel %d is %q, wanted %q", i, named[i].Name, want)
		}
	}

	// Then the full listing, which is the reading that has to go and open every
	// channel past the end of the reply to find out what it receives.
	t.Run("reading what each one receives", func(t *testing.T) {
		found := readChannels(t, department)
		if len(found) != len(wanted) {
			t.Fatalf("the full listing reports %d channels and --names reports %d",
				len(found), len(wanted))
		}

		for i, want := range wanted {
			if found[i].Name != want {
				t.Errorf("channel %d is %q, wanted %q", i, found[i].Name, want)
			}

			// A channel past the end of the reply is the one this used to get
			// wrong, by not reporting it at all.
			if !strings.HasPrefix(found[i].Frequency, frequencies[i]) {
				t.Errorf("the channel %q reports %q, wanted %q",
					want, found[i].Frequency, frequencies[i])
			}
		}
	})
}

// TestChannelsNew_DuplicateFrequency checks what happens when the frequency
// being created is one the scanner can already reach.
//
// This is a regression test with a story. Re-creating CB channel 8 on 27.055
// MHz, which already existed, made the scanner raise a popup asking whether to
// accept the duplicate. The tool had no handling for it, went looking for the
// name screen, turned the knob against a popup that is not a menu and has no
// rows to step through, and timed out with the scanner still sitting on the
// question and a half-made channel behind it.
//
// A retry is the ordinary way to meet that prompt, so answering it is the
// point: no by default, which makes running the same create twice harmless,
// and yes when --allow-duplicate says so.
func TestChannelsNew_DuplicateFrequency(t *testing.T) {
	needWrites(t)

	t.Cleanup(func() { mustRun(t, "scan") })

	list := ownList(t)
	system := ownSystem(t, list)
	department := ownDepartment(t, system)

	const frequency = "154.100"

	mustRun(t, "channels", "new", department, frequency, ownChannelName)

	res, err := execute("channels", "new", department, frequency, ownChannelName+" 2")
	if err != nil {
		t.Fatalf("running the second create: %v", err)
	}

	// A scanner that does not ask about this has nothing here to test. Said out
	// loud rather than passed quietly, because a prompt that stopped appearing
	// is worth knowing about.
	if res.code == 0 {
		t.Skip("this scanner did not ask about a duplicate frequency in the same department")
	}

	if !strings.Contains(res.stderr, "--allow-duplicate") {
		t.Errorf("the refusal does not name the flag that would allow it:\n%s", res.stderr)
	}

	// Nothing was created, and the scanner is not parked on the question. The
	// second half of that is what the timeout used to leave behind.
	found := readChannels(t, department)
	if len(found) != 1 {
		t.Fatalf("the department holds %d channels after a refused duplicate, wanted 1", len(found))
	}

	t.Run("creating it anyway", func(t *testing.T) {
		mustRun(t, "channels", "new", department, frequency, ownChannelName+" 2", "--allow-duplicate")

		found := readChannels(t, department)
		if len(found) != 2 {
			t.Fatalf("the department holds %d channels after allowing the duplicate, wanted 2",
				len(found))
		}
		if !strings.HasPrefix(found[1].Frequency, frequency) {
			t.Errorf("the second channel reports %q, wanted %q", found[1].Frequency, frequency)
		}
	})
}

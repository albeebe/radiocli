// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/15/2026

package discover

import (
	"regexp"
	"time"

	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/hpdb"
)

// conventionalKind is the scanner's word for a system that is not trunked.
const conventionalKind = "Conventional"

// defaultFor is how long a sweep runs when nothing says otherwise. Long enough
// for a quiet channel to speak up, short enough to wait for.
const defaultFor = 5 * time.Minute

// The menu entries a run steps through, spelled as the scanner spells them.
const (
	discoveryEntry    = "Discovery"
	conventionalEntry = "Conventional Discovery"
	reviewEntry       = "Review Discovery"
	resultsEntry      = "Conv Discovery Results"

	newSessionEntry    = "New Session"
	limitsEntry        = "Set Limit Frequencies"
	compareEntry       = "Set Compare to Database"
	recordEntry        = "Set Record Duration"
	timeOutEntry       = "Set Time-Out Timer"
	modulationEntry    = "Set Modulation"
	stepEntry          = "Set Step"
	deleteSessionEntry = "Delete Session"

	reviewRunEntry = "Review Run Results"
	summaryEntry   = "Summary"
	deleteRunEntry = "Delete this Run"
	resumeRunEntry = "Resume this Run"
)

// upperLimitTitle heads the second of the two limit screens. Accepting the
// lower limit is what opens it, so seeing it is proof the lower one was taken.
const upperLimitTitle = "Set Upper Limit"

// resumePrompt is what the scanner asks before it carries on with a run.
const resumePrompt = "Do you want to resume?"

// What the scanner shows where a list would go, when there is nothing to put in
// it: the list of runs, and the summary of a run that heard nothing.
const (
	noRunsNotice = "No Discovery Results"
	noHitsNotice = "No Run Results"
)

// The settings a session is given, where the scanner's own defaults would spoil
// the answer, and which nobody is offered a choice about.
//
// Comparing with the database is on by default and leaves out every frequency
// the scanner already knows, which reads as those channels having been silent.
//
// Recording is on by default and writes audio to the memory card for every hit.
// Nobody asked this command for recordings.
const (
	compareSetting = "Off"
	recordSetting  = "None"
)

// defaultTimeOut is how long a sweep stays on one signal when nothing says
// otherwise. The scanner's own default is for ever, and then the sweep stops for
// good on the first signal that never ends, such as a weather broadcast.
const defaultTimeOut = "10s"

// auto is the choice that leaves a setting to the scanner.
const auto = "auto"

// modulations are the ways of listening a session can be given, as the scanner
// spells them.
var modulations = []string{"Auto", "AM", "NFM", "FM", "WFM", "FMB"}

// steps are the distances between frequencies a session can be given.
var steps = []choice{
	{typed: auto, entry: "Auto", stored: "Auto"},
	{typed: "2.5", entry: "2.5 kHz", stored: "2500"},
	{typed: "3.125", entry: "3.125kHz", stored: "3125"},
	{typed: "5", entry: "5.0 kHz", stored: "5000"},
	{typed: "6.25", entry: "6.25kHz", stored: "6250"},
	{typed: "7.5", entry: "7.5 kHz", stored: "7500"},
	{typed: "8.33", entry: "8.33kHz", stored: "8333"},
	{typed: "10", entry: "10.0 kHz", stored: "10000"},
	{typed: "12.5", entry: "12.5 kHz", stored: "12500"},
	{typed: "15", entry: "15.0 kHz", stored: "15000"},
	{typed: "20", entry: "20.0 kHz", stored: "20000"},
	{typed: "25", entry: "25.0 kHz", stored: "25000"},
	{typed: "50", entry: "50.0 kHz", stored: "50000"},
	{typed: "100", entry: "100.0 kHz", stored: "100000"},
}

// timeOuts are how long a session can stay on one signal.
var timeOuts = []choice{
	{typed: "off", entry: "Off", stored: "Off"},
	{typed: "10s", entry: "10 sec", stored: "10 sec"},
	{typed: "30s", entry: "30 sec", stored: "30 sec"},
	{typed: "60s", entry: "60 sec", stored: "60 sec"},
}

// runSuffix joins a session's name to the number the scanner gives a run of it,
// as in "RC 1215-114355_RUN0001". The number counts every run the scanner holds
// rather than this session's, so it cannot be predicted and is looked for.
const runSuffix = "_RUN"

// sessionLayout names a session for the moment it was created, as
// "RC 1215-114355". The scanner's menus cut a row at 22 characters, and this
// leaves exactly enough of them for the run's suffix, so no two runs can look
// alike in the list they are deleted from.
const sessionLayout = "RC 0102-150405"

// noSignal is what the scanner reports for a strength it has no reading of.
const noSignal = -999

// failedReads is how many readings in a row may fail before a sweep is given up
// on. One can be lost to a busy port; this many means the scanner has gone.
const failedReads = 10

// stopPolls is how many times to look for the scanner having left discovery
// before saying it has not.
const stopPolls = 40

// titlePolls is how many times to look for a screen that something just done
// should have opened.
const titlePolls = 60

// wrapUpBudget bounds what happens after a sweep: reading the results, deleting
// the session and going back to scanning. It runs on a clock of its own so that
// Ctrl-C ends the sweep and not the tidying up.
const wrapUpBudget = 2 * time.Minute

// pollGap is how long to leave between readings during a sweep, and screenGap
// between looks at a screen that is changing. They are vars so the tests can
// shorten them.
var (
	pollGap   = 50 * time.Millisecond
	screenGap = 50 * time.Millisecond
)

// now tells the time. It is a var so the tests can say what time it is.
var now = time.Now

// runNumber matches what follows a session's name in the name of a run of it. A
// run can be renamed on the scanner, so anything looser could take somebody's own
// name for one.
var runNumber = regexp.MustCompile(`^` + runSuffix + `\d+$`)

// summaryRow matches one row of a run's summary, such as
// " 31s   87hit 156.080000": time recorded, times heard, frequency. The time is
// skipped, because it counts recorded audio and these sessions record none.
var summaryRow = regexp.MustCompile(`(\d+)\s*hit\s+(\d+\.\d+)`)

// channelMap holds what the scanner is already set up to scan.
type channelMap struct {
	// names are the places each frequency is stored, keyed by the frequency in
	// hertz.
	names map[int64][]string

	// short are the lists that did not arrive whole. A channel
	// missing from names may be in one of these.
	short []string
}

// choice is one value of a setting, in each of the forms it goes by.
type choice struct {
	typed  string // What is typed on the command line
	entry  string // The menu entry that chooses it
	stored string // What the scanner reports once it is chosen
}

// found is one frequency a sweep heard.
type found struct {
	// Frequency is the frequency as the scanner writes it, such as
	// "156.080000MHz".
	Frequency string `json:"frequency"`

	// Hits is how many times the scanner stopped on it. It is 1 for a signal
	// that was still coming in when the sweep ended and had yet to be logged.
	Hits int `json:"hits"`

	// HeardSeconds is roughly how long a signal was present, measured by this
	// tool while the sweep ran. Zero means a hit too short to catch.
	HeardSeconds float64 `json:"heardSeconds"`

	// Tone is the tone or code decoded on it, and is absent when none was.
	Tone string `json:"tone,omitempty"`

	// Signal is the strongest reading taken, in dBm. It is null when the signal
	// had gone before it could be measured.
	Signal *int `json:"signal"`

	// Known names every place the frequency is already stored in a list being
	// scanned, as "system / department / channel". It is empty when it is in
	// none of them.
	Known []string `json:"known"`

	// Database is the likeliest user of the frequency according to the imported
	// database. It is absent when nothing there is likely, and when none has
	// been imported.
	Database *hpdb.Match `json:"database,omitempty"`
}

// heard is what was measured on one frequency while the sweep ran.
type heard struct {
	duration time.Duration // How long a signal was present
	tone     string        // The last tone or code decoded, empty for none
	signal   *int          // The strongest reading, nil when there was none
}

// lookup is what is needed to put names to frequencies.
type lookup struct {
	database *hpdb.Database // The imported database
	from     hpdb.Position  // Where the scanner is
}

// options are what a run was asked to do.
type options struct {
	lower      device.Frequency // The bottom of the range, zero when resuming
	upper      device.Frequency // The top of the range, zero when resuming
	modulation string           // How to listen, as the scanner spells it
	step       choice           // The distance between frequencies
	timeOut    choice           // How long to stay on one signal
	length     time.Duration    // How long to sweep
	keep       bool             // Leave the session on the scanner afterwards
	newOnly    bool             // Leave out frequencies already being scanned
	resume     string           // The session or run to carry on, empty to start one
}

// report is the answer, and the shape of the JSON.
type report struct {
	// Lower and Upper are the ends of the range that was swept.
	Lower string `json:"lower"`
	Upper string `json:"upper"`

	// Seconds is how long the sweep ran, which is less than was asked for when
	// it was stopped early.
	Seconds float64 `json:"seconds"`

	// Found is every frequency heard, busiest first.
	Found []found `json:"found"`

	// Looked is whether the frequencies were looked up in the imported database.
	Looked bool `json:"databaseChecked"`

	// LeftOut is how many more were heard and left out of Found for being
	// known already. It is null unless that was asked for.
	LeftOut *int `json:"leftOut,omitempty"`

	// Unchecked names the lists that could not be compared in full, so a
	// frequency in one of them may be reported as not known.
	Unchecked []string `json:"unchecked"`

	// Session is the name to resume the sweep by when it was left on the
	// scanner, and is absent when it was deleted.
	Session string `json:"session,omitempty"`
}

// saved is one session stored on the scanner with its runs, or a run whose
// session is gone.
type saved struct {
	// Name is what to resume it or delete it by.
	Name string `json:"name"`

	// Lower and Upper are the ends of the range it sweeps. They are absent on a
	// run whose session is gone, and on a session the scanner left out of its
	// own list, because the scanner does not say.
	Lower string `json:"lower,omitempty"`
	Upper string `json:"upper,omitempty"`

	// Runs are the runs it has made, by their full names.
	Runs []string `json:"runs"`
}

// sweep is what was seen while a session ran.
type sweep struct {
	heard   map[int64]*heard // What was measured, keyed by frequency in hertz
	elapsed time.Duration    // How long it ran
	lower   device.Frequency // The bottom of the range the scanner says it is sweeping
	upper   device.Frequency // The top of it
	logged  int              // How many frequencies the scanner said it had logged
	early   string           // Why it stopped before its time, empty when it did not
}

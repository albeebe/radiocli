// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package hunt

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// bookVersion marks the layout of a saved file, so a later layout can be told
// from this one rather than half read.
const bookVersion = 1

// broadcastTurn is the longest one turn in a broadcast band lasts. Television
// and FM stop the search almost constantly, so a whole lap of them would cost
// more than every other band together.
const broadcastTurn = 20 * time.Second

// checkWait is how long a check of one frequency waits for a signal. Measured on
// an SDS150, a signal that never stops opened the receiver within this on 155 of
// 156 visits, and within half of it on fewer than half.
const checkWait = 1600 * time.Millisecond

// constantLeads is how many constant leads may stand in as proof that the
// receiver works. Each one costs a wait when it does not.
const constantLeads = 3

// constantMiss is how many checks there have to be for each one missed, for a
// lead still to count as constant. The odd check of a signal that never stops is
// missed, so a single miss must not rule one out forever.
const constantMiss = 10

// defaultFor is how long a hunt runs when nothing says otherwise. One turn
// through the voice bands takes about three minutes of it.
const defaultFor = 5 * time.Minute

// digitalData is how the scanner describes a signal it can tell is data.
const digitalData = "Data"

// enoughChecks is how many checks it takes to call a lead constant.
const enoughChecks = 3

// failedReads is how many readings in a row may fail before a hunt is given up
// on. One can be lost to a busy port; this many means the scanner has gone.
const failedReads = 10

// heardEnough is how many times a lead is stopped on before the search passes
// it by. The checks keep track of it after that, for less time.
const heardEnough = 2

// highScore and mediumScore are where the likelihoods begin. See rate.
const (
	highScore   = 3
	mediumScore = 1
)

// holdGrace is how long the scanner is given to start searching after being
// told to. Pressing the key again sooner would park it rather than start it.
const holdGrace = 300 * time.Millisecond

// hopSize is how far past a signal the search starts again. It is the spacing
// the scanner itself searches most bands at.
const hopSize = 12_500 * device.Hertz

// How likely a lead is to be voice.
const (
	likelihoodHigh   = "high"
	likelihoodMedium = "medium"
	likelihoodLow    = "low"
)

// maxStrays is how many times the scanner may be found doing something else, or
// refuse to search, before a hunt gives up. Finishing a band starts the count
// again.
const maxStrays = 10

// minSquelch is the lowest squelch a hunt is any use at. At 1 the search stops
// on static nearly everywhere. Levels 2, 3, 5 and 8 all did equally well.
const minSquelch = 2

// noisyTones is how many different tones make a lead look like noise. A real
// channel can be shared by two users with a tone each, while noise read a
// different one nearly every time.
const noisyTones = 3

// noSignal is the level the scanner gives when it has nothing to measure.
const noSignal = -999

// otherTurns is how many of the other bands are searched in each round, after
// all of the voice bands. It puts about half the time on the voice bands.
const otherTurns = 4

// How often a lead is on the air.
const (
	patternConstant     = "constant"
	patternIntermittent = "intermittent"
	patternUnknown      = "unknown" // Not checked often enough to say
)

// pollGap is how long to leave between readings. Asking without a pause slows
// the search itself: this much made it a third faster and caught as much.
const pollGap = 20 * time.Millisecond

// quickSearch begins the name of every mode the scanner reports while it is in
// Quick Search, held or not.
const quickSearch = "Quick Search"

// quietLimit is how long nothing at all may open the receiver before it is
// checked against a signal known to be there.
const quietLimit = 2 * time.Minute

// The reasons a lead can be given for its likelihood.
const (
	reasonVoiceBand = "in a band mostly used for voice"
	reasonWeather   = "a weather radio channel"
	reasonTone      = "has a tone or code"
	reasonDigital   = "digital voice"
	reasonComesGoes = "comes and goes"
	reasonToneMoves = "tone keeps changing, which is how noise reads"
	reasonBroadcast = "in a band used for radio and television broadcasts"
	reasonData      = "data rather than voice"
	reasonNothing   = "nothing about it says voice"
)

// What the report says about the receiver.
const (
	receiverWorking   = "working"   // A signal was heard, so it works
	receiverStopped   = "stopped"   // It stopped hearing signals known to be there
	receiverUnchecked = "unchecked" // It was quiet, with nothing to check against
)

// recheckGap is how long a lead waits for its first check, and mostGap is the
// longest it ever waits. Every check adds another recheckGap to the wait for the
// next. The first few say nearly all there is to know, and at a minute apart they
// took a fifth of a hunt that could have been searching.
const (
	recheckGap = time.Minute
	mostGap    = time.Hour
)

// recheckShare is how much of a hunt goes on checking leads already found: one
// part in this many.
const recheckShare = 5

// referenceTries is how many times every reference has to be silent before the
// receiver is called dead.
const referenceTries = 3

// sameSignal is how close two readings have to be to count as one frequency. It
// is just under the closest spacing channels are given, which is 6.25 kHz.
const sameSignal = 6 * device.Kilohertz

// saveGap is how often the file is brought up to date during a hunt.
const saveGap = 30 * time.Second

// silentEnough is how many times a frequency can stop the search with nothing
// there before it is passed by, and silentFor is how long it is passed by for.
// It is not for good, because a short transmission looks just the same.
const (
	silentEnough = 3
	silentFor    = 30 * time.Minute
)

// The times that decide how long to stay once the search has stopped.
//
// silentWait is how long to wait for a signal to open the receiver. Of 52 that
// did, one took longer. closedWait is how long to wait for one that has stopped
// to come back. A signal with no tone yet gets firstStay, because some codes take
// nearly three seconds to read, and one whose tone is known gets laterStay.
// toneStay is all a signal gets, counted from when it opened the receiver, once a
// tone has been read.
const (
	silentWait = 800 * time.Millisecond
	closedWait = 500 * time.Millisecond
	firstStay  = 3 * time.Second
	laterStay  = 1600 * time.Millisecond
	toneStay   = time.Second
)

// slack is how far below where the search was started a reading may fall and
// still belong to it. Anything lower means the search has come round again.
const slack = 200 * device.Kilohertz

// startReads is how many readings the scanner has to reach the band it was sent
// to before it is sent again.
const startReads = 20

// stopReads and stopTime are how long one frequency has to be reported before
// the search counts as having stopped on it. It moves on many times a second.
const (
	stopReads = 3
	stopTime  = 90 * time.Millisecond
)

// wrapUpBudget bounds the return to scanning. It runs on a clock of its own so
// that Ctrl-C ends the hunt and not the tidying up.
const wrapUpBudget = 30 * time.Second

// absPath resolves the name of the file. It is a var so tests can drive the
// failure, which takes a working directory that has been deleted.
var absPath = filepath.Abs

// broadcastBands are television and FM radio, one short turn to a round. The top
// of the second is aircraft navigation, which is reached as the stations below
// it are learned and passed by.
var broadcastBands = []device.Band{
	{Lower: 54 * device.Megahertz, Upper: 88 * device.Megahertz},
	{Lower: 88 * device.Megahertz, Upper: 118 * device.Megahertz},
	{Lower: 174 * device.Megahertz, Upper: 216 * device.Megahertz},
}

// errReceiver says that the receiver has stopped hearing anything. It has been
// seen once on an SDS150, which went on answering every command and reporting a
// search in progress. Changing modes did not bring it back, and a restart did.
var errReceiver = errors.New("the scanner has stopped receiving, though it still answers: " +
	"turn it off and on again, and check the antenna")

// errTaken says that the scanner would not stay in Quick Search.
var errTaken = errors.New("the scanner keeps leaving the search: leave its keys alone " +
	"while a hunt runs, and try again")

// marshalJSON encodes the file, and writeTemp writes it beside where it is to
// go. They are vars so tests can drive failures a healthy disk will not produce.
var (
	marshalJSON = json.MarshalIndent
	writeTemp   = writeBeside
)

// noisePatterns are where an SDS150 hears itself: every frequency that is offset
// above a multiple of every. They took a third of the time in a sweep that
// stopped on them. They were measured on one radio, and that they come from
// inside it is an inference.
var noisePatterns = []struct {
	every, offset, width device.Frequency
}{
	{12 * device.Megahertz, 0, 20 * device.Kilohertz},
	{12 * device.Megahertz, 162_500 * device.Hertz, 12 * device.Kilohertz},
	{12 * device.Megahertz, 11_837_500 * device.Hertz, 12 * device.Kilohertz},
	{4 * device.Megahertz, 0, 13 * device.Kilohertz},
	{12 * device.Megahertz, 6_500 * device.Kilohertz, 13 * device.Kilohertz},
	{12 * device.Megahertz, 8_900 * device.Kilohertz, 13 * device.Kilohertz},
}

// now tells the time, and pause waits. They are vars so the tests can run a hunt
// of hours on a clock of their own.
var (
	now   = time.Now
	pause = wait
)

// otherBands are everything else the scanner receives but broadcast, a few to a
// round. They are cut into pieces so that a round is not held up by a long one.
var otherBands = []device.Band{
	{Lower: 25 * device.Megahertz, Upper: 54 * device.Megahertz},
	{Lower: 137 * device.Megahertz, Upper: 150 * device.Megahertz},
	{Lower: 216 * device.Megahertz, Upper: 225 * device.Megahertz},
	{Lower: 225 * device.Megahertz, Upper: 265 * device.Megahertz},
	{Lower: 265 * device.Megahertz, Upper: 305 * device.Megahertz},
	{Lower: 305 * device.Megahertz, Upper: 345 * device.Megahertz},
	{Lower: 345 * device.Megahertz, Upper: 380 * device.Megahertz},
	{Lower: 380 * device.Megahertz, Upper: 406 * device.Megahertz},
	{Lower: 406 * device.Megahertz, Upper: 428 * device.Megahertz},
	{Lower: 428 * device.Megahertz, Upper: 450 * device.Megahertz},
	{Lower: 470 * device.Megahertz, Upper: 490 * device.Megahertz},
	{Lower: 490 * device.Megahertz, Upper: 512 * device.Megahertz},
	{Lower: 758 * device.Megahertz, Upper: 764 * device.Megahertz},
	{Lower: 776 * device.Megahertz, Upper: 800 * device.Megahertz},
	{Lower: 800 * device.Megahertz, Upper: 823_987_500 * device.Hertz},
	{Lower: 894_012_500 * device.Hertz, Upper: 927 * device.Megahertz},
	{Lower: 927 * device.Megahertz, Upper: 960 * device.Megahertz},
	{Lower: 1240 * device.Megahertz, Upper: 1270 * device.Megahertz},
	{Lower: 1270 * device.Megahertz, Upper: 1300 * device.Megahertz},
}

// stations are where broadcasts are, and how much of the range each takes. A
// television station fills its whole channel, and stops the search every 50 kHz
// across it, so without this one station becomes over a hundred leads. The
// spacing is that of North America, and anywhere else the worst it can do is
// count two stations as one.
var stations = []struct {
	band  device.Band
	width device.Frequency
}{
	{device.Band{Lower: 54 * device.Megahertz, Upper: 72 * device.Megahertz}, 6 * device.Megahertz},
	{device.Band{Lower: 76 * device.Megahertz, Upper: 88 * device.Megahertz}, 6 * device.Megahertz},
	{device.Band{Lower: 88 * device.Megahertz, Upper: 108 * device.Megahertz}, 200 * device.Kilohertz},
	{device.Band{Lower: 174 * device.Megahertz, Upper: 216 * device.Megahertz}, 6 * device.Megahertz},
}

// voiceBands are the bands searched in every round: aircraft, VHF and UHF land
// mobile, and the 700 and 800 MHz public safety bands.
var voiceBands = []device.Band{
	{Lower: 118 * device.Megahertz, Upper: 137 * device.Megahertz},
	{Lower: 150 * device.Megahertz, Upper: 174 * device.Megahertz},
	{Lower: 450 * device.Megahertz, Upper: 470 * device.Megahertz},
	{Lower: 764 * device.Megahertz, Upper: 776 * device.Megahertz},
	{Lower: 849_012_500 * device.Hertz, Upper: 868_987_500 * device.Hertz},
}

// voiceFormats are the digital formats that carry a voice, as the scanner
// spells them: P25, DMR and the four it has for NXDN.
var voiceFormats = map[string]bool{
	"P25": true, "DMR": true, "NX9": true, "NX4": true, "ND9": true, "ND4": true,
}

// weatherChannels are the seven weather broadcasts of the United States and
// Canada. They never stop, which makes them the proof that a receiver works.
// One of them, 162.500, also fits a noise pattern.
var weatherChannels = []device.Frequency{
	162_400 * device.Kilohertz,
	162_425 * device.Kilohertz,
	162_450 * device.Kilohertz,
	162_475 * device.Kilohertz,
	162_500 * device.Kilohertz,
	162_525 * device.Kilohertz,
	162_550 * device.Kilohertz,
}

// book is everything a hunt has learned, and the layout of the saved file.
type book struct {
	// Version is the layout, which is bookVersion.
	Version int `json:"version"`

	// Other and Broadcast are which band of each kind comes next, so that a
	// short hunt carries on round the range rather than starting it again.
	Other     int `json:"other"`
	Broadcast int `json:"broadcast"`

	// Leads is everything heard.
	Leads []*lead `json:"leads"`
}

// hunter is one hunt in progress.
type hunter struct {
	app    *appcontext.App
	client *device.Scanner
	book   *book
	path   string // The file to keep up to date, empty for none

	began, end time.Time                        // When it started, and when it is to stop
	saved      time.Time                        // When the file was last written
	saveFailed bool                             // Whether a failed save has been mentioned
	from       map[device.Band]device.Frequency // Where to carry on in a band left part way
	searched   map[device.Band]bool             // The bands gone right through
	silent     map[device.Frequency]silence     // The frequencies that stopped the search for nothing

	lastOpen   time.Time          // When the receiver last opened, or the hunt began
	heardAny   bool               // Whether it has opened at all
	references []device.Frequency // The weather channels heard at the start
	started    time.Time          // When the search was last set going
	rechecking time.Duration      // How long checks have taken
	strays     int                // How often the scanner was found elsewhere
	unproven   bool               // Whether it went quiet with nothing to check against
}

// lead is one frequency something was heard on.
type lead struct {
	// Frequency is the frequency as the scanner writes it, such as
	// "155.550000MHz".
	Frequency string `json:"frequency"`

	// Modulation is how the scanner listened to it, such as "NFM".
	Modulation string `json:"modulation"`

	// Tones is every different tone or code read, in the order they came.
	Tones []string `json:"tones"`

	// Digital is the digital format decoded, and is absent for analog.
	Digital string `json:"digital,omitempty"`

	// Signal is the strongest reading taken, in dBm. It is null when the signal
	// had gone before it could be measured.
	Signal *int `json:"signal"`

	// Heard is how many times the search stopped on it and heard something.
	Heard int `json:"heard"`

	// Checked is how many times it was gone back to, and Answered is how many
	// of those found it on the air.
	Checked  int `json:"checked"`
	Answered int `json:"answered"`

	// FirstHeard and LastHeard are when it was on the air.
	FirstHeard time.Time `json:"firstHeard"`
	LastHeard  time.Time `json:"lastHeard"`

	// Pattern is "constant", "intermittent" or "unknown".
	Pattern string `json:"pattern"`

	// Likelihood is how likely it is to be voice: "high", "medium" or "low".
	Likelihood string `json:"likelihood"`

	// Reasons is what the likelihood rests on.
	Reasons []string `json:"reasons"`

	at    device.Frequency // Frequency as a number
	live  bool             // Whether it was on the air during this hunt
	tried time.Time        // When it was last checked in this hunt
	score int              // What the likelihood came from, for sorting
}

// options are what a run was asked to do.
type options struct {
	length time.Duration // How long to hunt
	save   string        // The file to keep, empty for none
}

// reading is what the scanner said it was doing at one instant of a search.
type reading struct {
	at         device.Frequency // The frequency it was on, zero when it named none
	modulation string           // How it was listening
	tone       string           // The tone decoded, empty unless the receiver was open
	digital    string           // The digital format decoded, on the same terms
	signal     *int             // The strength, nil when there was none to give
	searching  bool             // Whether it was in Quick Search at all
	held       bool             // Whether it was parked rather than moving
	open       bool             // Whether a signal had opened the receiver
	when       time.Time        // When it was taken
}

// report is the answer, and the shape of the JSON.
type report struct {
	// Seconds is how long the hunt ran, which is less than was asked for when it
	// was stopped early.
	Seconds float64 `json:"seconds"`

	// Receiver is "working", "stopped" or "unchecked". Anything but the first
	// means that silence proves nothing.
	Receiver string `json:"receiver"`

	// Leads is everything heard, likeliest to be voice first.
	Leads []*lead `json:"leads"`

	// NotSearched is the bands this hunt did not get right through.
	NotSearched []string `json:"notSearched"`

	// File is where the leads were saved, in full, and is absent when they were
	// not.
	File string `json:"file,omitempty"`
}

// silence is a frequency that stopped the search with nothing there.
type silence struct {
	times int       // How often
	last  time.Time // The last time
}

// visit is what one stay on a frequency came to.
type visit struct {
	at         device.Frequency // The frequency
	modulation string           // How the scanner listened
	tones      []string         // The tones read while the receiver was open
	digital    string           // The digital format decoded
	signal     *int             // The strongest reading, nil when there was none
	heard      bool             // Whether a signal opened the receiver
	left       bool             // Whether the scanner moved on before it was over
}

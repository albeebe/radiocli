# Finding what is on the air

How to get the SDS150 to find frequencies people are talking on, without telling
it where to look. This covers the goal, every way of searching I tried, what
each one is good for, and the design that came out of it.

Measured on one SDS150, firmware 1.00.37, in one place with one antenna, on the
afternoon and evening of 2026-12-15. How many signals there are to find belongs
to that place and time. How the radio behaves while looking should not.

Nothing here is built yet. [protocol.md](protocol.md) has the commands this
leans on.

---

## The goal

One command that finds frequencies around you that are likely to be carrying
voice, and keeps getting better at it for as long as you let it run.

- **It covers the whole range the radio can tune.** Some parts get visited more
  often than others. No part is dropped.
- **It is useful whenever you stop it.** Five minutes, five hours and five days
  are the same command. A longer run finds more.
- **It finds candidates. It does not prove them.** Something else will check the
  audio afterwards. That makes a missed voice channel worse than a dud, so
  anything uncertain stays on the list, ranked lower.
- **Voice that never stops counts too**, such as a weather broadcast. Being on
  all the time is not a reason to throw a signal out.
- **It does not need the database.** Not every radio can be assumed to have one.
  It can add names when it is there, and it makes a good answer key for testing.

## What I tried

| Method | Speed | What it is good for | What is wrong with it |
| ------ | ----- | ------------------- | --------------------- |
| [Quick Search](#quick-search) | about 15 minutes for nearly everything | Finding unknowns | Says little about a signal unless you stay |
| [Conventional Discovery](#conventional-discovery) | about 28 minutes for the same range | Finding unknowns with no code | Over 11 seconds on every steady signal |
| [Waterfall](#the-waterfall) | 17 MHz at a time, ten times a second | Seeing strong signals quickly | Misses weak ones and raises false leads |
| [Database scan](#the-database-scan) | about 47 seconds for everything known nearby | Known channels, with names | Needs the database, finds nothing new |
| [Close Call](#close-call) | not measured | Probably very close transmitters | Heard nothing in 3 minutes |

### Quick Search

This is the one to build on. `QSH` parks the radio on a frequency, and soft key
3 then searches upward from there, through everything up to 1300 MHz:

```
->  QSH,01500000     <- QSH,OK     hold on 150 MHz
->  KEY,C,P          <- KEY,OK     search upward from here
```

There is no session to create or delete and no stored setting to put back. The
same two commands sent again, from just above a signal, leave that signal at
once. So the program decides how long to stay, and skipping something it already
knows is the same move made sooner.

| | Measured |
| - | -------- |
| Catching two steady weather channels | 42 of 72 passes |
| Speed on that test, at 162 MHz | 0.68 MHz a second |
| A stop, listening for 1 second | 1.4 seconds |
| A stop, listening for 1.6 seconds | about 2 seconds |
| Skipping a known signal | 0.12 to 0.2 seconds |
| One lap of the main voice bands | 3.2 minutes |
| One lap of everything else | 12 minutes |

The laps leave out 54 to 88, 88 to 118 and 174 to 216 MHz. Television and FM
broadcast stop the radio almost constantly there.

### Conventional Discovery

This is what `discover` drives. It works, and it is the only one of these that
keeps its own log. The trouble is the stops. The shortest time-out it offers is
10 seconds, and measured from outside a steady signal costs 11.4.

Over every band but broadcast, a lap took 28 minutes, of which about 12 was
searching. Three bands ran out of time before finishing a lap, so part of the 28
is extrapolated.

### The waterfall

It looked like the answer, because it sees 17 MHz at once. It is not sensitive
enough:

- **At 17.28 MHz wide**, it flagged none of seven known signals the receiver
  could hear.
- **At 2.88 MHz wide**, it found three of the five that were on the air at the
  time, and four with a looser threshold. I picked the thresholds after seeing
  the data, so expect worse in use.
- **Most of its leads were nothing.** I tuned to 131 of them twice each, and the
  receiver heard a signal on 4. It heard none on 40 random frequencies.

It may still be worth something for strong, short transmissions. Many of its
false peaks were there on every pass, so a version that learned the background
and reported only changes would do better. I have not tried that.

### The database scan

With only the full database switched on, the radio got round everything it knew
nearby in about 47 seconds. Polling saw at least 376 different channels in five
minutes, and it stopped on three transmissions, all voice channels with names.
Nothing I can do from outside comes close to that speed.

It is out of the design because of the goal, not because it is bad. Two things
to know if it is ever used: it skips any channel whose service type is switched
off, and switching lists takes about 15 seconds each way.

### Close Call

Three minutes in Close Call Only mode, no hits. It is meant for strong signals
close by, so that may be a fair answer about the neighborhood rather than about
Close Call. It needs a test with a transmitter at a known distance before anyone
writes it off.

## What decides whether a signal is found

### One pass proves very little

This surprised me most. Two weather channels came in steadily, at about -90 and
-98 dBm, every time I tuned to them. A sweep went straight past them on most
passes. They were not off the air. The radio does not stay on each step long
enough to be sure.

So "nothing found" after one lap is close to no information. Laps have to be
repeated, and a fast lap that misses things is not a fast lap.

### The step size matters more than it looks

I swept 161 to 164 MHz with Discovery at six step sizes and counted how often it
stopped on those two channels as it passed them:

| Step | Speed | Caught |
| ---- | ----- | ------ |
| 2.5 kHz | 0.18 MHz a second | 3 of 4 |
| 5 kHz | 1.03 MHz a second | 2 of 20 |
| 6.25 kHz | 0.45 MHz a second | 4 of 5 |
| 12.5 kHz | 0.90 MHz a second | 4 of 10 |
| 25 kHz | 1.19 MHz a second | 6 of 7 |
| Auto | 0.89 MHz a second | 5 of 11 |

The counts are small. The gap between 5 kHz and the rest is not.

At 5 kHz the radio takes 130 to 210 steps a second, and at most other sizes about
70. My guess is that the faster rate leaves too little time on each step to
notice a weak signal.

25 kHz did well because weather channels sit 25 kHz apart, so this was its best
case. A channel between its steps was not tested.

Quick Search reports its step as `Auto`. I did not find out whether that can be
changed without going through the menus.

### Look often, do not listen long

A channel in use 2% of the time is silent for 98 visits in 100, however long you
wait on any one of them. Staying on a silent frequency buys almost nothing, and
the same time spent on more laps buys more chances. The time to stay is when
there is something there.

If traffic were spread evenly and every pass caught what it passed, which it does
not, 60 laps would find a 2% channel about 70% of the time. A channel in use 0.1%
of the time would need about 2,300 laps to reach 90%. Those are the best case.

### The radio hears itself

In the Discovery sweep, 73 of 148 stops fell on four patterns and took a third of
the time:

| Pattern | Example |
| ------- | ------- |
| Multiples of 12 MHz, and 162.5 kHz either side of them | 144.000, 144.160, 167.8375 |
| Multiples of 4 MHz | 400.000, 928.000 |
| 6.5 MHz above a multiple of 12 | 138.500, 258.500 |
| 8.9 MHz above a multiple of 12 | 428.900, 908.900 |

About 2% of frequencies would fit one of those by chance, so they are real
patterns. That they come from inside the radio is my inference. The test would be
to repeat the sweep with no antenna, or on a second radio.

**Do not skip them blindly.** 162.500 is 6.5 MHz above a multiple of 12, and it is
also a weather channel.

The squelch opens on these the same as on anything else, so the receiver cannot
tell them apart from a transmission. It opens on television pilot tones as well,
such as 500.31 and 506.31 MHz.

Between 25 and 54 MHz there was a great deal that looked like electrical
interference: many brief stops, at similar strengths, in the same sweep. That
will vary with the place.

## An hour of it

I ran Quick Search for 61 minutes, spending about half the time on the main voice
bands and half on everything else, with a half-second recheck of each find in
between. It found 62 frequencies with a signal, 12 of them in that noisy low
band. Leaving those out:

| Minutes | 0-10 | 10-20 | 20-30 | 30-40 | 40-50 | 50-60 |
| ------- | ---- | ----- | ----- | ----- | ----- | ----- |
| New | 20 | 3 | 4 | 3 | 11 | 7 |

**A quiet band is not an empty one.** The voice bands found nothing for three
laps in the middle, and I concluded that time should move elsewhere. They then
produced 7 of the next 16 finds, including the first one confirmed as a voice
channel, by its frequency and its digital code against the database.

Three things I would change:

- **Stay longer for tones.** Leaving after about a second and a half, it read
  almost none, and a tone is one of the best signs of a voice channel.
- **Recheck for longer than half a second.** A weather channel that never goes
  off the air came back silent on half its rechecks.
- **Expect the finds to come in waves**, because people do. One evening hour says
  nothing about a weekday morning.

## The design that follows

1. **Lap the whole range with Quick Search**, voice bands first, so a short run
   still returns something.
2. **Skip what is settled**: the radio's own noise, television, and anything
   already caught a few times. The rechecks look after those.
3. **On a new signal, stay long enough to read a tone**, then move on. On a silent
   stop, leave at once.
4. **Recheck finds between laps** to learn how often each is on. Constant and
   occasional are both worth knowing, and neither rules a signal out.
5. **Move time toward what is producing, slowly**, and always keep some for
   everywhere else.
6. **Save what it learns**, so tomorrow's five minutes starts from today's hour.

Each lead should carry what the next step needs to pick it up: the frequency and
modulation, any tone or code, the signal strength, whether it is constant or comes
and goes, how often and when it was last heard, and a score with its reasons. The
leads should come out as they are found, as JSON, because whatever checks the
audio shares the one receiver and has to take turns with this.

## Things that cost me time

**A late reply puts everything after it one behind.** Replies carry nothing that
says which command they answer. One slow answer, and my script read every later
one as the answer to the next question. It went on reporting sweeps that finished
in a hundredth of a second. Clear the buffer before each command, check that the
reply names the command that was sent, and treat a sweep that finishes impossibly
fast as an error.

**Check the process is really gone before trusting the next test.** Stopping a
wrapper does not always stop what it started, and two programs on one port read
each other's answers.

## Still unverified

- Anything longer than an hour, and any other time of day.
- How many of the finds are voice. One was confirmed. The rest have not been
  listened to.
- Whether one way of splitting the time beats another. An hour is too little to
  tell.
- Whether the noise patterns are the same on a second radio.
- Whether Close Call can run alongside Quick Search, or is worth a turn of its
  own.

# Finding what is on the air

How to get the SDS150 to find frequencies people are talking on, without telling
it where to look. This covers the goal, every way of searching I tried, what
each one is good for, and the design that came out of it.

Measured on one SDS150, firmware 1.00.37, in one place with one antenna, on the
afternoon, evening and night of 2026-12-15 and through the next day. How many
signals there are to find belongs to that place and time. How the radio behaves while looking should not.

The design at the end is built, as [`hunt`](../documentation/commands/hunt.md).
[protocol.md](protocol.md) has the commands it leans on.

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
and reported only changes should do better. It does, but
  [not by enough to earn its time](#wide-look-then-jump).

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

**The misses are random, which is good news.** I swept past nine steady signals
about 1,400 times. Tuned to directly, every one of them opened the receiver on
every visit. Swept past, they were caught about half the time, and repeating the
pass did what chance says it should:

| Passes | Caught | If each pass were independent |
| ------ | ------ | ----------------------------- |
| 1 | 52% | 52% |
| 2 | 73% | 74% |
| 3 | 83% | 84% |
| 4 | 89% | 90% |

So there is no need to hunt for the cause of each miss. Pass again. Starting the
sweep from a different frequency does not help: the search settles onto the same
steps whatever it starts from, and five starting offsets all caught between 50%
and 59%.

### Asking the radio too often slows it down

Polling scanner info as fast as the port allows, about 150 times a second, slows
the search itself:

| Pause between polls | Search speed | Caught per pass |
| ------------------- | ------------ | --------------- |
| None | 0.58 MHz a second | 57% |
| 0.02 seconds | 0.78 MHz a second | 53% |
| 0.06 seconds | 0.81 MHz a second | 44% |
| 0.15 seconds | 0.80 MHz a second | 47% |

Each figure for what was caught is good to about 7 points either way. A pause of
0.02 seconds is 34% faster and catches about the same, so it is the one to use.

### Squelch is not the answer

At squelch 1 the search stops on static almost everywhere and is useless. Levels
2, 3, 5 and 8 caught between 25% and 36% over 11 or 12 rounds each, all within
9 points of chance of one another. Leave it where it is.

### The step is already right

Quick Search has no step of its own to set, so I tried steps in a custom search
bank, over 14.6 MHz with three signals it could catch. `Auto` did the same as
12.5 kHz. 25 kHz went round nearly twice as fast and never saw the channel that
sits between its steps. 6.25 kHz took over three times as long and caught none
in two laps.

### How long a signal takes to show itself

**A recheck needs 1.6 seconds.** The figures after a direct jump, below, are from
the first night. After the radio was restarted the next day the same jump took
about 1.1 seconds, and I do not know why. With 0.8 second rechecks a weather
channel that never stops passed only 10 of 33. Waiting up to 1.6 seconds, six
steady signals opened on 155 of 156 visits. Stops made by the search did not slow
down: 1 in 52 took longer than 0.8 seconds.

After a direct jump a steady signal takes about half a second to open the
receiver, and 0.8 seconds catches nearly all of them. Stops made by the search
open in about 0.37 seconds, with the slowest at 0.8. Giving up at half a second
would have lost 8 of 82 signals to save 80 seconds in an hour, so wait the 0.8.

**A tone can be left over from the last frequency.** Three of nine tones read in
the timing test appeared 0.03 seconds after the jump, before the receiver opened,
and belonged to the frequency before. Ignore any tone seen before the receiver
opens. A digital code can also be slow: one steady signal took 2.3 to 2.9 seconds
to show its code, and did so on 6 of 22 visits.

**Staying longer reads more tones.** With the stay chosen at random, 3 seconds read
a tone or code on 6 of 38 stops and 1.6 seconds on 1 of 32. One frequency
showed three different tones, which is noise being misread. A tone only means
something if it comes back the same.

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

## Wide look, then jump

The waterfall failed as a way to find steady signals. Used to spot changes, it
does better. Learn what each 17 MHz view normally looks like, and when something
rises above that, send the receiver straight there with Quick Search.

| | Measured |
| - | -------- |
| Moving the view | 0.11 seconds |
| First fresh picture after a move | about 1.1 seconds |
| One look at 35 views, everything above 117 MHz but broadcast | 57 seconds |
| One jump, checking 200 kHz | about 1 second |

In 16 minutes it made 65 jumps, and 12 opened the receiver. None of 32 jumps to
random places did. Four of the 12 were the radio's own noise, which flickers, so it
needs the noise patterns as well as a learned background. The other eight were on three
frequencies, one of them caught six times. One of them, with a tone, never turned up in the
hour of Quick Search below.

It only sees strong signals, so it does not replace the laps. It looks for brief
strong ones about 15 times as often.

**Adding it to Quick Search did not help.** The next morning I alternated
four-minute blocks of Quick Search alone with blocks that opened with one wide
look, 12 minutes of each, then did it again with the order swapped. These are the
frequencies found above 54 MHz:

| | Quick Search alone | With a wide look |
| - | ------------------ | ---------------- |
| First run | 32 | 22 |
| Order swapped | 27 | 25 |
| Both runs, counting each frequency once | 42 | 34 |

The second run was close enough to be chance, so how much it costs is open. What
it gives back is not: the wide looks made 45 jumps over the two runs, and one
found a signal, which Quick Search alone had found too.

Quick Search alone repeated only 17 of its first 32 frequencies in the second run.
Twelve minutes is a sample, not a list.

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
- **Recheck for 1.6 seconds, not half of one.** A weather channel that never goes
  off the air came back silent on half its rechecks.
- **Expect the finds to come in waves**, because people do. One evening hour says
  nothing about a weekday morning.

## Another hour: how to split the time

Half an hour each, in five-minute turns. One followed a fixed rotation, the five
main voice bands and then four others. The other chose each next band by what it
had produced for the time spent, and how long since it was last searched. The
fixed rotation found 34 frequencies above 54 MHz and the other 25. Mine gave the
voice bands only a fifth of its searching, so this says that rule was worse, not
that every such rule would be.

The receiver passed all 27 checks in the hour.

## The design that follows

1. **Lap the whole range with Quick Search**, voice bands first, so a short run
   still returns something.
2. **Skip what is settled**: the radio's own noise, television, and anything
   already caught a few times. The rechecks look after those.
3. **On a new signal, stay long enough to read a tone**, then move on. On a silent
   stop, leave at once.
4. **Recheck finds between laps** to learn how often each is on. Constant and
   occasional are both worth knowing, and neither rules a signal out.
5. **Keep to a fixed rotation**, with about half the time on the voice bands.
6. **Save what it learns**, so tomorrow's five minutes starts from today's hour.

Each lead should carry what the next step needs to pick it up: the frequency and
modulation, any tone or code, the signal strength, whether it is constant or comes
and goes, how often and when it was last heard, and a score with its reasons. The
leads should come out as they are found, as JSON, because whatever checks the
audio shares the one receiver and has to take turns with this.

## What building it showed

**A search pauses for a moment on its way past.** Three readings of one frequency
within 90 milliseconds mostly meant a stop, and sometimes a pause it came out of by
itself. The first version sent it off again after every one and caught 14 of 42
chances at three steady signals. Left to go on by itself, it caught 20. Some of
that gap could be chance. The stops it recorded at frequencies with nothing on
them, about one a pass, went away altogether.

**Rechecks need spacing out.** At one a minute for each lead, they took a fifth of a
12 minute run and went back to steady signals eight times. Waiting a minute longer
after each check cut 148 checks to 47. That run found 28 frequencies above 54 MHz
and the one before it 24, though two runs can differ by that much anyway.

**A television station is one signal, not a hundred.** It stopped the search every
50 kHz and each stop became a lead. Anything in the same broadcast channel now
counts as the one station.

**It holds up for 45 minutes.** One run covered everything but the broadcast bands
in about half an hour, and heard 77 signals, 68 of them above 54 MHz. The
receiver was still working at the end, and new signals were still turning up in
the last minute.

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

**The receiver can die while everything else carries on.** Late in the evening the
radio went on answering every command, moving through frequencies and claiming to
search, and received nothing at all. Weather channels that had been there all
day were gone, the signal strength read -999 everywhere, and the waterfall sent
the same picture forever. It started about 100 seconds into a wide look, and I do
not know the cause. Changing modes did not bring it back. Two tests ran to the end
and reported zeros before I noticed.

So check the receiver, not only the connection. Every few minutes, tune to a
signal already known to be constant, or look for a waterfall picture that has
stopped changing. If it is dead, say so and stop, because an empty result looks
the same as a quiet night.

## Still unverified

- Anything longer than an hour.
- How many of the finds are voice. One was confirmed. The rest have not been
  listened to.
- What killed the receiver. Turning the radio off and on fixed it, and it has
  since got through two 27-minute runs, 12 wide looks included, without a repeat.
- Whether a wide look earns its place in a run of hours, where brief signals have
  more time to turn up.
- The best sensitivity for the wide look. That test was lost to the dead receiver.
- Whether the noise patterns are the same on a second radio.
- Whether Close Call can run alongside Quick Search, or is worth a turn of its
  own.

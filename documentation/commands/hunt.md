# hunt

Searches everything your scanner can receive and lists the frequencies likely to
be carrying voice. Run it to find out what is being broadcast around you when you
do not know where to look.

## Overview

`hunt` drives the scanner through its whole range, round after round, and notes
every frequency that opens the squelch. It covers all of it because you are not
expected to know the range, and it goes round again because one pass misses
about half of what is on the air. **A longer hunt finds more**, so run it for
five minutes or five days. For each frequency it reports how strong the signal
was, any tone or digital code, whether it is always there, and a guess at how
likely it is to be voice. **The guess is not made by listening.** It comes from
the band, the tone and how the signal behaves, so check a lead with
[`tune`](tune.md) before relying on it. It **stops the scanner scanning** for
as long as it runs, returns it afterwards, and changes none of the scanner's
settings or lists. It needs a scanner, which is the only one attached unless
`--device` names another.

## Usage

```
radiocli hunt [flags]
```

## Parameters

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `--for` | No | `5m0s` | How long to hunt. |
| `--save` | No | none | A file to keep the leads in, adding to any already there. |
| `-h`, `--help` | No | none | Print the command's help and exit. |

### `--for`

A number and a unit: `s` for seconds, `m` for minutes, `h` for hours. Units
combine, as in `1h30m`. There is no unit for days, so five days is `120h`. The
shortest accepted is `1s`.

The hunt can run a few seconds over while it finishes with a signal. Press Ctrl-C
to stop before the time is up. The command still reports what it found, still
returns the scanner to scanning, and exits with status `0`.

```
radiocli hunt --for 5h
```

### `--save`

Keeps the leads in this file. **Without it nothing is remembered**, and the next
hunt starts from nothing.

If the file exists, the hunt adds to what is in it and goes on round the bands
from where the last one stopped. If it does not, the hunt creates it. The folder
has to exist. A file that does not hold saved leads is refused and left as it was.

The file is brought up to date during the hunt, between bands, so another program
can read it as it grows. It is replaced whole each time, so a reader never sees
half of one. If it cannot be written during the hunt, the command says so on
stderr, carries on, and tries again.

Run through a [`daemon`](daemon.md), a relative path is taken from the folder the
daemon was started in. Give the full path there.

```
radiocli hunt --for 1h --save leads.json
```

### Global flags that change this command

- `--device` names the scanner to use. Get the value from the `port` column of
  [`devices`](devices.md). Only needed when more than one scanner is attached.
- `-o`, `--output` selects `text` or `json`. The default is `text`.
- `--wait` queues behind another `radiocli` that is using the scanner. `hunt`
  holds the scanner the whole time.

The rest are in [global flags](../global_flags.md).

## Examples

Hunting for five minutes. Some frequencies and codes in this example have been
changed, and the rest is as it was printed:

```
$ radiocli hunt
Hunting for 5m0s. Press Ctrl-C to stop early.
Heard 162.525000MHz.
Heard 167.212500MHz, NAC 2A3h, Data.
Heard 171.337500MHz.
Heard 451.825000MHz.
Heard 464.362500MHz, CTCSS 88.5Hz.
Heard 769.356250MHz.
Heard 859.437500MHz.
Heard 31.890000MHz.
Heard 32.860000MHz.
Heard 37.690000MHz.
Heard 38.950000MHz.
Heard 48.970000MHz.
Heard 51.220000MHz.
Heard 54.000000MHz.
Heard 143.675000MHz.
Not reached in the time: 54-118, 174-216, 225-450, 470-512, 758-764, 776-823.9875, 894.0125-960, 1240-1300 MHz. A longer hunt gets to them.
FREQUENCY      VOICE   MODE  TONE          SIGNAL    HEARD  CHECKS  PATTERN  WHY
162.525000MHz  high    NFM   -             -86 dBm   1      2 of 2  unknown  a weather radio channel
464.362500MHz  medium  NFM   CTCSS 88.5Hz  -95 dBm   1      0 of 1  unknown  in a band mostly used for voice, has a tone or code
171.337500MHz  medium  NFM   -             -94 dBm   1      2 of 2  unknown  in a band mostly used for voice
451.825000MHz  medium  NFM   -             -79 dBm   1      1 of 1  unknown  in a band mostly used for voice
769.356250MHz  medium  NFM   -             -91 dBm   1      1 of 1  unknown  in a band mostly used for voice
859.437500MHz  medium  NFM   -             -104 dBm  1      1 of 1  unknown  in a band mostly used for voice
167.212500MHz  low     Data  NAC 2A3h      -86 dBm   1      2 of 2  unknown  in a band mostly used for voice, has a tone or code, data rather than voice
31.890000MHz   low     NFM   -             -86 dBm   1      1 of 1  unknown  nothing about it says voice
32.860000MHz   low     NFM   -             -86 dBm   1      1 of 1  unknown  nothing about it says voice
37.690000MHz   low     NFM   -             -78 dBm   1      1 of 1  unknown  nothing about it says voice
38.950000MHz   low     NFM   -             -70 dBm   1      1 of 1  unknown  nothing about it says voice
48.970000MHz   low     NFM   -             -55 dBm   1      -       unknown  nothing about it says voice
51.220000MHz   low     NFM   -             -60 dBm   1      -       unknown  nothing about it says voice
54.000000MHz   low     WFM   -             -73 dBm   1      -       unknown  in a band used for radio and television broadcasts
143.675000MHz  low     NFM   -             -78 dBm   1      -       unknown  nothing about it says voice
```

None has been checked three times yet, so every pattern is still `unknown`.

Keeping what it finds:

```
$ radiocli hunt --for 75s --save leads.json
Hunting for 1m15s. Press Ctrl-C to stop early.
Heard 162.525000MHz.
Not reached in the time: 25-118, 137-512, 758-823.9875, 849.0125-868.9875, 894.0125-960, 1240-1300 MHz. A longer hunt gets to them.
FREQUENCY      VOICE  MODE  TONE  SIGNAL   HEARD  CHECKS  PATTERN  WHY
162.525000MHz  high   NFM   -     -86 dBm  1      -       unknown  a weather radio channel
```

The weather channel had only just been found, so nothing has gone back to it yet
and `CHECKS` is `-`.

Carrying on from that file, as JSON:

```
$ radiocli hunt --for 45s --save leads.json -o json
Carrying on from /Users/you/leads.json, which holds 1 so far.
Hunting for 45s. Press Ctrl-C to stop early.
Not reached in the time: 25-512, 758-823.9875, 849.0125-868.9875, 894.0125-960, 1240-1300 MHz. A longer hunt gets to them.
{
  "seconds": 45,
  "receiver": "working",
  "leads": [
    {
      "frequency": "162.525000MHz",
      "modulation": "NFM",
      "tones": [],
      "signal": -86,
      "heard": 1,
      "checked": 0,
      "answered": 0,
      "firstHeard": "2026-12-16T15:42:38-05:00",
      "lastHeard": "2026-12-16T15:42:38-05:00",
      "pattern": "unknown",
      "likelihood": "high",
      "reasons": [
        "a weather radio channel"
      ]
    }
  ],
  "notSearched": [
    "25-512",
    "758-823.9875",
    "849.0125-868.9875",
    "894.0125-960",
    "1240-1300"
  ],
  "file": "/Users/you/leads.json"
}
```

This hunt did not hear the channel again, so the lead in it is the one the first
hunt saved.

Hearing nothing, which is not an error:

```
$ radiocli hunt --for 8s
Hunting for 8s. Press Ctrl-C to stop early.
Not reached in the time: 25-512, 758-823.9875, 849.0125-868.9875, 894.0125-960, 1240-1300 MHz. A longer hunt gets to them.
Nothing was heard.
```

Eight seconds goes on checking the weather channels, so no band was finished.

## Output

The report goes to stdout. Everything else goes to stderr: the line saying the
hunt has started, each lead the first time it is heard, and the notes. When
nothing was heard, text output leaves stdout empty.

Under `--output text`, the report is a table, likeliest to be voice first:

| Column | Meaning |
| ------ | ------- |
| `FREQUENCY` | The frequency. |
| `VOICE` | How likely it is to be voice: `high`, `medium` or `low`. |
| `MODE` | The digital format decoded, or how the scanner listened when there was none. See [The values the scanner chooses](#the-values-the-scanner-chooses). |
| `TONE` | Every CTCSS tone, DCS code or NAC decoded on it, separated by commas, or `-`. |
| `SIGNAL` | The strongest reading, in dBm. Closer to zero is stronger. `-` when it was gone before it could be measured. |
| `HEARD` | How many times the search stopped on it and heard something. The search passes a frequency by after two, so this stays low. |
| `CHECKS` | How many times the hunt went back to it and found it on the air, out of how many times it went. `-` before the first. |
| `PATTERN` | `constant`, `intermittent`, or `unknown` until it has been checked three times. |
| `WHY` | The reasons for `VOICE`. |

Under `--output json`, stdout holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `seconds` | number | How long the hunt ran. Less than `--for` when it was stopped early. |
| `receiver` | string | `working`, `stopped` or `unchecked`. See [How it knows the scanner is still hearing](#how-it-knows-the-scanner-is-still-hearing). |
| `leads` | array | Every lead, likeliest to be voice first. Empty when there are none. With `--save`, it includes those from earlier hunts. |
| `leads[].frequency` | string | The frequency, carrying its unit, such as `155.550000MHz`. |
| `leads[].modulation` | string | How the scanner listened to it. See [The values the scanner chooses](#the-values-the-scanner-chooses). |
| `leads[].tones` | array | Every tone or code decoded, as strings, in the order they came. Empty when there were none. |
| `leads[].digital` | string | The digital format decoded. Absent when there was none. See [The values the scanner chooses](#the-values-the-scanner-chooses). |
| `leads[].signal` | number or null | The strongest reading in dBm. `null` when it could not be measured. |
| `leads[].heard` | number | How many times the search stopped on it and heard something. |
| `leads[].checked` | number | How many times the hunt went back to it. |
| `leads[].answered` | number | How many of those found it on the air. |
| `leads[].firstHeard` | string | When it was first heard, as an RFC 3339 time. |
| `leads[].lastHeard` | string | When it was last heard, as an RFC 3339 time. |
| `leads[].pattern` | string | `constant`, `intermittent` or `unknown`. |
| `leads[].likelihood` | string | `high`, `medium` or `low`. |
| `leads[].reasons` | array | The reasons for the likelihood, as strings. Never empty. |
| `notSearched` | array | The ranges this hunt did not get all the way through, in megahertz, such as `137-150`. Empty when it reached everything. |
| `file` | string | The full path of the file the leads were saved in. Absent without `--save`, and when saving failed. |

The file `--save` writes holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `version` | number | The layout of the file, which is `1`. |
| `other`, `broadcast` | number | Where to go on from next time. |
| `leads` | array | The leads, with the same fields as above. |

## The values the scanner chooses

Two values are passed on in the scanner's own words, and the full set it can send
is undetermined.

- The modulation. `NFM`, `AM`, `WFM` and `WFMB` have been seen during a hunt.
- The digital format. `P25`, `DMR`, `NX9`, `NX4`, `ND9` and `ND4` count as digital
  voice, the last four being NXDN. `Data` counts as data. Anything else, and `Link`
  has been seen, is reported and has no effect on the likelihood.

## What the likelihood rests on

Each reason adds to the likelihood or takes from it. Nothing is left out for
scoring low.

| Reason | Effect |
| ------ | ------ |
| `a weather radio channel` | Makes it `high` by itself. |
| `digital voice` | Raises it most: the scanner decoded P25, DMR or NXDN. |
| `in a band mostly used for voice` | Raises it. The bands are 118 to 137, 150 to 174, 450 to 470, 764 to 776, and 849.0125 to 868.9875 MHz. |
| `has a tone or code` | Raises it. |
| `comes and goes` | Raises it, because conversations stop. A constant signal loses nothing. |
| `in a band used for radio and television broadcasts` | No effect. A whole station is one lead. |
| `nothing about it says voice` | No effect. Shown when there is no other reason. |
| `tone keeps changing, which is how noise reads` | Lowers it. Three or more different tones were decoded. |
| `data rather than voice` | Lowers it most: the scanner decoded data. |

One point is enough for `medium` and three for `high`. Digital voice and data
count two points, and the others one. These rules are a judgement. They have not
been checked by listening to what they rate.

## Where it looks, and for how long

Each round searches the five voice bands, then four of the nineteen other bands,
then up to 20 seconds of television and FM radio, which would otherwise take most
of the time. The next round takes the next four. On an
SDS150, the first trip through the voice bands took about three minutes, and
everything but television and FM radio had been covered after about half an hour.
Those two had not been finished after 45 minutes.

On each stop it waits up to 0.8 seconds for a signal. It stays up to three seconds
on one it hears, because some codes take that long to decode, and leaves sooner
once it has one. Then it passes by:

- a frequency it has heard twice, which it checks on separately
- a frequency that has stopped it three times with nothing there, for half an hour
- frequencies where the scanner hears itself. These were measured on one SDS150,
  and whether another scanner shares them is undetermined

Up to a fifth of the time goes on going back to leads, to tell the constant ones
from the rest. Each one is checked after a minute, and then less and less often,
down to once an hour.

**You will hear it.** The speaker plays a moment of each signal at the volume the
scanner is set to. Turn it down with [`volume`](volume.md) if you are leaving it
running.

## How it knows the scanner is still hearing

An SDS150 has been seen to stop receiving while it went on answering every command
and searching as usual, which looks the same as a quiet day. So a hunt starts by
finding which of the seven weather channels it can hear. After two minutes with
nothing heard, it goes back to those, and to leads that have been constant during
this hunt. If none of them can be heard in three tries, it stops, reports what it
had found, and exits with status `1`.

`receiver` in the JSON says how that went:

| Value | Meaning |
| ----- | ------- |
| `working` | Signals were heard, and still were the last time it needed to check. |
| `stopped` | Signals that had been there all disappeared. Restart the scanner. |
| `unchecked` | Nothing was heard, or it went quiet and there was no steady signal to check against. Finding little then proves nothing. |

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md). An error
during the hunt comes after the report, so what was found is not lost.

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: --for <length> is too short: want at least 1s` | The hunt would be over before it started. | Pass `1s` or longer. |
| `error: --save needs the name of a file, such as leads.json` | `--save` was given an empty name. | Name a file. |
| `error: <path> does not hold saved leads: name another file with --save: <detail>` | The file is there and is something else. It is left as it was. | Name another file. |
| `error: <path> does not hold leads this version can read: name another file with --save` | The file has another layout, or none. It is left as it was. | Name another file. |
| `error: <path> is damaged: lead <number>: <detail>` | That lead's frequency cannot be read. The file is left as it was. | Name another file, or correct that lead. |
| `error: <path> is damaged: lead <number> is empty` | That lead is `null`. The file is left as it was. | Name another file, or remove that lead. |
| `error: reading the saved leads: <detail>` | The file could not be opened. | Check the path and your permission to read it. |
| `error: saving the leads: <detail>` | The file could not be written. Before the hunt, nothing has been searched. After it, the report was still printed. | Check that the folder exists and can be written to. |
| `error: the squelch is at <level>, which stops the search on static: set it to at least 2 with "radiocli squelch set 2"` | With the squelch open, everything looks like a signal. | Raise it with [`squelch`](squelch.md). |
| `error: the scanner has stopped receiving, though it still answers: turn it off and on again, and check the antenna` | Signals known to be there can no longer be heard. | Restart the scanner, then hunt again. |
| `error: the scanner keeps leaving the search: leave its keys alone while a hunt runs, and try again` | The scanner was found doing something else more than ten times in one band. | Leave its keys alone, then hunt again. |
| `error: the scanner stopped answering: <detail>` | Ten readings in a row failed. | Check the cable, then run [`scan`](scan.md). |

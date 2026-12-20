# discover

Sweeps a range of frequencies and lists the ones that were in use while it
listened. Run it to find channels near you that your scanner is not set up to
hear.

## Overview

A scanner plays the channels it has been programmed with and says nothing about
the rest. `discover` uses the scanner's own Conventional Discovery mode to listen
across a whole range, then reports each frequency it heard, how often, how
strongly, and whether you already have it. **It only finds what transmits while
it is sweeping**, so a quiet channel needs a longer sweep.

It **stops the scanner scanning** for as long as the sweep runs, and returns it
to scanning at the end. To run a sweep it creates a discovery session on the
scanner, named for the date and time, such as `RC 1215-114355`, and deletes the
session and its results when it is done. If that deletion fails, the command says
so and names the session. Your favorites lists are read, to say which
frequencies you already have, and never changed. A sweep left there with `--keep`
can be carried on later with `--resume`, and stays until you delete it. Nothing
is recorded and nothing is written to your computer.

If you have run [`database import`](database.md), it also looks each frequency up
and names its likeliest user. Without a database it leaves that out.

[`discover list`](#discover-list) shows the sweeps left on the scanner, and
[`discover delete`](#discover-delete) removes one.

It finds conventional channels. A trunked system shows up as the separate
frequencies it transmits on, and nothing in the report says they belong
together.

It needs a scanner, which is the only one attached unless `--device` names
another.

## Usage

```
radiocli discover <lower>-<upper> [flags]
radiocli discover --resume <name> [--for <length>] [--new]
radiocli discover list
radiocli discover delete <name> --yes
```

## Parameters

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<lower>-<upper>` | Yes, unless `--resume` is given | none | The range to sweep, as two frequencies in megahertz. |
| `--for` | No | `5m0s` | How long to sweep. |
| `--keep` | No | `false` | Leave the session and its results on the scanner. |
| `--modulation` | No | `auto` | How to listen. |
| `--new` | No | `false` | Leave out frequencies already in a list you are scanning. |
| `--resume` | No | none | Carry on a sweep left on the scanner. |
| `--step` | No | `auto` | The distance between the frequencies it tries, in kilohertz. |
| `--timeout` | No | `10s` | The longest to stay on one signal. |
| `-h`, `--help` | No | none | Print the command's help and exit. |

### `<lower>-<upper>`

Two frequencies in megahertz joined by a hyphen with the lower one first, such as
`150-160` or `162.3-162.6`. Both have to be frequencies the scanner covers. It
refuses one that is not, and the command then deletes the session and exits with
status `1`.

A wide range is slower to get round, so a short transmission is easier to miss.

### `--for`

A number and a unit: `s` for seconds, `m` for minutes, `h` for hours. Units
combine, as in `1h30m`. The shortest accepted is `1s`. Setting up and tidying up
take about ten seconds more.

Press Ctrl-C to stop before the time is up. The command still reports what it
found and still tidies up, and exits with status `0`.

```
radiocli discover 150-160 --for 1h
```

### `--keep`

Leaves the session and its results on the scanner, where `--resume` can carry the
sweep on, and where you can look through them under `Discovery`. Without it both
are deleted. Nothing in this tool
deletes them later: use the scanner's own menus, and delete the results as well
as the session, because deleting the session leaves them behind.

### `--modulation`

One of `auto`, `am`, `nfm`, `fm`, `wfm` or `fmb`, in any case. `auto` lets the
scanner choose by frequency. Name one when you know what a band uses and the
scanner chooses wrongly.

```
radiocli discover 118-137 --modulation am
```

### `--new`

Leaves out every frequency that `KNOWN AS` would have named, and says on stderr
how many that was. It still announces them as it hears them.

It matches the frequency and nothing else. A known channel heard slightly off
its own frequency counts as new.

### `--resume`

Carries on a sweep that was left on the scanner with `--keep`, adding to what it
had found. Give the name that run printed. It can be the session, such as
`RC 1215-134210`, or one run of it, such as `RC 1215-134210_RUN0001`. A session
that was swept more than once needs the run, and the error lists them.

The sweep keeps the range, modulation, step and time-out it was started with, so
passing a range, `--modulation`, `--step` or `--timeout` as well is an error. It
stays on the scanner afterwards whether or not `--keep` is given.

`HITS` counts the whole sweep, earlier sittings included. `HEARD`, `TONE` and
`SIGNAL` are measured by this command and cover this sitting only, so a
frequency heard only earlier shows `0.0s`.

```
radiocli discover --resume "RC 1215-134210" --for 30m
```

### `--step`

`auto`, or a distance in kilohertz: `2.5`, `3.125`, `5`, `6.25`, `7.5`, `8.33`,
`10`, `12.5`, `15`, `20`, `25`, `50` or `100`. The unit can be written too, as in
`12.5kHz`. `auto` lets the scanner choose by frequency. A larger step leaves more
frequencies untried, so a channel between two steps can be missed.

### `--timeout`

`off`, `10s`, `30s` or `60s`. The scanner moves on from a signal after this long,
and hears nothing else until then. With `off`, one signal that never ends holds
the sweep until its time is up. It is not a limit on the whole command, which is
`--for`.

### Global flags that change this command

- `--device` names the scanner to use. Get the value from the `port` column of
  [`devices`](devices.md). Only needed when more than one scanner is attached.
- `-o`, `--output` selects `text` or `json`. The default is `text`.
- `--pace` sets the gap between key presses while the session is created and
  deleted.
- `--wait` queues behind another `radiocli` that is using the scanner. `discover`
  holds the scanner for the whole sweep.

The rest are in [global flags](../global_flags.md).

## Examples

Sweeping for five minutes:

```
$ radiocli discover 150-160
Sweeping 150.000000MHz to 160.000000MHz for 5m0s. Press Ctrl-C to stop early.
Heard 157.740000MHz.
Heard 155.955000MHz.
Heard 156.180000MHz.
Heard 157.745000MHz.
Heard 157.735000MHz.
Heard 154.355000MHz.
Heard 151.010000MHz.
FREQUENCY      HITS  HEARD  TONE           SIGNAL   KNOWN AS
155.955000MHz  7     19.1s  -              -62 dBm  -
157.740000MHz  2     16.8s  -              -70 dBm  -
156.180000MHz  1     10.7s  NAC 237h       -87 dBm  -
157.745000MHz  6     8.6s   -              -69 dBm  -
157.735000MHz  2     7.6s   -              -71 dBm  -
154.355000MHz  1     4.5s   CTCSS 136.5Hz  -92 dBm  -
151.010000MHz  2     2.2s   CTCSS 67.0Hz   -92 dBm  -
156.120000MHz  2     0.0s   -              -        -
```

None of these is in a list this scanner scans. The last was logged twice by the
scanner and was gone both times before it could be measured. A strong signal can
also be heard slightly off its own frequency, so three neighbors 5 kHz apart,
like `157.735`, `157.740` and `157.745` here, can be one channel.

Leaving out what you already have, with a weather channel in the list being
scanned:

```
$ radiocli discover 162.5-162.55 --for 4s --new
Sweeping 162.500000MHz to 162.550000MHz for 4s. Press Ctrl-C to stop early.
Heard 162.525000MHz.
Left out 1 already in a list being scanned.
Nothing new was heard.
```

Carrying on a sweep that was left with `--keep`:

```
$ radiocli discover --resume "RC 1215-134210" --for 10s
Resuming "RC 1215-134210_RUN0001" for 10s. Press Ctrl-C to stop early.
Heard 162.525000MHz.
The sweep is still on the scanner. Carry it on with --resume "RC 1215-134210_RUN0001".
FREQUENCY      HITS  HEARD  TONE  SIGNAL   KNOWN AS
162.525000MHz  3     9.0s   -     -89 dBm  POCAHONTAS COUNTY / WEATHER / SPRUCE KNOB WX
```

With a database imported, the last column names the likeliest user:

```
$ radiocli discover 162.3-162.6 --for 15s
Sweeping 162.300000MHz to 162.600000MHz for 15s. Press Ctrl-C to stop early.
Heard 162.525000MHz.
FREQUENCY      HITS  HEARD  TONE  SIGNAL   KNOWN AS  DATABASE MATCH
162.525000MHz  2     13.5s  -     -88 dBm  -         National Weather Service - USA / Weather Radio / Weather Radio 162.525 (possible)
```

As JSON, over the weather channels, with no database imported:

```
$ radiocli -o json discover 162.3-162.6 --for 10s
Sweeping 162.300000MHz to 162.600000MHz for 10s. Press Ctrl-C to stop early.
Heard 162.525000MHz.
{
  "lower": "162.300000MHz",
  "upper": "162.600000MHz",
  "seconds": 10,
  "found": [
    {
      "frequency": "162.525000MHz",
      "hits": 1,
      "heardSeconds": 7.6,
      "signal": -89,
      "known": []
    }
  ],
  "databaseChecked": false,
  "unchecked": []
}
```

Hearing nothing, which is not an error:

```
$ radiocli discover 225.1-225.2 --for 2s
Sweeping 225.100000MHz to 225.200000MHz for 2s. Press Ctrl-C to stop early.
Nothing was heard.
```

## `discover list`

Shows every conventional discovery session stored on the scanner, including any
made from its own menus. It changes nothing, but the runs can only be read from
the scanner's menus, so **it stops the scanner scanning for a moment** and then
returns it.

```
$ radiocli discover list
NAME            LOWER          UPPER          RUNS
RC 1215-134758  162.300000MHz  162.600000MHz  RC 1215-134758_RUN0001, RC 1215-134758_RUN0003
RC 1215-134805  162.300000MHz  162.600000MHz  RC 1215-134805_RUN0002
```

| Column | Meaning |
| ------ | ------- |
| `NAME` | The session, or a run whose session is gone. Either is what `--resume` and `discover delete` take. |
| `LOWER`, `UPPER` | The range it sweeps. `-` for a run whose session is gone. |
| `RUNS` | The runs it has made. `-` when it has none. |

A run renamed on the scanner no longer says which session it came from, so it is
listed by itself.

Under `--output json`, stdout holds an array, empty when there is nothing stored:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `[].name` | string | As `NAME`. |
| `[].lower` | string | The bottom of the range. Absent when not given. |
| `[].upper` | string | The top of the range. Absent when not given. |
| `[].runs` | array | The runs, by their full names. Empty when there are none. |

With nothing stored, text output leaves stdout empty and says
`The scanner holds no sweeps.` on stderr.

## `discover delete`

Deletes a session and every run of it. **It cannot be undone**, so it refuses
without `--yes`:

```
$ radiocli discover delete "RC 1215-134758"
error: deleting the discovery session "RC 1215-134758" removes it and its results from the scanner, and cannot be undone: pass --yes
$ radiocli discover delete "RC 1215-134758" --yes
deleted RC 1215-134758
```

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<name>` | Yes | none | The session or run, spelled in full and in the same case as `discover list` shows it. |
| `--yes` | Yes | `false` | Go ahead and delete it. |

Given the name of one run, it deletes that run and leaves the session and its
other runs. It works on sessions you made from the scanner's menus as well as
the ones `discover` made. Recordings made by a session are not looked for.

It stops the scanner scanning while it works, and returns it afterwards. Should
it fail partway, some of the runs may already be gone. `discover list` shows what
is left.

Under `--output json`, stdout holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `action` | string | Always `deleted`. |
| `kind` | string | `discovery session` or `discovery run`. |
| `name` | string | What was deleted. |

## Output

The report goes to stdout. Everything else goes to stderr: the line saying the
sweep has started, each frequency the first time it is heard, and the notes.
When nothing was heard, text output leaves stdout empty.

Under `--output text`, the report is a table, longest heard first:

| Column | Meaning |
| ------ | ------- |
| `FREQUENCY` | The frequency. |
| `HITS` | How many times the scanner stopped on it. |
| `HEARD` | Roughly how long a signal was present, added up over the sweep. `0.0s` is a transmission too short to measure. |
| `TONE` | The CTCSS tone, DCS code or NAC decoded on it, or `-`. |
| `SIGNAL` | The strongest reading, in dBm. Closer to zero is stronger. `-` when it was gone before it could be measured. |
| `KNOWN AS` | Where the frequency already is in the lists being scanned, as `system / department / channel`, or `system / site` for a trunked site. Several are separated by commas. `-` when it is in none of them. |
| `DATABASE MATCH` | The likeliest user, as `system / department / channel` or `system / site`, and how good the match is. `-` when nobody is likely. Only there when a database was used. |

`HEARD` counts only time spent on that frequency. The scanner moves on from a
signal after `--timeout`, and hears nothing else while it is on one.

`KNOWN AS` looks only at favorites lists that are switched on for scanning, and
not at the full database. Should part of a long list
go missing on its way from the scanner, the command names the list on stderr, and
a channel in the missing part shows as `-`.

`DATABASE MATCH` is the first answer [`identify`](identify.md) would give for the
frequency and tone, measured from the position the scanner is set to. It is
`strong` or `possible`, as explained there. An `unlikely` one is left out, because
it is probably somebody else. It is a guess at who was heard, where `KNOWN AS` is
what you already have, and `--new` looks only at `KNOWN AS`. If the database
cannot be read, or the scanner does not say where it is or has no position set,
the column is left out and stderr says why.

Under `--output json`, stdout holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `lower` | string | The bottom of the range, such as `150.000000MHz`. |
| `upper` | string | The top of the range. |
| `seconds` | number | How long the sweep ran. Less than `--for` when it was stopped early. |
| `found` | array | Every frequency heard, longest heard first. Empty when nothing was. |
| `found[].frequency` | string | The frequency, carrying its unit. |
| `found[].hits` | number | How many times the scanner stopped on it. |
| `found[].heardSeconds` | number | Roughly how long a signal was present. `0` is too short to measure. |
| `found[].tone` | string | The tone or code decoded. Absent when there was none. |
| `found[].signal` | number or null | The strongest reading in dBm. `null` when it could not be measured. |
| `found[].known` | array | Each place the frequency already is. Empty when it is in none. |
| `found[].database` | object | The likeliest user, with the fields of `matches[]` in [`identify`](identify.md). Absent when nobody is likely or no database was used. |
| `databaseChecked` | boolean | Whether the frequencies were looked up in an imported database. |
| `leftOut` | number | How many `--new` left out of `found`. Absent without `--new`. |
| `unchecked` | array | The lists that did not arrive whole, so a frequency in them may be missing from `found[].known`. Normally empty. |
| `session` | string | The name to give `--resume`. Absent when the session was deleted. |

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: "<text>" is not a range: want two frequencies in megahertz, such as 150-160` | There is no hyphen in the range. | Pass two frequencies joined by a hyphen. |
| `error: reading the bottom of the range: <detail>` | The first frequency is not a number of megahertz. The same message says `the top` for the second. | Correct it. |
| `error: "<text>" does not go up: want the lower frequency first, such as 150-160` | The two are the wrong way round or the same. | Swap them. |
| `error: --for <length> is too short: want at least 1s` | The sweep would be over before it started. | Pass `1s` or longer. |
| `error: name a range to sweep, such as 150-160, or a session to carry on with --resume` | Neither was given. | Pass one of them. |
| `error: --modulation "<text>" is not one the scanner has: want one of auto, am, nfm, fm, wfm, fmb` | The scanner has no such setting. `--step` and `--timeout` are refused the same way, each listing its own values. | Use one listed. |
| `error: --resume needs the name of a session left on the scanner` | `--resume` was given an empty name. | Pass the name printed by the run that used `--keep`. |
| `error: a resumed sweep keeps its own range: leave out "<range>"` | A range was given with `--resume`. | Leave it out, or start a new sweep without `--resume`. |
| `error: a resumed sweep keeps its own settings: leave out --<flag>` | A setting was given with `--resume`. | Leave it out. |
| `error: nothing to resume: the scanner holds no discovery results` | No sweep was left on the scanner. | Start one with `--keep`. |
| `error: no sweep called "<name>" to resume: the scanner holds <list>` | None has that name. | Use one of those listed. |
| `error: "<name>" was swept more than once: name one of <list>` | The session has several runs. | Use one of those listed. |
| `error: nothing called "<name>" is on the scanner: run "radiocli discover list" for the names` | `discover delete` was given a name that is not there. | Copy the name from `discover list`. |
| `error: deleting the discovery session "<name>" removes it and its results from the scanner, and cannot be undone: pass --yes` | `discover delete` was run without `--yes`. For a run, the message names the run. | Pass `--yes` if you mean it. |
| `error: the scanner still lists "<name>" after being told to delete it` | The deletion did not take. | Try again. |
| `error: the scanner will not sweep to or from <frequency> MHz: the scanner answered "Out of Band Press Any Key"` | The scanner does not cover that frequency. | Choose a range it covers. |
| `error: the scanner stopped answering during the sweep: <detail>` | Ten readings in a row failed. | Check the cable, then run [`scan`](scan.md). |
| `error: <detail naming a menu entry>` | The scanner did not show a menu where it was expected. The session is deleted if it can be, and named on stderr if not. | Run [`scan`](scan.md), then try again. |

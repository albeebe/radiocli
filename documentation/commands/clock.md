# clock

Reports the date and time the scanner itself is keeping, and corrects them.
Run it when a timestamp on the scanner looks wrong, and follow it with `sync`
to put the scanner back in step with this computer.

## Overview

The scanner keeps its own clock, powered by the scanner rather than by the
computer, and it is what stamps anything the scanner records. `clock` on its own
prints the date, the time of day, whether daylight saving is being applied, and
whether the clock is still running, and says how far the scanner is from this
computer. `clock sync` is the repair: it sets the time zone, daylight saving,
date and time on the scanner to match this computer. `clock set` changes the
date, the time of day, or both to values of your own, and leaves the time zone
alone. `clock zone` reports the time zone the scanner is set to, and
`clock zone set` changes it. Only `sync`, `set` and `zone set` change the
scanner, and every change is kept after the command exits. All of them need a
scanner, which is the only one attached unless `--device` names another.

**A scanner with its GPS on works out its own time**, as the time from the
satellites plus its time zone, plus an hour when daylight saving is on. If those
two settings come to the wrong offset, a time you have just corrected goes wrong
again, commonly by an hour. Use `clock sync`, which sets all three, rather than
`clock set`. [`location gps --status`](location.md) says whether the GPS is on.

**`clock sync`, `clock zone` and `clock zone set` stop the scan for a moment.**
The time zone is only in the scanner's menus, so they walk into Settings and back
out. Anything the scanner was holding is released, except a weather channel. The
bare `clock` and `clock set` do not touch the menus.

## Usage

```
radiocli clock [flags]
radiocli clock sync [flags]
radiocli clock set <datetime> [flags]
radiocli clock zone [flags]
radiocli clock zone set <offset> [flags]
```

## Parameters

`clock` and `clock zone` take no arguments and no flags of their own.

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<datetime>` | Yes, for `clock set` | none | The date, the time of day, or both. |
| `<offset>` | Yes, for `clock zone set` | none | The time zone, as an offset from UTC without daylight saving. |
| `--dst` | No | `sync`: match this computer. `set`: leave the scanner's as it is. | For `sync` and `set`: turn daylight saving on, or off with `--dst=false`. |

### `<datetime>`

The date and time to put on the scanner, read in this computer's time zone.
There is no default: `clock set` with no value is an error, because a command
that changes the clock should say what it changed it to. To set the scanner
from this computer's own clock, use `clock sync` rather than typing the current
time out.

Five forms are accepted, tried in this order:

| Written as | Means |
| ---------- | ----- |
| `2026-08-02 14:30:00` | That date and time, to the second. |
| `2026-08-02T14:30:00` | The same, with a `T` in place of the space. |
| `2026-08-02 14:30` | That date and time, on the minute. |
| `2026-08-02` | That date, keeping the time of day the scanner already shows. |
| `14:30` or `14:30:00` | That time of day, keeping the date the scanner already shows. |

**A half you leave out is kept, not replaced.** Giving a date alone changes only
the date, and giving a time alone changes only the time of day. The half that
was not written is read off the scanner and sent back unchanged, so correcting
the day never disturbs the time and correcting the time never disturbs the day.
Both partial forms therefore read the scanner before they write to it.

Anything else is refused before the scanner is opened, and nothing is sent:

```
$ radiocli clock set "half past two"
error: invalid date and time "half past two": want "2026-08-02 14:30:00", a date alone such as "2026-08-02", or a time alone such as "14:30"
```

When the scanner's clock has stopped, there is no half worth keeping. The
missing half is taken from this computer instead, and a note on stderr says so
rather than letting a reading the scanner has already disowned be copied back
silently:

```
$ radiocli clock set 2026-08-02
The scanner's clock is not running, so there is no time of day to keep.
Taking it from this computer instead.

date:     2026-08-02
time:     14:57:29
daylight: yes
clock:    running
```

### `<offset>`

The time zone to set, as an offset from UTC. Leave daylight saving out of it: the
scanner adds that hour itself when its daylight saving is on. US Eastern time is
`UTC-5` all year.

The scanner takes every half hour from `UTC-14` to `UTC+14`. An offset is written
as an optional `UTC` or `GMT` in any case, a `+` or `-`, one or two digits of
hours, and optionally two digits of minutes with or without a colon: `UTC-5`,
`UTC-05:00`, `GMT+5:30`, `+0530`. Zero is `UTC`, `GMT`, `UTC0`, `GMT0` or `0`.
Names such as `EST` are refused.

An offset that starts with `-` reads as a flag, so write `UTC-5` rather than
`-5`:

```
$ radiocli clock zone set -5
error: unknown shorthand flag: '5' in -5
Write a time zone behind UTC as "UTC-5" rather than "-5"
```

Daylight saving is left as it is. With the GPS off, the time the scanner shows
does not change either.

### `--dst`

Whether the scanner adds an hour for daylight saving.

For `sync`, leaving it out matches this computer: on when daylight saving is in
force here now, off when it is not. If you pass it, the time zone is set to make
up the difference, so the two still come to this computer's offset. On a computer
in US Eastern summer time, `clock sync` sets `UTC-5` with daylight saving on, and
`clock sync --dst=false` sets `UTC-4` with it off.

For `set`, leaving it out keeps what the scanner has, whatever date is being set.
If you pass it, only the flag changes and the time zone does not.

The bare command takes no arguments or flags of its own. `radiocli clock 14:30`
is an error, not a shorthand for `clock set`:

```
$ radiocli clock 14:30
error: unknown command "14:30" for "radiocli clock"
```

### Global flags that change these commands

- `--device` names the scanner to read or change. Get the value from the `port`
  column of [`devices`](devices.md). Only needed when more than one scanner is
  attached.
- `--output` selects whether the reading is printed as lines or as JSON. It
  applies to every form.
- `--pace` sets how quickly `sync`, `zone` and `zone set` press keys in the
  scanner's menus. It has no effect on the bare command or on `set`.

## Examples

Reading a scanner that has drifted:

```
$ radiocli clock
date:     2026-08-02
time:     15:51:10
daylight: yes
clock:    running

The scanner is 59 minutes from this computer's clock. Run "radiocli clock sync"
to correct it.
```

Correcting it from this computer:

```
$ radiocli clock sync
date:     2026-12-20
time:     10:15:55
daylight: no
zone:     UTC-05:00
clock:    running
```

Seeing the time zone behind a clock that keeps going an hour out:

```
$ radiocli clock zone
zone:     UTC-05:00
daylight: yes
offset:   UTC-04:00

The scanner's settings come to UTC-04:00, and this computer is at UTC-05:00.
With its GPS on, the scanner's clock will be out by the difference.
Run "radiocli clock sync" to match this computer.
```

Choosing a time zone by hand:

```
radiocli clock zone set UTC-5
```

Setting a date and time by hand:

```
$ radiocli clock set "2026-08-02 14:30:00"
date:     2026-08-02
time:     14:30:00
daylight: yes
clock:    running
```

Correcting only the time of day, on a scanner whose date is already right:

```
$ radiocli clock set 14:30
date:     2026-06-13
time:     14:30:00
daylight: yes
clock:    running
```

Correcting only the date, keeping the time of day the scanner is showing:

```
$ radiocli clock set 2026-03-20
date:     2026-03-20
time:     14:30:06
daylight: yes
clock:    running
```

Matching this computer with daylight saving off on the scanner:

```
radiocli clock sync --dst=false
```

Reading the clock as JSON:

```
$ radiocli clock -o json
{
  "date": "2026-08-02",
  "time": "14:52:03",
  "daylightSaving": true,
  "valid": true
}
```

Correcting one scanner when more than one is attached:

```
radiocli --device /dev/cu.usbmodem00000000000011 clock sync
```

## Output

The reading goes to stdout, from every form. Every note and warning goes to
stderr, as do debug logs from `--verbose`.

Under `--output text`, the bare command, `set` and `sync` print these lines, with the labels padded so the
values line up:

```
date:     2026-08-02
time:     14:52:03
daylight: yes
clock:    running
```

The `date` and `time` lines are the digits the scanner reports, printed as
given. They are not converted into this computer's time zone, because the
scanner reports a wall clock reading rather than a moment in time, and the
reading does not include its time zone. For the same reason, a value passed to
`clock set` is read in this computer's zone and sent as written.

The `daylight` line is `yes` or `no`. The `clock` line is `running`, or
`not running` when the scanner's real time clock has stopped, which happens
after the scanner has been without power long enough.

`sync` adds a `zone` line before `clock`, holding the scanner's time zone without
daylight saving. `sync` and `set` print what the scanner reports after the change
rather than what it was asked for.

`zone` and `zone set` print three lines: the time zone, whether daylight saving
is on, and the offset from UTC the two come to:

```
zone:     UTC-05:00
daylight: no
offset:   UTC-05:00
```

When that offset is not the one this computer is at, a note on stderr gives both.

When the scanner's daylight saving is not what this computer would apply on the
date the scanner shows, the bare command says so on stderr, even when the two
clocks agree. `set` says the same unless `--dst` was passed. Both print it under
`--output json` too:

```
The scanner has daylight saving on, and for that date this computer has it off.
With its GPS on, the scanner's clock will be an hour out unless its time zone
makes up for it. Run "radiocli clock sync" to set both from this computer, or
"radiocli clock zone" to see the time zone.
```

When this computer is in a time zone that is not a whole number of half hours
from UTC, `sync` sets the date, time and daylight saving, leaves the scanner's
time zone alone, and says so on stderr.

When the two clocks are a minute or more apart, a note follows on stderr,
rounded to whichever of days, hours, or minutes says the most:

```
The scanner is 59 minutes from this computer's clock. Run "radiocli clock sync"
to correct it.
```

When the scanner's clock has stopped, that warning replaces the drift note,
because the digits it is drifting from mean nothing:

```
The scanner reports its clock is not running, so the date and time above
are unreliable. Run "radiocli clock sync" once the scanner has held power
for a while.
```

When the scanner ends up more than three seconds from what `set` or `sync`
asked for, a further warning follows on stderr and the command still exits `0`,
because the scanner answered and its answer is what was printed:

```
The scanner is at 2026-08-02 14:29:00, not the 2026-08-02 14:30:00 it was asked for.
```

Three seconds is the allowance rather than an exact match, because writing the
clock and reading it back takes long enough to cross a second boundary, and the
scanner keeps no resolution finer than a second.

Under `--output json`, the bare command, `set` and `sync` print one object. No
drift is reported, since the reading and this computer's clock are both available
to whatever consumes it:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `date` | string | The scanner's date as `YYYY-MM-DD`, such as `2026-08-02`. |
| `time` | string | The scanner's time of day as `HH:MM:SS` on a 24 hour clock, such as `14:52:03`. Seconds are reported; the scanner keeps no finer resolution. |
| `daylightSaving` | boolean | Whether the scanner is applying daylight saving to the time it reports. |
| `valid` | boolean | Whether the scanner's clock is running. False means the reported date and time are unreliable. |
| `zone` | string | From `sync` only, and absent otherwise. The scanner's time zone as an offset from UTC without daylight saving, such as `-05:00`. |

`zone` and `zone set` print a different object, with all three fields always
present:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `zone` | string | The scanner's time zone as an offset from UTC without daylight saving, such as `-05:00`. |
| `daylightSaving` | boolean | Whether the scanner is adding an hour for daylight saving. |
| `offset` | string | What the two come to, such as `-04:00`. |

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: accepts 1 arg(s), received 0` | `clock set` was run with no date and time. | Give a value, or use `clock sync` to take this computer's. |
| `error: invalid date and time "<value>": want "2026-08-02 14:30:00", a date alone such as "2026-08-02", or a time alone such as "14:30"` | The value is not in one of the accepted forms. | Rewrite it in one of the forms listed above. |
| `error: unknown command "<value>" for "radiocli clock"` | A date or time was passed to the bare command. | Use `clock set <datetime>`, or `clock sync`. |
| `error: no scanner named, and more than one is attached: name one with --device` followed by the list | `--device` was not given and there was no telling which scanner was meant. | Pass `--device` with one of the ports listed. |
| `error: opening <port>: no such file or directory (run "radiocli devices" to see what is attached)` | The named port does not exist. | Run [`devices`](devices.md) to find the current port, and pass that. |
| `error: reading the clock: <detail>` | The scanner answered, but not with a clock reading it could parse. | Run with `--verbose` to see the raw exchange, and check the firmware version with [`status`](status.md). |
| `error: reading the clock before changing it: <detail>` | `clock set` was given only a date or only a time, and the scanner would not report the half that was to be kept. Nothing was changed. | Give a full date and time, which needs no reading first, or use `clock sync`. |
| `error: accepts 1 arg(s), received 0` from `clock zone set` | No time zone was given. | Give an offset such as `UTC-5`. |
| `error: invalid time zone "<value>": want an offset from UTC such as "UTC-5" or "UTC+5:30"` | The value is not an offset from UTC. | Write it as an offset. Names are not accepted. |
| `error: the scanner has no setting for <offset>: it takes every half hour from UTC-14:00 to UTC+14:00` | The offset is not in the scanner's list. | Choose one that is. |
| `error: unknown shorthand flag: '5' in -5` followed by how to write it | The offset was typed with a leading `-`. | Write `UTC-5`. |
| `error: opening the settings menu: <detail>` | The scanner would not open its menus to reach the time zone. With `sync`, nothing was changed. | Run [`scan`](scan.md), then try again. |
| `error: looking for "<entry>": <detail>` | The scanner's menus do not hold the clock or time zone entry. With `sync`, nothing was changed. | Run [`scan`](scan.md) to leave the menus. `clock set` still sets the time. |
| `error: the scanner's time zone is still <offset> after setting it to <offset>` | The scanner did not take the time zone. With `sync`, the time was not set either. | Run it again with `--pace slow`. |
| `error: setting the clock: <detail>` | The scanner refused the change. It answers a value it cannot take right now the same way it answers one it does not understand. | Check the scanner is not held in a menu, and run with `--verbose` to see the raw exchange. |
| `error: reading the clock back: <detail>` | The change was sent, but the scanner did not report its clock afterwards. | Run `clock` to see where the time actually ended up. The change may well have taken. |

The errors about a value you typed are produced before the scanner is opened, so they appear
whether or not one is attached, and nothing is sent when they do.

Neither a stopped clock nor a value the scanner did not take is an error. Both
are printed with a warning and exit `0`, because the scanner answered the
question it was asked.

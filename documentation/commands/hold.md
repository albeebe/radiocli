# hold

Keeps your scanner on one channel, or scanning inside one department or system,
and reports what it is being kept on. Run it when you want to listen to one
thing and stop the scanner moving on.

## Overview

The bare command reports what the scanner is held on and changes nothing. The
subcommands hold something from your favorites lists, or step from a held channel
to the ones around it. Holding a channel stops the scan. Holding a department or
a system does not: the scanner goes on scanning, but only inside it. A hold
replaces whatever was held before, lasts until it is released, and changes
nothing stored on the scanner. [`scan`](scan.md) releases all of them. It needs a
scanner, which is the only one attached unless `--device` names another.

To hold a frequency that is not stored in a favorites list, use
[`tune`](tune.md).

## Usage

```
radiocli hold [flags]
radiocli hold channel <department> <channel> [flags]
radiocli hold department <department> [flags]
radiocli hold system <system> [flags]
radiocli hold next [channel|department|system] [flags]
radiocli hold previous [channel|department|system] [flags]
```

## Parameters

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<department>` | Yes | none | The department to hold, or the one holding the channel. For `channel` and `department`. |
| `<channel>` | Yes | none | The channel to hold. For `channel` only. |
| `<system>` | Yes | none | The system to hold. For `system` only. |
| `[channel\|department\|system]` | No | `channel` | What to move by. For `next` and `previous` only. |
| `--count` | No | `1` | How many to move by, from `1` to `8`. For `next` and `previous` only. |

The bare command takes no arguments and no flags of its own.

### `<department>`, `<channel>` and `<system>`

Each is a name or an index. Names match whatever case you type them in. Get them
from the `name` and `index` fields of [`systems`](systems.md),
[`departments`](departments.md) and [`channels`](channels.md) under
`--output json`.

Both are checked against the scanner's lists before anything is held, so a name
or an index that does not exist changes nothing. Two departments or systems with
the same name are refused, and an index tells them apart.

The scanner assigns indexes itself, so read one shortly before you use it rather
than storing it.

```
radiocli hold channel "FIRE RESCUE" DISPATCH
```

### `--count`

How many channels, departments or systems to move by in one step. Anything
outside `1` to `8` is refused, because that is the range the scanner accepts.

```
radiocli hold next --count 3
```

### Global flags that change this command

- `--device` names the scanner to use. Get the value from the `port` column of
  [`devices`](devices.md). Only needed when more than one scanner is attached.
- `--output` selects whether the report is printed as lines or as JSON.

`--pace` has no effect on most uses of this command. When the scanner is in a
menu, `channel`, `department` and `system` leave it first, which can press a key.

## Subcommands

### `hold channel`

Stops the scan and stays on one stored channel. The department comes first
because channel names repeat: a scanner can hold several channels called
`DISPATCH`, one per department.

```
$ radiocli hold channel "POLICE DEPARTMENT" DISPATCH
holding:    channel
system:     PUBLIC SAFETY
department: POLICE DEPARTMENT
channel:    DISPATCH
receives:   155.550000MHz
```

A channel you have told the scanner to [`avoid`](avoid.md) can still be held.

### `hold department`

Scans one department and nothing else.

```
$ radiocli hold department "FIRE RESCUE"
holding:    department
system:     PUBLIC SAFETY
department: FIRE RESCUE
```

### `hold system`

Scans one system and nothing else.

```
$ radiocli hold system "PUBLIC SAFETY"
holding:    system
system:     PUBLIC SAFETY
```

### `hold next`

Moves from the held channel to the one after it, and holds that. The scanner has
to be holding a channel already, so run `hold channel` first. At the end of a
department it carries on into the next one, and after the last channel it goes
round to the first.

```
$ radiocli hold next
holding:    channel
system:     PUBLIC SAFETY
department: FIRE RESCUE
channel:    DISPATCH
receives:   153.980000MHz
```

With `department` or `system` it moves by that much instead, and holds a channel
in the one it lands in. It does not skip channels you have told the scanner to
[`avoid`](avoid.md).

### `hold previous`

The same as `hold next`, in the other direction. Before the first channel it goes
round to the last.

## Examples

Asking what is held, on a scanner that is scanning:

```
$ radiocli hold
The scanner is not holding anything.
```

Asking for JSON while one department is held, which is the form to use in a
script:

```
$ radiocli hold -o json
{
  "held": "department",
  "mode": "Scan Mode",
  "system": "PUBLIC SAFETY",
  "department": "FIRE RESCUE"
}
```

Asking after [`tune`](tune.md) has parked the scanner on a frequency, which is a
hold on something that is not stored:

```
$ radiocli hold
holding:    Quick Search Hold
```

Going back to scanning everything:

```
$ radiocli scan
The scanner is already out of the menus.
The scanner was scanning only FIRE RESCUE, and is scanning everything again.
```

## Output

The report goes to stdout. Every subcommand prints the same report, read from the
scanner after the change.

Under `--output text`, one line for each of these, stopping at the level that is
held:

| Line | Meaning |
| ---- | ------- |
| `holding:` | `channel`, `department` or `system`. For a hold on anything that is not stored, the scanner's own name for its mode. |
| `system:` | The system that is held, or that holds the rest. |
| `department:` | The department. Left out when a system is held. |
| `channel:` | The channel. Only when a channel is held. |
| `receives:` | The channel's frequency with its unit, or its talkgroup. Only when a channel is held. |

When nothing is held, stdout is empty and `The scanner is not holding anything.`
goes to stderr.

Under `--output json`, stdout holds one object:

| Field | Type | Present | Description |
| ----- | ---- | ------- | ----------- |
| `held` | string | Always | `channel`, `department`, `system`, `other` for a hold on something that is not stored, or `none`. |
| `mode` | string | Always | The scanner's own name for what it is doing, such as `Scan Hold`. |
| `system` | string | When a channel, department or system is held | The system's name. |
| `department` | string | When a channel or department is held | The department's name. |
| `channel` | string | When a channel is held | The channel's name. |
| `receives` | string | When a channel is held | The channel's frequency with its unit, such as `155.550000MHz`, or its talkgroup. |

A held department or system leaves `mode` at `Scan Mode`, because the scanner is
still scanning. `held` is the field that tells them apart from a scanner with no
hold at all.

Holding and stepping have been checked against conventional channels. Channels of
a trunked system are handled too, and that is unverified: no trunked system was
available to test with.

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: no scanner named, and more than one is attached: name one with --device` followed by the list | `--device` was not given and there was no telling which scanner was meant. | Pass `--device` with one of the ports listed. |
| `error: no department is called "<name>": the scanner has <names>` | Nothing has that name. The same message names a channel or a system. The scanner was not changed. | Use one of the names listed. |
| `error: no system has the index <index>: give its name, or an index from a listing` | Nothing is stored under that index. The same message names a channel or a department. | Read the index again from [`systems`](systems.md), [`departments`](departments.md) or [`channels`](channels.md). |
| `error: <count> departments are called "<name>": name one by its index instead` | The name is shared. | Pass the index. |
| `error: the scanner is not holding a channel, so there is nothing to step from: run "radiocli hold channel <department> <channel>" first` | `next` or `previous` was run while scanning, or with a department or system held. | Hold a channel first. |
| `error: stepping by <level>: step count <count> is out of range: want 1 to 8` | `--count` is outside the range the scanner accepts. | Pass a number from `1` to `8`. |
| `error: the scanner is still on "<channel>": there may be no other <level> to step to` | The step was accepted and the scanner did not move. | Move by `channel` instead. |
| `error: the scanner did not hold <entry>, and has been returned to scanning: check that its favorites list is being scanned, with "radiocli favorites"` | The scanner accepted the hold and settled on something else. | Run [`favorites`](favorites.md) and look at the `SCANNED` column, then switch the list on with `favorites scan`. |
| `error: invalid argument "<value>" for "radiocli hold next"` | The level is not one that can be moved by. | Pass `channel`, `department` or `system`. |

# avoid

Tells your scanner to skip a system, department, site or channel, and lists what
it is skipping. Run it to silence something noisy, or to find out why a channel
you expected to hear has gone quiet.

## Overview

The bare command reads your favorites lists and shows everything in them that the
scanner has been told to skip. It changes nothing and the scanner goes on
scanning. The subcommands change one entry, chosen by name or index, and read it
back from the scanner to confirm. An entry is skipped until the scanner restarts
unless you pass `--permanent`, and `--off` stops skipping it either way. Skipping
deletes nothing: the entry stays in its list. It needs a scanner, which is the
only one attached unless `--device` names another.

Two things are not listed: entries avoided in the scanner's built-in database,
and frequencies avoided during a search.

## Usage

```
radiocli avoid [flags]
radiocli avoid system <system> [flags]
radiocli avoid department <department> [flags]
radiocli avoid site <site> [flags]
radiocli avoid channel <department> <channel> [flags]
```

## Parameters

The bare command takes no arguments and no flags of its own. These belong to the
subcommands.

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<system>` | Yes | none | The system to skip. For `system` only. |
| `<department>` | Yes | none | The department to skip, or the one holding the channel. For `department` and `channel`. |
| `<site>` | Yes | none | The site to skip. For `site` only. |
| `<channel>` | Yes | none | The channel to skip. For `channel` only. |
| `--off` | No | `false` | Stops skipping the entry. Cannot be combined with `--permanent`. |
| `--permanent` | No | `false` | Skips the entry until it is undone, not only until the scanner restarts. Cannot be combined with `--off`. |

### `<system>`, `<department>`, `<site>` and `<channel>`

Each is a name or an index. Names match whatever case you type them in. Get them
from the `name` and `index` fields of [`systems`](systems.md),
[`departments`](departments.md), [`sites`](sites.md) and
[`channels`](channels.md) under `--output json`. The bare command's own JSON
carries the index of everything already skipped.

Both are checked against the scanner's lists before anything is changed. Two
entries with the same name are refused, and an index tells them apart.

The scanner assigns indexes itself, so read one shortly before you use it rather
than storing it.

### `--permanent`

Without it, a restart of the scanner brings the entry back. With it, the entry
stays skipped until you run the same command with `--off`. Nothing on the
scanner's screen says that an entry is being skipped, so run `radiocli avoid` if
something has gone quiet.

```
radiocli avoid department "FIRE RESCUE" --permanent
```

### `--off`

Undoes both kinds. Using it on an entry that is not being skipped is not an
error.

```
radiocli avoid department "FIRE RESCUE" --off
```

### Global flags that change this command

- `--device` names the scanner to use. Get the value from the `port` column of
  [`devices`](devices.md). Only needed when more than one scanner is attached.
- `--output` selects whether the answer is printed as text or as JSON.

`--pace` has no effect here. This command presses no keys.

## Subcommands

### `avoid channel`

Skips one channel. The department comes first because channel names repeat: a
scanner can hold several channels called `DISPATCH`, one per department.

```
$ radiocli avoid channel "POLICE DEPARTMENT" DISPATCH
Avoiding channel "DISPATCH" until the scanner restarts.
```

### `avoid department`

Skips a department and every channel in it.

```
$ radiocli avoid department "Public Works" --permanent
Avoiding department "Public Works" until it is undone.
```

### `avoid system`

Skips a system and everything in it.

```
$ radiocli avoid system "PUBLIC SAFETY"
Avoiding system "PUBLIC SAFETY" until the scanner restarts.
```

### `avoid site`

Skips one site of a trunked system. Only trunked systems have sites. This
subcommand is unverified against a scanner: no trunked system was available to
test with.

```
radiocli avoid site "SIMULCAST"
```

## Examples

Seeing what is being skipped:

```
$ radiocli avoid
KIND        NAME            IN                 AVOIDED
channel     DISPATCH        POLICE DEPARTMENT  temporary
department  Public Works    PUBLIC SAFETY      permanent
system      WALKIE TALKIES  -                  temporary
```

Bringing a channel back:

```
$ radiocli avoid channel "POLICE DEPARTMENT" DISPATCH --off
No longer avoiding channel "DISPATCH".
```

With nothing skipped:

```
$ radiocli avoid
Nothing in your favorites lists is being avoided.
```

## Output

Results go to stdout. The note that nothing is being avoided goes to stderr.

Under `--output text`, the bare command prints a table:

| Column | Meaning |
| ------ | ------- |
| `KIND` | `system`, `department`, `site` or `channel`. |
| `NAME` | The entry's name. |
| `IN` | The department holding a channel, or the system holding a department or a site. `-` for a system. |
| `AVOIDED` | `temporary` until the scanner restarts, or `permanent` until it is undone. |

A channel inside a skipped department is not listed unless it is skipped itself.
The subcommands print one sentence.

Under `--output json`, the bare command prints an array, which is `[]` when
nothing is skipped. A subcommand prints one object of the same shape:

| Field | Type | Present | Description |
| ----- | ---- | ------- | ----------- |
| `kind` | string | Always | `system`, `department`, `site` or `channel`. |
| `name` | string | Always | The entry's name. |
| `index` | string | Always | The number the scanner knows the entry by. |
| `in` | string | Except for a system | The name of the department or system that holds it. |
| `avoided` | string | Always | `temporary`, `permanent`, or `off` after `--off`. |

```
$ radiocli avoid -o json
[
  {
    "kind": "channel",
    "name": "DISPATCH",
    "index": "17",
    "in": "POLICE DEPARTMENT",
    "avoided": "temporary"
  }
]
```

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: no scanner named, and more than one is attached: name one with --device` followed by the list | `--device` was not given and there was no telling which scanner was meant. | Pass `--device` with one of the ports listed. |
| `error: the scanner would not change <kind> "<name>", which it refuses while it is in a menu: run "radiocli scan", then try again` | The scanner is showing a menu, and does not accept this there. | Run [`scan`](scan.md), then the command again. |
| `error: no department is called "<name>": the scanner has <names>` | Nothing has that name. The same message names a system, a site or a channel. Nothing was changed. | Use one of the names listed. |
| `error: no system has the index <index>: give its name, or an index from a listing` | Nothing is stored under that index. The same message names a department, a site or a channel. | Read the index again from the listing it came from. |
| `error: <count> departments are called "<name>": name one by its index instead` | The name is shared. | Pass the index. |
| `error: --off and --permanent ask for opposite things: pass one of them` | Both flags were given. | Pass one. |
| `error: the scanner accepted the change to <kind> "<name>" but still reports it as "<state>": run "radiocli avoid" to see what it is skipping` | The scanner answered OK and its list does not show the change. | Run `radiocli avoid`, then try again. |

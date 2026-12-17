# quick-keys

Shows, assigns and switches your scanner's quick keys, the numbers that turn
parts of its memory on and off. Run it to choose what you listen to without
deleting anything, or to set up those numbers without the scanner's menus.

## Overview

A quick key is a number from 0 to 99 given to a favorites list, a system, a
department or a site. Switching the key off makes the scanner skip what it
controls, and switching it on brings that back. The bare command lists
everything that can have a key, with the key and whether it is on, and changes
nothing. `on`, `off`, `toggle` and `only` switch keys while the scanner goes on
scanning. `set` and `clear` assign keys and take them away, which stops the scan
for a few seconds because it is done in the scanner's menus. `save` and `load`
keep named setups in a file on this computer, and `startup` and `search` cover
the scanner's startup keys and search keys. It needs a scanner, which is the only
one attached unless `--device` names another; `saved` and `forget` need none.

The scanner says what is in a list only while it is scanning that list. Include
a list with [`favorites scan`](favorites.md) before you work on the keys inside
it.

## How a key is written

Every list has its own hundred keys for its systems, and every system has its own
hundred for its departments and sites. A key is written as the path to it, with
dots between the numbers:

| Written as | What it is |
| ---------- | ---------- |
| `5` | The favorites list on key 5. |
| `5.1` | The system on key 1 in that list. |
| `5.1.2` | The department or site on key 2 in that system. |

The bare command prints every key this way, and `on`, `off`, `toggle` and `only`
take it this way. `set` takes one plain number, because the entry you name says
which list or system the key is in.

These rules are the scanner's:

- A key works only when everything above it has a key too. Switching the system
  at `5.1` needs its list to be on key 5.
- What has no key is scanned whenever what it is in is scanned.
- A key that is on does nothing while a key above it is off.
- Systems in one list can share a key, and so can departments and sites in one
  system. They are switched together. Two lists cannot share a key.
- Channels, custom search banks and the scanner's built-in database have no quick
  keys.

## Usage

```
radiocli quick-keys [flags]
radiocli quick-keys on [key]... [flags]
radiocli quick-keys off [key]... [flags]
radiocli quick-keys toggle <key>... [flags]
radiocli quick-keys only <key>... [flags]
radiocli quick-keys set <list|system|department|site> <name> <key> [flags]
radiocli quick-keys clear [<list|system|department|site> <name>] [flags]
radiocli quick-keys save <name> [flags]
radiocli quick-keys load <name> [flags]
radiocli quick-keys saved [flags]
radiocli quick-keys forget <name> [flags]
radiocli quick-keys startup <list> [key]... [flags]
radiocli quick-keys search [key] [target] [flags]
```

## Parameters

The bare command takes no arguments and no flags of its own. These belong to the
subcommands.

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<key>` for `on`, `off`, `toggle`, `only` | Yes, unless `--all` is given to `on` or `off` | none | One or more keys, each written as a path: `5`, `5.1` or `5.1.2`. |
| `<list\|system\|department\|site>` | Yes for `set`. For `clear`, yes unless `--all` is given alone | none | What kind of entry `<name>` is: `list`, `system`, `department` or `site`, in either case. |
| `<name>` for `set`, `clear` | With the kind | none | The entry's name or index. |
| `<key>` for `set` | Yes | none | A whole number from `0` to `99`. |
| `<name>` for `save`, `load`, `forget` | Yes | none | What the setup is called. Matched exactly, capitals included. |
| `<list>` for `startup` | Yes | none | The favorites list's name or index. |
| `<key>` for `startup` | No | none | One to ten startup keys, each a whole number from `0` to `9`. |
| `<key>` for `search` | No | all three | The search key: `1`, `2` or `3`. |
| `<target>` for `search` | No | none | What the search key starts. |
| `--all` on `on`, `off` | No | `false` | Includes everything under the keys named, or every key when none is named. |
| `--all` on `clear` | No | `false` | Includes everything inside the entry named, or every quick key when none is named. Needs `--yes`. |
| `--none` on `startup` | No | `false` | Takes the list off every startup key. Cannot be combined with keys. |
| `--replace` on `save` | No | `false` | Saves over a setup that already has the name. |
| `--share` on `set` | No | `false` | Uses the key even if something beside the entry already has it. |
| `--yes` on `clear` | With `--all` | `false` | Agrees to clearing every key `--all` covers. |

### `<name>` for `set` and `clear`

Names match whatever case you type them in. Two entries of one kind with the same
name are refused, and the message gives the index of each to use instead. The
scanner assigns indexes itself, so read one shortly before you use it.

```
radiocli quick-keys set department "FIRE" 1
```

### `--all` on `on` and `off`

With keys, it reaches everything under them too. Alone, it reaches every key the
scanner is using.

```
radiocli quick-keys on 5 --all
radiocli quick-keys on --all
```

### `--all` and `--yes` on `clear`

This cannot be undone. The keys have to be assigned again one at a time, so run
the bare command first if you want a record of them. With `--all` alone, every
list's key goes, including lists that are not being scanned, but the keys inside
those lists stay because the scanner will not say what is in them.

```
radiocli quick-keys clear system "STATE POLICE" --all --yes
```

### `--share`

Without it, a key something else has is refused, and the message names what has it
and the lowest key that is free. With it, both are on the key and one switch
changes them together. It does nothing for a list, because the scanner does not
let two lists have one key.

```
radiocli quick-keys set system "SCHOOLS" 1 --share
```

### `<target>` for `search`

One of these, in any case:

| Target | What the key starts |
| ------ | ------------------- |
| `0` to `9` | The custom search bank with that number, which [`banks`](banks.md) lists. |
| A bank's name | The same bank, by name. |
| `tone-out` | Tone Out. |
| `close-call` | Close Call. |
| `waterfall` | The waterfall. |
| `none` | Nothing. |

### Global flags that change this command

- `--device` names the scanner to use. Get the value from the `port` column of
  [`devices`](devices.md). Only needed when more than one scanner is attached.
- `--output` selects whether the answer is printed as text or as JSON.
- `--pace` sets how fast keys are pressed by `set`, `clear`, `startup` and
  `search`. The rest press none.
- `--config` moves the saved setups too, because they are kept in the same folder
  as the config file.

## Subcommands

### `quick-keys on`, `quick-keys off` and `quick-keys toggle`

They switch the keys named, read them back from the scanner, and report each one.
A key that was already that way is not an error. `toggle` switches each key to
what it is not.

The scanner keeps scanning. If it is holding a channel, it goes on holding it. If
it is holding a system and you switch that system's key off, it moves the hold to
a different system.

Switching a key does not change what [`avoid`](avoid.md) is skipping.

### `quick-keys only`

Switches on the keys named and everything above them, and switches off every
other key at each of those levels. `only 5.1` leaves one list on, and one system
on in that list. What is under the keys you name stays as it was. Anything with
no key cannot be switched off, so it is named when it is still being scanned.

### `quick-keys set`

Puts an entry on a key, or moves it to a different one. **The scanner switches
the key on as it does this**, along with anything already on it. The entry is
read back to confirm, and an entry already on the key is left alone.

### `quick-keys clear`

Takes an entry off its key. Nothing else about the entry changes.

Anything under that key that is switched off is switched on first, and named. The
scanner remembers that it was off, and with the key above it gone there would be
nothing left to switch it on with.

### `quick-keys save`, `load`, `saved` and `forget`

`save` stores whether each key is on or off, and `load` puts them all back. The
scanner has nowhere to keep this, so it is stored on this computer, in
`quick-keys.json` in the same folder as the config file, whose path
[`config path`](config.md) prints. `saved` lists the setups and `forget` deletes
one.

A setup covers the keys in the lists being scanned when it was saved. It does not
store which lists those were, or what each key controls, so moving an entry to a
different key makes the setup out of date. `load` passes over a key the scanner is
not using now, leaves a key the setup does not include as it is, and names both.

### `quick-keys startup`

A startup key is a number from 0 to 9 that you hold while switching the scanner
on, to choose the lists it scans. This shows the ones a list is on, or puts it on
exactly the ones you name. One list can be on several, and several lists can be on
one.

Setting these was tested on a scanner. What the scanner does with them when it is
switched on is unverified.

### `quick-keys search`

The scanner has three search keys, each of which starts something to search. This
shows what they start, or changes one.

## Examples

Listing every key:

```
$ radiocli quick-keys
NAME                       KIND        QUICK KEY  STATE
GREENDALE                  list        5          on
  PUBLIC SAFETY            system      5.1        on
    FIRE                   department  5.1.1      on
    POLICE                 department  5.1.2      on
    PUBLIC WORKS           department  -          -
  SCHOOLS                  system      -          -
    BUSES                  department  -          -
  STATE POLICE             system      5.3        on
    DISPATCH               department  5.3.1      on
    NORTH TOWER            site        5.3.2      on
    SOUTH TOWER            site        5.3.3      on
GREEN BANK                 list        7          on
  OBSERVATORY              system      7.1        on
    SECURITY               department  -          -
MARLINTON                  list        9          not scanned

The scanner does not say what is in a list that is not scanned, so only the list itself is shown.
```

Switching a system off:

```
$ radiocli quick-keys off 5.3
5.3 is off: system "STATE POLICE"
```

Listening to one department:

```
$ radiocli quick-keys only 5.1.1
5.1.1 is already on: department "FIRE"
5.1.2 is off: department "POLICE"
7 is off: list "GREEN BANK"
Still scanned, because it has no quick key to switch off: department "PUBLIC WORKS", system "SCHOOLS"
```

Keys that stayed on above the one you named, such as `5` and `5.1` here, are not
listed.

Switching everything under a list back on:

```
$ radiocli quick-keys on 5 --all
5 is on: list "GREENDALE"
5.1 is already on: system "PUBLIC SAFETY"
5.1.1 is already on: department "FIRE"
5.1.2 is already on: department "POLICE"
5.3 is already on: system "STATE POLICE"
5.3.1 is already on: department "DISPATCH"
5.3.2 is already on: site "NORTH TOWER"
5.3.3 is already on: site "SOUTH TOWER"
```

Giving a system a key, then putting it on one that is taken:

```
$ radiocli quick-keys set system "SCHOOLS" 2
The system "SCHOOLS" is on quick key 5.2.

$ radiocli quick-keys set system "SCHOOLS" 1
error: quick key 1 already belongs to system "PUBLIC SAFETY": pass --share to switch them together, or pick another, and the lowest free one is 0

$ radiocli quick-keys set system "SCHOOLS" 1 --share
The system "SCHOOLS" is on quick key 5.1. It was on 2.
```

Clearing a key with something switched off under it:

```
$ radiocli quick-keys off 5.1.2
5.1.2 is off: department "POLICE"

$ radiocli quick-keys clear system "PUBLIC SAFETY"
Cleared quick key 1 from system "PUBLIC SAFETY".
Switched on first, so that nothing is left off with no key to switch it on: 5.1.2
```

Saving a setup and coming back to it:

```
$ radiocli quick-keys save night
Saved "night": 9 on, 1 off.

$ radiocli quick-keys saved
NAME   SAVED             ON                                                      OFF
day    2026-12-16 21:29  5, 5.1, 5.1.1, 5.1.2, 5.3, 5.3.1, 5.3.2, 5.3.3, 7, 7.1  -
night  2026-12-16 21:30  5, 5.1, 5.1.1, 5.1.2, 5.3.1, 5.3.2, 5.3.3, 7, 7.1       5.3

$ radiocli quick-keys load day
5 is already on: list "GREENDALE"
5.1 is on: system "PUBLIC SAFETY"
5.1.1 is already on: department "FIRE"
5.1.2 is already on: department "POLICE"
5.3 is already on: system "STATE POLICE"
5.3.1 is already on: department "DISPATCH"
5.3.2 is already on: site "NORTH TOWER"
5.3.3 is already on: site "SOUTH TOWER"
7 is on: list "GREEN BANK"
7.1 is already on: system "OBSERVATORY"
```

Putting a list on two startup keys, then on none:

```
$ radiocli quick-keys startup "GREENDALE" 1 4
The list "GREENDALE" is on startup keys: 1, 4

$ radiocli quick-keys startup "GREENDALE" --none
The list "GREENDALE" is on no startup keys.
```

Showing the search keys, and changing the first:

```
$ radiocli quick-keys search
search key 1: Custom 1
search key 2: Custom 2
search key 3: Custom 3

$ radiocli quick-keys search 1 tone-out
search key 1: Tone Out
```

## Output

Results go to stdout. Notes about them go to stderr: what is still scanned, what
was switched on first, what was passed over, and that nothing is left to scan.

### The listing

Under `--output text`, the bare command prints a table. Each entry is indented
under what it is in.

| Column | Meaning |
| ------ | ------- |
| `NAME` | The entry's name. |
| `KIND` | `list`, `system`, `department` or `site`. |
| `QUICK KEY` | The key, as a path. Only the entry's own number when something above it has no key. `-` when it has none. |
| `STATE` | `on`, `off`, `inactive`, `not scanned`, or `-` when the entry has no key. |

An `inactive` key is assigned but cannot be switched, because something above it
has no key or there is nothing in it to scan. A `not scanned` list is one the
scanner is not set to scan.

Under `--output json`, it prints an array with one object for each entry, each
followed by what is in it. The array is `[]` when the scanner has no lists.

| Field | Type | Present | Description |
| ----- | ---- | ------- | ----------- |
| `kind` | string | Always | `list`, `system`, `department` or `site`. |
| `name` | string | Always | The entry's name. |
| `index` | string | Always | The number the scanner knows the entry by. |
| `in` | string | Except for a list | The name of the list or system that holds it. |
| `scanned` | boolean | For a list | Whether the scanner is set to scan the list. |
| `quickKey` | string | When it has a key | The entry's own key, such as `1`. |
| `address` | string | When it and everything above it has a key | The key as a path, such as `5.1`. |
| `state` | string | Always | `on`, `off`, `inactive` or `none`. A list that is not scanned is `inactive` when it has a key. |

```
$ radiocli quick-keys -o json
[
  {
    "kind": "system",
    "name": "PUBLIC SAFETY",
    "index": "576",
    "in": "GREENDALE",
    "quickKey": "1",
    "address": "5.1",
    "state": "on"
  }
]
```

### `on`, `off`, `toggle`, `only` and `load`

Text output is one line for each key named, and for each other key that was
switched. Under `--output json` it is an array with one object for each:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `address` | string | The key, as a path. |
| `state` | string | `on` or `off`, as the scanner reports it afterwards. |
| `changed` | boolean | `false` when it was already that way. |
| `controls` | array | What the key switches. Each object has a `kind` and a `name`, both strings. |

```
$ radiocli quick-keys off 5.3 -o json
[
  {
    "address": "5.3",
    "state": "off",
    "changed": true,
    "controls": [
      {
        "kind": "system",
        "name": "STATE POLICE"
      }
    ]
  }
]
```

### `set` and `clear`

`set` prints one sentence, or one object. `clear` prints one sentence for each key
it took away, or an array of objects that is `[]` when there was none to take.
Each object has the fields of the listing as the entry is afterwards, and one
more:

| Field | Type | Present | Description |
| ----- | ---- | ------- | ----------- |
| `was` | string | When it had a key before | The key the entry was on. |

```
$ radiocli quick-keys clear system "SCHOOLS" -o json
[
  {
    "kind": "system",
    "name": "SCHOOLS",
    "index": "591",
    "in": "GREENDALE",
    "state": "none",
    "was": "2"
  }
]
```

### `save`, `saved` and `forget`

`save` prints one sentence, or one object. `saved` prints a table, or an array of
the same objects that is `[]` when nothing is saved:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `name` | string | What the setup is called. |
| `saved` | string | When it was saved, as an RFC 3339 time with its offset from UTC. |
| `on` | array of strings | The keys it switches on, as paths. |
| `off` | array of strings | The keys it switches off, as paths. |

`forget` prints `deleted` and the name, or an object whose three fields are
strings: `action`, which is `deleted`, `kind`, which is `quick key setup`, and
`name`.

### `startup`

One sentence, or one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `list` | string | The list's name. |
| `index` | string | The number the scanner knows the list by. |
| `startupKeys` | array of numbers | The startup keys the list is on, `[]` when it is on none. |

### `search`

One line for each search key, with `-` for one that starts nothing. Under
`--output json` it is an array:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `key` | number | `1`, `2` or `3`. |
| `target` | string | What the key starts, in the scanner's own words, such as `Custom 1` or `Tone Out`. Empty when it starts nothing. |

## What the other commands show

[`favorites`](favorites.md) marks a list whose key is switched off. `systems`,
`departments` and `sites` show an entry's key and not whether it is on.
[`scanning`](scanning.md) does not take quick keys into account: it lists channels
under a key that is off as though they were being scanned.

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any command
can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: the scanner will not answer for its quick keys while it is in a menu, on the weather channels or searching: run "radiocli scan", then try again: <detail>` | The scanner refuses this unless it is scanning or holding. | Run [`scan`](scan.md), then the command again. |
| `error: "<key>" is not a quick key: want numbers from 0 to 99, such as 5 for a list, 5.1 for a system in it, or 5.1.2 for a department or site in that` | The key is not written as a path. | Copy it from the `QUICK KEY` column. |
| `error: "<key>" is not a quick key: want a number from 0 to 99` | `set` was given something other than one whole number in range. | Pass the number alone, without the path. |
| `error: no quick key was named: name one, such as "radiocli quick-keys on 5", or pass --all for every one` | `on` or `off` was given neither a key nor `--all`. | Pass one. |
| `error: nothing has quick key <key>: run "radiocli quick-keys" to see the ones in use` | Nothing is on that key. | Use one from the listing. |
| `error: quick key <key> is for list "<name>", which is not being scanned, so the scanner will not switch it: include the list with "radiocli favorites scan", then try again` | The scanner answers for the keys of scanned lists only. | Run [`favorites scan`](favorites.md) with every list you want scanned, this one included. |
| `error: quick key <key> is for <kind> "<name>", which the scanner is not using: it has nothing in it to scan yet` | A key works only once there is a frequency under it. | Add one with [`channels new`](channels.md) or [`sites`](sites.md). |
| `error: no quick key can be switched: nothing being scanned has one. Assign one with "radiocli quick-keys set"` | `--all` found no keys. | Assign one. |
| `error: "<kind>" cannot have a quick key: want list, system, department, site` | The first argument is not one of the four. | Use one of them. |
| `error: no favorites list is called "<name>": run "radiocli favorites" to see them. The scanner's built-in sources have no quick keys` | No list has that name. | Use a name from [`favorites`](favorites.md). |
| `error: no system is called "<name>" in the lists being scanned: the scanner does not say what is in a list until it scans it, so include its list with "radiocli favorites scan" first. Not being scanned: <lists>` | Nothing the scanner will show has that name. The same message names a department or a site. | Check the name, or include the list it is in. |
| `error: no system is called "<name>": run "radiocli quick-keys" to see them` | The same, with every list being scanned. | Use a name from the listing. |
| `error: <count> systems are called "<name>": name one by its index instead: <indexes>` | The name is shared. The same message names a list, a department or a site. | Pass one of the indexes. |
| `error: quick key <key> already belongs to <kind> "<name>": pass --share to switch them together, or pick another, and the lowest free one is <key>` | Something beside the entry has the key. | Pick another, or pass `--share`. |
| `error: quick key <key> already belongs to list "<name>", and lists cannot share one: pick another, and the lowest free one is <key>` | Another list has the key. | Pick another. |
| `error: putting list "<name>" on quick key <key>: the scanner opened "<other>" instead of "<name>", so nothing was changed: the two names look the same on its screen, and renaming one of them fixes it` | Two list names start the same way and the scanner's screen cuts both short. `clear` and `startup` report it too. | Run [`favorites rename`](favorites.md) on one of them. |
| `error: this takes away <count> quick keys and cannot be undone: pass --yes to go ahead` | `clear --all` was run without `--yes`. Nothing was changed. | Add `--yes`. |
| `error: accepts 2 arg(s), received <count>` | `clear` needs a kind and a name, or `--all`. | Pass both, or `--all`. |
| `error: clearing the quick key of <kind> "<name>", with <count> of <total> done: <detail>` | The scanner stopped part of the way through. The keys counted are gone. | Run the bare command to see what is left, then run it again. |
| `error: the scanner accepted the change but still reports quick key <key> as it was: run "radiocli quick-keys" to see what is on` | The scanner answered OK and did not switch the key. | Run the bare command, then try again. |
| `error: a setup called "<name>" is already saved: pass --replace to save over it` | The name is taken. | Pick another, or pass `--replace`. |
| `error: no setup is called "<name>": the saved ones are <names>` | Nothing was saved under that name. With nothing saved at all, it says so instead. | Use one of the names listed. |
| `error: the scanner is not using any of the quick keys in "<name>": include their lists with "radiocli favorites scan", then try again` | None of the setup's lists are being scanned. | Run [`favorites scan`](favorites.md) with the lists it is for. |
| `error: there is nothing to save: nothing being scanned has a quick key. Assign one with "radiocli quick-keys set"` | There are no keys to store. | Assign one. |
| `error: <path> is damaged: fix it, or delete it to start again: <detail>` | The file of saved setups is not valid JSON. | Fix it, or delete it. Deleting it loses the setups. |
| `error: <path> was written by a different version of radiocli: update radiocli, or delete it to start again` | The file has a layout this version cannot read. | Run [`update`](update.md), or delete it. |
| `error: "<key>" is not a startup key: want a number from 0 to 9` | The startup key is out of range. | Use `0` to `9`. |
| `error: --none takes the list off every startup key: pass it without naming any` | Keys and `--none` were both given. | Pass one or the other. |
| `error: "<key>" is not a search key: want a number from 1 to 3` | There are three search keys. | Use `1`, `2` or `3`. |
| `error: a search key cannot start "<target>": want a bank number from 0 to 9, "none", or <names>` | The scanner does not offer that. | Use one of the names listed. |

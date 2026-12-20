# database

Keeps a copy of your scanner's radio database on your computer. Run it once so
that the tool can tell you who is using a frequency.

## Overview

Your scanner's memory card holds a database of radio users across the United
States and Canada, with their names, positions and tones. The scanner cannot be
asked for it over the cable, so `database import` copies it from the card to your
computer, and [`identify`](identify.md) and [`discover`](discover.md) look
frequencies up in the copy. `database` on its own reports what was copied and how
old it is. The card is only read, and nothing on the scanner changes. The copy is
about 55 MB and goes in a folder named `database` beside the config file, whose
place is given in [global flags](../global_flags.md). It never updates itself: to
get newer data, update the scanner with Uniden's Sentinel software, then import
again. Neither command talks to the scanner over the serial port.

## Usage

```
radiocli database [flags]
radiocli database import [--from <folder>]
```

## Parameters

`database` has no flags of its own. `database import` has one.

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `--from` | No | none | The card or backup folder to copy from. `database import` only. |
| `-h`, `--help` | No | none | Print the command's help and exit. |

### `--from`

Names the folder to copy from. Four are accepted: a memory card, the `BCDx36HP`
folder on one, a folder made by [`backup`](backup.md), and the `HPDB` folder
inside any of those. A backup made with `--database=false` has no database in it
and is refused.

Without it, the command looks for a mounted card, in the same places `backup`
does. It does not search on Windows, so `--from` is needed there.

```
radiocli database import --from ~/sds150-backups/SDS150-2026-08-05-1730
```

### Global flags that change these commands

- `--output` selects whether the report is printed as lines or as JSON.
- `--config` moves the copy, because it is kept beside the config file.

`--device`, `--pace` and `--wait` have no effect here.

## Examples

Importing from a backup, with no scanner needed:

```
$ radiocli database import --from ~/Desktop/SDS150-2026-08-05-1730
Copying the database from /Users/example/Desktop/SDS150-2026-08-05-1730/HPDB
imported:  2026-12-20 11:18 (today)
published: 2025-03-09 (651 days ago)
channels:  203842
systems:   5483 trunked, with 23403 sites
source:    /Users/example/Desktop/SDS150-2026-08-05-1730/HPDB
path:      /Users/example/Library/Application Support/radiocli/database
```

The home folder in these paths was changed for this page.

Importing from the card. Start the scanner in mass storage mode first, as
[below](#reaching-the-card):

```
radiocli database import
```

It prints the same report, and reminds you to restart the scanner.

Checking how old the copy is:

```
$ radiocli database
imported:  2026-12-20 11:18 (today)
published: 2025-03-09 (651 days ago)
channels:  203842
systems:   5483 trunked, with 23403 sites
source:    /Users/example/Desktop/SDS150-2026-08-05-1730/HPDB
path:      /Users/example/Library/Application Support/radiocli/database
```

This copy is new, but the data in it is not. Updating the scanner and importing
again would fix that.

## Output

Both commands write the same report to stdout. Everything else goes to stderr.

Under `--output text`:

| Line | Meaning |
| ---- | ------- |
| `imported` | When the copy was made, in your computer's time zone, and how long ago. |
| `published` | The day the database was published, and how long ago. `unknown` when the database does not say. |
| `channels` | How many conventional channels it lists. |
| `systems` | How many trunked systems it lists, and how many sites they have. |
| `source` | The folder it was copied from. |
| `path` | The folder the copy is in. |

Under `--output json`, stdout holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `path` | string | The folder the copy is in. |
| `imported` | string | When the copy was made, as an RFC 3339 time. |
| `published` | string | The day the database was published, as `YYYY-MM-DD`. Empty when the database does not say. |
| `source` | string | The folder it was copied from. |
| `files` | number | How many files were copied. |
| `bytes` | number | How many bytes were copied. |
| `channels` | number | How many conventional channels it lists. |
| `systems` | number | How many trunked systems it lists. |
| `sites` | number | How many sites those systems have. |
| `importedDaysAgo` | number | Whole days since the copy was made. |
| `publishedDaysAgo` | number or null | Whole days since the database was published. `null` when the database does not say. |

## Reaching the card

The card can only be read while the scanner is in mass storage mode, and no other
command can reach the scanner while it is.

1. Turn the scanner off, then on again with the cable connected.
2. When it asks, press `E` for Mass Storage. It asks for about 15 seconds, then
   starts normally.
3. Run `radiocli database import`.
4. Restart the scanner.

## What happens to the old copy

It stays in use until the new one has been copied and checked, so an import that
fails leaves you with what you had. The check reads every file, and refuses a
database that is missing any state it lists.

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: no database has been imported` followed by the steps | `database` was run before any import. | Follow the steps printed. |
| `error: no scanner card is mounted` followed by the steps | `database import` found no card. | Follow the steps printed, or pass `--from`. |
| `error: <folder> does not hold a scanner's database: want a memory card, or a folder made by "radiocli backup" without --database=false` | There is no database where `--from` points, or on the card that was found. | Name another folder. |
| `error: --from is empty: want a memory card, or a folder made by "radiocli backup"` | `--from` was given an empty value. | Name a folder, or leave `--from` out. |
| `error: the database in <folder> is not whole: <number> of the <number> states it lists are missing. A backup that was interrupted looks like this, so copy the card again` | Some of its files are not there. | Import from the card, or from a complete backup. |
| `error: the database in <folder> lists no channels, so it was not imported` | The files are there with nothing in them. | Import from the card, or from another backup. |
| `error: copying the database: <detail>` | A file could not be read or written. | Check that the card is still mounted and the disk has 55 MB free. |
| `error: checking the copy: <detail>`, `error: finishing the copy: <detail>` or `error: replacing the old copy: <detail>` | The copy was made and could not be put in place. The message says where the old copy is if it could not be put back. | Check that the folder beside the config file can be written to, then import again. |
| `error: reading the imported database: <detail>` followed by the fix | The copy is damaged. | Run `radiocli database import` again. |

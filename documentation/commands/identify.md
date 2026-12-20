# identify

Lists who is likely to be using a frequency. Run it when you have heard something
and want a name for it.

## Overview

`identify` looks a frequency up in the radio database and lists the channels and
trunked sites that use it, likeliest first. Frequencies are reused all over the
country, so the same one can have hundreds of users, and the tone and your
position are what narrow them down. Every match says how good it is, because the
first one is not always right. **It needs a database, which
[`database import`](database.md) copies to your computer once.** Distances are
measured from `--position`, or from the position the scanner is set to, which
[`location`](location.md) reports. It only reads: it changes nothing on the
scanner or on your computer. With `--position` it needs no scanner.

## Usage

```
radiocli identify <frequency> [flags]
```

## Parameters

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<frequency>` | Yes | none | The frequency to look up, in megahertz unless a unit is given. |
| `--limit` | No | `10` | The most matches to list. `0` lists all of them. |
| `--position` | No | none | The latitude and longitude to measure from. |
| `--tone` | No | none | The tone it was heard with. |
| `-h`, `--help` | No | none | Print the command's help and exit. |

### `<frequency>`

A number of megahertz, or a number followed by `MHz`, `kHz` or `Hz` in any case.
An entry matches when it is less than 100 Hz away.

### `--position`

A latitude and a longitude in degrees, separated by a comma, with south and west
negative.

Without it, the position comes from the scanner. When no scanner is attached, or
the scanner has no position set, the matches are still listed and have no
distances. With more than one scanner attached, name one with `--device`.

```
radiocli identify 155.295 --position 38.433056,-79.839722
```

### `--tone`

The tone or code, in any case, as the `TONE` column of [`discover`](discover.md)
prints it:

| Kind | Written as |
| ---- | ---------- |
| CTCSS | `"CTCSS 136.5Hz"`, `"CTCSS 136.5"` or `136.5`. Without `CTCSS` it needs the decimal point. |
| DCS | `"DCS 023"` |
| P25 NAC | `"NAC 237h"` or `"NAC 237"` |
| DMR color code | `"Color Code 1"` |
| NXDN RAN | `"RAN 1"` |

How the scanner itself prints the last two has not been verified.

### Global flags that change this command

- `--device` names the scanner to take the position from. Get the value from the
  `port` column of [`devices`](devices.md). Not used with `--position`.
- `--output` selects `text` or `json`.

`--pace` has no effect here. This command presses no keys.

## Examples

With a tone and a position:

```
$ radiocli identify 155.295 --tone "CTCSS 192.8Hz" --position 38.433056,-79.839722 --limit 5
MATCH     NAME                                WHERE                                                                           SERVICE        TONE           DISTANCE  COVERED
strong    Pocahontas County Fire / Rescue     West Virginia / Pocahontas / Government Services - Fire Departments             EMS-Talk       CTCSS 192.8Hz  10.4 mi   yes
possible  Pocahontas County EMS - (Direct)    West Virginia / Pocahontas / Government Services - EMS Agencies                 EMS-Talk       -              10.4 mi   yes
possible  ASRC SAR Tactical                   Virginia / Search and Rescue / Appalachian Search and Rescue Conference (ASRC)  Emergency Ops  -              102.0 mi  yes
unlikely  Pocahontas County EMS - (Cheat)     West Virginia / Pocahontas / Government Services - EMS Agencies                 EMS Dispatch   DCS 025        10.4 mi   yes
unlikely  Pocahontas County EMS - (Snowshoe)  West Virginia / Pocahontas / Government Services - EMS Agencies                 EMS Dispatch   DCS 023        10.4 mi   yes
374 more not shown. Pass --limit 0 for all of them.
```

The tone picks one of several users in the same county.

Without the tone, nothing can tell those apart:

```
$ radiocli identify 155.295 --position 38.433056,-79.839722 --limit 3
MATCH     NAME                                WHERE                                                            SERVICE       TONE     DISTANCE  COVERED
possible  Pocahontas County EMS - (Cheat)     West Virginia / Pocahontas / Government Services - EMS Agencies  EMS Dispatch  DCS 025  10.4 mi   yes
possible  Pocahontas County EMS - (Direct)    West Virginia / Pocahontas / Government Services - EMS Agencies  EMS-Talk      -        10.4 mi   yes
possible  Pocahontas County EMS - (Snowshoe)  West Virginia / Pocahontas / Government Services - EMS Agencies  EMS Dispatch  DCS 023  10.4 mi   yes
376 more not shown. Pass --limit 0 for all of them.
```

A frequency that belongs to a site of a trunked system:

```
$ radiocli identify 453.175 --position 38.433056,-79.839722 --limit 2
MATCH     NAME                                   WHERE                                                                         SERVICE         TONE      DISTANCE  COVERED
possible  Elkins                                 West Virginia / WV SIRN: West Virginia Statewide Interoperable Radio Network  Trunked site    NAC 170h  30.8 mi   no
unlikely  Nicholas County Fire / EMS - Dispatch  West Virginia / Nicholas / Public Safety - Fire Departments                   Multi-Dispatch  DCS 343   54.0 mi   no
120 more not shown. Pass --limit 0 for all of them.
```

As JSON:

```
$ radiocli -o json identify 155.295 --tone 192.8 --position 38.433056,-79.839722 --limit 1
{
  "frequency": "155.295000MHz",
  "tone": "CTCSS 192.8Hz",
  "position": {
    "latitude": 38.433056,
    "longitude": -79.839722
  },
  "published": "2025-03-09",
  "total": 379,
  "matches": [
    {
      "match": "strong",
      "kind": "channel",
      "name": "Pocahontas County Fire / Rescue",
      "department": "Government Services - Fire Departments",
      "system": "Pocahontas",
      "systemType": "Conventional",
      "state": "West Virginia",
      "service": "EMS-Talk",
      "tone": "CTCSS 192.8Hz",
      "toneMatch": "same",
      "distance": 10.4,
      "covered": true
    }
  ]
}
```

## Output

The matches go to stdout. Notes go to stderr, including how many matches were
left out. When nothing uses the frequency, text output leaves stdout empty, says
so on stderr, and exits with status `0`.

Under `--output text`, the matches are a table:

| Column | Meaning |
| ------ | ------- |
| `MATCH` | How good the match is: `strong`, `possible` or `unlikely`. |
| `NAME` | The channel, or the site of a trunked system. |
| `WHERE` | Where it sits in the database, as `state / system / department`, or `state / system` for a site. A system that covers several states shows `Multiple states`. |
| `SERVICE` | What the channel is used for, or `Trunked site`. |
| `TONE` | The tone it is listed with. `-` when the database has none. |
| `DISTANCE` | Miles to the middle of the area it covers. `-` when either place is not known. |
| `COVERED` | Whether you are inside the area it is listed as covering. `-` when `DISTANCE` is. |

Under `--output json`, stdout holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `frequency` | string | The frequency looked up, such as `155.295000MHz`. |
| `tone` | string | The tone from `--tone`. Absent when it was not given. |
| `position` | object or null | Where distances are measured from, as `latitude` and `longitude` in degrees. `null` when not known. |
| `published` | string | The day the database was published, as `YYYY-MM-DD`. Empty when it does not say. |
| `total` | number | How many entries use the frequency, including those `--limit` left out. |
| `matches` | array | The matches, best first. Empty when there are none. |
| `matches[].match` | string | `strong`, `possible` or `unlikely`. |
| `matches[].kind` | string | `channel` or `site`. |
| `matches[].name` | string | The channel or the site. |
| `matches[].department` | string | The department a channel is in. Absent for a site. |
| `matches[].system` | string | The system it is in, which is often a county. |
| `matches[].systemType` | string | `Conventional` for a channel. For a site, the kind of trunked system as the database spells it: `DmrOneFrequency`, `Edacs`, `Ltr`, `MotoTrbo`, `Motorola`, `Nxdn` or `P25Standard` in the database this was checked against. |
| `matches[].state` | string | The state it is filed under, or `Multiple states`. |
| `matches[].service` | string | What a channel is used for. Absent for a site. |
| `matches[].tone` | string | The tone it is listed with. Absent when there is none. |
| `matches[].toneMatch` | string | `same`, `different`, or `unknown` when either tone is missing. |
| `matches[].distance` | number or null | Miles to the middle of its area. `null` when not known. |
| `matches[].covered` | boolean or null | Whether the position is inside its area. `null` when `distance` is. |

## How good a match is

| Match | Meaning |
| ----- | ------- |
| `strong` | It is nearby and has the same tone. |
| `possible` | It is nearby and one of the two tones is missing. Or it has the same tone, and how far away it is is not known. |
| `unlikely` | Anything else: its tone is different, or it is not nearby. |

Nearby means inside the area it is listed as covering, or up to 25 miles outside.
That area is where its users work, and their signals carry further.

Nearby matches are listed first, the same tone before a missing one and a missing
one before a different one. Among equals, the closest comes first, and being
outside the area it covers counts against a match.

Some entries cover a region instead of a circle. Air shows and other nationwide
users are like this, and can be `covered` with the middle of their region a
thousand miles away.

A `strong` match is still not proof. The database can be out of date, and
[`database`](database.md) says how old it is.

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: no database has been imported` followed by the steps | There is nothing to look the frequency up in. | Follow the steps printed. |
| `error: "<text>" is not a number of megahertz: want one such as 155.550` | The frequency could not be read. | Correct it. |
| `error: "<text>" is not a tone: want one such as "136.5", "CTCSS 136.5Hz", "DCS 023", "NAC 237h", "Color Code 1" or "RAN 1"` | The tone could not be read. A bare number without a decimal point is refused, because it could be CTCSS or DCS. | Name the kind of tone. |
| `error: "<text>" is not a position: want a latitude and a longitude separated by a comma, such as 38.433056,-79.839722` | There is no comma in `--position`. | Pass both, separated by a comma. |
| `error: "<text>" is not a latitude: want degrees from -90 to 90` | The latitude is not a number in that range. A bad longitude is refused the same way, with `-180 to 180`. | Correct it. |
| `error: --limit <number> is less than nothing: want 0 for every match, or more` | `--limit` was negative. | Pass `0` or more. |
| `error: reading the scanner's position: <detail>` | The scanner did not say where it is. | Run [`scan`](scan.md) to take it out of its menus, or pass `--position`. |
| `error: reading the imported database: <detail>` | The copy is damaged. | Run `radiocli database import` again. |

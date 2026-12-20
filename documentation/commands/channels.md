# channels

Lists the channels inside one department, with the frequency and tone of each.
Run it to see what a department actually receives.

## Overview

A channel is the bottom of the scanner's memory and the thing everything else
exists to organise: a frequency, or a talkgroup on a trunked system, with a name
attached. `channels` reports them for one department at a time.

What a channel carries depends on the system above it. On a conventional system
it is a frequency. On a trunked system it is a **talkgroup**, because a trunked
system shares a pool of frequencies across everybody on it and hands one out per
transmission, so a frequency identifies nobody. See [`sites`](sites.md) for what
that means and where the frequencies live.

A conventional channel also has a **tone**: a code sent underneath the audio,
which the channel can be set to wait for before it opens. `All` means it waits
for nothing and opens on any signal, so on a shared frequency it opens for
everybody using it. [`channels tone`](#channels-tone) changes it.

This asks the scanner directly and usually takes one exchange, without stopping
the scan. A department with more channels than one reply holds is the
exception, described in [Long departments](#long-departments) below. It needs a
scanner, which is the only one attached unless `--device` names another.

A department's contents are two separate requests, `CFREQ` for frequencies and
`TGID` for talkgroups, and this asks for both. No department holds a mix: which
one answers is decided by the system above it.

## Usage

```
radiocli channels <department> [flags]
radiocli channels new <department> <frequency|TGID:id> <name> [flags]
radiocli channels rename <department> <name> <new-name> [flags]
radiocli channels priority <department> <channel> [on|off] [flags]
radiocli channels tone <department> <channel> [tone] [flags]
radiocli channels delete <department> <name> --yes [flags]
```

## Parameters

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<department>` | Yes | none | The department to look inside, by index or by name. |
| `--names` | No | `false` | List the names only, without what each channel receives or its tone. |
| `--allow-duplicate` | No | `false` | On `new` only: create the channel even though the scanner already has that frequency in reach. |

### `<department>`

Which department's channels to list. Get the name or index from
[`departments`](departments.md). A name is matched without regard to case, and
costs the lookup described there, because a department's index says nothing
about which system or favorites list holds it.

### `--names`

Reports the names alone, without the `RECEIVES` and `TONE` columns, or their
fields under `--output json`.
This used to be the quick form, back when each frequency meant opening a channel
and climbing back out. Both are normally one exchange, so this is usually a
narrower table rather than a faster command. In a long department it is the
quick form again, for the reason below.

## Examples

Listing a conventional department's channels:

```
$ radiocli channels "FIRE RESCUE"
NAME          RECEIVES       TONE
DISPATCH      153.980000MHz  All
FIREGROUND 2  154.415000MHz  All
FIREGROUND 3  155.235000MHz  All
```

A trunked department holds talkgroups instead, which have no tone:

```
$ radiocli channels "GREENDALE FIRE"
NAME           RECEIVES   TONE
FIRE DISPATCH  TGID:9051  -
CHANNEL 2      TGID:9053  -
CHANNEL 3      TGID:9055  -
```

Names only:

```
$ radiocli channels "FIRE RESCUE" --names
NAME
DISPATCH
FIREGROUND 2
FIREGROUND 3
```

As JSON, where the two are separate fields rather than one:

```
$ radiocli channels "POLICE DEPARTMENT" -o json
[
  {
    "name": "DISPATCH",
    "frequency": "155.550000MHz",
    "tone": "All"
  }
]
```

## Output

The table goes to stdout. The empty-department message goes to stderr, as do
debug logs from `--verbose`.

Under `--output text`, stdout holds a header row and one row per channel:

```
NAME          RECEIVES       TONE
DISPATCH      153.980000MHz  All
```

| Column | Description |
| ------ | ----------- |
| `NAME` | The channel's name, exactly as the scanner holds it. |
| `RECEIVES` | The frequency in megahertz, or the talkgroup written `TGID:9051`, as the scanner writes either. `-` when the channel has neither. |
| `TONE` | The tone or code the channel is set to, as the scanner writes it. `All` when it opens on any signal. Followed by `(locked out)` when the channel stays closed for that tone instead of waiting for it. `-` for a talkgroup, and for a channel read off the menus, as described in [Long departments](#long-departments). |

Under `--output json`, stdout holds an array of objects, in the order the
scanner lists them:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `name` | string | The channel's name. |
| `frequency` | string | The frequency as the scanner writes it. Absent on a trunked channel. |
| `talkgroup` | string | The talkgroup as the scanner writes it. Absent on a conventional channel. |
| `tone` | string | The tone or code the channel is set to, as the scanner writes it. `All` when it opens on any signal. Absent on a trunked channel, and when the channel was read off the menus. |
| `toneLockedOut` | boolean | `true` when the channel stays closed for `tone` instead of waiting for it. Absent otherwise. |

**The tone is the setting, not what is on the air.** The values are written as
the scanner writes them, with any run of spaces reduced to one:

| Value | Meaning |
| ----- | ------- |
| `All` | Opens on any signal. |
| `CTCSS 100.0Hz` | Set to one CTCSS tone. |
| `DCS 023` | Set to one DCS code. |
| `NAC 293h` | Set to one P25 NAC, in hexadecimal. |
| `Tone Search` | Analog only, searching for the CTCSS or DCS in use. |
| `NAC Search` | Digital only, searching for the code in use. |

A channel can also be set to a DMR color code, NXDN RAN or IDAS area. The scanner
refuses those without a paid upgrade, so how they are written is unverified.

**A locked out tone is the opposite of a required one.** The scanner's `Set
Lockout` menu picks a tone the channel stays closed for. The scanner writes the
tone the same way for both, so the table marks it, as `DCS 023 (locked out)`, and
the JSON carries `toneLockedOut`.

**The table puts them in one column and the JSON keeps them apart** on purpose.
A person reading a department wants one answer to "what does this receive", and
no department mixes the two, so a single column is never ambiguous. Anything
parsing the output wants to know which of the two it got without matching on a
prefix.

Both are strings rather than numbers, because that is how the scanner holds
them, and because a talkgroup is not a quantity: it is an identifier that
happens to be written in digits.

A department holding no channels prints nothing to stdout, says so on stderr,
and exits `0`.

## `channels new`

`new` creates a channel in a department, with a name:

```
$ radiocli channels new "POLICE DEPARTMENT" 155.550 "GREEN BANK DISPATCH"
GREEN BANK DISPATCH

$ radiocli channels new "GREENDALE FIRE" TGID:9051 "FIRE DISPATCH"
FIRE DISPATCH
```

**A frequency and a talkgroup are one argument, not two.** They are the same
thing in the same slot: the address of what the channel receives. A conventional
department takes megahertz; a trunked department takes a talkgroup, written with
the `TGID:` prefix the scanner itself uses when it reports one. The prefix is
matched without regard to case.

**Giving the wrong kind is refused before anything is created.** The scanner
decides which entry screen `New Channel` opens, and this checks which one it got
before typing into it:

```
$ radiocli channels new "GREENDALE FIRE" 153.980 "WRONG"
error: "GREENDALE FIRE" is in a trunked system and takes a talkgroup, not a frequency: write it with the prefix the scanner uses, as TGID:9051
Nothing has been created
```

That check matters more than it looks. A talkgroup typed into a frequency screen
would be created as a channel on 9051 MHz, which the scanner accepts without
complaint and which receives nothing.

**The address is read before the scanner is touched.** A frequency may carry a
unit in any spelling, exactly as [`tune`](tune.md) takes one, and is converted to
digits before it is typed, because the entry screen has keys for digits and a
decimal point alone. Anything that is not a frequency at all is refused where it
costs nothing:

```
$ radiocli channels new "POLICE DEPARTMENT" wideband "NO"
error: "wideband" is not a frequency: write it in megahertz, as 155.475, or write a talkgroup as TGID:9051
```

Leaving the address out is refused in the terms of what was left out. A blank
address is a missing frequency, and a bare `TGID:` is a missing talkgroup:

```
$ radiocli channels new "POLICE DEPARTMENT" "" "NO"
error: no frequency was given: write it in megahertz, as 155.475, or write a talkgroup as TGID:9051
```

**It comes before the name because that is the order the scanner asks in.**
Pressing `New Channel` opens the entry screen before any channel exists; the
channel is created by what is typed there, and naming it is a separate step
afterwards. The argument order follows the scanner rather than what would read
more naturally.

The frequency is written in megahertz, which is the unit the scanner's own
screen asks for. Unlike [`tune`](tune.md), no unit suffix is accepted here,
because the screen accepts only digits and a decimal point.

The address and the name are each sent whole, in one command. Should the scanner
refuse one, a number is entered with the digit keys and a name by turning the
knob to each character, which is slower.

A talkgroup can also hold an `i`, which marks an I-call, or a `-`, which
separates the parts of an EDACS one:

```
$ radiocli channels new "CASS FIRE" TGID:i12345 "CASS UNIT"
CASS UNIT
$ radiocli channels new "DURBIN FIRE" TGID:12-034 "DURBIN DISPATCH"
DURBIN DISPATCH
```

`i` works on Motorola, EDACS and P25 systems. `-` has worked only on EDACS: every
number holding one was refused on a newly created Motorola or P25 system.

**A value the scanner will not take creates nothing**, and the error quotes what
the scanner said:

```
$ radiocli channels new "CASS FIRE" TGID:1234-5 "CASS DISPATCH"
error: the scanner refused TGID:1234-5, saying "Bad TGID": nothing was created
```

The channel is read back afterwards to confirm it is there, on the address asked
for.

**This stops the scanner scanning**, and returns it when finished.

### Duplicate frequencies

A frequency the scanner can already reach makes it ask, on screen, whether to add
it again: **Frequency Exists / Accept? (Y/N)**. That prompt is a popup rather
than a menu, and it does not clear itself.

`radiocli` answers it **no** and fails saying so:

```
$ radiocli channels new "CB Channels" 27.055 "CH 08"
error: 27.055 is already in reach of "CB Channels", and the scanner asked whether to add it again: that was answered no and nothing was created
Pass --allow-duplicate to answer yes
```

No is the default because the way anybody meets this prompt is by running the
same create twice, and a repeated command should be harmless rather than end in
two copies. If the duplicate is deliberate, and it sometimes is, say so:

```
$ radiocli channels new "CB Channels" 27.055 "CH 08 ALT" --allow-duplicate
CH 08 ALT
```

Before this was handled, the command walked into the prompt looking for the name
screen, timed out after three seconds, and left the scanner sitting on the
question with a half-made channel behind it. If an older version has left one
there, `radiocli key no` followed by `radiocli scan` clears it.

## Long departments

The scanner sends a long list in pages of roughly a kilobyte, one straight after
another. `radiocli` reads all of them, so a department of 23 channels is listed
in full in well under a second, without interrupting the scan.

Should a page go missing on the way, the channels that were in it are read the
slow way instead, off the scanner's own menus. That means opening each one to
read its frequency, which takes seconds and stops the scan. The tones are not read
that way, so every channel in the department then shows `-`, meaning unknown
rather than unset. `--names` skips that part. It has not been seen to happen, and the result is complete either way.

## When to use `scanning` instead

[`scanning`](scanning.md) answers a different question. It reports every channel
in the current scan, across all departments and systems, and it reaches the full
database, which this command cannot.

Use `channels` when you want one named department, including one that is
switched off. Use `scanning` when you want to know what the scanner is set up
to receive right now.

## The keyword that was not broken

This command used to walk the scanner's menus and read its screen, taking
several seconds and stopping the scan while it ran, because the protocol request
for a department's channels was believed to be broken: it answered with the
favorites list document whatever index it was given, and reported no error while
doing so. The request for a trunked site's frequencies did the same.

Neither was a firmware bug. **The keywords were wrong.** A department's contents
are `CFREQ` and `TGID`, not `CHN`, and a site's frequencies are `SFREQ`, not
`SITE_FRQ`. The scanner does not refuse a keyword it does not know; it answers
with the favorites list instead, which looks exactly like a request that failed
in a strange way.

Two things follow that are worth keeping in mind:

- **Check the elements, not the error.** A wrong keyword is reported as success.
  Every list read in this tool checks that the elements it got back are the ones
  it asked for, which is what made this findable at all.
- **A department is two lists, not one.** `CHN` was a guess at a single request
  for "the channels", and no such request exists, because a channel holds a
  frequency or a talkgroup depending on the system above it.

The menu walk is still there, and it earns its keep twice over. It runs if the
protocol will not answer, which is what worked for as long as the keywords were
wrong and what would keep this command alive on a firmware that behaves
differently. It also runs when the protocol answers but admits the answer is
short, which is the case described in [Long departments](#long-departments) and
the one that happens on a real radio.

One consequence of the old walk survives in the data. **Names are stored exactly
as they were typed**, including oddities: a channel really can be called
`FIREGROUND (`, because `(` sits a couple of positions from the digits on the
character wheel and a knob that overshoots while the name is being typed lands
there. A name like that is the stored name rather than a misreading, and
[`channels rename`](#channels-rename) is how to correct one without losing the
channel's frequency.

## `channels rename`

`rename` changes a channel's name and leaves everything else about it alone:

```
$ radiocli channels rename "FIRE RESCUE" "FIREGROUND (" "FIREGROUND 2"
FIREGROUND 2
```

**The department comes first**, the same way round as `new` and `delete`, and
for the same reason: channel names are not unique, so naming the channel alone
would not say which one to rename.

**The frequency is kept.** That is the point of the command. A name can always
be corrected by deleting the channel and creating it again, but that loses the
frequency and every per-channel setting with it: the tone, the modulation, the
alert color, the audio type. `rename` touches only the name.

**Nothing is saved until the whole name is in.** It is sent in one command, and
leaving the name screen before that discards. An interrupted rename leaves the old
name untouched rather than a half-typed one.

**A channel the department does not hold is refused**, and the refusal lists
what it does hold:

```
$ radiocli channels rename "DPW" "NO SUCH CHANNEL" "SOMETHING ELSE"
error: no channel called "NO SUCH CHANNEL" in "DPW": it holds "CH 1", "CH 2"
```

**Renaming to the name it already has does nothing**, and says so on stderr
without stopping the scanner scanning:

```
$ radiocli channels rename "DPW" "CH 1" "CH 1"
That channel is already called "CH 1".
```

The channel is read back afterwards to confirm the new name is there.

**This stops the scanner scanning**, and returns it when finished.

## `channels priority`

`priority` reports whether one channel is a priority channel:

```
$ radiocli channels priority "CASS FIRE" DISPATCH
priority: off
```

Adding `on` or `off` changes it:

```
$ radiocli channels priority "CASS FIRE" DISPATCH on
priority: on
```

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<department>` | Yes | none | The department holding the channel, by index or by name, from [`departments`](departments.md). |
| `<channel>` | Yes | none | The channel, by name or by index. A name is matched without regard to case. |
| `on` or `off` | No | none | The setting to give the channel, in any case. Left out, the setting is reported and nothing is changed. |

**Priority scan has to be on for the mark to do anything.** The scanner can break
off from what it is doing to check its priority channels, and whether it does is
a separate setting: `Set Priority` in the scanner's own `Priority Scan` menu,
which takes `Off`, `Priority DND` or `Priority Scan`. This command marks the
channel and leaves that setting alone.

It works on a talkgroup the same way as on a frequency. The setting is stored on
the channel, and stays until it is changed again.

The channel is read back after a change to confirm it. A channel that is already
set as asked is not written to, which is not an error.

Under `--output json`, both forms print one object:

```
$ radiocli channels priority "CASS FIRE" DISPATCH on -o json
{
  "name": "DISPATCH",
  "index": "149",
  "in": "CASS FIRE",
  "priority": true
}
```

| Field | Type | Description |
| ----- | ---- | ----------- |
| `name` | string | The channel's name, as the scanner holds it. |
| `index` | string | How the scanner names the channel in other requests. |
| `in` | string | The name of the department that holds it. |
| `priority` | boolean | Whether it is a priority channel, after any change. |

`channels` does not list this setting, because the scanner leaves it out of its
channel lists. It is read from the channel's own menu instead.

**This stops the scanner scanning**, and returns it when finished. Reporting the
setting does so as well as changing it. A scanner held on one channel is
released.

## `channels tone`

`tone` reports the tone one channel is set to:

```
$ radiocli channels tone "CASS FIRE" DISPATCH
tone: All
```

Adding a tone changes it:

```
$ radiocli channels tone "CASS FIRE" DISPATCH "CTCSS 100.0"
tone: CTCSS 100.0Hz
```

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `<department>` | Yes | none | The department holding the channel, by index or by name, from [`departments`](departments.md). |
| `<channel>` | Yes | none | The channel, by name or by index. A name is matched without regard to case. |
| `[tone]` | No | none | The tone to give the channel, from the table below, in any case. Left out, the tone is reported and nothing is changed. |
| `--lock-out` | No | `false` | Keep the channel closed for this tone, rather than waiting for it. Only with a CTCSS or a DCS. |

| `[tone]` | What the channel opens on |
| -------- | ------------------------- |
| `all` | Any signal. |
| `"CTCSS 100.0"` | One CTCSS tone, in hertz. `Hz` on the end is optional, and so is a trailing `.0`. |
| `"DCS 023"` | One DCS code. Leading zeros are optional. |
| `"NAC 293"` | One P25 NAC, as up to three hexadecimal digits. An `h` on the end is optional. |
| `"tone search"` | Analog only, searching for the CTCSS or DCS in use. |
| `"NAC search"` | Digital only, searching for the code in use. |

A tone of two words is one argument, so it needs quotes. These are the spellings
`channels` prints, so a tone copied from the listing can be given back. The one
exception is `(locked out)`, which is written as `--lock-out` instead.

**The wrong tone silences the channel.** A channel waiting for a tone stays closed
for every transmission without it, and nothing on the scanner says so. `all` is
the setting that cannot miss anything.

**A tone also sets the audio type**, because the scanner keeps the two as one
setting. A CTCSS, a DCS and `tone search` make the channel analog only. A NAC and
`NAC search` make it digital only. `all` takes either.

**`--lock-out` is the opposite of a plain tone.** The channel stays closed for that
tone:

```
$ radiocli channels tone "CASS FIRE" DISPATCH "DCS 023" --lock-out
tone: DCS 023 (locked out)
```

Giving the same tone without the flag makes it a required one again.

**Only a tone the scanner has is accepted.** It is refused before anything is
changed, rather than rounded to the nearest. The CTCSS tones are:

```
67.0, 69.3, 71.9, 74.4, 77.0, 79.7, 82.5, 85.4, 88.5, 91.5, 94.8, 97.4, 100.0,
103.5, 107.2, 110.9, 114.8, 118.8, 123.0, 127.3, 131.8, 136.5, 141.3, 146.2,
151.4, 156.7, 159.8, 162.2, 165.5, 167.9, 171.3, 173.8, 177.3, 179.9, 183.5,
186.2, 189.9, 192.8, 196.6, 199.5, 203.5, 206.5, 210.7, 218.1, 225.7, 229.1,
233.6, 241.8, 250.3, 254.1.
```

The DCS codes are:

```
006, 007, 015, 017, 021, 023, 025, 026, 031, 032, 036, 043, 047, 050, 051, 053,
054, 065, 071, 072, 073, 074, 114, 115, 116, 122, 125, 131, 132, 134, 141, 143,
145, 152, 155, 156, 162, 165, 172, 174, 205, 212, 214, 223, 225, 226, 243, 244,
245, 246, 251, 252, 255, 261, 263, 265, 266, 271, 274, 306, 311, 315, 325, 331,
332, 343, 346, 351, 356, 364, 365, 371, 411, 412, 413, 423, 431, 432, 445, 446,
452, 454, 455, 462, 464, 465, 466, 503, 506, 516, 523, 526, 532, 546, 565, 606,
612, 624, 627, 631, 632, 654, 662, 664, 703, 712, 723, 731, 732, 734, 743, 754.
```

**A DMR color code, NXDN RAN or IDAS area cannot be set here.** The scanner refuses
them without a paid upgrade, so setting one is untested and this command does not
offer it.

**Only a frequency has a tone.** A talkgroup is refused.

The channel is read back after a change to confirm it. A channel that is already
set as asked is not written to, which is not an error.

Under `--output json`, both forms print one object:

```
$ radiocli channels tone "CASS FIRE" DISPATCH "DCS 023" -o json
{
  "name": "DISPATCH",
  "index": "149",
  "in": "CASS FIRE",
  "tone": "DCS 023",
  "toneLockedOut": false
}
```

| Field | Type | Description |
| ----- | ---- | ----------- |
| `name` | string | The channel's name, as the scanner holds it. |
| `index` | string | How the scanner names the channel in other requests. |
| `in` | string | The name of the department that holds it. |
| `tone` | string | The tone, after any change, spelled as `channels` spells it. |
| `toneLockedOut` | boolean | Whether the channel stays closed for `tone`, rather than waiting for it. Always present here. |

**Changing a tone stops the scanner scanning**, and returns it when finished. A
scanner held on one channel is released. Reporting a tone interrupts nothing.

## `channels delete`

`delete` removes one channel from a department:

```
$ radiocli channels delete "TEST DEPT" "TEST CH" --yes
deleted TEST CH
```

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `--yes` | Yes | `false` | Go ahead and delete it. |

**The department comes first**, the same way round as `new`. It has to be:
channel names are not unique. A scanner can hold several channels called
`DISPATCH`, one per department, and naming the channel alone would not say
which one to remove.

**`--yes` is required.** Without it nothing is touched and the command says
what would have gone:

```
$ radiocli channels delete "TEST DEPT" "TEST CH"
error: deleting the channel "TEST CH" from "TEST DEPT" cannot be undone: pass --yes
```

**A channel the department does not hold is refused**, and the refusal lists
what it does hold:

```
$ radiocli channels delete "TEST DEPT" "NO SUCH CHANNEL" --yes
error: no channel called "NO SUCH CHANNEL" in "TEST DEPT": it holds "TEST CH", "TEST CH 2", "TEST CH 3"
```

**There is no undo.** Nothing on the scanner keeps a copy and this tool cannot
put back what it removes. The department's channels are read back afterwards to
confirm it is gone.

**A name that is the start of another name is still told apart from it.**
Deleting `TEST CH` from a department that also holds `TEST CH 2` and
`TEST CH 3` removes only the first. The walk through the menus only treats a
row as a longer name when the scanner marked that row as one it had to cut
short to fit the screen.

**This stops the scanner scanning**, and returns it when finished.

## JSON output from `new`, `rename` and `delete`

The three verbs above print a line of text, and under `--output json` they print
an object instead. One shape covers all of them, and the same shape covers the
create, rename and delete verbs on every other level of the scanner's memory, so
a script driving edits does not have to learn a different object for each:

```json
{
  "action": "renamed",
  "kind": "channel",
  "name": "NEW NAME",
  "was": "OLD NAME"
}
```

| Field | Type | Description |
| ----- | ---- | ----------- |
| `action` | string | What happened: `created`, `renamed` or `deleted`. |
| `kind` | string | What it happened to, which is always `channel` here. |
| `name` | string | What the entry is called now, or was called when it was deleted. It is the scanner's own spelling, read back after the change. |
| `was` | string | The previous name, on a rename. Absent otherwise. |
| `in` | string | the department it is in, as you named it. |

Fields that do not apply are left out rather than written empty, so a consumer
can tell a create from a rename without comparing strings.

The text output is unchanged. It is what people already read, so the machine-
readable mode was added beside it rather than in place of it.

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: accepts 1 arg(s), received 0` | No department was named. | Give an index or a name, from [`departments`](departments.md). |
| `error: no department is called "<name>": the scanner has ...` | No department carries that name. | Use one of the names in the message, or an index. |
| `error: opening the department's menu: <detail>` | The scanner would not open it. | Check it is not held in a menu; run [`scan`](scan.md) and try again. |
| `error: looking for "Edit Channel" on the department's menu: <detail>` | That entry was not found. | The menu is not laid out as expected, which a firmware change could cause. Run [`screen`](screen.md) with the department's menu open to see what it holds. |
| `error: reading the channel list: <detail>` | The channel list could not be read off the screen. | Run with `--verbose` to see the raw exchange. |
| `error: no channel called "<name>" in "<department>": it holds ...` | That department holds no channel by that name. | Use one of the names in the message. Names are matched without regard to case. |
| `error: no frequency was given: write it in megahertz, as 155.475, or write a talkgroup as TGID:9051` | The address was blank. | Give a frequency, or a talkgroup with the `TGID:` prefix. Nothing was created. |
| `error: the scanner refused <address>, saying "<reason>": nothing was created` | The scanner will not take that value. `Bad TGID` is a talkgroup in a form the system does not use, and `Out of Band` is a frequency it cannot receive. | Check the number and try again. |
| `error: no talkgroup was given: write it as TGID:9051` | The address was the `TGID:` prefix with nothing after it. | Write the talkgroup after the prefix. Nothing was created. |
| `error: "<value>" is not a frequency: write it in megahertz, as 155.475, or write a talkgroup as TGID:9051` | The address is neither a number nor a talkgroup. | Write it in megahertz, or with the `TGID:` prefix. Nothing was created. |
| `error: "<value>" is not a frequency the scanner's screen would accept: write it in megahertz, as 155.475, or write a talkgroup as TGID:9051` | The frequency is a number, but carries a sign or an exponent, and the entry screen has keys for digits and a decimal point alone. | Write the same frequency in plain digits. Nothing was created. |
| `error: looking for "Edit Name" on the channel's menu: <detail>` | The rename screen was not found. Nothing was changed. | The menu is not laid out as expected, which a firmware change could cause. Run [`screen`](screen.md) with the channel's menu open to see what it holds. |
| `error: typing the new name: <detail>` | A character would not go in. Nothing was saved, and the old name stands. | Run [`scan`](scan.md) to leave the entry screen, then try again. |
| `error: accepts between 2 and 3 arg(s), received 1` | `priority` or `tone` was given a department and no channel. | Name the channel as well. |
| `error: invalid priority "<value>": want on or off` | The last argument to `priority` is neither. | Use `on` or `off`, or leave it out to see the setting. Nothing was changed. |
| `error: no channel is called "<name>": the scanner has ...` | `priority` or `tone` found no channel by that name in the department. | Use one of the names in the message. Nothing was changed. |
| `error: opening the channel's menu: <detail>` | The scanner would not open the menu `priority` and `tone` use. | Run [`scan`](scan.md) and try again. Nothing was changed. |
| `error: looking for "Set Priority" on the channel's menu: <detail>` | That entry was not found. | The menu is not laid out as expected, which a firmware change could cause. Run [`screen`](screen.md) with the channel's menu open to see what it holds. |
| `error: the scanner accepted the change but still reports the priority as "<value>"` | The change to a channel's priority did not take. | Try again, and run with `--verbose` to see the raw exchange if it keeps happening. |

| `error: invalid tone "<value>": want all, "CTCSS 100.0", "DCS 023", "NAC 293", "tone search" or "NAC search"` | The last argument to `tone` is not a tone. A bare number is refused, because it does not say which kind it is. | Write the kind in front of the value. Nothing was changed. |
| `error: invalid CTCSS tone "<value>": want hertz, such as "CTCSS 100.0"` | What follows `CTCSS` is not a number. | Use one of the tones listed under [`channels tone`](#channels-tone). Nothing was changed. |
| `error: the scanner has no CTCSS tone "<value>": want one of ...` | The scanner does not have that tone. | Use one of the tones in the message. Nothing was changed. |
| `error: the scanner has no DCS code "<value>": want one of ...` | The scanner does not have that code. | Use one of the codes in the message. Nothing was changed. |
| `error: invalid NAC "<value>": want up to three hexadecimal digits, such as "NAC 293"` | What follows `NAC` is not a code. | Use `0` to `FFF`. Nothing was changed. |
| `error: "<tone>" cannot be locked out: want a CTCSS or a DCS` | `--lock-out` was given with a tone the scanner has no lockout for. | Leave the flag off, or lock out a CTCSS or a DCS. Nothing was changed. |
| `error: --lock-out needs a tone to lock out, such as "CTCSS 100.0"` | `--lock-out` was given without a tone. | Add the tone. Nothing was changed. |
| `error: "<name>" is a talkgroup, and only a frequency has a tone` | `tone` was given a channel on a trunked system. | Use it on a conventional channel. Nothing was changed. |
| `The channel may have been left searching for a tone: run "radiocli channels tone" to see what it is set to` | Printed after another error. A change stopped partway, and the scanner saves `Tone Search` or `NAC Search` before the tone itself is chosen. | Run the same command again, or set the channel to `all`. |
| `error: the scanner accepted the change but still reports the tone as "<value>"` | The change to a channel's tone did not take. | Try again, and run with `--verbose` to see the raw exchange if it keeps happening. |

When something fails partway, the scanner is returned to scanning before the
error is reported, so a failed listing does not leave it parked in a menu.
Listing channels writes nothing: every screen it opens is read and left.

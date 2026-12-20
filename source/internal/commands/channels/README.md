# channels

## What this does?
This package is the `channels` command: it lists the channels inside one department, with what each one receives and the tone it is set to open on, and its `new`, `rename` and `delete` subcommands change that list. Its `priority` subcommand reports or sets whether one channel is a priority channel, and `tone` the tone it waits for. A channel is the smallest thing the scanner holds, so this is where a frequency or a talkgroup actually gets written down.

## Why we use it?
The scanner lists a department's channels in one exchange, with the frequency or talkgroup and the tone of each. There is no command at all for creating, renaming or deleting one. Those are done the way a person does it, by walking the scanner's own menus and reading its screen, which takes a few seconds.

Keeping this as its own command is what turns that walk into one line, with the safety a blind walk does not have. The protocol is tried first, since it is one exchange and it is the only one of the two that reports a tone or what a talkgroup channel holds, and the menu walk stays behind it as the fallback that keeps a firmware answering differently from taking the command with it. What a channel receives is one argument rather than two, because a frequency and a talkgroup are the same thing said two ways: the address of what the channel hears. Which one a department takes is decided by the system above it, so `new` reads the entry screen the scanner opened and refuses the wrong kind before typing anything, rather than letting a talkgroup of 9051 be created as 9051 MHz. Every write reads the scanner back afterwards, because the radio is the only authority on what it holds, and `delete` requires `--yes` since nothing here keeps a copy of what it removes.

`priority` lives here rather than in the listing because the protocol's channel lists do not carry the flag. Reading it means opening each channel's own menu and stopping the scan, so it is asked for one channel at a time. It opens that menu by the channel's index, and takes the answer from the priority screen's `Value`, which is also how a change is read back.

`tone` takes its answer from the channel list, so reporting costs no menu and does not stop the scan. Setting one goes through the channel's `Set Audio Type` menu, because the scanner has no command for it. The scanner saves a search as soon as `Analog Only` or `Digital Only` is chosen, before the tone itself, so a walk that fails part way has already changed the channel. That is why `types.go` holds the scanner's own lists of tones and codes: one it does not have is refused before the menu is opened.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	channels.New,
}
```

```bash
# List a department's channels, with what each one receives and its tone.
radiocli --device $SDS channels "FIRE RESCUE"

# The names only.
radiocli --device $SDS channels "FIRE RESCUE" --names

# Create a channel on a frequency, or on a talkgroup for a trunked system.
radiocli --device $SDS channels new "FIRE RESCUE" 153.980 DISPATCH
radiocli --device $SDS channels new "GREENDALE FIRE" TGID:9051 "FIRE DISPATCH"

# Correct a name without losing the frequency, then remove a channel.
radiocli --device $SDS channels rename "FIRE RESCUE" DISPATCH "FIRE DISPATCH"
radiocli --device $SDS channels delete "FIRE RESCUE" "FIRE DISPATCH" --yes

# See whether a channel is a priority channel, then make it one.
radiocli --device $SDS channels priority "FIRE RESCUE" DISPATCH
radiocli --device $SDS channels priority "FIRE RESCUE" DISPATCH on

# See the tone a channel waits for, then set one, lock one out, and clear it.
radiocli --device $SDS channels tone "FIRE RESCUE" DISPATCH
radiocli --device $SDS channels tone "FIRE RESCUE" DISPATCH "CTCSS 100.0"
radiocli --device $SDS channels tone "FIRE RESCUE" DISPATCH "DCS 023" --lock-out
radiocli --device $SDS channels tone "FIRE RESCUE" DISPATCH all

# The same listing for a script.
radiocli --device $SDS channels "FIRE RESCUE" -o json
```

```json
[
  { "name": "DISPATCH", "frequency": "153.980000MHz", "tone": "All" },
  { "name": "FIRE DISPATCH", "talkgroup": "9051" }
]
```

Creating, renaming and deleting a channel prints a line of text, and under `-o json` prints a `render.Mutation` instead: an object carrying `action`, `kind`, `name`, and `was` and `in` where they apply. The same shape covers those verbs at every level of the scanner's memory, so a script driving edits does not learn a different object for each. The text output is unchanged, because it is what people already read; the JSON mode was added beside it rather than in place of it.

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Trunked radio** - A system that shares a pool of frequencies and hands one out per transmission, which is why a channel there carries a talkgroup and has no frequency of its own
- **Menu walking** - Channels are listed and written by pressing entries matched by name on the display, since the protocol offers nothing that does it
- **Graceful degradation** - The protocol is tried first and the slower walk is the fallback, so a firmware that answers either way is still served
- **Read-after-write** - Every creation, rename and deletion is confirmed by reading the department back, because a menu press that looked like it worked is not evidence that anything changed
- **Destructive command confirmation** - Deleting has no undo and nothing keeps a copy, which is why `--yes` has to be passed for the command to act at all

# discover

## What this does?
This package is the `discover` command: it sweeps a range of frequencies with the scanner's own Conventional Discovery mode, and lists the ones that were in use, marking those already in a favorites list being scanned.

## Why we use it?
A scanner only plays what it has been programmed with, so the channels worth adding are the ones it never mentions. The radio can look for them itself, but only through its menus: a session has to be named, given a range, started, stopped, and its results read off another menu entirely.

Its defaults also spoil the answer. Left alone, a session skips frequencies the scanner already knows, records audio to the memory card, and stops for good on the first signal that never ends. This package changes all three before every sweep, and only the last is left to the user, as `--timeout`. It measures how long each frequency was busy for itself, because the scanner's own figure counts recorded audio. And since sessions and runs are stored on the scanner, and deleting one does not delete the other, it removes both afterwards, checking the name at the top of the screen before it deletes anything. A sweep kept on purpose can be resumed, and then nothing is deleted, because the sweep was there first.

When a radio database has been imported, each frequency is also looked up in it through the `hpdb` package. That is kept apart from the channels already being scanned, because one is a guess at who was heard and the other is what `--new` filters on. Anything missing for the lookup costs the names and never the sweep.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	discover.New,
}
```

```bash
# Sweep ten megahertz for five minutes.
radiocli --device $SDS discover 150-160

# Sweep for an hour and leave the session on the scanner.
radiocli --device $SDS discover 150-160 --for 1h --keep

# Carry that session on another day, showing only what is not programmed yet.
radiocli --device $SDS discover --resume "RC 1215-134210" --new

# See what is stored, and delete it once it is done with.
radiocli --device $SDS discover list
radiocli --device $SDS discover delete "RC 1215-134210" --yes

# The same answer for a script.
radiocli --device $SDS discover 150-160 -o json
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Cobra commands** - The command is a `*cobra.Command` built by `New`, which is how every command in this tool is wired into the tree
- **Conventional Discovery** - The scanner's mode for logging activity across a range, as opposed to searching one and stopping on each signal
- **Context cancellation** - Ctrl-C ends the sweep but not the tidying up, which runs on a context of its own made with `context.WithoutCancel`
- **CTCSS, DCS and NAC** - The tones and codes that tell apart users of one frequency, reported here because programming a channel usually needs them

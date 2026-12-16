# hunt

## What this does?
This package is the `hunt` command: it searches everything the scanner can receive, over and over for as long as it is given, and lists the frequencies something was heard on with a guess at how likely each is to be voice.

## Why we use it?
`discover` answers what is in use between two frequencies, so it needs to be told where to look. The question people have is what is being said around them, and nobody knows the range for that. This command has no range. It covers all of it, spending about half of its time on the bands mostly used for voice.

It drives the scanner's own Quick Search rather than its discovery mode, because discovery stays eleven seconds on a signal that never stops. Here a stop is left as soon as there is nothing more to learn, and a frequency that is already known, silent every time, or the scanner's own noise is passed by. One pass misses about half of what is on the air at random, so the only way to find more is to go round again. The measurements behind every number in `types.go` are in [finding-signals.md](../../../../research/finding-signals.md).

The scanner's receiver has died once while it went on answering every command and reporting a search in progress. A hunt of five hours would then report a quiet evening. So the package keeps a few signals known to be there, weather channels mostly, and goes back to them whenever nothing has been heard for two minutes.

A tone needs care. The scanner goes on reporting the last one it decoded for a moment after it has moved, so a tone only counts when it is read with the receiver open.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	hunt.New,
}
```

```bash
# Hunt for five minutes.
radiocli --device $SDS hunt

# Hunt all day, keeping the leads in a file that can be read as it goes.
radiocli --device $SDS hunt --for 24h --save leads.json

# Carry on from that file another day.
radiocli --device $SDS hunt --for 1h --save leads.json

# The same answer for a script.
radiocli --device $SDS hunt -o json
```

### Testing

The tests run a fake scanner on a clock of their own, so a hunt of two hours takes about a second.

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Cobra commands** - The command is a `*cobra.Command` built by `New`, which is how every command in this tool is wired into the tree
- **Quick Search** - The scanner's mode for searching upward from one frequency, stopping on each signal until it is sent on
- **Squelch** - The signal level that opens the receiver, which is how a hunt tells something from nothing without listening to it
- **Atomic file replacement** - The leads are written beside the file and renamed over it, so a hunt cut off in the middle cannot leave half a file
- **Context cancellation** - Ctrl-C ends the hunt but not the tidying up, which runs on a context of its own made with `context.WithoutCancel`

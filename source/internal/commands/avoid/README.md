# avoid

## What this does?
This package is the `avoid` command. It tells the scanner to skip a system, department, site or channel, stops it skipping one, and lists everything in the favorites lists that is being skipped.

## Why we use it?
One noisy channel can spoil a whole scan, and skipping it is a single key press on the radio. That key is also the reason to have a command. It acts on whatever the scanner happens to be on at that instant, and once it has been pressed the channel is gone from the scan with nothing on the screen to say so. Somebody who skipped a channel last month has no list to look at, only a radio that seems quieter than it was.

Keeping this in its own package makes the choice by name and makes it visible afterwards. An entry is looked up before it is touched, because the scanner answers OK to an index nothing is stored under, and read back afterwards, because that OK is the only reply it gives. Skipping lasts until the scanner restarts unless something more permanent is asked for, so the cheap mistake is the default one. And the bare command reads every list and shows what is being skipped, which the radio itself has no screen for.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	avoid.New,
}
```

```bash
# Skip one channel until the scanner restarts, then bring it back.
radiocli avoid channel "FIRE RESCUE" DISPATCH
radiocli avoid channel "FIRE RESCUE" DISPATCH --off

# Skip a whole department until it is undone, and see what is being skipped.
radiocli avoid department "FIRE RESCUE" --permanent
radiocli avoid
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Read after write** - The success message rests on the scanner's own list rather than on its reply to the change
- **Closures** - Each kind of entry supplies a lookup that also knows how to read itself again, so one worker serves all four
- **text/tabwriter** - Lines up the columns of the listing

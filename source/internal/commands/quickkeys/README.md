# quickkeys

## What this does?
This package is the `quick-keys` command. It lists the scanner's quick keys and what each one controls, switches them on and off, assigns them and takes them away, remembers named setups, and changes the startup keys and search keys. A Go package name cannot hold a hyphen, which is the only reason the folder is not called what the command is.

## Why we use it?
Quick keys are how an owner tells a scanner with a thousand channels in it to play only the fifty that matter today. They are also the hardest part of the radio to see. Assigning one is four menus deep, each level has its own hundred numbers, and no screen shows the whole arrangement. Putting it on one page, with one way to write a key at any level, is most of what this package is for.

The rest is here because the scanner does not complain. It answers OK to a switch it cannot make. It answers for a list it is not scanning as though the list were empty. And it lets a list give up its key while a system inside it is switched off, which leaves that system off for good with nothing able to reach it. So every command starts from one reading of everything, refuses what would quietly do nothing, switches on whatever clearing a key would strand, and reads the scanner again before it claims anything.

Switching is done over the protocol and assigning is done in the menus, because the protocol can do the one and not the other. A key is chosen by its row number rather than by turning the knob to it, since the list has a hundred and one rows.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	quickkeys.New,
}
```

```bash
# See every key, then listen to one system and nothing else that has a key.
radiocli quick-keys
radiocli quick-keys only 5.1

# Put a system on key 1 of its list, and take it off again.
radiocli quick-keys set system "PUBLIC SAFETY" 1
radiocli quick-keys clear system "PUBLIC SAFETY"

# Remember how everything is switched, and come back to it.
radiocli quick-keys save night
radiocli quick-keys load night
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

The tests run against a fake scanner in `radio_test.go` that keeps its own state and behaves as a real one was measured to. `everyFailure` runs a command once for each request it makes, with that request failing, so an error that is swallowed anywhere shows up.

## Further reading
- **Tree traversal** - The memory is lists holding systems holding departments, and most of the package is a walk over that shape
- **Read after write** - Every change is confirmed from the scanner's own answer rather than from its OK
- **Atomic file replacement** - Saved setups are written beside the real file and renamed over it, so an interrupted save loses nothing
- **text/tabwriter** - Lines up the columns of the listing

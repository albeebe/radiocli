# hold

## What this does?
This package is the `hold` command. It keeps the scanner on one channel, or scanning inside one department or system, steps from a held channel to the ones around it, and reports what is being held.

## Why we use it?
Listening to one thing is what a person does with a scanner as soon as something interesting comes up, and on the radio that means catching the channel as it goes by and pressing a key. Over the cable it should be one request, but the request has two traps in it. The hold is a toggle, so sending it for something already held lets go. And the scanner answers OK to an index nothing is stored under, then holds a different channel, so its reply says nothing about what happened.

Keeping this in its own package puts the care those need in one place. Names are looked up before anything is sent, so a typo changes nothing. Whatever was held before is released first, which turns a toggle into something that can be run twice. Then the scanner is asked what it is holding until it says the right thing, and a scanner that ended up elsewhere is put back to scanning rather than left there. The package also keeps apart two states that share a word: a held channel stops the scan, while a held system or department confines it, and the scanner calls the second one "Scan Mode" as if nothing had changed.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	hold.New,
}
```

```bash
# Stay on one channel, then move to the one after it.
radiocli hold channel "FIRE RESCUE" DISPATCH
radiocli hold next

# Scan one department only, then go back to everything.
radiocli hold department "FIRE RESCUE"
radiocli scan
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Toggles and idempotence** - Releasing first is what makes a toggle safe to send from a script that does not know the current state
- **Polling for confirmation** - The scanner reports where it was until it has moved, so the wait is a bounded loop of looks rather than one read
- **Conventional and trunked channels** - The scanner names a frequency and a talkgroup with different keywords, and steps from each with its own
- **Method expressions** - `(*device.Scanner).Next` is passed as a value, which is how two subcommands share one body

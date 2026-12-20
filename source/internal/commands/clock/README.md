# clock

## What this does?
This package is the `clock` command: it reports the date and time the scanner is keeping, its `set` and `sync` subcommands change them, and its `zone` subcommand reports and changes the time zone behind them. It also says whether the scanner's clock is still running and how far it has drifted from this computer.

## Why we use it?
The scanner keeps its own clock, and that clock is not decoration. It stamps recordings and it drifts, and a scanner left without power long enough loses it entirely and reports a date that means nothing. Nothing on the radio's own screen says the clock has stopped, so a wrong time looks exactly like a right one until something depends on it.

The subtlety this package exists to hold is that the time is worked out rather than only kept. With its GPS on, the scanner takes the time from the satellites and adds its time zone setting, plus an hour when its daylight saving flag is on. A time written to a scanner whose two settings come to the wrong offset is correct only until that next happens. `sync` therefore sets the time zone, the flag and the time together, and the bare command warns when the flag is not what this computer would apply, even while the digits still agree. The time zone is only in the scanner's menus, so reading it stops the scan, which is why it has a subcommand of its own instead of a line in the bare reading. `set` changes the time alone and carries the flag over. Every write is read back rather than assumed, and splitting the reads from the writes into separate verbs means no reading of the clock can turn into a write by accident.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	clock.New,
}
```

```bash
# What the scanner is keeping, and how far it has drifted.
radiocli --device $SDS clock

# Set it from this computer, which is the usual repair.
radiocli --device $SDS clock sync

# Give it a date and time of your own, or just one half of one.
radiocli --device $SDS clock set "2026-08-02 14:30:00"
radiocli --device $SDS clock set 2026-08-02
radiocli --device $SDS clock set 14:30

# The time zone it is set to, and the offset that comes to.
radiocli --device $SDS clock zone

# Choose a time zone by hand.
radiocli --device $SDS clock zone set UTC-5
```

```json
{
  "date": "2026-08-02",
  "time": "14:30:00",
  "daylightSaving": false,
  "valid": true
}
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Cobra subcommands** - Reading and writing are separate verbs on one command, which is what keeps a query from turning into a change
- **Wall clock time versus an instant** - The scanner holds digits rather than a moment, so values are parsed and formatted in the local zone rather than converted
- **Daylight saving offsets** - The flag is added to the scanner's time zone rather than describing the time already set, so the two are only ever right or wrong together
- **Read-after-write verification** - The clock is read back rather than echoed, so a value the scanner quietly declined is not reported as a success
- **Partial input and defaulting** - A date alone or a time alone is completed from the scanner's own reading, so changing one half never disturbs the other

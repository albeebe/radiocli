# identify

## What this does?
This package is the `identify` command: it lists who is likely to be using a frequency, from the imported radio database.

## Why we use it?
`discover` and `hunt` find frequencies in use, and a frequency on its own means little. The database has the names, and hundreds of them for a common frequency, so the answer is a ranked list that says how good each match is.

The scanner is only asked for its position, and only when `--position` is not given. Having no scanner is not a failure, because a list without distances is still worth having. A missing database is checked for first, so that somebody without one is told how to get it whether or not a scanner is attached. The ranking itself is in `hpdb`, where `discover` shares it.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	identify.New,
}
```

```bash
# Who uses this, near where the scanner is set to?
radiocli identify 155.295

# Narrow it down with the tone, with no scanner attached.
radiocli identify 155.295 --tone "CTCSS 192.8Hz" --position 38.433056,-79.839722

# The same answer for a script.
radiocli identify 155.295 -o json
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Frequency reuse** - Why one frequency has hundreds of users, and why a position is needed
- **CTCSS, DCS and NAC** - The tones and codes that tell them apart
- **Cobra commands** - The command is a `*cobra.Command` built by `New`, like every other in the tool

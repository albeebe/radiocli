# database

## What this does?
This package is the `database` command: it copies the radio database off the scanner's memory card, and reports what was copied and how old it is.

## Why we use it?
Other commands want the database while they are talking to the scanner, which is the one time the card cannot be read. The data is RadioReference's, so it cannot be shipped with the tool. A copy the user makes is what is left.

Both ages are reported because they differ. A copy made today from a scanner nobody has updated is still old data. The copying and checking live in `hpdb`, and finding the card in `card`, so this package is only the command line over them.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	database.New,
}
```

```bash
# Copy the database from a mounted card.
radiocli database import

# Copy it from a backup instead.
radiocli database import --from ~/sds150-backup

# See what was copied and how old it is.
radiocli database
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **USB mass storage mode** - Why the card and the serial port are never available together
- **Sentinel** - Uniden's software, which is what updates the database on the card
- **Cobra commands** - The command is a `*cobra.Command` built by `New`, like every other in the tool

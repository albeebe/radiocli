# card

## What this does?
Finds a scanner's memory card on this computer, by the folder the scanner keeps on it, and reads which radio wrote it.

## Why we use it?
Two commands read the card, `backup` and `database import`, and commands do not import each other. The card is formatted without a name, so it can only be recognized by what is on it, and that knowledge belongs in one place. The same goes for `ErrNoCard`, which carries the steps for starting the scanner in mass storage mode.

## How we use it?
```go
found, err := card.Find()      // look where this platform mounts cards
found, err := card.Open(path)  // or be told where it is
fmt.Println(found.Describe(), found.Dir())
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **USB mass storage mode** - The card is only reachable when the scanner starts in it, and the serial port is gone while it lasts
- **Mount points** - Where each operating system puts a card, which is why Windows needs a path

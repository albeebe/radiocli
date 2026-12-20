# hpdb

## What this does?
Keeps a copy of the scanner's radio database on this computer, finds who uses a frequency, and ranks them by how likely each is to be the one that was heard.

## Why we use it?
The scanner holds the answer to "who is this?" and cannot be asked: its card is out of reach while it takes commands, and listing the full database over the cable locks it up. So the database is copied once and read from the copy. An import is built in a folder beside the old copy and checked before it replaces it, because an interrupted backup looks like a database with some states missing.

A frequency is reused all over the country, so finding the entries is the easy half. `Rank` puts nearby entries first, then the same tone, then the closest, and grades each one. The listed radius is never a cutoff, since the right answer is sometimes just outside it. Tones are written one way by the database and another by the scanner, so both become a `Tone` before they are compared.

There is no index. Reading all 55 MB takes a fraction of a second.

## How we use it?
```go
dir, err := hpdb.Dir(app.Config)
database, err := hpdb.Open(dir) // hpdb.ErrNone says how to import one
entries, err := database.Find(ctx, frequency)
tone, err := hpdb.ParseTone("NAC 237h")
matches := database.Rank(entries[frequency], tone, &hpdb.Position{Latitude: 38.433056, Longitude: -79.839722})
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **RadioReference** - Where the data comes from, and why it is copied from the card rather than shipped with the tool
- **Haversine formula** - How the distance between two positions is measured
- **CTCSS, DCS and NAC** - The tones and codes that tell users of one frequency apart
- **Atomic replacement** - Building beside the old copy and renaming, so a failure leaves it usable

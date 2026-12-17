# power

## What this does?
This package is the `power` command. It holds one subcommand, `power off`, which turns the scanner off from the computer it is plugged into.

## Why we use it?
A scanner that runs on a schedule needs to be able to stop. A script that records for an hour, or an agent that has finished a job, can otherwise only leave the radio running until somebody walks past it. The request itself is three letters and takes no arguments, which is the problem: it is the one thing this tool can do that it cannot undo, because a scanner that is off does not answer, and turning it on takes a press of its own button.

Keeping this in its own package gives that one-way step a gate of its own. It refuses to act without `--yes`, the way a delete does, and it says in advance what the cost is. It also knows that silence is an ordinary answer here. A scanner on its way down may not get as far as replying, so a missing reply is reported as a missing reply, while a refusal or a lost port is still an error.

## How we use it?
```go
// main.go lists every command the tool exposes; adding one means importing its
// package and adding its constructor to this slice.
var commands = []func(*appcontext.App) *cobra.Command{
	power.New,
}
```

```bash
# Switch the scanner off an hour from now.
sleep 3600 && radiocli power off --yes
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Confirmation flags** - `--yes` works in a script, where a question waiting for an answer would hang
- **context.DeadlineExceeded** - How a reply that never came is told apart from one that said no
- **Irreversible operations** - Why a command is gated by what it costs to undo rather than by how much data it touches

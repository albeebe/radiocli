# terminal

## What this does?
Says whether a person typed the current command at a terminal and is there to answer a question, asks it, and says how wide that terminal is.

## Why we use it?
The tool is driven by scripts and AI agents as much as by people, and a question printed in front of either one stops it dead. The usual check, whether the streams are a terminal, is not enough: a script started from a terminal hands that terminal to everything it runs, so a command in the middle of it passes every such check. This package looks at job control instead. An interactive shell gives each typed command a process group of its own and puts that group in the foreground, while a script's commands stay in the script's group. That one difference separates a person from a script on the same screen.

The answer is always no on Windows, which has nothing equivalent. Asking nobody is the safe mistake.

## How we use it?
```go
if terminal.Typed(app.Stdin, app.Stdout, app.Stderr) {
	// Somebody is there. It is safe to ask them something, for as long as it takes.
	answer, err := terminal.Ask(ctx, app.Stdin, app.Stderr, "Which one? ", 0)
}

// 0 when the stream is not a terminal, which is the cue to draw nothing.
columns := terminal.Width(app.Stderr)
```

### Testing

```bash
# Run tests with coverage report
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

# Verify 100% coverage (fails if any package is below 100%)
go test -cover ./... | grep -v "100.0%"
```

## Further reading
- **Job control** - How a shell groups processes and hands the terminal to one group at a time, which is what this reads
- **Controlling terminals** - Why asking a terminal for its foreground group fails for a file, and for `/dev/null`, which a check for a character device lets through

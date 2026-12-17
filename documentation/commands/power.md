# power

Turns your scanner off from the computer it is plugged into. Run it at the end
of a script, or when the scanner is out of reach.

## Overview

`power` holds one subcommand, `power off`, and prints its help when run on its
own. `power off` sends the scanner its own power off request, the same as
switching it off by hand. Nothing stored on the scanner changes. What you lose is
access: a scanner that is off does not answer, so no command in this tool can
turn it back on, and that takes a press of the power button on the scanner. For
that reason the command does nothing unless you pass `--yes`. It needs a scanner,
which is the only one attached unless `--device` names another, and it writes
nothing to the config file.

## Usage

```
radiocli power [flags]
radiocli power off --yes [flags]
```

## Parameters

| Parameter | Required | Default | Description |
| --------- | -------- | ------- | ----------- |
| `--yes` | Yes | `false` | Confirms that the scanner should be turned off. For `off` only. |

### `--yes`

Without it the command refuses before it opens the scanner. There is no prompt,
so a script that leaves it out fails rather than waiting for an answer.

**Turning the scanner off cannot be undone from the computer.** Somebody has to
press its power button.

```
radiocli power off --yes
```

### Global flags that change this command

- `--device` names the scanner to use. Get the value from the `port` column of
  [`devices`](devices.md). Only needed when more than one scanner is attached.
- `--output` selects whether the outcome is a note or a JSON object.

`--pace` has no effect here. This command presses no keys.

## Examples

Leaving out the confirmation, which changes nothing:

```
$ radiocli power off
error: turning the scanner off ends this tool's access to it until somebody presses its power button: pass --yes
```

Switching off an hour from now, on macOS or Linux:

```
sleep 3600 && radiocli power off --yes
```

Switching off one of several scanners:

```
radiocli power off --yes --device /dev/cu.usbmodem00000000000011
```

## Output

Under `--output text`, nothing goes to stdout. The outcome is a note on stderr:

| Note | Meaning |
| ---- | ------- |
| `The scanner is turning off. Press its power button to turn it on again.` | The scanner accepted the request. |
| `The scanner was told to turn off and did not answer. Check its screen.` | The request was sent and no reply came before the wait ran out. The exit status is `0`. |

Under `--output json`, stdout holds one object:

| Field | Type | Description |
| ----- | ---- | ----------- |
| `acknowledged` | boolean | `true` when the scanner answered, `false` when the request was sent and nothing came back. |

## Errors

Every failure exits with status `1` and prints to stderr. Errors that any
command can produce are listed in [global flags](../global_flags.md).

| Message | Meaning | Fix |
| ------- | ------- | --- |
| `error: turning the scanner off ends this tool's access to it until somebody presses its power button: pass --yes` | `--yes` was not given. The scanner was not touched. | Pass `--yes`. |
| `error: no scanner named, and more than one is attached: name one with --device` followed by the list | `--device` was not given and there was no telling which scanner was meant. | Pass `--device` with one of the ports listed. |
| `error: turning the scanner off: <detail>` | The scanner refused, or its port went away before the request was answered. | Check its screen. If it is still on, run the command again with `--verbose` to see the raw exchange. |

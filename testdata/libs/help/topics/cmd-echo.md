---
title: /echo
topics: /echo, /_echo
section: Commands
order: 100
---
# /echo

Shows a line of text on your screen. Nothing is sent to the game, and the line is not matched against your triggers. It is how scripts
talk to you.

## Usage

```
/echo [-aattrs] [-p] [-e] [-wworld] text
/_echo text
```

## Options

| Option | Meaning |
|---|---|
| `-aattrs` | show the line with display attributes: `-aB` bold, `-au` underline, `-aCred` red, `-aBCyellow` bold yellow |
| `-p` | read `@{...}` attribute codes inside the text, so parts of the line can have their own look |
| `-e` | show the line as an error message |
| `-wworld` | show the line in that world's output instead of the current window; `-w` alone means the current world |
| `-A`, `-r`, `-o` | accepted for compatibility; the line is shown normally |
| `--` | end of options: use it when the text itself starts with `-` |

## Examples

```
/echo Your shield glows.
/echo -aBCred Danger!
/echo -p You feel @{Cgreen}much better@{n} now.
/echo -- -5 hit points
```

```
Your shield glows.
Danger!
You feel much better now.
-5 hit points
```

(On screen, "Danger!" is bold red and "much better" green.)

In a macro, `%` references and `$[...]` are filled in first:

```
/def hpline = /echo HP: %1 of %2 ($[{1} * 100 / {2}]%%)
/hpline 30 120
```

```
HP: 30 of 120 (25%)
```

## Details

* **Substitution.** Typed at the prompt with `%sub` off (the default), `/echo %hp` prints `%hp` as it is. Inside a macro, in `/eval`, or
  with `/sub full`, the text is substituted first. `%%` gives a single `%`. See [[Substitution]].
* Leading and trailing blanks of the text are dropped. To keep them, use the function: `/test echo("  padded  ")`.
* `@{...}` codes with `-p`: `@{B}` bold, `@{u}` underline, `@{Cred}` a colour, `@{n}` back to normal. See
  [[Display attributes and colours]].
* `-w` with a world that does not exist prints `% echo: No world name`.
* An unknown option prints the list of valid ones.
* `/echo` returns 1.
* `/_echo text` takes no options and prints the text exactly; it is slightly faster, for triggers that run on every line.
* To make your own triggers react to a line, use `/trigger`; to send a line to the game, use `/send`.

## Compatibility

TinyFugue-compatible. In TinyFugue `-A` sends the line to the alert area and `-r` prints it raw; WaypointMU shows both as ordinary
lines.

## See also

[[/send]], [[/trigger]], [[/substitute]], [[Display attributes and colours]], [[Substitution]], [[Matching and evaluation functions]]

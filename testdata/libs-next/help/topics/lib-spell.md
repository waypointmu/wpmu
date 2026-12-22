---
title: Spell checking
topics: spell, spelling, spell.tf, /spell_line
section: Library
order: 120
---
# Spell checking

`spell.tf` checks the spelling of the line you are typing with the Unix `spell` program, and binds a key to do it. Load it with:

```
/require spell.tf
```

## Usage

```
/spell_line
Esc s          (the key spell.tf binds to /spell_line)
```

## Example

With `say teh qwick fox` on the input line, press Esc then `s`:

```
MISSPELLINGS: teh qwick
```

When every word is known you see `No misspellings found.`

## Details

* `/spell_line` checks the newest line of your input history, which while you type is the line you are typing (see [[History]]).
  Run from the key, it checks the input line and leaves it as it is, so you can fix it before pressing Enter.
* It passes the line to the `spell` program through the shell and shows the words `spell` reports. You need a `spell` command
  installed (many systems no longer have one; a small script that runs `aspell list` or `hunspell -l` under the name `spell` works).
  Without it you see the shell's error, for example `MISSPELLINGS: sh: spell: command not found`.
* It returns 1 when no misspellings were found and 0 otherwise, so a script can test it.
* It runs a shell program, so it works only where shell commands are available: in wpmu, not in the WaypointMU Client.
* To use another key, bind it yourself, for example `/bind ^[S = /spell_line` (see [[/bind and /unbind]]).

## Compatibility

TinyFugue-compatible: this is TinyFugue's library file, unchanged.

## See also

[[Key bindings in scripts]], [[/quote]], [[/sh and /sys]], [[The TinyFugue library]]

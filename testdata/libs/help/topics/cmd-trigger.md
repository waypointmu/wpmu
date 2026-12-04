---
title: /trigger
topics: /trigger
section: Commands
order: 100
---
# /trigger

Runs your triggers on a line of text as if it had just arrived from the game. It is the easiest way to test a trigger without waiting for
the game to send the right line, and with `-h` it fires a hook the same way.

## Usage

```
/trigger [-n | -l] [-g] [-w[world]] [-hEVENT] text
```

## Options

| Option | Meaning |
|---|---|
| `-n` | do not run anything: list the numbers and names of the macros that would match |
| `-l` | like `-n`, but list the macros' full definitions |
| `-g` | consider only global macros (those without `-w`) |
| `-w[world]` | consider only macros for that world; `-w` alone means the current world |
| `-hEVENT` | fire hooks on `EVENT` instead of triggers; `text` is the event's arguments |

Without `-g` or `-w`, both global macros and those of the current world are considered, as for a real line.

## Examples

```
/def -t'* tells you: *' tell = /echo tell from %1: %{-3}
/trigger Bob tells you: are you there?
```

```
tell from Bob: are you there?
```

See which macro would win, without running anything:

```
/def -p1 -t'You are hungry*' eat1 = eat bread
/def -p3 -t'You are hungry*' eat3 = eat cake
/trigger -n You are hungry.
```

```
% One of the following macros would be applied:
%            3 eat3
% The following matching macros would not be applied:
%            1 eat1
% Text would have triggered 1 macro.
```

Fire a hook. For `LOGIN` the argument is the world's name:

```
/def -h'LOGIN' greetlogin = /echo logged in to %1
/trigger -hLOGIN Arcadia
```

```
logged in to Arcadia
```

## Details

* The return value is the number of macros that ran, not counting quiet (`-q`) ones. A script can use it to ask "did anything handle
  this line?".
* Priority, fall-through, chance (`-c`), conditions (`-E`) and shot counts (`-n`) all apply exactly as for a line from the game; a
  trigger with shots left uses one up.
* Gags and hilites have nothing to act on: the text is not displayed. Use the line's real arrival, or `/echo`, to see how it looks.
* Text you `/echo` is never matched against triggers; `/trigger` is the way to feed text to them.
* When `%borg` is off, triggers are disabled and `/trigger` does nothing and returns 0.
* An unknown event name with `-h` prints `% TRIGGER -h: invalid hook event "NAME"`.

## Compatibility

TinyFugue-compatible.

## See also

[[Triggers]], [[Hooks]], [[/def]], [[Priority and fall-through]], [[Debugging scripts]]

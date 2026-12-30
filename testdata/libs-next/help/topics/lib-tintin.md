---
title: TinTin-style commands
topics: tintin, tintin.tf, /action, /unaction, /session, /snoop, /showme, /math
section: Library
order: 80
---
# TinTin-style commands

`tintin.tf` gives the commands of the TinTin client their familiar names, each one a thin wrapper around the matching command here.
It helps if your fingers remember TinTin; the arguments are still written the TinyFugue way (no braces). Load it with:

```
/require tintin.tf
```

Loading it also loads [[Tick timers]], [[Aliases]] and both files of [[Mapping and speedwalking]], and prints
`% ... DEF: Redefined macro split` because it replaces the word command `/split` with its own (see below).

## The commands

| Command | Does | Same as |
|---|---|---|
| `/action pattern = commands` | a trigger | `/trig` |
| `/unaction pattern` | remove that trigger | `/untrig` |
| `/highlight pattern` | highlight matching lines | `/hilite` |
| `/unhighlight pattern` | remove a highlight | `/nohilite` |
| `/ungag pattern` | remove a gag | `/nogag` |
| `/antisubstitute pattern` | protect matching lines from all other triggers | a do-nothing trigger at the highest priority |
| `/variable name=value` | set a variable | `/set` |
| `/unvariable name` | remove it | `/unset` |
| `/math name expression` | set a variable to the value of an expression | `/test name := expression` |
| `/showme text` | show text on your screen | `/echo` |
| `/nop anything` | nothing (a comment) | |
| `/bell` | ring the bell | `/beep` |
| `/all text` | send text to every connected world | `/send -W` |
| `/session name host port` | define a world, connect, and make `/name` | `/addworld`, `/world` |
| `/snoop world` | show a background world's lines, or stop | a trigger and hook on that world |
| `/zap [world]` | disconnect | `/dc` |
| `/ignore` | turn triggers off, or on again | `/toggle borg` |
| `/verbatim` | turn substitution of typed lines on, or off | `/toggle sub` |
| `/history [n]` | show your last n typed lines (15) | `/recall -i` |
| `/read file` | load a script file | `/load` |
| `/write file` | save your macros | `/save` |
| `/system command` | run a shell command | `/sh` |
| `/split [n]` | visual mode with an n-line input area (3) | `/isize`, `/visual on` |
| `/unsplit` | leave visual mode | `/visual off` |
| `/end` | leave the client | `/quit` |
| `/wizlist` | show the copyright page | `/help author` |
| `#n command` | run a command n times | `/repeat -S` |

`/boss`, `/char`, `/message` and `/presub` exist only to print a note saying they are not supported or what to use instead.

## Examples

```
/variable hp=100
/math hp hp - 25
/showme %hp
75
/action You are hungry = eat bread
% 806: /def -p0 -mglob -t'You are hungry' = eat bread
#3 /echo again
again
again
again
```

`/session` defines the world and a command with its name. Afterwards `/mymud text` sends text to that world and `/mymud` alone
brings it to the foreground:

```
/session mymud mud.example.com 4000
/mymud say hello
```

`/snoop mymud` shows each line `mymud` sends while it is in the background, prefixed with its name (`mymud: ...`), instead of the
usual "activity" notice; `/snoop mymud` again turns it off.

## Details

* Typing `#3 kill rat` sends `kill rat` three times. The count must be followed by a space.
* `/split` replaces the built-in `/split` (which splits words; see [[/split]]) for as long as `tintin.tf` is loaded, so scripts
  that use the word `/split` stop working after you load this file.
* `/ignore` prints the new value of `borg` (`off` means triggers are off). `/verbatim` turns `sub` on or off, which controls
  whether `%` substitution happens in lines you type.
* `/split`, `/unsplit` and `/system` only do something in wpmu. The WaypointMU Client has no visual mode (its window always has a
  separate input line) and no shell commands.
* `/history` shows lines you typed, numbered; see [[History]].

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name.

## See also

[[/trig and its shortcuts]], [[/hilite and /nohilite]], [[Aliases]], [[Mapping and speedwalking]], [[Tick timers]],
[[The script library]]

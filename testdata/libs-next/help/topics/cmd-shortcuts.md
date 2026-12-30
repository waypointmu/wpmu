---
title: Setting shortcuts
topics: /bamf, /borg, /background, /cleardone, /clearfull, /insert, /isize, /login, /lp, /lpquote, /more, /nolog, /nologin, /quiet, /noquiet, /nowrap, /quitdone, /redef, /sockmload, /sub, /wrap, /wrapspace, /kecho, /mecho, /qecho, /visual, /gpri, /hpri, /shpause, setting shortcuts, flag commands
section: Commands
order: 100
---
# Setting shortcuts

One-word commands that set a special variable: `/borg off` is the same as `/set borg off`, `/wrap 70` sets the wrap width. They exist
so that old habits and old scripts keep working. Some are built into the language and some come from the standard library, but they
all behave the same way.

## Usage

```
/name value
```

`/name on` or `/name off` (or `1` and `0`) for an on/off setting, a number for a numeric one. The value is checked as `/set` checks it,
so `/sub bogus` prints `% sub: Invalid sub value "bogus".  Valid values are: off (0), on (1), full (2)` and changes nothing. Give a
value: `/redef` alone is an error, because it tries to set the variable to nothing. To see a setting, use `/set name` or `%name`.

## The commands

These change how the language or both clients behave:

| Command | Sets | What it controls |
|---|---|---|
| `/borg on\|off` | `borg` | whether triggers run at all (default on) |
| `/sub off\|on\|full` | `sub` | substitution on lines you type: `off` (the default) leaves `%`, `$[...]` and `%;` alone; `on` and `full` expand them as in a macro body |
| `/redef on\|off` | `redef` | whether `/def` may replace an existing macro (default on) |
| `/gpri n` | `gpri` | the priority `/gag` gives its triggers (default 0) |
| `/hpri n` | `hpri` | the priority `/hilite` and `/partial` give their triggers (default 0) |
| `/login on\|off` | `login` | automatic login with the world's character and password when you connect (default on); `/nologin` is `/login off` |
| `/insert on\|off` | `insert` | typing inserts (on, the default) or overwrites |
| `/kecho on\|off\|text` | `kecho`, `kprefix` | echo the lines you type into the output; any other text becomes the prefix shown before them and turns echoing on |
| `/mecho off\|on\|all\|text` | `mecho`, `mprefix` | echo the commands macros run (`on`), including those of invisible macros (`all`); other text becomes the prefix |
| `/nolog` | | the same as `/log off`; see [[/log]] |

These shape the screen. wpmu obeys them. The WaypointMU Client lays out its own window: it follows `wrap`, `wrapsize`, `wrapspace` and
`more` (`/more on` pauses at each screenful until you page on), and ignores `visual` and `isize`:

| Command | Sets | What it controls |
|---|---|---|
| `/visual on\|off` | `visual` | the split screen with a separate input area (on in wpmu) |
| `/isize n` | `isize` | the height of the input area in lines (default 3, at least 1) |
| `/more on\|off` | `more` | pause output at each screenful (default off); turning it on reminds you that Tab scrolls |
| `/wrap on\|off\|n` | `wrap`, `wrapsize` | wrap long lines; a number sets the width and turns wrapping on; `/nowrap` is `/wrap off`. The width is also what the game is told (NAWS): [[The width the game is told (NAWS)]] |
| `/wrapspace n` | `wrapspace` | how far continuation lines of a wrapped line are indented (default 4) |

These are TinyFugue settings that WaypointMU keeps for scripts that read or set them. Neither client changes its behaviour for them:

| Command | Sets | In TinyFugue |
|---|---|---|
| `/quiet on\|off` | `quiet` | hide the game's login screen; in WaypointMU use `/connect -q` for that; `/noquiet` is `/quiet off` |
| `/lp on\|off` | `lp` | treat unterminated lines as prompts for LP and Diku games |
| `/lpquote on\|off` | `lpquote` | make `/quote` wait for a prompt |
| `/background on\|off` | `background` | process text from worlds in the background |
| `/bamf off\|on\|old` | `bamf` | follow "portals" to other games |
| `/cleardone on\|off` | `cleardone` | clear the input area after sending |
| `/clearfull on\|off` | `clearfull` | clear the input area when it fills |
| `/quitdone on\|off` | `quitdone` | quit when the last connection closes |
| `/shpause on\|off` | `shpause` | wait for a key after a shell command |
| `/sockmload on\|off` | `sockmload` | load a world's macro file when you switch to it |
| `/qecho on\|off\|text` | `qecho`, `qprefix` | echo the lines `/quote` sends |

## Examples

```
/borg off
/sub full
/gpri 3
/wrap 70
/kecho >>
/def show = /echo borg=%borg sub=%sub gpri=%gpri wrap=%wrap \
  wrapsize=%wrapsize kecho=%kecho kprefix=%kprefix
/show
```

```
% kprefix=>>
borg=off sub=full gpri=3 wrap=on wrapsize=70 kecho=on kprefix=>>
```

## Details

* In TinyFugue, `/sub on` only splits typed lines at `%;`; in WaypointMU it does full substitution, like `/sub full`.
* The prefix forms of `/kecho`, `/mecho` and `/qecho` show the new prefix as `% kprefix=...`.
* `/reply` is an older name for `/borg`; see [[/reply and /retry]].
* `/ptime` sets the delay between lines of `/quote` and `/repeat`; see [[/time and /runtime]] and [[Timers and processes]].
* Each returns what `/set` returns: 1 when the value was set.

## Compatibility

TinyFugue-compatible as commands. As noted above, some of the settings they change are kept but not acted on.

## See also

[[/set and /unset]], [[Special variables]], [[/toggle]], [[Screen, paging and scrolling]], [[Substitution]], [[/gag and /nogag]],
[[/hilite and /nohilite]]

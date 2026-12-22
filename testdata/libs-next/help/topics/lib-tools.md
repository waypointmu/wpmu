---
title: Editing tools
topics: tools, tools.tf, /reedit, /edmac, /edvar, /edworld, /name, /getline, /xtitle, xterm, util, utils, utilities, /shl
section: Library
order: 90
---
# Editing tools

`tools.tf` collects a few handy commands, most of them for changing something you already defined: they put its definition on the
input line, where you edit it and press Enter to apply the change. Load it with:

```
/require tools.tf
```

## Usage

```
/edmac name         put a macro's /def on the input line
/reedit name        the same as /edmac
/edvar name         put a variable's /set on the input line
/edworld [name]     put a world's definition on the input line
/getline n          put input history line n on the input line
/name [newname]     change your character's name on the game
/xtitle text        set the terminal window's title
/shl command        run a shell command
```

## Examples

```
/def greet = :waves hello%;say hi
/edmac greet
```

The input line now holds `/def greet = :waves hello%;say hi`. Change it and press Enter, and the macro is redefined. (The client
notes `% DEF: Redefined macro greet`.)

```
/set myvar=42
/edvar myvar
```

puts `/set myvar=42` on the input line. For a world, the definition comes as a call to the `addworld()` function, with every
setting:

```
/addworld -Ttiny.mush mymud me secret mud.example.com 4000
/edworld mymud
```

leaves this on the input line:

```
/test addworld("mymud", "tiny.mush", "mud.example.com", "4000",
"me", "secret")
```

(shown here on two lines; it is one line).

## Details

* `/edworld` with no name uses the world in the foreground. All three replace whatever you had typed on the input line.
* `/edmac` copies the macro with all its options (`-t`, `-p` and so on), so editing a trigger keeps them.
* `/getline n` takes line `n` of your input history (the numbers `/recall -i` shows); see [[History]].
* `/name` sends the game's `@name` command for the current world: `@name me=newname` on TinyMUSH-type worlds, and
  `@name me=newname password` (with the world's saved password) on other TinyMUD-type worlds. With no name it uses the world's
  saved character name. For a world type it does not know, it says so and assumes a TinyMUD-like server.
* `/xtitle` writes the escape sequence that xterm-compatible terminals use for the window title. It is for wpmu in a terminal; it
  has no use in the WaypointMU Client.
* `/shl` is another name for `/sys`; it works only where shell commands are available (in wpmu, not in the WaypointMU Client).

## Compatibility

TinyFugue-compatible: this is TinyFugue's library file, unchanged.

## See also

[[/input and /grab]], [[/edit]], [[/addworld]], [[History]], [[The TinyFugue library]]

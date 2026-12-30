---
title: Aliases
topics: alias.tf, /alias, /unalias, /purgealias, aliases
section: Library
order: 30
---
# Aliases

An alias is a command you type without a slash. `alias.tf` lets you define them: when a line you send to the game starts with the
alias name, the alias runs instead and the line is not sent. Players coming from other clients often find this more familiar than a
slash macro. Load it with:

```
/require alias.tf
```

## Usage

```
/alias name commands
/alias [name-pattern]
/unalias name
/purgealias
```

## Examples

Define two aliases (in your startup file, or typed):

```
/alias hi /echo Hello, %1!
/alias wave :waves.
```

Now typing `hi Bob` runs the first one:

```
hi Bob
Hello, Bob!
```

List them, all or by a glob pattern:

```
/alias
/alias hi /echo Hello, %1!
/alias wave :waves.
/alias h*
/alias hi /echo Hello, %1!
```

Remove one, or all of them:

```
/unalias hi
/unalias hi
% unalias: "hi": no such alias
/purgealias
```

## Details

* In the body, `%1`, `%2` and so on are the words that followed the alias name, `%*` is all of them, exactly as in a macro (see
  [[Substitution]]). The body can be several commands joined with `%;`. Text that does not start with a slash is sent to the game.
* An alias only reacts to lines going to the game: text you type, and text sent with `/send -h`. It does not react to a slash
  command, so `/hi` is not the alias.
* The name is matched as the first word of the line, ignoring case.
* `/alias name commands` replaces an alias of the same name.
* Aliases are macros underneath (a `SEND` hook, see [[Hooks]]). They are invisible to `/list` unless you ask for invisible macros,
  and `/save` does not write them: keep your `/alias` lines in your startup file.
* If you set the variable `alias` to `old` before loading the file, the arguments are numbered the way very old versions did it: `%1`
  is the alias name and `%2` the first word after it. The file prints a note when it sees that setting.

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name.

## See also

[[Macros]], [[/def]], [[Hooks]], [[TinTin-style commands]], [[The script library]]

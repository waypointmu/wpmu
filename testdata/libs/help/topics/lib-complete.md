---
title: Word completion
topics: complete.tf, completion, /complete
section: Library
order: 130
---
# Word completion

`complete.tf` finishes the word you are typing. Type the start of a name, press a completion key, and the rest is filled in; when
several words fit, the client beeps, fills in the part they share, and on a second press lists them. Load it with:

```
/require complete.tf
```

## The keys

| Keys | Completes from |
|---|---|
| Esc Tab | whatever fits where you are typing (see below) |
| Esc `;` | your own list, the variable `completion_list` |
| Esc `i` | the lines in your input history |
| Esc `/` | file names |
| Esc `@` | host names (from `/etc/hosts`) |
| Esc `%` | variable names |
| Esc `$` | macro names |
| Esc Ctrl-W | world names |

"Esc Tab" means press Esc, then Tab (on most keyboards Alt-Tab or Meta-Tab does the same in a terminal, though your desktop may
take Alt-Tab for itself).

## Examples

```
/set completion_list=Gandalf Galadriel Frodo
```

Now typing `tell Fro` and pressing Esc `;` makes the line `tell Frodo ` (with a space after it, ready for the next word). Typing
`tell Ga` and pressing Esc `;` beeps and leaves `tell Ga`, because two names fit; press it again and they are listed:

```
Gandalf Galadriel
```

On a line starting `/lis`, Esc Tab completes macro and command names: it beeps and extends the line to `/list`, which every match
starts with.

## Completing by context

Esc Tab looks at the word and the line so far and picks a list:

* a word containing `@` completes host names, `%` variable names, `$` macro names;
* the first word of a command (`/ec`) completes macro names;
* after `-w` it completes world names;
* after `/set`, `/let`, `/setenv`, `/unset`, `/listvar`, `/edvar`, `/test` or `/expr` it completes variable names;
* after `/load`, `/save`, `/lcd`, `/cd` or `/log` it completes file names;
* after `/def`, `/edit`, `/edmac`, `/reedit`, `/undef` or `/list` it completes macro names;
* after `/world`, `/connect` or `/edworld` it completes world names; after `/fg` the names of open connections; after `/telnet`
  host names;
* a word that looks like a path (contains `/`, or starts with `.` or `tiny.`) completes file names;
* anything else completes from `completion_list` and your input history.

## Details

* `/complete type` runs a completion from a script or your own key binding; `type` is one of `user_defined`, `input_history`,
  `filename`, `hostname`, `variable`, `macroname`, `worldname`, `sockname`, `dynamic` (your list and history together) or `context`
  (the default). For example `/bind ^[c = /complete worldname`.
* You can add your own type: define a macro `complete_mytype` that takes the partial word and calls
  `/_complete_from_list %1 word word word`, then use `/complete mytype`.
* Completing a variable written as `%{name` adds the closing `}`.
* File and host name completion run shell programs, so they work only where shell commands are available (in wpmu, not in the
  WaypointMU Client). In the WaypointMU Client, Esc Tab on a file name does nothing useful.
* In the WaypointMU Client the keys work in the input line like any key a script binds; see [[keys]].

## Compatibility

TinyFugue-compatible: this is TinyFugue's library file, unchanged.

## See also

[[Key bindings in scripts]], [[/bind and /unbind]], [[Input line functions]], [[History]], [[The TinyFugue library]]

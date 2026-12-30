---
title: Word completion
topics: complete.tf, completions.tf, completion, /complete, /completions
section: Library
order: 130
---
# Word completion

`complete.tf` finishes the word you are typing. Type the start of a name, press a completion key, and the rest is filled in; when
several words fit, the client beeps, fills in the part they share, and on a second press lists them. Completion is **off** until you switch it
on:

```
/completions on
```

Put that line in your startup file to have it every time. It is not offered in the web client or on phones. `/completions off`
turns it off.

## The keys

Esc Tab completes whatever fits where you are typing, and so does Tab when output is not waiting at "More". `/require kb-tf.tf`
adds TinyFugue's keys for one kind of word at a time:

| Keys | Completes from |
|---|---|
| Esc `;` | your own list, the variable `completion_list` |
| Esc `i` | the lines in your input history |
| Esc `/` | file names |
| Esc `@` | host names (from `/etc/hosts`) |
| Esc `%` | variable names |
| Esc `$` | macro names |
| Esc Ctrl-W | world names |

Without those keys, `/complete user_defined` and the other kinds below do the same, and you can bind them as you like.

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

The completion kinds work as in TinyFugue. Completion being off until asked for, and the single default key, differ.

## See also

[[Key bindings in scripts]], [[/bind and /unbind]], [[Input line functions]], [[History]], [[The script library]]

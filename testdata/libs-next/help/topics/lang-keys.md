---
title: Key bindings in scripts
topics: key, keybindings, kbbind, kbfunc, kbbind.tf, kbfunc.tf, key sequences
section: Scripting language
order: 150
---
# Key bindings in scripts

A key binding runs a macro when you press a key. In WaypointMU every editing key you know (Ctrl-A, the arrows, Esc b...) is itself a
binding made by a script in the TinyFugue library, so you can list, replace or remove any of them, and keys you bind yourself work in
exactly the same way. This page is about doing that from a script; [[keys]] lists the keys your client has.

```
/bind ^Xh = /echo hello                 Ctrl-X then h
/def -b'^[g' = /send look               Esc g (Alt-G)
/def key_f5 = /send score               F5, through the library
/def -B'F6' = /send inventory           F6, by the key's name
```

## Ways to bind a key

| how | what it binds |
|---|---|
| `/bind seq = body` | the key sequence `seq` to a new nameless macro: [[/bind and /unbind]] |
| `/def -b'seq' name = body` | the sequence to a named macro, which you can `/undef` or list by name |
| `/def -B'Name' name = body` | the key called `Name` (see below), whatever your terminal sends for it |
| `/def key_name = body` | a key the library already names (`key_f5`, `key_ctrl_up`...): the easiest way to give a function or arrow key a job |

When you press keys, the longest bound sequence that matches runs; keys that only start a longer binding are held until the rest
arrives. Anything that is not bound is typed into the input line. Binding a sequence that is already bound replaces it with a
`Redefined binding` warning (hide it with `/def -ag -hREDEF`).

## Writing a key sequence

| you write | it means |
|---|---|
| `^X` | Ctrl-X (`^?` is Delete) |
| `^[` | Escape. Many terminals send Escape first for Alt or Option keys, so `^[x` is also Alt-X |
| `\033`, `\0x1b`, `\27` | a character by its code, in octal (leading 0), hex (0x) or decimal |
| anything else | itself |

Function and arrow keys send several characters, for example `^[[A` for Up or `^[[11~` for F1 in an xterm. `/def -B` avoids the
need to know them: `Name` is one of Up, Down, Left, Right, Home, Insert, Delete, PgUp, PgDn, F0 to F19, KP1 to KP5, Backspace,
Clear EOL, Clear EOS, Clear Screen, Delete Line, Home Down, Insert Line, Scroll Down and Scroll Up. `keycode("F1")` returns the
sequence the client uses for a key name, or an empty string if it has none.

## The library's bindings (kbbind.tf)

The library file kbbind.tf, loaded at start-up, binds the sequences that common terminals send for each special key to a macro
named after the key, and then gives those macros their jobs:

```
/def key_up = /kb_up_or_recallb
/def key_ctrl_left = /dokey_wleft
/def key_f1 = /help
```

So to change what a key does you redefine its `key_` macro and never touch the sequences:

```
/def key_f2 = /input look
/def key_ctrl_pgup = /recall 50
```

The names are `key_` followed by `up`, `down`, `left`, `right`, `center`, `home`, `end`, `insert`, `delete`, `pgup`, `pgdn`,
`f1` to `f20`, `tab`, `shift_tab`, `bspc`, the keypad keys `nkp0` to `nkp9`, `nkp+`, `nkp-`, `nkp*`, `nkp/`, `nkp.`, `nkp,`,
`nkp=`, `nkpTab` and `nkpEnt`, and for the arrows, Home, End, Insert, Delete, Page Up, Page Down and F1 to F20 also the prefixes
`ctrl_`, `meta_` (Alt) and `shift_`, as in `key_shift_f3` or `key_meta_left`. Escape followed by a key runs `key_esc_` and the key's
name (`key_esc_left` switches to the previous world). A key whose macro nobody defined does nothing, silently.

The same file binds the Ctrl and Escape keys of the input line (Ctrl-A, Ctrl-E, Ctrl-K, Ctrl-U, Ctrl-W, Esc b, Esc f, Esc d...): `/list -ib` lists every binding, including the library's.

## Editing macros (kbfunc.tf)

The bound macros call small editing macros from kbfunc.tf, which you can use in your own bindings:

| macro | does |
|---|---|
| `/dokey_left`, `/dokey_right` | move the cursor a character |
| `/dokey_wleft`, `/dokey_wright` | move the cursor a word |
| `/dokey_home`, `/dokey_end` | go to the start or end of the line |
| `/dokey_up`, `/dokey_down` | move up or down a row in a long input line |
| `/dokey_bspc`, `/dokey_dch` | delete the character before or under the cursor |
| `/dokey_bword`, `/dokey_dword` | delete the word before or after the cursor |
| `/dokey_deol`, `/dokey_dline` | delete to the end of the line, or the whole line |
| `/dokey_page`, `/dokey_pageback`, `/dokey_hpage`, `/dokey_hpageback`, `/dokey_line`, `/dokey_lineback` | scroll the output a page, half a page or a line |
| `/dokey_pgup`, `/dokey_pgdn` | scroll back or forward a page |
| `/dokey_socketb`, `/dokey_socketf` | previous or next world |
| `/kb_backward_kill_line`, `/kb_kill_word`, `/kb_backward_kill_word` | delete to the start of the line, or a word |
| `/kb_capitalize_word`, `/kb_upcase_word`, `/kb_downcase_word` | change a word's case |
| `/kb_transpose_chars` | swap the two characters at the cursor |
| `/kb_last_argument` | insert the last word of the previous line |
| `/kb_expand_line` | expand the macro at the start of the line |
| `/kb_goto_match` | jump to the bracket matching the one at the cursor |
| `/kb_collapse_space` | squeeze the spaces around the cursor into one |
| `/kb_toggle_limit` | turn the output limit on or off |
| `/kb_up_or_recallb`, `/kb_down_or_recallf` | move within a multi-row line, or recall history at its edge |

The other `/dokey_` names (`/dokey_recallb`, `/dokey_searchb`, `/dokey_flush`...) call the built-in [[/dokey]] actions. Inside a
binding, the [[Input line functions]] (`kbpoint()`, `kbgoto()`, `kbdel()`, `kbhead()`...) and [[/input and /grab]] work on the
line being typed.

## Repeat counts

Esc followed by digits sets `%kbnum`, a count for the next key (Esc 5 then Ctrl-D deletes five characters). The editing macros
read it as `kbnum`, so your own bindings can too:

```
/def -b'^[s' = /for i 1 $[kbnum ? kbnum : 1] /send search
```

Esc `-` starts a negative count. `%max_kbnum` (999) caps it.

## Other key files

The library has alternatives you can load with [[/load and related]]: `kb-emacs.tf` (more Emacs-style keys, such as Ctrl-H prefixes
for help), `kb-old.tf` (the key layout of TinyFugue before version 5), `kb_badterm.tf` (for terminals that send unusual Home, End,
Insert and Page sequences) and `kb-os2.tf`. `kb-bash.tf` is the default set again.

## In each client

* **wpmu** passes every key your terminal sends through these bindings, exactly as described.
* **The WaypointMU Client** has its own editing keys. A key that a script has bound runs its macro instead, with the input line as
  the line being edited; any other key keeps the window's meaning. Ctrl-letter, Alt-letter (sent as `^[` and the letter), F1 to F12,
  the arrows, Home, End, Insert, Delete, Page Up and Page Down can be bound this way, with or without Alt; Cmd keys and Ctrl with a
  function or arrow key never reach the bindings.

## Compatibility

`/bind`, `/def -b`, `/def -B`, `keycode()`, `%kbnum` and the library's key files are TinyFugue-compatible. WaypointMU does not
refuse a binding that is a prefix of another (TinyFugue does): the longer one wins when you type it. Key names for `-B` and
`keycode()` use xterm's sequences rather than your terminal's description.

## See also

[[/bind and /unbind]], [[/dokey]], [[Input line functions]], [[keys]], [[History]], [[The TinyFugue library]]

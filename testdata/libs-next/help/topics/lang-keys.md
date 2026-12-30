---
title: Key bindings in scripts
topics: key, keybindings, kbbind, kbfunc, kbbind.tf, kbfunc.tf, key sequences
section: Scripting language
order: 150
---
# Key bindings in scripts

A key binding runs a macro when you press a key. In WaypointMU every editing key you know (Ctrl-A, the arrows, Esc b...) is itself a
binding made by a script in the standard library, so you can list, replace or remove any of them, and keys you bind yourself work in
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
named after the key, and gives those macros their jobs. [[keys]] lists them; they are modern ones, not TinyFugue's.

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
| `/dokey_recallb`, `/dokey_recallf`, `/dokey_searchb`, `/dokey_searchf` | recall and search history |
| `/dokey_page`, `/dokey_pageback`, `/dokey_hpage`, `/dokey_hpageback` | scroll the output a page or half a page |
| `/dokey_line`, `/dokey_lineback`, `/dokey_pgup`, `/dokey_pgdn` | scroll a line, or back and forward |
| `/dokey_socketb`, `/dokey_socketf` | previous or next world |
| `/kb_backward_kill_line`, `/kb_kill_word`, `/kb_backward_kill_word` | delete to the start of the line, or a word |
| `/kb_capitalize_word`, `/kb_upcase_word`, `/kb_downcase_word` | change a word's case |
| `/kb_transpose_chars`, `/kb_last_argument`, `/kb_expand_line` | swap characters, last argument, expand the line |

Redefining a `dokey_` or `kb_` macro warns; redefine the `key_` macro that calls it.

## Other key sets

| file | gives |
|---|---|
| `/require kb-tf.tf` | TinyFugue's own bindings |
| `/require kb-emacs.tf` | Emacs style, with mark and cut |
| `/require kb-bash.tf` | bash style |
| `/require kbregion.tf` | cut and paste in the input line |

`/defaultkeys off` removes the library's bindings, `on` restores them.

<!-- gui -->
## The WaypointMU Client's keyboard style

`/keyboard auto|pc|mac|tf` chooses which default bindings the window keeps: `pc` leaves Ctrl-A, Ctrl-F and Ctrl-Y to the window,
`mac` and `tf` keep the defaults. `auto` follows your system. `/keyboard` alone says which is in force.
<!-- end -->

## Compatibility

Binding is TinyFugue-compatible; the default keys differ. See [[TinyFugue compatibility]].

## See also

[[/bind and /unbind]], [[keys]], [[/dokey]], [[Startup files]]

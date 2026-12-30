---
title: Key bindings
topics: keys, gtf-keys, key-bindings, keybindings-gtf, wpmu-keys
section: Using the client
order: 90
only: tui
---
# Key bindings

wpmu's keys come from the script library. Every binding is an ordinary macro you can list, replace or remove, and keys you add
yourself work the same way as the built-in ones.

## The default keys

| key | action |
|---|---|
| Left, Right | move the cursor |
| Up, Down | move between rows of a long line; past its ends, history |
| Ctrl-Up, Ctrl-Down | history, without moving between rows |
| Ctrl-R | search history back for what is before the cursor |
| Alt or Option with Left, Right; Ctrl-Left, Ctrl-Right | move by a word (so do Esc b and Esc f) |
| Home, End; Ctrl-A, Ctrl-E | start and end of the line |
| Ctrl-Home, Ctrl-End | oldest and newest typed line |
| Backspace, Delete, Ctrl-D | delete backward and forward |
| Ctrl-W, Alt-Backspace | delete the previous word |
| Ctrl-Delete, Alt-Delete | delete the next word |
| Ctrl-U, Ctrl-K | delete to the start, to the end of the line |
| Insert | insert or overwrite |
| Page Up, Page Down | scroll the output back and forward; page at "More" |
| Tab | next page at "More"; else complete, after `/completions on` |
| Esc Tab | complete the word |
| Ctrl-PgUp, Ctrl-PgDn | previous and next connected world |
| Alt-1 to Alt-9 | the 1st to 9th connected world (`/listsockets` order) |
| Alt-Up, Alt-Down | input window one line taller or shorter |
| Ctrl-L | redraw the screen |
| F1 | `/help` |

## Esc keys

Press Esc, then the key (Alt with the key, where your terminal sends it that way).

| keys | action |
|---|---|
| Esc c, l, u, d | capitalise, lower case, upper case, delete word |
| Esc Space, `=`, `.` or `_` | collapse spaces, matching bracket, last argument |
| Esc `<`, `>` | oldest and newest typed line |
| Esc p, Esc n | search backward and forward through typed lines |
| Esc v; Esc Ctrl-E | insert or overwrite; expand the line |
| Esc h, j, J, L | half page, throw away held text, selective flush, toggle limit |
| Esc Ctrl-L, Ctrl-N, Ctrl-P | clear the screen, scroll a line forward, back |
| Esc `{`, `}` | previous and next world |
| Esc w | the next world with unseen lines |

Every other named key (F2 to F20, the keypad, Shift and Meta forms) does nothing until you define it, for example
`/def key_f5 = /who`.

## TinyFugue's own keys

The defaults are modern ones. `/require kb-tf.tf`, typed or in your startup file, gives TinyFugue's bindings instead: Ctrl-B, F,
N, P to move and recall, Ctrl-R to refresh, Ctrl-S to pause, Ctrl-T to swap characters, Ctrl-V and Ctrl-Q to insert the next key,
Ctrl-] for `/bg`, Ctrl-X Ctrl-R to read `~/.tfrc` again, and Esc with a digit as a repeat count (Alt with a digit then no longer
changes world). `/require kb-emacs.tf` and `/require kb-bash.tf` give those styles. Your own bindings always stay.

macOS takes Ctrl with the arrows for itself: use Option. Its Terminal also scrolls with Home, End and Page Up: use Ctrl-A, Ctrl-E
and Shift-Fn with Up or Down. Turn on "Use Option as Meta key" for Alt-1 to Alt-9.

## Changing and adding keys

```
/bind ^Xh = /echo hello       bind Ctrl-X then h
/listbind                     list your bindings
/unbind ^Xh                   remove one
/dokey recallb                run a built-in key action by name
```

`^X` means Ctrl-X and `^[` is the Escape key. [[/dokey]] lists the built-in actions, and [[/bind and /unbind]] describes the notation, including `\27` and `\033` for arbitrary characters. A binding's command is a macro body, so it may do anything a macro can. Put the bindings you want in your startup file — [[Configuration and startup files]].

`/defaultkeys off` removes the library's bindings (yours stay) and `/defaultkeys on` restores them.

If a key does nothing or types odd characters, your terminal probably sends a sequence wpmu does not know. Bind that sequence to the action you want; [[Key bindings in scripts]] explains the library's default bindings.

## Keys that belong to other features

* Ctrl-X with another key moves between panels, and Ctrl-O goes to the next panel: [[Moving between panels]]. Esc Esc always returns you to the input line.
* The hint bar above the status line shows the keys for what you are doing: [[/hints]].
* A display attached to the [[Remote relay]] does not use these keys at all; it has its own.

See also: [[Getting around]].

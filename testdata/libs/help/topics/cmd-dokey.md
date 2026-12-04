---
title: /dokey
topics: /dokey
section: Commands
order: 100
---
# /dokey

Runs one of the built-in editing and scrolling actions by name, usually from a key binding.

## Usage

```
/dokey name
```

## Examples

```
/bind ^A = /dokey home
/bind ^[b = /dokey wleft
/bind ^[j = /dokey flush
/input hello there
/dokey home
/echo [$[kbhead()]] [$[kbtail()]]
```

The last line prints `[] [hello there]`: the cursor is at the start of the line.

## Names

Names may be written in any case.

| Name | Action |
|---|---|
| `home`, `end` | cursor to the start or end of the line |
| `left`, `right` | cursor one character left or right |
| `wleft`, `wright` | cursor one word left or right |
| `up`, `down` | cursor one screen row up or down in a long line |
| `bspc`, `dch` | delete the character before or under the cursor |
| `bword`, `dword` | delete the word before or after the cursor |
| `deol` | delete to the end of the line |
| `dline` | delete the whole line |
| `lnext` | insert the next key literally |
| `newline` | send the line, as Enter does |
| `recallb`, `recallf` | the previous or next line of input history |
| `recallbeg`, `recallend` | the oldest or newest line of input history |
| `searchb`, `searchf` | search back or forward through input history for a line starting with what you have typed |
| `page`, `pageback` | scroll the output a screenful forward or back (`pgdn`, `pgup` are the same) |
| `hpage`, `hpageback` | half a screenful forward or back |
| `line`, `lineback` | one line forward or back |
| `flush` | jump to the end of the output, discarding what the pager held |
| `selflush` | in wpmu, the same as `flush` |
| `pause` | pause the output |
| `redraw`, `refresh` | redraw the screen |
| `clear` | clear the output window |
| `socketb`, `socketf` | the previous or next connection (as `/fg -<` and `/fg ->`) |

## Details

* A number typed with Esc and digits before the key (`%kbnum`) repeats the movement, deletion, history and scrolling actions that many times.
* For an action the library also defines as a macro, such as `dokey_home`, `/dokey` runs that macro instead of the built-in one, so you can change what `home` does by redefining `/dokey_home` ([[Key bindings in scripts]]). The history, newline, pause, flush and redraw actions are always built in.
* An unknown name prints `No editing function` and returns 0. Otherwise the return value depends on the action, for example the new cursor position.
* When a history search or recall finds nothing, the client beeps.
* **In the WaypointMU Client** the editing actions work on its input line when they run from a key binding. The window scrolls by itself, so the paging actions do little there; `clear` empties the window, and `redraw`, `refresh` and `selflush` have no visible effect.

## Compatibility

TinyFugue-compatible.

## See also

[[/bind and /unbind]], [[Key bindings in scripts]], [[Input line functions]], [[keys]], [[Screen, paging and scrolling]]

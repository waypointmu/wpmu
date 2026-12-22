---
title: /input and /grab
topics: /input, /grab
section: Commands
order: 100
---
# /input and /grab

Put text into the input line, where you can edit it before you press Enter.

## Usage

```
/input text
/grab text
```

## Examples

```
/grab /def hello = /echo hi
/bind ^[w = /input wave
```

The first line puts a command in the input line for you to change. The second binds Esc w to type the word `wave` where the cursor is.

## Details

* `/input` inserts the text at the cursor, as if you had typed it. Nothing is sent.
* `/grab` first clears the input line, then inserts the text, so the line holds exactly that text.
* Both return 1. `/grab` is a library macro built on `/input` and `dokey("dline")`.
* They are most useful in key bindings ([[/bind and /unbind]]) and in editing tools such as `/edmac` and `/edworld` ([[Editing tools]]).
* In the WaypointMU Client the input line belongs to the window: `/input` and `/grab` change it when they run from a key binding, but typed as commands they have no visible effect.

## Compatibility

TinyFugue-compatible.

## See also

[[/bind and /unbind]], [[/dokey]], [[Input line functions]], [[Key bindings in scripts]]

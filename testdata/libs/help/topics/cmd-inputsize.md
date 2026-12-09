---
title: /inputsize
topics: /inputsize, input size, input height
section: Commands
order: 100
only: tui
---
# /inputsize

Make the input window taller or shorter, for writing long poses. Each world remembers its own height.

## Usage

```
/inputsize            say how many lines it has
/inputsize N          N lines
/inputsize +N         N lines more
/inputsize -N         N lines fewer
/inputsize default    forget this world's height
```

Alt-Up and Alt-Down make it one line taller or shorter. On some terminals you have to let the Alt or Option key send Escape first.

## Details

* It has at least one line, and at least six rows of the screen stay for the rest.
* A world without a height of its own uses the variable `isize` (`/set isize=3`).
* The height is kept as the world's `isize` setting ([[/worldset]]); for a temporary world it lasts until you quit.
* No game or package changes or covers the input window.

## Compatibility

Not part of TinyFugue, where `%isize` is the only way; it works here too.

## See also

[[Windows and the status line]], [[keys]]

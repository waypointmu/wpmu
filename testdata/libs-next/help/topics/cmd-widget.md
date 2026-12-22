---
title: /widget
topics: /widget, /widgets, widget command, widget picker
section: Commands
order: 100
---
# /widget

Arrange the widgets a game offers (a game that speaks GMCP+): which ones show, where, how big and in what style. The arrangement is yours: no game or package changes it.

<!-- tui -->
`/widgets` is the same command.

## Usage

```
/widget                        the picker
/widget list
/widget add NAME [ZONE]        ZONE: left right top bottom float,
                               or a region of yours (/snapregion)
/widget move NAME ZONE [N]     N: position along the edge
/widget float NAME [COL ROW]
/widget size NAME COLS [ROWS]  0: wpmu chooses
/widget style NAME STYLE
/widget pin|unpin NAME         shown at every place
/widget remove NAME
/widget undo                   put back the last one removed
/widget fold|unfold NAME
/widget lock|unlock NAME
/widget title NAME on|off
/widget tab NAME [WIDGET|off]  share a place with another widget
/widget never|offer NAME       whether to suggest it
/widget view immersive|widgets|text
/widget show VIEW
/widget focus                  move the keyboard into the screen
/widget screen                 hide or show the screen
/widget scope place|kind       what changes are kept for
/widget reset [all]
/widget keys [on|off]
/widget help
```

`NAME` is a widget's name or its id, the start of either when only one fits, or its short key.

## Short keys

Each widget has a short key such as `a1`, shown in its title, so `/widget move a1 right` is enough. `/widget keys off` hides them, and so does `/hints off`.

## The picker

`/widget` alone opens it. Up and Down choose, Space shows or removes the widget, Left and Right move it to another zone, `s` changes its style, `p` pins it, `v` changes the view, a short key such as `a1` jumps to that widget, and Esc closes.

## Examples

```
/widget list
/widget add health top
/widget view widgets
```
<!-- gui -->
## Usage

```
/widget                        the widgets offered here
/widget add|remove ID
/widget pin|unpin|lock|unlock ID
/widget collapse|open ID
/widget move ID left|right|top|bottom|float [X Y]
/widget size ID WIDTH HEIGHT
/widget style ID STYLE
/widget title|window ID on|off
/widget text ID PIXELS
/widget opacity ID PERCENT
/widget tab ID [GROUP]
/widget offer|never ID
/widget view immersive|widgets|text
/widget reset [all]
/widget settings               the Layout Settings dialog
/widget help
```

`ID` is the name in the second column of `/widget`'s list.
<!-- end -->

## See also

[[/hints]]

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
/widget                        the widgets menu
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

## The widgets menu

`/widget` alone, or the `Widgets ▾` button, opens a menu under the button with a row for each widget: the game's and your own. A check mark shows what is on. Click a row to switch it on or off; the menu stays open. Click outside it, or press Esc, Enter or `q`, to close it.

Up and Down choose a row and Space switches it. Right, or a click on the `›` at the end of a row, opens that widget's other choices beside it (pinned, zone, style, and Immersive View for your own widgets); Left or Esc goes back. On a game's widget `s` changes its style and `p` pins it, `v` changes the view, and a short key such as `a1` jumps to that widget.

## Your widgets in Immersive View

A widget of your own can also show beside a game's immersive screen. Open its choices in the widgets menu and pick **Also in Immersive View, docked** or **floating**; pick the same one again to take it away. While the game's immersive screen is showing, the menu switches your own widgets only: the screen lays out the game's.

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

## The Widgets menu

In the widgets view, and beside a game's immersive screen, **Widgets ▾** above the screen lists the game's widgets and your own; tick the ones to show.

## Your widgets in Immersive View

A widget of your own can also show beside a game's immersive screen: in **Widgets ▾**, set its box to **Immersive: docked** or **Immersive: floating** (**Immersive: off** takes it away).
<!-- end -->

## See also

[[/hints]]

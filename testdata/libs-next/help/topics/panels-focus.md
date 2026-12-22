---
title: Moving between panels
topics: panel focus, moving between panels, /winnav, winnav, focus mode, window mode, ctrl-o, ^O, panel layout, docks, tab groups, resizing panels
section: Start here
order: 60
---
# Moving between panels

Panels sit beside the game's text: the Developer Tools, your `/panel` layouts, and the windows scripts and games open. Each sits on an edge (left, right, top, bottom), several on one edge share it, panels can share one place as tabs, and a panel can float over the text. The world's input line and every open panel take turns having the focus. Opening a panel does not take the focus: you move in when you want to. There are no function keys in this set, since many keyboards hide them behind Fn.

## Getting out, always

* **Esc Esc** (press Escape twice, quickly) always brings you back to the world's input line, from any panel, menu or mode.
* A line that starts with `/` is always a command, even in the Lua or JavaScript console: `/quit`, `/winnav world` and `/devtools close` work from anywhere.

These two never depend on any library or setting.

## Keys

| Key | Does |
|---|---|
| Ctrl-X n (or Ctrl-O, Ctrl-X o) | go to the next panel, the world's input included |
| Ctrl-X p (or Ctrl-X O) | go to the previous panel |
| Ctrl-X x, Ctrl-X Ctrl-X | back to the world's input |
| Ctrl-X then an arrow | go to the panel in that direction |
| Ctrl-X 0 | close the panel that has focus |
| Ctrl-X / | show a number on every panel; press the number to go there (Ctrl-X ? works too). Panels that only show things, such as a `/panel` status box, get dimmed numbers after the others: their number opens their menu |
| Ctrl-X 1 to Ctrl-X 9 | go straight to panel 1 to 9 (1 is the world) |
| Ctrl-X m | the menu bar: the panel's own menu (the Developer Tools' tabs and actions), then Panel, Arrange, Layout and View for any panel; letters pick a menu or an item, arrows move, Enter runs, Esc closes |
| Ctrl-X w | window mode: change the panel's size and place |
| Ctrl-X - and Ctrl-X + (or =) | make the panel narrower or wider |
| Ctrl-X t and Ctrl-X T | the next or previous tab, when panels share a place |
| Ctrl-X a | go to the panel that asked for attention (marked with • or ◆) |
| Ctrl-X f | focus mode on or off |
| Ctrl-X z | let the panel with focus fill the screen, and back |
| Ctrl-X e | open the emoji picker ([[/emoji]]) |
| Ctrl-X g | edit snap regions (`/snapregions edit`) |

Clicking a panel also gives it the focus, and clicking the game's text gives it back. With the mouse you can also click tabs, buttons and rows, and scroll what is under the pointer; wpmu then does its own text selection (see [[/copy]]). `/set mouse=auto|on|off` decides when wpmu takes the mouse.

## Resizing and moving with the mouse

* Point at the line between a panel and the game's text (or between two panels on one side, or any edge or corner of a floating panel): it lights up, and in terminals that can (kitty, foot, WezTerm, xterm) the pointer turns into resize arrows. Drag it; the bar above the status line shows the size as you go (`38 cols · 42%`), and the game's text never gets smaller than its minimum.
* Double-click a dividing line to put that side back to its usual size.
* Drag a floating panel's title to move it. Drag a docked panel's title to another edge to move it there, or to the middle to let it float; the place it will land is outlined.
* Esc while dragging puts everything back as it was. Whatever you keep is remembered like a keyboard change.

Pointing needs the terminal to report mouse movement, which wpmu asks for only while panels or popups are on screen.

In the WaypointMU Client the same works with the mouse in the window, and a title dragged onto another panel's title joins its tabs. The ⇱ button on a panel's title pops it out into a window of its own; closing that window docks it again. Preferences > Security > Game panels sets what a game's new panels do (allow, ask or deny); with ask, they wait in a row above the game's text until you choose Show, Always for this package, or Not now.

## Window mode

Ctrl-X w (or `/winnav mode`) shapes the panel with focus. Its border lights up and the status line shows `-- WINDOW --` with the keys:

* the arrows make it bigger or smaller as you watch (for a panel on the right, Left makes it wider); h, j and k work as arrows too;
* l, r, u and d move it to the left, right, top or bottom edge;
* f lets it float over the game's text; then the arrows move it and Shift with the arrows resizes it;
* t puts it in the same place as the panel next to it on that edge, as a tab;
* 1 to 9 set it to 10% to 90% of the screen, and = goes back to the usual size;
* Tab moves on to arrange the next panel;
* Enter keeps the result, and the client remembers it next time; Esc puts everything back exactly as it was.

While window mode is on, no other key does anything: nothing reaches an input line or the game.

## Examples

Open the Developer Tools beside the game, step in, and come back:

```
/devtools net
Ctrl-X n         (into the Developer Tools)
Esc Esc          (back to the world's input)
```

Open and step in at once:

```
/devtools -f console
```

Move a key, like any binding:

```
/bind ^X^O = /winnav next
```

## Details

* What has the focus shows three ways: its border and title are drawn in green (the others are dimmed), the status line ends with it (`[World mygame]`, `[DevTools › Network]`), and the cursor is where your typing goes. A panel that takes typed lines (the Developer Tools console) has its own input line inside it; the world's input line at the bottom dims while a panel has the focus.
* A panel that does not take typed lines (the protocol inspector) answers single keys instead, as its last line lists; `/` starts typing a filter inside the panel.
* Focus mode (Ctrl-X f, or `/set focus_mode=on`) gives the panel with focus a faint green tint. On a terminal with fewer colours only its border and title change.
* These keys are ordinary key bindings to `/winnav` (below), in `cairn-kbbind.tf` from the cairn-tf library, which loads after TinyFugue's own library and before your startup files, so a `/bind` in your files wins. The client has the same keys built in for when cairn-tf is not loaded; `/winnav keys` lists the bindings you have.
* Ctrl-X keys that mean nothing are ignored: they never type anything into an input line.
* Ctrl-O works in terminals that would otherwise discard output with it: the client turns that terminal feature off while it runs.
* The Developer Tools' size and place are kept in `state.json` in your data folder; everything else is kept per world in `panel-layouts/<world>.json` there, separately for wpmu and the WaypointMU Client.
* On a narrow screen panels give way: below 100 columns one panel per side shows (the others become its tabs); below 72 columns panels open over the text one at a time, while they have the focus; below 40 columns or 12 rows only the world shows. Nothing of this is saved: a bigger window brings your layout back.
* A game's panels are placed where the game proposes, within limits (at most 40% of the width and a third of the height, never leaving the text fewer than 40 columns or 8 rows); once you move or hide one, your choice wins. `/worldset ui_place=allow|ask|deny` decides what happens to a game's new panels. A game can never take the focus.
* A script or extension that wants your keys for one of its panels asks first. Your own scripts may (`focus_user`, default `allow`); an extension may only when its `extension.json` lists `ui:focus`, and then `focus_installed` decides (default `ask`: the WaypointMU Client asks you and marks the panel for your attention meanwhile; wpmu has no prompt yet and answers no). Each is `allow`, `ask` or `deny`: `/set focus_installed=deny` for every world, `/worldset <world> focus_user=deny` for one. Packages a game sends you never get it, whatever these say.
* The bar above the status line shows the keys for what you are doing; see [[/hints]].

## /winnav

```
/winnav next | prev
/winnav left | right | up | down
/winnav goto n|name
/winnav open panel [-f]
/winnav close [panel]
/winnav hide [panel] | show panel
/winnav world
/winnav focus [on|off|toggle]
/winnav numbers
/winnav resize +n|-n|N%|N [panel]
/winnav dock left|right|top|bottom [panel]
/winnav float [panel]
/winnav tab with-panel [panel] | untab [panel] | tab next | tab prev
/winnav reset [panel]
/winnav attention
/winnav set panel cycle=on|off focus=input|keys|none
/winnav layout save [name] | load name | list | delete name
/winnav layout reset [-g] | export [file] [-p name] | import file
/winnav mode [panel]
/winnav menu [panel]
/winnav zoom
/winnav list
/winnav keys
```

`goto` takes a number (1 is the world) or a panel's name or title, such as `devtools`; `goto devtools` opens it first when it is closed. `resize` counts columns (rows for a panel at the top or bottom). `list` shows every panel with its number and marks the one with the focus (`•` asks for attention, `h` hidden, `p` waiting for you to accept it). `close` on a world's panel hides it (`show` brings it back); the world's own text never closes. `layout` keeps named layouts per world: `save combat`, later `load combat`; `reset` empties the world's layout (`-g` resets the Developer Tools), `export` writes the world's layouts to a file and `import` reads one back. A move that cannot happen beeps and returns 0. `/winnav hints` still works as the old name of `numbers`.

Scripts do the same with `wpmu.ui.focus("next")` in Lua and JavaScript (any `/winnav` word, with its argument second). The WaypointMU Client has the same actions in its View menu, including Arrange Panel for window mode.

## Compatibility

Not part of TinyFugue. The keys avoid every key TinyFugue's own library binds by default. Two optional TinyFugue files share keys with them, and their bindings win when you load them: `kb-emacs.tf` binds Ctrl-X 1 and Ctrl-X 2 to `/visual off` and `/visual on`, and `kbregion.tf` binds Ctrl-X x (cut the region) and Ctrl-X Ctrl-X (exchange point and mark). If you use them, rebind with `/bind` (for example `/bind ^X1 = /winnav goto 1`), or use Ctrl-X / and the digit, or Esc Esc, which always work.

## See also

[[/devtools]], [[keys]], [[Key bindings in scripts]], [[/bind]]

---
title: CMCP keys and commands
topics: cmcp-keys, /cmcp, cmcp-commands
section: Console protocol
order: 20
---
# CMCP keys and commands

Everything on a wpmu console screen can be done from the keyboard, and the input line always keeps working. This page is about **wpmu**: the WaypointMU Client's consoles are worked with the mouse, it has no `/cmcp` command, and its choices are in Preferences ([[CMCP console protocol]], [[CMCP settings]]).

wpmu's status line always names the area you are in and the keys that work there. `/cmcp keys` prints a short version of the tables below.

## Moving around

A screen has **areas**, in reading order: the screen menu on the left, then the screen's panels. The input line is outside them.

| where | key | does |
|---|---|---|
| input line | Tab (on an empty line) or F2 | go to the screen menu; with text typed, Tab keeps its usual meaning |
| input line | Shift-Tab | go to the last panel |
| on the screen | Tab, Shift-Tab | next and previous area or panel (wraps round) |
| on the screen | Esc | back to the input line; so does a printable key the area does not use, which is then typed |
| menu | Up, Down | move the highlight; screens you cannot use are dim |
| menu | Home, End, PgUp, PgDn | jump |
| menu | Enter | open the highlighted screen and move into its first panel; one that needs another console says `man <console> to use` |
| panel | Up, Down | move in lists, tables and tab rows (they never leave the panel: use Tab) |
| panel | Left, Right | switch tabs, move between buttons, adjust sliders (and radar contacts, helm values) |
| panel | Enter | press the button or select the row |
| panel | an underlined letter | press that button or toggle |
| on the screen | `[`, `]`, `1` to `9` | previous, next and numbered screen |

## Other keys

| key | does |
|---|---|
| F3 | log view: the output grows to about 80% of the height and every other panel shrinks to one summary line; again to go back |
| F4 | hide the screen: the text gets the whole area; again to bring it back |
| PgUp, PgDn, mouse wheel | scroll the game output; the frame stays put and the hint row says `SCROLLED BACK n lines`; new text does not pull the view down; typing, or scrolling back down, returns to live |
| F5 or Alt-A | open the alert chooser at the next level (green, yellow, red): Left and Right choose, Enter sends it, Esc cancels |
| F6 | close the console: wpmu asks the game, and the console is unmanned (or the room screen hidden) once the game agrees |
| F5, F6 | while a pack question is waiting, allow or refuse it |
| Alt-, and Alt-. | make the game output narrower or wider by 4 columns (side layout) |

A control you would hold down in a graphical client (for example the transporter's energize) takes its key **three times within two seconds**, because a terminal cannot tell when a key is released. Shift-Arrow and Alt-Arrow are never used, since terminals and tmux often swallow them.

### Changing the keys

`%cmcp_key_focus` is the key that enters the screen: `^I` (Tab) by default, or `F2`, an escape sequence such as `^[OQ`, or a control letter such as `^X`. `%cmcp_key_log`, `%cmcp_key_hide`, `%cmcp_key_close`, `%cmcp_key_narrow` and `%cmcp_key_widen` are the keys for F3, F4, F6 and the two width keys. You can also bind a key of your own to a `/cmcp` command:

```
/bind ^[OS = /cmcp focus
```

## The /cmcp command

```
/cmcp [status]          the handshake, ship, console and screen
/cmcp keys              the key table
/cmcp screens           every screen, and which console has it
/cmcp screen [id]       which screen is shown; with an id, show
                        that one here
/cmcp send VERB k=v ... send a command, as a button would
/cmcp focus             enter the screen (like F2)
/cmcp log               the log view (F3)
/cmcp hide, show        hide or show the screen (F4)
/cmcp close             close the console (F6)
/cmcp width COLS        width of the game output, in columns;
                        also auto, +N or -N
/cmcp themes            the themes wpmu has and the one in use
/cmcp packs             the layout packs known for this world
/cmcp pack allow [id]   allow a pack that is waiting
/cmcp pack deny [id]    refuse it
/cmcp on, off           set %cmcp
/cmcp help              show this help
```

`/cmcp screens` marks with `*` the screens your console may show; the others are listed with the `man` command that reaches them. `/cmcp send` takes the same path as a button: the command is checked against what the console may do, echoed and sent. A width is at least 40 columns and always leaves the widgets 40; wpmu remembers it between sessions. The commands that need a console say so when the world in front has no CMCP connection, and an unknown subcommand prints the usage line.

Every action is a typeable command that echoes itself, so a macro or a key binding can do whatever a button does.

## Compatibility

`/cmcp` is a wpmu command. It is not part of TinyFugue, and the WaypointMU Client does not have it.

## See also

[[CMCP console protocol]], [[CMCP settings]], [[/bind and /unbind]], [[keys]].

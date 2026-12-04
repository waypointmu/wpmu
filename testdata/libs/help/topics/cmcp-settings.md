---
title: CMCP settings
topics: cmcp-settings, cmcp-themes, themes, cmcp-variables
section: Console protocol
order: 30
---
# CMCP settings

How console screens look and behave. In **wpmu** the settings are ordinary variables: `/set name=value` changes one, and the ones you want every time belong in your startup file ([[Startup files]]). wpmu reads them again as it draws, so most changes show at once. In **the WaypointMU Client** the same choices are in Preferences (Game interfaces, Sound & media, Accessibility); see the end of this page.

## Themes

A game can suggest a look for its consoles (a theme), and you can fix your own. wpmu has `plain`, `tng`, `klingon`, `romulan` and `ferengi`; `/cmcp themes` lists them and the one in use. Which one is used is decided by `%cmcp_theme_mode`:

* `ship` (the default): follow the game. The ship's suggestion comes first, then the console's, then the screen's; one theme is chosen per ship, so the look does not flip between consoles. With no suggestion the plain look is used.
* `fixed`: keep `%cmcp_theme` whatever the game suggests. Setting `%cmcp_theme` to a name while leaving the mode unset also fixes the theme.

A game may announce a theme of its own as a pack; it is fetched under the same rules as layout packs ([[CMCP layout packs]]).

## The settings

| variable | default | meaning |
|---|---|---|
| `cmcp` | on | offer CMCP to games (applies to new connections) |
| `enable_builtin_cmcp2` | false | which presentation draws the screens (see below) |
| `cmcp_screens` | on | draw console screens; `off` keeps the protocol and the data for scripts and draws nothing |
| `cmcp_theme` | unset | a theme name from the list above |
| `cmcp_theme_mode` | ship | `ship` or `fixed` |
| `cmcp_room_screens` | off | `on` also draws a screen in the ship's rooms; off keeps the text view with a coloured alert border. A manned console always draws |
| `cmcp_level` | 3 | the most wpmu draws: 3 the full console look, 2 plain widgets, 1 text only. The game can cap a screen too, and the lower wins |
| `cmcp_layout` | auto | `side` puts the game output on the left and the widgets stacked on the right |
| `cmcp_textport` | balanced | the output's size: `compact` (about 20%), `balanced` (about 35%), `large` (about 50%); F3 expands it to about 80% |
| `cmcp_text_width` | auto | width of the game output in the side layout: `auto` (80 columns) or a number |
| `cmcp_start_collapsed` | off | start with the screen hidden (like F4) |
| `cmcp_ascii` | auto | draw with ASCII only; `auto` turns it on when the locale is not UTF-8 |
| `cmcp_motion` | on | `off` makes animation instant and keeps alerts steady |
| `cmcp_mouse` | on | while a console is up, ask the terminal for mouse reports so the wheel scrolls the output and lists |
| `cmcp_bell` | off | ring the terminal bell for red and yellow alert, proximity, comm beep and hail |
| `cmcp_alert_recolour` | theme | how much a red alert recolours: `full`, `edge`, `off` |
| `cmcp_alert_pulse` | theme | pulse the red-alert colours: `on`, `off` |
| `cmcp_alert_ambient` | theme | show the ship's alert edge on every screen aboard, rooms included: `on`, `off` |
| `cmcp_hit_shake` | theme | jitter the frame when your own ship is hit: `on`, `off` |
| `cmcp_pack_consent` | always | `always`, `ask` or `never`: see [[CMCP layout packs]] |
| `cmcp_origins` | unset | more places packs may come from (`https://host[:port]`, separated by blanks); the game's own host is always allowed |
| `cmcp_wait` | 3 | seconds a game that stays silent after GMCP comes on is given before the client stays a text client |
| `cmcp_key_focus` and the other key variables | Tab, F3, F4, F6, Alt-, Alt-. | the keys: [[CMCP keys and commands]] |
| `cmcp_debug` | unset | any text: show protocol diagnostics as `% cmcp:` lines |

"theme" in the default column means the chosen theme's own value is used. `cmcp`, `cmcp_pack_consent` and `cmcp_origins` are read by both clients; the others are wpmu's.

`/cmcp width`, Alt-, and Alt-. change `cmcp_text_width` and remember the width in the `cmcp` folder of your data folder, next to the packs.

With `cmcp_mouse` on, your terminal's own text selection needs Shift (Option in iTerm and Terminal.app). Two more variables, `cmcp_dev_loopback_http` and `cmcp_dev_tls`, are for people developing a game's CMCP support; leave them alone in normal use.

## Built-in screens or the extension (wpmu)

The protocol is the engine's either way; `enable_builtin_cmcp2` only decides who draws.

* `false` (the default): the cmcp-0.2 extension, a library wpmu downloads on first run or with `wpmu --fetch-libs` ([[Libraries]]). For that world, while CMCP is on, it is allowed to send the game's console commands. Scripts must be on for that world.
* `true`: the screens built into wpmu.

`/set enable_builtin_cmcp2=true` chooses for every world; `/worldset <world> enable_builtin_cmcp2=true` (or `=false`) chooses for one world and wins over `/set`. Either way, CMCP runs only in a world where the cmcp-0.2 package is installed and active ([[CMCP console protocol]]); the built-in screens are not a stand-in for a missing cmcp-0.2. The older setting `cmcp_client=native` or `=js` is still read, with a notice, and a saved `/worldset` line is rewritten in the new form.

## Reduced motion and fewer colours

With `cmcp_motion` off the log-view animation is instant, red alerts do not pulse and a hit does not shake the frame. On a terminal with fewer than 24-bit colours, wpmu maps each colour to the nearest one it has. `cmcp_ascii` on replaces every drawing character with a plain ASCII one.

## In the WaypointMU Client

| Preferences | what is there |
|---|---|
| Game interfaces, CMCP | whether games may draw consoles; the CMCP version a world declares; whether to accept interface packs (always, ask, never); screens for ship rooms, the turbolift and away teams; whether screens start switched off |
| Game interfaces, text | text view size (compact, balanced, large); console text position: automatic, beside the widgets or under them (automatic puts it beside them in a window 1100 pixels wide or more) |
| Game interfaces, look | the console theme: follow the ship, or a fixed one |
| Game interfaces, alerts | alert recolour, red alert pulse, alert on every screen, shake when hit: each follows the theme or is on or off |
| Sound & media | volume, a volume per category, mute, test sound, the sound era, your local sound folder |
| Accessibility | calm motion (console animations eased and 2.5 times slower); the system's reduced-motion setting is always followed |

A choice can be made for all worlds or for the world in front.

## See also

[[CMCP console protocol]], [[CMCP keys and commands]], [[/set and /unset]], [[/worldset]].

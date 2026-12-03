# CMCP in wpmu (the cell client)

CMCP is the CobraMUSH client protocol (spec: `~/mush/squat/cmcp/spec`): consoles, gauges, radar, a viewscreen and damage-control
screens carried inside GMCP, while the game stays a text game. wpmu is the **`cell` renderer class**: a terminal of 24-bit UTF-8 cells.
Protocol logic lives in the shared Go core (`github.com/itsnotyoutoday/cmcp/sdks/go`: frame, msg, data, session, pack, fetch);
wpmu adds only rendering, keys and platform glue.

A game that does not offer CMCP, or a wpmu with `%cmcp off`, is plain text as always. Nothing CMCP is sent before wpmu declared it.

## Layout and themes

This is primarily a text game: **the output stays big**. The default theme is `tng` (an LCARS-style frame; `%cmcp_theme plain`
turns the frame off and draws plain text widgets). On a built-in `std.*` screen the theme arranges the screen: a band of pictures
across the top (the viewscreen or schematic, the radar dish on the right), under it the framed **game output** on the left and a
column of data and pill buttons on the right, a switch column (decoration) down the left side, a title band at the top and a status
strip (hull, shields, core, lock, alert) at the bottom. A red alert recolours the frame and the controls. A pack screen is arranged
by the pack's own tree and its `layout.cell` hints. Rules the layout keeps: the output gets at least 45% of the height or 60% of
the width (tested at 80x24, 120x40 and 200x50), never less than 8 rows, rows restack or wrap when they do not fit, long lists
scroll, nothing is drawn on the text pane or the input line.

* **F3** (`%cmcp_key_log`, `/cmcp log`): the log view. The output grows to about 80% of the height and every other panel becomes
  one summary line. Press again to go back; remembered for the session.
* **F4** (`%cmcp_key_hide`, `/cmcp hide`, `/cmcp show`): the screen off. The text view gets the whole area, data keeps streaming,
  the same key brings the screen back. `%cmcp_start_collapsed on` starts with it off.
* `%cmcp_layout side` is an alternative arrangement (output on the whole left, widgets stacked on the right) for packs and built-ins.
* `%cmcp_ascii` (on, off, auto: on when the locale is not UTF-8) draws only ASCII.

Other themes are interpreted from the shared CMCP core's reference theme packs (their `cell` rendition), each with its own frame and
controls as well as its palette; `tng`'s frame is built into wpmu. `/cmcp themes` lists what is embedded and announced and which is
active. Making themes is the protocol's business (the CMCP specification and docs/CMCP-THEMES.md), not this client's.

## Screen menu

The left column lists **only the screens the current console may show** (the core's `UI.MenuScreens()`), the shown one marked with a dot
and the keyboard highlight with an arrow in reverse video. `/cmcp screens` lists ALL screens, with `man <console> to use` for the ones
another console provides. The choice is local (the server is not told) and ends on a console change, a ship hop or a disconnect.

## What you see

When a server puts you at a console (`man opera` on the Evennia PoC), the output area becomes the console screen: widgets around
**the real text pane**, which is never covered and keeps at least 4 rows and 30 columns (on a smaller terminal the screen steps aside
and the text pane takes everything). The status line and the input line are untouched. Row 0 of the screen is a header (title, ship,
`[read-only]`, the key hint, short notices).

Screens: the built-in `std.operations`, `std.power`, `std.damage`, `std.sensors`, `std.tactical`, `std.helm` (and `std.transporter`
when the core provides it), or a layout pack's screens (`fspace-klingon/tactical`) after the pack was fetched, verified and
allowed. Until a pack is usable the built-in screen of the same console is shown (spec 16.6).

Widgets (all core widgets): textport, label, bar, bar-list, list, table, gauge, graph, button, toggle, slider, helm-controls (a pack's joystick resolves to it), radar,
schematic (a sprite rasterised into half-block cells; damage zones tinted from `Space.Damage.Stat`, glows from power), viewscreen
(starfield and contacts in view, effects for fire/hit/destroyed), contact-picker, team-assigner, group-picker, and simple versions
of the later-edition widgets (log, sector-map, portrait, pad-diagram). `scope` falls back to `radar`; `lights` is not drawn.

## Keyboard (keyboard first)

The input line always works and is never taken over. The screen has **focus mode**, made of **areas** in reading order: the SCREEN MENU
(the left column), then the screen's panels; the input line is outside. wpmu's own status line (the row above `(world) ... time`,
the same in every theme and layout) always names the area and the keys valid there (spec 6.12.2), and shows a pending pack question.
`/cmcp keys` prints this table.

| where | key | action |
|---|---|---|
| input line | **Tab** (empty line) or **F2** | enter focus on the **screen menu**; with text in the line Tab stays tf's completion |
| input line | **Shift+Tab** | enter focus on the **last panel** |
| anywhere | Tab / Shift+Tab | next / previous area or panel (wraps) |
| anywhere | **Esc** | step out to the input line (so does a printable key the area does not use; it is then typed) |
| MENU | Up / Down | move the highlight through the available screens (wraps) |
| MENU | Home / End / PgUp / PgDn | first / last / 5 up / 5 down |
| MENU | **Enter** | open the highlighted screen and move into its first panel (a locked one says `man <console> to use`) |
| PANEL list/table | Up / Down | move the row (never leaves the panel: use Tab) |
| PANEL | Left / Right | tabs, buttons in a row, sliders (and radar contacts, helm values) |
| PANEL | Enter | activate (a button's click, the row's select) |
| PANEL | an **underlined letter** | press that button or toggle |
| anywhere in focus | `[` `]` `1`-`9` | quick aliases: previous / next / n-th screen (not advertised in the header) |
| anywhere | F3 / F4 | log view / screen off (work from the input line too) |
| scroll the history | wheel, **PageUp / PageDown** | scrolls the game-output history (with the keyboard on the input line); the frame, strips, notice and hint rows never move; the hint row says `SCROLLED BACK n lines`; new output does not drag the view, scrolling down or typing returns to live |
| alert control | **F5** or **Alt+A** | open the alert chooser on the next level (green > yellow > red); Left/Right choose, Enter sends `alert.set` and echoes `alert red`, Esc cancels. A console that may not set the alert gets `man <console>` as a hint |
| close the screen | **F6** (`%cmcp_key_close`) or `/cmcp close` | tells the game (`Cobra.Context.Close`) and waits for its answer: a console is unmanned, a special room or the generic ship room is hidden for the visit; wpmu never hides the screen itself, a refusal or silence shows an error notice. While a pack question is pending F6 refuses it instead |
| pack question | **F5 / F6** | only while a pack question is pending (`%cmcp_pack_consent ask`): allow / refuse; also `/cmcp pack allow|deny` |

A control with `hold_ms` (the transporter's energize) takes its key **three times within two seconds** (a terminal has no key
release). Shift-Arrow and Alt-Arrow are never bound (terminals and tmux swallow them). Every action is also a typeable command
and echoes it. Rebinding: `%cmcp_key_focus` sets the key that enters focus mode (`^I` default, `F2`, `^[OQ`, any control letter
`^X`); or leave it and use the engine's own key bindings: `/bind ^[OS = /cmcp focus`. **Mouse: wpmu has none** (the spec makes it
optional; `Hello.input.mouse` is never claimed by wpmu).

The helm has **no joystick** in wpmu: the pack's `joystick` resolves to the core widget **helm-controls** (heading with step,
speed, warp, engage, stop, course to the selected contact, dock, undock), each of which sends the ordinary command.

A click is a command: pressing a button sends the verb to the server exactly as the typed text would, and wpmu echoes the equivalent
text as a client-generated line (`cmcp> dmg assign 3=Port_Nacelle`). A refused command shows the server's hint (and the
`hint_cmd` to try) in the output. Buttons whose verb the console may not send are dimmed; in a read-only console (the ship is on
AI, someone else took the console) nothing is offered.

## Commands

```
/cmcp [status]            handshake state, server, ship, console, screen, subscriptions, command counts
/cmcp packs               layout packs for this world, their state, the cache
/cmcp pack allow|deny [id] answer a consent prompt
/cmcp screen [id]         say which screen is shown; with an id (std.damage, pack/screen) show it locally
/cmcp send <verb> k=v ... send a catalogue verb like a button would (validated, echoed)
/cmcp keys                the keyboard table
/cmcp screens             every screen and which console provides it
/cmcp focus               toggle screen keys (F2)
/cmcp on|off              set %cmcp (new connections); off also ends CMCP on the foreground connection
```

## Settings (ordinary variables)

| variable | default | meaning |
|---|---|---|
| `%cmcp` | on | declare `Cobra 2` (CMCP protocol 2) to servers |
| `%cmcp_wait` | 3 | seconds to wait for a game that stays silent after GMCP came on, before saying wpmu stays a plain MUD client |
| `%cmcp_key_focus` | `^I` (Tab) | the key that enters the screen (see Keyboard) |
| `%cmcp_layout` | auto | `side` stacks the widgets in a right-hand column |
| `%cmcp_key_log`, `%cmcp_key_hide` | F3, F4 | the log view and the screen-off keys |
| `%cmcp_start_collapsed` | off | start with the screen off |
| `%cmcp_ascii` | auto | ASCII-only drawing |
| `%cmcp_screens` | on | draw console screens (off: protocol and data only, for scripts) |
| `%cmcp_theme` | (unset: the ship's theme, else `tng`) | a theme name from `/cmcp themes`, or `plain` (no frame, colours left to the terminal); setting it fixes the theme (see `%cmcp_theme_mode`) |
| `%cmcp_room_screens` | off | `on` draws a screen for the ship's rooms (bridge, corridor, docking port, away); off (the default) keeps the text as the view and shows a yellow or red alert as a glowing border round the output; a manned console always draws |
| `%cmcp_level` | 3 | the most wpmu draws: 3 full console look, 2 plain widgets, 1 text only. The game can also cap a screen (it never draws richer than the game allows); the lower of the two wins |
| `%cmcp_theme_mode` | ship | `ship` follows the ship's suggested theme (console, ship, screen); `fixed` keeps `%cmcp_theme` (`%cmcp_ship_theme on` is the old spelling of `ship`) |
| `%cmcp_textport` | balanced | the output's size: `compact` (~20%), `balanced` (~35%), `large` (~50%); F3 expands to ~80% |
| `%cmcp_motion` | on | `off` makes the F3 animation instant |
| `%cmcp_dev_loopback_http` | off | DEVELOPER ONLY: accept an http:// pack origin when it is loopback, equals the origin this connection's Welcome announced, and the game host is loopback (never set in release builds) |
| `%cmcp_bell` | off | ring the terminal bell for alerts (`red_alert`, `yellow_alert`, `proximity_warning`, `comm_beep`, `hail`) |
| `%cmcp_era` | tng | sound era; stored, unused (wpmu plays no sound) |
| `%cmcp_sounds_dir` | | local sound folder; stored, unused, never sent anywhere |

| `%cmcp_pack_consent` | always | `always`: packs and themes announced by the game's own origin are taken (hash, size caps, origin pinning and schema checks all stay; one quiet line says so); `ask`: the F5/F6 question once per pack; `never`: built-in screens only |
| `%cmcp_alert_recolour` | theme | `full` (the whole palette goes red/yellow), `edge` (only the frame edge, the alert segment and the title accent), `off`; `theme` = the theme's own (edge for romulan and ferengi) |
| `%cmcp_alert_pulse` | theme | red alert pulses (the alert roles go dim for 500 ms of every second); `on`, `off`, or `theme` = the theme's `alert_pulse` field; steady when `%cmcp_motion off` |
| `%cmcp_alert_ambient` | theme | the ship's alert edge shows on every screen aboard, rooms and away scenes included (spec 6.17.1): `on`, `off`, or the theme's `alert_ambient`; a `Cobra.Context` with `ambient:false` opts out. Only the edge is drawn (the `frame+hue` tint is not) |
| `%cmcp_hit_shake` | theme | a hit on your own ship jitters the frame and widgets one cell along the hit axis in 100 ms steps (spec 6.18); the text pane, notice row and hint row never move; steady with `%cmcp_motion off` |
| `%cmcp_text_width` | auto | the width of the game output in the side layout: `auto` (80 columns, the spec's cap) or a number. `/cmcp width <cols\|auto\|+N\|-N>` and Alt+, / Alt+. (`%cmcp_key_narrow`, `%cmcp_key_widen`) change it by 4 columns and remember it in `~/.wpmu/cmcp/prefs.json`. Limits: 40 columns, and what leaves the widget column 40; the notice line says which limit was hit. TinyFugue's `/wrap` is untouched |
| `%cmcp_mouse` | on | while a CMCP screen is up, ask the terminal for mouse reports (xterm 1000 with SGR 1006) so the wheel and trackpad scroll: over the game-output pane (and a room's text area) the scrollback by 3 lines a notch, over a list, table or log that widget. **Trade-off:** while mouse reporting is on the terminal's own text selection needs Shift (Option in iTerm and Terminal.app). Reporting is switched off again when the screen goes, on quit and when suspending; a terminal that sends no mouse events changes nothing |
| `%cmcp_origins` | | extra allowed pack origins (`https://host[:port]`, space separated); the game host is always allowed |
| `%cmcp_debug` | | non-empty: show protocol diagnostics as `% cmcp:` lines |

wpmu plays **no audio**. It does not claim to in `Hello.audio`, so a server sends it no `Sound.*`. **Deliberate deviation:** with
`%cmcp_bell on` the bell also rings for the alert `Cobra.Event`s (red/yellow alert, proximity, comm, hail), because a client without
audio would otherwise never hear about them; spec 9.9 only names `Sound.Play`. `Sound.Play` of the bell events rings it too.

## Ship rooms

Every ordinary room aboard a ship shows `std.shiproom` (context `room:shiproom`, priority 35): the status strip (ship, class, alert,
hull, shields), the room name (`$ctx.name`, also the frame's title) and the text, in the ship's theme, so the alert edge, the pulse, the
hit shake and the notice row are there in corridors too.

## Notice line

The top row of the CMCP screen, in every theme, shows one transient line: `Downloading Romulan theme pack...` is replaced in place by
`Downloaded Romulan theme pack` (it lingers about 5.5 s; a failure 8 s; other notices 5 s), `Accepted interface pack X 1.0.0 from
host`, command errors and hints. A newer notice replaces the visible one once it has been up 1.2 s (a short queue keeps quick events
readable). The alert is also said in words (`RED ALERT`) at the right end of the hint line, whatever the theme does with colour.

## Packs, cache, consent

`Cobra.Welcome`/`Cobra.Console` announce a pack; the shared `fetch` package gets it (inline chunks, or HTTPS from the announced
origin only, which must be the game host or one in `%cmcp_origins`), checks the SHA-256, parses it whole-or-nothing and caches it
under `~/.wpmu/cmcp/packs` by (game host, hash). With `%cmcp_pack_consent always` (the default) it is taken without a question and one line says so. With `ask`, the **first use of a pack asks** (a line in the output and the status line; answer with F5 / F6 or `/cmcp pack allow|deny`; a question belongs to the ship that announced the pack and is dropped on a ship hop); the answer is remembered per (host, pack id) in
`~/.wpmu/cmcp/consent.json`, as are trust-on-first-use signature keys. A pack with an invalid signature is rejected, never offered.
Any failure keeps the built-in screens and the session running.

## Architecture

* `internal/client/cmcp.go`: one `session.Client` per connection, fed from the gmcp handler (`Cobra 2` is added to
  `Core.Supports.Set` by the handler when the connection's environment says so), output written back through the handler,
  notes turned into output lines; `cmcp_cmds.go` the `/cmcp` command and settings; `cmcpscreen.go` the screen and keys;
  `cmcppacks.go` the pack flow.
* `internal/cmcpui`: bound tree in, cells out (`Draw`), widget key handling (`Frame.HandleKey`), themes. Knows no protocol.
* `internal/ui`: a `Surface` (a drawn grid plus the rectangle of the text pane) replaces docked panels while a screen is shown.
* The expression language, binding, actions and pack validation are the core's (`pack.Bind`, `Node.Perform`); wpmu never evaluates an
  expression itself.

## /restart

After `/restart` the new process has no CMCP state, so it declares afresh on every carried connection (`Core.Supports.Remove` then
`Set`, which a server treats as a new offer) and the server answers with a full handshake, the console and snapshots.

## Squatter peers (what workstream W needs)

Not done here: the local direct connection is the one wired. For a squatter that holds the connection and serves wpmu as a peer the
SWP `cmcp` extension must (a) deliver game GMCP frames to the peer unchanged tagged with the connection id, (b) accept frames from
the peer, with `Cobra.Cmd` ids rewritten by `session.IDMap`, (c) carry the peer's capability announcement so the squatter builds the
combined `Cobra.Hello`, (d) replay cached `Welcome`, `Cobra.Console`/`Cobra.Context` and full snapshots to a late peer. wpmu-side, the
`session.Client` is created per connection from a frame source; a peer would create it from the SWP stream instead of from the
telnet handler (`cmcpOption`/`cmcpReceive`/`cmcpPump` are the three seams).

## Tests

`internal/client/cmcp_test.go` (handshake through the core's `session.Server`), `cmcp_screen_test.go` (every built-in screen on the
spec's example data as goldens in `testdata/golden`, keyboard operation, read-only, tiny terminal), `cmcppacks_test.go` (consent,
inline delivery, cache, refusal, hostile packs). `go test ./internal/client -run Cmcp -args -update` rewrites the goldens.
To look at a screen: run with `WPMU_DUMP_DIR=dir` and render with `go run ./cmd/vtdump -w 120 -h 40 -png out.png dir/damage.bytes`.

## Two clients: native and js

CMCP 0.2 runs through the cmcp-0.2 JavaScript extension from waypointmu-libs by default. wpmu's built-in Go client is
still there: `/set enable_builtin_cmcp2=true` switches every world to it, and `/worldset <world> enable_builtin_cmcp2=true`
(or `=false`) chooses for one world, over the global setting. The setting is read when a connection's GMCP comes on.

The extension is a library, not part of the program: the first run offers to download it (with tf-lib, wpmu-ui and
mudlet-lua) and `wpmu --fetch-libs` installs it under `~/.wpmu/libs`; the release archive and the packages carry a copy, and
`make run` uses the repository's pinned copy (`WPMU_SCRIPTLIBS=testdata/libs`). When it is not installed, a connection that
would use it uses the built-in client instead and says so in one line (`% cmcp-0.2 is not installed, so <world> uses wpmu's
built-in CMCP client ...`); CMCP is not switched off. With `/scripts off` for the world the extension does not run and CMCP
stays off there. A game answers the gate at once, usually before the extension has loaded: GMCP that arrives while it loads is
held back from the GMCP layer and fed, in order, once it has. As with the built-in client, the extension may download from the
world's host and from the address the connection reached (a world opened as `localhost` announces `http://127.0.0.1:...`),
and over plain http when the game runs on this machine.

The old setting `cmcp_client=native|js` is accepted once: a saved `/worldset <world> cmcp_client=...` line is mapped to
`enable_builtin_cmcp2` (native is true, js is false) with a one-line notice and `~/.wpmu/worldsets.tf` is written back in
the new form; an old `/set cmcp_client=native` in an rc file is read the same way, with a notice once per run.

The extension's windows are drawn by waypointmu's front/tui head into the same screen area; wpmu's text view is
the window manager's console and stays wpmu's own. While CMCP is on, the extension holds automatic per-world grants for
`gmcp:Cobra`, `gmcp:Sound`, `gmcp:supports`, `net:<the game's host>` and every data package its game's definition declares;
they are recorded as automatic and revoked when CMCP goes off or the connection ends.

The extension draws the same console look as the native client: the screen is framed by the theme's chrome (the CMCP
reference themes tng, klingon, romulan and ferengi are window-manager themes extending LCARS, with the native frame's geometry;
the ship's suggested theme is shown and a red or yellow alert recolours it), with a title band (screen, ship, contexts, alert,
`TAB: SCREEN KEYS`, the notice), a status strip (hull, shields, core, lock, alert) and a column of screens. front/tui draws
every `cmcp.*` widget in the native text forms and lays a CMCP window out with the native arranger; the game text goes where
the pack's textport is, framed as GAME OUTPUT. `/cmcp screen <id>` shows another screen of the console (a local choice).
Both clients send the same bytes: wpmu holds `Cobra 2` for the extension from the start (it is in `Core.Supports.Set`),
the extension's `Cobra.Hello` is the native one (the CMCP Go SDK's member order, `wpmu` and its version as the client,
`max` 65536, four frames a second, no optional widgets, no audio, the themes and `%cmcp_theme`), and `Cobra.Cmd` arguments go
in sorted order.

`internal/client/cmcp_parity_test.go` replays a real session (testdata/cmcp/session-ops-native.ndjson, recorded from the
reference Evennia game with `$WPMU_GMCP_RECORD`) through both clients and checks, with and without `-race`:

* **Bytes sent**: every GMCP message, in order, identical (`testdata/cmcp/parity-sent.txt`), the damage-team order included:
  the native run sends it with `/cmcp send`, the js run shows the damage-control screen and presses its team-assigner
  (`Client.JSPress`, the same event a press makes) with team 3 to Port_Nacelle.
* **Drawn screen** (160x48, console manned): by content, with an explicit tolerance. Decoration glyphs (block elements, box
  drawing, pill ends, markers) and where a phrase stands are not compared; every other phrase must be on both screens except
  these two, listed by name in `screenTolerance`: the **screen menu's entries** (the native column lists the core's catalogue
  screens the console's data allows, the extension the pack's screens for this console; both show OPERATIONS and DAMAGE CO…),
  and the **native keyboard model** (its hint row `INPUT - Tab or F2 ...` and the `N HIDDEN: F3 LOG, F4 OFF` band segment: the
  extension's screen keys are front/tui's, Tab, Esc and Alt-;, with no F2 to F6). Each client's screen is also a golden
  (`parity-native-screen.txt`, `parity-js-screen.txt`).
* **Grants**: the automatic grants (`parity-js-grants.txt`) and their revocation by `/cmcp off`.

Under `-race` the replay waits four times longer and the test client sets `script_deadline` 4000, `script_soft_deadline` 400 and
`script_load_deadline` 20000 for itself (the player settings; the defaults are unchanged): parsing and checking the 365 KB
layout pack runs past the default 1 s handler limit when QuickJS runs under the race detector.

Still different (not compared): the screen menu as above; on the damage screen the schematic column (`cell.order` 0) comes
after the teams column, because cmcp-0.2's translate and waypointmu's ui treat order 0 as absent; per-widget state the native
renderer keeps (list cursor and scrolling, graph history, the team-assigner's second step) is not kept by front/tui; colours
approximate the native theme gradients; pictures (radar dish, viewscreen, schematic sprites) are simple text forms.

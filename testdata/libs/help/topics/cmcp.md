---
title: CMCP console protocol
topics: cmcp, console-protocol, consoles, cobra
section: Console protocol
order: 10
---
# CMCP console protocol

CMCP is the console protocol of CobraMUSH, a space-game MUSH. It lets a game describe **consoles** (a helm, sensors, power and damage control, tactical and so on) with gauges, radar, tables and buttons, and keep them filled with live data. It travels inside GMCP, the data channel many games already use. The game stays a text game: you can still read and type everything, and a client that does not understand CMCP simply ignores it.

Both WaypointMU clients speak CMCP. The protocol itself (the handshake, the data, the commands, fetching packs) is handled by the engine the two clients share; each client then draws the consoles its own way:

| | wpmu | the WaypointMU Client |
|---|---|---|
| drawn by | the cmcp-0.2 extension, or screens built into wpmu | the cmcp-0.2 extension |
| looks like | coloured text cells in the terminal | graphical consoles above the output |
| operated with | the keyboard | the mouse and the keyboard |
| sound | none (the terminal bell, if you ask) | sound events, from your folder or the game |
| settings | variables (`/set cmcp_...`) and `/cmcp` | Preferences, Game interfaces |

The cmcp-0.2 extension is one of the [[Libraries]] both clients download on first run; see also [[Extensions]].

## Do I have to do anything?

No. CMCP is offered to any game that turns GMCP on, and nothing CMCP is sent before the client has declared it, so a game that does not use it looks exactly as before. If the game stays silent for a few seconds after GMCP comes on, the client says once that it is staying an ordinary text client.

To turn CMCP off:

* in wpmu, `/cmcp off` (for connections opened from then on; it also ends CMCP on the connection in front), or `/set cmcp=off` in your startup file;
* in the WaypointMU Client, untick **Let games draw their consoles from protocol data** in Preferences, Game interfaces (it applies from the next connection). The same tab has **CMCP version**, the one edition a world declares: the default (2), or 1 for an older game. The world editor has the same choice for one world.

`/set cmcp=off` works in the WaypointMU Client too, because both clients read the same variable.

CMCP 0.2 is a package you install: `/package install cmcp-0.2` downloads it (asking first) and turns it on for the world you type it in (`-g`: every world). Until it is installed and active for a world, neither client tells that game it speaks CMCP, so the game sends no consoles and is shown as text; a world whose game is CobraMUSH says so once. `/package -e cmcp-0.2` and `/package -d cmcp-0.2` turn it on and off for a world, at once on a connected one; `/package autoadd cmcp-0.2 all` (or `off`) for every world. Anyone who had cmcp-0.2 before keeps it in every world where it ran. The extension runs as a script, so switching scripts off for a world with `/scripts off` also stops its consoles.

## What you see

When you take a console in the game (for example with `man opera`), a console screen appears:

* the game's own **text** stays on screen and is never covered;
* the **input line** is never covered either, so you can always type;
* a row at the top shows the screen's title, the ship, whether the console is read-only, a key hint and short notices;
* the game's data is shown in widgets: bars, gauges, lists, tables, a radar dish, a schematic of the ship with damaged parts tinted, a viewscreen with a star field and contacts, buttons, toggles and sliders.

Built-in screens cover the usual consoles: operations, power, damage, sensors, tactical and helm. A game can also send its own **layout pack** with extra or different screens, which the client fetches and checks before it shows them: [[CMCP layout packs]]. Until a pack is usable, the built-in screen of the same console is shown.

A **screen menu** lists the screens your current console may show. Picking one is a local choice: the game is not told, and the choice ends when you change console, hop to another ship or disconnect.

### In wpmu

The console screen takes the output area. It is a frame with a band of pictures along the top, the framed game output on the left and a column of data and buttons on the right; the `plain` theme drops the frame. The output pane keeps at least 45% of the height or 60% of the width, and never less than 8 rows; on a very small terminal the console steps aside and the text takes the whole area. The status line and the input line are untouched. Rows that do not fit wrap or stack, and long lists scroll. F3 gives a log view with the output at about 80% of the height, and F4 hides the screen while the data keeps flowing. See [[CMCP keys and commands]] and [[CMCP settings]].

### In the WaypointMU Client

The screen is drawn above the output with a **splitter** between them: drag it to give the text more or less room, and the client remembers your choice. The text view has three sizes (compact, balanced, large); **LOG** expands the text beside the screen and **SCREEN OFF** gives the window back to the text. Buttons are clicked. Themes follow the ship or the console by default, so a Klingon ship looks Klingon; you can fix one in Preferences. On red or yellow alert the console recolours and pulses, and a hit shakes the frame (never the text or the input line); each effect can follow the theme or be on or off, and calm or reduced motion tones it down.

## Sound

CMCP sends sound **events** (`red_alert`, `phaser_fire`, `hail_incoming` and so on), not audio files.

* The WaypointMU Client plays each event from your own sound folder (Preferences, Sound & media, Local sound folder; it is only ever read), else from the game's sound pack, else the bell. Only the tab in front is heard. Sound & media has the master volume, a volume per category, mute and **Test sound**; a single world can be muted too.
* wpmu plays no sound and tells the game so. With `/set cmcp_bell=on` it rings the terminal bell for red and yellow alerts, proximity warnings, comm beeps and hails.

## A click is a command

Pressing a button sends the same command the game would get if you typed it. wpmu shows it as a line such as `cmcp> dmg assign 3=Port_Nacelle` in your output. A refused command shows the game's explanation and, when it has one, the command it suggests instead. Buttons your console may not use are dimmed; on a read-only console (the ship is on automatic, or someone else has the console) nothing is offered.

## Limits

* wpmu has no mouse support for controls: the keyboard does everything. While a console is up the mouse wheel scrolls the output and lists.
* The helm has no joystick; its heading, speed, warp, engage, stop, course, dock and undock controls each send an ordinary command.
* After wpmu restarts without dropping connections, it starts the CMCP exchange again with each game, which answers with a full set of data.
* CMCP needs the client's own connection to the game: it is not passed on to a remote client.

## Compatibility

CMCP is not part of TinyFugue. Scripts can still read a game's GMCP data in the usual way: [[Protocol functions]].

## See also

[[CMCP keys and commands]], [[CMCP settings]], [[CMCP layout packs]], [[Telnet and game protocols]], [[client]].

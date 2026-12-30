---
title: The world form and manager
topics: world manager, world form, addworld form, /listworlds -g
section: Commands
order: 110
only: tui
---
# The world form and manager

wpmu has two boxes for keeping your worlds without typing their definitions: the form, which `/addworld` alone opens, and the manager, which `/listworlds -g` opens. Both need visual mode (they are drawn over the output); with arguments, without visual mode, or run by a script (a macro, a trigger, `$(...)`), `/addworld` and `/listworlds` are exactly the TinyFugue commands.

## The form

```
╭─ Add world ─────────────────────────────────────╮
│ Name       Cave                                 │
│ Host       cave.example.org                     │
│ Port       4201                                 │
│ Character  bob                                  │
│ Password   ••••••••                             │
│ Type       tiny                                 │
│ Game type  ‹ auto ›                             │
│ Group      Caves                                │
│            [ ] TLS (encrypted connection)       │
│            [x] Save to worlds.tf                │
│                                                 │
│  Add    Cancel                                  │
╰─────────────────────────────────────────────────╯
```

* **Name** may not contain blanks or start with `(`. **Host** and **Port** go together: both or neither.
* **Character** and **Password** log you in when the world connects (the password is shown as dots).
* **Type** is the world's login style, as `/addworld -T` takes it: `tiny` (and empty) sends `connect name password`, `lp`, `diku`, `aber` and `lpp` send them on two lines, `telnet` waits for prompts.
* **Game type** is wpmu's per-world `game_type` (see [[Game type]]); Left and Right (or Space, or a click) choose.
* **Group** is the group World managers list the world under (`/worldset world group=...`); optional.
* **TLS** is `/addworld -x`.
* **Save to** writes the world to your world file (the file `WORLDFILE` names, which wpmu reads at start) at once: its line is replaced, or added at the end; the rest of the file stays as it was. The line is the one [[/saveworld]] writes, so TinyFugue reads the file too.

Tab and Shift+Tab (or Down and Up) move between the fields, Space ticks a box, Enter adds the world, Esc cancels. The usual editing keys work in a field: Left, Right, Home, End, Backspace, Delete, Ctrl-U clears it. A click puts the cursor in a field or presses a button. When something is wrong the form says so on its last line and keeps what you typed.

## The manager

`/listworlds -g` lists your worlds (name, type, address, character; a dot marks those you are connected to) with buttons for what you can do:

| key | button | what it does |
|---|---|---|
| Enter, `c` | Connect | connect to the selected world and close the manager |
| `a` | Add | open the form for a new world |
| `e` | Edit | open the form with the selected world (a connected world can be renamed: it stays connected) |
| `d`, Delete | Delete | delete the selected world, after asking (Cancel is the default) |
| `s` | Save | write every world to your world file, as `/saveworld` does |
| Esc, `q` | Close | close the manager |

Up and Down (or the wheel) choose a world, Page Up and Page Down page, Tab moves to the buttons. A double click on a world connects to it. Deleting changes only this session until you save; adding or editing with **Save to** ticked updates the file at once.

## Your worlds on other screens

With the remote relay on (`/relay on`), every WaypointMU Client attached to this wpmu shows these worlds as a relay group in its World manager, with their groups and game types, and sees each change at once: one you make here (the form, the manager, `/addworld`, `/renameworld`, `/unworld`, `/worldset world group=...`) or one an attached window makes. A window paired as admin may add, change, rename and delete them; each such change prints one line here saying who did what, and with `squatter_world_save` on (or when that window asks) the world's line in your world file is rewritten. See [[Squatter]].

## See also

[[/addworld]], [[/listworlds]], [[/saveworld]], [[/connect]], [[Worlds]], [[Mouse, copying and tmux]]

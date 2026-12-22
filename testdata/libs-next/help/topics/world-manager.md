---
title: The World manager
topics: relay group, relay groups, local groups, relay worlds, shortcut, shortcuts
section: Start here
order: 41
only: gui
---
# The World manager

The World manager (Ctrl-O, Cmd-O on macOS; `/listworlds` typed alone or `/listworlds -g`) is the one place for your worlds and your relays. Its list is one tree:

```
Local
  Fantasy            your groups of this computer's worlds
    Hogwarts MUSH
  Sci-Fi
Nexus                a relay: the worlds defined on it, live
  Star Trek          the relay's own groups
    startrekkin      (a dot: connected on the relay)
  Ungrouped
    dune
```

* **Local** holds the worlds of this computer, in the groups you made. Choose one to edit it on the right; a double click connects.
* Each **relay** you paired is a group of its own, named as you paired it, with its state beside it. Inside it are the worlds defined on the relay, in the relay's own groups, read from the relay and kept current: a world added, changed, renamed or deleted there, by the relay's terminal or by another window, changes here at once.
* **New group...** asks **Local** (a name for a new group of your worlds) or **Relay** (pair a relay; below).
* **Search worlds** filters both.

## Pairing a relay

A relay is a wpmu that keeps your worlds connected while this window is closed: `wpmu --headless` on a server, or a wpmu with its relay on (`/relay on`). Choose **New group...**, then **Relay**:

1. On the relay's machine make a pairing code: `/relay pair` in a wpmu terminal, or `wpmu --pair` beside a headless one. It prints the code and the TLS fingerprint.
2. Here choose the type (**wpmu**), give a name, the host and the port (10328 unless `squatter_port` was changed) and the code, and choose **Pair**.
3. Compare the fingerprint shown with the one the relay printed. Only if they are identical choose **Trust and pair**.

The relay is then a group in the list, and its sessions open as tabs. The cloud button at the end of the tab bar and **Relays...** in the Session menu open the World manager on a relay's group (on pairing a new one when none is paired).

## A relay's group

Choose the relay's name to see its settings:

* where it is, its state and its certificate's fingerprint;
* this device's **role** there: an **admin** device may change the relay's worlds; an **operator** connects and uses them; a **viewer** only watches;
* **Open new worlds on** the relay: a plain `/connect` and Quick connect then open worlds there instead of on this computer (`/connect -r` and `-L` still choose for one connection; see [[/connect]]);
* **Pair again...**: a new code, address or name; the relay keeps its place, its worlds and your shortcuts to them;
* **Reconnect** when the link is down, and **Forget this relay** (the relay keeps running its sessions; unpair this device there with `/relay unpair`);
* the settings every relay shares: reconnecting by itself after sleep or a network drop, and how TinyFugue relays show gagged lines. Keeping relay text on this computer and asking relays to compress the link are in [[Relay history and link compression]].

## A relay's worlds

A relay's world is the relay's own record (name, host, port, type, character, TLS, group and game type), so there is one source of truth for every window and the relay's terminal.

* **Connect** (or a double click) shows the world's tab when the relay holds it connected; otherwise the relay is asked to connect it (as `/connect -r`), and the game connection lives on the relay.
* As the relay's **admin** you can change it and **Save**, rename it (live: a connected world stays connected, and its tab follows the new name in every window), **Delete** it (not while it is connected), add one with **Add a world on** the relay, and drag one onto another of the relay's groups. **Save to the relay's world file** also rewrites its line in the relay's world file. A password is sent to the relay and never shown again. If the world was changed on the relay while you edited it, saving is refused: open it again to see it as it is.
* Without the admin role the editor is read-only: you can still connect.

## Shortcuts

A local group may hold a **shortcut** to a relay's world: choose the group under **Shortcut in** and **Add a shortcut**, or drag the relay's world onto a local group. The shortcut shows as `↗ world @relay`; connecting it opens the world on the relay. The world itself stays in its relay's group, and a rename on the relay renames the shortcut's target too.

Packages and scripts you install for a relay's world run on this computer and are filed under its address and relay (`host:port @relay`), not its name, so a rename on the relay never loses them. What the relay itself runs is managed on the relay.

## See also

[[/addworld]], [[/listworlds]], [[/connect]], [[Worlds]]

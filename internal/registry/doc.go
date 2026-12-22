// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package registry is the one owner of the session set and of the world index beside it
// (docs/design 35 and 36 in the waypointmu repository: one registry, every list reads it).
//
// Before it, wpmu kept the same facts in many places: Client.sessions (a name map that also held
// the attach aliases), Client.order, Client.wscreens, Client.fg, Session.squatID, and lookups in
// every list a player or a display could ask for. Each list built its own filter, so the "same"
// set differed by consumer, a rename could miss an alias, and a per-world store could be left
// behind when a world went away.
//
// What the registry holds:
//
//   - a Rec per session: an immutable id, the world id (or Bare: explicitly no world record, as
//     for an attached or a quick connect), the name label, the address, the kind (engine, attached
//     or pipe), the state, the squatter id, the script key, owner, holder and since;
//   - indexes by id, exact name, folded name, squatter id and script key, and creation order;
//   - the foreground session and each world's screen (a screen outlives its socket);
//   - a World index that mirrors the engine's world database (the client feeds it from the
//     engine's world events and before every list), with one folding function for names;
//   - one registration point for per-world stores (Store: keys, rename and drop callbacks), so a
//     rename or a delete cannot miss one;
//   - one enumerator per audience (Sessions and Worlds, with a Viewer): the socket list, widgets,
//     remote control, the doctor and the peer lists all read through them.
//
// The registry imports nothing of wpmu and nothing of the engine. The session object and the
// screen are type parameters; the client supplies them and the engine's events.
//
// Rules the architecture test enforces (internal/archtest): code outside this package and the
// files named there may not touch the old maps.
//
// Inventory of the structures this package replaces, as of the base commit cd29bf3 (harmony/integration2).
// Paths are under internal/client. Each number is a line that reads or writes the structure.
//
//	Client.sessions (name map; attach aliases are sessions[s.key])
//	  attach.go:301,303,311
//	  attachlocal.go:49,91,154
//	  buffer.go:149
//	  capture.go:69
//	  client.go:987
//	  devtools.go:138
//	  gametype.go:91,109,118,131
//	  gmcplayer.go:42
//	  gmcpplus.go:171,178,188,235
//	  gmcpplusrelay.go:40,131,142,173,181
//	  hosts.go:26,52,59,73,91,95,129,140,147,162,182,228,429
//	  jsstage.go:150
//	  luastage.go:352,418,443,532
//	  packages.go:105,129,141
//	  relayworld.go:25,38,46
//	  relayworlds.go:75
//	  remotectl.go:237
//	  remoteheads.go:174,190
//	  remoteinput.go:103
//	  restart_child.go:48,49
//	  restart_squatter.go:145
//	  restart_state.go:482,489,572
//	  session.go:134,157,347,651,652,655,656
//	  sessionhost.go:22,46,63,84,105,113
//	  tlscheck.go:78
//	  userwidgets.go:105,134
//	  worldrename.go:43,45,47
//
//	Client.order (creation order: SocketFacts, restart, doctor, squatSeed, squatSession)
//	  askbar.go:25
//	  attach.go:305
//	  capture.go:148
//	  client.go:385,391,766,867,908,920
//	  detach_server.go:643
//	  devtoolsui.go:775
//	  focus.go:33
//	  gmcpplus.go:223,389
//	  hosts.go:169,170
//	  luastage.go:346
//	  packages.go:124
//	  recallattrs.go:85,86,87,88
//	  remotectl.go:265,322
//	  remotetools.go:298
//	  restart_carry.go:117
//	  restart_child.go:28,73,86
//	  restart_squatter.go:89,150
//	  restart_state.go:213,573
//	  restart.go:90,233,282,333,368
//	  scope.go:91,117
//	  session.go:161,163,170,643,644,649
//	  squatter.go:242,531,716,1061,1067,1089
//	  wmhost.go:169
//	  wmode.go:81
//
//	Client.wscreens (a world's screen outliving its socket)
//	  attach.go:292
//	  buffer.go:123,373
//	  restart_state.go:185,186,191,472,565
//	  session.go:105,146,664
//	  worldrename.go:49,50,52
//
//	Client.fg (the foreground session; written in session.go and restart_state.go)
//	  addoncmds.go:117,118
//	  askbar.go:39,170,171
//	  attach.go:307
//	  boot.go:309
//	  buffer.go:467,468
//	  client.go:881,882,883,884,923,991,992,1021,1022
//	  devtoolsui.go:106,107
//	  emoji.go:44,45,52,55,56,57,61,62,121,194,195
//	  focus.go:162,163,174,175,482,485,489,490
//	  gmcpplusscr.go:109,256,259,358
//	  gpdrag.go:35,38
//	  hintbar.go:129
//	  hosts.go:101,104,130,174,396,427
//	  inputsize.go:38,41,46,66,67,79,80,87,88,89
//	  keys.go:152
//	  luastage.go:207,208
//	  mudletkeys.go:152,155
//	  mudletui.go:71,74
//	  packages.go:275,276
//	  panels.go:47,48,78,81,139
//	  pkgsettings.go:55,56
//	  remotectl.go:274
//	  remoteheads.go:174,194
//	  remotetools.go:226,227,228,229
//	  restart_state.go:210,211,482,498,499
//	  scriptinput.go:26,129,132,133
//	  session.go:123,126,166,167,645,672,675,678
//	  snapcmd.go:106,109,126,314,315,336,354,367,370
//	  snapui.go:30,33,180,183,282,294,310,474,550,659,660,768,771,772,781,1197,1240,1358,1382,1708,1760,1761,1766
//	  squatter_gtf.go:49,50,72,73
//	  widgetcmd.go:295,561,639
//	  wmel.go:205,208
//
//	Session.squatID (the squatter's id; written in squatter.go and restart_squatter.go)
//	  buffer.go:150,158,167,177,329,344
//	  capture.go:149
//	  gametype.go:158,159
//	  packages.go:106,125
//	  relayworlds.go:75,76
//	  restart_squatter.go:90,91,146,151
//	  session.go:88
//	  squatter_gtf.go:25,26,50,73
//	  squatter.go:248,261,264,278,306,310,320,321,326,333,337,338,343,344,349,350,357,364,372,375,402,403,410,413,532,574,590,624,630,717,1072
//	  worldrename.go:162,163
//
//	Session.key, the attach aliases and attachState.byID/names/open/gmcp
//	  attach.go:39,113,156,238,241,244,252,274,288,295,296,302,303,306
//	  attachlocal.go:45,55
//	  relayworld.go:30,31,38,39
//	  session.go:655,656,657
//
//	squatNew and the squatHost.Connect return path
//	  client.go:223
//	  squatter.go:280,281,604,607,622
//
//	restart state: sessionsSection, squatBind, reconnect records
//	  client.go:258
//	  restart_child.go:41,51
//	  restart_squatter.go:23,24,32,91,140
//	  restart_state.go:104,209,424,575,641
//
//	list and lookup consumers: SocketFacts, widgetHost.Worlds, relayBook, squatHost, rcHost, packageHost, managerWorlds, doctor, reap, worldRenamed
//	  hosts.go:168
//	  relayworlds.go:82
//	  remotectl.go:236,316
//	  session.go:642
//	  squatter.go:530,1050,1053
//	  userwidgets.go:103
//	  worlddlg.go:436
//	  worldrename.go:25
//
//	head input and layout messages, which name a session by world name only
//	  remoteheads.go:174,190
//
// Not migrated, and why: the squatter's own session registry (internal/squatter) keeps its
// ring buffers and per-device acks and is addressed by the squatter id this registry indexes;
// the multi-user bridge's sessions are mirrored in as read-only pipe rows (SyncPipes) and are
// never sockets a script can reach.
package registry

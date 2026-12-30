---
title: Who lists and finger
topics: mudwho, rwho.tf, /rwho, finger.tf, /finger
section: Library
order: 110
---
# Who lists and finger

TinyFugue's `rwho.tf` (`/rwho`) and `finger.tf` (`/finger`) are **not included** in WaypointMU's script library. The servers they
talked to are all but gone.

A script that used them can still open a connection of its own: define a world for the server with [[/addworld]], connect to it,
send the query, and switch back when the server closes the connection ([[Hooks]]).

## See also

[[/addworld]], [[/connect]], [[The script library]]

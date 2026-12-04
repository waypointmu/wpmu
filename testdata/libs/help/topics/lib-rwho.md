---
title: Who lists and finger
topics: mudwho, rwho.tf, /rwho, finger.tf, /finger
section: Library
order: 110
---
# Who lists and finger

Two small library files fetch information from other servers by opening a short connection, showing what comes back, and returning
you to the world you were in. Both are from an older Internet, and the servers they talk to are rare today; they are worth knowing
as examples of a script that opens its own connection.

## /rwho (rwho.tf)

```
/rwho [query]
```

Asks a "mudwho" server (a server that collected who lists from many muds) who is on, and shows the answer. With a query, the query
is sent to the server first (a mud name or a player name, depending on the server).

```
/require rwho.tf
/rwho
```

Loading `rwho.tf` defines a world called `rwho` pointing at the mudwho server the file was written for. That server is long gone. If
you know of another, define the `rwho` world again after loading the file:

```
/require rwho.tf
/addworld rwho who.example.org 6889
```

`/rwho` connects to the `rwho` world, sends the query, lets the server's answer show, and when the server closes the connection it
puts you back in the world you were in. The usual messages about switching to and from the `rwho` world are hidden.

## /finger (finger.tf)

```
/finger [user][@host]
```

Asks a finger server (port 79) about a user, or with only `@host`, who is logged in there. Without a host it asks your own computer.

```
/load finger.tf
/finger bob@example.com
/finger @example.com
```

`/finger` makes a temporary world named `finger@host`, connects, sends the user name, shows the reply, and when the server closes
the connection it brings back the world you were in and removes the temporary world. If the connection fails it cleans up the same
way. Few hosts run a finger server today.

`finger.tf` does not mark itself as loaded, so use `/load finger.tf` (`/require` would load it again each time, which does no harm).

## Details

* Both commands open an ordinary connection, so you see the usual connection messages, and `/listsockets` shows the temporary world
  while it is open.

## Compatibility

TinyFugue-compatible: these are TinyFugue's library files, unchanged.

## See also

[[/addworld]], [[/connect]], [[Hooks]], [[Worlds]], [[The TinyFugue library]]

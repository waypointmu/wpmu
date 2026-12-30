---
title: Connecting to a game
topics: connecting, connect-to-world, login, autologin, tls, ssl connections
section: Start here
order: 50
---
# Connecting to a game

To play, you connect to a game's host and port. You can do that once, or save the game as a [[world|Worlds]] and connect to it by
name, with the client logging you in.

## The quickest way

```
/connect game.example.org 4201
```

This opens a connection without saving anything. The game's greeting appears and you can log in by typing. The client forgets this
temporary world when the connection is gone (in the WaypointMU Client the tab stays until you close it).

In the WaypointMU Client, **Quick connect** (Cmd-N on macOS, Ctrl-Shift-N elsewhere) asks for the host, port, TLS and an optional
character and password. A good game to try is `startrekkin.net`, port `1701`.

## Save a world and connect by name

```
/addworld mygame Alice secret game.example.org 4201
/connect mygame
/saveworld
```

With a character and password in the world, the client logs in for you as soon as it connects. `/saveworld` keeps the world for next
time; see [[Worlds]]. In the WaypointMU Client you can do the same in the world manager (Ctrl-O, Cmd-O on macOS) and connect with a
double-click.

From a shell, wpmu connects as it starts:

```
wpmu mygame                    a saved world
wpmu game.example.org 4201     a host and port
wpmu -n                        start without connecting
```

wpmu connects only when you name a world or an address; `-n` stops even that.

## Logging in

When the world has a character and a password, the client logs in after it connects. How depends on the world's type:

| type | what is sent |
|---|---|
| none, or `tiny` | `connect <character> <password>` (a name or password with a blank in it is put in double quotes) |
| `lp`, `lpp`, `diku`, `aber` | the character, then the password, each on its own line |
| `telnet` | nothing: you log in yourself |

The login is done by `LOGIN` hooks in the library, so you can write your own for a game that wants something else. See [[Hooks]] and
[[/addtiny and the other world shortcuts]].

The WaypointMU Client also has a **login template** in the world manager: the lines to send, with `{name}` and `{password}` filled
in, a short pause between lines. For example:

```
{name}
{password}
```

To connect without logging in, use `/connect -l`. `/connect -q` logs in quietly: it hides the first lines the game sends while you
log in. In wpmu, `-l` and `-q` on the command line do the same for the world you name there.

## Encrypted connections (TLS)

Many games offer an encrypted port as well as a plain one. Give the world the `x` flag, or connect with `-x`:

```
/addworld -x mygame game.example.org 4202
/connect -x game.example.org 4202
```

### Certificates

Both clients check the game's certificate, so that nobody can pretend to be the game and read your password. TinyFugue never
checks it; this is a deliberate difference. Each world has one of three certificate settings:

| setting | what it does |
|---|---|
| `verify` (the default) | the certificate must be valid for the game's host name and signed by an authority your computer trusts |
| `pin` | trust on first use: the client remembers the certificate (its SHA-256 fingerprint) and refuses a different one later |
| `insecure` | no check: the connection is encrypted but could be intercepted; a warning is shown on every connection |

Many games use a self-signed certificate, which `verify` refuses. The client then does not just drop the connection: it shows the
certificate's SHA-256 fingerprint and how to accept it:

```
% The TLS certificate of mygame is not trusted: x509: certificate
    signed by unknown authority.
% SHA-256 fingerprint: 97:1D:90:4C:...:53:57
%   /worldset mygame tls=pin   (pin this certificate; a different
    one later is refused)
%   /worldset mygame tls=insecure
```

* In **wpmu**, `/worldset mygame tls=pin` pins exactly the certificate you were shown, then `/connect mygame` again.
  `tls=insecure` turns checking off; `tls=verify` (or `/worldset -r mygame tls`) goes back to the default and forgets the pin.
* In the **WaypointMU Client** a dialog shows the fingerprint with **Pin and connect**, **Connect insecurely** and **Cancel**. A
  saved world keeps the choice; change it later in the world manager under **Certificate** (verify, pin or insecure).

If you can, compare the fingerprint with one the game publishes, or ask its staff. When a pinned world's certificate changes,
the client refuses the connection with a warning that shows the pinned and the new fingerprint: the game may have renewed its
certificate, or someone may be intercepting the connection. Pin again only when you know which.

Pins are kept in `tls-pins.json` in the data folder, shared by both clients.

## Finding the kind of connection

You do not have to know what a port speaks. A game you add by host and port (`/connect host port`, Quick connect with TLS
unticked, or a world whose **Connection** is **Auto**) is tried with TLS, then plain text, and a port that stays silent is also
asked for a WebSocket. After connecting the client says what you got:

```
% Connection: TLS (encrypted).
```

A world you saved before, or one from `/addworld` without `x`, connects in plain text as before. If the port then says nothing for a
few seconds, or closes, and nothing of yours has been sent, the client asks it for TLS, and uses that when the certificate is
accepted.

* A certificate that is refused stops the connection. The client does not carry on without encryption.
* Choosing a kind (the `x` flag, the TLS box or **Connection**) is always followed.
* Only the ports you give, or the game announces, are tried.

The WaypointMU Client also keeps what it learned about a saved world: when a game announces a TLS port (MSSP) it checks it and uses
it from the next connection, and a world that has connected encrypted before, or that would send a saved password, is not taken to a
plain address by itself when its encrypted one fails (set **Connection** to **Plain** to do it anyway).

You can also paste an address wherever you would give a host and port:

```
/connect telnets://game.example.org:4202
/connect wss://game.example.org/telnet
/addworld mygame telnet://game.example.org:4201
```

`telnet://` is detected as above, `telnets://` uses TLS, and `ws://`, `wss://`, `http://` and `https://` are WebSockets. In the web
client the relay makes the connection and does the finding out.

## While connecting

The client prints what it is trying, then `Connected to mygame.` and the game's text. If the host name cannot be found, or the game
refuses the connection, the message appears in that world's window and the window stays so you can read it. A name with several IPv4
addresses is tried address by address; IPv6 addresses are used when the name has no IPv4 one.

When the game asks for a password and turns echo off, the client hides what you type: wpmu stops showing it, and the WaypointMU Client
turns the input line into a masked field. Lines that look like logins or password changes (`connect name password`, `@password ...`)
are not kept in the WaypointMU Client's history.

The client also speaks the telnet extensions games use: window size, terminal type, character set, end-of-prompt marks, compression
(MCCP version 2) and the data channels GMCP, MSDP and MSSP. See [[Telnet and game protocols]].

## Connection options

| option | what it does |
|---|---|
| `/connect -x` | use TLS |
| `/connect -l` | do not log in automatically |
| `/connect -q` | log in quietly |
| `/connect -b` | connect in the background and keep the current world in front |

[[/connect]] has the full syntax, and [[Connecting through a proxy]] covers firewalls and proxies.

## Text encoding

Games send text as UTF-8 or, if they are older, often as Latin-1. The WaypointMU Client finds out which: it uses the charset the game
negotiates (telnet CHARSET), else it detects it from the text. Each world's **Encoding** field is **Auto** by default; set it to a
specific charset (such as Latin-1) only for a game that sends legacy bytes and does not negotiate; it is then also the charset the
client prefers when the game offers a choice, though the game's offer can still force another. `/charset` shows what a connection
uses. See [[Characters and encodings]].

## After the connection

`CONNECT` hooks run when a connection opens; put the things you want done in every game there (see [[Hooks]]). When the connection
ends, the window or tab stays, and [[/reconnect]] connects again at the same address. See [[Worlds]] for working with several
connections at once.

See also: [[/connect]], [[/addworld]], [[Worlds]], [[Troubleshooting]].

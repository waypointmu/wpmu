# The wpmu relay

The relay is started with `/relay on` (the command is `/relay`; its settings are named
`squatter_*`, and `%relay` is a different setting). With the relay on, wpmu is the always-on session holder:
its clients, the WaypointMU apps and `wpmu /attach`, see its world connections, get their scrollback on every
(re)connect and type into them. What a client may run or change depends on its role. With the default
(`squatter=off`) there is no listener, no state directory and no work per line.

This is **one program**: there is no helper process and no local socket or pipe. The listener, TLS, pairing
and the wire protocol live in `internal/squatter`, inside the wpmu process, and reach wpmu's sessions, screens,
input path and engine through direct Go calls that are posted onto the engine Runner's goroutine like
every other event source.

## Quick start

In wpmu:

```
/relay on            start it; says which address(es) it listens on
/relay pair          print a one-time pairing code (lasts 5 minutes)
```

That is all: by default it listens on every interface (port 10328), so clients can connect to the
machine's public address, and `/relay on` prints the public, Tailscale and LAN addresses it found.
To start it every time, put `/set squatter=on` in your rc file (`~/.wpmurc`). `/relay`
alone shows the state, listen address and TLS fingerprint. To listen somewhere else, see
"Choosing the address" below.

Then pair a client with the code:

* **WaypointMU app:** in the World manager choose New group, then Relay (type wpmu), give a name, the host,
  port `10328` and the code, and choose Pair. The `Or paste:` line holds the address and the code together.
* **Another wpmu:** `/attach host[:port] code`.

There is no fingerprint to compare: the code proves the certificate (see "Pairing"). From then on the device
is remembered; the code is dead after one use.

## Variables

All ordinary tf variables. wpmu re-reads them after every command and every 250 ms, so a `/set`
(typed, from a macro, or sent by a remote admin) takes effect at once: the listener is restarted on
the new settings, connected clients are dropped (they reconnect and replay), **sessions and paired
devices are kept**. Switching `squatter=off` drops everything the relay held.

| variable | default | meaning |
|---|---|---|
| `squatter` | `off` | `on` starts the relay |
| `squatter_port` | `10328` | TCP port (`0` = any free port, see `squatter_addr`). |
| `squatter_bind` | `0.0.0.0` | address to listen on: every interface by default (the public address, Tailscale, the LAN). `127.0.0.1` keeps it on this machine; with `squatter_tls=off` the default is `127.0.0.1` (plain `ws://` is loopback only). Anything but loopback prints where it listens when it starts (see Security) |
| `squatter_local` | `off` | explicit opt-in: `on` also forwards the client's own text (messages, script errors, `/recall` output, command output, what triggers, hooks and scripts print) to remote clients as `system` lines; notes about this terminal (`termNote`: mouse, tmux, clipboard, panel keys) never go. Off: only the game's stream as the game sent it (see "What remote clients see") |
| `squatter_name` | the host name | the instance name announced in the welcome |
| `squatter_dir` | `~/.wpmu/squatter` | state directory (mode 0700): TLS key and certificate, paired devices, pairing codes |
| `squatter_tls` | `on` | `off` serves plain `ws://`, only allowed with a loopback `squatter_bind` |
| `squatter_cert`, `squatter_key` | unset | use this certificate and key instead of the generated one (both or neither) |
| `squatter_kind` | `tf` | only `tf` is supported: the relay announces kind `tf-squatterd` on `/tfsp`, which WaypointMU apps and `/attach` use. Any other value is warned about and ignored |
| `squatter_scrollback` | `20000` | entries kept per session for replay (memory only) |
| `squatter_max_clients` | `8` | simultaneous clients |
| `squatter_max_sessions` | `32` | sessions held; the oldest *ended* ones are forgotten first |
| `squatter_pair_ttl` | `300` | seconds a pairing code stays valid (10 to 604800); `/relay pair 30m` overrides it for one code |
| `squatter_pair_role` | `admin` | role given by `/pair` without an argument: `viewer`, `operator`, `admin` |
| `squatter_public_url` | unset | the `wss://` address clients reach the relay at, when a TLS proxy or a certificate the clients' systems trust stands for it (see "Behind a proxy"); `/relay pair` then prints it |
| `squatter_trusted_proxies` | unset | addresses or CIDR prefixes (comma separated) whose `X-Forwarded-For` is believed, for the lockout of failed attempts |
| `squatter_commands` | `on` | `off`: nothing a remote client sends is ever executed as a command (admin `tf.exec` and `/lines` become refused / plain text) |
| `squatter_restrict` | `file` | what code from a remote client may touch: `none` (everything, as the owner), `shell` (no shell: `/sh`, `/quote !`, pipes), `file` (also no file access: `/load`, `/log`, `/save`, `tfopen`, ...), `world` (also no new connections). The restriction follows the code: macros, triggers, hooks and timers a peer defines carry the peer's origin and stay restricted when they fire later; the owner at the terminal is never restricted. Applies at once; lifting it is the owner's choice (`/set squatter_restrict=none`). See the engine's origin documentation (`docs/engine/origins.md`) |
| `squatter_gtf` | `on` | `off`: never negotiate the wpmu extension ([SWP-GTF.md](SWP-GTF.md)); every peer is served as a plain client, without the extension |
| `squatter_naws` | `active` | which terminal width the game is told when several clients are attached: `active` (whoever last sent input: a peer or this terminal), `min`, `max` of all attached, or `local` (only this terminal, the behaviour before the extension). See "Shared control" below |
| `squatter_world_save` | `on` | `off`: a world edited by a peer is not written to the world file (it stays in memory until you `/saveworld`) |
| `squatter_zlink` | `off` | `on`: announce wire feature `zlink`; a client that offers it gets frames of 256 bytes or more compressed (per-message DEFLATE, binary WebSocket messages), everything else stays plain text. Off or not offered: the wire is byte-for-byte what it was. MCCP from the game is always inflated here regardless; the browser bridge (`relay_bridge`) has its own permessage-deflate and does not use this |

Output variables, written by the relay (set them yourself and they are overwritten):
`squatter_state` (`off`, `listening`, `error`), `squatter_error` (the reason), `squatter_addr`
(`host:port` actually bound), `squatter_fingerprint` (the TLS fingerprint, empty without TLS),
`squatter_peers` (clients connected now). A bad value in any variable prints a warning once and keeps
the default; a start failure (port in use, bad certificate) sets `squatter_state=error`, prints the
reason, and is not retried until a variable changes or you type `/relay on`.

## Commands

Account commands (`/online ...`, `/relay passphrase | address | cert`) are in "Through your account" below; those that change anything are refused to scripts and paired devices.

| | |
|---|---|
| `/relay` or `status` | state, address, fingerprint, name, directory, number of clients and sessions |
| `/relay on`, `off` | sets `%squatter` (and retries after an error) |
| `/relay list` | connected clients, paired devices (role, last seen, connected) and sessions held |
| `/relay who` | everyone attached (this terminal included): role, the world each views, who is typing |
| `/relay kick NAME` | disconnect a client by device name (the whole rest of the line: names with spaces work) or id prefix of 4+ characters (it may reconnect). Several different devices matching is an error that lists them: use the id |
| `/relay unpair NAME` | forget a paired device (same matching) and disconnect it |
| `/relay fingerprint` | print the TLS fingerprint |
| `/relay port N`, `bind ADDR`, `name NAME` | set `%squatter_port`, `%squatter_bind`, `%squatter_name` |
| `/relay pair [viewer\|operator\|admin] [time]` | a one-time pairing code, lasting `time` (`90s`, `5m`, `1h`; default `squatter_pair_ttl`):<br>`Pairing code:    ABCD-EFGH   (role: admin)`<br>`Valid until:     <time> (5m0s, single use)`<br>`Connect to:      wss://host:10328/tfsp`<br>`Or paste:        host:10328 ABCD-EFGH`. `/pair` is the same; from another shell, `wpmu --pair [role] [time]` |

`/pair` prints the code only to the person who ran it: it is not added to history or the log
(`/recall`, `/log`) and, when an admin client runs it through `tf.exec`, it comes back in the reply and
never enters a session's scrollback. **The same holds for everything `/relay` prints** (state, TLS
fingerprint, state directory, device names, ids and roles) and for the relay's own notices and audit
lines (start failures, world edits by peers, world file backups): they appear on your screen only, never in a
session's scrollback, which every paired device (viewers included) can replay. Codes are stored in `pairing.json` (0600) until used or expired.

Hooks (for scripts; enabled by wpmu, args are `device-name role`, the device name may contain spaces
so use `%{*}` or `%1`..): `SQUAT_PAIR` (a device was just paired), `SQUAT_CONNECT`,
`SQUAT_DISCONNECT`:

```
/def -hSQUAT_CONNECT = /echo -aB phone connected: %{*}
```

The hooks are an engine feature (`core:` commit "optional hook events SQUAT_CONNECT, SQUAT_DISCONNECT,
SQUAT_PAIR" in gtfparser, listed in its CORE-CHANGES.md); wpmu needs an engine that has them.

## Pairing

1. `/relay on`. wpmu creates `~/.wpmu/squatter/` (0700) and a self-signed ECDSA P-256 certificate
   (key 0600) the first time, and listens.
2. `/relay pair` prints a code (8 characters), its expiry and the address.
3. The client connects over TLS and runs a password-authenticated key exchange (OPAQUE, RFC 9807,
   ristretto255-SHA512, `github.com/bytemare/opaque`; the messages are in waypointmu `swp/wire/pake.go`)
   with the code as the password. The code itself is never sent. Both sides bind the exchange to the
   certificate the client sees, so something in between with its own certificate fails, and what it saw
   gives it nothing to guess the code with offline. On success wpmu registers the device's ed25519 key
   (`devices.json`) and consumes the code, and the client pins the certificate.
4. Later connections need no code: the signature proves possession of the key. `/relay unpair NAME`
   revokes a device immediately (its connection is dropped and a reconnect is refused).
5. Every attempt counts, against the address (five failures in five minutes lock it out for five
   minutes) and against the code (five tries burn it). A registered device is not locked out by others.

## Through your account

A relay on a wpmu signed in to Waypoint Online, with a relay passphrase set, is listed in the account. The player's other devices find it by name, ask the passphrase once, and get their own device key, as with a pairing code. Pairing codes work as before.

```
/relay on
/online login                        sign in on the website (/online login --code over SSH)
/relay passphrase                    asked twice in a box; wpmu --relay-passphrase for a headless relay
/relay address myhost.example.net    where devices reach it (optional on a LAN or VPN)
```

**Listed** only while all of these hold: signed in, passphrase set, not `/online disconnect`ed, the relay on, and it has an address. A relay stays listed when wpmu quits. The account holds the relay's id and name, its addresses, its certificate fingerprint and when it was last heard from; never the passphrase, a key or a certificate. The relay never receives the account's token, and the account service is never told the passphrase. Listing does not make a relay reachable.

**Addresses.** `/relay address <host[:port][/path]>` (`squatter_address`) is published as given; with no port it is the relay's own port, or 443 behind a proxy without `squatter_tls`. It is also the public URL (see "Behind a proxy"); `squatter_public_url` wins. Without it only a specific `squatter_bind`, or the Tailscale and private LAN addresses, are published: never a public address unasked.

**Passphrase.** OPAQUE (RFC 9807) with Argon2id. The relay keeps `passphrase.json` (0600) in `squatter_dir`, a record that proves a passphrase without holding it. The exchange is bound to the relay's certificate, or to its public name, so a relay that pretends to be yours cannot pass it on; it gets one guess each time you type the passphrase to it. Whoever steals `passphrase.json` can guess offline and can then pose as your relay, so use several words. Guessing online: 5 failures per address (an IPv6 /64) in 15 minutes, 20 an hour and 60 a day in all, kept across restarts; setting the passphrase again clears the count.

**Stopping.** `/relay passphrase off`, `/online disconnect`, `/online logout` and `/relay off` stop pairing from the account and unlist the relay. Devices already paired, and their connections, stay: `/relay list`, `/relay unpair <name>`. A new passphrase also keeps paired devices.

**Browsers (the web client)** need `/relay address` (or `squatter_public_url`), even on a LAN, and connect only with a certificate they trust for that name. Without the address they cannot pair; `/relay` and `/online status` say so. For the certificate, either:

1. `/relay cert chain.pem key.pem`. It is shown only to a client that asks for that name (SNI) with ALPN, as browsers do; apps keep being shown the relay's own certificate, so their pins hold. Renewed files are read again. The relay says at once if a browser would refuse it.
2. A TLS proxy in front (Caddy, nginx, `tailscale serve`) and only `/relay address`. The proxy must pass the WebSocket upgrade on `/tfsp`; set `squatter_trusted_proxies`, or the guess limit counts every device as the proxy.

A browser's passphrase exchange is taken only from the official web client's origin. Nothing about the certificate is sent to the service.

## Behind a proxy

wpmu can sit behind something that already serves `wss://` with a certificate clients trust (nginx,
Caddy, a Cloudflare Tunnel). On the same machine:

```
/set squatter_tls=off
/set squatter_bind=127.0.0.1
/set squatter_public_url=wss://relay.example.org/tfsp
/set squatter_trusted_proxies=127.0.0.1
/relay on
```

Caddy:

```
relay.example.org {
    reverse_proxy 127.0.0.1:10328
}
```

nginx needs the WebSocket upgrade headers, `X-Forwarded-For` and a long read timeout:

```
location /tfsp {
    proxy_pass http://127.0.0.1:10328;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_read_timeout 1h;
}
```

The path may have a prefix (`squatter_public_url=wss://example.org/mush/tfsp`); wpmu serves both that
path and `/tfsp`, so the proxy may strip the prefix or keep it. A client that verifies the certificate
against its system's roots pairs bound to the public host name and pins nothing, so certificate
renewals need nothing. wpmu accepts that binding only when `squatter_public_url` is set. Set
`squatter_trusted_proxies` to the proxy's address only: whoever is listed there chooses the address a
failed attempt counts against.

A proxy on **another** machine cannot reach a plain `ws://` relay (`squatter_tls=off` is loopback only,
on purpose). Keep `squatter_tls=on` and have the proxy connect to wpmu over TLS, or run a tunnel to
wpmu's loopback.

## What a client sees: mapping wpmu onto the protocol

The wire protocol is SWP v1 (kind `tf-squatterd`, endpoint `/tfsp`), implemented by the packages under
"Code layout".

| protocol | wpmu |
|---|---|
| **session** | one wpmu `Session` (one world socket). Id `g<time>-<n>`, `name` = the world name, host/port/tls from the world. States: `connecting` while resolving/dialing, `connected`, `ended` (end reasons `connect_failed`, `remote_closed`, `client_quit` for `/dc` and a remote disconnect, with `endDetail`). `gameType` and `gameTypeSource` carry the connection's detected game type (the relay's own detector; source `world` for a saved `game_type` override, else `mssp`, `gmcp`, `probe`, `banner`, `hint`), omitted while unknown and re-sent in `session.state` when detection finishes or changes. An ended session stays (history kept) until dismissed or pushed out by `squatter_max_sessions`; reconnecting a world makes a **new** session id (the zombie keeps the old one, as TinyFugue keeps the zombie). Connections that already exist when the relay is switched on are registered, with the text their screens still hold (up to 2000 lines) |
| **line** | everything that is shown on that world's screen, after wpmu's processing: server text with the triggers' highlights and substitutions applied (`kind: game`), the user's and remote clients' sent lines (`echo`, `origin` = `tf` or a device id), and everything else wpmu prints into that world (`system`: trigger/macro output, `% Connection to ... closed`, results of commands run by a remote admin). **Gagged lines (`/def -ag`, `/gag`) and quiet-login lines are not shown to remote clients** . Colours come from the cells wpmu draws (palette 0-255 and truecolor, bold, dim, italic, underline, reverse) |
| **prompt** | a partial line flushed by GA/EOR or wpmu's 250 ms rule is a `line` with `prompt: true` (wpmu consumes it, so no duplicate follows) |
| **scrollback** | memory ring per session (`squatter_scrollback`), seq-stamped; `attach` with `since`/`maxBacklog` replays exactly as in PROTOCOL.md 5.1 (`attached`, `backlog` chunks of 500 entries, live entries after `done`, `gap` when entries fell out). `ack` tracks `unread` per device. Nothing is written to disk |
| **send** | `send` from an operator or admin writes the text raw to the game (never parsed, so `%`, `;` and `/` mean nothing) and records an `echo` line. From an **admin**, with `squatter_commands=on`, a text starting with `/` is run as a wpmu command in that session's world (as if typed there: `%sub` rules, hooks, macros), its output lands on that world's screen and so in the scrollback; the command line itself is echoed. `send` with `noEcho` (passwords) is delivered with no echo, record or history. While the game has asked for no echo (password prompt) ordinary echoes are masked as `********` |
| **session.connect** | `world.ref` = a world defined in wpmu (autologin applies, as `/connect`), or `host`+`port`(+`tls`) for an ad-hoc connection, which becomes a temporary world named after `world.name` (made unique with `-2`, `-3`.. and limited to letters, digits and `-_.:[]`; without a usable name `(unnamedN)`). Always opened **in the background** (`/connect -b`) |
| **disconnect / dismiss** | `/dc` equivalent; dismiss only for ended sessions |
| **GMCP / MSDP** | received packages become `gmcp` / `msdp` entries and are kept as the latest-value snapshot (`state`, sent after every attach and on `state.get`); `gmcp.send` / `msdp.send` go through the connection's negotiated protocol (an error if the game never negotiated it). wpmu's own scripts see the same data (`gmcp_get()`, `/def -hGMCP`) |
| **session.tf.fg** | true for the session of the world wpmu's own terminal shows (the foreground world); changes with `/fg`, and a `session.state` goes out when it does |
| **world.list** | wpmu's world database (never passwords: `passSet` only, never macro files). Peers with the extension also get each world's `rev` |
| **tf.exec** | admin only, `squatter_commands=on`: one line starting with `/`, run on the engine goroutine with its output captured and returned (`ok=false` when the command reported an error or the command is unknown); nothing is displayed locally or recorded |
| **resize** | a plain peer's (a WaypointMU head) feeds the policy with its columns; with the optional field `naws` (the width it wants the game told, its own `%wrap`/`%wrapsize`/`%emulation` applied) it is a render client, see "Width the game is told". With the extension it feeds the `squatter_naws` policy (below). `caps` is ignored: capabilities toward the game stay those of wpmu's own terminal |
| **hello** (client name) | `hello.client` is the application (`wpmu`, `WaypointMU Client`, ...) and the relay maps it to a client kind (`terminal`, `desktop`, `web`, `mobile`) for the control notices; the optional `hello.label` is the name the player gave that client (wpmu: `/set client_label=Home Mac` before `/attach`; empty by default, never a host name). The relay cleans it (control characters become spaces, 40 characters) and puts `client_kind` / `client_name` on the control record (and on `lock.changed`) of a change that client made, so the client it displaced can say who took control. Absent on both sides is today's generic wording. See [SQUATTER-CONTROL.md](SQUATTER-CONTROL.md) |
| roles | `viewer` (read only), `operator` (send, connect, disconnect, dismiss, GMCP/MSDP), `admin` (and legacy full-trust `owner`: commands and `tf.exec`) |
| features announced | `tf control worlds state gmcp msdp noEcho` and `tfexec` when commands are on |

### Foreground model

A remote client never changes wpmu's foreground world. A remote `session.connect` opens in the
background, a remote command runs with the target session's world as its context (like a trigger in a
background world) and prints on that world's screen. The local user sees remote activity as ordinary
text in the corresponding world (and the usual background-activity alerts); the remote client sees what
the local user types and the replies. A script a remote admin runs can of course call `/fg` itself.

### Not implemented (answered with an error or ignored)

`world.put`, `world.delete`, `world.rename` for a peer that did not negotiate the wpmu extension (answered `unsupported`; use `tf.exec` with `/addworld`, `/unworld`, `/renameworld`; with the extension they work, see below), takeover/ask control, `reload.status` / `admin.reload`, named users and
ssh-key logins (`user.*`, `admin.*`: the protocol code answers them, but wpmu only creates
paired devices, so they have no accounts to work on), disk logs of sessions.

## Shared control (the wpmu extension)

A client that announces the extension ([SWP-GTF.md](SWP-GTF.md) is the specification) gets the wpmu
model: no takeover, no ask. WaypointMU apps and `/attach` do not announce it today; they attach with
`ext.head`. The game sessions, their scrollback, the world
database, macros and variables are shared; every client has its own input line, its own current session and
its own width. Whoever sends can send at any time; every echoed line carries who sent it (`author`: the
device name, or `local`). Everybody can see who is attached, which session each views and who is typing
(`/relay who` shows it on this side). Roles still gate everything; commands run under `squatter_commands`
(and the owner's execution policy: see SWP-GTF.md, "Roles, limits, policy").

**Width the game is told (`squatter_naws`).** Lines travel unwrapped, each client wraps for itself; the
one shared number is the NAWS width, per session: `active` = the client that last sent input (a peer's
`send`, or you submitting a line); `min` / `max` = smallest / largest of all attached; `local` = only this
terminal. Corner cases: a peer that detaches or disconnects drops out at once; no peers attached means this
terminal; sizes are clamped to 10..1000 and zero, negative or over-1000 sizes are refused; a viewer cannot
resize; changes are debounced (300 ms) and sent once per session; the rows the game is told are always this
terminal's. Only peers that negotiated the extension take part; a plain peer's `resize` feeds the policy with its columns.

**A render client in charge rules the width.** A WaypointMU head (desktop, web) sends `resize` with `naws`: the width the game should be told while that head is in charge. Whoever the rules above pick for the session is the effective owner (control first once it was used, else the `squatter_naws` policy). When the owner is such a head, the game is told its `naws` and this terminal's `/wrap N` is not put on top; with any other owner (this terminal, a gtf peer, a head that sends only columns, an older head) this terminal's `/wrap`/`%wrapsize` and the policy apply as before. The owner is re-evaluated at every control change, resize, input, attach, detach and disconnect, so it moves live without a reconnect. Old relays ignore `naws`; old heads omit it.

**World edits by peers.** An admin peer with the extension can add, update, rename and delete worlds
(`world.put` / `world.rename` / `world.delete`), with optimistic concurrency: each world has a `rev`
that changes on every change, an edit must name the `rev` it is based on, and a stale one is refused with the
current world so the peer can merge. The change goes to the engine's world database through its public API
(`PutWorld`, `RenameWorld`, `DeleteWorld`), every attached extension peer is told (`world.changed`, with
`author`), and one audit line on your screen says who did what (field names, never values or the password).
Edits you make yourself with `/addworld`, `/unworld`, `/renameworld` or `addworld()` are announced to the
peers too. A peer can set a world's password (write-only) but never read it, and can neither read nor set a
world's macro file (that is code wpmu would load).
*Persistence:* after each accepted edit wpmu rewrites the file named by the `WORLDFILE` macro (what a bare
`/saveworld` writes; the stock library defines it) with every world, mode 0600, through a temporary
file and a rename, unless `squatter_world_save=off`, `/restrict` forbids file access, or no `WORLDFILE` is
defined (the reply then says `saved:false`). Like `/saveworld` this writes only `addworld()` lines: comments
and other commands in a hand-edited file are not kept. So the previous file is copied to
`<file>.gtf-bak-<date-time>` first whenever it is not exactly what wpmu itself wrote last (the first edit of a
run therefore backs up your hand-edited file; the 5 newest backups are kept) and you are told on your screen.
Worlds that only exist in memory (typed `/addworld`, not yet saved) are written too, as with `/saveworld`.
The file is written on the engine goroutine (it is small).

**The world list for displays (ext.head `worlds`).** A display attached over ext.head (the WaypointMU Client)
shows this wpmu's worlds as a relay group in its World manager, read live: `worlds.list` gives every named world
(not DEFAULT, not `/connect host port` ones) with its group and game type (`/worldset <world> group=...`,
`game_type=...`: they travel as world settings, outside TF's world file format) and, while it is connected, its
session; `worlds.changed` tells every display each change, whatever made it: `/addworld`, the `/listworlds -g`
form (which has a Group field), `/renameworld` (a live rename), `/unworld`, `/worldset group=` or `game_type=`,
or another display. A display paired as admin may ask for edits (`worlds.put`, `worlds.rename`,
`worlds.delete`, each naming the world's `rev`, refused `conflict` when stale, `busy` for deleting a connected
world); viewers and operators only read. An edit runs here as your own would, with one audit line on your screen,
and is told to every display before the one that asked is answered. When the display asks to save, or
`squatter_world_save` is on, only that world's line in the world file is rewritten (or removed), as the form's
"Save to" does; the rest of the file stays. Design: waypointmu `docs/design/27-world-manager-relay-groups.md`.

## What remote clients see

A remote client shows what the game sent, plus the lines you and it typed. It
runs its own triggers and scripts on the game's text, so **relay-local output stays local**: what this wpmu does for
itself changes this terminal only.

* **Forwarded:** game text exactly as the game sent it, before this wpmu's triggers, gags, substitutions, highlights,
  Lua and JS (a line gagged here still reaches the display; it applies its own triggers), prompts, what you sent to the
  game (echo), and the session's state (connection status, GMCP/MSDP).
* **Echoes are the viewer's choice:** the relay records and sends every `echo` line, and each client shows them or not by its own `%kecho` (`/kecho`, "Show what I type"), whoever typed them. An attached wpmu never shows its own sends from the relay: `%kecho` shows those as they are typed.
* **Not forwarded:** what this wpmu's triggers, hooks and scripts print or add, wpmu's own messages and script errors
  (`% ...`, "not supported by this client"), the output of commands you type, `/recall` output (it carries its own
  `[hh:mm]` stamps, which would show twice next to the remote client's timestamps), the output of hooks that run at
  connect time, and notes about this terminal (mouse, tmux, clipboard, panel keys, visual mode, window size). A client
  that attaches later is not replayed these either, nor seeded with them from the stored scrollback after a restart.
* **A command a paired device typed** is echoed (the device shows what it typed through that echo), but wpmu's own output for it, such as errors or the `/restart` plan, is not forwarded: it appears on this screen only. (`tf.exec` returns its output in its reply, as before.)

`/set squatter_local=on` is the explicit opt-in (default off) that forwards the client's own text as well, as `system`
lines; notes about this terminal still stay here. It takes effect at once and does not disconnect anyone.

## Choosing the address

| you want | do |
|---|---|
| reachable from anywhere (the default) | nothing; `/relay on`, then `/pair` |
| only through Tailscale | `/relay bind <the machine's 100.x Tailscale address>` (`/relay on` lists it) |
| only on this machine (use an ssh tunnel or VPN) | `/relay bind 127.0.0.1` |
| a different port | `/relay port 4444` |
| remember it | `/set squatter_bind=...` and `/set squatter_port=...` in your rc file |

Changes apply at once. With the default bind the pairing URL and `/pair` show the best address found:
a public IPv4 address first, then Tailscale, then a LAN address. Only the local network interfaces are
read; nothing is looked up on the internet. A machine behind NAT shows its LAN address, so there use
the router's public address (and a port forward) or Tailscale.

## Security notes

* **Every interface by default.** `squatter_bind` is `0.0.0.0`, so the pairing port is reachable by anyone
  who can route to the machine. Starting the relay prints where it listens and the reminder to pair
  only your own devices. Everything is TLS and device-key authenticated, the rate limit applies per
  address, but the attack surface is a TLS+WebSocket server in the process that holds your game
  passwords. To keep it on this machine use `/relay bind 127.0.0.1` and reach it with an ssh tunnel
  (`ssh -L 10328:localhost:10328 host`) or a VPN.
* **A paired admin device can run commands.** `/pair` defaults to role `admin` (`squatter_pair_role`)
  because forwarding TinyFugue scripting is the point; an admin can do whatever wpmu's engine lets a
  typed command do, including `/sh` and `/load` unless you restricted it (`/restrict`). Pair
  operator or viewer devices with `/pair operator`, or set `squatter_commands=off`.
* TLS is on unless `squatter_tls=off`, which is refused for non-loopback binds. The certificate is
  self-signed; a client learns it in pairing and pins it (`/relay fingerprint` shows it). Supply
  `squatter_cert`/`squatter_key` to use your own.
* The state directory is created 0700, the key 0600, `devices.json` and `pairing.json` 0600. Pairing
  codes and passwords are never written to a log (the relay has no log; the wire server's logger is
  discarded). Pairing codes are displayed once, privately (see `/pair`).
* A client that cannot keep up (1000 queued frames, 10 s blocked write, 60 s silence) is dropped alone;
  frames over 1 MiB, binary frames and 20 malformed frames in a row close the connection.

## Limits

pre-auth connections 64; hello within 10 s; frames 1 MiB (16 KiB before auth); `send` text 64 KiB;
replay default 2000, maximum 20000 entries, chunks of 500 entries / 256 KiB; 5 failed logins per
address per 5 minutes; pairing code 8 characters, single use; ping every 20 s, pong within 60 s;
`squatter_max_clients`, `squatter_max_sessions`, `squatter_scrollback` as above.

## Headless: wpmu as a service

`wpmu --headless` runs with no terminal: the rc file (or `-f<file>`, which loads that file instead of
the rc, as tf does) runs as usual, so a script with `/set squatter=on` makes wpmu the always-on session
holder that clients attach to.

- No terminal and no local head; the game is told a 100x40 window until a head attaches
  (`squatter_naws` decides as usual).
- Everything the screens would show is logged with tf's `/log -g` to `~/.wpmu/logs/output.log`; the
  process log (start, stop, signals) is `~/.wpmu/logs/headless.log`. Pairing codes are never logged:
  pair from an attached head, or with `/pair` in a session you can see.
- SIGINT and SIGTERM stop it cleanly, as `/quit` does; `/restart` works as in the terminal.

```
wpmu --headless -n -f$HOME/squat.tf
```

A minimal `squat.tf`:

```
/set squatter=on
/set squatter_bind=127.0.0.1
/connect nexus
```

**macOS (launchd)**, `~/Library/LaunchAgents/net.waypointmu.wpmu.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>net.waypointmu.wpmu</string>
  <key>ProgramArguments</key><array>
    <string>/usr/local/bin/wpmu</string><string>--headless</string><string>-f/Users/you/squat.tf</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict></plist>
```

`launchctl load ~/Library/LaunchAgents/net.waypointmu.wpmu.plist`

**Linux (systemd user service)**, `~/.config/systemd/user/wpmu.service`:

```ini
[Unit]
Description=wpmu headless (WaypointMU relay)
After=network-online.target

[Service]
ExecStart=/usr/local/bin/wpmu --headless -f%h/squat.tf
Restart=on-failure
KillSignal=SIGTERM

[Install]
WantedBy=default.target
```

`systemctl --user enable --now wpmu`

## Code layout

```
internal/squatter/            the wpmu-specific relay (config, listener, sessions, backend, TFSP subset, handoff)
github.com/waypointmu/waypointmu/swp/{wire,auth,tlsutil,proto,scrollback}
                              the protocol packages, in the shared engine module.
                              scrollback has Store.Seed for state handoff.
internal/client/squatter.go   the glue: variables, squatter.Host, taps, /relay, /pair
internal/client/squatter_test.go, internal/squatter/*_test.go (protocol tests live in waypointmu/swp)
```

`internal/squatter` imports no wpmu package and no engine (enforced by `internal/archtest`); only `internal/client` imports
it. The relay reaches wpmu through the `squatter.Host` interface (`Do`/`Post` plus the operations
it needs); `internal/ui.Screen.Tap` is the one hook in the UI that mirrors every line added to a world's
screen.

## Surviving /restart

`/restart` (docs/RESTART.md, "The relay") carries the relay: `internal/client/restart_squatter.go` registers the carrier
`squatter`, with these pieces from this package:

* `Export() ([]byte, error)` / `DecodeState` / `ImportState(st, ring)`: the sessions (ids, metadata, scrollback entries with
  their sequence numbers, acks, GMCP/MSDP snapshots, remote-echo flag, ended sessions, NAWS widths, the id counter). The format is
  versioned (`ErrStateTooNew`, `ErrStateCorrupt`, optional additions never bump the version). The new process calls `Activate()`
  and `ImportState` before the first `Apply`, so nothing is seeded. Paired devices and the certificate are files in
  `squatter_dir` and are reused: same fingerprint, no re-pairing. A client that reconnects resumes with its last sequence number.
* `PlanConns`, `QuiesceConns`, `ExportConns`, `ResumeConns`, `PrepareConns`, `AdoptConns` (`handoff_conns.go`): the listening
  socket and the connected clients, TLS ones included. `wire.Server.Quiesce/Export/Adopt/Resume` stop a client's reader and writer
  at a clean point and hand over its unread bytes, half-received message, undispatched message and unwritten frames with its
  identity; the server side of WebSocket is `wire/wsconn.go` (a small RFC 6455 implementation, because a library's read-ahead
  buffers cannot be exported). TLS comes from `Options.TLS` (`TLSMigrator`, implemented in `internal/client/squatter_tls.go` with
  `waypointmu/net/tlsmigrate`; this package imports no wpmu package). A client that cannot be carried reconnects and resumes.
* `ReloadNotice()` sends `server.restarting` to clients that are not carried.

What is carried per client: id (so the extension's `cid` stays valid), device, role, hello extensions, the sessions it follows,
the gtf-extension state (features, view, attached sessions, widths, last input). Not carried: typing indicators and rate-limit
buckets (they start fresh). World revisions are the engine's and larger after a restart than before it: a peer's old `baseRev`
is merely stale, never wrongly accepted.


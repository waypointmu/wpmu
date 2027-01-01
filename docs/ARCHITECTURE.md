# WaypointMU (wpmu) architecture

WaypointMU (binary `wpmu`) is a terminal MU* client that is compatible with TinyFugue (tf); it is its own program, not TinyFugue. It is
**only the client**: the TinyFugue-compatible scripting language and its state live in the shared
engine module [`github.com/waypointmu/gtfparser2/v2`](https://github.com/waypointmu/gtfparser2),
which this repository consumes as an ordinary pinned dependency. The client attaches to the engine only through
its public extension points.

## Directory layout (enforced)

```
cmd/wpmu/             main only: flags -> client.Main. No logic.
cmd/vtdump/          developer tool: render a captured byte stream through internal/ui/vt
cmd/helpwiki/        developer tool: build the GitHub wiki pages from the help topics (writes files only)
internal/client/     application wiring: sessions (one per world connection), event routing
                     net<->interpreter<->ui. The interpreter's host is waypointmu's lang/tf.Host
                     (the TF decisions: hook-message placement, /dc, the socket list, Notify);
                     internal/client implements its tf.Client primitives (hosts.go)
internal/client/data per-session store of GMCP/MSDP/MSSP data (gmcp:Char.Vitals.hp ...)
The connection stack now lives in the shared engine module github.com/waypointmu/waypointmu
(net/...), imported only by internal/client; the squatter wire protocol is waypointmu/swp/...,
imported by internal/client and internal/squatter:
waypointmu/net/     transports (tcp, tls) and Conn, which yields typed events; no knowledge of
                     the interpreter or the UI
waypointmu/net/telnet the telnet state machine (RFC 1143 Q method) + the plugin registry
waypointmu/net/proto/  one package per protocol extension, each self-registering:
                     ttype (TTYPE/MTTS), naws, charset, eor, sga (SGA+ECHO), mccp2, gmcp, msdp, mssp
waypointmu/net/tlsmigrate vendored crypto/tls that can export/import a live TLS session (for /restart; see RESTART.md)
internal/handoff     the versioned state file /restart leaves for the next process (envelope only)
waypointmu/net/nettest fake-server harness: scripts telnet negotiations byte for byte
internal/ui/         terminal UI: raw tty, compositor, scrollback, wrapping, more-pager, input
                     window, status line, panels; term_unix.go (termios) and term_windows.go +
                     conin.go (the Windows console, its input records as VT bytes; docs/WINDOWS.md)
internal/ui/vt       small VT100/ANSI screen model used by tests (and by scripts/compare_tf.py)
internal/readerfilter the speech filter for reader mode: pure plain-text rules over one line (off, plain, summary)
internal/update/     self-update: GitHub releases lookup, checksums, atomic replacement of the binary and
                     library directory, install record (used by /update and wpmu --update)
internal/online/     Waypoint Online: signing in through the website, and listing this relay in the account
                     (/online; docs/RELAY.md)
internal/squatter/   the relay built into wpmu (/relay); the wpmu-specific
                     glue only: the protocol packages (wire/auth/proto/scrollback/tlsutil) are
                     github.com/waypointmu/waypointmu/swp/...; imports nothing from wpmu; only
                     internal/client imports it (docs/RELAY.md)
internal/relay/      relay mode for the browser client: the telnet-over-WebSocket bridge, its admin API, player
                     accounts and the dial firewall; imports nothing from wpmu; only
                     internal/client imports it
internal/registry/   the one owner of the session set and the world index (sessions, their order, foreground and
                     screens, per-world store hooks, one enumerator per audience); generic, imports nothing
                     from wpmu or the engine; only internal/client imports it
internal/svgpix/     paints the subset of SVG that compiled package art uses into a pixel buffer (untrusted input)
internal/cellpix/    pixels behind one cell -> block character and two colours: the one place that decides it
internal/keyname/    names of the byte sequences a terminal sends for a key
internal/raster/     vector sprites into pixels and terminal cells (the experimental /sprite; untrusted input)
internal/layout/     panel/layout system: templates, bindings, widgets, layout engine -> cell grids
help/                wpmu's own help topics (topics/), merged with WaypointMU's shared help (the github.com/waypointmu/waypointmu/help module: the topics, renderer, search and wiki writer); see help/README.md
gtflib/              wpmu-only scripts (wpmu-lib) loaded on top of the standard library (gtflib); plain files, not compiled in (gtflib/wpmu/layout.tf, gtflib/wpmu/layouts/*.layout)
testdata/libs/       pinned copies of signed releases, for tests and the compatibility gate (tf-lib there is only compared with, never shipped)
docs/                this file, PROTOCOLS.md, LAYOUTS.md, COMMAND-STATUS.md
scripts/             compare_tf.py (screen diff vs real tf), e2e_evennia.py, env.sh
```

No TF script is built into the program. The standard library is the `cairn-gtf` package: gtfparser2's `gtflib`
and WaypointMU's parts over it, compiled (`cairn-gtf.gtfx`) with its sources. It is shipped beside the program or
fetched, and updated like any library. TinyFugue's library (`tf-lib`) and `cairn-tf` are not used. All
libraries (`cairn-gtf`, `help`) are signed releases, never compiled into the binary (ruling R6), found on disk as
internal/client/libs.go describes; `gtflib/wpmu/` holds only what is new in wpmu and is loaded on top.

### Allowed imports

```
cmd/wpmu          -> internal/client
internal/client  -> internal/ui, github.com/waypointmu/waypointmu/net(/...), internal/layout, internal/update, internal/handoff, help, the engine module
internal/handoff -> nothing internal
internal/client  -> internal/ui, github.com/waypointmu/waypointmu/{net,swp}(/...), internal/layout, internal/squatter, internal/online, help, the engine module
internal/squatter -> github.com/waypointmu/waypointmu/swp/... only (no wpmu package, no engine)
internal/ui      -> internal/layout, internal/readerfilter
internal/readerfilter -> nothing internal
internal/gpcell  -> internal/ui, internal/layout, internal/svgpix, internal/cellpix, the waypointmu module
internal/cellpix -> internal/svgpix, waypointmu/display
internal/svgpix  -> nothing internal
(internal/client also imports internal/gpcell and internal/cellpix)
internal/layout  -> nothing internal
internal/keyname -> nothing internal
internal/raster  -> nothing internal
(internal/client also imports internal/keyname and internal/raster)
internal/online  -> nothing internal (internal/client imports it); of the waypointmu module only swp/account
internal/relay   -> nothing internal (internal/client imports it); of the waypointmu module only head, head/control and swp/proto (the control lock)
internal/registry -> nothing internal (internal/client imports it)
internal/update  -> nothing internal
help             -> nothing internal
cmd/helpwiki     -> help
```

Only `internal/client` may import the engine; the engine never imports anything
from wpmu. `internal/archtest` parses every package's imports and fails the build
on a violation, on a package directory that is not in this table, and on a
`cmd/wpmu/main.go` that grows logic.

## Runtime model

Everything runs on one loop goroutine (an actor): waypointmu's `core.Loop`, wrapped for the
interpreter by `internal/client/engine.go` (waypointmu docs/design/02-concurrency.md). The keyboard
reader, SIGWINCH and the render debounce only `Post` closures to it, so the UI, the sessions and the
interpreter need no locks.

- `Post` never blocks; `Do` waits for the loop, and called on the loop it runs inline.
- Each connection's reader feeds a bounded inbox through `waypointmu/session.Pump` (512 events). When it
  is full the reader stops taking events, which stops it reading the socket: a flooding game is slowed
  at TCP, not buffered.
- Each connection's writes (text, GMCP/MSDP, NAWS, `/localecho`'s DO/DONT ECHO) go through one
  `waypointmu/session.Writer`, in order, on its own goroutine: a game that stops reading never blocks
  the loop, and a full queue (4096 writes) ends that connection. `/restart` flushes it before pausing.
- The displays are heads in a `waypointmu/head.Hub` (`internal/client/heads.go`): the terminal is the
  local head (none with `--headless`), every squatter peer a remote head. In this step the hub is the
  registry (who is attached, roles, hook points); output still reaches the terminal from the screens
  and the peers through `internal/squatter`, until forwarding moves into the hub with SWP `ext.head`.
- The interpreter's `/repeat` and `/quote` timers are a loop timer re-armed after every piece of work.
- Slow work (update checks and installs, package downloads) runs on `core.Async`
  network workers; the result is posted back to the loop.
- `/restart` still runs on the loop from start to finish: it quiesces everything and snapshots the
  state, so nothing else may run meanwhile (see RESTART.md).

```
tty bytes ──► client.onKeys ──► in.KeyPressed (engine: bindings, kbbind.tf, /dokey, input buffer)
net.Conn events ──► Session.feed ──► in.ProcessText (triggers, gags, attributes) ──► ui.Screen
interpreter output ──► Client.Echo / EchoAttr / HookMessage ──► ui.Screen
state changes ──► Notifier events / syncUI ──► ui repaint (coalesced, diffed against the shadow screen)
```

The UI composes the whole screen as a cell grid (output window bottom-aligned
above the status line, status row from `in.StatusRows`, an `isize`-row input
window that keeps entered lines scrolled up like tf, docked panels) and writes
only the cells that changed. With no panel defined the result is
cell-for-cell what tf draws (`scripts/compare_tf.py`).

### What the engine owns, what the client owns

| engine (gtfparser)                                   | client (this repo)                                      |
|------------------------------------------------------|---------------------------------------------------------|
| input buffer, key bindings, `/dokey`, `kb*()`        | feeding bytes (`KeyPressed`), drawing the input window  |
| status fields, `/status_*`, `StatusRows`             | drawing the rows, attributes -> SGR                     |
| world database, `/connect /dc /fg /listsockets`      | `WorldHost/ConnectHost/FgHost/SocketHost`: real sockets |
| history, `/recall`, `/limit`, `/log`                 | feeding lines (`RecordWorldLine`), `LimitHost` redraw   |
| triggers, hooks, attributes, hook messages           | `ProcessText`, `FireHookArgs`, `HookDisplayHost`        |
| paging counters/functions                            | the pager itself (`MoreHost`, `Screen`)                 |
| `/help` (asks `HelpHost`)                            | reading `tf-help`                                        |
| (nothing)                                            | telnet, MCCP, GMCP/MSDP/MSSP, panels, layouts           |

## Connections (tf's socket life cycle)

`internal/client/session.go`, `dial.go`, `alert.go`; compared with real tf by the `conn-*`
scenarios of `scripts/compare_tf.py`.

* A `/connect` made from the foreground context brings the new world to the foreground *first*
  (tf `opensock`), onto the world's own screen, so "Trying to connect..." and a failure are
  shown there. `-f`/`-b` and commands run by a background world's trigger decide otherwise.
* The progress messages are the engine's hook messages (`PENDING`, `ICONFAIL`, `CONFAIL`,
  `CONNECT`, `DISCONNECT`); the client only fires the events with tf's arguments
  (`Dialer.Dial` reports the lookup, each address tried and each failure through `DialTrace`).
  A lookup failure uses tf's own wording (`Unable to connect to W: host port: Unknown host`).
  Every address of a name is tried, IPv6 and IPv4, raced as RFC 8305 says (the engine's
  dialer, waypointmu `net/dialer.go`): the resolver's order with the families interleaved, the
  next address 250 ms after the last or as soon as it fails, the first to connect wins, one
  15 s timeout for all of them. Each attempt is tf's "Trying to connect", each failure but the
  last an `ICONFAIL` (as tf built with IPv6 does), the last one `CONFAIL`; the session's end
  detail and the diagnostics log list every address and why. So `localhost`, which macOS
  resolves to ::1 first, reaches a game listening only on 127.0.0.1. TLS handshakes with the
  name (SNI, verification, pins), never the address. DevTools and the diagnostics log name
  the address that connected.
* A socket whose connection ends (failure, `/dc`, the server closing) becomes a *zombie*: it
  keeps its place in `/listsockets` (`!`), the status line shows `!name`, and its screen stays.
  It is forgotten (`reap`) after it has been in the foreground and the foreground changed.
  A world's screen outlives its socket (reconnecting shows the old text); a temporary
  `(unnamedN)` world and its screen go with the socket.
* Messages about a world are written into that world's screen like server text; when the world
  is in the background they are also raised as a status-line *alert* (`alert.go`: over the field
  after `@world`, `%alert_attr`, `%alert_time`, cleared when the world comes to the foreground).
* `%virtscreen` on (the default): the `---- World X ----` / `---- No world ----` line is
  *not* printed (tf prints it only without virtual screens); a divider (`%textdiv_str`) is
  inserted before the lines that arrived while the screen was in the background.
  `%virtscreen off` (one shared screen) is not implemented; only the switch lines are printed.
* `/connect -q` with auto-login hides the first lines of the server's output (tf `numquiet`).

## wpmu-only additions (registered through the public API)

* commands `/panel`, `/layout`, `/canvas`, and the experimental `/sprite` (see LAYOUTS.md);
* functions `gmcp_get gmcp_json gmcp_has msdp_get mssp_get gmcp_send msdp_send`;
  `gmcp()` and `msdp()` keep real tf's meaning (they *send*);
* hooks `GMCP`, `MSDP`, `GMCP_LOGIN` (enabled with `EnableHookEvents`).

## Restarting without dropping connections

`/restart` (`internal/client/restart*.go`, full description in RESTART.md) execs the same binary in place while
the game sockets stay open. The old process quiesces (key reader parked, socket readers paused, in-flight
events drained), writes a 0600 versioned state file (`internal/handoff`: terminal termios, the engine's
`SaveState`, screens with attributes and the pager, sessions with their telnet machine / MCCP2 inflater /
line state / TLS session export, panels), rehearses the restore in a probe child that must report ready, and
only then execs; any failure before the exec rolls everything back. `Client.RestartPlan` and
`Client.Restart(force)` are the Go API (used by `/restart` and by whatever updates the binary);
`RegisterRestartSection` lets other components carry their own descriptors and state.
## The relay (remote clients)

`squatter=on` (`/relay on`) makes wpmu serve remote clients from inside the process (docs/RELAY.md). The listener and
the wire protocol run on their own goroutines; they never touch the interpreter: the squatter calls the
`squatter.Host` interface, implemented in `internal/client/squatter.go`, whose `Do`/`Post` run closures on
the loop. The other direction is the tap: every line added to a world's `ui.Screen`
(`Screen.Tap`, called by `UI.AddLine`) is converted to spans and handed to the squatter, which keeps a
seq-stamped ring per session for replay; connection state changes, prompts, GMCP/MSDP and local sends are
reported the same way (`squatOpen`, `squatConnected`, `squatEnded`, `squatPrompt`, `squatLocalEcho`).
The `squatter_*` variables are compared after every task and on the 250 ms poll (`squatCheck`), so a `/set`
applies at once. A remote `tf.exec` captures output by diverting `addLine` (`c.capture`). Disabled, none of
this does any work beyond that comparison.

The wpmu extension to the protocol (docs/SWP-GTF.md) lives in `internal/squatter/ext_gtf.go` (negotiation,
presence, typing, rate limits, author tags), `naws.go` (the shared terminal width policy) and `worlds_x.go`
(world edits with revisions; `ApplyWorldEdit` is pure over a `WorldDB`). The client half is
`internal/client/squatter_gtf.go`: the engine's world database as a `WorldDB`, persistence of the world file
with backups, `nawsCols`, and the local terminal's view and typing reported to the squatter. World changes
reach the squatter through the engine's `world` / `renameworld` Notifier events (a core change, CORE-CHANGES
v0.0.11), so typed `/addworld` and a peer's edit take the same path. Everything the squatter itself prints
goes through `privateLine`, never into a scrollback.

## Merge checklist (things in the client that exist only because of an engine gap)

Each item is marked `TODO(merge)` / `TODO(core)` in the code.

1. `cmds.go`: `limit()`, `nread()`, `nmail()` functions (the stock `@more` status field
   calls `limit()`); engine should provide them (`TODO(core)`).
2. `hosts.go processLine`: `-ag` gag is honoured by reading `Match.Macro.Attrs` because the
   engine's `LineResult.Gag` was not set for `/def -ag` in the version this was written
   against; drop it when the engine sets it.
4. `hosts.go processLine`: BEL in server text rings the bell through `%beep`; use the
   engine's `LineResult.Bell` only (both are honoured today).
5. `client.go`: `localecho` events are accepted without telnet ECHO negotiation (server
   `WILL ECHO` is reported with `SetLocalEcho`, which hides the input line).
   `WILL ECHO` is reported with `SetLocalEcho`, which hides the input line).
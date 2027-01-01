# /restart: replacing wpmu without dropping connections

`/restart` replaces the running wpmu with a fresh copy of its own binary (the same executable path, so a
binary replaced on disk by an update is picked up) while every game connection stays open and the screen
looks unchanged. The design is a state file, a version map and
rollback.

```
/restart          restart; refuses if some connection would end
/restart -f       restart anyway: connections that cannot be carried are closed and reconnected
/restart -n       only print what would be carried and what would end
/restart --full   start again from scratch: nothing is carried (no connections, no typed macros,
                  variables or screens), as after /quit and starting wpmu again with the same
                  arguments; with a connection open it needs -f. No file is deleted or changed for it.
/reboot           TinyFugue's name for /restart (takes the same options)
```

Under `go run`, `/restart` runs the same build again (it cannot compile the source) and says so.

Go API (`internal/client`, call on the client goroutine: from a command, or inside `Do`/`Post`):

```go
func (c *Client) RestartPlan() RestartPlan    // Carried / Ends (with reasons), Supported
func (c *Client) Restart(force bool) error    // does not return on success; *RestartRefused when
                                              // sessions would end and force is false; any other error
                                              // means the restart was abandoned and nothing changed
```

`Restart` holds the client's loop until the new binary has reported ready (default 10 s;
`WPMU_RESTART_TIMEOUT`, e.g. `1.5s` or `2`, overrides it; `Config.RestartTimeout` sets it in code).

## Mechanism

A terminal client cannot do what the daemon does (start the new binary as a child and exit): the shell
waits for its job's pid and takes the terminal back when it exits, which would leave a child without the
terminal. So wpmu execs in place (same pid, same terminal, job control and `kill` keep working, like
TinyFugue's own `/restart`) but rehearses first, which keeps the daemon's rollback guarantee:

1. **Quiesce** (old process). The key reader is parked (`ui.TTY.Pause`: a `select(2)` reader that has no key
   in hand while parked, so keys typed during the handover are delivered later, not lost). Every carried
   socket's reader is stopped (`net.Conn.Pause`; for TLS a read deadline, which keeps the session intact),
   the events already read are processed (the session's inbox is flushed on the loop, also while waiting
   for the reader to stop, so a reader held back by a full inbox can see its pause; nothing is in flight), partial-line timers are
   stopped, extra sections are quiesced.
2. **Save**: the state file (0600, in `~/.wpmu/restart-<pid>.state`, directory 0700) and one duplicate
   descriptor per carried socket. Exporting is non-destructive.
3. **Rehearse**: the binary is started as a *probe child* (own session, no terminal, descriptor 3 = report pipe,
   4.. = the sockets) with `WPMU_RESTART_STATE`, `WPMU_RESTART_FDS`, `WPMU_RESTART_READY`. It runs the whole
   restore (read and check the file without deleting it, load the interpreter state, rebuild screens and
   sessions, adopt every socket paused and import every TLS session), then releases everything without
   reading or sending a byte and reports `ok`. If it fails to start, exits, closes the pipe, hangs past the
   timeout, or reports an error (state too new, corrupt, a section it cannot restore): it is killed and the
   old process **takes everything back**: readers resume, timers re-arm, carriers are told
   (`RestartRollback`), the state file is deleted, and the reason is printed
   (`% /restart: ...; wpmu keeps running`). Nothing on the terminal was touched.
4. **Commit**: sessions that cannot be carried (with `-f`) are closed cleanly (TLS close_notify), the
   descriptors lose close-on-exec, and the binary is exec'd in place with the same arguments.
5. **New process**: `Main` sees `WPMU_RESTART_STATE`, reads the file and deletes it at once, opens the tty from the
   saved termios (the terminal is already raw; the saved *original* settings are what quitting restores),
   builds the client from the state (no library, no tfrc, no startup commands), repaints the whole screen,
   resumes the sockets, reconnects what could not be carried.

What cannot be undone: a new process that passed the rehearsal and then fails after the exec (the same binary
and file passed seconds earlier, so this is a crash like any other), and sessions closed at the commit step
when `exec` itself then fails (they are marked dead). If the new process cannot apply the state it prints
why, on stderr and on its screen, and starts fresh (the connections are lost, the inherited descriptors are
closed). The shell's terminal settings also travel in `WPMU_RESTART_TERM`, so quitting that fresh client still
restores them. The new process removes the `WPMU_RESTART_*` variables from its environment and marks inherited
descriptors close-on-exec; it closes each inherited socket once it has its own copy (`/dc` must end the connection).

## What survives

| | |
|---|---|
| Terminal | the tty descriptors are inherited (0, 1, 2); raw mode stays on; the original termios travels so `/quit` restores the shell's settings; everything is repainted (full clear and redraw) |
| Screens | every world's scrollback **with attributes** (compact runs), the base screen, the pager (`/more`: paused, how many lines are held, the page counter), unseen-line counts, `/limit` filtering (re-applied), wrap geometry, the "entered lines shown in the input window" list, non-visual mode's printed position, each cell's MXP/Pueblo/Mudlet link (`LineState.K`) and the link table with its id counter (so restored links work and an old id never names a new link) |
| Scrollback on disk | the persistent buffer (`buffer.go`, waypointmu `bufstore`, design 23) is written before the state is saved and reopened by the new process before it takes over connections; its numbering continues |
| Remote heads | a squatter peer that agreed `ext.head` (the WaypointMU Client) is adopted as a head again (`remote.Server.Export`/`Adopt`): features, display record and view; it is sent the new model at once |
| Foreground | the foreground world (or none); the status line is recomputed from the restored interpreter state |
| Input line | text, cursor and input history (interpreter state); a held-back key prefix (a lone ESC) is flushed to its key before the save |
| Game connections | plain TCP as an inherited descriptor; telnet state (RFC 1143 option states of every plugin, a subnegotiation in progress, a half-read IAC sequence), the MCCP2 decompressor mid-stream, an incomplete UTF-8 sequence, TTYPE cycle position, charset, the window size told to the server (a NAWS update is sent if the window changed meanwhile), the partial line and prompt state (the prompt timer re-arms), `numquiet`, the per-session GMCP/MSDP/MSSP store, timestamps, local-echo/no-echo mode, MXP and Pueblo markup staying on (MXP from the carried option 91 state, Pueblo as a flag; entities and elements the game defined with `<!ENTITY>`/`<!ELEMENT>` are not carried) |
| TLS connections | carried, with no new handshake (see below) |
| Dead sockets | zombies keep their place in `/listsockets` and their screen |
| Interpreter | everything gtfparser's `SaveState` carries (see the engine's `docs/state-export.md`): variables, macros with their ids, triggers, hooks, bindings, worlds, histories, `/repeat` `/quote` `/at` processes with remaining times, `/limit`, status line, ... |
| Containers | variables holding lists, maps, sets, queues, rings (with their limit), tables (with their key and indexes) and pattern sets (with their default style) come back as what they were, also inside one another |
| Panels | layout definitions (rebuilt from their `/layout save` script), the active layout and per-world assignments, canvases (name and size) |
| Alert | the status-line alert with its remaining time |
| Per-world settings | `worldsets.tf` is read again, and the player's own choices of what games and packages may do stay as they were (a script's looser value is not taken over) |
| Packages and scripts | the carried worlds' installed packages and the client-wide ones start again, files loaded with `/loadlua` and `/loadjs` are loaded again, `/scripts off` stays off. Lua and JavaScript state starts fresh (what `/lua` or `/js` defined at the prompt is gone) and no connect event is sent |
| Remote control | never more than both the launch options and what was in force: `/remote off` stays off, what `/remote` switched on ends |
| Squatter | its sessions with ids, scrollback and sequence numbers, the listening socket and the connected remote clients, TLS ones included (see "The squatter") |

## What does not survive

* Keys typed in the same read as the Enter after `/restart` (a paste of several lines): they were the old process's.

* **Pixels of canvases**: a canvas exists again with its size but is empty until the script draws on it.
* **Connections still being established**, and TLS sessions that cannot be exported (below): `RestartPlan` lists
  them with the reason, `/restart` refuses without `-f`, and with `-f` they are closed cleanly and the new
  process connects the world again by itself (a line `% Reconnecting W after /restart (reason).` is put on its
  screen). The game sees a normal disconnect and a new login.
* Anything the interpreter does not carry (engine docs): open pipes, the macro call stack, the random sequence.
* **Library scripts are not re-run.** A new library's `stdlib.tf` / `layout.tf` do not replace the
  macros the old process loaded; a changed library needs `/load` or a full restart. `%version`,
  `%TFLIBDIR`, `%GTFLIBDIR` are refreshed.
* Keys typed *after* the key reader is parked and before the exec are delivered to the new process (they wait in
  the tty), but a non-pausable key reader (tests, pipes) can lose the few typed in that window.
* The old process's goroutines and memory (of course): `/restart` is also a way to shed them.
* Windows and other platforms without a POSIX terminal: `Restart` returns `not supported on this platform`.

## Coming from wpmu 0.4

`/restart` in a running 0.4.x moves it to this version with its connections open; no quit is needed. 0.4 ran
another script engine and another script library, so its interpreter state is not loaded
(`internal/client/upgrade04.go`). Instead:

* Connections (TLS and MCCP included), screens, panels, attached and relay clients and the background (`/detach`)
  door are carried as at any restart. No connect hook runs again.
* The new library, wpmu's scripts and your startup files are loaded as at a start. A startup file that connects
  a world is refused during this (the connections are already open).
* What was your own is defined again on top: macros (triggers, hooks, key bindings, aliases made with
  `alias.tf`), variables, worlds (typed ones too, with their passwords, in memory only), the input, recall and
  world histories, `/log` files, `/repeat` timers and the `/restrict` level. Installed packages start again by
  themselves.
* "Your own" is what differs from a stock 0.4 (`upgrade04_stock.txt`, made from the released programs). So a
  stock macro you removed, or a variable you unset, comes back.
* It is also written as commands to `~/.wpmu/upgrade-047.tf` (mode 0600), which nothing loads: copy what you want
  to keep into your startup file. Passwords, and lines that may hold one, are left out of it.
* Not carried: a `/quote` still running. With a library version the upgrade does not know (or your own copy of
  `tf-lib`), your macros and variables (except the `squatter*` ones) and timers are not loaded; the file still
  lists them.
* Your macros may use something this version does not have; they fail when they run, not at the restart.

If the rehearsal fails, the 0.4 process keeps running unchanged and says why.

## TLS

TLS sessions are carried, using `waypointmu/net/tlsmigrate` (a
vendored `crypto/tls` from Go 1.24 with a small patch that exports and imports the record-layer state: traffic
secrets or keys/IVs, sequence numbers, undecrypted and decrypted-but-unread bytes). It is the author's
own GPL-3.0-or-later package plus the Go BSD-licensed vendored tree (its LICENSE/NOTICE/PATENTS are kept);
`golang.org/x/crypto` is the one new module dependency. All `net.TLS` transports use it (a `tls.Config` it
cannot express falls back to the standard library: such a session works but cannot be carried).
Carried: TLS 1.3, and TLS 1.2 with an AEAD suite. Not carried: TLS 1.2 with CBC/RC4/3DES, a renegotiated
session, a handshake not finished, a session made by the standard library. Tested: TLS 1.3 and 1.2-GCM through
the real transport, a partial line, data both ways after the handoff, a CBC session refusing to export.
The TLS blob is **key material of a live session**: it exists only inside the state file (0600, refused by the
reader if group/other-readable, deleted on read and on rollback), the old process wipes its copy after
encoding, the new one after importing. A rehearsal drops its adopted sessions without `close_notify`.

## State file format

`~/.wpmu/restart-<pid>.state`, JSON (`internal/handoff`):

```
{"magic":"GTFRESTART","format":1,"minReader":1,"writer":"WaypointMU version ...","created":<unix>,
 "fds":[{"section":"sessions","item":"<world>"}, ...],       // slot i = i-th inherited descriptor
 "sections":{"<name>":{"v":<n>,"required":<bool>,"data":{...}}, ...},
 "sum":"<sha256 of the sections>"}
```

| section | v | required | content |
|---|---|---|---|
| `terminal` | 1 | yes | original termios (opaque, same OS/arch), size |
| `engine` | 1 | yes | the interpreter's `SaveState` document (its own versioned format; 0.4's is read as above) |
| `ui` | 1 | yes | base screen, per-world screens (`ScreenState`: lines as text + attribute runs, pager, wrap geometry), `UIState` |
| `sessions` | 1 | yes | per world: state, options, partial line, prompt, ANSI colour state, GMCP/MSDP/MSSP store, `pueblo` and `decSeen` (markup decoder), `conn` (`kind` tcp/tls, descriptor slot, `HandoffState`: telnet machine state v1, UTF-8 carry, env, TLS blob), `reconnect`+`endReason` |
| `panels` | 1 | no | layouts (as scripts), current/per-world/file assignment, canvases (name, size) |
| `client` | 1 | no | start time, alert |
| `squatter` | 1 | only while descriptors ride along | the squatter's state, `bind` (world -> session id), `conns` (listener and clients, see below) |
| `relaymaps` | 1 | no | the `/relaymap` declarations as typed (role + arguments); `-k`/`-s` variables by name only, their values stay in the engine section; caches and fetched data are not carried; declared again at restore |
| *carriers* | their own | their own | see "Extending" |

Rules (as RELOAD.md): a reader always reads older versions of a section it knows; a newer *envelope* is read only
if `minReader` allows; an unknown or newer-than-known section is **skipped if optional and refused if `required`**
(`ErrTooNew`); everything is checked before anything is adopted, so refusing is clean; a corrupt, truncated or
checksum-failing file is refused (`ErrCorrupt`); the descriptor list must match the descriptors inherited. Adding
optional fields never bumps a version. Per connection, `net.HandoffState` and `telnet.MachineState` carry their
own `v`.

**Secrets**: nothing typed in no-echo mode is written: the engine drops the input line (and the editor's current
slot) when the foreground/current world is in no-echo mode, `UIState.Old` records a hidden line as empty,
keys read while parked are not saved, and the state file never holds keystrokes. Tested by typing a password
and searching the file. World passwords from the world database are in the file in clear (as `/saveworld`
writes them): that is another reason for 0600 and deletion.

## Extending: carriers

Another component registers a section instead of editing the core, in `restart_sections.go` (the squatter does, in
`restart_squatter.go`: see "The squatter" below):

```go
client.RegisterRestartSection("squatter", carrier) // RestartCarrier
type RestartCarrier interface {
    Version() int; Required() bool
    RestartPlan(c *Client) (carried, ends []RestartItem)   // feeds RestartPlan/refusal
    RestartQuiesce(c *Client) error                        // stop accepting/reading
    RestartSave(c *Client, w *RestartWriter) (any, error)  // data + w.AddFile(item, *os.File) -> slot
    RestartRollback(c *Client)                             // resume after an abandoned restart
    RestartRestore(c *Client, ctx *RestoreContext, v int, data json.RawMessage) error // ctx.File(slot)
}
```

There is no fixed descriptor layout: `AddFile` appends to a list, the file records which descriptor belongs to
which section and item (`fds`), and the section stores the slot. The inherited numbers are passed in
`WPMU_RESTART_FDS` (probe: 4..; exec: the real numbers). A listener's descriptor and each peer's socket are just
`AddFile` calls (pass duplicates, e.g. `TCPConn.File()`). `RestartRestore` runs twice per restart: in the
rehearsal with `ctx.Probe` set (validate, adopt paused, do not read/accept/bind/send: the old process still owns
everything) and in the new process. A section is optional unless `Required()`; a binary that does not know it
ignores it, and a carrier whose data must not be dropped silently returns `Required() == true` so an older binary
refuses the file and the old process keeps running. Carriers' `RestartPlan` `ends` make `/restart` refuse
without `-f` like sessions do. Tested with a registered carrier (data, a descriptor, plan refusal, rollback
notification, an unknown required section refusing, an unknown optional one skipped).

## The squatter

The squatter (`docs/RELAY.md`, `internal/squatter`, glued in `internal/client/restart_squatter*.go`) registers the carrier
`squatter`. It has two layers, and the second falls back to the first.

**State (always).** `squatter.Export` writes every session: id, metadata, the scrollback entries with their sequence numbers
(`squatter_scrollback` many), per-device read marks, GMCP/MSDP snapshots, the remote-echo (password prompt) flag, ended
sessions still held, the width last told to each game (NAWS), the counter that makes new ids and which devices were announced as
just paired. The section also records which world's connection each session mirrors. The new process
`DecodeState`s it (checks everything, a newer format is `ErrStateTooNew`, damage `ErrStateCorrupt`), `Activate`s the squatter
and `ImportState`s before the first `Apply`, so nothing is seeded from the screens: the sessions keep their ids and numbers. A
session whose game connection did not come through (`/restart -f`, a connection that was still being set up) is ended
(`squatter_restarted`, still held, visible to attached clients) and the reconnected world gets a session of its own. The paired
devices and the TLS certificate are files in `squatter_dir` and are simply read again (same fingerprint, no pairing code needed);
the settings come back with the variables, and the first `squatCheck` listens again. With `squatter_port=0` the old port is asked
for first. A client that reconnects after a state-only restart attaches with its last sequence number and gets exactly the
entries after it (tested: no gap, no duplicate, numbers continue).

**Connections (when everything goes right).** The squatter's HTTP/WebSocket server is its own (`internal/squatter/wire`: a
small RFC 6455 implementation instead of a library, because a library keeps bytes it has read ahead in private buffers) and its
TLS is the vendored one of `waypointmu/net/tlsmigrate` (the client gives it to the squatter through `squatter.TLSMigrator`;
`internal/squatter` imports no wpmu package). `/restart` then:

1. **Quiesce** (`RestartQuiesce`): the listener stops accepting (its socket is duplicated first, so connections that arrive
   wait in the kernel); every client's reader and writer stand still. A writer writes what is queued first. A reader that is in
   the middle of a request (waiting for the engine goroutine, which `/restart` occupies) is answered: the squatter's calls into
   wpmu (`Host.Do`/`Post`) go through a queue that the quiesce runs on the engine goroutine, so no request is lost or repeated.
   A message read but not yet dispatched is kept. A client that has not stopped after 3 s is dropped.
2. **Save**: per client the bytes it had sent and the server had read but not used, a fragmented message in progress, a
   message not yet dispatched, frames queued and not written, its identity (client id, device, role, hello extensions) and the
   squatter's own state for it (which sessions it follows, the gtf-extension state), the TLS session as for game connections, and
   a duplicate of its socket; plus the listening socket. The section becomes `required` while descriptors ride along, so an
   older binary refuses the file.
3. **Rehearsal**: the probe child imports everything (listener, sockets, TLS sessions) and lets go without a byte on any wire.
4. **New process**: the first `Apply` listens on the inherited socket (not if the port or `squatter_tls` changed) and adopts the
   clients with their old ids (so the extension's `cid` stays valid), not announcing anything: no hello, no welcome, no
   `SQUAT_CONNECT` hook. Their requests and our lines carry on over the same TLS sessions.

**Falls back, never fails.** A client whose transport cannot be carried (TLS 1.2 with a CBC suite, a renegotiated session, a
connection that is not TCP) is not exported: the exec drops it, it reconnects and resumes through the state layer; it does not
make `/restart` refuse (`RestartPlan` lists it as carried with kind `reconnects: <why>`). If the connections part of the section
cannot be used by the new process (a newer format, a descriptor that is not what it says) it is dropped, the inherited
descriptors are closed and the squatter comes up from its state alone. If exporting fails after the quiesce, the clients are
resumed and the restart goes on state-only. If the restart is abandoned for any reason after the quiesce (a failed rehearsal, a
failed exec), `RestartRollback` listens again on the duplicated socket and resumes every client where it was, with its queued
frames back in front. `squatCarryConns` (a package variable) switches the connections layer off for tests.

Not carried: pending pairing codes live on disk and survive; a typing indicator and the rate-limit buckets of a carried client
start fresh. Key material: the old process clears its copies after encoding; like the game connections' it exists only in the 0600
state file.

## Testing

* `internal/handoff`: round trip, 0600/0700, deletion, version rules, corruption (truncated, bit flip, bad
  magic), world-readable refusal.
* `waypointmu/net/telnet`: the stream is cut at **every byte position** (including inside a zlib stream and a
  subnegotiation), snapshot to JSON, restore, compare with the uninterrupted run. `waypointmu/net`: TCP
  mid-line + mid-MCCP2, TTYPE cycle continuity, TLS 1.3 and 1.2-GCM through the real transport, CBC refusal.
* `internal/ui`: screen round trip (attributes, wide characters, pager), the parked key reader loses no key.
* `internal/client/restart*_test.go`: (in-process, the exec replaced by a hook that builds the new client from
  the file and duplicated descriptors on the same virtual terminal) screen before == screen after, foreground,
  input line and cursor, pager, partial line completing, MCCP2 mid-stream, background world, rollback on
  exit/hang/refusal, no-echo secrets, TLS carried / TLS refused then reconnected with `-f`, panels and
  canvases, carriers, unknown required section, too-new file. (real processes, the test binary re-exec'd)
  `TestRestartRealExec`: real `syscall.Exec`, same pid, the same TCP connection continues, two restarts in a
  row, clean quit; `TestRestartRealRollback`: the probe child exits, hangs, exits silently, or meets a
  bit-flipped file, and the old process keeps the connection.
* `scripts/restart_pty.py <wpmu>`: the real binary under a pseudo terminal: pid kept, connection kept, terminal raw
  while running and **restored to cooked mode after /quit** (run it after `go build ./cmd/wpmu`).
* The squatter: `internal/squatter/handoff_test.go` (state round trip, newer/truncated/corrupt refused, all-or-nothing import,
  resume exactly after a restart over the same directory), `internal/squatter/wire` (`wsconn_test.go`: the WebSocket layer cut at
  every byte of a stream; `carry_test.go`: quiesce, export, adopt, pending message, half frame, queued frames),
  `internal/client/restart_squatter*_test.go`: state-only restarts with a real peer (same ids, no gap or duplicate, same
  fingerprint, no re-pairing), a peer that stays connected over TLS and plain with traffic both ways during the restart, a request
  queued while `/restart` occupies the engine, a client that cannot be carried while another is, rollback and bad sections, the
  connections layer failing back to state; `TestRestartRealExecKeepsSquatterClientConnected` with real processes: a real exec and
  rehearsal child, twice in a row.
* Engine side: see the engine's `docs/state-export.md` and its `state*_test.go`.

## A background client (detach)

A wpmu that can `/detach` (internal/detach) execs in place as any other, so its process number and the socket's
name stay. The `door` section carries the listening socket, the connection to the doorway, the name and the window
size. The terminal's descriptors are not carried: the new process asks the doorway to send them again (after `fg`
if the doorway is stopped). The section is required, so a binary without it refuses the state and the old process
keeps running. If the new process cannot use the state at all, it listens on a new socket and the doorway connects
again.

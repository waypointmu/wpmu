# Control of a shared session

When a wpmu relay is shared (the squatter is on, `/relay on`), several clients can look at one game connection.
Control says which of them plays it: whose typed input and telnet replies reach the game, and whose scripts
send the automatic lines (triggers, timers, hooks). Everyone else looks. This replaces the old
`squatter_control` modes (`ask`, `polite`, `takeover`, `watch`), the commands `/allow`, `/deny`, `/takeback` and
`/squatter trust`, the hook `SQUAT_CONTROL` and the wire messages `control.request` and `control.release`.
None of those was ever built, and none exists. The design is waypointmu `docs/design/38-control-and-observing.md`;
this page says what wpmu does.

## Levels

Per session, a client is at one of three levels:

- background: the session exists and the client is not looking at it.
- view: the client looks at it and receives its stream.
- control: the client holds the lock.

`/assume` steps up (towards control) and `/release` steps down (towards background). Only operators and admins can
hold control; a viewer device never can. The relay's own terminal can always take it, so a lock can never trap the
person at the keyboard.

When no client holds control, the holder (the wpmu that owns the game connection) controls: on a single-user relay
its own scripts run, on a multi-user relay nobody's do. Typing at the relay's terminal does not take control by
itself; only `/assume` there does.

## Commands

```
/assume  [session|world]     take control of the session
/release [session|world]     give it back (control returns to the relay)
/relay who                   who is attached, and a Control section: who controls each session
```

With no argument they act on the foreground session. They work only when typed at the keyboard, never from a script,
a trigger, a pipe or remote control (the same guard as `/relayadmin`), and only for a shared session.
`/control` is a TinyFugue builtin and is not used.

- `/assume` on the relay's terminal takes control from the client that holds it. If nobody holds it, the relay already
  controls ("you already have control"). If another account holds it, it is refused.
- `/release` on the relay's terminal lets go of control the terminal took; control returns to the holder.
  If a client holds control it says so and changes nothing.
- A client takes control with the lock frames (below); the desktop client's own commands are described in its
  documentation.

The status line shows `CONTROL: another client`, `CONTROL: an admin` or `CONTROL: this terminal (taken with /assume)`
whenever the foreground session is not controlled by the relay itself. It is drawn by wpmu, not by the game's text, so
a game or a script cannot fake it.

## The lock

One manager per relay (waypointmu `head/control`) decides who controls. Three timers, fixed at these defaults on a
single-user relay:

- lease, 45 seconds: a controller must be heard from (its keepalive, an activity frame or its input) within this.
  Silent for longer and control returns to the holder (reason `lease_ended`).
- idle, 10 minutes: a controller that stays attached and silent loses control after this (also `lease_ended`).
- grace, 30 seconds: a controller that drops its connection keeps control for its device for this long, so a flaky link
  does not lose it. If the same device comes back in time it has control again, silently. Otherwise control returns to
  the holder (reason `detached`).

A restart of the relay (`/restart`) carries the lock: who controls, the sequence numbers and the records. The
controller's lease is kept fresh for the time a restart takes, so a restart never makes a false "your client stopped
answering" notice and does not start the grace period.

A client with the same account may force-take control from another of its own devices; an admin may take it from a
non-admin. Anyone else who asks while it is held is refused (`held`) and the controller is told someone asked.

### Why control moved (the reason)

`assume` (a head asked for or took it), `release` (the controller let go), `lease_ended` (stopped answering, or idle),
`detached` (left and did not return within the grace period), `handoff` (the controller gave it to a named head),
`admin_view` (an admin or the relay started or stopped viewing; control itself did not move), `admin_control` (an admin
took control). The reason is recorded with each change.

## Notices

Whenever anyone other than a player's current client changes a session's level, the player is told, in TF's `%` style.
The wording never names a device, and each client fills in its own label for the relay (shown here as `Relay1`):

```
% Session activity has moved to Relay1 foreground.
% Relay1 has assumed control of your session.
% Relay1 has released control of your session (still viewing).
% Session activity has moved to Relay1 background.
% Session control has returned to your client.
% Another client application has taken control of this session. Type /control take to take it back.
% Relay1 (the relay) now controls this session: its scripts run there. Type /control take to take over.
% Session control has returned to Relay1 (your client stopped answering).
```

The "another client application" and "now controls this session" lines say who acted when the record names a
client. The record (and `lock.changed`) may carry `client_kind` (`desktop`, `web`, `terminal`, `mobile`, `relay`, from
the application the client said it is) and `client_name` (what the player typed as that client's name; never filled in
automatically, never a host name or address; cleaned to 40 characters without control characters):

```
% WaypointMU Desktop has taken control of this session. Type /control take to take it back.
% WaypointMU Desktop (Home Mac) has taken control of this session. Type /control take to take it back.
% Relay1 (the relay) now controls this session because WaypointMU Web let go of it: its scripts run there. Type /control take to take over.
```

A record without them (an older relay) renders the generic lines above, and a client that does not know the fields
ignores them. A client names itself with `hello.label` over SWP, or `&kind=` and `&label=` on a head's attach to the
hosted relay; wpmu's own setting is the variable `client_label`.

Nobody is told about their own act. A notice is a control record, not game text, so a game cannot forge one. Records go
into the session's history with the time; a client that agreed the `notices` feature gets the replay when it attaches,
and a client that is not attached to the session is sent the notice directly. The relay's own terminal gets the line
too, using the relay's name.

## Automation pause

While a client other than the holder controls a session, the holder does not send the lines its triggers, timers and
hooks would send for that world: the controlling client's scripts do. A line you typed and the aliases it runs still go
out, and display effects (gag, hilite, substitution) are not affected. The pause belongs to the running process; it is
not saved, follows a rename, and is lifted when control returns. The control state is read again after a `/restart`, so a
session given back with a client in control is paused again.

## For scripts

- Hook `CONTROL`: fires on every change of who controls a session of the world, in the world's context. Arguments:
  the new controller's label, the previous controller's label, and the reason. Labels are `me` (this wpmu), `relay`,
  `client` and `admin`; from the holder's seat the relay's own terminal is `me`. Reasons the hook sees: `assume`,
  `release`, `dropped` (stopped answering or left) and `takeover` (an admin took control). It does not fire for an admin
  merely viewing. Only wpmu's own control state fires it, never game text. It replaces `SQUAT_CONTROL`.
- `control([world])` returns the label of who controls the world's session, and `control_mine([world])` is 1 when this
  wpmu's scripts are the ones that run, else 0. With no relay shared, `control()` is empty and `control_mine()` is 1.
  `world` may be a socket address such as `mush#2`.

## Multi-user relay

On a relay that serves several players (`relay_bridge`), each signed-in player's windows (the browser client, the desktop)
share one controller per session. It is off unless you turn it on, and then only for signed-in players, never guests:

- `relay_control` (`off`, default; `on`) switches it on.
- `relay_control_lease` (seconds, default 45, 5 to 3600), `relay_control_grace` (default 30, 0 to 3600) and
  `relay_control_idle` (default 600, 0 never, up to 7 days) set the timers above.

Without `relay_control=on` the bridge behaves as before: the first full window controls and the next takes over when it
leaves. With it on, one window controls and the others look; the multi-user holder has no scripts of its own, so while no
window controls, no telnet reply goes to the game and a typed line from a full window goes through the line-atomic path.
A window of the older kind ("main") that cannot send a keepalive keeps control by the relay renewing its lease for it.

Wire (text frames). The auth reply carries `"lock":1` when control is on and the player is signed in. A window asks for
the frames with `&lock=1` on its attach, and for the notice kind with `&notices=1` (only after it saw the announcement; a
plain client never does, so nothing changes for it).

```
relay -> window   lock.state   on attach, on query and after every operation
                  lock.changed every change (with reason, actor, level, sequence number; "notice" with &notices=1;
                               "client_kind" and "client_name" when a client that named itself made it)
                  lock.requested  to the controller: another window asked while it was held
                  lock.error   op and code: held, forbidden, not_held, no_head, not_allowed, not_observer, refused
                  lock.history the last control records (on attach with &history=1 and &notices=1)
window -> relay   lock  {"op": "request|take|grant|release|keepalive|query|observers", ...}
```

`lock.state` and `lock.changed` also say which display the game was told (`told`: `you` or `other`). The game is told
the connecting window's terminal type, MTTS (including the screen-reader bit), width and character set once, at connect.
A change of controller does not renegotiate; when the game asks again, the current controller answers.

The relay's `control.state` for plain peers is unchanged (below).

### Admin view and take-control

A relay operator's administrator can look at a player's session, and take control of it, with a recorded reason.
It works only when `relay_control=on`, `relay_auth=jwt` and the operator has declared an `audit` map; otherwise it is
refused. The admin signs in with their own token and opens `<bridge>?admin=1&list=1` (the sessions they may look at) or
`<bridge>?admin=1&session=<id>` (a mirror of one), sending `{"type":"auth","token":"...","reason":"..."}` first.

- The mirror is a read-only head of kind admin: it receives the recent text and then the live stream, never sends a byte
  to the game unless it holds control, and is counted by no limit, heartbeat, idle clock or hold timer. It is not listed
  to the player's windows. What the player types with echo off is never in the stream, so it cannot show it.
- A reason is required for the view and for taking control: at least 3 characters (after trimming), else refused.
- Every step is audited, and the relay acts only after the audit call answered ok with an audit id. The relay holds no
  database credentials: the platform's audit function runs as the admin, through the operator's `audit` map, called with
  the admin's own token. If it fails, the map is missing or the data layer is down, the view or control is refused and
  nothing was shown or done (fail closed). The steps are `view` (on attach), `control` (the lock op `take` or `request`),
  `release` (the admin gives control back, still viewing) and `leave` (the admin closes the mirror). `release` and
  `leave` act first and are audited after, best effort (decided): ending one's own access is never held back by a
  failed audit write.
- Control needs `admin_control` on the admin's accounts record and, for the game, the worlds map's
  `admin_control_allowed` (absent means allowed). The session list shows owner, address and start time; the player's own
  label for the game is shown only for an admin whose record says `admin_labels`. Control of a guest's session is
  refused.
- The player gets the notices above for each step, and the platform's "while you were away" summary through the
  operator's `notices` map. The player may always take control back from an admin. Several admins may view; one holds
  control.
- An admin who takes control does not change what the game was told: the player's display stays.

The web client has a control UI over the multi-user bridge. The page opens a second socket beside its own, the lock head
(`&head=1&session=<id>&lock=1&notices=1`), because the page's own connection is the older kind of window that cannot ask for
control or hear who has it. Through it the typed `/assume` (and `/assume -f` to take control from another client, which
otherwise is only asked to hand it over) and `/release` work, and the owner-worded notices are written into the tab. In the
web admin page the View and Take control buttons sit next to Kick; each asks for a reason of at least 3 characters and shows
the audit result (admitted, or the refusal and why nothing was done).

Caveats, honestly: pausing the web client's own scripts while another client controls is a no-op until the interpreter
(gtfparser) release that brings `SetWorldAutomationPaused` is out and wpmu's `go.mod` is bumped to it; until then a tab whose
control moved still runs its triggers. The lost-game line on the web (the relay's `lost` frame and close 4410) is only partly
wired. Not built: mirrors of a session in the admin's own desktop client.

## Plain peers and `control.set`

`control.set` (tf-squatterd, two axes and four presets) is retired. wpmu never changes anything because of it, and
nothing we build sends it. It is still answered, for a third-party client that expects an answer: `control.get` and
`control.set` reply with `control.state` saying `input: both` and `automation: tf`, with no error, so such a client is
told the truth (everyone types, and wpmu's triggers run). A peer that agreed the wpmu extension also gets a `shared`
object inside `control.state`: the model (`shared`), the width told to the game (`naws`, `cols`) and how many clients are
attached. Never assume `control.set` changed anything; read `control.state`.

## Settings reference

- Single-user relay: no variables; the timers are the defaults above. `squatter_naws` (see `docs/SQUATTER.md`) still
  chooses which terminal width the game is told when several clients are attached.
- Multi-user relay: `relay_control`, `relay_control_lease`, `relay_control_grace`, `relay_control_idle`.

## Still to come

- The width and terminal type are not sent again when control changes (the game is told once, at connect). A setting for
  whether to follow the controller (`connect`, `ask`, `follow`) is designed; only the "ask" behaviour (the controller
  answers when the game asks again) is built.
- Mirrors of a session in the admin's own desktop client.
- The web client's script pause and lost-game line, as above.

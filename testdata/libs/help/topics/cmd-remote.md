---
title: /remote
topics: /remote, remote control, remote inspection
section: Commands
order: 100
---
# /remote

Let a tool on this computer, such as Claude Code, look into the running client, or also act in it. It is off unless you turn it on, and nothing about it is remembered: the next start is off again.

## Usage

```
/remote               whether it is on, and how to add it to the tool
/remote inspect       let the tool read
/remote act           let it read, send lines and operate the client
/remote off           turn it off
```

## What it allows

* **inspect**: a program on this computer that holds the token can read your worlds' text, screens and traffic. Passwords are removed.
* **act**: it can also send lines to your games and operate the client.

It listens on this computer only (127.0.0.1), on port
<!-- tui -->
47701, and the status line shows `REMOTE` or `REMOTE ACT` while it is on.
<!-- gui -->
47700, and the window shows a marker while it is on.
<!-- end -->

## Turning it on

`/remote` works only as a line you type: no macro, trigger or script can turn it on.
<!-- tui -->
For `inspect` and `act` wpmu asks first; press `y` to allow it. `n`, Esc or Enter leaves it as it is. `/remote` also prints where the token file is.

You can also start wpmu with `--remote-inspect` or `--remote-act` (and `--remote-port` for another port). It stays off with `--headless`. After `/restart`, what you turned on with `/remote` has ended, and what you turned off stays off.

## A wpmu that is already running

From another terminal:

```
wpmu --remote-inspect instance=<pid|name>
wpmu --remote-act instance=<pid|name>
wpmu --remote-off instance=<pid|name>
```

To turn it on you type `yes` at that terminal; it then prints the address, the token file and the line that adds it to Claude Code. A command started from inside wpmu is refused. When the port is taken, the next free one is used, and `--remote-port` chooses one. This works for a wpmu that can detach: [[/detach and wpmu -r]].
<!-- gui -->
For `inspect` and `act` the client asks in a dialog of your system; choose **Allow**.
<!-- end -->

## See also

[[/devtools]], [[Security and permissions]]

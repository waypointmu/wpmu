---
title: Reporting a problem
topics: bug, bugs, report, support, crash, error, bug-report, report-problem, majordomo, listserv, mail list, mailing list
section: About
order: 10
---
# Reporting a problem

If something does not work, or works differently from what this help says, please tell us. First look at [[Troubleshooting]], and
at [[TinyFugue compatibility]] to see whether it is a known difference.

**Problems with WaypointMU go to the WaypointMU project, not to TinyFugue's authors.** WaypointMU is a separate program. A script that
works in TinyFugue and not here is a WaypointMU problem, even when the script is an old TinyFugue one; TinyFugue's authors did not
write WaypointMU and cannot help with it.

## Where to report

There is no mailing list. Reports are issues on GitHub, in the repository of the client you use:

| client | where |
|---|---|
| wpmu | [github.com/itsnotyoutoday/wpmu/issues](https://github.com/itsnotyoutoday/wpmu/issues) |
| the WaypointMU Client | [github.com/itsnotyoutoday/waypointmu-client/issues](https://github.com/itsnotyoutoday/waypointmu-client/issues) |

If you are not sure which, choose the client you saw the problem in; a problem in the shared language or engine is passed on from
there.

## What to put in a report

* **The version.** `/version` in the client, or `wpmu -v` from a shell. Say how you installed it (installer, package, Homebrew, an
  archive, built from source).
* **Your system.** The operating system. For wpmu, also the terminal program, the value of `TERM`, whether you use tmux or screen,
  and whether the terminal does 24-bit colour.
* **What happened.** What you did, what you expected, and what happened instead, step by step. If a game is involved, which one, and
  whether it uses GMCP or CMCP consoles.
* **For a script problem**, the smallest script that shows it. `/list name` shows a macro as the client has it.
* **For a display problem**, the size of the window and a copy of the screen as text, or a picture.
* **Whether your startup files matter.** Start wpmu with `wpmu -f` (no startup files) and say whether the problem is still there.

Both clients collect most of this for you, write it into a zip in your Downloads folder and open (or print) the issue form with the
version and system filled in. Nothing is sent by the client: you read the zip, then drag it into the form yourself.

* In the WaypointMU Client: **Tools > Report a Bug...** (a description, the diagnostics report, the last day of the diagnostics log,
  what DevTools recorded if you want it, and a screenshot of the window if you want one, which you can crop and black out before it
  is saved).
* In wpmu: [[/bugreport]] shows what a report would hold, and `/bugreport save` writes it.

**Help > Diagnostics** in the WaypointMU Client shows the diagnostics report on its own, to copy or save.

Both clients also keep a **diagnostics log** on your computer: errors, failed connections, crashes and what led up to them, with
passwords removed ([[/diaglog]]). It helps with a problem that happened earlier. **Help > Send Diagnostics Log...** in the WaypointMU
Client packs it into a zip on its own.

## Not on a public issue

An issue on GitHub is public: anyone can read it and the files attached to it. If you don't want to attach the file to a public
issue, submit the issue without it and say so, or contact Nveid at startrekkin.net port 1701 to arrange another private way to
deliver it.

## What to leave out

Do not post passwords, your world file (`worlds.tf` holds passwords in plain text), pairing codes, or anything from wpmu's
remote-access settings in the data folder. Read through logs and diagnostics before you attach them, and remove anything you would not
want public.

## Security problems

Do not describe a security problem in a public issue. Open an issue that says only that you have a security report and asks how to send
it, or use the repository's private vulnerability reporting if it is offered.

## Problems with this help

A page that is wrong, unclear or missing is a problem too. Say which page (its title, or the name you typed after `/help`) and what is
wrong with it.

See also: [[Troubleshooting]], [[Copyright and licence]].

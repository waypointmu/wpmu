---
title: /bugreport
topics: /bugreport, bugreport, bug report, report a bug, issue, diagnostics
section: Commands
order: 100
---
# /bugreport

Collect what a bug report needs into a zip you can attach to an issue on GitHub. wpmu sends nothing: it shows you what it would
include, writes the zip only when you ask, and prints the address of the issue form with the version and your system filled in.

## Usage

```
/bugreport
/bugreport errors
/bugreport log
/bugreport save [-n] [summary]
```

`/bugreport` lists the files a report would hold, with their sizes, and prints the system part. It writes nothing.

`/bugreport errors` prints the recent errors and warnings that would go in, and `/bugreport log` the diagnostics log that would go in.

`/bugreport save` writes `wpmu-bugreport-<version>-<date>.zip` to your Downloads folder (or, without one, to `bugreports` in the data
folder), then prints the issue form's address for [github.com/itsnotyoutoday/wpmu](https://github.com/itsnotyoutoday/wpmu/issues).
Open the address, describe what happened, what you expected and how to make it happen again, and drag the zip into the form. A
`summary` after `save` becomes the issue's title. `-n` leaves out the two optional parts, the diagnostics log and the DevTools
capture.

## What the zip holds

| file | what it is |
|---|---|
| `report.txt` | your summary |
| `system.txt` | the wpmu version, the scripting engine, Go, the operating system and processor, the screen size, and the terminal as wpmu detected it: `TERM`, `COLORTERM`, the terminal program, tmux or screen, SSH, colour depth, images, mouse, links, and what the terminal answered when asked |
| `errors.txt` | the last 50 errors and warnings from scripts and the client (the same ones the [[/devtools]] console shows), with anything that looks like a password replaced by `[redacted]` |
| `diaglog.txt` | the last 24 hours of the diagnostics log ([[/diaglog]]), when there is one, checked for passwords once more |
| `devtools-capture.wpcap.zst` | only when DevTools is recording (`/devtools record on`): everything the game and the client said to each other, as `/devtools export` saves it |

There is **no screenshot**: a terminal program cannot capture the window of the terminal it runs in. Use your terminal's or your
system's screenshot and add it to the issue, or copy the screen as text.

## What never goes in

Passwords and anything you type while the game has turned echo off are never recorded by DevTools, so they are not in the capture;
passwords in `connect` lines and GMCP logins are replaced. The diagnostics log never holds what you type. Nothing about your worlds
(names, hosts, characters) is in `system.txt`. The capture does hold the game's text: look at it before you attach it, and use `-n` if
you would rather leave it out.

## Not on a public issue

An issue on GitHub is public. If you don't want to attach the file to a public issue, submit the issue without it and say so, or
contact Nveid at startrekkin.net port 1701 to arrange another private way to deliver it. `/bugreport save` prints the same after the
address.

## Example

Record a problem as it happens, then report it:

```
/devtools record on
/connect mygame
(make the problem happen)
/bugreport
/bugreport save the status bar shows the wrong HP
```

See also: [[Reporting a problem]], [[/diaglog]], [[/devtools]], [[/version]].
